package components

import (
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/ekesti/etch/kit/nav"
	"github.com/ekesti/etch/motion"
	"github.com/ekesti/etch/ui"
)

type SegmentOption struct {
	Key   string
	Label string
	// Icon, if set, shows in place of the label, which then names the
	// option to assistive technology and in its tooltip.
	Icon     IconName
	Selected bool
	Action   func()
}

type Segmented struct {
	Key     string
	Label   string
	Animate bool
	Options []SegmentOption
}

func (s Segmented) View(c *ui.Ctx, semantic theme.Theme) ui.Handle {
	scale := UIFontSize(c)
	metrics := theme.DefaultControls.Scaled(scale)
	selected := 0
	indices := make([]int, len(s.Options))
	for index, option := range s.Options {
		indices[index] = index
		if option.Selected {
			selected = index
		}
	}
	var out ui.Handle
	ui.Key(c, s.Key, func() {
		activeSt := ui.Use(c, func() *ui.State[int] {
			return ui.NewState(selected)
		})
		if activeSt.Peek() != selected {
			activeSt.Set(selected)
		}
		spring := Glide(MotionNormal)
		if !s.Animate {
			spring = motion.SpringSpec{Instant: true}
		}

		out = nav.Segmented(c, activeSt, indices,
			func(c *ui.Ctx, parts nav.SegmentedParts[int]) {
				parts.Root.
					H(ui.Px(metrics.Height)).
					Shrink(0).
					Align(ui.AlignStart, ui.AlignCenter).
					Gap(theme.Space02.DIPs(scale)).
					PadAll(theme.Space02.DIPs(scale)).
					Radius(metrics.Radius).
					Bg(semantic.Surface.Inset)

				parts.Indicator().
					Radius(metrics.InnerRadius).
					Bg(semantic.Surface.Inverse)

				parts.RenderItems(func(c *ui.Ctx, h ui.Handle, idx int, st nav.SegmentedItemState) {
					option := s.Options[idx]
					borderCol := ui.Transparent()
					if st.FocusVisible {
						borderCol = semantic.Border.Focused
					}
					isSel := option.Selected || st.Selected
					h = h.PreserveFocus().
						H(ui.Px(metrics.Height-4*scale/theme.DefaultUIFontSize)).
						MinW(ui.Px(0)).
						PadXY(theme.Space08.DIPs(scale), 0).
						Radius(metrics.InnerRadius).
						Border(ui.Border{Width: 1, Color: borderCol}).
						Align(ui.AlignCenter, ui.AlignCenter)
					if isSel && !parts.HasIndicator {
						h = h.Bg(semantic.Surface.Inverse)
					}

					textColor := semantic.Text.Muted
					if isSel {
						textColor = semantic.Text.OnInverse
					}
					if option.Icon != "" {
						iconColor := semantic.Icon.Muted
						if option.Selected || st.Selected {
							iconColor = semantic.Text.OnInverse
						}
						h = Hint(c, semantic, h, option.Label, "", HintAbove)
						h = h.PadXY(theme.Space06.DIPs(scale), 0)
						h.Body(func() {
							Icon(c, option.Icon.SVG(), 16*scale/theme.DefaultUIFontSize, iconColor)
						})
						return
					}
					h.Body(func() {
						CenteredLabel(c, option.Label, theme.TextSmall, textColor)
					})
				})
			},
			nav.SegmentedOpts[int]{
				Label:  s.Label,
				Spring: spring,
				ItemLabel: func(idx int) string {
					if idx >= 0 && idx < len(s.Options) {
						return s.Options[idx].Label
					}
					return ""
				},
				OnChange: func(idx int) {
					if idx >= 0 && idx < len(s.Options) && s.Options[idx].Action != nil {
						s.Options[idx].Action()
					}
				},
			},
		)
	})
	return out
}
