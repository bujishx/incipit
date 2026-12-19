package components

import (
	"math"
	"unicode/utf8"

	"github.com/caelyreth/incipit/internal/ui/theme"
	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/gfx/text"
	"ekesti.dev/etch/ui"
)

// Keycap is how one key shows wherever keys are named: a cap of the UI
// face's small text, square for a single glyph and widened for a word.
type Keycap struct {
	Height, Radius, Gap, PadX float32
	Face, Border, Ink         ui.Color
	Text                      theme.TextSize
	scale                     float32
	sys                       *text.System
}

// KeycapStyle is a key's cap at the UI size scale. Compact caps sit inside
// an inset field, on the page surface.
func KeycapStyle(semantic theme.Theme, scale float32, compact bool) Keycap {
	unit := scale / theme.DefaultUIFontSize
	style := Keycap{
		Height: 22 * unit, Radius: 5 * unit,
		Gap: theme.Space02.DIPs(scale), PadX: theme.Space06.DIPs(scale),
		Face: semantic.Surface.Inset, Border: semantic.Border.Variant, Ink: semantic.Text.Default,
		Text: theme.TextXSmall, scale: scale,
	}
	if compact {
		style.Height, style.Face = 20*unit, semantic.Surface.Page
	}
	return style
}

// WithTextSystem binds the host *text.System so standalone Paint calls share its glyph atlas.
func (k Keycap) WithTextSystem(sys *text.System) Keycap {
	k.sys = sys
	return k
}

func (k Keycap) textSys() *text.System {
	if k.sys != nil {
		return k.sys
	}
	return text.Shared()
}

// glyphDrop is how far below its line's middle a key's glyph stands
// centred, as a share of its size: the UI face draws ↩ a ninth of an em
// above the middle that ⌘, the arrows and the letters share.
func glyphDrop(key string) float32 {
	if key == "↩" {
		return 0.11
	}
	return 0
}

// Square reports whether key takes a square cap.
func (k Keycap) Square(key string) bool { return utf8.RuneCountInString(key) == 1 }

// Lift is how far a cap's glyphs rise to center optically.
func (k Keycap) Lift() float32 { return capLiftSys(k.textSys(), k.scale) }

// Keycaps is a run of caps as an element, labelled for assistive
// technology as label.
func Keycaps(c *ui.Ctx, style Keycap, keys []string, label string) ui.Handle {
	if c != nil && c.TextSystem() != nil {
		style.sys = c.TextSystem()
	}
	_, width := style.Widths(keys)
	h := ui.Box(c).Size(ui.Px(width), ui.Px(style.Height))
	if label != "" {
		h = h.Access(ui.Access{Label: label})
	}
	return h.Draw(func(cv *ui.Canvas, rect geom.RectF) {
		style.Paint(cv, keys, float32(rect.X), float32(rect.Y), 1)
	})
}

// glyphs shapes key in the UI face, at the style's size and line height.
func (k Keycap) glyphs(key string) *text.Layout {
	size, line := k.Text.Size(k.scale), k.Text.LineHeight(k.scale)
	return k.textSys().Layout(text.Params{
		Text: key,
		Style: text.Style{
			Family:     theme.UIFontFamily,
			Size:       size,
			LineHeight: line / max(size, 1),
			Features:   "tnum",
		},
		NoWrap: true,
	})
}

// Widths measures each key's cap and the run's whole width.
func (k Keycap) Widths(keys []string) ([]float32, float32) {
	widths := make([]float32, len(keys))
	total := float32(0)
	for index, key := range keys {
		widths[index] = k.Height
		if !k.Square(key) {
			l := k.glyphs(key)
			widths[index] = max(k.Height, float32(math.Ceil(float64(l.Width)))+2*k.PadX)
		}
		total += widths[index]
	}
	if len(keys) > 1 {
		total += k.Gap * float32(len(keys)-1)
	}
	return widths, total
}

// CaptionedWidth is the width of keys' caps with caption after them.
func (k Keycap) CaptionedWidth(keys []string, caption string) float32 {
	_, width := k.Widths(keys)
	if caption == "" {
		return width
	}
	l := k.glyphs(caption)
	return width + 2*k.Gap + l.Width
}

// PaintCaptioned draws keys as Paint does, caption after them in their
// ink, on their line.
func (k Keycap) PaintCaptioned(p VectorPainter, keys []string, caption string, left, top, alpha float32) {
	k.Paint(p, keys, left, top, alpha)
	if p == nil || caption == "" {
		return
	}
	_, width := k.Widths(keys)
	line := k.Text.LineHeight(k.scale)
	p.DrawText(left+width+2*k.Gap, top+(k.Height-line)/2-k.Lift(), k.glyphs(caption), k.Ink.ScaleAlpha(alpha))
}

// Paint draws keys as a run of caps from left, their tops at top, faded by
// alpha.
func (k Keycap) Paint(p VectorPainter, keys []string, left, top, alpha float32) {
	if p == nil {
		return
	}
	widths, _ := k.Widths(keys)
	line := k.Text.LineHeight(k.scale)
	faceCol := k.Face.ScaleAlpha(alpha)
	borderCol := k.Border.ScaleAlpha(alpha)
	inkCol := k.Ink.ScaleAlpha(alpha)
	radii := [4]float32{k.Radius, k.Radius, k.Radius, k.Radius}
	for index, key := range keys {
		box := geom.RectF{X: float64(left), Y: float64(top), W: float64(widths[index]), H: float64(k.Height)}
		p.FillRoundedRect(box, radii, faceCol)
		p.Border(box, radii, 1, borderCol)
		glyphs := k.glyphs(key)
		x := float32(box.X) + (float32(box.W)-glyphs.Width)/2
		y := float32(box.Y) + (float32(box.H)-line)/2 + glyphDrop(key)*k.Text.Size(k.scale)
		p.DrawText(x, y-k.Lift(), glyphs, inkCol)
		left += widths[index] + k.Gap
	}
}
