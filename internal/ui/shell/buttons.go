package shell

import (
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

// chromeButton is one of the shell's icon buttons on the desk's column
// heads: subtle, its glyph in the icons' muted ink (16 at the reference
// type size), at the type size around it (components.UIFontSize). label
// names it; tooltip is what its hint says, the label when empty, binding
// its key and side where the hint stands.
type chromeButton struct {
	key, label, tooltip string
	binding             string
	side                components.HintSide
	icon                components.IconName
	action              func()
}

func (b chromeButton) view(c *ui.Ctx, semantic theme.Theme, animate bool) ui.Node {
	tooltip := b.tooltip
	if tooltip == "" {
		tooltip = b.label
	}
	action := b.action
	if action == nil {
		action = func() {}
	}
	return components.IconButton{
		Key: b.key, Label: b.label, Tooltip: tooltip, Binding: b.binding, HintSide: b.side, Icon: b.icon.SVG(),
		Style: components.SubtleButton, Size: components.MediumButton,
		IconSize: 16 * components.UIFontSize(c) / theme.DefaultUIFontSize, IconColor: semantic.Icon.Muted,
		Animate: animate, Action: action,
	}.View(c, semantic)
}

// laneCircleButton is a round field-lane control button sized size wide,
// its hint, hint and its key binding, standing past it, into the field.
func laneCircleButton(c *ui.Ctx, semantic theme.Theme, key string, icon components.IconName, label, hint, binding string, selected bool, size float32, animate bool, onClick func()) ui.Node {
	var btn ui.Node
	ui.Key(c, key, func() {
		btn = ui.Box(c).Size(ui.Px(size), ui.Px(size)).Radius(size/2).
			Align(ui.AlignCenter, ui.AlignCenter).PreserveFocus().Cursor(input.CursorPointer).
			Access(ui.Access{
				Role:    input.RoleButton,
				Label:   label,
				Actions: input.ActionPress,
			}).
			OnClick(func(ev *ui.InputEvent) {
				ev.StopPropagation()
				if onClick != nil {
					onClick()
				}
			})
		components.Hint(c, semantic, btn, hint, binding, components.HintAfter)
		// The place the field shows stands inverse among them.
		on := float32(0)
		if selected {
			on = 1
		}
		onCh := springHandle(c, btn, "selected", on, components.MotionQuick, animate)
		ground := ui.Mix(c, semantic.Surface.Page, semantic.Surface.Inverse, onCh)
		ink := ui.Mix(c, semantic.Icon.Muted, semantic.Text.OnInverse, onCh)
		restGround := semantic.Surface.Page
		if selected {
			restGround = semantic.Surface.Inverse
		}
		btn.Bg(ground).
			Interactive(ui.Interactive{
				Hover:  ui.Visual{}.Bg(components.Blend(restGround, semantic.GhostElement.Hover, 1)),
				Spring: components.HoverInSpring(animate),
			}).
			Border(ui.Border{Width: 1, Color: semantic.Border.Variant})
		btn.Bind().BorderOpacity(ui.Lerp(c, 1, 0, onCh))
		btn.Body(func() {
			components.Icon(c, icon.SVG(), size/2, ink)
		})
	})
	return btn
}

// miniCloseButton renders a compact round × icon button with a faded hover
// fill, used on kept bookmarks and query ribbons.
func (s *State) miniCloseButton(
	c *ui.Ctx,
	semantic theme.Theme,
	label, tooltip string,
	size, glyph float32,
	ink, hoverFill ui.Color,
	animate bool,
	onClick func(),
) ui.Node {
	btn := ui.Box(c).Size(ui.Px(size), ui.Px(size)).Radius(size/2).
		Align(ui.AlignCenter, ui.AlignCenter).Opaque().PreserveFocus().Cursor(input.CursorPointer).
		Access(ui.Access{
			Role:    input.RoleButton,
			Label:   label,
			Actions: input.ActionPress,
		}).
		OnClick(func(ev *ui.InputEvent) {
			ev.StopPropagation()
			if onClick != nil {
				onClick()
			}
			s.markDirty()
		})
	components.Hint(c, semantic, btn, tooltip, "", components.HintAbove)
	btn.Bg(hoverFill.WithAlpha(0)).
		Interactive(ui.Interactive{
			Hover:  ui.Visual{}.Bg(hoverFill),
			Spring: components.HoverInSpring(animate),
		})
	btn.Body(func() {
		components.Icon(c, components.IconClose.SVG(), glyph, ink)
	})
	return btn
}
