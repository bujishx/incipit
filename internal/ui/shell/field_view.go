package shell

import (
	"fmt"
	"runtime"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

// fieldView draws the field between the field lane and the desk lane, x
// from the window's left, w by h, as the scene stands it: what the query finds in slots on either
// side of its horizon (stageHorizon), the pill in the horizon, and the
// whole scrolling up and down as one, the pill keeping near the window's
// top or foot once its horizon has gone past them; pressed there, the
// pill brings the field back to its horizon. Hidden behind the desk, it
// skips building its children and keeps its outer veil while closed.
func (s *State) fieldView(c *ui.Ctx, semantic theme.Theme, look stageLook, x, w, h float32, hidden, animate bool) {
	m := s.blockMetrics(w, h)
	k := m.k
	if room := (fieldRoom{w, h, m.scale}); !hidden && (room != s.field.room || s.field.resizing) {
		animate = false
		s.field.room = room
	}
	s.field.hidden = hidden
	renderField := func(c *ui.Ctx, outer ui.Handle) {
		outer.Float().Pos(x, 0).Size(ui.Px(w), ui.Px(h)).Clip(ui.ClipRect).
			Access(ui.Access{Role: input.RoleGroup, Label: locales.Field()})
		if hidden {
			outer.PassThrough().Disabled(true).Opacity(0)
			return
		}
		if look.Offset.X != 0 {
			outer.TranslateX(look.Offset.X)
		}
		s.notePlace()
		outer.Body(func() {
			viewRef := ui.UseRef(c)
			view := ui.Box(c).Ref(viewRef).Fill().Focusable().TabIndex(-1).Input(ui.Input{
				OnScroll: func(ev *ui.InputEvent) {
					s.fieldScroll(c, ev)
				},
				OnKeyDown: func(ev *ui.InputEvent) {
					if s.OnDesk() || c.FocusTakesText() {
						return
					}
					switch {
					case matchesShortcut(ev, 0, input.KeyEscape):
						s.escapeField()
						ev.StopPropagation()
					case !s.InSettings() && matchesShortcut(ev, primaryMod(), input.KeyZ):
						s.Undo()
						ev.StopPropagation()
					case !s.InSettings() && (matchesShortcut(ev, primaryMod()|input.ModShift, input.KeyZ) || (runtime.GOOS != "darwin" && matchesShortcut(ev, primaryMod(), input.KeyY))):
						s.Redo()
						ev.StopPropagation()
					case s.field.acting && matchesShortcut(ev, 0, input.KeyUp):
						s.actionKey(input.KeyUp)
						ev.StopPropagation()
					case s.field.acting && matchesShortcut(ev, 0, input.KeyDown):
						s.actionKey(input.KeyDown)
						ev.StopPropagation()
					case s.field.acting && matchesShortcut(ev, 0, input.KeyEnter):
						s.actionKey(input.KeyEnter)
						ev.StopPropagation()
					}
				},
			})
		if s.field.quiet && !hidden {
			s.field.quiet = false
			viewRef.Focus(ui.FocusOpts{PreventScroll: true})
		}
		listed := s.listed()
		if listed != s.field.listed && s.field.rest != nil {
			s.field.next = change{depth: stageSwap}
			s.field.swapFrom = s.field.origin
		}
		if listed && s.field.listed && s.field.next.depth != stageSwap {
			s.field.next = change{}
		}
		s.field.listed = listed
		f := s.results(s.frameNow(c))
		shapes := s.shapes(c, f, m)
		heights := make([]float32, len(shapes))
		for i, sh := range shapes {
			heights[i] = sh.size.H
		}
		maxPillW := max(0, w-2*(m.pad+horizonSide*k))
		idlePillW, openPillW := min(280*k, maxPillW), min(440*k, maxPillW)
		activePill := s.field.open || (s.field.focus && !s.OnDesk() && !s.field.hidden)
		targetPillW := idlePillW
		pillAnim := components.Settle(components.MotionNormal)
		if activePill {
			targetPillW = openPillW
			pillAnim = components.Settle(components.MotionPanel)
		}
		pillW := max(0, min(w, components.FollowSpec(c, handleAnimKey{view.Key(), "pill-w"}, targetPillW, pillAnim, animate)))
		pill := stageSize{W: pillW, H: 40 * k}
		rl := s.ribbons(c, k, w/2, targetPillW, pill.H, -1)
		z := m.horizon
		z.Above += rl.above
		z.Below += rl.below
		bands := cardBands(f)
		if bands != nil {
			z.Named = true
			z.Ring = theme.TextXSmall.LineHeight(m.scale) + z.Gap
		}
		top, foot := 48*k, 24*k
		var rects []stageRect
		var marks []stageMark
		if listed {
			rects = z.Rows(heights, listWide(f.cards))
		} else {
			z.RoomBelow, z.RoomAbove = h/2-foot-m.horizon.Below, h/2-top-m.horizon.Above
			rects, marks = s.slotted(z, f, heights, bands)
		}
		frames := make([]stageFrame, len(rects))
		for i, r := range rects {
			frames[i] = stageFrame{ID: f.cards[i].id, Size: shapes[i].size, Rect: r, Shown: 1}
		}
		below, above := stageReach(rects)
		below, above = max(below, z.Below), max(above, z.Above)
		first := s.field.rest == nil
		up, down := max(0, h/2-top-above), max(0, h/2-foot-below)
		lo, hi := stageExtent(rects)
		reach := (float32(z.Cols)*z.Col + float32(z.Cols-1)*z.Gap) / 2
		if !s.field.open || first || s.field.settled {
			s.field.settled = false
			cardsBelow, cardsAbove := max(0, below-z.Below), max(0, above-z.Above)
			s.field.poiseTo = stagePoint{X: -(lo + hi) / 2, Y: (cardsBelow - cardsAbove) / 2}
		}
		poise := stagePoint{
			X: max(-reach-lo, min(reach-hi, s.field.poiseTo.X)),
			Y: max(-down, min(up, s.field.poiseTo.Y)),
		}
		if poise.Y > 0 {
			poise.Y = lean(poise.Y, h/2-top)
		} else {
			poise.Y = -lean(-poise.Y, h/2-foot)
		}
		if listed {
			poise.Y = 0
		}
		lift := poise.Y
		reached := s.field.hi
		if listed {
			_, end := stageReachDown(rects)
			footTop := h - foot - pill.H/2 - rl.heldBelow - z.Above
			room := max(0, footTop-top)
			s.field.base, s.field.viewTop, s.field.viewBottom = top, top, footTop
			s.field.lo, s.field.hi = min(0, end-room), end-room
		} else {
			s.field.base, s.field.viewTop, s.field.viewBottom = h/2-lift, top+rl.above, h-foot-rl.below
			s.field.lo, s.field.hi = -max(0, above+3*m.pad-h/2+lift), max(0, below+3*m.pad-h/2-lift)
		}
		var scrolling bool
		s.field.scroll, scrolling = components.OverscrollPanel.Step(&s.field.wheel, &s.field.over,
			s.field.scroll, s.field.lo, s.field.hi, h, s.Settings.UIFontSize, s.frameNow(c), animate)
		s.requestNextFrame(c, "field-scroll", scrolling)
		s.field.rail = s.field.rail[:0]
		if listed {
			s.field.rail = railStops(s.field.rail, &f, frames)
		}
		s.field.ranked, s.field.order = s.field.ranked[:0], s.field.order[:0]
		for _, cd := range f.cards {
			s.field.ranked = append(s.field.ranked, cd.rows...)
		}
		if listed {
			s.field.order = append(s.field.order, s.field.ranked...)
		} else {
			for _, i := range stageScreenOrder(rects) {
				s.field.order = append(s.field.order, f.cards[i].rows...)
			}
		}
		s.keepPicked()
		s.keepRowPlaces()
		if s.field.entered {
			s.field.entered = false
			s.enter(s.field.enteredAside)
		}
		manual := s.frameNow(c).Before(s.field.manual) || s.field.wheel.Moving()
		atEnd := !manual && (listed || reached > 0) && s.field.scroll >= reached-0.5
		place := placeKey(listed, f.query)
		switch {
		case s.field.rest == nil:
			s.field.place = place
			s.scrollTo(c, view, s.placeHome(listed))
		case place != s.field.place:
			s.field.places = remember(s.field.places, s.field.place, s.scrollAt())
			s.field.place = place
			s.scrollTo(c, view, recall(s.field.places, place, s.placeHome(listed)))
		case !s.field.home:
			to := max(s.field.lo, min(s.field.scroll, s.field.hi))
			if atEnd {
				to = s.field.hi
			}
			if to != s.field.scroll {
				s.field.home, s.field.homeTo = true, to
			}
		default:
			if (listed || reached > 0) && abs32(s.field.homeTo-reached) < 0.5 && s.field.hi != reached {
				s.field.homeTo = s.field.hi
			} else {
				s.field.homeTo = max(s.field.lo, min(s.field.homeTo, s.field.hi))
			}
		}
		s.reveal(c, frames, f)
		visTop := -(s.field.base - (s.field.scroll - s.field.over.Offset()))
		drawn := s.shift(c, view, frames, f, shapes, visTop, visTop+h, animate)
		switch {
		case !animate || first || s.field.now.depth == stageSwap:
			jumpHandle(c, view, "poise-x", poise.X)
			jumpHandle(c, view, "poise-y", poise.Y)
			s.field.poise = poise
		default:
			s.field.poise = stagePoint{
				X: s.along(c, view, "poise-x", s.field.poise.X, poise.X),
				Y: s.along(c, view, "poise-y", s.field.poise.Y, poise.Y),
			}
		}
		s.comeHome(c, view, animate)
		held := s.field.hold
		if held {
			s.field.hold = false
		}
		s.requestNextFrame(c, "field-hold", held)
		live := make(map[string]bool, len(frames))
		for _, fr := range frames {
			live[fr.ID] = true
		}
		s.field.viewH = h
		heldAbove, heldBelow := rl.heldAbove, rl.heldBelow
		if animate && !first {
			rl.heldAbove = s.along(c, view, "held-above", s.field.heldAbove, rl.heldAbove)
			rl.heldBelow = s.along(c, view, "held-below", s.field.heldBelow, rl.heldBelow)
		}
		s.field.heldAbove, s.field.heldBelow = rl.heldAbove, rl.heldBelow
		footY := h - foot - pill.H - rl.heldBelow
		var origin, free, fieldPy float32
		var away [2]bool
		if listed {
			origin = s.field.base - (s.field.scroll - s.field.over.Offset())
			fieldPy = s.field.fieldPillY
			if first {
				fieldPy = footY
			}
		} else {
			horizon := h/2 - s.field.poise.Y - (s.field.scroll - s.field.over.Offset())
			origin = horizon
			free = horizon - pill.H/2
			bound := h/2 - poise.Y - (s.field.scroll - s.field.over.Offset()) - pill.H/2
			away = [2]bool{bound > h-foot-pill.H-rl.below, bound < top+rl.above}
			fieldPy = max(top+rl.heldAbove, min(free, footY))
			s.field.fieldPillY = fieldPy
			if away[0] != away[1] {
				dir := 0
				if away[1] {
					dir = 1
				}
				blocked := s.ribbons(c, k, w/2, targetPillW, pill.H, dir)
				rl.places, rl.above, rl.below = blocked.places, blocked.above, blocked.below
			}
		}
		pin := float32(0)
		if listed {
			pin = 1
		}
		if animate {
			pin = s.along(c, view, "pin", s.field.pin, pin)
		}
		s.field.pin = pin
		py := fieldPy + (footY-fieldPy)*pin
		if animate && !first && s.field.changeT >= 0 {
			restY := h - foot - pill.H - heldBelow
			if !listed {
				free := h/2 - poise.Y - (s.scrollAt() - s.field.over.Offset()) - pill.H/2
				restY = max(top+heldAbove, min(free, restY))
			}
			py = s.along(c, view, "pill-y", s.field.pillY, restY)
		}
		s.field.pillY = py
		for side, put := range away {
			v := float32(0)
			if put {
				v = 1
			}
			s.field.away[side] = followHandle(c, view, fmt.Sprint("away-", side), v, components.MotionQuick, animate)
		}
		s.field.offered = swapOffered(s.field.swapT)
		var drawnAbove, drawnBelow float32
		for _, fr := range drawn {
			if _, ok := s.field.shown[fr.ID]; !ok {
				continue
			}
			if fr.Rect.Y < 0 {
				drawnAbove = max(drawnAbove, -fr.Rect.Y)
			}
			if fr.Rect.Y+fr.Rect.H > 0 {
				drawnBelow = max(drawnBelow, fr.Rect.Y+fr.Rect.H)
			}
		}
		topFade, bottomFade := min(top, max(0, drawnAbove-origin)), min(top, max(0, origin+drawnBelow-h))
		topFade = followHandle(c, view, "top-fade", topFade, components.MotionQuick, animate)
		bottomFade = followHandle(c, view, "bottom-fade", bottomFade, components.MotionQuick, animate)
		var stuckTop, stuckFoot float32
		if listed {
			stuckTop, stuckFoot = 0, origin+drawnBelow-s.field.viewBottom
		} else {
			stuckTop, stuckFoot = top+rl.heldAbove-free, free-footY
		}
		if stuckFoot > 0 {
			s.field.stuckFoot = true
		} else if stuckTop > 0 {
			s.field.stuckFoot = false
		}
		s.field.stuck = max(0, min(1, stuckTop/foot), min(1, stuckFoot/foot))
		s.field.stuck = followHandle(c, view, "stuck", s.field.stuck, components.MotionQuick, animate)
		atFoot := s.field.stuckFoot
		var flip float32
		if !listed {
			over := s.field.away[0] - s.field.away[1]
			if away[0] != away[1] {
				if away[0] {
					over = 1
				} else {
					over = -1
				}
			}
			if over > 0 {
				atFoot, flip = true, over
			} else if over < 0 {
				atFoot, flip = false, -over
			}
		}
		baseEdge, rawExtra := py+pill.H+rl.heldBelow+10*k, max(0, rl.below-rl.heldBelow)
		side := 0
		if atFoot {
			baseEdge, rawExtra = h-(py-rl.heldAbove)+10*k, max(0, rl.above-rl.heldAbove)
			side = 1
		}
		baseEdge = max(0, baseEdge)
		if rawExtra > 0 {
			s.field.backdropSpan = rawExtra
		}
		ribbonTarget := float32(0)
		ribbonAnim := components.Glide(components.MotionQuick)
		if rawExtra > 0 {
			ribbonTarget = 1
			ribbonAnim = components.Settle(components.MotionScene)
		}
		ribbonFade := ribbonTarget
		if animate && !first {
			ribbonFade = components.FollowSpec(c, handleAnimKey{view.Key(), "backdrop-ribbons"}, ribbonTarget, ribbonAnim, true)
		} else {
			jumpHandle(c, view, "backdrop-ribbons", ribbonTarget)
		}
		if rawExtra == 0 {
			flip = 0
		}
		ribbonFade = max(0, min(1, max(ribbonFade, flip))) * s.field.offered * (1 - s.field.away[side])
		shown := max(s.field.stuck, flip*s.field.offered)
		ribbonSpan := s.field.backdropSpan
		if ribbonFade <= 0.001 {
			ribbonFade = 0
			if rawExtra == 0 {
				s.field.backdropSpan = 0
				ribbonSpan = 0
			}
		}
		edge := baseEdge + ribbonSpan*ribbonFade
		s.field.backdrop = edge
		view.Body(func() {
			ui.Key(c, "title-band", func() {
				ui.Box(c).Float().InsetTop(0).InsetLeft(0).InsetRight(0).H(ui.Px(titleLine(c))).DragWindow()
			})
			at := stagePoint{X: w/2 + s.field.poise.X, Y: origin}
			swapping := s.field.from != nil && s.field.now.depth == stageSwap
			if swapping {
				at = stagePoint{X: w/2 + poise.X, Y: s.field.base - (s.field.scroll - s.field.over.Offset())}
			}
			s.field.origin = at
			s.bandNames(c, semantic, f, marks, at, m, animate)
			parting := s.field.parts != nil || s.field.parted
			s.field.parted = false
			for _, fr := range drawn {
				cd, ok := s.field.shown[fr.ID]
				if !ok {
					continue
				}
				from := at
				if swapping && !live[fr.ID] {
					from = s.field.swapFrom
				}
				if y := from.Y + fr.Rect.Y; y > h+h/2 || y+fr.Rect.H < -h/2 {
					if live[fr.ID] {
						s.unbuilt(cd, fr.Rect)
					}
					continue
				}
				if parting {
					from.X += s.partOf(c, view, fr.ID, animate)
				}
				s.cardView(c, semantic, fr, cd, s.field.shownShape[fr.ID], from, live[fr.ID], m, animate)
			}
			if s.field.drag != nil {
				ui.Key(c, "arrange", func() {
					s.arrangeTargets(c, semantic, drawn, at, m, animate)
				})
			} else {
				s.field.parts = nil
			}
			if topFade > 0 || bottomFade > 0 {
				ground := semantic.Surface.Background
				ui.Key(c, "field-edges", func() {
					ui.Box(c).Float().Pos(0, 0).Size(ui.Px(w), ui.Px(h)).PassThrough().
						Draw(func(p *ui.Canvas, r geom.RectF) {
							s.field.edges.Paint(p, r, ground, topFade, bottomFade)
						})
				})
			}
			if shown > 0 {
				ui.Key(c, "pill-backdrop", func() {
					s.pillBackdrop(c, semantic, w, edge, backdropFade*k, ribbonFade, shown, atFoot, listed)
				})
			}
			ui.Key(c, "horizon", func() {
				s.horizonView(c, semantic, stageRect{X: w/2 - pill.W/2, Y: py, W: pill.W, H: pill.H}, targetPillW, rl, w, k, animate)
			})
		})
		})
	}
	ui.Key(c, "field", func() {
		components.AttachContextMenu(c, semantic, locales.Field(), s.fieldMenu, renderField, passiveContextMenuOpts())
	})
}

func (s *State) pillBackdrop(c *ui.Ctx, semantic theme.Theme, w, edge, fade, ribbonFade, shown float32, foot, listed bool) {
	held := edge * ribbonFade
	reach := edge + fade*ribbonFade
	place := func(b ui.Handle, from float32) {
		if foot {
			b.InsetBottom(from)
		} else {
			b.InsetTop(from)
		}
	}
	dirY := float32(-1)
	if foot {
		dirY = 1
	}
	tintOpacity := shown * (1 - 0.18*ribbonFade)
	if held > 0 {
		ui.Key(c, "blur-held", func() {
			bh := ui.Box(c).Float().InsetLeft(0).Size(ui.Px(w), ui.Px(held)).
				Opacity(shown).PassThrough().
				Blur(ui.Blur{
					Radius:   8,
					Backdrop: true,
				})
			place(bh, 0)
		})
	}
	if reach > held {
		ui.Key(c, "blur-fade", func() {
			b := ui.Box(c).Float().InsetLeft(0).Size(ui.Px(w), ui.Px(reach-held)).
				Opacity(shown).PassThrough().
				Blur(ui.Blur{
					Radius:      8,
					Backdrop:    true,
					Progressive: true,
					DirY:        dirY,
					StartFrac:   0,
				})
			place(b, held)
		})
	}
	ground := semantic.Surface.Background
	reduceTransp := c.Env().Preferences.ReduceTransparency
	if held > 0 {
		ui.Key(c, "tint-held", func() {
			g := ground.ScaleAlpha(softEdge)
			if reduceTransp {
				g = ground
			}
			hb := ui.Box(c).Float().InsetLeft(0).Size(ui.Px(w), ui.Px(held)).
				Opacity(tintOpacity).PassThrough().Bg(g)
			place(hb, 0)
		})
	}
	ui.Key(c, "tint-fade", func() {
		eb := ui.Box(c).Float().InsetLeft(0).Size(ui.Px(w), ui.Px(max(0, reach-held))).
			Opacity(tintOpacity).PassThrough()
		if reduceTransp {
			eb.Bg(ground)
		} else {
			angle := float32(180)
			if foot {
				angle = 0
			}
			eb.BgBrush(ui.LinearGradient(angle, ui.ColorStop(0, ground.ScaleAlpha(softEdge)), ui.ColorStop(1, ground.WithAlpha(0))))
		}
		place(eb, held)
	})
	if listed {
		ui.Key(c, "hit", func() {
			hb := ui.Box(c).Float().InsetLeft(0).Size(ui.Px(w), ui.Px(edge)).Opaque()
			place(hb, 0)
		})
	}
}

const backdropFade = 32
const softEdge = 0.85

func lean(need, room float32) float32 {
	if need <= 0 || room <= 0 {
		return 0
	}
	return need / (1 + need/room)
}
