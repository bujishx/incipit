package page

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/app/manifest"
	"github.com/caelyreth/incipit/internal/app/markdown"
	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/engine"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
	"github.com/caelyreth/incipit/internal/ui/pdf"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/ekesti/etch/gfx/geom"
)

// printed is a page of what source spells, printed 700 DIPs wide, 1080 to
// a sheet, after the intents given.
func printed(t *testing.T, source string, pictures *Pictures, then ...vocab.Intent) (*pdf.Drawing, *pdf.Flow) {
	t.Helper()
	prog, err := manifest.Compile(nil, true)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := profile.EmptyPage(1, 7, doc.NewInterner())
	if err != nil {
		t.Fatal(err)
	}
	e := engine.New(snap, prog, engine.Options{})
	e.OpenView(printView)
	slice, _ := markdown.Parse(source)
	at := time.Unix(100, 0)
	for _, in := range append([]vocab.Intent{vocab.Paste{Slice: slice, Text: source}}, then...) {
		at = at.Add(time.Second)
		if _, err := e.Do(printView, vocab.Input{Intent: in, At: at}); err != nil {
			t.Fatal(err)
		}
	}
	settings := theme.DefaultSettings()
	settings.Appearance = theme.Daybreak
	return Print(e, Inked(settings.Semantic()), settings.Prose(), pictures, 700, 1080)
}

// spelled is what a drawing's glyphs spell, each item's on a line.
func spelled(d *pdf.Drawing) string {
	var b strings.Builder
	for _, op := range d.Recorder.Ops() {
		if op.Kind != pdf.OpText || op.TextLayout == nil {
			continue
		}
		lay := op.TextLayout
		for li := range lay.Lines {
			line := &lay.Lines[li]
			for gi := range line.Glyphs {
				g := line.Glyphs[gi]
				if g.Object || g.Font == nil {
					continue
				}
				cl := line.GlyphCluster(g)
				col := op.Color
				for _, sp := range op.TextColorSpans {
					if cl >= sp.Start && cl < sp.End {
						col = sp.Color
						break
					}
					if sp.Start > cl {
						break
					}
				}
				if _, _, _, a := col.RGBA(); a <= 0 {
					continue
				}
				if cl >= 0 && cl < len(lay.Runes) && g.Runes > 0 {
					end := min(cl+g.Runes, len(lay.Runes))
					b.WriteString(string(lay.Runes[cl:end]))
				}
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// right is how far right a drawing's glyphs reach.
func right(d *pdf.Drawing) float32 {
	var x float32
	for _, op := range d.Recorder.Ops() {
		if op.Kind != pdf.OpText || op.TextLayout == nil {
			continue
		}
		lay := op.TextLayout
		for li := range lay.Lines {
			line := &lay.Lines[li]
			for gi := range line.Glyphs {
				g := line.Glyphs[gi]
				if g.Object || g.Font == nil {
					continue
				}
				cl := line.GlyphCluster(g)
				if cl >= 0 && cl < len(lay.Runes) && g.Runes > 0 {
					end := min(cl+g.Runes, len(lay.Runes))
					if strings.TrimSpace(string(lay.Runes[cl:end])) == "" {
						continue
					}
				}
				gx := op.TextPos[0] + g.X + g.Advance
				if op.State.Transform != geom.Identity() {
					gx, _ = op.State.Transform.Apply(gx, op.TextPos[1]+line.GlyphY(g))
				}
				x = max(x, gx)
			}
		}
	}
	return x
}

// A page prints as what it shows, still: its text as glyphs, every
// block in its place, and no caret.
func TestAPagePrintsWhatItShows(t *testing.T) {
	t.Parallel()
	prog, err := manifest.Compile(nil, true)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := profile.EmptyPage(1, 7, doc.NewInterner())
	if err != nil {
		t.Fatal(err)
	}
	e := engine.New(snap, prog, engine.Options{})
	e.OpenView(printView)
	at := time.Unix(100, 0)
	do := func(in vocab.Intent) {
		at = at.Add(time.Second)
		if _, err := e.Do(printView, vocab.Input{Intent: in, At: at}); err != nil {
			t.Fatal(err)
		}
	}
	// Typed, as a writer would, so the Markdown rules make the blocks.
	lines := []string{"# The tide", "Plain *emphasis* and **bold** with `code` and $x^2+y^2=z^2$ inline.",
		"- one", "two", "\t", "", "> a quote", ""}
	for i := range 30 {
		lines = append(lines, "A paragraph that goes on long enough to wrap across the width of the page, number "+strings.Repeat("x", i%5+1)+".")
	}
	for _, line := range lines {
		if line == "\t" {
			do(vocab.Break{})
			continue
		}
		for _, r := range line {
			do(vocab.Type{Text: string(r)})
		}
		do(vocab.Break{})
	}
	settings := theme.DefaultSettings()
	settings.Appearance = theme.Daybreak
	d, flow := Print(e, settings.Semantic(), settings.Prose(), nil, 700, 900)
	glyphs := d.Recorder.GlyphOutlineCount()
	if glyphs < 2000 || d.Height < 1000 {
		t.Fatalf("%d glyphs over %v", glyphs, d.Height)
	}
	if len(flow.Marks) == 0 || flow.Marks[0].Title != "The tide" {
		t.Fatalf("unexpected flow marks: %+v", flow.Marks)
	}
	var out bytes.Buffer
	if _, err := pdf.Write(&out, d, pdf.Options{
		Title: "The tide",
		Flow:  flow,
		Foot:  func(pages int) *pdf.Drawing { return Folios(pages, settings.Semantic(), settings.Prose(), 700) },
	}); err != nil {
		t.Fatal(err)
	}
	if dir := os.Getenv("INCIPIT_PDF_OUT"); dir != "" {
		os.WriteFile(dir+"/page.pdf", out.Bytes(), 0o644)
	}
}

// Print has no notation: a heading is its words, an item hangs from a
// marker, code stands without its fences.
func TestAPagePrintsWithoutItsNotation(t *testing.T) {
	t.Parallel()
	d, flow := printed(t, "## Ebb **and** flow\n\n- bullet\n- [x] done\n\n1. first\n\n```go\nreturn\n```\n", nil)
	got := spelled(d)
	for _, sign := range []string{"#", "*", "`", "[x]", "- "} {
		if strings.Contains(got, sign) {
			t.Errorf("%q is printed in %q", sign, got)
		}
	}
	for _, want := range []string{"Ebb and flow", "bullet", "•", "1.", "done", "return"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is not printed in %q", want, got)
		}
	}
	if len(flow.Marks) != 1 || flow.Marks[0].Title != "Ebb and flow" || flow.Marks[0].Level != 2 {
		t.Errorf("marks = %+v", flow.Marks)
	}
}

// Paper does not scroll: a long line of code wraps, and a table of many
// columns is set to fit.
func TestPrintKeepsWithinTheColumn(t *testing.T) {
	t.Parallel()
	row := func(cell string) string { return "|" + strings.Repeat(" "+cell+" |", 12) + "\n" }
	for name, source := range map[string]string{
		"code":  "```\n" + strings.Repeat("a_long_line_of_code ", 20) + "\n```\n",
		"table": row("head") + row("---") + row("words in a cell"),
	} {
		d, _ := printed(t, source, nil)
		if x := right(d); x > 700 {
			t.Errorf("%s reaches %v", name, x)
		}
	}
}

// A picture prints whole, however tall, on one page.
func TestAPicturePrintsWhole(t *testing.T) {
	t.Parallel()
	img := image.NewRGBA(image.Rect(0, 0, 300, 2400))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	img.SetRGBA(0, 0, color.RGBA{A: 255})
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	pictures := &Pictures{Read: func(string) ([]byte, error) { return data.Bytes(), nil }}
	d, flow := printed(t, "Before.", pictures, profile.PlaceFigures{Pictures: []profile.Picture{{Media: "tall", Width: 300, Height: 2400}}})
	for _, op := range d.Recorder.Ops() {
		if op.Kind != pdf.OpImage {
			continue
		}
		imgData := op.ImageData
		if imgData == nil {
			t.Fatalf("recorded image op missing ImageData: %+v", op)
		}
		// Every pixel of it, scaled onto one page.
		srcH := op.UV.H * float64(imgData.H)
		drawnH := float32(op.Rect.H) * op.State.Transform[3]
		if imgData.H != 2400 || (op.UV.H != 0 && srcH != 2400) || drawnH > 1080 {
			t.Fatalf("%d pixels drawn in %+v (UV=%+v) under %+v", imgData.H, op.Rect, op.UV, op.State.Transform)
		}
		l, err := pdf.Lay(d, pdf.Options{Page: pdf.Page{Width: 700, Height: 1080}, Flow: flow})
		if err != nil || l.Pages() != 2 {
			t.Fatalf("%d pages: %v", l.Pages(), err)
		}
		return
	}
	t.Fatal("no picture is printed")
}

// A page is not cut between a heading and its text, nor a table's header
// and its rows.
func TestPrintKeepsWhatBelongsTogether(t *testing.T) {
	t.Parallel()
	var rows strings.Builder
	for i := range 4 {
		fmt.Fprintf(&rows, "| %d | %d |\n", i, i)
	}
	_, flow := printed(t, "Before.\n\n# Head\n\nText.\n\n| a | b |\n|---|---|\n"+rows.String(), nil)
	kept := 0
	for _, b := range flow.Breaks {
		if b.Cost >= pdf.Keep {
			kept++
		}
	}
	if kept != 2 || len(flow.Heads) != 1 || len(flow.Tails) != 1 {
		t.Fatalf("%d kept, %d heads, %d tails in %+v", kept, len(flow.Heads), len(flow.Tails), flow)
	}
}
