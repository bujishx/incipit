package page

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/engine"
	"github.com/caelyreth/incipit/internal/editor/present"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/page/table"
	"github.com/caelyreth/incipit/internal/ui/pdf"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/ekesti/etch/gfx/svg"
	"github.com/ekesti/etch/gfx/text"
	"github.com/ekesti/etch/ui"
)

// A page prints as a document is read, not as it is written: the same
// blocks, faces and measures, set as print sets them.
//
//   - Notation is not drawn. A heading is its words, a list's items hang
//     from bullets, numbers and boxes in the margin their text steps in by,
//     and code stands on its panel without its fences.
//   - Marks read by their letters: strong is bold, emphasis slanted, what is
//     struck has a line through it, with none of the washes that set them
//     off on a screen.
//   - Lines wrapped are set to the column's both edges, and headings and
//     code are set closer.
//   - Nothing is past what shows: code wraps, a table wider than the column
//     is set smaller, and a picture shows whole, on one page.
//
// Its colors are a theme's own, on the theme's page, or on white paper
// inked darker (Inked).
//
// What a page may be cut at is told with the drawing (flowOf).

const (
	// printIndent is how far a list level or a quote steps in, over the
	// body, with room there for a marker; markerGap sets the marker off the
	// text.
	printIndent = 1.7
	markerGap   = 0.5
	// printHeading and printCode are the line spacing headings and code are
	// set at, at most.
	printHeading = 1.4
	printCode    = 1.5
	// A picture takes at most printFigure of a page's height; one so tall
	// that it would narrow past printFigureLeast of the column, as a long
	// screenshot, may take all of it.
	printFigure, printFigureLeast = 0.6, 0.5
	// printTableLeast is the smallest a wide table's text is set, over its
	// own size.
	printTableLeast = 0.75
)

// What it costs to end a page at each place (pdf.Break), over nothing
// between two blocks.
const (
	// breakItem is between a list's items, breakLead after a line leading
	// into what follows, as one ending in a colon.
	breakItem, breakLead = 1, 20
	// breakLine is within a paragraph, breakAlone where it leaves a line
	// alone on either page.
	breakLine, breakAlone = 3, 60
	// breakCode is within a code block, breakCodeEnd within two lines of
	// its ends, and breakRow between a table's rows.
	breakCode, breakCodeEnd, breakRow = 8, 40, 5
)

// printView is the view a printed page reads its engine through.
const printView uint64 = 1

// printing is a page as it prints.
type printing struct {
	// tall is how much of it a sheet of paper holds, in DIPs.
	tall   float32
	nextID uint64
	images map[*DecodedImage]*pdf.ImageData
}

func (pr *printing) imageData(d *DecodedImage) *pdf.ImageData {
	if pr == nil || d == nil || d.W <= 0 || d.H <= 0 || len(d.RGBA) < d.W*d.H*4 {
		return nil
	}
	if pr.images == nil {
		pr.images = map[*DecodedImage]*pdf.ImageData{}
	}
	if img, ok := pr.images[d]; ok {
		return img
	}
	pr.nextID++
	pix := make([]byte, d.W*d.H*4)
	copy(pix, d.RGBA[:len(pix)])
	img := &pdf.ImageData{
		ID:     pr.nextID,
		W:      d.W,
		H:      d.H,
		Stride: d.W * 4,
		Pix:    pix,
	}
	pr.images[d] = img
	return img
}

// Print lays e's page out as it prints, width DIPs wide and tall on a sheet
// of paper, in the colors and prose given, and returns what it draws as a
// vector drawing (*pdf.Drawing) and where it may be cut (*pdf.Flow): still
// and unfocused, so no caret, hint or guide shows, nothing moving, every
// picture read as it is drawn.
func Print(e *engine.Engine, colors theme.Theme, prose theme.ProseStyle, pictures *Pictures, width, tall float32) (*pdf.Drawing, *pdf.Flow) {
	ed := NewEditor(e, printView)
	defer ed.Close()
	el := NewElement(ed)
	el.focusPending = false
	el.Theme, el.Prose, el.print = colors, prose, &printing{tall: tall}
	if pictures != nil {
		pictures.Sync = true
		el.Pictures = pictures
	}
	_, height := el.Still(width)
	h := float32(math.Ceil(float64(height))) + 1
	rec := pdf.NewRecorder()
	r := text.Rect{W: width, H: h}
	el.viewport = r
	el.paintAt(rec, r, false, time.Time{}, false)
	flow := flowOf(el.Editor.layout)
	return &pdf.Drawing{
		Width:      width,
		Height:     h,
		Recorder:   rec,
		TextSystem: el.textSys(),
	}, &flow
}

// Folios draws the numbers of pages pages, one under another, each centered
// in width DIPs, as the feet of a printed page; nil for a single page,
// which needs none.
func Folios(pages int, colors theme.Theme, prose theme.ProseStyle, width float32) *pdf.Drawing {
	if pages < 2 {
		return nil
	}
	size := prose.FontSize * 0.82
	row := float32(math.Ceil(float64(size * 2)))
	ink := colors.Text.Muted
	sys := text.Shared()
	rec := pdf.NewRecorder()
	for i := range pages {
		lay := shapeRichText(sys, []textSpan{{Text: strconv.Itoa(i + 1), Family: prose.Family, Size: size}},
			text.Style{Family: prose.Family, Size: size}, table.TextShape{})
		w, h := lay.Size()
		paintText(rec, lay, (width-w)/2, row*float32(i)+(row-h)/2, ink)
	}
	return &pdf.Drawing{
		Width:      width,
		Height:     row * float32(pages),
		Recorder:   rec,
		TextSystem: sys,
	}
}

// Inked is t, a light theme, as ink on white paper: text darker than a screen's,
// which lights its own ground, and panels lighter.
func Inked(t theme.Theme) theme.Theme {
	black, white := ui.RGBA(0, 0, 0, 1), ui.RGBA(1, 1, 1, 1)
	t.Surface.Page, t.Surface.Background = white, white
	t.Surface.Inset = components.Blend(t.Surface.Inset, white, 0.5)
	t.Prose.Text = components.Blend(t.Prose.Text, black, 0.45)
	t.Prose.Strong = components.Blend(t.Prose.Strong, black, 0.6)
	t.Text.Muted = components.Blend(t.Text.Muted, black, 0.2)
	return t
}

// printTheme is the page's look as print sets it.
func printTheme(t theme.Theme) present.Theme {
	th := Theme(t)
	th[profile.GroupStrong] = present.Style{Set: present.SetWeight | present.SetColor, Weight: 700, Color: pack(t.Prose.Strong)}
	th[profile.GroupEmphasis] = present.Style{Set: present.SetItalic, Italic: true}
	title := th[profile.GroupHeadings[1]]
	title.Set |= present.SetAfter
	title.After = 1.4
	th[profile.GroupHeadings[1]] = title
	heading := th[profile.GroupHeading]
	heading.Set |= present.SetSpace
	heading.Space = 2.2
	th[profile.GroupHeading] = heading
	code := th[profile.GroupCode]
	code.Set |= present.SetSpace | present.SetAfter
	code.Size, code.Space, code.After = 0.84, 1.3, 1.3
	th[profile.GroupCode] = code
	th[profile.GroupCodeMark] = present.Style{Set: present.SetFont | present.SetBackground | present.SetSize, Font: present.FontMono,
		Size: 0.88, Background: pack(t.Surface.Inset)}
	return th
}

// metrics are m as print steps its lists and quotes in.
func (pr *printing) metrics(m Metrics) Metrics {
	m.Indent, m.ListIndent = m.Body*printIndent, m.Body*printIndent
	return m
}

// text is m as text unit p is set in.
func (pr *printing) text(p *present.Presentation, th present.Theme, m Metrics) Metrics {
	switch {
	case p.Role == "heading":
		m.Spacing = min(m.Spacing, printHeading)
	case th.Resolve([]vocab.Group{p.Group}).Panel:
		m.Spacing = min(m.Spacing, printCode)
	}
	return m
}

// shape is how text unit p's lines are set within shape.
func (pr *printing) shape(p *present.Presentation, shape table.TextShape) table.TextShape {
	switch p.Role {
	case "paragraph", "listitem":
		shape.Justify = true
	case "heading":
		shape.Balance = true
	}
	return shape
}

// figure fits a figure's picture to a column width wide, whole, over its
// caption where it has one.
func (pr *printing) figure(shape profile.Shape, width float32, m Metrics, captioned bool) figureFit {
	pw, ph := float32(shape.Width), float32(shape.Height)
	if pw <= 0 || ph <= 0 {
		pw, ph = width, width*9/16
	}
	tallest := pr.tall - 1
	if tallest <= 0 {
		tallest = width * 2
	}
	if captioned {
		tallest -= captionGap(m) + 2*lineHeight(m, m.Body)
	}
	w := min(pw, width)
	if shape.Span > 0 {
		w = width * float32(shape.Span) / profile.SpanFull
	} else if pr.tall > 0 {
		if most := pr.tall * printFigure; w*ph/pw > most {
			w = max(most*pw/ph, min(w, width*printFigureLeast))
		}
	}
	w = min(w, max(tallest, m.Body)*pw/ph)
	return figureFit{w: w, h: w * ph / pw, shown: 1}
}

// paintMarker draws the marker of an item printed, in the room its text
// steps in by, on its first line: a bullet, by its depth; its number; or a
// task's box.
func (el *Element) paintMarker(p components.VectorPainter, u *unitLayout, ux, uy float32) {
	mark := u.pres.Context.Marker
	if mark == nil || len(u.surfaces) == 0 {
		return
	}
	marker, ok := mark.Data.(profile.Marker)
	lines := u.surfaces[0].layout.Lines()
	if !ok || len(lines) == 0 {
		return
	}
	m := el.Editor.metrics
	base := uy + u.surfaces[0].y + lines[0].Baseline
	end := ux - m.Body*markerGap
	ink := el.Theme.Prose.Text
	if marker.Task != profile.NoTask {
		el.paintTask(p, text.Rect{X: end - m.Body*0.82, Y: base - m.Body*0.76, W: m.Body * 0.82, H: m.Body * 0.82}, marker.Task == profile.TaskDone)
		return
	}
	label := "•"
	switch {
	case marker.Style == profile.Ordered:
		label = strings.TrimSpace(string(marker.Spelling()))
	case u.pres.Context.Depth%2 == 0:
		label = "–"
	}
	sp := span(label, present.Style{Size: 1, Weight: 400}, m)
	lay := shapeRichText(el.textSys(), []textSpan{sp}, text.Style{Family: sp.Family, Size: sp.Size}, table.TextShape{})
	w, _ := lay.Size()
	if ll := lay.Lines(); len(ll) > 0 {
		paintText(p, lay, end-w, base-ll[0].Baseline, ink)
	}
}

// paintTask draws a task's box, ticked where it is done.
func (el *Element) paintTask(p components.VectorPainter, box text.Rect, done bool) {
	line := max(box.W*0.08, 1)
	radius := box.W * 0.18
	ink := el.Theme.Text.Muted
	if !done {
		strokeRect(p, box, ink, radius, line)
		return
	}
	fillRect(p, box, el.Theme.Prose.Text, radius)
	at := func(x, y float32) (float32, float32) { return box.X + box.W*x, box.Y + box.H*y }
	var pb svg.PathBuilder
	pb.MoveTo(at(0.25, 0.53))
	pb.LineTo(at(0.43, 0.70))
	pb.LineTo(at(0.76, 0.32))
	p.StrokePath(svg.WrapPath(pb.Commands()), svg.StrokeStyle{Width: box.W * 0.12}, el.Theme.Surface.Page)
}

// flowOf is where a page laid out may be cut as it prints, the tables'
// headers that go on over their rows, and its headings.
func flowOf(pl *pageLayout) pdf.Flow {
	var f pdf.Flow
	if pl == nil {
		return f
	}
	var above *unitLayout
	for _, u := range pl.units {
		if blank(u) {
			// An empty line parts what is on one page, and starts none.
			continue
		}
		if above != nil {
			f.Breaks = append(f.Breaks, pdf.Break{End: above.y + above.h, Start: u.y, Cost: breakBetween(above, u)})
		}
		f.Breaks = append(f.Breaks, breaksWithin(u)...)
		if u.pres.Role == "heading" {
			f.Marks = append(f.Marks, pdf.Mark{Title: u.pres.Node.Text(), Level: u.pres.Level, Y: u.y})
		}
		if u.table != nil {
			if tops := u.table.Rows(); u.table.Header() && len(tops) > 1 {
				f.Heads = append(f.Heads, pdf.Again{Top: u.y + tops[0], Bottom: u.y + tops[1],
					From: u.y + tops[1], To: u.y + u.h})
			}
		}
		if edge := edgeOf(u); edge > 0 {
			// What is cut ends and goes on within its frame: its foot's edge
			// closes it, and its top's opens it where no header does.
			top, bottom := u.y, u.y+u.h
			f.Tails = append(f.Tails, pdf.Again{Top: bottom - edge, Bottom: bottom, From: top + edge, To: bottom})
			if u.table == nil {
				f.Heads = append(f.Heads, pdf.Again{Top: top, Bottom: top + edge, From: top + edge, To: bottom})
			}
		}
		above, f.End = u, u.y+u.h
	}
	return f
}

// gap is the room between two units, in gaps, as gapBetween tells it but
// for lists: their first items stand off what is above as a paragraph does,
// and a list off another of a different kind.
func (pr *printing) gap(above, p *present.Presentation, gap float32) float32 {
	if p.Context.Marker == nil {
		return gap
	}
	was := above.Context.Marker
	if above.Context.Depth == 0 {
		return max(gap, 0.8)
	}
	if was != nil && above.Context.Depth == p.Context.Depth {
		a, _ := was.Data.(profile.Marker)
		b, _ := p.Context.Marker.Data.(profile.Marker)
		if a.Style != b.Style || (a.Task == profile.NoTask) != (b.Task == profile.NoTask) {
			return max(gap, 0.8)
		}
	}
	return gap
}

// edgeOf is how deep the edge of a unit's frame is, clear of its text: a
// code block's panel's, or a table's; 0 where it has none.
func edgeOf(u *unitLayout) float32 {
	switch {
	case u.table != nil:
		return u.frame
	case u.kind == nil && len(u.surfaces) > 0:
		return u.surfaces[0].inset
	}
	return 0
}

// paintQuotes draws a bar by each quote u is in, where the quote stands in
// the lists and quotes around it.
func (el *Element) paintQuotes(p components.VectorPainter, u *unitLayout, ox, uy float32) {
	m := el.Editor.metrics
	r := el.Editor.Engine.Snapshot()
	var around []doc.Kind
	for id := u.pres.Unit; ; {
		parent, _, _, ok := vocab.Index(r, id)
		if !ok {
			break
		}
		if n, ok := r.Node(parent); ok && (n.Kind() == profile.Quote || n.Kind() == profile.List) {
			around = append(around, n.Kind())
		}
		id = parent
	}
	x := ox
	for _, k := range slices.Backward(around) {
		if k == profile.Quote {
			fillRect(p, text.Rect{X: x + m.Indent*0.3, Y: uy - m.Gap/2, W: 2, H: u.h + m.Gap}, el.Theme.Prose.Subtle, 1)
		}
		x += m.Indent
	}
}

// blank reports a text unit with nothing in it to print.
func blank(u *unitLayout) bool {
	return u.kind == nil && u.pres.Context.Marker == nil && u.pres.Kind != profile.Code &&
		strings.TrimSpace(u.pres.Node.Text()) == ""
}

// breakBetween is the cost of a page ending between two units.
func breakBetween(above, u *unitLayout) float32 {
	if above.pres.Role == "heading" {
		return pdf.Keep
	}
	if u.pres.Context.Marker != nil && u.pres.Context.Depth > 0 && above.pres.Context.Depth > 0 {
		return breakItem
	}
	if txt := strings.TrimSpace(above.pres.Node.Text()); above.kind == nil && u.pres.Role != "heading" &&
		(strings.HasSuffix(txt, ":") || strings.HasSuffix(txt, "：")) {
		return breakLead
	}
	return 0
}

// breaksWithin are the places a page may end within a unit: between a
// text's lines, and a table's rows.
func breaksWithin(u *unitLayout) []pdf.Break {
	var out []pdf.Break
	if u.table != nil {
		tops := u.table.Rows()
		for r := 1; r < len(tops); r++ {
			cost := float32(breakRow)
			if r == 1 && u.table.Header() {
				cost = pdf.Keep
			}
			// Short of the line between them, which the next page has.
			out = append(out, pdf.Break{End: u.y + tops[r] - 1, Start: u.y + tops[r], Cost: cost})
		}
		return out
	}
	if u.kind != nil || len(u.surfaces) == 0 || u.pres.Role == "heading" {
		return nil
	}
	s := u.surfaces[0]
	lines := s.layout.Lines()
	for i := 1; i < len(lines); i++ {
		cost, ends := float32(breakLine), min(i, len(lines)-i)
		switch {
		case u.pres.Kind == profile.Code && ends <= 2:
			cost = breakCodeEnd
		case u.pres.Kind == profile.Code:
			cost = breakCode
		case ends == 1:
			cost = breakAlone
		}
		y := u.y + s.y + lines[i].Rect.Y
		out = append(out, pdf.Break{End: y, Start: y, Cost: cost})
	}
	return out
}
