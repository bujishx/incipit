package components

import (
	"ekesti.dev/etch/gfx/svg"
	"ekesti.dev/etch/kit/control"
	rtmotion "ekesti.dev/etch/motion"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
)

// TagChip is a tag as the app shows one beside the page, in the sheet
// list and the page's tag picker.
func TagChip(c *ui.Ctx, text string, size theme.TextSize, pad, width float32, fill, ink ui.Color) ui.Node {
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

// BadgeStyle returns a Node.Apply style modifier giving a node pill-badge
// geometry at scale. Intended for low-cardinality badges; inside lists/rows
// prefer the standalone Badge component to avoid closure allocations.
func BadgeStyle(scale float32) func(ui.Node) ui.Node {
	height := theme.DefaultControls.Scaled(scale).Badge
	padX := theme.Space06.DIPs(scale)
	return func(h ui.Node) ui.Node {
		return h.Shrink(0).H(ui.Px(height)).PadXY(padX, 0).
			Radius(height/2).Align(ui.AlignCenter, ui.AlignCenter)
	}
}

// Badge renders a pill badge with centered XSmall text in fg over bg.
func Badge(c *ui.Ctx, text string, bg, fg ui.Color) ui.Node {
	scale := UIFontSize(c)
	height := theme.DefaultControls.Scaled(scale).Badge
	return ui.Row(c).Shrink(0).H(ui.Px(height)).PadXY(theme.Space06.DIPs(scale), 0).
		Radius(height/2).Align(ui.AlignCenter, ui.AlignCenter).Bg(bg).Body(func() {
		CenteredLabel(c, text, theme.TextXSmall, fg)
	})
}

type Swatch struct {
	Key      string
	Label    string
	Color    ui.Color
	Selected bool
	Action   func()
}

func (s Swatch) View(c *ui.Ctx, semantic theme.Theme) ui.Node {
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
	var button ui.Node
	ui.Key(c, s.Key, func() {
		ref := ui.Use[ui.Ref](c)
		if ref.IsFocusVisible(c) {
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

func (b MenuButton) View(c *ui.Ctx, semantic theme.Theme) ui.Node {
	var trig ui.Node
	ui.Key(c, b.Key, func() {
		trig = AttachMenu(c, semantic, b.Label, b.Build, func(c *ui.Ctx, opened bool) ui.Node {
			return IconButton{
				Key:       b.Key + "-btn",
				Label:     b.Label,
				Icon:      b.Icon,
				Style:     SubtleButton,
				Size:      CompactButton,
				Selected:  opened,
				IconColor: semantic.Icon.Muted,
				Animate:   b.Animate,
			}.View(c, semantic)
		})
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

func (b ChoiceButton) View(c *ui.Ctx, semantic theme.Theme) ui.Node {
	scale := UIFontSize(c)
	k := scale / theme.DefaultUIFontSize
	if b.Size == 0 {
		b.Size = CompactButton
	}
	prevLabel := ui.Use[string](c, func(s *string) { *s = b.Label })
	fadeLabel := ui.Use[string](c)
	if b.Animate && *prevLabel != b.Label {
		*prevLabel = b.Label
		*fadeLabel = b.Label
	} else if !b.Animate {
		*prevLabel = b.Label
		*fadeLabel = ""
	}
	return buttonElement(c, semantic, buttonOptions{
		key: b.Key, label: b.Label, tooltip: b.Tooltip, side: b.HintSide,
		style: SubtleButton, size: b.Size, disabled: b.Disabled, selected: b.Selected,
		animate: b.Animate, action: b.Action,
		children: func() {
			ink, chevron := semantic.Text.Default, semantic.Icon.Muted
			if b.Selected {
				ink, chevron = semantic.Text.OnInverse, semantic.Text.OnInverse
			}
			ui.Key(c, "choice-lbl:"+b.Label, func() {
				lbl := CenteredLabel(c, b.Label, theme.TextSmall, ink).Shrink(0)
				if b.Animate && *fadeLabel == b.Label {
					lbl.Bind().Opacity(ui.Transition(c, 1, rtmotion.TransitionSpec{
						Duration: MotionNormal,
						Curve:    GlideEase,
					}, 0))
				}
			})
			Icon(c, IconChevronDown.SVG(), 12*k, chevron)
		},
	}).Shrink(0).
		Pad(ui.EdgeTRBL(0, theme.Space06.DIPs(scale), 0, theme.Space08.DIPs(scale))).
		Gap(theme.Space04.DIPs(scale)).
		Align(ui.AlignStart, ui.AlignCenter)
}

// StyleChoiceTrigger styles a headless popover trigger handle with Incipit's
// standard medium subtle choice-button appearance (label + trailing chevron).
// Because overlay.Popover creates its trigger handle as a stacking ui.Box, the
// label and chevron sit inside an inner ui.Row so they lay out horizontally.
func StyleChoiceTrigger(c *ui.Ctx, h ui.Node, semantic theme.Theme, label string, selected, animate bool) ui.Node {
	scale := UIFontSize(c)
	k := scale / theme.DefaultUIFontSize
	metrics := theme.DefaultControls.Scaled(scale)
	rest, hover, border := buttonColors(semantic, SubtleButton, selected)
	press := buttonPressColor(semantic, rest, hover)
	ink := buttonTextColor(semantic, SubtleButton, selected)
	chevron := semantic.Icon.Muted
	if selected {
		chevron = semantic.Text.OnInverse
	}
	return h.
		PreserveFocus().
		H(ui.Px(metrics.Height)).
		Shrink(0).
		Pad(ui.EdgeTRBL(0, theme.Space06.DIPs(scale), 0, theme.Space08.DIPs(scale))).
		Align(ui.AlignStart, ui.AlignCenter).
		Radius(metrics.Radius).
		Border(ui.Border{Width: 1, Color: border}).
		Bg(rest).
		Interactive(ui.Interactive{
			Hover:  ui.Visual{}.Bg(hover),
			Press:  ui.Visual{}.Bg(press),
			Focus:  ui.Visual{}.Border(ui.Border{Width: 1.5, Color: semantic.Border.Focused}),
			Spring: HoverInSpring(animate),
		}).
		Body(func() {
			ui.Row(c).
				H(ui.Pct(1)).
				Gap(theme.Space04.DIPs(scale)).
				Align(ui.AlignStart, ui.AlignCenter).
				Body(func() {
					CenteredLabel(c, label, theme.TextSmall, ink).Shrink(0)
					Icon(c, IconChevronDown.SVG(), 12*k, chevron).Shrink(0)
				})
		})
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

func (n NumberField) View(c *ui.Ctx, semantic theme.Theme) ui.Node {
	scale := UIFontSize(c)
	metrics := theme.DefaultControls.Scaled(scale)
	var out ui.Node
	ui.Key(c, n.Key, func() {
		out = ui.Row(c).H(ui.Px(metrics.Height)).Shrink(0).Align(ui.AlignStart, ui.AlignCenter).
			Gap(theme.Space04.DIPs(scale)).PadXY(theme.Space04.DIPs(scale), 0).
			Apply(InsetSurface(semantic, scale)).Body(func() {
			IconButton{
				Key: "decrease", Label: locales.Decrease(n.Label), Icon: IconMinus.SVG(),
				Style: SubtleButton, Size: CompactButton, Disabled: !n.CanDecrease,
				Animate: n.Animate, IconColor: semantic.Icon.Muted, Action: n.Decrease,
			}.View(c, semantic)
			ui.Box(c).MinW(ui.Px(58*scale/theme.DefaultUIFontSize)).
				Align(ui.AlignCenter, ui.AlignCenter).Body(func() {
				TabularCenteredLabel(c, n.Value, theme.TextSmall, semantic.Text.Default).MaxLines(1)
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
