package shell

import (
	"time"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

// confirmWindow is how long what cannot be undone waits for its second
// click.
const confirmWindow = 4 * time.Second

// dangerTone drives a control's danger-arming spring and hover fade together
// purely in L1, painting its background, border, and focused ring, and returns
// the arming channel (0..1) and danger foreground color for its contents.
func dangerTone(
	c *ui.Ctx,
	btn ui.Node,
	semantic theme.Theme,
	armed, keyed, animate bool,
	restGround, restBorder ui.Color,
) (ui.Channel, ui.Color) {
	amountCh := springHandle(c, btn, "armed", boolFloat(armed), motionArm, animate).Clamp(c, 0, 1)
	danger := semantic.Status.Danger
	hoverGround := components.Blend(restGround, semantic.GhostElement.Hover, 1)
	base := restGround
	if keyed {
		base = hoverGround
	}
	inter := ui.Interactive{
		Focus:  ui.Visual{}.Border(ui.Border{Width: 1, Color: semantic.Border.Focused}),
		Spring: components.HoverInSpring(animate),
	}
	if !keyed {
		if armed {
			inter.Hover = ui.Visual{}.Bg(danger.Background)
		} else {
			inter.Hover = ui.Visual{}.Bg(hoverGround)
		}
	}
	btn = btn.Bg(ui.Mix(c, base, danger.Background, amountCh)).
		Border(ui.Border{Width: 1, Color: ui.Mix(c, restBorder, danger.Border, amountCh)}).
		Interactive(inter)
	return amountCh, danger.Foreground
}

// arm readies the confirmation key names for its second click.
func (s *State) arm(key string) {
	s.armedKey, s.armedAt = key, time.Time{}
}

func (s *State) disarm() { s.armedKey = "" }

// armed reports whether key waits for its second click, letting it go once
// confirmWindow has passed since it was first shown.
func (s *State) armed(c *ui.Ctx, key string) bool {
	if s.armedKey != key {
		return false
	}
	now := s.frameNow(c)
	if s.armedAt.IsZero() {
		s.armedAt = now
	}
	left := confirmWindow - now.Sub(s.armedAt)
	if left <= 0 {
		s.disarm()
		return false
	}
	c.WakeAfter(left)
	return true
}

// confirmButton does what cannot be undone on a second click: label arms
// it, and it turns, in the danger color, to armedLabel, which carries out
// action. It lets go on its own after confirmWindow, on blur, or on Escape.
// Without label it shows only once armed, as from a menu, growing in where it stands.
func (s *State) confirmButton(
	c *ui.Ctx,
	semantic theme.Theme,
	key, label, armedLabel string,
	animate bool,
	action func(),
) {
	armed := s.armed(c, key)
	if label == "" {
		spec := ui.PresenceSpec{
			Enter: components.Settle(components.MotionQuick),
			Exit:  components.Settle(components.MotionQuick),
			From:  ui.PresenceVisual{}.Opacity(0).Scale(0.92),
		}
		if !animate {
			snap := ui.SpringSpec{Instant: true}
			spec.Enter, spec.Exit = snap, snap
		}
		ui.Key(c, key+"-presence", func() {
			ui.Presence(c, armed, spec, func(c *ui.Ctx, ps ui.PresenceState) {
				s.drawConfirmButton(c, semantic, key, label, armedLabel, armed, animate, action, &ps)
			})
		})
		return
	}
	s.drawConfirmButton(c, semantic, key, label, armedLabel, armed, animate, action, nil)
}

func (s *State) drawConfirmButton(
	c *ui.Ctx,
	semantic theme.Theme,
	key, label, armedLabel string,
	armed, animate bool,
	action func(),
	ps *ui.PresenceState,
) {
	scale := s.Settings.UIFontSize
	metrics := theme.DefaultControls.Scaled(scale)
	text := label
	if armed {
		text = armedLabel
	}
	ui.Key(c, key, func() {
		activate := func() {
			if s.armedKey == key {
				s.disarm()
				s.markDirty()
				if action != nil {
					action()
				}
				return
			}
			s.arm(key)
			s.markDirty()
		}
		button := ui.Row(c).
			Focusable().
			H(ui.Px(components.CompactButton.Height(scale))).PadXY(theme.Space08.DIPs(scale), 0).
			Align(ui.AlignCenter, ui.AlignCenter).Justify(ui.AlignCenter).
			Radius(metrics.Radius).Shrink(0).Cursor(input.CursorPointer).
			Access(ui.Access{
				Role:    input.RoleButton,
				Label:   text,
				States:  input.AccessFocusable,
				Actions: input.ActionPress,
			}).
			OnKeyDown(func(ev *ui.InputEvent) {
				if armed && matchesShortcut(ev, 0, input.KeyEscape) {
					s.disarm()
					s.markDirty()
					ev.StopPropagation()
					return
				}
				if matchesShortcut(ev, 0, input.KeyEnter) || matchesShortcut(ev, 0, input.KeySpace) {
					activate()
					ev.StopPropagation()
				}
			}).
			OnBlur(func() {
				if s.armedKey == key {
					s.disarm()
					s.markDirty()
				}
			}).
			OnOutsidePress(func(*ui.InputEvent) {
				if s.armedKey == key {
					s.disarm()
					s.markDirty()
				}
			}).
			OnClick(func(*ui.InputEvent) {
				activate()
			})
		if ps != nil {
			button.TransformOrigin(0.5, 0.5)
			if !armed {
				button.PassThrough().Disabled(true)
			}
		}
		if armed {
			ui.Key(c, "arm-esc", func() {
				ui.OnWindowShortcut(c, input.KeyEscape, 0, func() {
					if s.armedKey == key {
						s.disarm()
						s.markDirty()
					}
				}, ui.ShortcutOpts{AllowInTextInput: true})
			})
		}
		amountCh, dangerInk := dangerTone(c, button, semantic, armed, false, animate,
			semantic.GhostElement.Background, ui.Transparent())
		// Both labels stand in one cell, so the button is as wide as the longer
		// from the first and keeps its width as it turns: the turn crosses the
		// labels in place, and nothing beside it moves.
		ink := ui.Mix(c, semantic.Text.Default, dangerInk, amountCh)
		shiftPx := 4 * scale / theme.DefaultUIFontSize
		button.Body(func() {
			ui.Grid(c).GridCols(ui.TrackAuto()).Body(func() {
				if label != "" {
					lbl := components.CenteredLabel(c, label, theme.TextSmall, ink).
						GridPlacement(1, 1, 1, 1)
					lbl.Bind().
						Opacity(amountCh.Remap(c, 0, 0.5, 1, 0).Clamp(c, 0, 1)).
						TranslateY(ui.Lerp(c, 0, -shiftPx, amountCh))
					if armed {
						lbl.PassThrough()
					}
				}
				if armedLabel != "" {
					lbl := components.CenteredLabel(c, armedLabel, theme.TextSmall, ink).
						GridPlacement(1, 1, 1, 1)
					lbl.Bind().
						Opacity(amountCh.Remap(c, 0.5, 1, 0, 1).Clamp(c, 0, 1)).
						TranslateY(ui.Lerp(c, shiftPx, 0, amountCh))
					if !armed {
						lbl.PassThrough()
					}
				}
			})
		})
	})
}

// lingering keeps what goes standing where it stood while it fades.
func (s *State) lingering(c *ui.Ctx, key string, shown, animate bool, fn func()) {
	spec := ui.PresenceSpec{
		Enter: components.Glide(components.MotionNormal),
		Exit:  components.Glide(components.MotionNormal),
		From:  ui.PresenceVisual{}.Opacity(0),
	}
	if !animate {
		snap := ui.SpringSpec{Instant: true}
		spec.Enter, spec.Exit = snap, snap
	}
	ui.Key(c, key, func() {
		ui.Presence(c, shown, spec, func(c *ui.Ctx, _ ui.PresenceState) {
			ui.Row(c).Shrink(0).Align(ui.AlignStart, ui.AlignCenter).Body(fn)
		})
	})
}
