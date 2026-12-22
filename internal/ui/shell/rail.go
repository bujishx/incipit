package shell

import (
	"strings"

	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/gfx/text"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
)

type railStop struct {
	name   string
	group  *GroupItem
	y      float32
	sheets int
}

type railState struct {
	scroll ui.ScrollState
	shown  int
	over   bool
	localY float32
}

func railStops(stops []railStop, f *found, frames []stageFrame) []railStop {
	for i, wide := range listWide(f.cards) {
		if !wide {
			if n := len(stops); n > 0 {
				for _, id := range f.cards[i].rows {
					if strings.HasPrefix(id, "sheet:") {
						stops[n-1].sheets++
					}
				}
			}
			continue
		}
		b := f.cards[i].kind.(block)
		st := railStop{name: b.section}
		if b.section == "" {
			st.group = b.group
		}
		if st.name == "" {
			st.name = b.name()
		}
		if i < len(frames) {
			st.y = frames[i].Rect.Y
		}
		stops = append(stops, st)
	}
	return stops
}

const (
	railStep  = 10
	railTick  = 6
	railLong  = 20
	railReach = 56
	railCard  = 240
)

type railSpec struct {
	key            string
	state          *railState
	left, width    float32 // width 0 fills parent (InsetLeft(0).InsetRight(0))
	offset         float32
	top, bottom    float32
	count, current int
	disabled       bool
	cardWidth      float32 // 0 defaults to railCard*k
	label          func(int) string
	tickWidth      func(int) float32
	onClick        func(int)
	cardBody       func(int)
}

func (s *State) drawRail(c *ui.Ctx, semantic theme.Theme, spec railSpec, k float32, animate bool) {
	if spec.count < 2 || spec.bottom-spec.top < railStep*k {
		return
	}
	step := railStep * k
	top, bottom := spec.top, spec.bottom
	if held := step * float32(spec.count); held < bottom-top {
		top += (bottom - top - held) / 2
		bottom = top + held
	}
	ui.Key(c, spec.key, func() {
		strip := ui.Box(c).Absolute().InsetLeft(0).InsetTop(top).H(ui.Px(bottom - top)).
			Access(ui.Access{Role: input.RoleGroup, Label: locales.Contents()})
		if spec.disabled {
			spec.state.over = false
		} else {
			strip.Input(ui.Input{
				OnPointerHover: func(entered bool, ev *ui.InputEvent) {
					spec.state.over = entered
					if entered && ev != nil {
						spec.state.localY = ev.LocalY
					}
					s.markDirty()
				},
				OnPointerMove: func(ev *ui.InputEvent) {
					if ev != nil {
						spec.state.over = true
						spec.state.localY = ev.LocalY
						s.markDirty()
					}
				},
			})
		}
		if spec.width > 0 {
			strip.W(ui.Px(spec.width))
		} else {
			strip.InsetRight(0)
		}
		if spec.offset != 0 {
			strip.TranslateX(spec.offset)
		}
		nearCh := springHandle(c, strip, "near", boolFloat(spec.state.over), components.MotionQuick, animate)
		_, sy := spec.state.scroll.Offset()
		py := spec.state.localY
		along := py + sy
		under := -1
		if spec.state.over {
			under = max(0, min(spec.count-1, int(along/step)))
			spec.state.shown = under
		}
		current := max(0, min(spec.current, spec.count-1))
		strip.Body(func() {
			ui.Box(c).Fill().Scroll(ui.ScrollOpts{State: &spec.state.scroll, Axes: ui.ScrollVertical, WheelOverscroll: true}).Body(func() {
				ui.Box(c).W(ui.Pct(1)).H(ui.Px(step * float32(spec.count))).Body(func() {
					for i := range spec.count {
						idx := i
						at := step * float32(i)
						ui.Key(c, i, func() {
							ui.Row(c).Absolute().InsetLeft(0).InsetRight(0).InsetTop(at).H(ui.Px(step)).
								Align(ui.AlignStart, ui.AlignCenter).Pad(ui.Edge{Left: spec.left}).
								Access(ui.Access{Role: input.RoleButton, Label: locales.GoTo(spec.label(i)), Actions: input.ActionPress}).
								OnClick(func(*ui.InputEvent) {
									if spec.onClick != nil {
										spec.onClick(idx)
									}
								})
						})
					}
					ui.Key(c, "rail-ticks", func() {
						ui.Scope(c, func(c *ui.Ctx) {
							near := nearCh.Observe(c)
							ui.Box(c).Absolute().Fill().PassThrough().Draw(func(p *ui.Canvas, r geom.RectF) {
								for i := range spec.count {
									at := step * float32(i)
									wave := near * max(0, 1-abs32(along-(at+step/2))/(railReach*k))
									if i == under {
										wave = near
									}
									baseW := float32(railTick)
									if spec.tickWidth != nil {
										baseW = spec.tickWidth(i)
									}
									ink := components.Blend(semantic.Border.Default, semantic.Text.Muted, wave)
									if i == current || i == under {
										ink = components.Blend(ink, semantic.Text.Heading, max(wave, 0.6))
									}
									tw := (baseW + (railLong-baseW)*wave) * k
									th := 2 * k
									ty := float32(r.Y) + at + (step-th)/2
									p.FillRoundedRect(geom.RectF{X: r.X + float64(spec.left), Y: float64(ty), W: float64(tw), H: float64(th)}, [4]float32{k, k, k, k}, ink)
								}
							})
						})
					})
				})
			})
		})
		if !spec.state.over {
			if nearCh.Active(c) {
				ui.OnSettle(c, nearCh, func() { s.markDirty() })
			} else if nearCh.Value() < 0.001 {
				return
			}
		}
		shown := max(0, min(spec.state.shown, spec.count-1))
		y := top + step*float32(shown) - sy + step/2
		yCh := springHandle(c, strip, "card-y", y, components.MotionQuick, animate)
		cardW := spec.cardWidth
		if cardW <= 0 {
			cardW = railCard * k
		}
		card := ui.Col(c).Absolute().Pos(spec.left+(railLong+12)*k, 0).W(ui.Px(cardW)).
			PadAll(12 * k).Gap(4 * k).Radius(12 * k).PassThroughSubtree().ZOrder(1).
			Bg(semantic.Surface.Elevated).Border(ui.Border{Width: 1, Color: semantic.Border.Variant})
		if spec.offset != 0 {
			card = card.TranslateX(spec.offset)
		}
		card.Bind().
			Opacity(nearCh).
			TranslateY(yCh.Add(c, -24*k).Clamp(c, spec.top, max(spec.top, spec.bottom-72*k))).
			Body(func() { spec.cardBody(shown) })
	})
}

func (s *State) contentsRail(c *ui.Ctx, semantic theme.Theme, mid, top, bottom, offset, k float32, animate bool) {
	stops := s.field.rail
	if !s.field.listed || len(stops) < 2 {
		return
	}
	current := 0
	for i, st := range stops {
		if st.y <= s.field.scroll+1 {
			current = i
		}
	}
	s.drawRail(c, semantic, railSpec{
		key: "contents-rail", state: &s.field.railState,
		left: mid - railTick*k/2, width: s.laneRoom(), offset: offset, top: top, bottom: bottom,
		count: len(stops), current: current,
		label:   func(i int) string { return stops[i].name },
		onClick: func(i int) { s.field.home, s.field.homeTo = true, max(s.field.lo, min(stops[i].y, s.field.hi)) },
		cardBody: func(shown int) {
			st := stops[shown]
			ui.Row(c).Gap(8*k).Align(ui.AlignStart, ui.AlignCenter).Body(func() {
				if g := st.group; g != nil {
					components.Icon(c, groupIcon(*g).SVG(), 15*k, groupInk(semantic, *g, semantic.Icon.Muted))
				}
				components.CenteredLabel(c, st.name, theme.TextDefault, semantic.Text.Heading).MinW(ui.Px(0))
			})
			components.TabularCenteredLabel(c, locales.SheetsTotal(st.sheets, thousands(st.sheets)), theme.TextSmall, semantic.Text.Muted)
		},
	}, k, animate)
}

func (s *State) pageRail(c *ui.Ctx, semantic theme.Theme, column string, colW, textLeft, topBound, bottomBound, k float32, interactive, animate bool) {
	items := s.Outline
	if len(items) < 2 || textLeft < 28*k {
		return
	}
	if s.desk.railColumn != column {
		s.desk.railColumn, s.desk.rail = column, railState{}
	}
	minLevel, maxLevel := items[0].Level, items[0].Level
	for _, it := range items[1:] {
		minLevel, maxLevel = min(minLevel, it.Level), max(maxLevel, it.Level)
	}
	stripW := min(laneWidth*k, textLeft)
	left := min(16*k, max(8*k, (stripW-12*k)/2))
	s.drawRail(c, semantic, railSpec{
		key: "page-outline-rail", state: &s.desk.rail,
		left: left, width: stripW, top: topBound, bottom: bottomBound,
		count: len(items), current: s.OutlineCurrent, disabled: !interactive,
		cardWidth: min(railCard*k, max(120*k, colW-(left+(railLong+12)*k)-16*k)),
		label:     func(i int) string { return items[i].Title },
		tickWidth: func(i int) float32 {
			if minLevel == maxLevel {
				return railTick
			}
			switch max(0, items[i].Level-minLevel) {
			case 0:
				return 12
			case 1:
				return 8
			default:
				return railTick
			}
		},
		onClick: func(i int) {
			if s.GoToOutline != nil {
				s.GoToOutline(items[i].Node)
			}
		},
		cardBody: func(shown int) {
			if parent := outlineParent(items, shown); parent != "" {
				components.Label(c, parent, theme.TextSmall, semantic.Text.Muted).MaxLines(1)
			}
			components.Label(c, items[shown].Title, theme.TextDefault, semantic.Text.Heading).MaxLines(2)
		},
	}, k, animate)
}

func outlineParent(items []OutlineItem, index int) string {
	for i := index - 1; i >= 0; i-- {
		if items[i].Level < items[index].Level {
			return items[i].Title
		}
	}
	return ""
}

// Keep unused text import out if unneeded.
var _ = text.Style{}
