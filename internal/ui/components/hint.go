package components

import (
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/ekesti/etch/kit/overlay"
	"github.com/ekesti/etch/ui"
)

// HintSide is where a hint stands by its control: toward the open space
// beside it, so it never covers a neighbour.
type HintSide uint8

const (
	// HintAbove stands over the control, centred, or under it where there
	// is no room above.
	HintAbove HintSide = iota
	// HintBelow stands under it, as for what stands on the title line.
	HintBelow
	// HintAfter stands past its trailing edge, as for the field lane's.
	HintAfter
	// HintBefore stands before its leading edge, as for the desk lane's.
	HintBefore
)

// Hint attaches a delayed hover/focus tooltip in the shell's raised hairline
// material to el via Etch's overlay.AttachTooltip without disturbing focus or layout.
func Hint(c *ui.Ctx, semantic theme.Theme, el ui.Handle, label, binding string, side HintSide) ui.Handle {
	if label == "" || c == nil || el.Key() == 0 {
		return el
	}
	scale := UIFontSize(c)
	k := scale / theme.DefaultUIFontSize
	gap := 6 * k

	var anchor ui.AnchorOpts
	switch side {
	case HintBelow:
		anchor = ui.AnchorOpts{Side: ui.AnchorBottom, Align: ui.AnchorCenter, Offset: gap, Margin: 6}
	case HintAfter:
		anchor = ui.AnchorOpts{Side: ui.AnchorRight, Align: ui.AnchorCenter, Offset: gap, Margin: 6}
	case HintBefore:
		anchor = ui.AnchorOpts{Side: ui.AnchorLeft, Align: ui.AnchorCenter, Offset: gap, Margin: 6}
	default:
		anchor = ui.AnchorOpts{Side: ui.AnchorTop, Align: ui.AnchorCenter, Offset: gap, Margin: 6}
	}

	animate := !ReducedMotion(c) && MotionEnabled(c, true)

	return overlay.AttachTooltip(c, el,
		func(c *ui.Ctx, h ui.Handle, st overlay.OverlayState) {
			ElevatedSurface(
				h.PadXY(8*k, 4*k).
					Shadow(ui.Shadow{OffsetY: 2 * k, Blur: 10 * k, Color: ui.RGBA(0, 0, 0, 0.14)}).
					BindOpacity(st.Progress),
				semantic, scale, PopoverElevation,
			).Radius(8*k).
				Border(ui.Border{Width: 1, Color: semantic.Border.Variant}).
				Body(func() {
					ui.Row(c).Align(ui.AlignStart, ui.AlignCenter).Gap(8 * k).Body(func() {
						CenteredLabel(c, label, theme.TextSmall, semantic.Text.Default)
						if binding != "" {
							CenteredLabel(c, binding, theme.TextSmall, semantic.Text.Muted)
						}
					})
				})
		},
		overlay.TooltipOpts{
			OpenDelay:    theme.TooltipDelay,
			HasOpenDelay: true,
			Anchor:       anchor,
			Label:        label,
			Transition:   PopoverTransition(scale, animate),
		},
	)
}
