package shell

import (
	"time"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

// confirmWindow is how long what cannot be undone waits for its second
// click.
const confirmWindow = 4 * time.Second

// dangerTone drives a control's danger-arming spring and hover fade together,
// painting its background, border, and focused ring, and returns the arming
// progress (0..1) and danger foreground color for its contents.
func dangerTone(
	c *ui.Ctx,
	btn ui.Handle,
	semantic theme.Theme,
	armed, keyed, animate bool,
	restGround, restBorder ui.Color,
) (float32, ui.Color) {
	var amount float32
	if armed {
		amount = 1
	}
	if animate {
		amount = max(0, min(followHandle(c, btn, "armed", amount, motionArm, animate), 1))
	}
	danger := semantic.Status.Danger
	hoverGround := components.Blend(restGround, semantic.GhostElement.Hover, 1)
	base := restGround
	if keyed {
		base = hoverGround
	}
	focused := ui.Use(c, func() *ui.State[bool] { return ui.NewState(false) })
	bdrCol := components.Blend(restBorder, danger.Border, amount)
	if focused.Get(c) {
		bdrCol = semantic.Border.Focused
	}
	btn = btn.Bg(components.Blend(base, danger.Background, amount)).
		Border(ui.Border{Width: 1, Color: bdrCol}).
		OnFocus(func(visible bool) { focused.Set(visible) }).
		OnBlur(func() { focused.Set(false) })
	if !keyed {
		btn.Interactive(ui.Style{}.Bg(components.Blend(hoverGround, danger.Background, amount)), components.HoverInSpring(animate))
	}
	return amount, danger.Foreground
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
		}
		if !animate {
			snap := ui.SpringSpec{Instant: true}
			spec = ui.PresenceSpec{Enter: snap, Exit: snap}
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
			button.TransformOrigin(0.5, 0.5).
				BindOpacity(ps.Progress).
				BindScale(ps.Progress.Remap(c, 0, 1, 0.92, 1))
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
		amount, dangerInk := dangerTone(c, button, semantic, armed, false, animate,
			semantic.GhostElement.Background, ui.Transparent())
		// Both labels stand in one cell, so the button is as wide as the longer
		// from the first and keeps its width as it turns: the turn crosses the
		// labels in place, and nothing beside it moves.
		ink := components.Blend(semantic.Text.Default, dangerInk, amount)
		button.Body(func() {
			ui.Grid(c).GridCols(ui.TrackAuto()).Body(func() {
				for _, face := range [...]struct {
					text    string
					opacity float32
					// The label going leaves before the one coming arrives, each
					// shifting a little, so the two are never read over each other.
					shift float32
				}{
					{label, 1 - min(1, amount/0.5), -amount},
					{armedLabel, max(0, amount-0.5) / 0.5, 1 - amount},
				} {
					if face.text == "" {
						continue
					}
					shown := components.CenteredLabel(c, face.text, theme.TextSmall, ink).
						GridPlacement(1, 1, 1, 1).Opacity(face.opacity).
						TranslateY(face.shift * 4 * scale / theme.DefaultUIFontSize)
					if face.opacity < 0.01 {
						shown.PassThrough()
					}
				}
			})
		})
	})
}

// lingering keeps what goes standing where it stood while it fades.
func (s *State) lingering(c *ui.Ctx, key string, shown, animate bool, fn func()) {
	ui.Key(c, key, func() {
		box := ui.Row(c).Shrink(0).Align(ui.AlignStart, ui.AlignCenter)
		target := float32(0)
		if shown {
			target = 1
		}
		p := followHandle(c, box, "shown", target, components.MotionNormal, animate)
		p = max(0, min(p, 1))
		if p < 0.01 {
			return
		}
		box.Opacity(p).Body(fn)
	})
}
