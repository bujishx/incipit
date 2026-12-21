package shell

import (
	"time"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

// The scrubber stands in for the strip's scroll bar: an overview of the
// strip at the desk's foot, at its left, a cell for each column and the
// window's span over them. It shows while the strip moves, and while the
// pointer is on it, and goes a while after the strip rests. A drag on it
// moves the strip under the span as far as it moves, and comes to rest at
// a column as a drag on the strip does; a press goes to the column under
// it. The cells only show the columns: the scrubber takes the pointer
// whole, so a drag may begin anywhere on it.

const (
	// scrubWidth is the most the scrubber takes across, and scrubHeight
	// its cells' height, at the reference type size.
	scrubWidth  = 168
	scrubHeight = 16
	// scrubLinger is how long the scrubber stays once the strip rests.
	scrubLinger = 900 * time.Millisecond
)

// scrubState is what the scrubber keeps between frames: where the strip
// was, and how many times it has moved, the last
// of which its stay counts from.
type scrubState struct {
	x         float32
	movedAt   time.Time
	hovered   bool
	dragging  bool
	// drawn is whether the scrubber was drawn in the last frame.
	drawn     bool
	parentGen uint64
	rev       *ui.State[uint64]
}

func (s *State) scrubRevState() *ui.State[uint64] {
	if s.desk.scrub.rev == nil {
		s.desk.scrub.rev = ui.NewState(uint64(0))
	}
	return s.desk.scrub.rev
}

func (s *State) markScrubDirty() {
	if s != nil {
		s.scrubRevState().Touch()
	}
}

// deskFoot draws the strip's overview over the desk's foot, gutter in
// from its left and bottom, and, as it shows, a fade over the foot of the
// columns under it, so it reads over the pages running on there; both
// come and go together. It is drawn after the strip, as it reads the
// strip's columns as they were laid out.
//
// Go to Sheet grows it open into the switcher (desk_switch.go) as one
// motion from the corner it stands in: the overview stays where it is at
// the foot, the switcher's body, laid out at its open width all the way,
// is uncovered above it as the scrubber grows and fades in once there is
// room for it, its corners rounding to a panel's; a guard dims the desk
// behind it. Closing runs the same way back.
func (s *State) deskFoot(c *ui.Ctx, semantic theme.Theme, gutter float32, animate bool) {
	s.noteClosed()
	spans := s.desk.spans
	sw := &s.desk.switcher
	if sw.open && (!s.OnDesk() || len(s.Open) == 0) {
		sw.open = false
	}
	open := sw.open
	k := s.Settings.UIFontSize / theme.DefaultUIFontSize
	scale := s.Settings.UIFontSize
	pad := 4 * k
	track := float32(0)
	var total, f float32
	if len(spans) > 0 {
		total = spans[len(spans)-1].End()
		track = min(scrubWidth*k, float32(len(spans))*scrubHeight*k*2)
		f = track / max(total, 1)
	}
	stripX := s.stripX()
	view := float32(s.desk.viewport.W) - 2*gutter
	if stripX != s.desk.scrub.x {
		s.desk.scrub.x = stripX
		s.desk.scrub.movedAt = s.frameNow(c)
	}
	if len(spans) < 2 && !open && sw.grown < 0.001 {
		s.desk.scrub.drawn = false
		return
	}
	s.desk.scrub.parentGen++
	gen := s.desk.scrub.parentGen
	ui.Key(c, "desk-foot-scope", func() {
		ui.Scope(c, func(c *ui.Ctx) {
			_ = s.scrubRevState().Get(c)
			if stripX := s.stripX(); stripX != s.desk.scrub.x {
				s.desk.scrub.x = stripX
				s.desk.scrub.movedAt = s.frameNow(c)
			}
			bar := ui.Col(c).Absolute().InsetLeft(gutter).InsetBottom(gutter).
				Clip(ui.ClipRounded).
				Bg(semantic.Surface.Elevated).Border(ui.Border{Width: components.Rim, Color: semantic.Border.Default}).
				Access(ui.Access{Role: input.RoleGroup, Label: locales.DeskOverview()})
			// grown is how far open the switcher is, 0 to 1, the guard, the
			// corners and the body following it.
			grownTarget := boolFloat(open)
			var grownCh ui.Channel
			if !s.desk.scrub.drawn && animate {
				// Not drawn until the switcher opens, as with a sheet alone on
				// the desk: it grows from closed all the same.
				grownCh = springHandleFrom(c, bar, "grown", 0, grownTarget, switchMotion, true)
			} else {
				grownCh = springHandle(c, bar, "grown", grownTarget, switchMotion, animate)
			}
			grown := grownCh.Observe(c)
			if !open && grownCh.Active(c) {
				ui.OnSettle(c, grownCh, func() { s.markDirty() })
			}
			s.desk.scrub.drawn = true
			sw.grown = grown
			bar = bar.Radius(lerp(6*k, theme.DefaultControls.Scaled(scale).DockRadius, grown))
			if grown > 0.001 {
				guard := ui.Box(c).Absolute().Fill().ZOrder(1).
					Bg(semantic.Surface.Background.ScaleAlpha(guardDim * grown))
				if !open {
					guard.PassThrough().Disabled(true)
				} else {
					guard.Access(ui.Access{Role: input.RoleButton, Label: locales.CloseSwitcher(), Actions: input.ActionPress}).
						Input(ui.Input{OnPointerDown: func(*ui.InputEvent) { s.closeSwitcher() }})
				}
			}
			// The stay counts from the strip's last move for scrubLinger.
			moving := false
			if !s.desk.scrub.movedAt.IsZero() {
				if rem := scrubLinger - s.frameNow(c).Sub(s.desk.scrub.movedAt); rem > 0 {
					moving = true
					c.WakeAfter(rem)
				}
			}
			width := switchWidth * k
			// The body's room: the desk's height less the field, the gaps and the
			// foot, so it never overflows the panel.
			metrics := theme.DefaultControls.Scaled(scale)
			gap := theme.Space08.DIPs(scale)
			// The foot stands further in as the switcher opens, clear of its edge.
			foot := lerp(pad, theme.Space12.DIPs(scale), grown)
			inner := theme.Space12.DIPs(scale)
			most := max(3*metrics.Height*1.5, float32(s.desk.viewport.H)-2*gutter-pad-inner-scrubHeight*k-
				metrics.Height-theme.Space04.DIPs(scale)-3*gap-1-2*components.Rim)
			// Its size, grown from the scrubber's to the switcher's and back: set
			// here, not laid out, so it grows from the corner it stands in, the
			// overview staying put at its foot. Its height is set as it opens, from
			// what it lists then, and stays while words are written: what they
			// find scrolls in it.
			closedW, closedH := components.Around(max(track, scrubHeight*k*2), pad), components.Around(scrubHeight*k, pad)
			if (open || grown > 0.001) && sw.height == 0 {
				sw.list = s.switchListHeight(most)
				sw.height = 2*components.Rim + pad + s.switchBodyHeight(sw.list) + gap + scrubHeight*k + inner
			}
			openH := sw.height
			if animate {
				closedW = springHandle(c, bar, "closed-w", closedW, components.MotionNormal, true).Observe(c)
			}
			bar = bar.Size(ui.Px(lerp(closedW, width, grown)), ui.Px(lerp(closedH, openH, grown)))
			if open {
				s.desk.scrub.dragging = false
				bar = bar.Access(ui.Access{Role: input.RoleGroup, Label: locales.GoToSheet()}).
					OnHover(s.hoverSetter(&s.desk.scrub.hovered))
			} else {
				bar = bar.OnPan(ui.PanOpts{
					Slop:       4,
					Cursor:     input.CursorPointer,
					DragCursor: input.CursorGrabbing,
					OnHover:    s.hoverSetter(&s.desk.scrub.hovered),
					OnClick: func(ev *ui.InputEvent) {
						if f > 0 {
							s.scrubTo((ev.LocalX - components.Rim - pad) / f)
						}
					},
					OnPan: func(ev *ui.PanEvent) {
						switch ev.Phase {
						case ui.PanStart:
							s.desk.scrub.dragging = true
							if ev.StepX != 0 && f > 0 {
								s.stripAt(s.stripX() + ev.StepX/f)
							}
						case ui.PanMove:
							if ev.StepX != 0 && f > 0 {
								s.stripAt(s.stripX() + ev.StepX/f)
							}
						case ui.PanEnd, ui.PanCancel:
							s.desk.scrub.dragging = false
							if f > 0 {
								s.settleStrip(s.stripX())
							}
						}
					},
				})
			}
			target := float32(0)
			if open || moving || s.desk.scrub.hovered || s.desk.scrub.dragging {
				target = 1
			}
			shownCh := springHandle(c, bar, "scrub-shown", target, components.MotionNormal, animate)
			bar = bar.ZOrder(2)
			if grown > 0.001 {
				bar.Opacity(max(shownCh.Value(), grown))
			} else {
				bar.Bind().Opacity(shownCh)
			}
			if (target > 0 || shownCh.Active(c) || shownCh.Value() > 0.001) && grown < 0.001 {
				depth := closedH + 2*gutter
				fade := ui.Box(c).Absolute().InsetLeft(0).InsetRight(0).InsetBottom(0).H(ui.Px(depth)).
					PassThrough().
					BgBrush(ui.LinearGradient(180,
						ui.ColorStop(0, semantic.Surface.Background.WithAlpha(0)),
						ui.ColorStop(1, semantic.Surface.Background),
					))
				fade.Bind().Opacity(shownCh)
				if target == 0 && shownCh.Active(c) {
					ui.OnSettle(c, shownCh, func() { s.markDirty() })
				}
			}
			// The body comes in once the scrubber has grown most of the way, and
			// goes first on the way back.
			seen := components.Smoothstep((grown - 0.35) / 0.65)
			bar.Body(func() {
				// Both stand from the foot, so the scrubber's edge, growing,
				// uncovers the body from the top.
				if open || grown > 0.001 {
					swWrap := ui.Box(c).Absolute().InsetLeft(components.Rim + pad).InsetBottom(components.Rim + foot + scrubHeight*k + gap).Opacity(seen)
					swWrap.Body(func() {
						ui.Memo(c, gen, func(c *ui.Ctx, _ uint64) {
							s.switcherView(c, semantic, components.Within(width, pad), sw.list, animate)
						})
					})
				}
				// The foot: the overview, a cell for each column, the window's
				// span over them, and, open, the column the keys are on lit; the
				// switcher's keys beside it.
				ui.Box(c).Absolute().InsetLeft(components.Rim + foot).InsetBottom(components.Rim + foot).W(ui.Px(components.Within(width, foot))).H(ui.Px(scrubHeight * k)).Body(func() {
					if len(spans) >= 2 {
						ui.Key(c, "scrub-track", func() {
							s.scrubTrack(c, semantic, track, total, view, f, k)
						})
					}
					if grown > 0.001 {
						ui.Key(c, "switch-hints", func() {
							hints := s.switchHints(c, semantic)
							hints = hints.Absolute().InsetTop((scrubHeight*k - components.KeycapStyle(semantic, scale, true).Height) / 2).
								Opacity(seen).PassThrough()
							if track > 0 {
								hints.InsetLeft(track + theme.Space12.DIPs(scale))
							} else {
								hints.InsetLeft(theme.Space04.DIPs(scale))
							}
						})
					}
				})
			})
		})
	})
}

// scrubTrack is the overview's cells and the window's span over them,
// track wide at f of the strip; the column the switcher's keys are on lit.
func (s *State) scrubTrack(c *ui.Ctx, semantic theme.Theme, track, total, view, f, k float32) {
	spans := s.desk.spans
	sw := &s.desk.switcher
	lit := ""
	if sw.open {
		if rows := s.switchRows(); sw.at >= 0 && sw.at < len(rows) {
			lit = rows[sw.at].column
		}
	}
	ui.Box(c).Absolute().Pos(0, 0).Size(ui.Px(track), ui.Px(scrubHeight*k)).Body(func() {
		for i, sp := range spans {
			fill := semantic.Element.Hover
			if lit != "" && i < len(s.Open) && s.Open[i].Column == lit {
				fill = semantic.Accent.Muted
			}
			ui.Key(c, i, func() {
				ui.Box(c).Absolute().
					Pos(sp.X*f, 0).Size(ui.Px(max(1, sp.W*f-k)), ui.Px(scrubHeight*k)).
					Radius(2 * k).Bg(fill)
			})
		}
		ui.Box(c).Absolute().Pos(max(0, min(s.stripX(), s.stripMaxX()))*f, 0).
			Size(ui.Px(min(view, total)*f), ui.Px(scrubHeight*k)).Radius(2*k).
			Border(ui.Border{Width: 1, Color: semantic.Accent.Foreground})
	})
}

// guardDim is how far the guard dims the desk behind the open switcher.
const guardDim = 0.55

// switchMotion is how long the scrubber takes to grow into the switcher
// and back.
const switchMotion = components.MotionPanel

func lerp(a, b, t float32) float32 { return a + (b-a)*t }

// scrubTo goes to the column at x across the strip's columns.
func (s *State) scrubTo(x float32) {
	if len(s.desk.spans) == 0 {
		return
	}
	at := stageAt(s.desk.spans, x)
	s.moveStrip(stageRests(s.desk.spans, s.stripMaxX())[at], true)
}

// settleStrip brings the strip to rest at at, or pinned to a column's
// start near it, as the magnet would (magnet).
func (s *State) settleStrip(at float32) {
	k := s.Settings.UIFontSize / theme.DefaultUIFontSize
	maxX := s.stripMaxX()
	at = max(0, min(at, maxX))
	if rest, ok := stageNearRest(s.desk.spans, maxX, at, magnetReach*k); ok {
		at = rest
	}
	s.desk.armed = false
	s.moveStrip(at, true)
}
