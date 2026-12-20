package page

import (
	"fmt"
	"testing"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/gfx/text"
	"ekesti.dev/etch/ui"
)

func paintReferenceEdges(p components.VectorPainter, view geom.RectF, pageBg ui.Color, top, bottom float32) {
	ease := [...]float32{0, 0.156, 0.5, 0.844, 1}
	paintBand := func(y0, y1 float32, fromTop bool) {
		stops := make([]ui.GradientStop, len(ease))
		for i, a := range ease {
			alpha := 1 - a
			if !fromTop {
				alpha = a
			}
			stops[i] = ui.GradientStop{Offset: float32(i) / 4, Color: pageBg.WithAlpha(alpha)}
		}
		p.FillBrush(geom.RectF{X: view.X, Y: float64(y0), W: view.W, H: float64(y1 - y0)}, [4]float32{}, ui.LinearGradientPoints(
			0, 0,
			0, 1,
			stops...,
		))
	}
	if top > 0 {
		paintBand(float32(view.Y), float32(view.Y)+top, true)
	}
	if bottom > 0 {
		paintBand(float32(view.Y+view.H)-bottom, float32(view.Y+view.H), false)
	}
}

func TestEdgeFadesMatchGradientMasks(t *testing.T) {
	t.Parallel()
	for _, appearance := range []theme.Appearance{theme.Daybreak, theme.Starfield} {
		for _, scale := range []float32{1, 2} {
			for _, height := range []int{200, 263} {
				t.Run(fmt.Sprint(appearance, "/", scale, "/", height), func(t *testing.T) {
					el := newElement(t)
					settings := theme.DefaultSettings()
					settings.Appearance = appearance
					el.Theme = settings.Semantic()
					el.Top, el.Bottom, el.Dock = 64, 48, 48
					top, bottom := el.edgeFades()
					draw := func(p *ui.Canvas, view geom.RectF) {
						p.FillRect(geom.RectF{X: view.X + 8, Y: view.Y, W: 24, H: view.H}, el.Theme.Accent.Foreground)
						p.FillRect(geom.RectF{X: view.X + 40, Y: view.Y, W: 24, H: view.H}, el.Theme.Prose.Selection)
						l1 := el.textSys().Layout(text.Params{Text: "Title", Style: text.Style{Family: theme.UIFontFamily, Size: 19}})
						l2 := el.textSys().Layout(text.Params{Text: "Text", Style: text.Style{Family: theme.UIFontFamily, Size: 19}})
						p.DrawText(float32(view.X)+72, float32(view.Y)+8, l1, el.Theme.Text.Default)
						p.DrawText(float32(view.X)+72, float32(view.Y+view.H)-28, l2, el.Theme.Text.Default)
					}
					tt := newTester(t, func(c *ui.Ctx) {
						if sys := c.TextSystem(); sys != nil {
							el.textSystem = sys
						}
						ui.Box(c).Fill().Bg(el.Theme.Surface.Page).Body(func() {
							ui.Box(c).Absolute().Pos(0, 0).Size(ui.Px(160), ui.Px(float32(height))).
								Draw(draw).DrawOver(func(p *ui.Canvas, bounds geom.RectF) {
								paintReferenceEdges(p, bounds, el.Theme.Surface.Page, top, bottom)
							})
							ui.Box(c).Absolute().Pos(160, 0).Size(ui.Px(160), ui.Px(float32(height))).
								Draw(draw).DrawOver(func(p *ui.Canvas, bounds geom.RectF) {
								el.paintEdges(p, textRect(bounds))
							})
						})
					}, 320, height)
					tt.Resize(320, height, float64(scale))
					img := tt.Image()
					offset := int(160 * scale)
					textDifference := 0
					for row := range img.Bounds().Dy() {
						for column := range offset {
							before, after := img.NRGBAAt(column, row), img.NRGBAAt(column+offset, row)
							for _, delta := range []int{int(before.R) - int(after.R), int(before.G) - int(after.G), int(before.B) - int(after.B)} {
								if column >= int(72*scale) {
									textDifference = max(textDifference, delta, -delta)
									continue
								}
								if delta < -3 || delta > 3 {
									t.Fatalf("The edge fade changed at (%d,%d): %v versus %v.", column, row, before, after)
								}
							}
						}
					}
					if textDifference > 6 {
						t.Fatalf("The edge fade changed text coverage by %d/255.", textDifference)
					}
				})
			}
		}
	}
}
