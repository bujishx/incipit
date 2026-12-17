package table

import (
	"fmt"
	"time"

	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/gfx/svg"
	"github.com/ekesti/etch/gfx/text"
	"github.com/ekesti/etch/ui"
)

func rectF(r text.Rect) geom.RectF {
	return geom.RectF{X: float64(r.X), Y: float64(r.Y), W: float64(r.W), H: float64(r.H)}
}

func fillRect(p components.VectorPainter, r text.Rect, col ui.Color, radius float32) {
	if radius > 0 {
		p.FillRoundedRect(rectF(r), [4]float32{radius, radius, radius, radius}, col)
		return
	}
	p.FillRect(rectF(r), col)
}

func strokeRect(p components.VectorPainter, r text.Rect, col ui.Color, radius, width float32) {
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

// How a table's controls look: as the app's own controls do, sized by
// theme.DefaultControls and its spacing at the UI size.
//
//   - An area is drawn as components.CreateArea is: a dashed outline that
//     only hints at rest and takes the accent under the pointer, over its
//     tint, with a plus and what it makes, its icon and label coming in as
//     its room opens; pressed, it gives a little.
//   - A grip is an icon on nothing at rest, as the app's quiet buttons are,
//     its ghost tint coming in under the pointer and the accent as it is
//     held; the corner's, which resizes rather than moves, is a knob that
//     blends to the accent. A grip called up again glides there from where
//     it was; one that was not shown comes in where it is.
//   - A lit border is an accent line down the table.
//   - A carried line's copy is drawn over the page with nothing behind it,
//     the line veiled in its place, a drop frame where the grid parts; as
//     lines glide to new places, the one going furthest is drawn so, over
//     the others.
//   - A made line shows the area it was, fading into its cells; a corner's
//     Drag outlines and names the size it would set.

// chrome draws a table's controls over the page. It reports whether any
// still moves besides their springs.
func (Kind) Chrome(h Host, p components.VectorPainter, u *Unit, ox, oy float32) bool {
	if u.Table == nil {
		return false
	}
	now := h.Now()
	for _, a := range areas(h, u) {
		paintArea(h, p, u, a, ox, oy)
	}
	moving := paintMade(h, p, u, ox, oy, now)
	paintCarry(h, p, u, ox, oy)
	paintBorder(h, p, u, ox, oy)
	paintGrips(h, p, u, ox, oy)
	paintResize(h, p, u, ox, oy)
	return moving
}

// paintArea draws an area.
func paintArea(h Host, p components.VectorPainter, u *Unit, a tableArea, ox, oy float32) {
	th := h.Theme()
	size, scale := h.ChromeSize(), h.ChromeScale()
	metrics := h.ControlMetrics()
	key := ControlKey{Unit: u.Pres.Unit, Part: a.Part}
	hover := h.Lit(key)
	box := a.box
	box.X += ox + a.shift
	box.Y += oy
	press := float32(0)
	if h.Holding() == key {
		press = h.SpringValue(springKey(u.Pres.Unit, "press", ShareValue))
	}
	alpha := a.alpha
	draw := func() {
		fillRect(p, box, components.Blend(ui.Transparent(), th.Accent.Tint, hover).WithAlpha(alpha), metrics.Radius)
		components.DashedOutline(p, rectF(box), metrics.Radius, 1, components.Blend(th.Border.Default, th.Accent.Foreground, hover).WithAlpha(alpha))
		ink := components.Blend(th.Text.Muted, th.Accent.Foreground, hover)
		icon := 16 * scale
		labelText := locales.TableRow()
		if a.Part == partColumnArea || a.Part == partBeside {
			labelText = locales.TableColumn()
		}
		iconBox := text.Rect{X: box.X + (box.W-icon)/2, Y: box.Y + (box.H-icon)/2, W: icon, H: icon}
		if !a.compact {
			iconBox.X = box.X + theme.Space08.DIPs(size)
		}
		clipRect(p, box, metrics.Radius, func() {
			paintIcon(p, components.IconPlus.SVG(), iconBox, ink.WithAlpha(alpha*a.icon))
			if !a.compact {
				if sys := h.TextSystem(); sys != nil {
					laid := sys.Shape(text.Params{
						Text:  labelText,
						Style: text.Style{Family: theme.UIFontFamily, Size: theme.TextSmall.Size(size), Weight: 400},
					})
					p.DrawText(iconBox.X+icon+theme.Space06.DIPs(size), box.Y+(box.H-laid.Height)/2, laid, ink.WithAlpha(alpha*a.label))
				}
			}
		})
	}
	if press > 0.001 {
		k := 1 - 0.02*press
		cx, cy := box.X+box.W/2, box.Y+box.H/2
		p.PushTranslate(cx, cy)
		p.PushScale(k, k)
		p.PushTranslate(-cx, -cy)
		draw()
		p.PopTransform()
		p.PopTransform()
		p.PopTransform()
		return
	}
	draw()
}

// paintMade shows a line an area made as the area it was, its tint and
// dashed outline fading into the cells.
func paintMade(h Host, p components.VectorPainter, u *Unit, ox, oy float32, now time.Time) bool {
	ts := h.State(u.Pres.Unit, false)
	if ts == nil || ts.made == nil {
		return false
	}
	m, t := ts.made, u.Table
	n := len(t.rows)
	if m.column {
		n = len(t.columns)
	}
	if m.index >= n {
		return false
	}
	r := t.line(u, !m.column, m.index)
	r.X += ox + u.X
	r.Y += oy + u.Y
	f := components.Smoothstep(1 - float32(now.Sub(m.at))/float32(madeFade))
	radius := h.ObjectRadius(h.Metrics())
	fillRect(p, r, h.Theme().Accent.Tint.WithAlpha(f), radius)
	components.DashedOutline(p, rectF(r), radius, 1, h.Theme().Accent.Foreground.WithAlpha(f))
	return true
}

// paintCarry shows a carry under way: the frame where it would land, the
// line veiled in its place, and its copy where the pointer carries it; or,
// as lines glide to new places, the one going furthest over the others,
// so their text never crosses.
func paintCarry(h Host, p components.VectorPainter, u *Unit, ox, oy float32) {
	ts := h.State(u.Pres.Unit, false)
	if ts == nil {
		return
	}
	t := u.Table
	id := u.Pres.Unit
	radius := h.ObjectRadius(h.Metrics())
	if axis, index, ok := t.Furthest(); ok {
		place := t.line(u, axis == 0, index)
		paintCarried(h, p, u, axis == 0, index, components.PtF{X: place.X, Y: place.Y}, 1, ox, oy)
	}
	d, ok := h.ActiveDrag().(*lineDrag)
	if !ok || !d.moved || d.table != id {
		return
	}
	for k, in := range t.in.apart {
		frame := t.apart[k]
		if in.room <= 0 || !ts.framed(in.rows, in.at) {
			continue
		}
		// The frame takes the line's size within its room, and comes in
		// as its room opens.
		frame = t.across(frame)
		if d.rows {
			frame.H = min(frame.H, d.size)
		} else {
			frame.W = min(frame.W, d.size)
		}
		frame.X += ox + u.X
		frame.Y += oy + u.Y
		components.DropFrame(p, rectF(frame), radius, min(1, in.room/max(1, d.size)), h.Theme())
	}
	paintCarried(h, p, u, d.rows, d.tablePress.at, d.corner(), carryVeil, ox, oy)
}

// framed reports whether the room before line at shows a drop frame.
func (ts *State) framed(rows bool, at int) bool {
	for _, a := range ts.apart {
		if a.rows == rows && a.at == at {
			return a.frame
		}
	}
	return false
}

// paintCarried veils a line in its place and draws its copy with its
// corner at, in the unit: the lines between its cells, its edge, and its
// cells' text.
func paintCarried(h Host, p components.VectorPainter, u *Unit, rows bool, index int, at components.PtF, veil, ox, oy float32) {
	t := u.Table
	n := len(t.columns)
	if rows {
		n = len(t.rows)
	}
	if index < 0 || index >= n {
		return
	}
	ux, uy := ox+u.X, oy+u.Y
	place := t.line(u, rows, index)
	place.X += ux
	place.Y += uy
	fillRect(p, place, h.Theme().Surface.Page.WithAlpha(veil), 0)
	dx, dy := at.X+ux-place.X, at.Y+uy-place.Y
	copied := place
	copied.X += dx
	copied.Y += dy
	clipRect(p, grown(copied, 1, 1), 0, func() {
		t.paintGrid(h, p, copied, 0, ux+dx, uy+dy, !rows, rows)
		for i, s := range u.Surfaces {
			cc := t.cells[i]
			if cc.Row >= 0 && (rows && cc.Row == index || !rows && cc.Column == index) {
				s.Paint(p, ux+dx, uy+dy)
			}
		}
	})
}

// paintBorder lights the column border the pointer is on or a Drag holds.
func paintBorder(h Host, p components.VectorPainter, u *Unit, ox, oy float32) {
	t := u.Table
	ts := h.State(u.Pres.Unit, false)
	lit := h.SpringValue(springKey(u.Pres.Unit, "border", ShareValue))
	if ts == nil || lit < 0.01 || ts.borderAt < 0 || ts.borderAt >= len(t.columns) {
		return
	}
	b := tableBox(u)
	b.X += ox
	b.Y += oy
	c := t.CellRect(doc.CellCoord{Column: ts.borderAt})
	x := ox + u.X + c.X + c.W
	clipRect(p, b, u.Frame, func() {
		fillRect(p, text.Rect{X: x - borderRing/2, Y: b.Y, W: borderRing, H: b.H}, h.Theme().Accent.Foreground.WithAlpha(0.85*lit), 0)
	})
}

// paintGrips draws the grips of the row and the column under the pointer
// and the table's corner, as far as they have come in.
func paintGrips(h Host, p components.VectorPainter, u *Unit, ox, oy float32) {
	id := u.Pres.Unit
	shown := h.SpringValue(springKey(id, "grips", ShareValue))
	if shown < 0.01 {
		return
	}
	th := h.Theme()
	metrics := h.ControlMetrics()
	row, column := gripLines(h, u)
	rr, cr, corner := gripRects(h, u, row, column)
	carrying := false
	if d, ok := h.ActiveDrag().(*lineDrag); ok {
		carrying = d.moved
	}
	for k, g := range []struct {
		rect text.Rect
		Part Part
		at   int
	}{{rr, partRowGrip, row}, {cr, partColumnGrip, column}, {corner, partCorner, 0}} {
		r := g.rect
		if r.W <= 0 {
			continue
		}
		// It glides from where it was, but comes in where it is from out
		// of view.
		xKey, yKey := SpringKey{Unit: id, Name: "grip-x", At: k, Of: PlaceValue}, SpringKey{Unit: id, Name: "grip-y", At: k, Of: PlaceValue}
		if top := r.Y + oy; top+r.H < 0 || top > h.Viewport().Y+h.Viewport().H {
			h.SpringJump(xKey, r.X)
			h.SpringJump(yKey, r.Y)
		}
		r.X = h.SpringFollow(xKey, r.X, chromeFollow) + ox
		r.Y = h.SpringFollow(yKey, r.Y, chromeFollow) + oy
		key := ControlKey{Unit: id, Part: g.Part, At: g.at}
		hover := h.Lit(key)
		if g.Part == partCorner {
			radius := min(r.W, r.H) / 2
			p.Shadow(rectF(r), [4]float32{radius, radius, radius, radius}, ui.Shadow{Blur: 4, OffsetY: 1, Color: ui.RGBA(0, 0, 0, 0.2*shown)})
			fillRect(p, r, components.Blend(th.Surface.Elevated, th.Accent.Foreground, hover).WithAlpha(shown), radius)
			strokeRect(p, r, components.Blend(th.Border.Default, th.Accent.Foreground, hover).WithAlpha(shown), radius, 1)
			continue
		}
		icon := components.IconGrip
		if g.Part == partColumnGrip {
			icon = components.IconGripAcross
		}
		fillRect(p, r, th.GhostElement.Hover.WithAlpha(hover*shown), metrics.Radius)
		ink := components.Blend(th.Icon.Muted, th.Icon.Default, hover)
		if h.Holding() == key || carrying {
			ink = th.Accent.Foreground
		}
		size := gripIcon * h.ChromeScale()
		paintIcon(p, icon.SVG(), text.Rect{X: r.X + (r.W-size)/2, Y: r.Y + (r.H-size)/2, W: size, H: size}, ink.WithAlpha(shown))
	}
}

// paintResize shows the size a corner's Drag would make the table,
// outlined and named under its far corner.
func paintResize(h Host, p components.VectorPainter, u *Unit, ox, oy float32) {
	d, ok := h.ActiveDrag().(*cornerDrag)
	if !ok || d.table != u.Pres.Unit || !d.moved {
		return
	}
	t := u.Table
	scale := h.ChromeScale()
	b := tableBox(u)
	b.X += ox
	b.Y += oy
	rows, columns := len(t.rows), len(t.columns)
	r := text.Rect{X: b.X, Y: b.Y,
		W: max(b.W/float32(columns), b.W*float32(d.columns)/float32(columns)),
		H: max(b.H/float32(rows), b.H*float32(d.rows)/float32(rows))}
	components.DashedOutline(p, rectF(r), h.ObjectRadius(h.Metrics()), 1.5, h.Theme().Accent.Foreground)
	h.PaintChip(p, fmt.Sprintf("%d × %d", d.rows, d.columns), func(chip text.Rect) (text.Rect, bool) {
		// The view's right edge, in the paint's frame.
		right := ox - h.Column() + h.Viewport().W - 8*scale
		chip.X, chip.Y = min(r.X+r.W, right)-chip.W, r.Y+r.H+4*scale
		return chip, true
	})
}
