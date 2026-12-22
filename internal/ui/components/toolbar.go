package components

import (
	"strings"
	"time"

	"ekesti.dev/etch/kit/control"
	"ekesti.dev/etch/kit/focus"
	"ekesti.dev/etch/kit/overlay"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
	"github.com/caelyreth/incipit/internal/ui/theme"
)

type ToolShape uint8

const (
	ToolToggles ToolShape = iota
	ToolChoice
	ToolActions
)

type Tool struct {
	ID       string
	Label    string
	Icon     IconName
	Binding  string
	Key, Cap string
	Enabled  bool
	On       bool
}

type ToolGroup struct {
	Key, Label string
	Shape      ToolShape
	Tools      []Tool
	OpenKey    string
	OpenCap    string
}

type ToolBar struct {
	Key, Label string
	Groups     []ToolGroup
	Extra      []ActionGroup
	Room       float32
	Animate    bool
	Side       HintSide
	Keyed      bool
	Armed      bool
	Open       *string
	Settle     *ToolSettle
	Size       ButtonSize
	Move       bool
	Run        func(id string)
}

const toolSettle = 200 * time.Millisecond

type ToolSettle struct {
	shown       []ToolGroup
	shape, next string
	since       time.Time
}

func (s *ToolSettle) settled(groups []ToolGroup, now time.Time) ([]ToolGroup, time.Duration) {
	shape := toolShapeOf(groups)
	if s.shown == nil || shape == s.shape {
		s.shown, s.shape, s.next = groups, shape, ""
		return groups, 0
	}
	if shape != s.next {
		s.next, s.since = shape, now
	}
	if wait := toolSettle - now.Sub(s.since); wait > 0 {
		out := make([]ToolGroup, len(s.shown))
		for i, g := range s.shown {
			out[i] = g
			for _, current := range groups {
				if current.Key == g.Key && toolShapeOf([]ToolGroup{current}) == toolShapeOf([]ToolGroup{g}) {
					out[i] = current
				}
			}
		}
		return out, wait
	}
	s.shown, s.shape, s.next = groups, shape, ""
	return groups, 0
}

func toolShapeOf(groups []ToolGroup) string {
	var b strings.Builder
	for _, g := range groups {
		b.WriteString(g.Key)
		b.WriteByte('(')
		for _, t := range g.Tools {
			b.WriteString(t.ID)
			b.WriteByte(' ')
		}
		b.WriteByte(')')
	}
	return b.String()
}

func (b ToolBar) View(c *ui.Ctx, semantic theme.Theme) ui.Node {
	tools := b.Groups
	var settleWait time.Duration
	if b.Settle != nil {
		tools, settleWait = b.Settle.settled(tools, time.Unix(0, 0).Add(c.Now()))
	}
	if settleWait > 0 {
		c.WakeAfter(settleWait)
	}
	if b.Size == 0 {
		b.Size = MediumButton
	}
	groups := make([]ActionGroup, 0, len(tools)+len(b.Extra))
	for _, g := range tools {
		g := g
		if len(g.Tools) == 0 {
			continue
		}
		bar := b
		sem := semantic
		var render func(*ui.Ctx)
		if g.Shape == ToolChoice {
			render = func(ctx *ui.Ctx) { bar.choice(ctx, sem, g) }
		} else {
			render = func(ctx *ui.Ctx) {
				for _, t := range g.Tools {
					bar.button(ctx, sem, t)
				}
			}
		}
		groups = append(groups, ActionGroup{Key: g.Key, Label: g.Label, Render: render})
	}
	groups = append(groups, b.Extra...)
	return ActionDock{Key: b.Key, Label: b.Label, Groups: groups, Room: b.Room, Animate: b.Animate, Move: b.Move}.View(c, semantic)
}

func (b ToolBar) run(id string) {
	if b.Run != nil {
		b.Run(id)
	}
}

func (b ToolBar) button(c *ui.Ctx, semantic theme.Theme, t Tool) {
	sp := Settle(MotionScene).ForDIP()
	if !b.Animate {
		sp = ui.SpringSpec{Instant: true}
	}
	ui.Key(c, t.ID, func() {
		ui.Box(c).Shrink(0).
			Animate(ui.Anim{Props: ui.AnimPos, Spring: sp}).
			Body(func() {
				IconButton{
					Key: t.ID, Label: t.Label, Binding: t.Binding, HintSide: b.Side,
					Icon: t.Icon.SVG(), Style: SubtleButton, Size: b.Size,
					Selected: t.On, Disabled: !t.Enabled, Animate: b.Animate,
					IconColor: semantic.Icon.Muted,
					Action:    func() { b.run(t.ID) },
				}.View(c, semantic)
				b.capView(c, semantic, t.Cap, b.Keyed && b.Armed && t.Enabled)
			})
	})
}

func (b ToolBar) capView(c *ui.Ctx, semantic theme.Theme, key string, shown bool) {
	if key == "" || !b.Keyed {
		return
	}
	scale := UIFontSize(c)
	unit := scale / theme.DefaultUIFontSize
	style := KeycapStyle(semantic, scale, true)
	style.Height, style.PadX, style.Radius, style.Face = 14*unit, 3*unit, 4*unit, semantic.Surface.Inset
	sp := ui.SpringSpec{Instant: true}
	if b.Animate {
		sp = Glide(MotionQuick)
	}
	opacity := float32(0)
	scaleVal := float32(0.8)
	if shown {
		opacity = 1
		scaleVal = 1
	}
	Keycaps(c, style, []string{key}, "").
		Absolute().
		InsetRight(-3 * unit).
		InsetBottom(-3 * unit).
		PassThrough().
		Opacity(opacity).
		Scale(scaleVal).
		Animate(ui.Anim{Spring: sp})
}

func (b ToolBar) choice(c *ui.Ctx, semantic theme.Theme, g ToolGroup) {
	label := g.Label
	enabled := false
	for _, t := range g.Tools {
		if t.On {
			label = t.Label
		}
		enabled = enabled || t.Enabled
	}
	scale := UIFontSize(c)
	type toolChoiceSlot struct {
		open    ui.State[bool]
		lastExt bool
	}
	ui.Key(c, g.Key, func() {
		slot := ui.Use[toolChoiceSlot](c)
		extOpen := b.Open != nil && *b.Open == g.Key
		if extOpen != slot.lastExt {
			slot.lastExt = extOpen
			if slot.open.Peek() != extOpen {
				slot.open.Set(extOpen)
			}
		}

		ui.Box(c).Shrink(0).Body(func() {
			opened := slot.open.Get(c)
			if b.Open != nil {
				if opened && *b.Open != g.Key {
					*b.Open = g.Key
				} else if !opened && *b.Open == g.Key {
					*b.Open = ""
				}
			}
			slot.lastExt = opened
			btn := ChoiceButton{
				Key: g.Key, Label: label, Tooltip: g.Label, HintSide: b.Side, Size: b.Size,
				Disabled: !enabled, Animate: b.Animate, Selected: opened,
			}.View(c, semantic)
			overlay.AttachPopover(c, btn, &slot.open,
				func(c *ui.Ctx, p overlay.PopoverContent) {
					b.menu(c, semantic, p.Handle, p.State, p.Close, g)
				},
				overlay.PopoverOpts{
					Disabled: !enabled,
					Anchor: ui.AnchorOpts{
						Side:   ui.AnchorBottom,
						Align:  ui.AnchorStart,
						Offset: theme.Space04.DIPs(scale),
						Margin: 6,
					},
					ZOrder:     220,
					HasPopup:   input.PopupMenu,
					Label:      label,
					Transition: PopoverTransition(scale, b.Animate),
					OnOpenChange: func(next bool) {
						if b.Open != nil {
							if next {
								*b.Open = g.Key
							} else if *b.Open == g.Key {
								*b.Open = ""
							}
						}
						slot.lastExt = next
					},
					OnDismiss: func(_ focus.DismissReason) {
						if b.Open != nil && *b.Open == g.Key {
							*b.Open = ""
						}
						slot.lastExt = false
					},
				},
			)
			if b.Keyed && g.OpenCap != "" {
				ui.Scope(c, func(c *ui.Ctx) {
					b.capView(c, semantic, g.OpenCap, b.Keyed && b.Armed && enabled && !slot.open.Get(c))
				})
			}
		})
	})
}

func (b ToolBar) menu(c *ui.Ctx, semantic theme.Theme, panel ui.Node, ps overlay.OverlayState, closeFn func(), g ToolGroup) {
	scale := UIFontSize(c)
	pad := theme.Space04.DIPs(scale)
	row := theme.DefaultControls.Scaled(scale).Height
	container := panel.Apply(RaisedSurface(semantic, scale)).
		PadAll(pad).
		MinW(ui.Px(220 * scale / theme.DefaultUIFontSize)).
		Access(ui.Access{Role: input.RoleMenu, Label: g.Label})
	container.Bind().Opacity(ps.Progress)
	if b.Animate {
		rise := -theme.Space04.DIPs(scale)
		if b.Side == HintAbove {
			rise = -rise
		}
		if ps.Exiting {
			rise /= 2
		}
		container.Bind().TranslateY(ui.Lerp(c, rise, 0, ps.Progress))
	}
	container.
		Body(func() {
			style := KeycapStyle(semantic, scale, true)
			ui.Col(c).Gap(0).Body(func() {
				for _, t := range g.Tools {
					t := t
					ui.Key(c, t.ID, func() {
						var states input.AccessStates
						if t.Enabled {
							states |= input.AccessFocusable
						} else {
							states |= input.AccessDisabled
						}
						if t.On {
							states |= input.AccessChecked
						}
						activate := func() {
							if closeFn != nil {
								closeFn()
							} else if b.Open != nil {
								*b.Open = ""
							}
							b.run(t.ID)
						}
						item := control.Button(c, activate, control.ButtonOpts{
							Label:         t.Label,
							Role:          input.RoleMenuItem,
							States:        states,
							Disabled:      !t.Enabled,
							PreserveFocus: true,
						}).
							H(ui.Px(row)).
							PadXY(theme.Space08.DIPs(scale), 0).
							Gap(theme.Space08.DIPs(scale)).
							Align(ui.AlignStart, ui.AlignCenter).
							Radius(theme.DefaultControls.Scaled(scale).Radius)
						if !t.Enabled {
							item = item.Opacity(DisabledOpacity)
						} else {
							item = item.Interactive(ui.Interactive{
								Hover:  ui.Visual{}.Bg(semantic.GhostElement.Hover).HoverOut(HoverOutSpring(b.Animate)),
								Spring: HoverInSpring(b.Animate),
							})
						}
						item.Body(func() {
							markSize := 14 * scale / theme.DefaultUIFontSize
							ui.Box(c).Size(ui.Px(markSize), ui.Px(markSize)).Body(func() {
								if t.On {
									Icon(c, IconCheck.SVG(), markSize, semantic.Accent.Foreground)
								}
							})
							CenteredLabel(c, t.Label, theme.TextSmall, semantic.Text.Default).W(ui.Flex(1))
							if t.Binding != "" {
								CenteredLabel(c, t.Binding, theme.TextXSmall, semantic.Text.Muted)
							}
							if b.Keyed && t.Cap != "" {
								Keycaps(c, style, []string{t.Cap}, "")
							}
						})
					})
				}
			})
		})
}
