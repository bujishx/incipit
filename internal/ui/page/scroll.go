package page

import (
	"math"
	"time"

	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/motion"
	"ekesti.dev/etch/gfx/text"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

func (el *Element) wheelAcross(x, y float32, ev ui.InputEvent, dx float32, at time.Time) bool {
	pl := el.Editor.layout
	if pl == nil {
		return false
	}
	for i := len(pl.units) - 1; i >= 0; i-- {
		if u := pl.units[i]; u.kind != nil && u.kind.wheel(el, u, x, y, ev, dx, at) || u.kind == nil && el.wheelCode(u, x, y, ev, dx, at) {
			return true
		}
	}
	return false
}

const (
	scrollLockNone uint8 = iota
	scrollLockVertical
	scrollLockHorizontal
)

func (el *Element) handleScroll(ev *ui.InputEvent, at time.Time, onDraw func()) bool {
	sev := *ev
	sev.Kind = ui.EventPointerScroll
	dx := ev.DX
	if ev.Mods&input.ModShift != 0 && dx == 0 {
		dx = ev.DY
	}
	if !ev.Precise {
		el.scrollLock = scrollLockNone
	} else if !ev.Momentum {
		switch ev.ScrollPhase {
		case input.ScrollPhaseMayBegin:
			el.scrollLock = scrollLockNone
			return false
		case input.ScrollPhaseBegan:
			el.scrollLock = scrollLockNone
		}
	}
	isLift := ev.Precise && !ev.Momentum && (ev.ScrollPhase == input.ScrollPhaseEnded || ev.ScrollPhase == input.ScrollPhaseCancelled || (ev.DX == 0 && ev.DY == 0 && ev.ScrollPhase != input.ScrollPhaseBegan))
	if isLift {
		wasVertical := el.scrollLock == scrollLockVertical
		if ev.ScrollPhase == input.ScrollPhaseCancelled {
			el.scrollLock = scrollLockNone
		}
		x, y := el.toPage(el.pointer.X, el.pointer.Y)
		el.wheelAcross(x, y, sev, 0, at)
		el.scrollBy(sev, at)
		if onDraw != nil {
			onDraw()
		}
		return wasVertical
	}
	if ev.Precise && !ev.Momentum && ev.DX == 0 && ev.DY == 0 {
		return false
	}

	sideways := dx != ev.DX || math.Abs(float64(dx)) > math.Abs(float64(ev.DY))
	if ev.Precise {
		if el.scrollLock == scrollLockNone && (dx != 0 || ev.DY != 0) {
			if sideways {
				el.scrollLock = scrollLockHorizontal
			} else {
				el.scrollLock = scrollLockVertical
			}
		}
		if el.scrollLock == scrollLockVertical {
			sideways = false
		} else if el.scrollLock == scrollLockHorizontal {
			sideways = true
		}
		if ev.Momentum && (ev.ScrollPhase == input.ScrollPhaseEnded || ev.ScrollPhase == input.ScrollPhaseCancelled) {
			defer func() { el.scrollLock = scrollLockNone }()
		}
	}

	if sideways {
		x, y := el.toPage(el.pointer.X, el.pointer.Y)
		if el.wheelAcross(x, y, sev, dx, at) {
			if onDraw != nil {
				onDraw()
			}
			return true
		}
		return false
	}
	el.scrollBy(sev, at)
	if onDraw != nil {
		onDraw()
	}
	return true
}

// relayout lays the page out at the element's width.

func (el *Element) ScrollY() float32 {
	if el.restoreScroll != nil {
		return *el.restoreScroll
	}
	return el.scroll
}

// RestoreScroll places the page at a saved offset after its next layout.
// Applying it after layout clamps it to the page's current extent.
func (el *Element) RestoreScroll(y float32) { el.restoreScroll = &y }

func (el *Element) applyRestoredScroll(pl *pageLayout) {
	if el.restoreScroll == nil || el.viewport.W <= 0 || el.viewport.H <= 0 {
		return
	}
	low, high := el.scrollRange(pl)
	el.scroll = max(low, min(*el.restoreScroll, high))
	el.restoreScroll = nil
	el.glide.Cancel()
	el.scrollUnit = 0
	el.scrollAxis.Snap(el.scroll)
	// The restored offset was saved at this viewport height. Mark the
	// height as followed so the next view does not mistake opening the
	// page for a resize and reveal the caret over the saved position.
	el.typewriter, el.viewH = el.Typewriter, el.viewport.H
}

// Still lays the page out at width as a showcase stage draws a story,
// without taking input: the text at the whole width from its top. It
// returns the text's extent: its widest line and its height.

func (el *Element) offset() float32 { return el.scroll - el.scrollAxis.Overscroll() }

// scrollRange is how far the page scrolls. In typewriter mode room above
// and below lets the first and last lines sit at the center like every
// other line, so offsets may be negative; otherwise the page scrolls over
// what overflows.
func (el *Element) scrollRange(pl *pageLayout) (float32, float32) {
	if pl == nil || el.viewport.H <= 0 {
		return 0, 0
	}
	if el.Typewriter {
		line := el.Prose.LineHeight()
		half := (el.viewport.H - line) / 2
		first := el.Top - half
		return first, max(first, el.Top+pl.height-line-half)
	}
	return 0, max(0, el.Top+pl.height+el.Bottom-el.viewport.H)
}

func (el *Element) canPanAcross(u *unitLayout, dir float32) bool {
	if u == nil {
		return false
	}
	if u.kind != nil {
		return u.kind.canPan(el, u, dir)
	}
	return el.canPanCode(u, dir)
}

func (el *Element) panAcross(u *unitLayout, dx float32) bool {
	if u == nil {
		return false
	}
	if u.kind != nil {
		return u.kind.pan(el, u, dx)
	}
	return el.panCode(u, dx)
}

func (el *Element) canPanVertical(pl *pageLayout, dir float32) bool {
	if pl == nil || el.viewport.H <= 0 || dir == 0 {
		return false
	}
	low, high := el.scrollRange(pl)
	return dir < 0 && el.scroll > low || dir > 0 && el.scroll < high
}

func (el *Element) panVertical(pl *pageLayout, dy float32) bool {
	if pl == nil || el.viewport.H <= 0 || dy == 0 {
		return false
	}
	low, high := el.scrollRange(pl)
	next := max(low, min(el.scroll+dy, high))
	if next == el.scroll {
		return false
	}
	el.glide.Cancel()
	el.scrollAxis.Snap(next)
	el.scrollUnit = 0
	el.revealing = false
	el.scroll = next
	return true
}

func (el *Element) revealSelectionAcross(pl *pageLayout, now time.Time) {
	if pl == nil {
		return
	}
	sel := el.Editor.Selection()
	if sel.Kind == doc.SelectCells {
		if u := pl.unitOf(sel.Cells.Table); u != nil && u.kind != nil {
			u.kind.revealCells(el, u, sel.Cells, now)
		}
		return
	}
	if pc, ok := pl.lookup(sel.Head); ok && pc.unit.kind != nil {
		pc.unit.kind.reveal(el, pc, now)
	} else if ok {
		el.revealAcross(pc, now)
	}
}

// follow keeps the caret's line in view by one rule: the page moves for
// what the writer does, never on its own. It reveals the line after an
// intent, a resize or a change of mode; typewriter mode centers it. What
// the pointer does is a glance (Editor.Glance), which moves no view: the
// next intent of the keyboard reveals the caret where it left it.
// Leaving the mode coasts whatever glide is under way into the plain
// range, at its speed, rather than finishing it and snapping.
func (el *Element) follow(pl *pageLayout, now time.Time) {
	ed := el.Editor
	modeChanged := el.typewriter != el.Typewriter
	resized := el.viewH != el.viewport.H
	el.typewriter, el.viewH = el.Typewriter, el.viewport.H
	if modeChanged && !el.Typewriter {
		low, high := el.scrollRange(pl)
		el.scrollUnit = 0
		el.glide.Settle(el.scroll, low, high, now)
		ed.reveal = false
		return
	}
	if !ed.reveal && !resized && !modeChanged {
		return
	}
	ed.reveal = false
	el.scrollUnit = 0
	// A reveal takes the view from the wheel's notches still on their way.
	el.scrollAxis.CancelWheel(el.scroll)
	el.revealSelectionAcross(pl, now)
	el.revealCaret(pl, now)
}

// revealCaret glides the caret's whole line into view, from where the
// page is and at the speed it moves.
func (el *Element) revealCaret(pl *pageLayout, now time.Time) {
	if el.viewport.H <= 0 {
		return
	}
	var r text.Rect
	var ok bool
	sel := el.Editor.Selection()
	if sel.Kind == doc.SelectCells {
		if u := pl.unitOf(sel.Cells.Table); u != nil && u.table != nil {
			if sel.Cells.WholeColumns {
				r, ok = text.Rect{Y: u.y + u.box.Y, H: u.box.H}, true
			} else if rows, cols := len(u.table.Rows()), len(u.table.Columns()); rows > 0 && cols > 0 {
				cc := doc.CellCoord{
					Row:    max(0, min(sel.Cells.Head.Row, rows-1)),
					Column: max(0, min(sel.Cells.Head.Column, cols-1)),
				}
				r = u.table.CellRect(cc)
				r.Y += u.y
				ok = true
			}
		}
	} else {
		r, ok = pl.caretBox(sel.Head, el.Editor.metrics)
	}
	if !ok {
		return
	}
	line, y := max(r.H, el.Prose.LineHeight()), el.Top+r.Y
	if !el.Typewriter && y < el.Top+line {
		// The room above the first line is that line's: revealing it
		// reveals the page's top.
		line, y = line+y, 0
	}
	// The line stays clear of the fades at the view's edges, the dock's
	// among them; typewriter mode centers it in the whole view.
	from, view := float32(0), el.viewport.H
	if !el.Typewriter {
		top, bottom := el.edgeFades()
		from, view = top, max(view-top-bottom, line)
	}
	target, changed := motion.Reveal(el.scroll+from, view, y, line, el.Typewriter, now.Before(el.held))
	target -= from
	if !changed {
		return
	}
	low, high := el.scrollRange(pl)
	target = max(low, min(target, high))
	if target == el.scroll && !el.glide.Moving() {
		return
	}
	el.glide.To(el.scroll, target, now)
	el.revealing = true
}

// stepViewport brings the wheel's notches, the glide and the pull past an
// edge to now, and reports whether any of them still moves.
func (el *Element) stepViewport(now time.Time, animate bool) bool {
	low, high := el.scrollRange(el.Editor.layout)
	var scrolling bool
	el.scroll, scrolling = components.OverscrollEditor.Step(&el.scrollAxis,
		el.scroll, low, high, el.viewport.H, el.UIFontSize, now, animate)
	// A range that shrank past the page, as text deleted at its end,
	// leaves it astray: it glides back in once the hand has let it be,
	// rather than leaving the next scroll to find itself past the edge.
	if high < el.ranged[1] && el.scroll > high || low > el.ranged[0] && el.scroll < low {
		el.astray = true
	}
	el.ranged = [2]float32{low, high}
	if el.astray && (el.glide.Moving() || el.scroll >= low && el.scroll <= high) {
		el.astray = false
	}
	if el.astray && el.scrollAxis.Overscroll() == 0 {
		if now.Before(el.held) {
			return true
		}
		el.astray = false
		el.scrollAxis.Snap(el.scroll)
		el.glide.Settle(el.scroll, low, high, now)
	}
	var gliding bool
	el.scroll, gliding = el.glide.Step(el.scroll, now, animate)
	return scrolling || gliding
}

// scrollBy scrolls by hand: it stops a glide, holds the page against the
// caret a moment, and pulls elastic past an edge. A notch of a mouse wheel
// joins the wheel's glide instead of jumping the page the whole notch at
// once; a touchpad's precise gesture moves it as it comes.
func (el *Element) scrollBy(ev ui.InputEvent, now time.Time) {
	el.glide.Cancel()
	el.scrollUnit = 0
	el.held = now.Add(manualHold)
	low, high := el.scrollRange(el.Editor.layout)
	el.scroll = components.OverscrollEditor.ScrollAt(&el.scrollAxis, el.scroll, float32(ev.DY), low, high, el.viewport.H, el.UIFontSize, ev, now)
}

// --- animation ------------------------------------------------------------

// stepCaret moves the drawn caret toward the selection head's place; it
// reports whether it still moves.

// ScrollToUnit glides the page so unit id stands at the reading top (or
// centered in typewriter mode), clamped to the page's scroll range.
func (el *Element) ScrollToUnit(id doc.ID) {
	if el == nil || el.Editor == nil || id == 0 {
		return
	}
	pl := el.Editor.layout
	if pl == nil {
		pl = el.relayout()
	}
	if !el.scrollToUnit(pl, id, el.frameTime()) {
		return
	}
	if wake := el.Editor.wake(); wake != nil {
		wake()
	}
}

func (el *Element) scrollToUnit(pl *pageLayout, id doc.ID, now time.Time) bool {
	if pl == nil || el.viewport.H <= 0 {
		return false
	}
	var target float32
	found := false
	for _, u := range pl.units {
		if u.pres.Unit == id {
			target = u.top
			found = true
			break
		}
	}
	if !found {
		return false
	}
	if el.Typewriter {
		target = el.Top + target - (el.viewport.H-el.Prose.LineHeight())/2
	}
	low, high := el.scrollRange(pl)
	target = max(low, min(target, high))
	el.scrollAxis.CancelWheel(el.scroll)
	el.revealing = false
	el.scrollUnit = id
	if target == el.scroll && !el.glide.Moving() {
		el.scrollUnit = 0
		return true
	}
	el.glide.To(el.scroll, target, now)
	return true
}

// ActiveUnit returns the index in [0, n) (ordered as in the document) of the
// last unit at or above the viewport's reading reference line.
func (el *Element) ActiveUnit(n int, at func(int) doc.ID) int {
	if n == 0 || el == nil || el.Editor == nil || el.Editor.layout == nil {
		return 0
	}
	refY := el.ScrollY() - el.scrollAxis.Overscroll()
	if el.Typewriter && el.viewport.H > 0 {
		refY += (el.viewport.H-el.Prose.LineHeight())/2 - el.Top
	}
	const eps = 2
	active := 0
	j := 0
	want := at(0)
	for _, u := range el.Editor.layout.units {
		if u.pres.Unit != want {
			continue
		}
		if u.top > refY+eps {
			break
		}
		active = j
		j++
		if j == n {
			break
		}
		want = at(j)
	}
	return active
}
