package shell

import (
	"fmt"

	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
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
	renderField := func(c *ui.Ctx, outer ui.Node) {
		outer.Absolute().Pos(x, 0).Size(ui.Px(w), ui.Px(h)).Clip(ui.ClipRect).
			Access(ui.Access{Role: input.RoleGroup, Label: locales.Field()})
		if hidden {
			s.leaveSettings()
			outer.PassThrough().Disabled(true).Opacity(0)
			return
		}
		if look.Offset.X != 0 {
			outer.TranslateX(look.Offset.X)
		}
		s.notePlace()
		outer.Body(func() {
			viewRef := ui.Use[ui.Ref](c)
			view := ui.Box(c).Ref(viewRef).Fill().Focusable().TabIndex(-1).Input(ui.Input{
				OnScroll: func(ev *ui.InputEvent) {
					s.fieldScroll(c, ev)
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
			pillWCh := components.SpringChannelSpec(c, handleAnimKey{view.Key(), "pill-w"}, targetPillW, pillAnim, animate)
			pillW := max(0, min(w, pillWCh.Value()))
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
			liveShift := s.peekShift(c, view, animate)
			var scrolling bool
			s.field.scroll, scrolling = components.OverscrollPanel.Step(&s.field.axis,
				s.field.scroll, s.field.lo, s.field.hi, h, s.Settings.UIFontSize, s.frameNow(c), animate)
			if scrolling {
				c.RequestFrame()
			}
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
			manual := s.frameNow(c).Before(s.field.manual) || s.field.axis.WheelMoving()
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
			visTop := -(s.field.base - (s.field.scroll - s.field.axis.Overscroll()))
			drawn := s.shift(c, view, frames, f, shapes, visTop, visTop+h, animate, liveShift)
			switch {
			case !animate || first || s.field.now.depth == stageSwap:
				springHandle(c, view, "poise-x", poise.X, components.MotionScene, false)
				springHandle(c, view, "poise-y", poise.Y, components.MotionScene, false)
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
			if held {
				c.RequestFrame()
			}
			live := make(map[string]bool, len(frames))
			for _, fr := range frames {
				live[fr.ID] = true
			}
			s.field.viewH = h
			heldAbove, heldBelow := rl.heldAbove, rl.heldBelow
			var heldAboveCh, heldBelowCh ui.Channel
			heldL1 := false
			if animate && !first {
				if s.field.changeT >= 0 {
					rl.heldAbove = s.along(c, view, "held-above", s.field.heldAbove, rl.heldAbove)
					rl.heldBelow = s.along(c, view, "held-below", s.field.heldBelow, rl.heldBelow)
				} else {
					heldL1 = true
					heldAboveCh = springHandle(c, view, "held-above", heldAbove, components.MotionScene, true)
					heldBelowCh = springHandle(c, view, "held-below", heldBelow, components.MotionScene, true)
					rl.heldAbove, rl.heldBelow = heldAboveCh.Value(), heldBelowCh.Value()
					if heldAboveCh.Active(c) {
						ui.OnSettle(c, heldAboveCh, func() { s.markDirty() })
					}
					if heldBelowCh.Active(c) {
						ui.OnSettle(c, heldBelowCh, func() { s.markDirty() })
					}
				}
			} else {
				heldAboveCh = springHandle(c, view, "held-above", heldAbove, components.MotionScene, false)
				heldBelowCh = springHandle(c, view, "held-below", heldBelow, components.MotionScene, false)
			}
			s.field.heldAbove, s.field.heldBelow = rl.heldAbove, rl.heldBelow
			footY := h - foot - pill.H - rl.heldBelow
			var origin, free, fieldPy float32
			var away [2]bool
			if listed {
				origin = s.field.base - (s.field.scroll - s.field.axis.Overscroll())
				fieldPy = s.field.fieldPillY
				if first {
					fieldPy = footY
				}
			} else {
				horizon := h/2 - s.field.poise.Y - (s.field.scroll - s.field.axis.Overscroll())
				origin = horizon
				free = horizon - pill.H/2
				bound := h/2 - poise.Y - (s.scrollAt() - s.field.axis.Overscroll()) - pill.H/2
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
					free := h/2 - poise.Y - (s.scrollAt() - s.field.axis.Overscroll()) - pill.H/2
					restY = max(top+heldAbove, min(free, restY))
				}
				py = s.along(c, view, "pill-y", s.field.pillY, restY)
			}
			s.field.pillY = py
			for side, put := range away {
				v := boolFloat(put)
				ch := springHandle(c, view, fmt.Sprint("away-", side), v, components.MotionQuick, animate)
				s.field.awayCh[side] = ch
				s.field.away[side] = ch.Value()
				if ch.Active(c) {
					ui.OnSettle(c, ch, func() { s.markDirty() })
				}
			}
			s.field.offered = swapOffered(s.field.swapT)
			homingL1 := s.field.homing && !s.field.shiftActive && s.field.changeT < 0
			l1Moving := s.field.shiftActive || homingL1
			if s.field.shiftActive {
				px0, px1 := s.alongRange("poise-x", s.field.poise.X)
				py0, py1 := s.alongRange("poise-y", s.field.poise.Y)
				s0, s1 := s.alongRange("scroll", s.field.scroll)
				over := s.field.axis.Overscroll()
				if listed {
					s.field.shiftOrigin = [2]stagePoint{
						{X: w/2 + px0, Y: s.field.base - (s0 - over)},
						{X: w/2 + px1, Y: s.field.base - (s1 - over)},
					}
				} else {
					s.field.shiftOrigin = [2]stagePoint{
						{X: w/2 + px0, Y: h/2 - py0 - (s0 - over)},
						{X: w/2 + px1, Y: h/2 - py1 - (s1 - over)},
					}
				}
				p0, p1 := s.alongRange("pill-y", py)
				s.field.shiftPillY = [2]float32{p0, p1}
				// When returning from or entering a far-scrolled view where the pill was
				// clamped to the viewport edge, align entering cards (those without an
				// explicit enter rect) to the pill's visual horizon rather than the
				// off-screen scroll origin so they ride smoothly in lockstep with the
				// pill instead of sweeping across it.
				if !listed && s.field.shiftEnter.Empty() {
					enterOriginY0 := s.field.shiftOrigin[1].Y + (p0 - p1)
					if enterDeltaY := enterOriginY0 - s.field.shiftOrigin[0].Y; abs32(enterDeltaY) > 0.25 {
						for id, tr := range s.field.shiftTracks {
							if tr.fadeStart > 0 {
								tr.startRect.Y += enterDeltaY
								s.field.shiftTracks[id] = tr
							}
						}
					}
				}
			}
			fadeFrames := drawn
			if s.field.shiftActive {
				fadeFrames = frames
			}
			var drawnAbove, drawnBelow float32
			for _, fr := range fadeFrames {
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
			targetOrigin, targetFree, targetFootY, targetHeldAbove := origin, free, footY, rl.heldAbove
			if l1Moving {
				destScroll := s.scrollAt() - s.field.axis.Overscroll()
				targetFootY = h - foot - pill.H - heldBelow
				targetHeldAbove = heldAbove
				if listed {
					targetOrigin = s.field.base - destScroll
				} else {
					targetOrigin = h/2 - poise.Y - destScroll
					targetFree = targetOrigin - pill.H/2
				}
			}
			topFadeTarget, bottomFadeTarget := min(top, max(0, drawnAbove-targetOrigin)), min(top, max(0, targetOrigin+drawnBelow-h))
			var stuckTop, stuckFoot float32
			if listed {
				stuckTop, stuckFoot = 0, targetOrigin+drawnBelow-s.field.viewBottom
			} else {
				stuckTop, stuckFoot = top+targetHeldAbove-targetFree, targetFree-targetFootY
			}
			if stuckFoot > 0 {
				s.field.stuckFoot = true
			} else if stuckTop > 0 {
				s.field.stuckFoot = false
			}
			stuckTarget := max(0, min(1, stuckTop/foot), min(1, stuckFoot/foot))
			stuckCh := springHandle(c, view, "stuck", stuckTarget, components.MotionQuick, animate)
			s.field.stuckCh = stuckCh
			s.field.stuck = stuckCh.Value()
			if stuckCh.Active(c) {
				ui.OnSettle(c, stuckCh, func() { s.markDirty() })
			}
			backdropPy := py
			backdropHeldAbove, backdropHeldBelow := rl.heldAbove, rl.heldBelow
			if s.field.shiftActive {
				if stuckTarget > 0 || away[0] != away[1] {
					backdropPy = s.field.shiftPillY[1]
					backdropHeldAbove, backdropHeldBelow = heldAbove, heldBelow
				} else {
					backdropPy = s.field.shiftPillY[0]
					backdropHeldAbove, _ = s.alongRange("held-above", rl.heldAbove)
					backdropHeldBelow, _ = s.alongRange("held-below", rl.heldBelow)
				}
			}
			computeBackdrop := func(stuckVal, away0, away1, ribbonFadeRaw float32) (edge, ribbonFade, shown float32, atFoot bool) {
				atFoot = s.field.stuckFoot
				var flip float32
				if !listed {
					over := away0 - away1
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
				baseEdge, rawExtra := backdropPy+pill.H+backdropHeldBelow+10*k, max(0, rl.below-rl.heldBelow)
				side := 0
				if atFoot {
					baseEdge, rawExtra = h-(backdropPy-backdropHeldAbove)+10*k, max(0, rl.above-rl.heldAbove)
					side = 1
				}
				baseEdge = max(0, baseEdge)
				if rawExtra > 0 {
					s.field.backdropSpan = rawExtra
				}
				awaySide := away0
				if side == 1 {
					awaySide = away1
				}
				if rawExtra == 0 {
					flip = 0
				}
				ribbonFade = max(0, min(1, max(ribbonFadeRaw, flip))) * s.field.offered * (1 - awaySide)
				shown = max(stuckVal, flip*s.field.offered)
				ribbonSpan := s.field.backdropSpan
				if ribbonFade <= 0.001 {
					ribbonFade = 0
					if rawExtra == 0 {
						s.field.backdropSpan = 0
						ribbonSpan = 0
					}
				}
				edge = baseEdge + ribbonSpan*ribbonFade
				return edge, ribbonFade, shown, atFoot
			}
			rawExtraPreview := max(0, rl.below-rl.heldBelow)
			if s.field.stuckFoot || (!listed && away[0] && !away[1]) {
				rawExtraPreview = max(0, rl.above-rl.heldAbove)
			}
			ribbonTarget := float32(0)
			ribbonAnim := components.Glide(components.MotionQuick)
			if rawExtraPreview > 0 {
				ribbonTarget = 1
				ribbonAnim = components.Settle(components.MotionScene)
			}
			ribbonFadeCh := springHandleSpec(c, view, "backdrop-ribbons", ribbonTarget, ribbonAnim, animate && !first)
			edgeInit, _, _, _ := computeBackdrop(s.field.stuck, s.field.away[0], s.field.away[1], ribbonFadeCh.Value())
			s.field.backdrop = edgeInit
			view.Body(func() {
				ui.Key(c, "title-band", func() {
					ui.Box(c).Absolute().InsetTop(0).InsetLeft(0).InsetRight(0).H(ui.Px(titleLine(c))).DragWindow()
				})
				at := stagePoint{X: w/2 + s.field.poise.X, Y: origin}
				swapping := s.field.from != nil && s.field.now.depth == stageSwap
				if swapping {
					at = stagePoint{X: w/2 + poise.X, Y: s.field.base - (s.field.scroll - s.field.axis.Overscroll())}
				}
				s.field.origin = at
				bandAt := at
				if s.field.shiftActive {
					bandAt = s.field.shiftOrigin[1]
				} else if homingL1 {
					bandAt = stagePoint{X: w/2 + poise.X, Y: targetOrigin}
				}
				s.bandNames(c, semantic, f, marks, bandAt, m, animate)
				parting := s.field.parts != nil || s.field.parted
				s.field.parted = false
				emitCards := func() {
					for _, fr := range drawn {
						cd, ok := s.field.shown[fr.ID]
						if !ok {
							continue
						}
						from := at
						if swapping && !live[fr.ID] {
							from = s.field.swapFrom
						}
						if !s.field.shiftActive {
							y := from.Y + fr.Rect.Y
							vis := !(y > h+h/2 || y+fr.Rect.H < -h/2)
							if !vis && homingL1 {
								yEnd := y - (s.field.homeTo - s.field.scroll)
								vis = !(yEnd > h+h/2 || yEnd+fr.Rect.H < -h/2)
							}
							if !vis {
								if live[fr.ID] {
									s.unbuilt(cd, fr.Rect)
								}
								continue
							}
						} else if tr, okT := s.field.shiftTracks[fr.ID]; okT {
							y0, y1 := s.field.shiftOrigin[0].Y+tr.startRect.Y, s.field.shiftOrigin[1].Y+tr.endRect.Y
							if min(y0, y1) > h+h/2 || max(y0+tr.startRect.H, y1+tr.endRect.H) < -h/2 {
								if live[fr.ID] {
									s.unbuilt(cd, fr.Rect)
								}
								continue
							}
						}
						if parting {
							partCh := s.partOfChannel(c, view, fr.ID, animate)
							ui.Key(c, "part-"+fr.ID, func() {
								ui.Box(c).Absolute().Pos(0, 0).PassThrough().
									Bind().TranslateX(partCh).Body(func() {
									s.cardView(c, semantic, fr, cd, s.field.shownShape[fr.ID], from, live[fr.ID], m, animate)
								})
							})
						} else {
							s.cardView(c, semantic, fr, cd, s.field.shownShape[fr.ID], from, live[fr.ID], m, animate)
						}
					}
				}
				if homingL1 {
					ui.Box(c).Absolute().Fill().PassThrough().
						Bind().TranslateY(s.field.homingCh.Mul(c, -1).Add(c, s.field.scroll)).
						Body(emitCards)
				} else {
					emitCards()
				}
				if s.field.drag != nil {
					ui.Key(c, "arrange", func() {
						s.arrangeTargets(c, semantic, drawn, at, m, animate)
					})
				} else {
					s.field.parts = nil
				}
				ui.Key(c, "field-edges", func() {
					ui.Scope(c, func(c *ui.Ctx) {
						topFade := springHandle(c, view, "top-fade", topFadeTarget, components.MotionQuick, animate).Observe(c)
						bottomFade := springHandle(c, view, "bottom-fade", bottomFadeTarget, components.MotionQuick, animate).Observe(c)
						if topFade > 0 || bottomFade > 0 {
							ground := semantic.Surface.Background
							ui.Box(c).Absolute().Pos(0, 0).Size(ui.Px(w), ui.Px(h)).PassThrough().
								Draw(func(p *ui.Canvas, r geom.RectF) {
									s.field.edges.Paint(p, r, ground, topFade, bottomFade)
								})
						}
					})
				})
				ui.Key(c, "pill-backdrop", func() {
					ui.Scope(c, func(c *ui.Ctx) {
						stuckVal := stuckCh.Observe(c)
						away0 := s.field.awayCh[0].Observe(c)
						away1 := s.field.awayCh[1].Observe(c)
						ribbonRaw := ribbonFadeCh.Observe(c)
						s.field.stuck = stuckVal
						s.field.away[0], s.field.away[1] = away0, away1
						edge, ribbonFade, shown, atFoot := computeBackdrop(stuckVal, away0, away1, ribbonRaw)
						s.field.backdrop = edge
						if shown > 0 {
							s.pillBackdrop(c, semantic, w, edge, backdropFade*k, ribbonFade, shown, atFoot, listed)
						}
					})
				})
				ui.Key(c, "horizon", func() {
					wrap := ui.Box(c).Absolute().Fill().PassThrough()
					if s.field.shiftActive && abs32(s.field.shiftPillY[1]-s.field.shiftPillY[0]) > 0.25 {
						u := s.field.shiftCh.Clamp(c, 0, 1)
						if s.field.changeFrom > 0 {
							u = s.field.shiftCh.Remap(c, s.field.changeFrom, 1, 0, 1)
						}
						wrap.Bind().TranslateY(ui.Lerp(c, s.field.shiftPillY[0]-py, s.field.shiftPillY[1]-py, u))
					} else if homingL1 && !listed {
						wrap.Bind().TranslateY(s.field.homingCh.Mul(c, -1).Add(c, s.field.scroll+free).Clamp(c, top+rl.heldAbove, footY).Add(c, -py))
					} else if heldL1 && listed && heldBelowCh.Active(c) {
						wrap.Bind().TranslateY(heldBelowCh.Mul(c, -1).Add(c, rl.heldBelow))
					}
					wrap.Body(func() {
						s.horizonView(c, semantic, stageRect{X: w/2 - pill.W/2, Y: py, W: pill.W, H: pill.H}, pillWCh, targetPillW, rl, w, k, animate)
					})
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
	place := func(b ui.Node, from float32) {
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
			bh := ui.Box(c).Absolute().InsetLeft(0).Size(ui.Px(w), ui.Px(held)).
				Opacity(shown).PassThrough().
				BackdropFilters(ui.FilterBlur(8))
			place(bh, 0)
		})
	}
	if reach > held {
		ui.Key(c, "blur-fade", func() {
			b := ui.Box(c).Absolute().InsetLeft(0).Size(ui.Px(w), ui.Px(reach-held)).
				Opacity(shown).PassThrough().
				BackdropFilters(ui.FilterProgressiveBlur(8, 0, dirY, 0))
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
			hb := ui.Box(c).Absolute().InsetLeft(0).Size(ui.Px(w), ui.Px(held)).
				Opacity(tintOpacity).PassThrough().Bg(g)
			place(hb, 0)
		})
	}
	ui.Key(c, "tint-fade", func() {
		eb := ui.Box(c).Absolute().InsetLeft(0).Size(ui.Px(w), ui.Px(max(0, reach-held))).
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
			hb := ui.Box(c).Absolute().InsetLeft(0).Size(ui.Px(w), ui.Px(edge)).Opaque()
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
