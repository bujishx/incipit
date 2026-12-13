package shell

import (
	"time"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/kit/pane"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

// A shelf is a box resting in a lane, almost all of it past the window's
// edge: its own edge and what stands out of it, as far as the desk shows
// at the right, are all that is in the window, so the lanes stay quiet and
// still say what they hold (field-and-desk.md §4.6). The pointer on it,
// something it takes dragged to it, or what keeps it out draws it out from
// the window's edge, its own rounded edge staying past it, so the pointer
// that drew it out stays on it; the pointer gone, it slides back. It is
// named above it at its window edge, by its icon and name, its count
// beside. What it holds
// scrolls within it, softening into its edges, and the words in it show
// only as it comes out. The kept box (kept.go) and the tray (tray.go) are
// shelves.

// The kept box's measures at the reference type size.
const (
	// shelfWidth is the kept box's own width, and shelfTail how far its
	// bookmarks stand out of it.
	shelfWidth, shelfTail = 232, 14
)

// shelf is what a shelf is and does.
type shelf struct {
	// key keys it; icon and name mark it above; label tells it to the
	// screen reader; count is how many things it holds.
	key, name, label string
	icon             components.IconName
	count            int
	// right stands it at the window's right edge, not its left.
	right bool
	// width is its own width, and tail how far what it holds stands out of
	// it, toward the window's middle.
	width, tail float32
	// top is its top, or its foot where bottom; most is its greatest
	// height, and fixed holds it there, a container of its own size, not as
	// tall as what it holds, which it otherwise grows and shrinks to fit.
	top, most     float32
	bottom, fixed bool
	// inset sinks it, as a box things are put in; else it stands raised.
	inset bool
	// offset moves it with the field, as the field lane moves.
	offset float32
	// listing keeps its list drawn while it holds nothing, for what stands
	// in it besides, coming and going.
	listing bool
	// takes is what it takes dropped on it, out keeps it drawn out, and
	// dwell is how long hover waits at rest before drawing it out.
	takes takes
	out   bool
	dwell time.Duration
	// menu is its own menu, and drag what it is dragged as whole: nil for
	// none.
	menu func(*components.Menu)
	drag shellDrag
}

// shelfState is what a shelf keeps between frames: how far what it holds
// is scrolled, the fades of its edges, and the hover dwell state before
// expanding.
type shelfState struct {
	scroll      ui.ScrollState
	edges       components.EdgeFade
	top, height float32
	heldH       float32
	hoverAt     time.Time
	open        bool
}

// laneRadius is the radius of what stands at the field's edges, at the
// reference type size, as the window shows it: the desk resting in its
// lane, the tray and the kept box.
const laneRadius = 12

// shelfView draws sh, keeping its state in st: list draws what it holds,
// which scrolls, and foot what stands under it, each told how far the
// shelf is out, to show their words as much. It returns what was dropped
// on it.
func (s *State) shelfView(c *ui.Ctx, semantic theme.Theme, sh shelf, st *shelfState, k float32, hidden, animate bool, list, foot func(out float32)) (shellDrag, bool) {
	paper, tail, pad, radius := sh.width, sh.tail, 10*k, laneRadius*k
	ground, rim := semantic.Surface.Elevated, semantic.Border.Default
	if sh.inset {
		ground = semantic.Surface.Inset
	}
	reach := dropReach * k
	zone, near, fromNear, droppedNear := s.reachFor(c, sh.key+"-reach", sh.takes)

	var droppedOut shellDrag
	var okOut bool

	renderBox := func(c *ui.Ctx, box ui.Handle) {
		hovered := ui.Use(c, func() *bool { return new(bool) })
		box.Float().W(ui.Px(paper+tail)).Clip(ui.ClipRect).
			PreserveFocus().
			OnHover(s.hoverSetter(hovered)).
			Access(ui.Access{Role: input.RoleGroup, Label: sh.label})
		if hidden {
			box.PassThrough().Disabled(true).Opacity(0)
		}
		inner := max(0, pad-tail)
		padTop, padFoot := 14*k, 16*k
		padLeft, padRight := pad+radius, inner
		at, sign := float32(0), float32(-1)
		if sh.right {
			box.InsetRight(0)
			padLeft, padRight = inner, pad+radius
			at, sign = tail, 1
		} else {
			box.InsetLeft(0)
		}
		if sh.drag != nil {
			s.dragFrom(c, box, sh.drag)
		}
		over, dropped, ok := s.dragOn(c, box, sh.takes)
		if !ok && droppedNear {
			dropped, ok = fromNear, true
		}
		droppedOut, okOut = dropped, ok
		over = over || near
		out := s.shelfOut(c, st, sh, hidden, *hovered, over)
		lit := boolFloat(over)
		out = followHandle(c, box, "out", out, components.MotionPanel, animate)
		lit = followHandle(c, box, "lit", lit, components.MotionQuick, animate)
		rest := paper + tail - s.laneShown()
		box.TranslateX(sh.offset + sign*(rest+(radius-rest)*out))
		fill, stroke := components.Blend(ground, semantic.Accent.Muted, lit), components.Blend(rim, semantic.Border.Focused, lit)
		most := max(0, sh.most)
		height := most
		if !sh.fixed {
			height = min(most, st.heldH+padTop+padFoot)
			if animate && st.heldH > 0 {
				height = followHandle(c, box, "height", height, components.MotionPanel, animate)
			} else {
				jumpHandle(c, box, "height", height)
			}
		}
		box.H(ui.Px(height))
		top := sh.top
		if sh.bottom {
			top -= height
		}
		box.InsetTop(top)
		st.top, st.height = top-24*k, height

		box.Body(func() {
			ui.Box(c).Float().Fill().PassThrough().Draw(func(p *ui.Canvas, r geom.RectF) {
				edge := geom.RectF{X: r.X + float64(at), Y: r.Y, W: float64(paper), H: r.H}
				p.FillRoundedRect(edge, [4]float32{radius, radius, radius, radius}, fill)
				strokeRoundedRect(p, edge, radius, 1, stroke)
			})
			listMaxH := max(0, most-padTop-padFoot)
			content := ui.Col(c).Float().InsetLeft(padLeft).InsetRight(padRight).InsetBottom(padFoot).
				MaxH(ui.Px(listMaxH)).Gap(6*k).
				OnLayout(func(b, _ geom.RectF) {
					if h := float32(b.H); abs32(h-st.heldH) > 0.5 {
						st.heldH = h
						s.markRelayout()
					}
				})
			if sh.fixed {
				content.InsetTop(padTop)
			}
			lists, right := sh.count > 0 || sh.listing, sh.right
			content.Body(func() {
				if lists {
					fade := 16 * k
					sc := &st.scroll
					ui.Box(c).W(ui.Pct(1)).MaxH(ui.Px(listMaxH)).Shrink(1).Body(func() {
						listH := ui.Use(c, func() *ui.State[float32] { return ui.NewState[float32](0) })
						area := pane.ScrollArea(c, sc, func(c *ui.Ctx) {
							ui.Col(c).W(ui.Pct(1)).Gap(6 * k).OnLayout(func(b, _ geom.RectF) {
								if h := float32(b.H); abs32(h-listH.Peek()) > 0.5 {
									listH.Set(h)
									s.markRelayout()
								}
							}).Body(func() { list(out) })
						}, pane.ScrollAreaOpts{
							Axes:      ui.ScrollVertical,
							Scrollbar: themedScrollbar(semantic),
						}).W(ui.Pct(1)).MaxH(ui.Px(listMaxH))
						if measured := listH.Get(c); measured > 0 {
							area.H(ui.Px(min(listMaxH, measured)))
						}
						ui.Box(c).Float().Fill().PassThrough().Draw(func(p *ui.Canvas, r geom.RectF) {
							left := float32(r.X)
							if right {
								left = float32(r.X) + at - inner
							}
							x0, x1 := max(float32(r.X), left), min(float32(r.X+r.W), left+paper-pad-radius)
							_, sy := sc.Offset()
							_, ch := sc.ContentSize()
							_, vh := sc.ViewportSize()
							maxY := max(0, ch-vh)
							st.edges.Paint(p, geom.RectF{X: float64(x0), Y: r.Y, W: float64(x1 - x0), H: r.H}, ground, min(sy, fade), min(maxY-sy, fade))
						})
					})
				}
				foot(out)
			})
		})
	}

	ui.Key(c, sh.key, func() {
		if sh.menu != nil {
			ui.Key(c, "menu", func() {
				components.AttachContextMenu(c, semantic, sh.label, sh.menu, renderBox, passiveContextMenuOpts())
			})
		} else {
			ui.Key(c, "plain", func() {
				renderBox(c, ui.Box(c))
			})
		}
	})
	if zone.Key() != 0 {
		zone.InsetTop(st.top+24*k-reach).Size(ui.Px(s.laneShown()+reach), ui.Px(st.height+2*reach)).
			TranslateX(sh.offset)
		if hidden {
			zone.PassThrough().Disabled(true).Opacity(0)
		}
		if sh.right {
			zone.InsetRight(0)
		} else {
			zone.InsetLeft(0)
		}
	}
	if !hidden {
		label := s.laneIcon(c, semantic, sh.key+"-label", sh.icon, sh.name, sh.count, stageRect{Y: st.top + 24*k}, !sh.right, k)
		if sh.offset != 0 {
			label.TranslateX(sh.offset)
		}
	}
	return droppedOut, okOut
}

func (s *State) shelfOut(c *ui.Ctx, st *shelfState, sh shelf, hidden, hovered, over bool) float32 {
	if hidden {
		st.open, st.hoverAt = false, time.Time{}
		return 0
	}
	if over || sh.out {
		st.open, st.hoverAt = true, time.Time{}
		return 1
	}
	if !hovered {
		st.open, st.hoverAt = false, time.Time{}
		return 0
	}
	if st.open || sh.dwell <= 0 {
		st.open, st.hoverAt = true, time.Time{}
		return 1
	}
	now := s.frameNow(c)
	if st.hoverAt.IsZero() {
		st.hoverAt = now
	}
	if left := sh.dwell - now.Sub(st.hoverAt); left > 0 {
		after(c, "dwell-"+sh.key, left)
		return 0
	}
	st.open, st.hoverAt = true, time.Time{}
	return 1
}

type shelfHintSlot struct {
	mounted bool
	hintH   float32
}

func shelfHint(c *ui.Ctx, semantic theme.Theme, txt string, centered bool, tail, out, k float32, animate bool) {
	pad := 10 * k
	slot := ui.Use(c, func() *shelfHintSlot { return &shelfHintSlot{} })
	room := ui.Box(c).W(ui.Pct(1)).Shrink(0)
	room.Body(func() {
		hint := components.Label(c, txt, theme.TextXSmall, semantic.Text.Muted).MaxLines(3).Opacity(out).Shrink(0).
			OnLayout(func(b, _ geom.RectF) { slot.hintH = float32(b.H) })
		if centered {
			hint.W(ui.Pct(1)).TextAlign(ui.TextAlignCenter).PadAll(4 * k)
		} else {
			hint.Pad(ui.Edge{Top: 4 * k, Right: tail + pad, Bottom: 4 * k, Left: 4 * k})
		}
		if !animate {
			return
		}
		slot.mounted = true
		if appear := followHandleFrom(c, room, "appear", 0, 1, components.MotionPanel, animate); appear < 1 {
			room.H(ui.Px(slot.hintH * appear)).Clip(ui.ClipRect)
		}
	})
}
