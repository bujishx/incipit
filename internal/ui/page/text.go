package page

import (
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/page/table"
	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/gfx/svg"
	"github.com/ekesti/etch/gfx/text"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

func (el *Element) textSys() *text.System {
	if el != nil && el.textSystem != nil {
		return el.textSystem
	}
	return text.Shared()
}

func (el *Element) scaleFactor() float32 {
	if el != nil && el.scale > 0 {
		return el.scale
	}
	return 1
}

// rectF converts a float32 text.Rect to Etch's geom.RectF.
func rectF(r text.Rect) geom.RectF {
	return geom.RectF{X: float64(r.X), Y: float64(r.Y), W: float64(r.W), H: float64(r.H)}
}

func fillRect(p components.VectorPainter, r text.Rect, col ui.Color, radius float32) {
	if col.Premul()[3] <= 0 || r.W <= 0 || r.H <= 0 {
		return
	}
	if radius > 0 {
		p.FillRoundedRect(rectF(r), [4]float32{radius, radius, radius, radius}, col)
		return
	}
	p.FillRect(rectF(r), col)
}

func strokeRect(p components.VectorPainter, r text.Rect, col ui.Color, radius, width float32) {
	if col.Premul()[3] <= 0 || width <= 0 {
		return
	}
	p.Border(rectF(r), [4]float32{radius, radius, radius, radius}, width, col)
}

func clipRect(p components.VectorPainter, r text.Rect, radius float32, fn func()) {
	if radius > 0 {
		p.PushRoundedClip(rectF(r), [4]float32{radius, radius, radius, radius})
	} else {
		p.PushClip(rectF(r))
	}
	fn()
	p.PopClip()
}

func paintIcon(p components.VectorPainter, doc *svg.Doc, r text.Rect, tint ui.Color) {
	if doc == nil {
		return
	}
	c := tint.Premul()
	p.DrawSVG(doc, rectF(r), svg.DrawOptions{CurrentColor: c, HasOverride: true, OverrideColor: c})
}

func strokePolyline(p components.VectorPainter, pts [][2]float32, width float32, col ui.Color) {
	if len(pts) < 2 || col.Premul()[3] <= 0 || width <= 0 {
		return
	}
	var pb svg.PathBuilder
	pb.MoveTo(pts[0][0], pts[0][1])
	for _, pt := range pts[1:] {
		pb.LineTo(pt[0], pt[1])
	}
	p.StrokePath(svg.WrapPath(pb.Commands()), svg.StrokeStyle{Width: width}, col)
}

// textSpan is a span input to shapeRichText.
type textSpan struct {
	Text          string
	Family        string
	Size          float32
	Weight        int
	Italic        bool
	Strikethrough bool
	ObjectWidth   float32
	ObjectHeight  float32
	ObjectDescent float32
}

// textLine mirrors MyGo's ui.TextLine with UTF-16 line Start/End offsets and Rect.
type textLine struct {
	Rect     text.Rect
	Baseline float32
	Ascent   float32
	Descent  float32
	Start    int
	End      int
}

// textObject describes an inline object box laid out inside a textLayout.
type textObject struct {
	Rect text.Rect
}

type objSpanSpec struct {
	cluster int
	height  float32
	descent float32
}

// textLayout wraps Etch's rune-indexed *text.Layout for UTF-16 editor indexing,
// cached dimensions, inline object bounds, and lazy release/reshape (release.go).
type textLayout struct {
	sys      *text.System
	params   text.Params
	raw      string
	spans    []text.Span
	objSpecs []objSpanSpec
	u16Len   int
	runeLen  int
	isBMP    bool
	w, h     float32
	laid     *text.Layout
	lines    []textLine
	objects  []textObject
}

func shapeRichText(sys *text.System, spans []textSpan, base text.Style, shape table.TextShape) *textLayout {
	if sys == nil {
		sys = text.Shared()
	}
	var sb strings.Builder
	totalBytes := 0
	for i := range spans {
		totalBytes += len(spans[i].Text)
	}
	sb.Grow(totalBytes)

	tspans := make([]text.Span, 0, len(spans))
	var objSpecs []objSpanSpec
	runePos := 0
	u16Pos := 0
	for _, sp := range spans {
		rc := utf8.RuneCountInString(sp.Text)
		uc := utf16Len(sp.Text)
		sb.WriteString(sp.Text)
		if sp.ObjectWidth > 0 {
			objSpecs = append(objSpecs, objSpanSpec{
				cluster: runePos,
				height:  sp.ObjectHeight,
				descent: sp.ObjectDescent,
			})
		}
		runePos += rc
		u16Pos += uc
		if sp.Text != "" || len(spans) == 1 {
			fs := text.StyleNormal
			if sp.Italic {
				fs = text.StyleItalic
			}
			tspans = append(tspans, text.Span{
				End:           runePos,
				Family:        sp.Family,
				Size:          sp.Size,
				Weight:        sp.Weight,
				FontStyle:     fs,
				ObjectWidth:   sp.ObjectWidth,
				ObjectHeight:  sp.ObjectHeight,
				ObjectDescent: sp.ObjectDescent,
			})
		}
	}
	params := text.Params{
		Text:         sb.String(),
		Style:        base,
		Width:        shape.Width,
		NoWrap:       shape.Width <= 0,
		Align:        shape.Align,
		NoBreakWords: shape.NoBreakWords,
		KeepSpaces:   true,
		Justify:      shape.Justify,
		Balance:      shape.Balance,
	}
	if len(tspans) > 0 && runePos > 0 {
		params.Spans = tspans
	}
	laid := sys.Layout(params)
	tl := &textLayout{
		sys:      sys,
		params:   params,
		raw:      params.Text,
		spans:    tspans,
		objSpecs: objSpecs,
		u16Len:   u16Pos,
		runeLen:  runePos,
		isBMP:    u16Pos == runePos,
		w:        laid.Width,
		h:        laid.Height,
		laid:     laid,
	}
	return tl
}

func (tl *textLayout) ensure() *text.Layout {
	if tl == nil {
		return nil
	}
	if tl.laid == nil {
		tl.laid = tl.sys.Layout(tl.params)
		tl.lines = nil
		tl.objects = nil
	}
	return tl.laid
}

// Release releases the underlying shaped glyph runs while keeping measured bounds.
func (tl *textLayout) Release() {
	if tl == nil {
		return
	}
	tl.laid = nil
	tl.lines = nil
	tl.objects = nil
}

// Shaped reports whether the glyph layout is currently materialized.
func (tl *textLayout) Shaped() bool {
	return tl != nil && tl.laid != nil
}

func (tl *textLayout) Size() (float32, float32) {
	if tl == nil {
		return 0, 0
	}
	return tl.w, tl.h
}

func (tl *textLayout) u16ToRune(u int) int {
	if tl == nil || u <= 0 {
		return 0
	}
	if tl.isBMP {
		return min(u, tl.runeLen)
	}
	if u >= tl.u16Len {
		return tl.runeLen
	}
	rIdx, n := 0, 0
	for _, r := range tl.raw {
		if n >= u {
			return rIdx
		}
		n += utf16.RuneLen(r)
		rIdx++
	}
	return tl.runeLen
}

func (tl *textLayout) runeToU16(rIdx int) int {
	if tl == nil || rIdx <= 0 {
		return 0
	}
	if tl.isBMP {
		return min(rIdx, tl.u16Len)
	}
	if rIdx >= tl.runeLen {
		return tl.u16Len
	}
	cur, n := 0, 0
	for _, r := range tl.raw {
		if cur >= rIdx {
			return n
		}
		n += utf16.RuneLen(r)
		cur++
	}
	return tl.u16Len
}

func (tl *textLayout) Lines() []textLine {
	if tl == nil {
		return nil
	}
	l := tl.ensure()
	if tl.lines != nil && len(tl.lines) == len(l.Lines) {
		return tl.lines
	}
	out := make([]textLine, len(l.Lines))
	for i := range l.Lines {
		ln := &l.Lines[i]
		out[i] = textLine{
			Rect:     text.Rect{X: ln.X, Y: ln.Y, W: ln.Width, H: ln.Height},
			Baseline: ln.Baseline,
			Ascent:   ln.Ascent,
			Descent:  ln.Descent,
			Start:    tl.runeToU16(ln.Start),
			End:      tl.runeToU16(ln.End),
		}
	}
	tl.lines = out
	return out
}

func (tl *textLayout) Caret(u int) text.Rect {
	if tl == nil {
		return text.Rect{}
	}
	x, y, h := tl.ensure().Caret(tl.u16ToRune(u))
	return text.Rect{X: x, Y: y, H: h}
}

func (tl *textLayout) CaretAt(pos text.CaretPosition) text.Rect {
	if tl == nil {
		return text.Rect{}
	}
	x, y, h := tl.ensure().CaretAt(pos)
	return text.Rect{X: x, Y: y, H: h}
}

func (tl *textLayout) PositionAt(pt components.PtF) text.CaretPosition {
	if tl == nil {
		return text.CaretPosition{}
	}
	return tl.ensure().PositionAt(pt.X, pt.Y)
}

func (tl *textLayout) IndexAt(pt components.PtF) int {
	if tl == nil {
		return 0
	}
	return tl.runeToU16(tl.ensure().IndexAt(pt.X, pt.Y))
}

func (tl *textLayout) SelectionRects(r input.TextRange) []text.Rect {
	if tl == nil {
		return nil
	}
	return tl.ensure().Selection(tl.u16ToRune(r.Start), tl.u16ToRune(r.End))
}

func (tl *textLayout) Objects() []textObject {
	if tl == nil || len(tl.objSpecs) == 0 {
		return nil
	}
	l := tl.ensure()
	if tl.objects != nil {
		return tl.objects
	}
	out := make([]textObject, 0, len(tl.objSpecs))
	for li := range l.Lines {
		ln := &l.Lines[li]
		for _, g := range ln.Glyphs {
			if !g.Object {
				continue
			}
			cl := ln.GlyphCluster(g)
			var h, d float32
			for _, sp := range tl.objSpecs {
				if sp.cluster == cl {
					h, d = sp.height, sp.descent
					break
				}
			}
			if h == 0 && d == 0 {
				h = ln.Ascent
				d = ln.Descent
			}
			y := ln.GlyphY(g) - h
			out = append(out, textObject{
				Rect: text.Rect{X: g.X, Y: y, W: g.Advance, H: max(h+d, 1)},
			})
		}
	}
	tl.objects = out
	return out
}

func longestLineTL(l *textLayout) float32 {
	if l == nil {
		return 0
	}
	var w float32
	for _, ln := range l.Lines() {
		w = max(w, ln.Rect.W)
	}
	return w
}

// paintText draws a caller-owned layout at its logical origin, which stays
// shared with decorations and input geometry. The text system draws the
// line as one run at any fractional origin.
func paintText(p components.VectorPainter, layout *textLayout, x, y float32, ink ui.Color) {
	if p == nil || layout == nil || ink.Premul()[3] <= 0 {
		return
	}
	p.DrawText(x, y, layout.ensure(), ink)
}

// paintSurfaceTextColors resolves per-segment colors into a caller scratch buffer
// and draws the surface's layout with VectorPainter.DrawTextColored.
func (el *Element) paintSurfaceText(p components.VectorPainter, s *surfaceLayout, x, y float32, ink ui.Color, spanColors []ui.Color) {
	if p == nil || s == nil || s.layout == nil {
		return
	}
	laid := s.layout.ensure()
	spans := el.colorSpans[:0]
	for i, sg := range s.segs {
		if i >= len(spanColors) {
			break
		}
		c := spanColors[i]
		var pc ui.Color
		switch {
		case c == invisible:
			pc = ui.Transparent()
		case c.IsZero():
			continue
		default:
			pc = c
		}
		r0, r1 := s.layout.u16ToRune(sg.u0), s.layout.u16ToRune(sg.u1)
		if r1 <= r0 {
			continue
		}
		if n := len(spans); n > 0 && spans[n-1].End == r0 && spans[n-1].Color == pc {
			spans[n-1].End = r1
		} else {
			spans = append(spans, ui.TextColorSpan{Start: r0, End: r1, Color: pc})
		}
	}
	el.colorSpans = spans
	if len(spans) == 0 {
		p.DrawText(x, y, laid, ink)
		return
	}
	p.DrawTextColored(x, y, laid, ink, spans)
}
