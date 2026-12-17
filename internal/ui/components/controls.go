package components

import (
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/gfx/svg"
	"github.com/ekesti/etch/kit/control"
	"github.com/ekesti/etch/kit/overlay"
	rtmotion "github.com/ekesti/etch/motion"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

// TagChip is a tag as the app shows one beside the page, in the sheet
// list and the page's tag picker.
func TagChip(c *ui.Ctx, text string, size theme.TextSize, pad, width float32, fill, ink ui.Color) ui.Handle {
	scale := UIFontSize(c)
	return ui.Row(c).
		H(ui.Px(size.LineHeight(scale)+theme.Space04.DIPs(scale))).
		Radius(3*scale/theme.DefaultUIFontSize).
		PadXY(pad, 0).
		MaxW(ui.Px(width)).MinW(ui.Px(0)).
		Align(ui.AlignStart, ui.AlignCenter).
		Bg(fill).
		Body(func() {
			CenteredLabel(c, text, size, ink).MinW(ui.Px(0))
		})
}

// BadgeFrame gives el a pill badge's geometry at the UI size scale.
func BadgeFrame(el ui.Handle, scale float32) ui.Handle {
	height := theme.DefaultControls.Scaled(scale).Badge
	return el.Shrink(0).H(ui.Px(height)).PadXY(theme.Space06.DIPs(scale), 0).
		Radius(height/2).Align(ui.AlignStart, ui.AlignCenter)
}

type Swatch struct {
	Key      string
	Label    string
	Color    ui.Color
	Selected bool
	Action   func()
}

func (s Swatch) View(c *ui.Ctx, semantic theme.Theme) ui.Handle {
	scale := UIFontSize(c)
	size := 22 * scale / theme.DefaultUIFontSize
	ring := ui.Transparent()
	if s.Selected {
		ring = semantic.Text.Heading
	}
	var states input.AccessStates = input.AccessFocusable
	if s.Selected {
		states |= input.AccessChecked | input.AccessSelected
	}
	var button ui.Handle
	ui.Key(c, s.Key, func() {
		ref := ui.UseRef(c)
		if ref.IsFocusVisible() {
			ring = semantic.Border.Focused
		}
		button = control.Button(c, s.Action, control.ButtonOpts{
			Label:         s.Label,
			Role:          input.RoleRadio,
			States:        states,
			PreserveFocus: true,
		}).
			Ref(ref).
			Focusable().
			Size(ui.Px(size), ui.Px(size)).
			Radius(size / 2).
			Bg(s.Color).
			Border(ui.Border{Width: 2 * scale / theme.DefaultUIFontSize, Color: ring})
	})
	return Hint(c, semantic, button, s.Label, "", HintAbove)
}

type MenuButton struct {
	Key     string
	Label   string
	Icon    *svg.Doc
	Animate bool
	Build   func(*Menu)
}

type menuButtonSlot struct {
	open          *ui.State[bool]
	rev           *ui.State[uint64]
	items         []overlay.MenuItem
	triggerBounds geom.RectF
	trig          ui.Handle
}

func (b MenuButton) View(c *ui.Ctx, semantic theme.Theme) ui.Handle {
	cfg := menuStyleKey.Get(c)
	scale := UIFontSize(c)
	var trig ui.Handle
	ui.Key(c, b.Key, func() {
		slot := ui.Use(c, func() *menuButtonSlot {
			return &menuButtonSlot{
				open: ui.NewState(false),
				rev:  ui.NewState(uint64(0)),
			}
		})
		ui.Scope(c, func(c *ui.Ctx) {
			slot.rev.Get(c)
			if slot.open.Get(c) {
				var m Menu
				if b.Build != nil {
					b.Build(&m)
				}
				slot.items = m.overlayItems(slot.rev)
			}
			menuOpts := incipitMenuOpts(semantic, scale, b.Label, PopoverTransition(scale, b.Animate))
			menuOpts.OnOpenChange = func(opened bool) {
				if opened && cfg.presentation == SystemMenus && c != nil && b.Build != nil {
					var m Menu
					b.Build(&m)
					if showNativeMenu(c, &m, slot.rev, slot.triggerBounds.X, slot.triggerBounds.Y+slot.triggerBounds.H) {
						slot.open.Set(false)
					}
				}
			}
			overlay.Menu(c, slot.open, slot.items,
				func(c *ui.Ctx, h ui.Handle, opened bool) {
					h = h.OnLayout(func(bounds, _ geom.RectF) {
						slot.triggerBounds = bounds
					})
					slot.trig = iconButtonView(c, semantic, IconButton{
						Key:       b.Key + "-btn",
						Label:     b.Label,
						Icon:      b.Icon,
						Style:     SubtleButton,
						Size:      CompactButton,
						Selected:  opened,
						IconColor: semantic.Icon.Muted,
						Animate:   b.Animate,
					}, h, true)
				},
				func(c *ui.Ctx, h ui.Handle, it overlay.MenuItem, st overlay.MenuRenderItemState) {
					renderIncipitMenuItem(c, h, it, st, semantic, scale, func() { slot.open.Set(false) })
				},
				menuOpts,
			)
		})
		trig = slot.trig
	})
	return trig
}

// ChoiceButton names a choice on its face, a chevron after it.
type ChoiceButton struct {
	Key      string
	Label    string
	Tooltip  string
	HintSide HintSide
	Disabled bool
	Selected bool
	Animate  bool
	Size     ButtonSize
	Action   func()
}

func (b ChoiceButton) View(c *ui.Ctx, semantic theme.Theme) ui.Handle {
	return choiceButtonView(c, semantic, b, ui.Handle{}, false)
}

func choiceButtonView(c *ui.Ctx, semantic theme.Theme, b ChoiceButton, into ui.Handle, hasInto bool) ui.Handle {
	scale := UIFontSize(c)
	k := scale / theme.DefaultUIFontSize
	if b.Size == 0 {
		b.Size = CompactButton
	}
	prevLabel := ui.Use(c, func() *string { s := b.Label; return &s })
	fadeLabel := ui.Use(c, func() *string { return new(string) })
	if b.Animate && *prevLabel != b.Label {
		*prevLabel = b.Label
		*fadeLabel = b.Label
	} else if !b.Animate {
		*prevLabel = b.Label
		*fadeLabel = ""
	}
	content := func() {
		ink, chevron := semantic.Text.Default, semantic.Icon.Muted
		if b.Selected {
			ink, chevron = semantic.Text.OnInverse, semantic.Text.OnInverse
		}
		ui.Key(c, "choice-lbl:"+b.Label, func() {
			lbl := CenteredLabel(c, b.Label, theme.TextSmall, ink).Shrink(0)
			if b.Animate && *fadeLabel == b.Label {
				lbl = lbl.BindOpacity(ui.Transition(c, 1, rtmotion.TransitionSpec{
					Duration: MotionNormal,
					Curve:    GlideEase,
				}, 0))
			}
		})
		Icon(c, IconChevronDown.SVG(), 12*k, chevron)
	}
	return buttonElement(c, semantic, buttonOptions{
		handle: into, hasHandle: hasInto,
		key: b.Key, label: b.Label, tooltip: b.Tooltip, side: b.HintSide,
		style: SubtleButton, size: b.Size, disabled: b.Disabled, selected: b.Selected,
		animate: b.Animate, action: b.Action,
		children: func() {
			if hasInto {
				ui.Row(c).Gap(theme.Space04.DIPs(scale)).Align(ui.AlignCenter, ui.AlignCenter).Body(content)
				return
			}
			content()
		},
	}).Shrink(0).
		Pad(ui.PadTRBL(0, theme.Space06.DIPs(scale), 0, theme.Space08.DIPs(scale))).
		Gap(theme.Space04.DIPs(scale)).
		Align(ui.AlignStart, ui.AlignCenter)
}

type NumberField struct {
	Key         string
	Label       string
	Value       string
	CanDecrease bool
	CanIncrease bool
	Animate     bool
	Decrease    func()
	Increase    func()
}

func (n NumberField) View(c *ui.Ctx, semantic theme.Theme) ui.Handle {
	scale := UIFontSize(c)
	metrics := theme.DefaultControls.Scaled(scale)
	var out ui.Handle
	ui.Key(c, n.Key, func() {
		out = ui.Row(c).H(ui.Px(metrics.Height)).Shrink(0).Align(ui.AlignStart, ui.AlignCenter).
			Gap(theme.Space04.DIPs(scale)).PadXY(theme.Space04.DIPs(scale), 0).
			Radius(metrics.Radius).Border(ui.Border{Width: 1, Color: semantic.Border.Variant}).
			Bg(semantic.Surface.Inset).Body(func() {
			IconButton{
				Key: "decrease", Label: locales.Decrease(n.Label), Icon: IconMinus.SVG(),
				Style: SubtleButton, Size: CompactButton, Disabled: !n.CanDecrease,
				Animate: n.Animate, IconColor: semantic.Icon.Muted, Action: n.Decrease,
			}.View(c, semantic)
			ui.Box(c).MinW(ui.Px(58*scale/theme.DefaultUIFontSize)).
				Align(ui.AlignCenter, ui.AlignCenter).Body(func() {
				pt := theme.TextSmall.Size(scale)
				Lift(ui.Text(c, n.Value, ui.TextStyle{
					Family:     theme.UIFontFamily,
					Size:       pt,
					LineHeight: theme.TextSmall.LineHeight(scale) / max(pt, 1),
					Features:   "tnum",
				}).Fg(semantic.Text.Default).MaxLines(1), capLift(c, pt))
			})
			IconButton{
				Key: "increase", Label: locales.Increase(n.Label), Icon: IconPlus.SVG(),
				Style: SubtleButton, Size: CompactButton, Disabled: !n.CanIncrease,
				Animate: n.Animate, IconColor: semantic.Icon.Muted, Action: n.Increase,
			}.View(c, semantic)
		})
	})
	return out
}
