package shell

import (
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/ui"
)

// titleLine is how tall the title line is from the window's top, in the
// window's points whatever the type's size: the band the window's
// controls are centred in, or a title bar's height where there are none.
func titleLine(c *ui.Ctx) float32 {
	if c != nil {
		if band := float32(c.Env().TitleBar.Height); band > 0 {
			return band
		}
	}
	return theme.DefaultLayout.Titlebar
}

// chromeInset is how far what stands on the title line keeps in from the
// window's edges, and from the window's controls.
var chromeInset = theme.DefaultLayout.ChromeGutter / 2

// clearOfControls is how far content on the title line across b, in the
// window, keeps in from b's start and from its end, clear by chromeInset
// of the window's controls as far as they reach into it from either side
// of the window, and no further than b goes.
func clearOfControls(c *ui.Ctx, b geom.RectF) (lead, trail float32) {
	if b.W <= 0 || c == nil {
		return 0, 0
	}
	bar := c.Env().TitleBar
	if bar.Left > 0 {
		lead = max(0, min(float32(bar.Left)+chromeInset-float32(b.X), float32(b.W)))
	}
	if bar.Right > 0 {
		w, _ := viewportSize(c)
		trail = max(0, min(float32(b.X+b.W)-(w-float32(bar.Right))+chromeInset, float32(b.W)))
	}
	return lead, trail
}

// columnHead is a column's head: the title line across the column, a drag
// on it moving the window, and over it, as far shown as shown, a strip of
// buttons centred on the window's controls: at the column's start what
// info shows of the column, if anything, and at its end what closes it.
func (s *State) columnHead(c *ui.Ctx, semantic theme.Theme, key string, lead, trail float32, shownCh ui.Channel, shownTarget float32,
	info func(), close chromeButton, menu func(*components.Menu), animate bool) {
	renderBand := func(c *ui.Ctx, band ui.Node) {
		band.Absolute().InsetTop(0).InsetLeft(0).InsetRight(0).H(ui.Px(titleLine(c))).
			DragWindow().
			Body(func() {
				if shownTarget <= 0.001 && !shownCh.Active(c) && shownCh.Value() <= 0.001 {
					return
				}
				if shownTarget <= 0.001 && shownCh.Active(c) {
					ui.OnSettle(c, shownCh, func() { s.markDirty() })
				}
				row := ui.Row(c).Fill().
					Align(ui.AlignStart, ui.AlignCenter).
					Pad(ui.Edge{Left: max(chromeInset, lead), Right: max(chromeInset, trail)})
				if shownTarget <= 0.001 {
					row = row.PassThroughSubtree()
				}
				row.Body(func() {
					back := chromeButton{key: "back-to-field", label: locales.BackToField(), icon: components.IconBack,
						binding: s.binding("window.field"), side: components.HintBelow, action: s.returnToField}
					groups := []components.ActionGroup{{Key: "back", Label: locales.HeadField(), Actions: []func(){func() {
						back.view(c, semantic, animate)
					}}}}
					if info != nil {
						groups = append(groups, components.ActionGroup{Key: "info", Label: locales.HeadSheet(), Actions: []func(){info}})
					}
					left := ui.Row(c).MinW(ui.Px(0))
					left.Bind().Opacity(shownCh)
					left.Body(func() {
						components.ActionDock{Key: "head-strip", Label: locales.HeadColumn(), Groups: groups, Bare: 1, Joined: true, Animate: animate}.
							View(c, semantic)
					})
					ui.Box(c).W(ui.Flex(1))
					close.icon = components.IconClose
					right := ui.Row(c).Shrink(0)
					right.Bind().Opacity(shownCh)
					right.Body(func() {
						components.ActionDock{Key: "head-close", Label: locales.Close(), Groups: []components.ActionGroup{{Key: "close", Label: locales.Close(),
							Actions: []func(){func() { close.view(c, semantic, animate) }}}}, Bare: 1, Joined: true, Animate: animate}.
							View(c, semantic)
					})
				})
			})
	}
	ui.Key(c, key, func() {
		if menu != nil {
			ui.Key(c, "menu", func() {
				components.AttachContextMenu(c, semantic, locales.HeadColumn(), menu, renderBand, passiveContextMenuOpts())
			})
			return
		}
		ui.Key(c, "plain", func() {
			renderBand(c, ui.Row(c))
		})
	})
}
