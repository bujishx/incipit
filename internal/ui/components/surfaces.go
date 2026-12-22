package components

import (
	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/ui"
	"github.com/caelyreth/incipit/internal/ui/theme"
)

// Rim is the hairline a framed box is drawn in. It is laid out inside the
// box and takes room from flow children, whereas Float children (Pos/Inset*)
// are positioned relative to the parent's outer border-box and must add Rim
// when aligning with flow children inside the rim.
const Rim = float32(1)

// Within is the room inside a box outer across, framed in a Rim and pad
// in from it on either side: what its children are laid out in.
func Within(outer, pad float32) float32 { return outer - 2*(Rim+pad) }

// Around is how far across a box framed in a Rim is to hold inner, pad
// in from the rim on either side: the inverse of Within.
func Around(inner, pad float32) float32 { return inner + 2*(Rim+pad) }

// RaisedSurface returns a Node.Apply style modifier giving a panel, popover,
// dialog, or toast Incipit's shared flat raised material: panel radius, crisp
// Rim border, and elevated surface fill. Intended for low-cardinality
// containers rather than per-row loops.
func RaisedSurface(semantic theme.Theme, scale float32) func(ui.Node) ui.Node {
	radius := theme.DefaultControls.Scaled(scale).PanelRadius
	return func(h ui.Node) ui.Node {
		return h.Radius(radius).
			Border(ui.Border{Width: Rim, Color: semantic.Border.Default}).
			Bg(semantic.Surface.Elevated)
	}
}

// CardSurface returns a Node.Apply style modifier for page-surface cards and
// bordered panels: panel radius, variant hairline border, and page fill.
// Intended for low-cardinality containers rather than per-row loops.
func CardSurface(semantic theme.Theme, scale float32) func(ui.Node) ui.Node {
	radius := theme.DefaultControls.Scaled(scale).PanelRadius
	return func(h ui.Node) ui.Node {
		return h.Radius(radius).
			Border(ui.Border{Width: Rim, Color: semantic.Border.Variant}).
			Bg(semantic.Surface.Page)
	}
}

// InsetSurface returns a Node.Apply style modifier for recessed wells and
// control frames: control radius, variant hairline border, and inset fill.
// Intended for low-cardinality containers rather than per-row loops.
func InsetSurface(semantic theme.Theme, scale float32) func(ui.Node) ui.Node {
	radius := theme.DefaultControls.Scaled(scale).Radius
	return func(h ui.Node) ui.Node {
		return h.Radius(radius).
			Border(ui.Border{Width: Rim, Color: semantic.Border.Variant}).
			Bg(semantic.Surface.Inset)
	}
}

// EdgeFade caches the top and bottom eased fade gradient brushes for a background
// color so scrolled content softens at the view's edges cleanly.
type EdgeFade struct {
	ink    ui.Color
	top    ui.Brush
	bottom ui.Brush
}

// Paint draws the top and bottom edge fades of height top and bottom over
// view in ink.
func (f *EdgeFade) Paint(cv VectorPainter, view geom.RectF, ink ui.Color, top, bottom float32) {
	if cv == nil || view.H <= 0 || top+bottom <= 0 || top+bottom >= float32(view.H) {
		return
	}
	if f.ink != ink || !f.top.Active() {
		f.ink = ink
		f.top = ui.LinearGradientPoints(0, 0, 0, 1, edgeStops(ink, true)...)
		f.bottom = ui.LinearGradientPoints(0, 0, 0, 1, edgeStops(ink, false)...)
	}
	if top > 0 {
		cv.FillBrush(geom.RectF{X: view.X, Y: view.Y, W: view.W, H: float64(top)}, [4]float32{}, f.top)
	}
	if bottom > 0 {
		y0 := view.Y + view.H - float64(bottom)
		cv.FillBrush(geom.RectF{X: view.X, Y: y0, W: view.W, H: float64(bottom)}, [4]float32{}, f.bottom)
	}
}

func edgeStops(ink ui.Color, top bool) []ui.GradientStop {
	ease := [...]float32{0, 0.156, 0.5, 0.844, 1}
	stops := make([]ui.GradientStop, len(ease))
	for index, alpha := range ease {
		if top {
			alpha = 1 - alpha
		}
		stops[index] = ui.ColorStop(float32(index)/4, ink.ScaleAlpha(alpha))
	}
	return stops
}

type DividerWeight uint8

const (
	DefaultDivider DividerWeight = iota + 1
	VariantDivider
	FadedDivider
)

func DividerColor(semantic theme.Theme, weight DividerWeight) ui.Color {
	switch weight {
	case VariantDivider:
		return semantic.Border.Variant
	case FadedDivider:
		return semantic.Border.Default.ScaleAlpha(0.6)
	default:
		return semantic.Border.Default
	}
}

func HorizontalDivider(
	c *ui.Ctx,
	semantic theme.Theme,
	weight DividerWeight,
) ui.Node {
	return ui.Box(c).W(ui.Pct(1)).H(ui.Px(1)).Shrink(0).
		Bg(DividerColor(semantic, weight))
}

func VerticalDivider(
	c *ui.Ctx,
	semantic theme.Theme,
) ui.Node {
	return ui.Box(c).W(ui.Px(1)).H(ui.Px(16 * UIFontSize(c) / theme.DefaultUIFontSize)).
		Shrink(0).Bg(DividerColor(semantic, DefaultDivider))
}
