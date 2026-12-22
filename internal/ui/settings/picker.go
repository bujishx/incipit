package settings

import (
	"ekesti.dev/etch/kit/overlay"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
)

func pickerPopoverOpts(scale float32, label string, animate bool, onOpenChange func(bool)) overlay.PopoverOpts {
	return overlay.PopoverOpts{
		Anchor: ui.AnchorOpts{
			Side:   ui.AnchorBottom,
			Align:  ui.AnchorEnd,
			Offset: theme.Space04.DIPs(scale),
			Margin: 8,
		},
		ZOrder:       220,
		HasPopup:     input.PopupDialog,
		Label:        label,
		Transition:   components.PopoverTransition(scale, animate),
		OnOpenChange: onOpenChange,
	}
}

func pickerPanel(
	c *ui.Ctx,
	semantic theme.Theme,
	scale float32,
	pop overlay.PopoverContent,
	width float32,
	label string,
	onKeyDown func(*ui.InputEvent),
	body func(),
) {
	pad := theme.Space08.DIPs(scale)
	panel := pop.Handle.
		Apply(components.RaisedSurface(semantic, scale)).
		W(ui.Px(width)).MaxW(ui.Pct(1)).PadAll(pad).
		Access(ui.Access{Role: input.RoleDialog, Label: label})
	if onKeyDown != nil {
		panel = panel.OnKeyDown(onKeyDown)
	}
	panel.Bind().Opacity(pop.State.Progress)
	panel.Body(body)
}

func pickerKeyHandler(
	count int,
	active *int,
	reveal *bool,
	revSt *ui.State[uint64],
	pick func(),
	bump func(),
) func(*ui.InputEvent) {
	return func(ev *ui.InputEvent) {
		switch ev.Key {
		case input.KeyDown:
			if ev.Mods != 0 {
				return
			}
			if count > 0 {
				*active = (*active + 1) % count
				*reveal = true
				revSt.Touch()
			}
			ev.StopPropagation()
			bump()
		case input.KeyUp:
			if ev.Mods != 0 {
				return
			}
			if count > 0 {
				*active = (*active - 1 + count) % count
				*reveal = true
				revSt.Touch()
			}
			ev.StopPropagation()
			bump()
		case input.KeyEnter:
			if ev.Mods != 0 {
				return
			}
			pick()
			ev.StopPropagation()
		}
	}
}

type pickerRowOpts struct {
	label       string
	selected    bool
	highlighted bool
	reveal      *bool
	flexWidth   bool
	keyActivate bool
	animate     bool
	activate    func()
}

func pickerOptionRow(
	c *ui.Ctx,
	semantic theme.Theme,
	scale float32,
	controls theme.ControlMetrics,
	opts pickerRowOpts,
	body func(),
) ui.Node {
	states := input.AccessFocusable
	if opts.selected {
		states |= input.AccessSelected
	}
	rowRef := ui.Use[ui.Ref](c)
	row := ui.Row(c).
		Ref(rowRef).
		Focusable().PreserveFocus().Cursor(input.CursorPointer).
		Access(ui.Access{
			Role:    input.RoleListItem,
			Label:   opts.label,
			States:  states,
			Actions: input.ActionPress,
			OnAction: func(kind input.AccessActionKind, _ input.AccessActionEvent) bool {
				if kind == input.AccessPress {
					opts.activate()
					return true
				}
				return false
			},
		}).
		MinW(ui.Px(0)).MinH(ui.Px(controls.Height)).
		PadXY(theme.Space08.DIPs(scale), theme.Space04.DIPs(scale)).
		Gap(theme.Space08.DIPs(scale)).Align(ui.AlignStart, ui.AlignCenter).
		Radius(controls.Radius).
		OnClick(func(*ui.InputEvent) { opts.activate() })
	if opts.flexWidth {
		row = row.W(ui.Flex(1))
	} else {
		row = row.W(ui.Pct(1))
	}
	if opts.keyActivate {
		row = row.OnKeyDown(func(ev *ui.InputEvent) {
			if ev.Mods == 0 && (ev.Key == input.KeyEnter || ev.Key == input.KeySpace) {
				opts.activate()
				ev.StopPropagation()
			}
		})
	}
	switch {
	case opts.selected:
		row = row.Bg(semantic.Element.Selected)
	case opts.highlighted:
		row = row.Bg(semantic.GhostElement.Hover)
	default:
		row = row.Interactive(ui.Interactive{
			Hover:  ui.Visual{}.Bg(semantic.GhostElement.Hover),
			Spring: components.HoverInSpring(opts.animate),
		})
	}
	if opts.highlighted && opts.reveal != nil && *opts.reveal {
		*opts.reveal = false
		rowRef.ScrollIntoView(ui.ScrollIntoOpts{Margin: ui.EdgeAll(4)})
	}
	row.Body(body)
	return row
}

func pickerCheckSlot(c *ui.Ctx, semantic theme.Theme, selected bool, k float32) {
	mark := ui.Box(c).Size(ui.Px(14*k), ui.Px(14*k)).Shrink(0).Align(ui.AlignCenter, ui.AlignCenter)
	if selected {
		mark.Body(func() {
			components.Icon(c, components.IconCheck.SVG(), 14*k, semantic.Accent.Foreground)
		})
	}
}
