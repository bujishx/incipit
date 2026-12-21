package page

import (
	"math"
	"time"

	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/motion"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/gfx/text"
	"ekesti.dev/etch/ui"
)

func textRect(r geom.RectF) text.Rect {
	return text.Rect{X: float32(r.X), Y: float32(r.Y), W: float32(r.W), H: float32(r.H)}
}

func rectFs(rs []text.Rect) []geom.RectF {
	if len(rs) == 0 {
		return nil
	}
	out := make([]geom.RectF, len(rs))
	for i, r := range rs {
		out[i] = rectF(r)
	}
	return out
}

func (el *Element) paint(p components.VectorPainter, r text.Rect, focused bool) {
	el.paintAt(p, r, focused, el.viewFrameNow(), !el.reduceMotionActive())
}

func (el *Element) paintAt(p components.VectorPainter, r text.Rect, focused bool, now time.Time, animate bool) {
	ed := el.Editor
	pl := ed.layout
	if pl == nil {
		return
	}
	// What moves with time steps at the paint's own time: a frame that
	// paints again without building the view moves it on.
	el.animating = false
	el.focused, el.paintNow, el.frameNow, el.animate = focused, now, now, animate
	// Every unit's motion steps at the paint's time, and what the page
	// asks of its layouts lays it out again.
	el.springs.begin(now, animate)
	el.near = el.nearAt(el.toPage(el.pointer.X, el.pointer.Y))
	el.hotKey = el.hot()
	el.step()
	pl = ed.layout
	el.settleRooms(pl, now, true, animate)
	if el.roomsMoving {
		el.animating = true
	}
	if el.acrossMoving = el.settle(pl, true); el.acrossMoving {
		el.animating = true
	}
	if el.stepGestureScroll(pl, now) {
		el.animating = true
	}
	if el.viewMoving = el.stepViewport(now, animate); el.viewMoving {
		el.animating = true
	}
	// The page laid out near the view, scrolled toward a sketch's band, is
	// laid out again around where it now stands (window.go).
	if el.leftBand() {
		pl = el.relayout()
		el.settleRooms(pl, now, true, animate)
		if g := el.textGesture(); g != nil && g.moved {
			g.syncPage()
		}
	}
	el.previewGesture(pl)
	if !el.glide.Moving() {
		el.revealing = false
		el.scrollUnit = 0
	}
	t := el.Theme
	ox, oy := r.X+el.column, r.Y+el.Top-el.offset()
	if s := el.scaleFactor(); s > 0 {
		ox = float32(math.Floor(float64(ox*s)+0.5)) / s
		if !el.animating {
			oy = float32(math.Floor(float64(oy*s)+0.5)) / s
		}
	}
	top, bottom := r.Y, r.Y+r.H
	m := ed.metrics
	paints := el.shownPaints(pl)
	// In layers, the same for every surface: what units draw and the
	// panels their surfaces stand on, then every decoration and the
	// selection over them, then the surfaces' text over those.
	shown := el.shownUnits[:0]
	el.shownSurfacesBuf = el.shownSurfacesBuf[:0]
	// What left the page goes beneath what stays, as it was kept.
	for _, l := range el.left {
		el.paintLeft(p, l, ox, oy, top, bottom)
	}
	for _, u := range pl.units {
		uy := oy + u.y
		if uy > bottom || uy+u.h < top {
			continue
		}
		ux := ox + u.x
		if el.print != nil {
			el.paintMarker(p, u, ux, uy)
			el.paintQuotes(p, u, ox, uy)
		}
		// Quote bars, one per quote level.
		for q := 0; q < u.pres.Context.Quotes && el.print == nil; q++ {
			bx := ox + listIndent(u.pres.Context.Indent, m) + float32(q)*m.Indent + m.Indent*0.3
			fillRect(p, text.Rect{X: bx, Y: uy - m.Gap/2, W: 2, H: u.h + m.Gap}, t.Prose.Subtle, 1)
		}
		// A text unit's panel shows whole; an object's as strongly as it
		// draws it.
		panel := float32(1)
		if u.kind != nil {
			panel = u.kind.paint(el, p, u, ux, uy)
		}
		start := len(el.shownSurfacesBuf)
		el.appendShownSurfaces(u, panel)
		surfaces := el.shownSurfacesBuf[start:len(el.shownSurfacesBuf)]
		su := shownUnit{u: u, ux: ux, uy: uy, surfaces: surfaces}
		// A panel stands whole around what its unit shows of its text.
		hasPanel := false
		for _, ss := range su.surfaces {
			if ss.panel {
				hasPanel = true
				break
			}
		}
		if hasPanel {
		clipRect(p, el.unitRoom(u, ox, uy), 0, func() {
			for _, ss := range su.surfaces {
				if ss.panel {
					el.paintPanel(p, ss.s, ux, uy)
				}
			}
		})
		}
		shown = append(shown, su)
	}
	el.shownUnits = shown
	if el.stepSuggestion(pl, focused, now, animate) {
		el.animating = true
	}
	el.paintDecos(p, pl, paints, ox, oy, top, bottom, now, animate)
	// The selection's text glides beneath the text; a drag and sideways
	// scrolling place it directly, so it follows the pointer and scrolled
	// text and glides on from there. What else it covers is painted as every
	// paint is.
	acrossChanged := el.acrossDirty
	el.acrossDirty = false
	rows := el.selection.Step(rectFs(selectionRows(pl, paints)), now, selectionFollow, animate && el.textGesture() == nil && !acrossChanged)
	if el.selection.Moving() {
		el.animating = true
	}
	wash := t.Prose.Selection.ScaleAlpha(el.selection.Opacity())
	for _, row := range rows {
		if clippedRow, ok := clipSelectionRow(pl, textRect(row)); ok {
			fillRect(p, text.Rect{X: ox + clippedRow.X, Y: oy + clippedRow.Y, W: clippedRow.W, H: clippedRow.H}, wash, 2)
		}
	}
	el.paintDecoLines(p, ox, oy, now, animate)
	for _, su := range shown {
		el.clipUnit(p, su.u, ox, su.uy, func() {
			for _, ss := range su.surfaces {
				el.paintSurface(p, ss.s, su.ux, su.uy, ss.panel, ss.a)
			}
			if su.u.kind != nil {
				su.u.kind.over(el, p, su.u, su.ux, su.uy)
			}
		})
		if su.u.fade < 0.999 {
			// A unit coming in fades in, with all it draws.
			el.veil(p, el.unitArea(su.u, ox, su.uy), su.u.fade)
		}
	}
	el.paintOutlines(p, ox, oy, now, animate)
	for _, u := range pl.units {
		if u.kind != nil && u.kind.chrome(el, p, u, ox, oy) {
			el.animating = true
		}
	}
	el.stepGuides(pl, focused)
	if el.springs.end() {
		el.animating = true
	}
	el.forget(pl)
	if !el.still {
		releaseFar(pl, oy, top, bottom)
	}
	if el.paintDrop(p, ox, oy, m, now, animate) {
		el.animating = true
	}
	el.paintSuggestionHint(p, r, ox, oy, focused)
	el.paintGuides(p, r, ox, oy)
}

func clipSelectionRow(pl *pageLayout, row text.Rect) (text.Rect, bool) {
	if pl == nil {
		return row, true
	}
	u, _ := pl.unitAtY(row.Y + row.H/2)
	if u == nil || row.Y+row.H <= u.y || row.Y >= u.bottom() {
		return row, true
	}
	return clipRectX(u, row)
}

func (el *Element) paintSuggestionHint(p components.VectorPainter, view text.Rect, ox, oy float32, focused bool) {
	ed := el.Editor
	if ed == nil || ed.layout == nil {
		return
	}
	scale := el.UIFontSize
	if scale <= 0 {
		scale = theme.DefaultUIFontSize
	}
	style := components.KeycapStyle(el.Theme, scale, true).WithTextSystem(el.textSys())
	style.Ink = el.Theme.Text.Muted
	keys := el.acceptKeys()
	if len(keys) == 0 {
		return
	}
	_, width := style.Widths(keys)
	paintCap := func(left, top, alpha float32) {
		if alpha <= 0.001 {
			return
		}
		left = max(min(left, view.X+view.W-width-2), view.X)
		top = max(min(top, view.Y+view.H-style.Height-2), view.Y)
		style.Paint(p, keys, left, top, alpha)
	}
	if lv := el.sugg.leaving; lv != nil && lv.alpha > 0.004 {
		ink := styleColor(ed.theme.Resolve(lv.groups))
		if ink == (ui.Color{}) {
			ink = el.Theme.Text.Muted
		}
		paintText(p, lv.shaped, ox+lv.textX, oy+lv.textY, ink.ScaleAlpha(lv.alpha))
		paintCap(ox+lv.tabX, oy+lv.tabMidY-style.Height/2, lv.alpha)
	}
	if !focused || ed.deco.Suggestion == nil || el.sugg.alpha <= 0.004 {
		return
	}
	for _, u := range ed.layout.units {
		for _, s := range u.surfaces {
			if !s.shown || !s.hasSugg {
				continue
			}
			caret := s.caretRect(s.suggEnd)
			paintCap(ox+u.x+s.x+caret.X+4, oy+u.y+s.y+caret.Y+(caret.H-style.Height)/2, el.sugg.alpha)
			return
		}
	}
}

func (el *Element) paintCaretInView(p components.VectorPainter, r text.Rect, focused bool) {
	el.paintCaretInViewAt(p, r, focused, el.viewFrameNow())
}

func (el *Element) paintCaretInViewAt(p components.VectorPainter, r text.Rect, focused bool, now time.Time) {
	ed := el.Editor
	if ed == nil || ed.layout == nil {
		return
	}
	el.caretMoving = false
	animate := !el.reduceMotionActive()
	// The caret is drawn over the page at the page's offset: it is drawn
	// again as long as either moves, or it stays where the page was as
	// the page's glide runs on after the caret's ends.
	if el.stepCaret(ed.layout, now, animate) || el.scrollMotionPending() {
		el.caretMoving = true
	}
	sel := el.shownSelection()
	if focused && sel.Kind == doc.SelectText && el.caret.Shown() {
		cr := textRect(el.caret.Value())
		cr.X += r.X + el.column
		cr.Y += r.Y + el.Top - el.offset()
		el.paintCaret(p, r, cr, sel.IsCollapsed(), now, animate)
	}
}

func (el *Element) caretBreathes(view text.Rect, focused bool) bool {
	ed := el.Editor
	if !focused || el.still || el.reduceMotionActive() || ed == nil || ed.deco.Composition != nil || el.textGesture() != nil {
		return false
	}
	sel := el.shownSelection()
	if sel.Kind != doc.SelectText || !sel.IsCollapsed() || !el.caret.Shown() {
		return false
	}
	cr := textRect(el.caret.Value())
	cr.X += view.X + el.column
	cr.Y += view.Y + el.Top - el.offset()
	return cr.Y+cr.H > view.Y && cr.Y < view.Y+view.H && cr.X+cr.W > view.X && cr.X < view.X+view.W
}

type shownUnit struct {
	u        *unitLayout
	ux, uy   float32
	surfaces []shownSurface
}

// paintSurface draws one of a unit's surfaces at a strength: a panel, as
// a card or a math block's source, on its inset fill.
func (el *Element) paintSurface(p components.VectorPainter, s *surfaceLayout, ux, uy float32, panel bool, a float32) {
	sx, sy := ux+s.x, uy+s.y
	area := text.Rect{X: sx, Y: sy, W: s.w, H: s.h}
	if panel {
		area = el.panelArea(s, ux, uy)
	}
	el.spanColors = el.spanColors[:0]
	for _, sg := range s.segs {
		if sg.kind == segGhost {
			el.spanColors = append(el.spanColors, invisible)
			continue
		}
		c := styleColor(el.Editor.theme.Resolve(sg.groups))
		if sg.kind == segSuggestion {
			if !el.focused || el.sugg.alpha <= 0.004 {
				el.spanColors = append(el.spanColors, invisible)
				continue
			}
			if c == (ui.Color{}) {
				c = el.Theme.Text.Muted
			}
			c = c.ScaleAlpha(el.sugg.alpha)
		}
		el.spanColors = append(el.spanColors, c)
	}
	el.paintSurfaceText(p, s, sx, sy, el.Theme.Prose.Text, el.spanColors)
	el.paintGhosts(p, s, sx, sy)
	el.paintBoxes(p, s, sx, sy)
	if panel && s.card && s.shown && s.cardFormula != 0 {
		rect := el.dialectPillRect(area, s.cardDialect, false)
		el.paintDialectPill(p, rect, controlKey{unit: s.unit, part: partDialect, at: s.index}, s.cardDialect, 1)
	}
	el.veil(p, area, a)
}

// shownSurface is a surface as the page shows it: on a panel or not, at
// a strength.
type shownSurface struct {
	s     *surfaceLayout
	panel bool
	a     float32
}

// appendShownSurfaces appends u's surfaces onto el.shownSurfacesBuf: its text; a
// card as far as it has opened, and one closed fading out where it stood; a
// panel surface, as a math block's source, as strongly as its object shows it
// (panel).
func (el *Element) appendShownSurfaces(u *unitLayout, panel float32) {
	open := el.opened(u)
	for _, s := range u.surfaces {
		switch {
		case s.panel:
			if panel > 0.001 {
				el.shownSurfacesBuf = append(el.shownSurfacesBuf, shownSurface{s, true, panel})
			}
		case !s.shown:
		case s.card:
			el.shownSurfacesBuf = append(el.shownSurfacesBuf, shownSurface{s, true, open})
		default:
			el.shownSurfacesBuf = append(el.shownSurfacesBuf, shownSurface{s, false, 1})
		}
	}
	if prev, a := el.closing(u); prev != nil && a > 0.001 {
		for i, s := range prev.surfaces {
			if s.card && s.shown && (i >= len(u.surfaces) || !u.surfaces[i].shown) {
				el.shownSurfacesBuf = append(el.shownSurfacesBuf, shownSurface{s, true, a})
			}
		}
	}
}

// clipUnit paints within the room u stands in while it springs, and
// across within what it shows (unitLayout.view).
func (el *Element) clipUnit(p components.VectorPainter, u *unitLayout, ox, uy float32, fn func()) {
	clipRect(p, el.unitArea(u, ox, uy), 0, fn)
}

// unitRoom is the room u stands in as drawn.
func (el *Element) unitRoom(u *unitLayout, ox, uy float32) text.Rect {
	m := el.Editor.metrics
	return text.Rect{X: ox - cardPad(m), Y: uy, W: m.Width + 2*cardPad(m), H: u.shown}
}

// unitArea is the room u stands in as drawn, across what it shows.
func (el *Element) unitArea(u *unitLayout, ox, uy float32) text.Rect {
	r := el.unitRoom(u, ox, uy)
	if v := u.view; v.W > 0 {
		r.X, r.W = ox+u.x+v.X, v.W
	}
	return r
}

// paintLeft draws a unit that left the page as it was kept: what it draws
// and its text, within the room it still has, fading out.
func (el *Element) paintLeft(p components.VectorPainter, l left, ox, oy, top, bottom float32) {
	u := l.u
	uy := oy + l.y
	if l.alpha < 0.002 || l.clip < 0.5 || uy > bottom || uy+u.h < top {
		return
	}
	ux := ox + u.x
	area := el.unitArea(u, ox, uy)
	area.H = l.clip
	clipRect(p, area, 0, func() {
		panel := float32(1)
		if u.kind != nil {
			panel = u.kind.paint(el, p, u, ux, uy)
		}
		for _, s := range u.surfaces {
			switch {
			case s.panel && panel > 0.001:
				el.paintPanel(p, s, ux, uy)
				el.paintSurface(p, s, ux, uy, true, panel)
			case s.shown && !s.panel:
				el.paintSurface(p, s, ux, uy, s.card, 1)
			}
		}
		if u.kind != nil {
			u.kind.over(el, p, u, ux, uy)
		}
		el.veil(p, area, l.alpha)
	})
}

// panelArea is the inset a panel surface stands on.
func (el *Element) panelArea(s *surfaceLayout, ux, uy float32) text.Rect {
	m := el.Editor.metrics
	if s.inset > 0 {
		// A text unit's panel is as wide as the column.
		return text.Rect{X: ux, Y: uy + s.y - s.inset, W: s.w + 2*s.left, H: s.h + 2*s.inset}
	}
	return text.Rect{X: ux + s.x - cardPad(m)/2, Y: uy + s.y - cardPad(m)/2, W: s.w + cardPad(m), H: s.h + cardPad(m)}
}

// panelRadius rounds a panel, and an outline lying on it.
const panelRadius = 6

// paintPanel lays the inset a panel surface stands on, beneath the
// decorations over its text.
func (el *Element) paintPanel(p components.VectorPainter, s *surfaceLayout, ux, uy float32) {
	fillRect(p, el.panelArea(s, ux, uy), el.Theme.Surface.Inset, panelRadius)
}

// decoKey is a decoration's identity across frames: where it is, where it
// comes from, how it looks, and which of its likes there it is. Its range
// is not part of it, so a run that grows as it is typed keeps its fade.

func (el *Element) paintCaret(p components.VectorPainter, view, caret text.Rect, collapsed bool, now time.Time, animate bool) {
	breathes := animate && collapsed && el.textGesture() == nil && el.Editor.deco.Composition == nil
	alpha := float32(1)
	if breathes {
		alpha = motion.CaretOpacity(el.Editor.active, now)
	}
	if alpha > 0 {
		col := el.Theme.Accent.Foreground.ScaleAlpha(alpha)
		fillRect(p, caret, col, 1)
	}
}

// paintGhosts draws a surface's ghosts in the room the line keeps for
// them.
func (el *Element) paintGhosts(p components.VectorPainter, s *surfaceLayout, sx, sy float32) {
	for _, sg := range s.segs {
		if sg.kind != segGhost || sg.segFace == nil || sg.shaped == nil {
			continue
		}
		ink := styleColor(el.Editor.theme.Resolve(sg.groups))
		if ink == (ui.Color{}) {
			ink = el.Theme.Prose.Text
		}
		paintGhostLine(p, s, sg.u0, sg.shaped, sx, sy, ink)
		for _, l := range sg.lines {
			paintGhostLine(p, s, l.u, l.shaped, sx, sy, ink)
		}
	}
	for _, h := range s.hints {
		ink := styleColor(el.Editor.theme.Resolve(h.groups))
		if ink == (ui.Color{}) {
			ink = el.Theme.Prose.Notation
		}
		paintGhostLine(p, s, h.u, h.shaped, sx, sy, ink)
	}
}

// paintGhostLine draws a line of a ghost where the surface's text, at u,
// puts it, on that line's baseline.
func paintGhostLine(p components.VectorPainter, s *surfaceLayout, u int, shaped *textLayout, sx, sy float32, ink ui.Color) {
	line, _, _ := s.lineOf(u)
	r := s.caretRect(u)
	gb := float32(0)
	if gl := shaped.Lines(); len(gl) > 0 {
		gb = gl[0].Baseline
	}
	paintText(p, shaped, sx+r.X, sy+line.Baseline-gb, ink)
}

// paintBoxes draws closed inline nodes in their object boxes: a formula
// as its math, others as their source.
func (el *Element) paintBoxes(p components.VectorPainter, s *surfaceLayout, sx, sy float32) {
	objs := s.layout.Objects()
	if len(objs) == 0 {
		return
	}
	i := 0
	for _, sg := range s.segs {
		if sg.kind != segBox {
			continue
		}
		if i >= len(objs) {
			break
		}
		o := objs[i].Rect
		i++
		if sg.inline != nil {
			sg.inline.paint(el, p, sg, text.Rect{X: sx + o.X, Y: sy + o.Y, W: o.W, H: o.H})
			continue
		}
		bg := el.Theme.Accent.Muted
		if sg.open {
			bg = el.Theme.Prose.Selection
		}
		fillRect(p, text.Rect{X: sx + o.X, Y: sy + o.Y, W: o.W, H: o.H}, bg, 4)
		// The box's text as the layout shaped it to measure the box.
		_, h := sg.shaped.Size()
		ink := styleColor(el.Editor.theme.Resolve(sg.groups))
		if ink == (ui.Color{}) {
			ink = el.Theme.Prose.Text
		}
		paintText(p, sg.shaped, sx+o.X+boxPad, sy+o.Y+(o.H-h)/2, ink)
	}
}
