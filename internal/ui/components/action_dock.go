package components

import (
	"slices"
	"strconv"

	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/kit/focus"
	"ekesti.dev/etch/kit/nav"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
	"github.com/caelyreth/incipit/internal/ui/theme"
)

type ActionGroup struct {
	Key     string
	Label   string
	Actions []func()
	// Render, when set, draws the group's actions with the current frame's
	// context so exiting groups can keep rendering while fading out.
	Render func(*ui.Ctx)
}

type ActionDock struct {
	Key     string
	Label   string
	Groups  []ActionGroup
	Room    float32
	Animate bool
	Joined  bool
	Bare    float32
	Move    bool
}

type dockPrevGroup struct {
	group      ActionGroup
	hasDivider bool
	absX, absY float32
	measured   bool
	enterFrom  float32
}

type dockExitGroup struct {
	key        string
	group      ActionGroup
	hasDivider bool
	x, y       float32
}

type actionDockState struct {
	exitRev      ui.State[uint64]
	initialized  bool
	lineW        float32
	dockX, dockY float32
	dockMeasured bool
	wrapped      bool
	prev         map[string]*dockPrevGroup
	exiting      []dockExitGroup
}

func actionGroupKey(g ActionGroup, index int) string {
	if g.Key != "" {
		return g.Key
	}
	if g.Label != "" {
		return g.Label
	}
	return "#" + strconv.Itoa(index)
}

func renderActionGroupBody(c *ui.Ctx, present bool, g ActionGroup) {
	if g.Render != nil {
		g.Render(c)
		return
	}
	if !present {
		return
	}
	for _, action := range g.Actions {
		action()
	}
}

func (d ActionDock) View(c *ui.Ctx, semantic theme.Theme) ui.Node {
	scale := UIFontSize(c)
	metrics := theme.DefaultControls.Scaled(scale)
	gap := theme.Space06.DIPs(scale)
	if d.Joined {
		gap = 0
	}
	room := theme.Space04.DIPs(scale)
	keeps := 1 - max(0, min(d.Bare, 1))
	pad := room * keeps

	dockSpring := Settle(MotionScene).ForDIP()
	if !d.Animate {
		dockSpring = ui.SpringSpec{Instant: true}
	}

	var st *actionDockState
	var dock ui.Node
	ui.Key(c, d.Key, func() {
		st = ui.Use[actionDockState](c, func(s *actionDockState) {
			s.prev = map[string]*dockPrevGroup{}
		})
		_ = st.exitRev.Get(c)
		st.wrapped = d.Room > 0 && st.lineW > d.Room

		curKeys := make(map[string]bool, len(d.Groups))
		for i, g := range d.Groups {
			curKeys[actionGroupKey(g, i)] = true
		}

		// Move disappeared groups into exiting overlays (preserving their last relative position)
		// and drop any exiting group that re-entered.
		if !d.Animate || !st.initialized {
			st.exiting = st.exiting[:0]
		} else {
			kept := st.exiting[:0]
			for _, ex := range st.exiting {
				if !curKeys[ex.key] {
					kept = append(kept, ex)
				}
			}
			st.exiting = kept
			for k, pg := range st.prev {
				if !curKeys[k] && pg.measured && st.dockMeasured && pg.group.Render != nil && !slices.ContainsFunc(st.exiting, func(e dockExitGroup) bool { return e.key == k }) {
					st.exiting = append(st.exiting, dockExitGroup{
						key: k, group: pg.group, hasDivider: pg.hasDivider,
						x: pg.absX - st.dockX, y: pg.absY - st.dockY,
					})
				}
			}
		}

		nextPrev := make(map[string]*dockPrevGroup, len(d.Groups))
		for i, g := range d.Groups {
			k := actionGroupKey(g, i)
			if pg, ok := st.prev[k]; ok {
				pg.group, pg.hasDivider = g, i > 0
				nextPrev[k] = pg
			} else {
				enterFrom := float32(1)
				if st.initialized && d.Animate {
					enterFrom = 0
				}
				nextPrev[k] = &dockPrevGroup{group: g, hasDivider: i > 0, enterFrom: enterFrom}
			}
		}
		st.prev = nextPrev
		st.initialized = true

		dockProps := ui.AnimVisual | ui.AnimSize
		if d.Move {
			dockProps |= ui.AnimPos
		}
		dock = nav.Toolbar(c, func(_ *nav.ToolbarScope) {
			for idx, g := range d.Groups {
				index, group := idx, g
				key := actionGroupKey(group, index)
				pg := st.prev[key]
				label := group.Label
				if label == "" {
					label = d.Label
				}
				ui.Key(c, "group-"+key, func() {
					row := ui.Row(c).
						Shrink(0).
						Align(ui.AlignStart, ui.AlignCenter).
						Gap(gap).
						Animate(ui.Anim{Props: ui.AnimPos, Spring: dockSpring}).
						OnLayout(func(bounds, _ geom.RectF) {
							pg.absX, pg.absY, pg.measured = float32(bounds.X), float32(bounds.Y), true
						})
					if index > 0 {
						row = row.PadStart(gap)
					}
					if d.Animate && pg.enterFrom < 1 {
						p := ui.Spring(c, 1, Settle(MotionScene), pg.enterFrom)
						op := p.Clamp(c, 0, 1)
						row.Bind().Opacity(op).Scale(ui.Lerp(c, 0.8, 1.0, op))
					}
					row.Body(func() {
						if index > 0 {
							VerticalDivider(c, semantic)
						}
						ui.Row(c).
							Access(ui.Access{Role: input.RoleGroup, Label: label}).
							Shrink(0).
							Align(ui.AlignStart, ui.AlignCenter).
							Gap(theme.Space02.DIPs(scale)).
							Body(func() {
								renderActionGroupBody(c, true, group)
							})
					})
				})
			}
		}, nav.ToolbarOpts{
			Label:       d.Label,
			Orientation: focus.Horizontal,
		}).
			Align(ui.AlignStart, ui.AlignCenter).
			Clip(ui.ClipRounded).
			PadAll(pad).
			Radius(metrics.DockRadius - (room - pad)).
			Border(ui.Border{Width: keeps, Color: semantic.Border.Variant.ScaleAlpha(keeps)}).
			Bg(semantic.Surface.Panel).
			Animate(ui.Anim{Props: dockProps, Spring: dockSpring}).
			OnLayout(func(bounds, _ geom.RectF) {
				st.dockX, st.dockY, st.dockMeasured = float32(bounds.X), float32(bounds.Y), true
				if !st.wrapped && bounds.W > 0 {
					st.lineW = float32(bounds.W)
				}
			})

		// Exiting groups float in place outside nav.Toolbar's ToolbarScope so
		// their fading ghost controls never register into roving focus, while
		// staying in the dock's layout coordinate space and clip.
		if len(st.exiting) > 0 {
			dock.Body(func() {
				for _, ex := range st.exiting {
					ex := ex
					ui.Key(c, "exit-"+ex.key, func() {
						p := ui.Spring(c, 0, Glide(MotionNormal), 1)
						ui.OnSettle(c, p, func() {
							st.exiting = slices.DeleteFunc(st.exiting, func(e dockExitGroup) bool { return e.key == ex.key })
							st.exitRev.Update(func(v uint64) uint64 { return v + 1 })
						})
						row := ui.Row(c).
							Absolute().
							Pos(ex.x, ex.y).
							PassThrough().
							Shrink(0).
							Align(ui.AlignStart, ui.AlignCenter).
							Gap(gap)
						if ex.hasDivider {
							row = row.PadStart(gap)
						}
						row.Bind().Opacity(p).Scale(ui.Lerp(c, 0.8, 1.0, p)).Body(func() {
							if ex.hasDivider {
								VerticalDivider(c, semantic)
							}
							ui.Row(c).
								Shrink(0).
								Align(ui.AlignStart, ui.AlignCenter).
								Gap(theme.Space02.DIPs(scale)).
								Body(func() {
									renderActionGroupBody(c, false, ex.group)
								})
						})
					})
				}
			})
		}
	})

	if st.wrapped {
		dock = dock.MaxW(ui.Pct(1))
	}
	return dock
}
