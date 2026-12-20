package onboarding

import (
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/gfx/text"
	"ekesti.dev/etch/ui"
)

// previewHeight is how tall an answer's preview stands, at the default UI
// size.
const previewHeight = 96

// themePreview is a small page in the theme chosen: the window's ground,
// a sheet on it with a heading and a line of prose. The System theme's is
// the two halves, night and day, side by side.
func themePreview(c *ui.Ctx, m metrics, choice appsettings.ThemeChoice, family string) {
	if choice != appsettings.System {
		miniPage(c, m, paletteOf(choice), family, true, true)
		return
	}
	ui.Row(c).W(ui.Pct(1)).Body(func() {
		ui.Box(c).W(ui.Flex(1)).Clip(ui.ClipRect).Body(func() {
			miniPage(c, m, paletteOf(appsettings.Starfield), family, true, false)
		})
		ui.Box(c).W(ui.Flex(1)).Clip(ui.ClipRect).Body(func() {
			miniPage(c, m, paletteOf(appsettings.Daybreak), family, false, true)
		})
	})
}

// paletteOf is choice's colors, a fixed theme's.
func paletteOf(choice appsettings.ThemeChoice) theme.Theme {
	settings := theme.DefaultSettings()
	settings.Appearance = theme.Appearance(choice)
	return settings.Semantic()
}

// miniPage is a sheet on the ground of semantic, its left or right edge
// cut where a split preview halves it.
func miniPage(c *ui.Ctx, m metrics, semantic theme.Theme, family string, left, right bool) {
	pad := 10 * m.k
	ui.Box(c).W(ui.Pct(1)).H(ui.Px(previewHeight * m.k)).Bg(semantic.Surface.Background).
		Pad(ui.Edge{Top: pad, Right: rightPad(right, pad), Left: leftPad(left, pad)}).Body(func() {
		radius := 6 * m.k
		l, rr := leftPad(left, radius), leftPad(right, radius)
		ui.Col(c).Fill().Bg(semantic.Surface.Page).
			Corners(l, rr, 0, 0).Border(ui.Border{Width: 1, Color: semantic.Border.Variant}).
			PadXY(12*m.k, 10*m.k).Gap(5*m.k).Body(func() {
			ui.Text(c, locales.Notebook(), text.Style{Family: family, Size: 13 * m.k, Weight: 600}).
				Fg(semantic.Text.Heading).MaxLines(1).Truncate(ui.TruncateEnd)
			ui.Text(c, locales.OnboardingSample(), text.Style{Family: family, Size: 11 * m.k, LineHeight: 1.5}).
				Fg(semantic.Text.Default).MaxLines(2).Truncate(ui.TruncateEnd)
		})
	})
}

func leftPad(on bool, pad float32) float32 {
	if on {
		return pad
	}
	return 0
}

func rightPad(on bool, pad float32) float32 { return leftPad(on, pad) }

// facePreview sets a large pair of letters and the sample line in family.
func facePreview(c *ui.Ctx, m metrics, semantic theme.Theme, family string) {
	ui.Row(c).W(ui.Pct(1)).H(ui.Px(previewHeight*m.k)).Bg(semantic.Surface.Page).
		PadXY(16*m.k, 0).Gap(14*m.k).Align(ui.AlignStart, ui.AlignCenter).Body(func() {
		ui.Text(c, "Ag", text.Style{Family: family, Size: 46 * m.k, Weight: 500}).
			Fg(semantic.Accent.Foreground).Shrink(0)
		ui.Text(c, locales.OnboardingSample(), text.Style{Family: family, Size: 13 * m.k, LineHeight: 1.5}).
			Fg(semantic.Text.Default).W(ui.Flex(1)).MinW(ui.Px(0)).MaxLines(3).Truncate(ui.TruncateEnd)
	})
}

// menuPreview draws a menu as it would open over a page: the Mac's own, in its material and its blue, or Incipit's, of
// the page's surfaces with a wash of its ink.
func menuPreview(c *ui.Ctx, m metrics, semantic theme.Theme, drawn bool) {
	ui.Box(c).W(ui.Pct(1)).H(ui.Px(previewHeight * 1.05 * m.k)).Bg(semantic.Surface.Page).Clip(ui.ClipRect).Body(func() {
		// Lines of a page behind it.
		ui.Col(c).Absolute().InsetTop(14 * m.k).InsetLeft(14 * m.k).InsetRight(14 * m.k).Gap(9 * m.k).Body(func() {
			for _, w := range []float32{0.92, 0.78, 0.86, 0.60} {
				ui.Box(c).W(ui.Pct(w)).H(ui.Px(5 * m.k)).Radius(3 * m.k).Bg(semantic.Text.Muted.ScaleAlpha(0.22))
			}
		})
		items := []string{locales.Open(), locales.OpenAlongside(), "", locales.Duplicate()}
		panel := ui.Col(c).Absolute().InsetLeft(34 * m.k).InsetTop(10 * m.k).W(ui.Px(150 * m.k)).PadAll(5 * m.k)
		dark := semantic.Dark
		if drawn {
			components.ElevatedSurface(panel, semantic, m.scale, components.PopoverElevation).
				Border(ui.Border{Width: components.Rim, Color: semantic.Text.Default.ScaleAlpha(0.1)})
		} else {
			material := ui.RGBA(246/255.0, 246/255.0, 246/255.0, 0.94)
			rim := ui.RGBA(0, 0, 0, 0.12)
			if dark {
				material, rim = ui.RGBA(50/255.0, 50/255.0, 52/255.0, 0.94), ui.RGBA(1, 1, 1, 0.14)
			}
			panel.Bg(material).Radius(8*m.k).Border(ui.Border{Width: 0.5, Color: rim}).
				Shadow(ui.Shadow{OffsetY: 8 * m.k, Blur: 24 * m.k, Color: ui.RGBA(0, 0, 0, 0.28)})
		}
		panel.Body(func() {
			for i, label := range items {
				if label == "" {
					rule := semantic.Text.Default.ScaleAlpha(0.12)
					if !drawn {
						rule = ui.RGBA(128/255.0, 128/255.0, 128/255.0, 0.3)
					}
					ui.Box(c).W(ui.Pct(1)).PadXY(0, 4*m.k).Body(func() {
						ui.Box(c).W(ui.Pct(1)).H(ui.Px(1)).Bg(rule)
					})
					continue
				}
				ink := semantic.Text.Default
				row := ui.Row(c).W(ui.Pct(1)).PadXY(8*m.k, 3*m.k).Radius(5 * m.k)
				if !drawn {
					ink = ui.RGBA(30/255.0, 30/255.0, 30/255.0, 1)
					if dark {
						ink = ui.RGBA(235/255.0, 235/255.0, 235/255.0, 1)
					}
				}
				if i == 1 {
					if drawn {
						row.Bg(semantic.Text.Default.ScaleAlpha(0.1))
					} else {
						row.Bg(ui.RGBA(0, 100/255.0, 225/255.0, 1))
						ink = ui.RGBA(1, 1, 1, 1)
					}
				}
				row.Body(func() {
					ui.Text(c, label, text.Style{Family: theme.UIFontFamily, Size: 12 * m.k}).
						Fg(ink).MaxLines(1).Truncate(ui.TruncateEnd)
				})
			}
		})
	})
}
