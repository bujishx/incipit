package components

import (
	"github.com/caelyreth/incipit/internal/ui/theme"
	"ekesti.dev/etch/kit/control"
	"ekesti.dev/etch/ui"
)

// Switch is Incipit's controlled settings switch using the source 34x20/14 geometry
// and shared normal spring transition.
type Switch struct {
	Key      string
	Label    string
	Selected bool
	Disabled bool
	Animate  bool
	Action   func(bool)
}

func (s Switch) View(c *ui.Ctx, semantic theme.Theme) ui.Handle {
	scale := UIFontSize(c)
	metrics := theme.DefaultControls.Scaled(scale)
	k := scale / theme.DefaultUIFontSize
	height := metrics.Height - 12*k
	width := height + 14*k
	thumb := height - 6*k
	outerWidth := width + 12*k

	var h ui.Handle
	ui.Key(c, s.Key, func() {
		checkedSt := ui.Use(c, func() *ui.State[bool] {
			return ui.NewState(s.Selected)
		})
		if checkedSt.Peek() != s.Selected {
			checkedSt.Set(s.Selected)
		}

		border := Rim
		margin := (height - thumb) / 2
		travel := width - thumb - 2*margin

		h = control.Switch(c, checkedSt, func(c *ui.Ctx, h ui.Handle, on bool) {
			target := float32(0)
			if on {
				target = 1
			}
			progress := ui.Float{}.Add(c, target)
			if s.Animate && !s.Disabled {
				progress = ui.Spring(c, target, Glide(MotionNormal))
			}

			trackRef := ui.UseRef(c)
			trackCol := ui.Mix(c, semantic.Element.Selected, semantic.Accent.Foreground, progress)
			thumbCol := ui.Mix(c, semantic.Text.Muted, semantic.Accent.OnAccent, progress)

			h = h.Ref(trackRef).Size(ui.Px(outerWidth), ui.Px(metrics.Height)).
				Align(ui.AlignCenter, ui.AlignCenter)
			if s.Disabled {
				h = h.Opacity(DisabledOpacity)
			}
			trackFocused := trackRef.IsFocusVisible()
			trackBorder := ui.Transparent()
			if trackFocused {
				trackBorder = semantic.Border.Focused
			}
			h.Body(func() {
				ui.Box(c).
					Size(ui.Px(width), ui.Px(height)).
					Radius(height / 2).
					Border(ui.Border{Width: border, Color: trackBorder}).
					Bg(trackCol).
					Body(func() {
						ui.Box(c).
							Pos(margin, margin).
							Float().
							BindTranslateX(ui.Lerp(c, 0, travel, progress)).
							Size(ui.Px(thumb), ui.Px(thumb)).
							Radius(thumb / 2).
							Bg(thumbCol)
					})
			})
		}, control.SwitchOpts{
			Label:    s.Label,
			Disabled: s.Disabled,
			OnChange: s.Action,
		})
	})
	return h
}
