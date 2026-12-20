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
		checkedSt := ui.UseState(c, s.Selected)
		if checkedSt.Peek() != s.Selected {
			checkedSt.Set(s.Selected)
		}

		border := Rim
		margin := (height - thumb) / 2
		travel := width - thumb - 2*margin

		h = control.Switch(c, checkedSt, func(c *ui.Ctx, h ui.Handle, on bool) {
			animSpring := ui.SpringSpec{Instant: true}
			if s.Animate && !s.Disabled {
				animSpring = Glide(MotionNormal)
			}

			trackRef := ui.Use[ui.Ref](c)
			trackCol := semantic.Element.Selected
			thumbCol := semantic.Text.Muted
			thumbX := float32(0)
			if on {
				trackCol = semantic.Accent.Foreground
				thumbCol = semantic.Accent.OnAccent
				thumbX = travel
			}

			h = h.Ref(trackRef).Size(ui.Px(outerWidth), ui.Px(metrics.Height)).
				Align(ui.AlignCenter, ui.AlignCenter)
			if s.Disabled {
				h = h.Opacity(DisabledOpacity)
			}
			trackFocused := trackRef.IsFocusVisible(c)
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
					Animate(ui.Anim{Spring: animSpring}).
					Body(func() {
						ui.Box(c).
							Pos(margin, margin).
							Float().
							TranslateX(thumbX).
							Size(ui.Px(thumb), ui.Px(thumb)).
							Radius(thumb / 2).
							Bg(thumbCol).
							Animate(ui.Anim{Spring: animSpring})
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
