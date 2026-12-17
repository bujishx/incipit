package pdf

import (
	"bytes"
	"compress/zlib"
	"image"
	"image/color"
	"io"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/gfx/svg"
	"github.com/ekesti/etch/gfx/text"
	"github.com/ekesti/etch/ui"
)

func recordLines(n int, width float32) *Drawing {
	sys := text.New()
	rec := NewRecorder()
	y := float32(8)
	white := ui.RGBA(1, 1, 1, 1)
	black := ui.RGBA(0, 0, 0, 1)
	rec.FillRect(geom.RectF{X: 0, Y: 0, W: float64(width), H: float64(n*24 + 16)}, white)
	for i := range n {
		lay := sys.Layout(text.Params{
			Text:  strings.Repeat("Tide and moon ", 1+i%3),
			Style: text.Style{Size: 16},
			Width: width - 16,
		})
		rec.DrawText(8, y, lay, black)
		y += max(lay.Height, 20)
	}
	return &Drawing{Width: width, Height: y + 8, Recorder: rec, TextSystem: sys}
}

// A drawing writes as a PDF whose text is glyphs that spell it.
func TestADrawingWritesAsAPDFOfItsText(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	if _, err := Write(&out, recordLines(3, 400), Options{Title: "Tide"}); err != nil {
		t.Fatal(err)
	}
	pdf := out.String()
	for _, want := range []string{"%PDF-1.7", "/Subtype /Type3", "/ToUnicode", "/Count 1", "%%EOF"} {
		if !strings.Contains(pdf, want) {
			t.Fatalf("no %q in the PDF", want)
		}
	}
	if dir := os.Getenv("INCIPIT_PDF_OUT"); dir != "" {
		os.WriteFile(dir+"/short.pdf", out.Bytes(), 0o644)
	}
}

// A long drawing goes on as many pages as it needs, each cut between
// lines.
func TestALongDrawingIsCutBetweenLines(t *testing.T) {
	t.Parallel()
	d := recordLines(120, 400)
	cuts := cutsOf(d, 300)
	if len(cuts) < 5 {
		t.Fatalf("%d pages", len(cuts))
	}
	for _, op := range d.Recorder.Ops() {
		if op.Kind != OpText {
			continue
		}
		b, _ := bounds(op)
		for _, c := range cuts[:len(cuts)-1] {
			if b.Y < c.body.bottom && b.Y+b.H > c.body.bottom {
				t.Fatalf("a line at %v is cut at %v", b, c.body.bottom)
			}
		}
	}
	var out bytes.Buffer
	scale := (A4.Width - 2*A4.Margin) / d.Width
	if pages, err := Write(&out, d, Options{}); err != nil || pages != len(cutsOf(d, (A4.Height-2*A4.Margin)/scale)) {
		t.Fatalf("%d pages: %v", pages, err)
	}
	if dir := os.Getenv("INCIPIT_PDF_OUT"); dir != "" {
		os.WriteFile(dir+"/long.pdf", out.Bytes(), 0o644)
	}
}

func TestLayoutImageAndOutline(t *testing.T) {
	t.Parallel()
	d := recordLines(6, 400)
	l, err := Lay(d, Options{
		Page:   A4,
		Title:  "Preview",
		Ground: ui.RGBA(0.95, 0.94, 0.92, 1),
		Flow: &Flow{
			Marks: []Mark{{Title: "Chapter 1", Level: 1, Y: 8}},
			End:   d.Height,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if l.Pages() < 1 {
		t.Fatalf("pages = %d, want >= 1", l.Pages())
	}
	img := l.Image(0, 320)
	if img == nil || img.Bounds().Dx() != 320 || img.Bounds().Dy() <= 0 {
		t.Fatalf("unexpected image bounds: %+v", img)
	}
	var out bytes.Buffer
	if err := l.Write(&out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "/Outlines") {
		t.Fatal("expected /Outlines in PDF with flow marks")
	}
}

func TestLayoutImageConcurrentRaceFree(t *testing.T) {
	t.Parallel()
	d := recordLines(60, 400)
	l, err := Lay(d, Options{Page: A4, Title: "Concurrent"})
	if err != nil {
		t.Fatal(err)
	}
	pages := l.Pages()
	if pages < 2 {
		t.Fatalf("pages = %d, want >= 2", pages)
	}
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for p := range pages {
				img := l.Image((p+g)%pages, 240)
				if img == nil || img.Bounds().Dx() != 240 || img.Bounds().Dy() <= 0 {
					t.Errorf("page %d bad image bounds: %+v", p, img)
				}
			}
		}(g)
	}
	wg.Wait()
}

func TestSVGClipPathTransformedAcrossPages(t *testing.T) {
	t.Parallel()
	raw := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20" width="20" height="20">
		<defs>
			<clipPath id="half"><rect x="0" y="0" width="10" height="20"/></clipPath>
		</defs>
		<g clip-path="url(#half)">
			<rect x="0" y="0" width="20" height="20" fill="#ff0000"/>
		</g>
	</svg>`)
	doc, err := svg.Parse(raw)
	if err != nil {
		t.Fatalf("svg.Parse: %v", err)
	}

	const width = float32(400)
	// Place SVG well onto page 2 (Y = 800, size 100x100).
	rec := NewRecorder()
	rec.FillRect(geom.RectF{X: 0, Y: 0, W: float64(width), H: 20}, ui.RGBA(0, 0, 0, 1))
	rec.DrawSVG(doc, geom.RectF{X: 50, Y: 800, W: 100, H: 100})

	// Verify Recorder transformed clip rect into drawing DIP space (50, 800, 50, 100).
	foundClip := false
	for _, op := range rec.Ops() {
		if op.Kind == OpFillPath && op.State.Clip.HasClip {
			foundClip = true
			cr := op.State.Clip.Rect
			if cr.X != 50 || cr.Y != 800 || cr.W != 50 || cr.H != 100 {
				t.Fatalf("transformed SVG clip rect = %+v, want {X:50 Y:800 W:50 H:100}", cr)
			}
		}
	}
	if !foundClip {
		t.Fatal("expected OpFillPath with active transformed Clip")
	}

	d := &Drawing{Width: width, Height: 950, Recorder: rec}
	l, err := Lay(d, Options{
		Page: Page{Width: 400, Height: 500, Margin: 20},
		Flow: &Flow{End: 950},
	})
	if err != nil {
		t.Fatal(err)
	}
	if l.Pages() < 2 {
		t.Fatalf("pages = %d, want >= 2", l.Pages())
	}

	// Render the page containing Y=800..900 and verify left half is red and right half is clipped (white).
	pageIdx := -1
	for i := range l.Pages() {
		for _, p := range l.parts(i) {
			if p.top <= 850 && p.bottom >= 850 {
				pageIdx = i
				break
			}
		}
	}
	if pageIdx < 0 {
		t.Fatal("could not locate page covering Y=850")
	}
	img := l.Image(pageIdx, 400)
	// Map drawing coords (75, 850) [inside left clip] and (125, 850) [clipped out right half] to pixels.
	parts := l.parts(pageIdx)
	p := parts[0]
	k := float32(400) / l.Paper().Width
	toPx := func(dx, dy float32) (int, int) {
		s := p.scale * k
		return int(s*dx + p.x*k), int(s*(dy-p.top) + p.y*k)
	}
	lx, ly := toPx(75, 850)
	rx, ry := toPx(125, 850)
	leftC := img.RGBAAt(lx, ly)
	rightC := img.RGBAAt(rx, ry)
	if leftC.R < 200 || leftC.G > 40 || leftC.B > 40 {
		t.Fatalf("left half inside SVG clipPath at (%d,%d) = %+v, want red", lx, ly, leftC)
	}
	if rightC.R < 240 || rightC.G < 240 || rightC.B < 240 {
		t.Fatalf("right half outside SVG clipPath at (%d,%d) = %+v, want clipped white", rx, ry, rightC)
	}
}

// A flow's pages end where it costs least: not after a heading, though
// more would fit, nor further up than that takes.
func TestAFlowIsCutWhereItReadsWell(t *testing.T) {
	t.Parallel()
	f := &Flow{End: 190, Breaks: []Break{{End: 40, Start: 45}, {End: 80, Start: 85}, {End: 95, Start: 98, Cost: Keep}, {End: 130, Start: 130, Cost: 3}}}
	cuts := f.cuts(100)
	if len(cuts) != 3 || cuts[0].body != (span{0, 80}) || cuts[1].body != (span{85, 130}) || cuts[2].body != (span{130, 190}) {
		t.Fatalf("cuts = %+v", cuts)
	}
	// Nothing may be cut: the pages are full.
	if cuts := (&Flow{End: 250}).cuts(100); len(cuts) != 3 || cuts[0].body != (span{0, 100}) {
		t.Fatalf("cuts = %+v", cuts)
	}
}

// What is cut is closed at a page's end and headed on the next, within the
// page's height.
func TestWhatIsCutIsHeadedAndClosedAgain(t *testing.T) {
	t.Parallel()
	f := &Flow{End: 300, Heads: []Again{{Top: 0, Bottom: 10, From: 10, To: 300}}, Tails: []Again{{Top: 295, Bottom: 300, From: 10, To: 300}}}
	for y := float32(10); y < 300; y += 10 {
		f.Breaks = append(f.Breaks, Break{End: y, Start: y, Cost: 1})
	}
	cuts := f.cuts(100)
	next := float32(0)
	for i, c := range cuts {
		if c.body.top != next || c.head.tall()+c.body.tall()+c.tail.tall() > 100 {
			t.Fatalf("page %d is %+v", i, c)
		}
		if (c.head.tall() > 0) != (i > 0) || (c.tail.tall() > 0) != (i < len(cuts)-1) {
			t.Fatalf("page %d is %+v", i, c)
		}
		next = c.body.bottom
	}
	if next != 300 {
		t.Fatalf("the pages end at %v", next)
	}
}

// Pages of a color of their own are it to their edges, as written and as
// drawn.
func TestPagesAreTheirGround(t *testing.T) {
	t.Parallel()
	ground := ui.RGBA(0.2, 0, 0.4, 1)
	d := &Drawing{Width: 100, Height: 100, Recorder: NewRecorder()}
	l, err := Lay(d, Options{Page: A4, Ground: ground})
	if err != nil {
		t.Fatal(err)
	}
	img := l.Image(0, 60)
	for _, at := range []image.Point{{}, {X: 30, Y: 40}, {X: 59, Y: img.Bounds().Dy() - 1}} {
		if got := img.RGBAAt(at.X, at.Y); got != (color.RGBA{R: 51, B: 102, A: 255}) {
			t.Errorf("%v is %v", at, got)
		}
	}
	var out bytes.Buffer
	if err := l.Write(&out); err != nil {
		t.Fatal(err)
	}
	written := false
	for _, part := range bytes.Split(out.Bytes(), []byte("stream\n"))[1:] {
		if r, err := zlib.NewReader(bytes.NewReader(part)); err == nil {
			content, _ := io.ReadAll(r)
			written = written || bytes.Contains(content, []byte("0.2 0 0.4 rg"))
		}
	}
	if !written {
		t.Error("the ground is not written")
	}
}

// A page is drawn as it is written: white paper, ink where its text stands,
// within its margins.
func TestAPageIsDrawnAsItPrints(t *testing.T) {
	t.Parallel()
	l, err := Lay(recordLines(120, 400), Options{Page: A4, Foot: func(pages int) *Drawing {
		return recordLines(pages, 400)
	}})
	if err != nil {
		t.Fatal(err)
	}
	img := l.Image(1, 600)
	if b := img.Bounds(); b.Dx() != 600 || b.Dy() != 849 {
		t.Fatalf("drawn %v", b)
	}
	margin := int(A4.Margin*600/A4.Width) - 1
	ink := 0
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			if img.RGBAAt(x, y).R > 128 {
				continue
			}
			ink++
			if x < margin || x > 600-margin || y < margin {
				t.Fatalf("ink in the margin, at %d, %d", x, y)
			}
		}
	}
	if ink < 500 {
		t.Fatalf("%d pixels of ink", ink)
	}
}

// Headings are a reader's outline, each under the one it is in.
func TestHeadingsAreBookmarks(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	flow := &Flow{End: 200, Marks: []Mark{{"A", 1, 0}, {"B", 2, 50}, {"C", 1, 100}}}
	if _, err := Write(&out, recordLines(3, 400), Options{Title: "Tide", Flow: flow}); err != nil {
		t.Fatal(err)
	}
	pdf := out.String()
	for _, want := range []string{"/Type /Outlines", "/Count 3", "<FEFF0042>", "/XYZ null"} {
		if !strings.Contains(pdf, want) {
			t.Errorf("no %q in the PDF", want)
		}
	}
}

// A glyph with no outline, as an emoji, is drawn as its picture.
func TestAColorGlyphIsAPicture(t *testing.T) {
	t.Parallel()
	sys := text.New()
	rec := NewRecorder()
	lay := sys.Layout(text.Params{
		Text:  "🌊",
		Style: text.Style{Size: 20},
		Width: 100,
	})
	rec.DrawText(8, 8, lay, ui.RGBA(0, 0, 0, 1))
	d := &Drawing{Width: 100, Height: 40, Recorder: rec, TextSystem: sys}
	outlined := false
	for _, op := range d.Recorder.Ops() {
		if op.Kind != OpText || op.TextLayout == nil {
			continue
		}
		for li := range op.TextLayout.Lines {
			for _, g := range op.TextLayout.Lines[li].Glyphs {
				if g.Font != nil && len(text.GlyphPath(g.Font, g.ID)) > 0 {
					outlined = true
				}
			}
		}
	}
	if outlined {
		t.Skip("the system's emoji are outlines")
	}
	l, err := Lay(d, Options{})
	if err != nil {
		t.Skipf("the system has no emoji bitmap or outline: %v", err)
	}
	if len(l.pictures) == 0 {
		t.Skip("the system has no emoji")
	}
	colored := false
	img := l.Image(0, 600)
	for i := 0; i < len(img.Pix); i += 4 {
		colored = colored || img.Pix[i] != img.Pix[i+2]
	}
	if !colored {
		t.Fatal("the emoji is not drawn")
	}
}

func TestFlowHardCutInsideGapDoesNotInvertSpan(t *testing.T) {
	t.Parallel()
	// On page 1 (room=100), the break at End=95 needs a 10pt tail (used=105 > 100.5),
	// forcing a hard cut at top=100 that lands inside [End=95, Start=115].
	// Page 2 must skip that break rather than emitting an inverted body span.
	f := &Flow{
		End: 240,
		Tails: []Again{
			{Top: 0, Bottom: 10, From: 0, To: 240},
		},
		Breaks: []Break{
			{End: 95, Start: 115, Cost: 0},
			{End: 180, Start: 185, Cost: 0},
		},
	}
	cuts := f.cuts(100)
	for i, c := range cuts {
		if c.body.bottom <= c.body.top {
			t.Fatalf("page %d has inverted/empty body span: %+v (all cuts: %+v)", i, c, cuts)
		}
	}
	if last := cuts[len(cuts)-1]; last.body.bottom != f.End {
		t.Fatalf("last page ends at %v, want %v (cuts: %+v)", last.body.bottom, f.End, cuts)
	}
}

func TestPartShownExcludesBoundaryTouchingItems(t *testing.T) {
	t.Parallel()
	rec := NewRecorder()
	rec.FillRect(geom.RectF{X: 0, Y: 0, W: 100, H: 10}, ui.RGBA(0, 0, 0, 1))
	rec.FillRect(geom.RectF{X: 0, Y: 12, W: 100, H: 6}, ui.RGBA(0, 0, 0, 1))
	rec.FillRect(geom.RectF{X: 0, Y: 20, W: 100, H: 10}, ui.RGBA(0, 0, 0, 1))
	d := &Drawing{Width: 200, Height: 40, Recorder: rec}
	got := (part{drawing: d, span: span{top: 10, bottom: 20}}).shown()
	if len(got) != 1 || got[0].Rect.Y != 12 {
		t.Fatalf("shown = %+v, want only the overlapping item at Y=12", got)
	}
}

func TestGlyphOutliningSafetyErrorsOnBlankTextAndAllowsEmptyDoc(t *testing.T) {
	t.Parallel()
	noOutlines := func(*text.Font, uint32) []text.PathSeg { return nil }

	// Non-empty non-color text with zero outlines must fail loudly rather than writing a blank PDF.
	if _, err := layWithOutline(recordLines(2, 400), Options{Title: "Blank"}, noOutlines); err == nil {
		t.Fatal("layWithOutline succeeded when visible non-color text produced zero outlines")
	}

	// Empty document (no text ops) must still succeed.
	empty := &Drawing{Width: 400, Height: 200, Recorder: NewRecorder()}
	l, err := layWithOutline(empty, Options{Title: "Empty"}, noOutlines)
	if err != nil {
		t.Fatalf("empty document Lay failed: %v", err)
	}
	var out bytes.Buffer
	if err := l.Write(&out); err != nil {
		t.Fatalf("empty document Write failed: %v", err)
	}
	if !strings.Contains(out.String(), "%PDF-1.7") {
		t.Fatal("empty document did not write valid PDF header")
	}

	// Whitespace-only text must also succeed.
	sys := text.New()
	wsRec := NewRecorder()
	wsRec.DrawText(8, 8, sys.Layout(text.Params{Text: "   ", Style: text.Style{Size: 16}, Width: 200}), ui.RGBA(0, 0, 0, 1))
	wsDoc := &Drawing{Width: 400, Height: 100, Recorder: wsRec, TextSystem: sys}
	if _, err := layWithOutline(wsDoc, Options{}, noOutlines); err != nil {
		t.Fatalf("whitespace-only document Lay failed: %v", err)
	}
}

func TestMultiGlyphClusterAndTrackingKeepExactToUnicodeAndWidths(t *testing.T) {
	t.Parallel()
	fakeFont := &text.Font{Size: 16}
	runes := []rune("a\u0301\u0301")
	lay := &text.Layout{
		Params: text.Params{
			Text:  string(runes),
			Style: text.Style{Size: 16, LetterSpacing: 2},
		},
		Runes: runes,
		Lines: []text.Line{{
			Start: 0,
			End:   len(runes),
			Glyphs: []text.Glyph{
				{Font: fakeFont, ID: 10, Size: 16, X: 0, Advance: 12, Cluster: 0, Runes: 2},
				{Font: fakeFont, ID: 20, Size: 16, X: 10, Advance: 6, Cluster: 0, Runes: 2},
				{Font: fakeFont, ID: 20, Size: 16, X: 16, Advance: 6, Cluster: 2, Runes: 1},
			},
		}},
		Width:  24,
		Height: 20,
	}
	rec := NewRecorder()
	rec.DrawText(0, 16, lay, ui.RGBA(0, 0, 0, 1))
	dr := &Drawing{Width: 100, Height: 40, Recorder: rec}
	stubOutline := func(_ *text.Font, _ uint32) []text.PathSeg {
		return []text.PathSeg{
			{Op: text.PathMove, Pts: [3][2]float32{{0, 0}}},
			{Op: text.PathLine, Pts: [3][2]float32{{4, 0}}},
			{Op: text.PathLine, Pts: [3][2]float32{{4, -8}}},
			{Op: text.PathClose},
		}
	}
	l, err := layWithOutline(dr, Options{Page: A4}, stubOutline)
	if err != nil {
		t.Fatal(err)
	}
	doc := newDocument(l)
	doc.page(l.parts(0))
	fs := doc.fonts[fakeFont]
	if fs == nil || len(fs.subs) != 1 {
		t.Fatalf("unexpected fontSet: %+v", fs)
	}
	sub := fs.subs[0]
	wantTexts := []string{"a\u0301", "", "\u0301"}
	wantWidths := []float32{10, 4, 4}
	if len(sub.texts) != len(wantTexts) {
		t.Fatalf("sub.texts = %#v, want %#v", sub.texts, wantTexts)
	}
	for i := range wantTexts {
		if sub.texts[i] != wantTexts[i] {
			t.Fatalf("sub.texts[%d] = %q, want %q", i, sub.texts[i], wantTexts[i])
		}
		if sub.widths[i] != wantWidths[i] {
			t.Fatalf("sub.widths[%d] = %v, want %v", i, sub.widths[i], wantWidths[i])
		}
	}
	cmap := toUnicode(sub)
	if strings.Count(cmap, "<00610301>") != 1 || !strings.Contains(cmap, "<03> <0301>") || strings.Contains(cmap, "<02>") {
		t.Fatalf("unexpected ToUnicode CMap:\n%s", cmap)
	}
}
