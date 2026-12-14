package components

import (
	"github.com/caelyreth/incipit/internal/app/keymap"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/gfx/svg"
	"github.com/ekesti/etch/kit/control"
	"github.com/ekesti/etch/kit/nav"
	rtmotion "github.com/ekesti/etch/motion"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

var toolbarScopeKey = ui.NewContext[*nav.ToolbarScope](nil)

const DisabledOpacity = float32(0.4)

type ButtonStyle uint8

const (
	FilledButton ButtonStyle = iota + 1
	PrimaryButton
	DestructiveButton
	SubtleButton
	OutlinedButton
	WarningButton
)

type ButtonSize uint8

const (
	CompactButton ButtonSize = iota + 1
	MediumButton
)

func (s ButtonSize) Height(scale float32) float32 {
	metrics := theme.DefaultControls.Scaled(scale)
	if s == CompactButton {
		return metrics.InlineHeight
	}
	return metrics.Height
}

type Button struct {
	Key           string
	Label         string
	Style         ButtonStyle
	Size          ButtonSize
	Selected      bool
	Disabled      bool
	Animate       bool
	PreserveFocus bool
	Fill          *ui.Color
	Shortcut      ButtonKey
	Action        func()
}

// ButtonKey is a key a Button answers to: pressed while the button can
// act, it acts as a click. Its cap shows after the label.
type ButtonKey struct {
	Mods input.Modifiers
	Key  input.Key
	Cap  string
}

func (b Button) View(c *ui.Ctx, semantic theme.Theme) ui.Handle {
	ink := buttonTextColor(semantic, b.Style, b.Selected)
	scale := UIFontSize(c)
	el := buttonElement(c, semantic, buttonOptions{
		key:           b.Key,
		label:         b.Label,
		style:         b.Style,
		size:          b.Size,
		selected:      b.Selected,
		disabled:      b.Disabled,
		animate:       b.Animate,
		preserveFocus: b.PreserveFocus,
		fill:          b.Fill,
		action:        b.Action,
		shortcut:      b.Shortcut,
		children: func() {
			if b.Shortcut.Cap == "" {
				b.labelView(c, ink)
				return
			}
			ui.Row(c).Align(ui.AlignStart, ui.AlignCenter).Gap(theme.Space08.DIPs(scale)).Shrink(0).Body(func() {
				b.labelView(c, ink)
				Keycaps(c, buttonKeycap(semantic, scale, b.Style, b.Selected), []string{b.Shortcut.Cap}, "")
			})
		},
	}).PadXY(theme.Space12.DIPs(scale), 0).MinW(ui.Px(0))
	if b.Animate {
		el = el.Clip(ui.ClipRounded)
	}
	return el
}

func (b Button) labelView(c *ui.Ctx, ink ui.Color) ui.Handle {
	if !b.Animate {
		return CenteredLabel(c, b.Label, theme.TextSmall, ink)
	}
	prev := ui.Use(c, func() *string { s := b.Label; return &s })
	fadeLabel := ui.Use(c, func() *string { return new(string) })
	if *prev != b.Label {
		*prev = b.Label
		*fadeLabel = b.Label
	}
	var out ui.Handle
	ui.Key(c, "label:"+b.Label, func() {
		lbl := CenteredLabel(c, b.Label, theme.TextSmall, ink).Shrink(0)
		if *fadeLabel == b.Label {
			lbl = lbl.BindOpacity(ui.Transition(c, 1, rtmotion.TransitionSpec{
				Duration: MotionNormal,
				Curve:    GlideEase,
			}, 0))
		}
		out = lbl
	})
	return out
}

func buttonKeycap(semantic theme.Theme, scale float32, style ButtonStyle, selected bool) Keycap {
	k := KeycapStyle(semantic, scale, true)
	unit := scale / theme.DefaultUIFontSize
	k.Height, k.Radius, k.PadX = 18*unit, 4*unit, theme.Space04.DIPs(scale)
	label := buttonTextColor(semantic, style, selected)
	k.Face, k.Border, k.Ink = ui.Transparent(), label.ScaleAlpha(0.28), label.ScaleAlpha(0.72)
	return k
}

type IconButton struct {
	Key           string
	Label         string
	Tooltip       string
	Binding       string
	HintSide      HintSide
	Icon          *svg.Doc
	Style         ButtonStyle
	Size          ButtonSize
	IconSize      float32
	IconColor     ui.Color
	Selected      bool
	Disabled      bool
	Animate       bool
	PreserveFocus bool
	Action        func()
}

func (b IconButton) View(c *ui.Ctx, semantic theme.Theme) ui.Handle {
	return iconButtonView(c, semantic, b, ui.Handle{}, false)
}

func iconButtonView(c *ui.Ctx, semantic theme.Theme, b IconButton, into ui.Handle, hasInto bool) ui.Handle {
	scale := UIFontSize(c)
	size := b.Size
	if size == 0 {
		size = MediumButton
	}
	height := size.Height(scale)
	iconSize := b.IconSize
	if iconSize <= 0 {
		if size == CompactButton {
			iconSize = 16 * scale / theme.DefaultUIFontSize
		} else {
			iconSize = theme.DefaultControls.Scaled(scale).Icon
		}
	}
	iconColor := semantic.Icon.Default
	if b.Selected {
		iconColor = semantic.Text.OnInverse
	} else if b.IconColor != (ui.Color{}) {
		iconColor = b.IconColor
	}
	hint := b.Tooltip
	if hint == "" {
		hint = b.Label
	}
	return buttonElement(c, semantic, buttonOptions{
		handle:        into,
		hasHandle:     hasInto,
		key:           b.Key,
		label:         b.Label,
		tooltip:       hint,
		binding:       b.Binding,
		side:          b.HintSide,
		style:         b.Style,
		size:          size,
		selected:      b.Selected,
		disabled:      b.Disabled,
		animate:       b.Animate,
		preserveFocus: b.PreserveFocus,
		action:        b.Action,
		children: func() {
			Icon(c, b.Icon, iconSize, iconColor)
		},
	}).W(ui.Px(height))
}

type buttonOptions struct {
	handle        ui.Handle
	hasHandle     bool
	key           string
	label         string
	tooltip       string
	binding       string
	side          HintSide
	style         ButtonStyle
	size          ButtonSize
	selected      bool
	disabled      bool
	animate       bool
	preserveFocus bool
	fill          *ui.Color
	shortcut      ButtonKey
	action        func()
	children      func()
}

func formatButtonKeyShortcut(sc ButtonKey) string {
	if sc.Key == 0 {
		return ""
	}
	name, ok := sc.Key.Name()
	if !ok || name == "" {
		return ""
	}
	nm := keymap.NormalizeModifiers(sc.Mods, keymap.PlatformCurrent)
	return keymap.Spell(keymap.NewChord(name, nm), keymap.PlatformCurrent)
}

func buttonElement(
	c *ui.Ctx,
	semantic theme.Theme,
	options buttonOptions,
) ui.Handle {
	if options.style == 0 {
		options.style = FilledButton
	}
	if options.size == 0 {
		options.size = MediumButton
	}
	scale := UIFontSize(c)
	height := options.size.Height(scale)
	rest, hover, border := buttonColors(semantic, options.style, options.selected)
	if options.fill != nil {
		rest = *options.fill
		hover = Blend(rest, semantic.Surface.Page, 0.15)
	}
	inverse := rest == semantic.Surface.Inverse
	pressBg := Blend(rest, semantic.GhostElement.Selected, 1)
	if inverse {
		pressBg = Blend(hover, semantic.Text.Muted, 0.35)
	}

	var btn ui.Handle
	build := func() {
		pressed := ui.UseState(c, false)
		focused := ui.UseState(c, false)
		btnW := ui.Use(c, func() *float32 { return new(float32) })

		tb := toolbarScopeKey.Get(c)
		if options.hasHandle {
			btn = options.handle.
				Disabled(options.disabled).
				PreserveFocus()
		} else {
			keyShortcuts := formatButtonKeyShortcut(options.shortcut)
			btn = control.Button(c, options.action, control.ButtonOpts{
				Label:        options.label,
				KeyShortcuts: keyShortcuts,
				Disabled:     options.disabled,
			}).PreserveFocus()
		}
		if tb != nil {
			btn = tb.Item(btn, options.disabled)
		} else {
			btn = btn.Focusable()
		}
		isPressed := !options.disabled && pressed.Get(c)
		isFocused := !options.disabled && focused.Get(c)
		bg := rest
		bdr := ui.Border{Width: 1, Color: border}
		if isPressed {
			bg = pressBg
		}
		if isFocused {
			bdr = ui.Border{Width: 1.5, Color: semantic.Border.Focused}
		}
		btn = btn.
			H(ui.Px(height)).
			Align(ui.AlignCenter, ui.AlignCenter).
			Radius(theme.DefaultControls.Scaled(scale).Radius).
			Border(bdr).
			Bg(bg).
			OnLayout(func(bounds, _ geom.RectF) {
				*btnW = float32(bounds.W)
			})

		if !options.disabled {
			btn = btn.
				InteractiveOpts(ui.InteractiveOpts{
					Hover:    ui.Style{}.Bg(hover),
					HoverIn:  HoverInSpring(options.animate),
					HoverOut: HoverOutSpring(options.animate),
					Pressed:  isPressed,
				}).
				OnFocus(func(visible bool) { focused.Set(visible) }).
				OnBlur(func() { focused.Set(false) }).
				Input(ui.Input{
					OnPointerDown:   func(_ *ui.InputEvent) { pressed.Set(true) },
					OnPointerUp:     func(_ *ui.InputEvent) { pressed.Set(false) },
					OnPointerCancel: func(_ *ui.InputEvent) { pressed.Set(false) },
					OnPointerHover: func(entered bool, _ *ui.InputEvent) {
						if !entered && pressed.Peek() {
							pressed.Set(false)
						}
					},
				})
		} else {
			btn = btn.Opacity(DisabledOpacity)
		}
		btn = PressSink(c, btn, isPressed, *btnW, options.animate)
		if options.tooltip != "" {
			btn = Hint(c, semantic, btn, options.tooltip, options.binding, options.side)
		}
		btn.Body(func() {
			if options.shortcut.Key != 0 && !options.disabled && options.action != nil {
				const allowInTextMods = input.ModPrimary | input.ModSuper | input.ModCtrl | input.ModAlt
				ui.OnWindowShortcut(c, options.shortcut.Key, options.shortcut.Mods, options.action, ui.ShortcutOpts{
					AllowInTextInput: options.shortcut.Mods&allowInTextMods != 0,
				})
			}
			if options.children != nil {
				options.children()
			}
		})
	}
	if options.key != "" {
		ui.Key(c, options.key, build)
	} else {
		build()
	}
	return btn
}

func buttonColors(
	semantic theme.Theme,
	style ButtonStyle,
	selected bool,
) (rest, hover, border ui.Color) {
	if style == PrimaryButton || selected && style != DestructiveButton {
		return semantic.Surface.Inverse, semantic.Text.Default, ui.Transparent()
	}
	switch style {
	case DestructiveButton:
		return semantic.Status.Danger.Foreground, semantic.Status.Danger.Foreground, ui.Transparent()
	case SubtleButton:
		return semantic.GhostElement.Background, semantic.GhostElement.Hover, ui.Transparent()
	case OutlinedButton:
		return semantic.GhostElement.Background, semantic.GhostElement.Hover, semantic.Border.Variant
	case WarningButton:
		return semantic.GhostElement.Background, semantic.Status.Warning.Background, ui.Transparent()
	default:
		return semantic.Element.Background, semantic.Element.Hover, semantic.Border.Default
	}
}

func buttonTextColor(semantic theme.Theme, style ButtonStyle, selected bool) ui.Color {
	if style == PrimaryButton || selected && style != DestructiveButton {
		return semantic.Text.OnInverse
	}
	if style == DestructiveButton {
		return semantic.Accent.OnAccent
	}
	if style == WarningButton {
		return semantic.Status.Warning.Foreground
	}
	return semantic.Text.Default
}

// BlendRect is a tiny convenience unused outside components.
var _ geom.RectF
