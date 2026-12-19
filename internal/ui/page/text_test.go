package page

import (
	"testing"

	"github.com/caelyreth/incipit/internal/ui/theme"
	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/gfx/text"
	"ekesti.dev/etch/ui"
)

// Moving a text origin must show the same glyphs as moving the whole
// resting line. Per-glyph pixel snapping changes the spaces between them.
func TestTextMovesAsOneLineAtFractionalOrigins(t *testing.T) {
	t.Parallel()
	sys := text.New()
	layout := &textLayout{
		sys:    sys,
		params: text.Params{Text: "Sphinx 0123456789 fi", Style: text.Style{Family: theme.UIFontFamily, Size: 17}},
		raw:    "Sphinx 0123456789 fi",
	}
	for _, scale := range []float32{1, 2} {
		dx, dy := float32(0), float32(0)
		tester := newTester(t, func(c *ui.Ctx) {
			ui.Box(c).Fill().Bg(ui.RGBA(0, 0, 0, 1)).Draw(func(p *ui.Canvas, _ geom.RectF) {
				ink := ui.RGBA(220.0/255, 220.0/255, 220.0/255, 1)
				paintText(p, layout, 24+dx, 24+dy, ink)
				p.PushTranslate(dx, dy)
				p.DrawText(324, 24, layout.ensure(), ink)
				p.PopTransform()
			})
		}, 600, 80)
		tester.Resize(600, 80, float64(scale))
		checkMatch := func(label string, val float32) {
			t.Helper()
			tester.Frame()
			img := tester.Image()
			offset := int(300 * scale)
			for y := 0; y < img.Bounds().Dy(); y++ {
				for x := 0; x < int(280*scale); x++ {
					a, b := img.NRGBAAt(x, y), img.NRGBAAt(x+offset, y)
					for _, delta := range []int{int(a.R) - int(b.R), int(a.G) - int(b.G), int(a.B) - int(b.B)} {
						if delta < -2 || delta > 2 {
							t.Fatalf("At %v× scale, %s %v DIP differs from a translated line at pixel (%d, %d): %v versus %v.",
								scale, label, val, x, y, a, b)
						}
					}
				}
			}
		}
		for step := range 8 {
			dx, dy = float32(step)/8, 0
			checkMatch("dx", dx)
		}
		for step := range 8 {
			dx, dy = 0, float32(step)/8
			checkMatch("dy", dy)
		}
	}
}
