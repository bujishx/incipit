package components

import (
	"math"

	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/gfx/svg"
	"github.com/ekesti/etch/kit/overlay"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

const (
	menuOverMaterial = 0.85
	menuText         = 13
)

type overlayMenuItemData struct {
	entry    *MenuEntry
	hasMarks bool
	hasIcons bool
}

func (m *Menu) overlayItems(rev *ui.State[uint64]) []overlay.MenuItem {
	if m == nil {
		return nil
	}
	var hasMarks, hasIcons bool
	for _, e := range m.items {
		if e.isSep {
			continue
		}
		if e.icon != nil {
			hasIcons = true
		}
		if !e.palette && e.submenu == nil && e.checked {
			hasMarks = true
		}
	}
	out := make([]overlay.MenuItem, 0, len(m.items))
	for _, e := range m.items {
		if e.isSep {
			out = append(out, overlay.MenuItem{Kind: overlay.MenuSeparator})
			continue
		}
		sel := e.onSelect
		if sel != nil && rev != nil {
			fn := sel
			sel = func() {
				fn()
				rev.Set(rev.Peek() + 1)
			}
		}
		item := overlay.MenuItem{
			ID:       e.id,
			Label:    e.label,
			Shortcut: e.accelerator,
			Disabled: e.disabled,
			Checked:  e.checked,
			Data: overlayMenuItemData{
				entry:    e,
				hasMarks: hasMarks,
				hasIcons: hasIcons,
			},
			OnSelect: sel,
		}
		if e.hasSwatch {
			item.Swatch = e.swatch
		}
		if e.palette {
			item.Kind = overlay.MenuPalette
			item.GroupLabel = e.label
			if e.submenu != nil {
				item.Children = e.submenu.overlayItems(rev)
			}
		} else if e.submenu != nil {
			item.Kind = overlay.MenuSubmenu
			item.Children = e.submenu.overlayItems(rev)
		} else if e.radio {
			item.Kind = overlay.MenuRadio
		} else if e.checked {
			item.Kind = overlay.MenuCheckbox
		}
		out = append(out, item)
	}
	return out
}

func incipitMenuOpts(semantic theme.Theme, scale float32, label string, transition ui.TransitionSpec) overlay.MenuOpts {
	controls := theme.DefaultControls.Scaled(scale)
	inset := theme.Space04.DIPs(scale) + 1
	return overlay.MenuOpts{
		Anchor: ui.AnchorOpts{
			Side:   ui.AnchorBottom,
			Align:  ui.AnchorStart,
			Offset: theme.Space04.DIPs(scale),
			Margin: theme.Space08.DIPs(scale),
		},
		Label:            label,
		ZOrder:           240,
		Transition:       transition,
		Flyout:           true,
		FlyoutMaterial:   true,
		FlyoutRadius:     controls.PanelRadius,
		FlyoutFadeIn:     true,
		FlyoutSubmenuPad: inset + Rim,
		RenderContainer: func(c *ui.Ctx, h ui.Handle, st overlay.OverlayState) {
			renderIncipitMenuContainer(c, h, st, semantic, scale)
		},
	}
}

func renderIncipitMenuContainer(c *ui.Ctx, h ui.Handle, st overlay.OverlayState, semantic theme.Theme, scale float32) {
	k := scale / theme.DefaultUIFontSize
	controls := theme.DefaultControls.Scaled(scale)
	inset := theme.Space04.DIPs(scale) + 1
	ink := semantic.Text.Default
	rim := ink.ScaleAlpha(0.1)
	bg := semantic.Surface.Elevated
	if st.HasMaterial {
		bg = bg.ScaleAlpha(menuOverMaterial)
	}
	h = h.MinW(ui.Px(180*k)).
		Align(ui.AlignStart, ui.AlignStretch).
		Radius(controls.PanelRadius).
		PadAll(inset).
		Border(ui.Border{Width: Rim, Color: rim}).
		Bg(bg)
	if !st.InFlyout {
		h = h.Shadow(ui.Shadow{OffsetY: 6 * k, Blur: 20 * k, Color: ui.RGBA(0, 0, 0, 0.18)}).
			BindOpacity(st.Progress)
	}
}

func renderIncipitMenuItem(c *ui.Ctx, h ui.Handle, it overlay.MenuItem, st overlay.MenuRenderItemState, semantic theme.Theme, scale float32, onClose func()) {
	k := scale / theme.DefaultUIFontSize
	controls := theme.DefaultControls.Scaled(scale)
	inset := theme.Space04.DIPs(scale) + 1
	size := menuText * k
	line := theme.RowTitle.LineHeight(scale)
	pad := theme.Space02.DIPs(scale)
	across := 8 * k
	ink := semantic.Text.Default
	rule := ink.ScaleAlpha(0.12)
	wash := ink.ScaleAlpha(0.10)

	if it.Kind == overlay.MenuSeparator {
		h.AlignSelf(ui.AlignStretch).PadXY(across, 4*k).Shrink(0).Body(func() {
			ui.Box(c).W(ui.Flex(1)).H(ui.Px(1)).Bg(rule)
		})
		return
	}

	var entry *MenuEntry
	var hasMarks, hasIcons bool
	switch d := it.Data.(type) {
	case overlayMenuItemData:
		entry, hasMarks, hasIcons = d.entry, d.hasMarks, d.hasIcons
	case *MenuEntry:
		entry = d
	}

	rtl := c != nil && c.Env().RightToLeft

	if (it.Kind == overlay.MenuPalette || it.Kind == overlay.MenuGroup) && entry != nil && entry.palette && entry.submenu != nil {
		paletteSwatch := 16 * k
		paletteGap := 9 * k
		paletteRingOut := 2.5 * k
		paletteRing := 1.5 * k
		lead := across - paletteRingOut
		if hasMarks {
			lead += 16*k + 8*k
		}
		padY := 6*k - paletteRingOut
		padEnd := across - paletteRingOut
		padEdge := ui.PadTRBL(padY, padEnd, padY, lead)
		if rtl {
			padEdge = ui.PadTRBL(padY, lead, padY, padEnd)
		}
		h.Pad(padEdge).
			Align(ui.AlignStart, ui.AlignCenter).
			Gap(paletteGap - 2*paletteRingOut).
			Shrink(0).
			Body(func() {
				for i, sw := range entry.submenu.items {
					if sw.isSep {
						continue
					}
					sw := sw
					ui.Key(c, i, func() {
						hovered := ui.UseState(c, false)
						focused := ui.UseState(c, false)
						disabled := sw.disabled || entry.disabled
						var swStates input.AccessStates
						var swActions input.AccessActions
						if !disabled {
							swStates |= input.AccessFocusable
							swActions |= input.ActionPress
						} else {
							swStates |= input.AccessDisabled
						}
						if sw.checked {
							swStates |= input.AccessChecked
						}
						fill := semantic.Text.Muted
						if sw.hasSwatch {
							fill = sw.swatch
						}
						if disabled {
							fill = fill.ScaleAlpha(0.4)
						}
						mark := ui.RGBA(0, 0, 0, 1)
						if relativeLuminance(fill) < 0.4 {
							mark = ui.RGBA(1, 1, 1, 1)
						}
						ring := !disabled && (hovered.Get(c) || focused.Get(c) || st.PaletteIndex == i)
						checked := sw.checked
						side := paletteSwatch + 2*paletteRingOut
						swIdx := i
						activateSwatch := func() {
							if disabled {
								return
							}
							if st.SelectSwatch != nil {
								st.SelectSwatch(swIdx)
								return
							}
							if sw.onSelect != nil {
								sw.onSelect()
							}
							if onClose != nil {
								onClose()
							}
						}
						outer := ui.Box(c).
							Size(ui.Px(side), ui.Px(side)).
							Radius(side / 2).
							Shrink(0).
							Disabled(disabled).
							Access(ui.Access{
								Role:    input.RoleRadio,
								Label:   sw.label,
								States:  swStates,
								Actions: swActions,
								OnAction: func(kind input.AccessActionKind, _ input.AccessActionEvent) bool {
									if kind == input.AccessPress && !disabled {
										activateSwatch()
										return true
									}
									return false
								},
							})
						if !disabled {
							outer = outer.
								Focusable().
								Cursor(input.CursorPointer).
								Input(ui.Input{
									OnPointerHover: func(entered bool, _ *ui.InputEvent) {
										hovered.Set(entered)
									},
								}).
								OnFocus(func(_ bool) { focused.Set(true) }).
								OnBlur(func() { focused.Set(false) }).
								OnClick(func(*ui.InputEvent) { activateSwatch() }).
								OnKeyDown(func(ev *ui.InputEvent) {
									if ev.Key == input.KeyEnter || ev.Key == input.KeySpace {
										activateSwatch()
										ev.StopPropagation()
									}
								})
						}
						outer.Draw(func(cv *ui.Canvas, r geom.RectF) {
							if ring {
								in := float64(paletteRingOut - paletteRing/2)
								o := geom.RectF{X: r.X + in, Y: r.Y + in, W: r.W - 2*in, H: r.H - 2*in}
								rad := float32(o.W / 2)
								cv.Border(o, [4]float32{rad, rad, rad, rad}, paletteRing, ink)
							}
							d := geom.RectF{
								X: r.X + float64(paletteRingOut),
								Y: r.Y + float64(paletteRingOut),
								W: float64(paletteSwatch),
								H: float64(paletteSwatch),
							}
							rad := float32(d.W / 2)
							cv.FillRoundedRect(d, [4]float32{rad, rad, rad, rad}, fill)
							if checked {
								ck := geom.RectF{X: d.X + d.W/4, Y: d.Y + d.H/4, W: d.W / 2, H: d.H / 2}
								cv.StrokePath(menuCheckPath(ck), svg.StrokeStyle{
									Width: 1.5 * k,
									Cap:   svg.CapRound,
									Join:  svg.JoinRound,
								}, mark)
							}
						})
					})
				}
			})
		return
	}

	rowInk := semantic.Text.Default
	if st.Disabled {
		rowInk = semantic.Text.Muted
	} else if entry != nil && entry.danger {
		rowInk = semantic.Status.Danger.Foreground
	}

	h = h.AlignSelf(ui.AlignStretch).
		Radius(controls.PanelRadius-inset).
		PadXY(across, pad).
		Align(ui.AlignStart, ui.AlignCenter).
		Gap(8 * k).
		Shrink(0)
	if !st.Disabled && (st.Highlighted || st.Focused || st.SubmenuOpen) {
		h = h.Bg(wash)
	}
	h.Body(func() {
		if hasMarks {
			mark := ui.Box(c).Size(ui.Px(16*k), ui.Px(16*k)).Shrink(0)
			if it.Checked {
				radio := it.Kind == overlay.MenuRadio
				markCol := rowInk
				mark.Draw(func(cv *ui.Canvas, r geom.RectF) {
					if radio {
						d := r.W / 4
						rad := float32(d / 2)
						cv.FillRoundedRect(
							geom.RectF{X: r.X + r.W/2 - d/2, Y: r.Y + r.H/2 - d/2, W: d, H: d},
							[4]float32{rad, rad, rad, rad},
							markCol,
						)
						return
					}
					cv.StrokePath(menuCheckPath(r), svg.StrokeStyle{
						Width: 1.5 * k,
						Cap:   svg.CapRound,
						Join:  svg.JoinRound,
					}, markCol)
				})
			}
		}
		if hasIcons {
			iconSz := 16 * k
			var doc *svg.Doc
			if entry != nil && entry.icon != nil {
				doc = entry.icon.Name.SVG()
			}
			if doc == nil {
				ui.Box(c).Size(ui.Px(iconSz), ui.Px(iconSz)).Shrink(0)
			} else {
				col := rowInk
				if entry.icon.HasInk {
					col = entry.icon.Ink
				}
				img := Icon(c, doc, iconSz, col).Shrink(0)
				if entry.icon.HasInk && st.Disabled {
					img.Opacity(DisabledOpacity)
				}
			}
		}
		ui.Text(c, it.Label, ui.TextStyle{
			Family:     theme.UIFontFamily,
			Size:       size,
			LineHeight: line / max(size, 1),
		}).Fg(rowInk).NoWrap().MaxLines(1).Truncate(ui.TruncateEnd).Shrink(0)
		if it.Shortcut != "" || it.Kind == overlay.MenuSubmenu {
			minGap := 16 * k
			if it.Shortcut == "" {
				minGap = 0
			}
			ui.Box(c).W(ui.Flex(1)).MinW(ui.Px(minGap))
		}
		if it.Shortcut != "" {
			ui.Text(c, it.Shortcut, ui.TextStyle{
				Family:     theme.UIFontFamily,
				Size:       size,
				LineHeight: line / max(size, 1),
			}).Fg(semantic.Text.Muted).NoWrap().MaxLines(1).Shrink(0)
		}
		if it.Kind == overlay.MenuSubmenu {
			ui.Box(c).Size(ui.Px(16*k), ui.Px(16*k)).Shrink(0).Draw(func(cv *ui.Canvas, r geom.RectF) {
				cv.StrokePath(menuDisclosurePath(r, rtl), svg.StrokeStyle{
					Width: 1.5 * k,
					Cap:   svg.CapRound,
					Join:  svg.JoinRound,
				}, semantic.Text.Muted)
			})
		}
	})
}

func menuCheckPath(r geom.RectF) svg.Path {
	var pb svg.PathBuilder
	pb.MoveTo(float32(r.X+r.W*0.22), float32(r.Y+r.H*0.52))
	pb.LineTo(float32(r.X+r.W*0.42), float32(r.Y+r.H*0.71))
	pb.LineTo(float32(r.X+r.W*0.78), float32(r.Y+r.H*0.31))
	return svg.WrapPath(pb.Commands())
}

func menuDisclosurePath(r geom.RectF, rtl bool) svg.Path {
	cx, cy, d := float32(r.X+r.W/2), float32(r.Y+r.H/2), float32(r.W/8)
	s := float32(1)
	if rtl {
		s = -1
	}
	var pb svg.PathBuilder
	pb.MoveTo(cx-s*d, cy-2*d)
	pb.LineTo(cx+s*d, cy)
	pb.LineTo(cx-s*d, cy+2*d)
	return svg.WrapPath(pb.Commands())
}

func relativeLuminance(c ui.Color) float64 {
	r, g, b, _ := c.RGBA()
	ch := func(v float32) float64 {
		s := float64(max(0, min(1, v)))
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(r) + 0.7152*ch(g) + 0.0722*ch(b)
}
