package shell

import (
	"math"
	"time"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/motion"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

// The desk is where sheets are written (references/field-and-desk.md):
// the open sheets side by side in one strip that scrolls sideways, beside
// the panes, each column as tall as the window. Where they stand follows
// from what is open and in what order, never from where anyone put them:
// one sheet alone fills the desk, its page at reading measure; two share
// it by halves; more go on along the strip, two or three to a window as
// the window holds them (stagePerWindow). Pickers stand among them, each
// after the sheet it follows (desk_columns.go, desk_pickers.go).
//
// Everything on the strip moves on one motion (deskMotion): a column
// made opens out where it stands as its neighbours make room, one closed
// folds away as they close up, a sheet coming in front is travelled to,
// and the strip's own moves, to a column pressed in the overview or one
// it comes to rest near, go the same way. A touchpad's swipe, Shift and
// the wheel, or a drag on the strip moves along it freely, stretching
// past its ends; where it comes to rest by itself near a column's start,
// the column pins to the desk's edge, as a magnet takes what comes near it
// (magnet). The sheet in front is always brought into view. There is no
// zoom: the strip is how the desk is gone through.
//
// The sheets' columns are desk_sheets.go, the column in front
// desk_front.go, and the overview at the foot desk_scrub.go.

const (
	// flingCarry is how far a drag let go carries the strip on, in seconds
	// of the speed it was let go at.
	flingCarry = float32(0.25)
	// columnGap is the line between the strip's columns, in the window's
	// points whatever the type's size.
	columnGap = 1
	// magnetReach is how near a column's start the strip, come to rest,
	// is pinned to it, at the reference type size; magnetQuiet how long
	// the strip's input is quiet before it counts as come to rest.
	magnetReach = 72
	magnetQuiet = 90 * time.Millisecond
	// magnetHeld is how long after the last input fingers still on the
	// touchpad keep the strip from being pinned, should they lift without
	// a word.
	magnetHeld = 400 * time.Millisecond
)

type deskState struct {
	// strip is where the strip is scrolled to, and over how far past its
	// ends it is pulled; viewport is its window, spans its columns as last
	// laid out, from the first column's start.
	strip         ui.ScrollState
	over          motion.Overscroll
	viewport      geom.RectF
	flowOrigin    float32
	colBounds     map[string]geom.RectF
	spans         []stageSpan
	stripDragging bool
	// inputs counts the strip's input; touching is whether fingers are on
	// the touchpad; still is where the strip stood the build before, and
	// armed whether it was scrolled by hand since it was last pinned
	// (magnet).
	inputs   int
	inputAt  time.Time
	touching bool
	still    float32
	armed    bool
	// front is the column in front as the frame began (keepDesk).
	front string
	// bring is the key of a column to bring into view as it is built, at
	// once with bringAtOnce (bringInView).
	bring       string
	bringAtOnce bool
	// at is the key of the column in front; held is that of the column
	// the keyboard was in as the strip was last built, and holding where
	// it is as it is being built; pointer is where the pointer was in the
	// window, and pointed whether it moved since; claim is a column to give
	// the keyboard to as it is built (desk_front.go).
	at, held, holding string
	pointer           components.PtF
	nextPointer       components.PtF
	pointerOver       bool
	pointed           bool
	claim             string
	// scrub is the scrubber's (desk_scrub.go).
	scrub scrubState
	// switcher is the scrubber grown open (desk_switch.go).
	switcher switchState
	// columns are the desk's open sheet columns as last built (desk_columns.go);
	// pages is a reusable scratch lookup by column across frames.
	columns []deskColumn
	pages   map[string]Page
	// built is whether the desk was built before.
	built bool
	// wrote is when the pages were last written, as they tell it, and
	// wroteAt the frame's time that first saw it (headShown).
	wrote, wroteAt time.Time
	// rail and railColumn keep the active sheet's page outline rail state
	// across frames (rail.go).
	rail       railState
	railColumn string
}

func (s *State) stripX() float32 {
	x, _ := s.desk.strip.Offset()
	return x
}

func (s *State) stripMaxX() float32 {
	cw, _ := s.desk.strip.ContentSize()
	vw, _ := s.desk.strip.ViewportSize()
	return max(0, cw-vw)
}

func (s *State) moveStrip(to float32, animate bool) {
	to = max(0, to)
	if animate {
		s.desk.strip.AnimateTo(to, 0)
		return
	}
	s.desk.strip.ScrollTo(to, 0)
}

// deskView draws the desk where the scene stands it: its strip of
// columns, its overview, and the statistics of the sheet in front. Seen
// from the field it stands in its corner, what it holds taking no input
// (leanDesk).
func (s *State) deskView(c *ui.Ctx, semantic theme.Theme, layout theme.Layout, scene stageScene, rest stageRect, viewCh ui.Float, settled bool, w, h float32, animate bool) {
	k := s.Settings.UIFontSize / theme.DefaultUIFontSize
	gutter := layout.ContentGutter * k
	on := s.OnDesk()
	flying := !settled
	deskHovered := ui.Use(c, func() *bool { return new(bool) })
	renderArea := func(c *ui.Ctx, area ui.Handle) {
		area.Float().Pos(0, 0).Size(ui.Px(w), ui.Px(h)).Bg(semantic.Surface.Background)
		frame := s.leanDesk(c, area, semantic, scene.Desk, rest, viewCh, w, h, scene.Upright, flying)
		if on && settled {
			s.followPointer(c, area)
		} else {
			s.desk.pointed = false
			if !on && settled {
			area.OnHover(s.hoverSetter(deskHovered))
			} else {
				*deskHovered = false
			}
		}
		area.Body(func() {
			content := ui.Col(c).H(ui.Flex(1)).MinH(ui.Px(0)).W(ui.Pct(1))
			if !on {
				content = content.PassThroughSubtree().Disabled(true)
			} else if flying {
				content = content.PassThroughSubtree()
			}
			lean := flying || scene.Upright < 1
			if frame.geomBound {
				content = content.BindRadius(frame.cornerCh).Clip(ui.ClipRounded)
			} else if lean && frame.corner > 0.25 {
				content = content.Radius(frame.corner).Clip(ui.ClipRounded)
			}
			if lean && frame.edge.Premul()[3] > 0 {
				content = content.Border(ui.Border{
					Width:    frame.width,
					Color:    frame.edge,
					Position: ui.BorderOverlay,
				})
				if frame.geomBound {
					content = content.BindBorderWidth(frame.widthCh)
				}
				if frame.edgeBound {
					content = content.BindBorderOpacity(frame.edgeCh)
				}
			}
			deskAnimate := animate && settled
			content.Body(func() {
				held := ui.Col(c).H(ui.Flex(1)).MinH(ui.Px(0)).W(ui.Pct(1))
				held.Body(func() {
					// All of it, on the desk or resting in its block, so it never
					// changes its layout on the way between. Its columns take their
					// places at once while leaning, the desk's own motion the only
					// one, so a sheet opened alongside from the field comes up
					// already in its place.
					s.deskStrip(c, semantic, on && settled, deskAnimate && on)
					s.deskFoot(c, semantic, gutter, deskAnimate)
					s.statistics(c, semantic, layout, gutter, deskAnimate)
					s.deskEmpty(c, semantic, *deskHovered, w, h, k, deskAnimate)
				})
			})
			if !on {
				s.deskDrops(c, semantic, area, scene.Desk.Scale, animate)
				if len(s.Open) > 0 {
					ui.Key(c, "desk-ctx", func() {
						components.AttachContextMenu(c, semantic, locales.GoToDesk(), s.openSheetsMenu, func(c *ui.Ctx, h ui.Handle) {
							h.Float().Fill()
						}, passiveContextMenuOpts())
					})
				}
			}
		})
	}
	ui.Key(c, "desk", func() {
		renderArea(c, ui.Col(c))
	})
}

// deskDrops makes the desk, resting in its lane at scale, take sheets
// dropped on it, or the tray whole: they open on it beside the sheet in
// front, the field staying in front. It is ringed while they are over it.
func (s *State) deskDrops(c *ui.Ctx, semantic theme.Theme, area ui.Handle, scale float32, animate bool) {
	over := s.dragOn(c, area, takes{sheets: true}, func(dropped shellDrag) {
		for _, id := range s.carried(dropped) {
			s.Library.OpenSheet(id, true)
		}
		s.delivered(dropped)
	})
	lit := followHandle(c, area, "drop", boolFloat(over), components.MotionQuick, animate)
	if lit > 0.001 {
		k := s.Settings.UIFontSize / theme.DefaultUIFontSize
		width, ring := 2/max(scale, 0.01), semantic.Accent.Foreground.ScaleAlpha(lit)
		ui.Box(c).Float().Fill().PassThrough().
			Radius(laneRadius * k / max(scale, 0.01)).
			Border(ui.Border{Width: width, Color: ring})
	}
}

// deskEmpty draws the empty desk placeholder so that resting in the lane
// and returning with the last sheet closed share the desk's single path.
func (s *State) deskEmpty(c *ui.Ctx, semantic theme.Theme, hovered bool, w, h, k float32, animate bool) {
	ui.Presence(c, len(s.Open) == 0, emptySpec(animate), func(c *ui.Ctx, st ui.PresenceState) {
		rest := s.deskRest(w, h)
		inv := max(w, 1) / max(rest.W, 1)
		visible := max(0, w-rest.X) * inv
		radius := deskCorner(k, 1-s.view) * inv
		box := ui.Row(c).Float().Pos(0, 0).Size(ui.Px(w), ui.Px(h))
		hover := hoverAmount(c, box, hovered, animate)
		line := components.Blend(semantic.Border.Default, semantic.Accent.Foreground, hover)
		box.Pad(ui.Edge{Right: max(0, w-visible)}).Align(ui.AlignCenter, ui.AlignCenter).
			BindOpacity(st.Progress).
			Draw(func(p *ui.Canvas, r geom.RectF) { components.DashedOutline(p, r, radius, inv, line) })
		box.Body(func() {
			components.Icon(c, components.IconNewSheet.SVG(), 18*k*inv, semantic.Icon.Muted)
		})
	})
}

func emptySpec(animate bool) ui.PresenceSpec {
	if !animate {
		snap := ui.SpringSpec{Instant: true}
		return ui.PresenceSpec{Enter: snap, Exit: snap}
	}
	sp := components.Glide(components.MotionScene)
	return ui.PresenceSpec{Enter: sp, Exit: sp}
}

// deskStrip draws the strip's columns.
func (s *State) deskStrip(c *ui.Ctx, semantic theme.Theme, interactive, animate bool) {
	scale := s.Settings.UIFontSize
	k := scale / theme.DefaultUIFontSize
	strip := ui.Box(c).H(ui.Flex(1)).MinH(ui.Px(0)).W(ui.Pct(1)).
		Scroll(ui.ScrollOpts{
			State:  &s.desk.strip,
			Axes:   ui.ScrollHorizontal,
			Spring: components.Glide(components.MotionPanel),
			OnOffset: func(x, _ float32) {
				if len(s.desk.spans) >= 2 && x != s.desk.scrub.x {
					s.markDirty()
				}
			},
		})
	strip.OnLayout(func(b, _ geom.RectF) {
		if s.desk.viewport.W > 0 && float32(b.W) != float32(s.desk.viewport.W) {
			s.bringInView(s.desk.at, true)
		}
		if s.desk.viewport != b {
			s.desk.viewport = b
			s.markRelayout()
		}
	})
	viewport := s.desk.viewport
	// The strip goes where it is moved, and stretches past its ends as the
	// lists do; its input is counted, and the fingers followed, for the
	// magnet.
	strip.Input(ui.Input{
		OnScroll: func(ev *ui.InputEvent) {
			if ev == nil {
				return
			}
			dx := ev.DX
			if ev.Mods&input.ModShift != 0 && dx == 0 {
				dx = ev.DY
			}
			ph := motion.Phase(ev.Precise, ev.Momentum)
			lift := ev.ScrollPhase == input.ScrollPhaseEnded || ev.ScrollPhase == input.ScrollPhaseCancelled ||
				(ph == motion.Direct && ev.DX == 0 && ev.DY == 0)
			if dx == 0 && !lift {
				return
			}
			wasArmed, wasTouching := s.desk.armed, s.desk.touching
			s.desk.inputs++
			s.desk.inputAt = s.frameNow(c)
			s.desk.armed = true
			s.desk.touching = ph == motion.Direct && !lift && dx != 0
			ms := motion.ScrollState{X: s.stripX(), MaxX: s.stripMaxX()}
			if components.OverscrollPanel.Handle(&s.desk.over, surfaceEventFromInput(ev), &ms, motion.Horizontal,
				float32(s.desk.viewport.W), scale) {
				s.desk.strip.ScrollTo(ms.X, 0)
				ev.PreventDefault()
				ev.StopPropagation()
				s.markDirty()
				return
			}
			if ox, _ := s.desk.over.Offset(); lift && ox != 0 {
				ev.PreventDefault()
			}
			if !wasArmed || s.desk.touching != wasTouching || lift {
				s.markDirty()
			}
		},
	})
	s.magnet(c, k, animate)
	columns := s.deskColumns()
	shown, settled := s.columnWidth(c, strip, columns, float32(viewport.W), k, animate)
	strip.Body(func() {
		// The flow is at least as wide as the desk, its lines between the
		// columns and the room after them its own (room). A column folding
		// away takes no room, so as one closes the flow keeps its room a
		// while, easing back with it, rather than the strip being cut back
		// under it at once (Settled).
		natural := float32(0)
		if n := len(s.desk.spans); n > 0 {
			natural = s.desk.spans[n-1].End()
		}
		flow := ui.Row(c).H(ui.Pct(1)).Align(ui.AlignStart, ui.AlignStretch)
		extent := components.Settled(c, handleKey(flow, "extent"), natural, components.MotionPanel, animate)
		flow = flow.MinW(ui.Px(max(float32(viewport.W), extent)))
		flow = s.desk.over.Apply(c, flow, animate)
		// The columns' places are counted from where the first stands.
		origin := s.desk.flowOrigin
		flow.OnLayout(func(b, _ geom.RectF) {
			if ox := float32(b.X); ox != s.desk.flowOrigin {
				s.desk.flowOrigin = ox
				s.markRelayout()
			}
		})
		s.pan(flow)
		if s.desk.pages == nil {
			s.desk.pages = make(map[string]Page, len(s.Open))
		} else {
			clear(s.desk.pages)
		}
		for _, page := range s.Open {
			s.desk.pages[page.Column] = page
		}
		flow.Body(func() {
			s.desk.spans = s.desk.spans[:0]
			s.desk.holding = ""
			for i, col := range columns {
				ui.Key(c, col.key(), func() {
					s.openColumn(c, semantic, s.desk.pages[col.column], shown, settled, origin, interactive, animate)
					s.room(c, semantic, "room-"+col.key(), i+1, i == len(columns)-1)
				})
			}
			s.keyboardMoved()
		})
	})
}

// room is the room after the desk's column at, before the one after it:
// between two columns the line between them, after the last the desk's
// empty room on, which may grow.
func (s *State) room(c *ui.Ctx, semantic theme.Theme, key string, at int, last bool) {
	room := ui.Box(c).W(ui.Px(columnGap)).Shrink(0).H(ui.Pct(1)).Access(ui.Access{Label: locales.Desk()})
	line := semantic.Border.Variant
	switch {
	case last:
		// Its title line is the window's title bar, as the columns' heads
		// are.
		room.W(ui.Flex(1)).Bg(semantic.Surface.Background).Body(func() {
			if at > 0 {
				ui.Box(c).W(ui.Px(columnGap)).H(ui.Pct(1)).Bg(line)
			}
			ui.Box(c).Float().InsetTop(0).InsetLeft(0).InsetRight(0).H(ui.Px(titleLine(c))).DragWindow()
		})
	default:
		room.Bg(line)
	}
}

// pan has a drag on el move the strip, and a drag let go carry it on, to
// pin at a column's start it comes near.
func (s *State) pan(el ui.Handle) {
	el.OnPan(ui.PanOpts{
		Slop:       4,
		Cursor:     input.CursorDefault,
		DragCursor: input.CursorGrabbing,
		OnPan: func(ev *ui.PanEvent) {
			switch ev.Phase {
			case ui.PanStart:
				s.desk.stripDragging = true
				if ev.StepX != 0 {
					s.stripAt(s.stripX() - ev.StepX)
				}
			case ui.PanMove:
				if ev.StepX != 0 {
					s.stripAt(s.stripX() - ev.StepX)
				}
			case ui.PanEnd, ui.PanCancel:
				s.desk.stripDragging = false
				s.settleStrip(s.stripX() - ev.VelX*flingCarry)
			}
		},
	})
}

// stripAt puts the strip at x at once, as a drag moves it, taking it from
// any glide on its way.
func (s *State) stripAt(x float32) {
	s.desk.strip.ScrollTo(max(0, min(x, s.stripMaxX())), 0)
}

// magnet pins the strip to a column's start once, scrolled by hand, it has
// come to rest by itself near one: its input quiet a moment, the fingers
// off the touchpad, and it no longer moving. Nowhere near one, it stays
// where it stopped. While it moves it is left alone: the pull is felt only
// at the end, all at once, as a magnet takes what has come near it. Where
// the desk moves the strip itself, it goes where it is sent.
func (s *State) magnet(c *ui.Ctx, k float32, animate bool) {
	x := s.stripX()
	since := s.frameNow(c).Sub(s.desk.inputAt)
	quiet := !s.desk.inputAt.IsZero() && since >= magnetQuiet
	if s.desk.armed && !s.desk.inputAt.IsZero() && since < magnetQuiet {
		c.WakeAfter(magnetQuiet - since)
	}
	// Fingers that lifted without saying so are taken to have lifted a
	// while after the last input.
	held := s.desk.touching && !s.desk.inputAt.IsZero() && since < magnetHeld
	if s.desk.armed && held {
		c.WakeAfter(magnetHeld - since)
	}
	moved := x != s.desk.still
	s.desk.still = x
	if moved || !s.desk.armed || !quiet || held || s.desk.stripDragging {
		return
	}
	s.desk.armed = false
	maxX := s.stripMaxX()
	if rest, ok := stageNearRest(s.desk.spans, maxX, x, magnetReach*k); ok && math.Abs(float64(rest-x)) > 0.5 {
		s.moveStrip(rest, animate)
	}
}

// columnWidth is a sheet's column's width on a desk inner wide holding
// columns: the desk shared by as many sheets as it shows to a window
// (stagePerWindow), less the lines between. Between counts the column
// goes smoothly (shown), as sheets open and close or the desk is resized
// across where they meet, on el, while its sheet is set at once at the
// width it comes to (settled): its text is set again once, not on every
// frame of the way, and the column clips it as it opens out or closes up.
func (s *State) columnWidth(c *ui.Ctx, el ui.Handle, columns []deskColumn, inner, k float32, animate bool) (shown, settled float32) {
	page := s.Settings.Prose().Column() + 2*sheetPad*k
	n := float32(stagePerWindow(len(columns), inner, page, columnGap))
	settled = stageColumnWidth(inner, n, columnGap)
	// Not moving, it still keeps the count, so it goes on from there.
	if animate {
		n = components.FollowSpec(c, handleKey(el, "columns-per-window"), n, components.Glide(components.MotionPanel), true)
	} else {
		jumpHandle(c, el, "columns-per-window", n)
	}
	return stageColumnWidth(inner, n, columnGap), settled
}

// column is one of the strip's columns, w wide on the way to settled and
// as tall as the strip, whether it is in front (desk_front.go), and where
// across the window it shows, as the strip stands now, as laid out the
// frame before; its place is counted for the magnet and the scrubber, and
// it is brought into view where asked (bringInView). origin is where the
// strip's columns start in the window.
func (s *State) column(c *ui.Ctx, of deskColumn, w, settled, origin float32, interactive, animate bool) (ui.Handle, *ui.Ref, bool, bool, geom.RectF) {
	key := of.key()
	colHovered := ui.Use(c, func() *bool { return new(bool) })
	colRef := ui.UseRef(c)
	col := ui.Col(c).Ref(colRef).W(ui.Px(w)).Shrink(0).H(ui.Pct(1))
	if interactive {
		col = col.OnHover(s.hoverSetter(colHovered))
	} else {
		*colHovered = false
	}
	if animate {
		col = col.LayoutTransition(ui.LayoutTransitionOpts{Key: shellFLIPKey("desk-col-" + key), Position: true, Spring: components.Glide(components.MotionPanel)})
	} else {
		col = col.LayoutTransition(ui.LayoutTransitionOpts{Key: shellFLIPKey("desk-col-" + key), Position: true, Spring: ui.SpringSpec{Instant: true}})
	}
	col.OnLayout(func(b, _ geom.RectF) {
		if s.desk.colBounds == nil {
			s.desk.colBounds = map[string]geom.RectF{}
		}
		if s.desk.colBounds[key] != b {
			s.desk.colBounds[key] = b
			s.markRelayout()
		}
	})
	var shown geom.RectF
	if b, ok := s.desk.colBounds[key]; ok && b.W > 0 {
		sp := stageSpan{X: float32(b.X) - origin, W: float32(b.W)}
		s.desk.spans = append(s.desk.spans, sp)
		// The strip goes on between frames, and stretches past its ends.
		over, _ := s.desk.over.Offset()
		shown = geom.RectF{X: s.desk.viewport.X + float64(sp.X-s.stripX()+over), W: b.W}
	}
	// Brought into view once the strip has a window to bring it into, and
	// aimed at again on the way while the strip is not yet long enough to
	// reach where it goes, as the column opening out makes the room.
	if at := s.columnIndex(key); s.desk.bring == key && at >= 0 && s.desk.viewport.W > 0 {
		to := s.bringTo(at, settled)
		snapNow := !animate || s.desk.bringAtOnce
		s.moveStrip(to, !snapNow)
		maxReach := s.stripMaxX()
		if snapNow {
			settledMax := max(0, float32(len(s.desk.columns))*(settled+columnGap)-columnGap-float32(s.desk.viewport.W))
			maxReach = max(maxReach, settledMax)
		}
		if to <= maxReach+0.5 {
			s.desk.bring = ""
		} else {
			c.RequestFrame()
		}
	}
	return col, colRef, *colHovered, s.inFront(colRef, *colHovered, of), shown
}

// bringTo is where the strip goes to bring the column at index into view,
// no further than it must: to where the column stands once the desk has
// made room for it or closed up, the columns settled wide, never where it
// stands on the way, so a sheet opening beside another the window holds
// both of is not travelled past and back.
func (s *State) bringTo(index int, settled float32) float32 {
	x, window := s.stripX(), float32(s.desk.viewport.W)
	start := float32(index) * (settled + columnGap)
	switch end := start + settled; {
	case start < x:
		x = start
	case end > x+window:
		x = end - window
	}
	extent := float32(len(s.desk.columns))*(settled+columnGap) - columnGap
	return max(0, min(x, extent-window))
}

// columnDim is how far what a column holds shows while another is in
// front: the one in front reads whole, the rest stepped back.
const columnDim = 0.55

// columnShows is how far what a column holds shows, as it comes in front
// or goes from it. A column alone on the desk is always in front.
func (s *State) columnShows(c *ui.Ctx, col ui.Handle, front, animate bool) float32 {
	target := float32(columnDim)
	if front || len(s.desk.columns) == 1 {
		target = 1
	}
	if !animate {
		jumpHandle(c, col, "column-shows", target)
		return target
	}
	return followHandle(c, col, "column-shows", target, components.MotionNormal, true)
}

// bringInView has the strip bring the column keyed key into view as it is
// next built, which may be once it joins: travelling there, or at once.
func (s *State) bringInView(key string, atOnce bool) {
	if key != "" {
		s.desk.bring, s.desk.bringAtOnce = key, atOnce
	}
}

// statistics are the sheet in front's counts, floating at the desk's foot
// on its right, gutter in: pressed, they show all that is known of the
// sheet (info.go).
func (s *State) statistics(c *ui.Ctx, semantic theme.Theme, layout theme.Layout, gutter float32, animate bool) {
	if s.Statistics == "" || s.ActivePage == "" {
		return
	}
	scale := s.Settings.UIFontSize
	button := ui.Row(c).Float().InsetRight(gutter).InsetBottom(0).
		H(ui.Px(layout.Status*scale/theme.DefaultUIFontSize)).
		Align(ui.AlignCenter, ui.AlignCenter).PreserveFocus().Cursor(input.CursorPointer).
		Access(ui.Access{Role: input.RoleButton, Label: s.Statistics, Actions: input.ActionPress}).
		OnClick(func(*ui.InputEvent) { s.ShowInfo(s.ActivePage) })
	button.Body(func() {
		components.TabularCenteredLabel(c, s.Statistics, theme.TextXSmall, semantic.Text.Muted).
			Interactive(ui.Style{}.Fg(semantic.Text.Default), components.HoverInSpring(animate))
	})
	components.Hint(c, semantic, button, locales.CommandSheetInfo(), s.binding(verbInfo), components.HintAbove)
}
