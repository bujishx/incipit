package components

import (
	"bytes"
	"image/png"
	"math"
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/app/keymap"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/gfx/svg"
	"ekesti.dev/etch/kit/edit"
	"ekesti.dev/etch/kit/overlay"
	sysinput "ekesti.dev/etch/sys/input"
	sysmenu "ekesti.dev/etch/sys/menu"
	"ekesti.dev/etch/ui"
	"ekesti.dev/etch/ui/uitest"
)

func TestMenuSysMenuConversion(t *testing.T) {
	t.Parallel()
	var m Menu
	clicked := false
	m.Item("Open", func() { clicked = true }).ID("open").Shortcut(sysinput.ModSuper, sysinput.KeyO).Icon(IconPin.MenuIcon())
	m.Separator()
	m.Item("Flag", nil).Checked(true)
	m.Item("Mode", nil).Radio(true)
	m.Submenu("More", func(sub *Menu) {
		sub.Item("Inner", nil).Disabled(true).Icon(IconFolder.TintedMenuIcon(ui.Hex(0x3B82F6)))
	})
	m.Palette("Color", func(pal *Menu) {
		pal.Item("Red", nil).Swatch(ui.Hex(0xEF4444)).Radio(true)
	})

	sm := m.sysMenu(nil)
	items := sm.Items()
	if len(items) != 6 {
		t.Fatalf("sysMenu items len = %d, want 6", len(items))
	}
	if items[0].Label != "Open" || items[0].Accelerator != "Super+O" || items[0].Icon == nil {
		t.Fatalf("item 0 = %+v, want Open Super+O with Icon", items[0])
	}
	if items[0].Icon != nativeMenuIcon(IconPin.MenuIcon()) {
		t.Fatal("expected nativeMenuIcon to reuse cached template icon")
	}
	items[0].Click(items[0], nil)
	if !clicked {
		t.Fatal("expected item 0 Click to invoke onSelect")
	}
	if items[1].Type != sysmenu.MenuItemSeparator {
		t.Fatalf("item 1 type = %q, want separator", items[1].Type)
	}
	if items[2].Type != sysmenu.MenuItemCheckbox || !items[2].Checked {
		t.Fatalf("item 2 = %+v, want checked checkbox", items[2])
	}
	if items[3].Type != sysmenu.MenuItemRadio || !items[3].Checked {
		t.Fatalf("item 3 = %+v, want checked radio", items[3])
	}
	if items[4].Type != sysmenu.MenuItemSubmenu || len(items[4].Submenu) != 1 || !items[4].Submenu[0].Disabled || items[4].Submenu[0].Icon == nil {
		t.Fatalf("item 4 = %+v, want submenu with 1 disabled item and Icon", items[4])
	}
	if items[5].Type != sysmenu.MenuItemSubmenu || !items[5].Palette || len(items[5].Submenu) != 1 {
		t.Fatalf("item 5 = %+v, want MenuItemSubmenu + Palette=true with 1 swatch", items[5])
	}
	sw := items[5].Submenu[0]
	if sw.Swatch != "#ef4444" || sw.Type != sysmenu.MenuItemRadio || !sw.Checked {
		t.Fatalf("swatch 0 = %+v, want #ef4444 checked radio", sw)
	}
}

func TestMenuCallbacksBumpReactiveRevision(t *testing.T) {
	t.Parallel()
	rev := ui.NewState(uint64(0))
	var m Menu
	clicks := 0
	m.Item("Select", func() { clicks++ })

	items := m.overlayItems(rev)
	if len(items) != 1 || items[0].OnSelect == nil {
		t.Fatalf("overlayItems = %+v", items)
	}
	items[0].OnSelect()
	if clicks != 1 || rev.Peek() != 1 {
		t.Fatalf("after overlay OnSelect: clicks=%d rev=%d", clicks, rev.Peek())
	}

	sm := m.sysMenu(rev)
	sItems := sm.Items()
	if len(sItems) != 1 || sItems[0].Click == nil {
		t.Fatalf("sysItems = %+v", sItems)
	}
	sItems[0].Click(sItems[0], nil)
	if clicks != 2 || rev.Peek() != 2 {
		t.Fatalf("after sysMenu Click: clicks=%d rev=%d", clicks, rev.Peek())
	}
}

func TestOverlayItemsMarksAndIconsPerLevel(t *testing.T) {
	t.Parallel()
	var m Menu
	m.Item("Plain", nil)
	m.Item("Checked", nil).Checked(true)
	m.Item("WithIcon", nil).Icon(IconPin.MenuIcon())
	m.Separator()
	m.Submenu("More", func(sub *Menu) {
		sub.Item("SubPlain", nil).Checked(false).Radio(false)
		sub.Item("SubIcon", nil).Icon(IconFolder.MenuIcon())
	})

	items := m.overlayItems(nil)
	if len(items) != 5 {
		t.Fatalf("items len = %d, want 5", len(items))
	}
	for _, idx := range []int{0, 1, 2, 4} {
		d, ok := items[idx].Data.(overlayMenuItemData)
		if !ok {
			t.Fatalf("item %d Data type = %T, want overlayMenuItemData", idx, items[idx].Data)
		}
		if !d.hasMarks || !d.hasIcons {
			t.Fatalf("level 0 item %d metadata = %+v, want hasMarks=true hasIcons=true", idx, d)
		}
	}
	sub := items[4].Children
	if len(sub) != 2 {
		t.Fatalf("submenu len = %d, want 2", len(sub))
	}
	for i, it := range sub {
		d, ok := it.Data.(overlayMenuItemData)
		if !ok {
			t.Fatalf("submenu item %d Data type = %T, want overlayMenuItemData", i, it.Data)
		}
		if d.hasMarks || !d.hasIcons {
			t.Fatalf("submenu item %d metadata = %+v, want hasMarks=false hasIcons=true", i, d)
		}
	}
}

func TestIncipitFlyoutMenuPresentationAndSubmenuPad(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	settings.DrawnMenus = true
	semantic := settings.Semantic()

	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			Menus(c, semantic, true, func() {
				AttachMenu(c, semantic, "Actions", func(m *Menu) {
					m.Item("Open", nil)
					m.Submenu("More", func(sub *Menu) {
						sub.Item("Inside", nil)
					})
				}, func(c *ui.Ctx, _ bool) ui.Node {
					return ui.Box(c).Pos(20, 16).Size(ui.Px(80), ui.Px(28)).Body(func() {
						ui.Text(c, "Actions", ui.TextStyle{Size: 13})
					})
				})
			})
		})
	}, uitest.TestRootOpts{Width: 420, Height: 320, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatalf("NewTestView: %v", err)
	}
	defer tv.Close()
	host := tv.EnableFlyouts()
	tv.StepFrame(0)

	trig, ok := tv.FindByText("Actions")
	if !ok {
		t.Fatal("trigger Actions not found")
	}
	tv.Click(trig)

	if len(host.Opened) != 1 {
		t.Fatalf("opened flyouts = %d, want 1", len(host.Opened))
	}
	root := host.Opened[0]
	wantRadius := theme.DefaultControls.PanelRadius
	if !root.Spec.Material || root.Spec.Radius != wantRadius || !root.Spec.FadeIn {
		t.Fatalf("root flyout spec = %+v, want Material=true Radius=%v FadeIn=true", root.Spec, wantRadius)
	}

	// Verify minimum panel width (180*k) inside the flyout view.
	rootTree := root.AccessTree()
	var menuBounds, moreBounds geom.RectF
	if rootTree != nil {
		for _, n := range rootTree.Nodes {
			if n.Role == sysinput.RoleMenu {
				menuBounds = geom.RectF{X: float64(n.Bounds.X), Y: float64(n.Bounds.Y), W: float64(n.Bounds.W), H: float64(n.Bounds.H)}
			}
			if n.Role == sysinput.RoleMenuItem && n.Label == "More" {
				moreBounds = geom.RectF{X: float64(n.Bounds.X), Y: float64(n.Bounds.Y), W: float64(n.Bounds.W), H: float64(n.Bounds.H)}
			}
		}
	}
	if menuBounds.W < 180 {
		t.Fatalf("flyout menu width = %v, want >= 180", menuBounds.W)
	}
	if moreBounds.W <= 0 || moreBounds.H <= 0 {
		t.Fatalf("More submenu row bounds = %+v, want non-empty", moreBounds)
	}

	// Hover the "More" submenu item inside the root flyout to open child flyout.
	root.DispatchEvent(uitest.Event{
		Kind: uitest.PointerMove,
		X:    moreBounds.X + moreBounds.W/2,
		Y:    moreBounds.Y + moreBounds.H/2,
	})
	root.StepFrame()

	if len(host.Opened) != 2 {
		t.Fatalf("opened flyouts after submenu hover = %d, want 2", len(host.Opened))
	}
	sub := host.Opened[1]
	if sub.Parent != root {
		t.Fatal("expected submenu flyout Parent to be root flyout")
	}
	if !sub.Spec.Material || sub.Spec.Radius != wantRadius || !sub.Spec.FadeIn {
		t.Fatalf("submenu flyout spec = %+v, want Material=true Radius=%v FadeIn=true", sub.Spec, wantRadius)
	}
	wantPad := float64(theme.Space04.DIPs(theme.DefaultUIFontSize) + 1 + Rim)
	if math.Abs(sub.Spec.Anchor.Y-(moreBounds.Y-wantPad)) > 0.01 ||
		math.Abs(sub.Spec.Anchor.H-(moreBounds.H+2*wantPad)) > 0.01 {
		t.Fatalf("submenu Anchor = %+v, want Y=%v H=%v (row=%+v pad=%v)",
			sub.Spec.Anchor, moreBounds.Y-wantPad, moreBounds.H+2*wantPad, moreBounds, wantPad)
	}
}

func TestIncipitContextMenuAndMenuButtonFlyout(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	settings.DrawnMenus = true
	semantic := settings.Semantic()

	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			Menus(c, semantic, true, func() {
				ui.Col(c).Size(ui.Fill, ui.Fill).Body(func() {
					AttachContextMenu(c, semantic, "Target", func(m *Menu) {
						m.Item("Copy", nil)
					}, func(c *ui.Ctx, h ui.Node) {
						h.Size(ui.Px(120), ui.Px(40)).Body(func() {
							ui.Text(c, "RightClickTarget", ui.TextStyle{Size: 13})
						})
					})
					MenuButton{
						Key:   "mb",
						Label: "More",
						Icon:  IconSettings.SVG(),
						Build: func(m *Menu) {
							m.Item("Prefs", nil)
						},
					}.View(c, semantic)
				})
			})
		})
	}, uitest.TestRootOpts{Width: 420, Height: 320, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatalf("NewTestView: %v", err)
	}
	defer tv.Close()
	host := tv.EnableFlyouts()
	tv.StepFrame(0)

	target, ok := tv.FindByText("RightClickTarget")
	if !ok {
		t.Fatal("RightClickTarget not found")
	}
	tv.RightClick(target)
	if len(host.Opened) != 1 {
		t.Fatalf("context menu flyouts = %d, want 1", len(host.Opened))
	}
	ctxFl := host.Opened[0]
	wantRadius := theme.DefaultControls.PanelRadius
	if !ctxFl.Spec.Material || ctxFl.Spec.Radius != wantRadius || !ctxFl.Spec.FadeIn {
		t.Fatalf("context flyout spec = %+v, want Material=true Radius=%v FadeIn=true", ctxFl.Spec, wantRadius)
	}
	ctxFl.Close()

	btn, ok := tv.FindByRole(sysinput.RoleButton, "More")
	if !ok {
		t.Fatal("MenuButton not found")
	}
	tv.Click(btn)
	if len(host.Opened) != 2 {
		t.Fatalf("MenuButton flyouts = %d, want 2", len(host.Opened))
	}
	mbFl := host.Opened[1]
	if !mbFl.Spec.Material || mbFl.Spec.Radius != wantRadius || !mbFl.Spec.FadeIn {
		t.Fatalf("MenuButton flyout spec = %+v, want Material=true Radius=%v FadeIn=true", mbFl.Spec, wantRadius)
	}
}

func TestIncipitMenuContainerMaterialAndShadowModes(t *testing.T) {
	t.Parallel()
	semantic := theme.DefaultSettings().Semantic()
	scale := theme.DefaultUIFontSize

	renderSample := func(backdrop ui.Color, st overlay.OverlayState) (insideR, belowR uint8) {
		tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
			ui.Box(c).Size(ui.Fill, ui.Fill).Bg(backdrop).Body(func() {
				h := ui.Col(c).Pos(20, 10).Size(ui.Px(180), ui.Px(80))
				renderIncipitMenuContainer(c, h, st, semantic, scale)
				h.Body(func() {
					ui.Box(c).Size(ui.Px(100), ui.Px(20))
				})
			})
		}, uitest.TestRootOpts{Width: 220, Height: 140, Scale: 1, Backend: "software"})
		if err != nil {
			t.Fatalf("NewTestView: %v", err)
		}
		defer tv.Close()
		tv.StepFrame(0)
		img := tv.Screenshot()
		return img.NRGBAAt(60, 40).R, img.NRGBAAt(60, 96).R
	}

	flyoutState := overlay.OverlayState{
		Open:        true,
		InFlyout:    true,
		HasMaterial: true,
		Progress:    ui.Channel{}, // zero in flyout mode — container must still be visible!
	}
	matBlackR, _ := renderSample(ui.Hex(0x000000), flyoutState)
	matWhiteR, shadowFlyoutR := renderSample(ui.Hex(0xFFFFFF), flyoutState)
	diff := int(matWhiteR) - int(matBlackR)
	// 15% material bleed-through over 0 vs 255 => ~38.
	if diff < 34 || diff > 42 {
		t.Fatalf("flyout HasMaterial bleed-through diff = %d (white=%d, black=%d), want ~38", diff, matWhiteR, matBlackR)
	}
	if shadowFlyoutR != 255 {
		t.Fatalf("flyout mode below-panel R = %d, want 255 (no inner drop shadow)", shadowFlyoutR)
	}

	fallbackState := overlay.OverlayState{
		Open:        true,
		InFlyout:    false,
		HasMaterial: false,
		Progress:    ui.Channel{}.Add(nil, 1),
	}
	opBlackR, _ := renderSample(ui.Hex(0x000000), fallbackState)
	opWhiteR, shadowFallbackR := renderSample(ui.Hex(0xFFFFFF), fallbackState)
	if opWhiteR != opBlackR {
		t.Fatalf("opaque fallback panel differed over white/black: white=%d black=%d", opWhiteR, opBlackR)
	}
	if shadowFallbackR >= 255 {
		t.Fatalf("in-window fallback below-panel R = %d, want < 255 (inner drop shadow)", shadowFallbackR)
	}
}

func TestIncipitMenuColumnAlignmentAndPalette(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	settings.DrawnMenus = true
	semantic := settings.Semantic()
	pickedSwatch := ""

	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			Menus(c, semantic, true, func() {
				AttachMenu(c, semantic, "Menu", func(m *Menu) {
					m.Item("CheckedItem", nil).Checked(true)
					m.Item("IconItem", nil).Icon(IconPin.MenuIcon())
					m.Item("PlainItem", nil)
					m.Item("DangerDisabled", nil).Icon(IconTrash.TintedMenuIcon(ui.Hex(0xEF4444))).Danger().Disabled(true)
					m.Separator()
					m.Palette("Color", func(pal *Menu) {
						pal.Item("DarkSwatch", nil).Swatch(ui.Hex(0x1E293B)).Radio(true)
						pal.Item("LightSwatch", func() { pickedSwatch = "light" }).Swatch(ui.Hex(0xF8FAFC)).Radio(false)
					}).Icon(IconPalette.MenuIcon())
					m.Submenu("Sub", func(sub *Menu) {
						sub.Item("SubChild", nil)
					}).Shortcut(sysinput.ModSuper, sysinput.KeyD)
				}, func(c *ui.Ctx, _ bool) ui.Node {
					return ui.Box(c).Pos(16, 12).Size(ui.Px(80), ui.Px(28)).Body(func() {
						ui.Text(c, "Menu", ui.TextStyle{Size: 13})
					})
				})
			})
		})
	}, uitest.TestRootOpts{Width: 460, Height: 420, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatalf("NewTestView: %v", err)
	}
	defer tv.Close()
	tv.StepFrame(0)

	trig, ok := tv.FindByText("Menu")
	if !ok {
		t.Fatal("trigger Menu not found")
	}
	tv.Click(trig)
	tv.Settle()

	menuNode, ok := tv.FindByRole(sysinput.RoleMenu, "Menu")
	if !ok {
		t.Fatal("RoleMenu not found")
	}
	if menuNode.Bounds.W < 180 {
		t.Fatalf("menu panel width = %v, want >= 180", menuNode.Bounds.W)
	}

	// All item label text nodes (Text!="") must share the exact same X
	// when marks + icons columns are present.
	textX := map[string]float64{}
	for _, n := range tv.Root().Dev().TreeSnapshot() {
		if n.Text != "" {
			textX[n.Text] = n.Bounds.X
		}
	}
	for _, lbl := range []string{"CheckedItem", "IconItem", "PlainItem", "DangerDisabled"} {
		if _, ok := textX[lbl]; !ok {
			t.Fatalf("missing text node %q in TreeSnapshot (%+v)", lbl, textX)
		}
	}
	if textX["CheckedItem"] != textX["IconItem"] || textX["IconItem"] != textX["PlainItem"] || textX["PlainItem"] != textX["DangerDisabled"] {
		t.Fatalf("label X alignment mismatch: checked=%v icon=%v plain=%v danger=%v",
			textX["CheckedItem"], textX["IconItem"], textX["PlainItem"], textX["DangerDisabled"])
	}
	// menuX + Rim(1) + inset(5) + across(8) + mark(16) + gap(8) + icon(16) + gap(8) = menuX + 62.
	wantLabelX := menuNode.Bounds.X + 62
	if math.Abs(textX["IconItem"]-wantLabelX) > 0.5 {
		t.Fatalf("label X = %v, want %v (menuX=%v)", textX["IconItem"], wantLabelX, menuNode.Bounds.X)
	}

	// Palette first swatch disc (Bounds.X + paletteRingOut = Bounds.X + 2.5) must align
	// directly with the icon column: labelX - gap(8) - icon(16) = menuX + 38.
	if _, ok := tv.FindByRole(sysinput.RoleMenuItemRadio, "DarkSwatch"); ok {
		t.Fatalf("unexpected RoleMenuItemRadio for swatch")
	}
	radios := tv.FindAllByRole(sysinput.RoleRadio)
	if len(radios) != 2 {
		t.Fatalf("swatch radios = %d, want 2", len(radios))
	}
	darkSw, lightSw := radios[0], radios[1]
	if !darkSw.IsChecked() || lightSw.IsChecked() {
		t.Fatalf("swatch checked states = (%v, %v), want (true, false)", darkSw.IsChecked(), lightSw.IsChecked())
	}
	wantIconX := textX["IconItem"] - 24
	gotSwatchDiscX := darkSw.Bounds.X + 2.5
	if math.Abs(gotSwatchDiscX-wantIconX) > 0.5 {
		t.Fatalf("palette first swatch disc X = %v, want %v (aligned under icon column)", gotSwatchDiscX, wantIconX)
	}
	// Second swatch disc is paletteGap (9px) after first disc: 16 + 9 = 25px center-to-center.
	if math.Abs((lightSw.Bounds.X-darkSw.Bounds.X)-25) > 0.5 {
		t.Fatalf("swatch center spacing = %v, want 25 (16+9)", lightSw.Bounds.X-darkSw.Bounds.X)
	}

	// Clicking the light swatch invokes its callback and closes the menu.
	tv.Click(lightSw)
	tv.Settle()
	if pickedSwatch != "light" {
		t.Fatalf("pickedSwatch = %q, want light", pickedSwatch)
	}
	if _, stillOpen := tv.FindByRole(sysinput.RoleMenu, "Menu"); stillOpen {
		t.Fatal("expected menu to close after clicking palette swatch")
	}
}

func TestRelativeLuminanceThresholds(t *testing.T) {
	t.Parallel()
	if lum := relativeLuminance(ui.RGBA(0, 0, 0, 1)); lum != 0 {
		t.Fatalf("black luminance = %v, want 0", lum)
	}
	if lum := relativeLuminance(ui.RGBA(1, 1, 1, 1)); math.Abs(lum-1) > 1e-6 {
		t.Fatalf("white luminance = %v, want 1", lum)
	}
	dark := ui.Hex(0x1E293B)
	if lum := relativeLuminance(dark); lum >= 0.4 {
		t.Fatalf("dark swatch luminance = %v, want < 0.4", lum)
	}
	// Disabled dark swatch (alpha 0.4) must keep the same unpremultiplied luminance (< 0.4).
	if lum := relativeLuminance(dark.WithAlpha(0.4)); lum >= 0.4 {
		t.Fatalf("disabled dark swatch luminance = %v, want < 0.4", lum)
	}
	light := ui.Hex(0xF8FAFC)
	if lum := relativeLuminance(light); lum < 0.4 {
		t.Fatalf("light swatch luminance = %v, want >= 0.4", lum)
	}
}

func TestColorHexCSSUnpremultipliesAlpha(t *testing.T) {
	t.Parallel()
	if got := colorHexCSS(ui.RGBA(1, 0.5, 0, 0.5)); got != "#ff800080" {
		t.Fatalf("colorHexCSS(RGBA(1, 0.5, 0, 0.5)) = %q, want #ff800080", got)
	}
	if got := colorHexCSS(ui.Hex(0x3B82F6)); got != "#3b82f6" {
		t.Fatalf("colorHexCSS(Hex(0x3B82F6)) = %q, want #3b82f6", got)
	}
}

func TestIncipitMenuPaletteArrowNavigation(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	settings.DrawnMenus = true
	semantic := settings.Semantic()
	picked := ""

	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			Menus(c, semantic, true, func() {
				AttachMenu(c, semantic, "Menu", func(m *Menu) {
					m.Item("Top", nil)
					m.Palette("Color", func(pal *Menu) {
						pal.Item("First", func() { picked = "first" }).Swatch(ui.Hex(0xEF4444)).Radio(true)
						pal.Item("Second", func() { picked = "second" }).Swatch(ui.Hex(0x3B82F6)).Radio(false)
					})
				}, func(c *ui.Ctx, _ bool) ui.Node {
					return ui.Box(c).Pos(16, 12).Size(ui.Px(80), ui.Px(28)).Body(func() {
						ui.Text(c, "Menu", ui.TextStyle{Size: 13})
					})
				})
			})
		})
	}, uitest.TestRootOpts{Width: 400, Height: 300, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatalf("NewTestView: %v", err)
	}
	defer tv.Close()
	tv.StepFrame(0)

	tv.Click(tv.MustFindByText(t, "Menu"))
	tv.Settle()

	tv.Hover(tv.MustFindByRole(t, sysinput.RoleMenuItem, "Color"))
	tv.StepFrame(16 * time.Millisecond)
	tv.PressKey(sysinput.KeyRight)
	tv.PressKey(sysinput.KeyEnter)
	tv.Settle()

	if picked != "second" {
		t.Fatalf("picked after Down, Down, Right, Enter = %q, want second", picked)
	}
}

func TestIncipitMenuNearBoundaryFullWidthAndNoShortcutOverlap(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	settings.DrawnMenus = true
	semantic := settings.Semantic()

	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			Menus(c, semantic, true, func() {
				AttachContextMenu(c, semantic, "Sheet", func(m *Menu) {
					MenuItem(m.Item("Open", nil), IconPin)
					MenuItem(m.Item("Open Aside", nil), IconSettings)
					MenuItem(m.Item("Show in Group", nil), IconFolder)
					MenuItem(m.Item("Duplicate", nil).Shortcut(sysinput.ModSuper, sysinput.KeyD), IconPin)
					MenuItem(m.Item("Export...", nil).Shortcut(sysinput.ModSuper|sysinput.ModShift, sysinput.KeyE), IconExport)
					MenuItem(m.Item("Move to Trash with 8 Sheets", nil).Danger().Shortcut(sysinput.ModSuper, sysinput.KeyBackspace), IconTrash)
				}, func(c *ui.Ctx, h ui.Node) {
					h.Size(ui.Fill, ui.Fill)
				})
			})
		})
	}, uitest.TestRootOpts{Width: 480, Height: 320, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatalf("NewTestView: %v", err)
	}
	defer tv.Close()
	tv.StepFrame(0)

	// Right-click very close to the bottom-right edge (in-window Portal fallback, as in --live).
	tv.RightClickAt(450, 290)
	tv.StepFrame(0)

	menuNode, ok := tv.FindByRole(sysinput.RoleMenu, "Sheet")
	if !ok {
		t.Fatal("expected context menu to open")
	}
	if menuNode.Bounds.W <= 200 {
		t.Fatalf("menu width = %v, want > 200 to fit full labels + shortcuts without collapsing to 180", menuNode.Bounds.W)
	}
	if menuNode.Bounds.X+menuNode.Bounds.W > 480 {
		t.Fatalf("menu overflows right edge: %+v", menuNode.Bounds)
	}
	if menuNode.Bounds.Y+menuNode.Bounds.H > 320 {
		t.Fatalf("menu overflows bottom edge: %+v", menuNode.Bounds)
	}

	// Verify every label and shortcut has positive width and never overlaps.
	snap := tv.Root().Dev().TreeSnapshot()
	byText := map[string]geom.RectF{}
	for _, n := range snap {
		if n.Kind == "Text" && n.Label != "" {
			byText[n.Label] = n.Bounds
		}
	}
	for _, lbl := range []string{"Open Aside", "Show in Group", "Duplicate", "Export...", "Move to Trash with 8 Sheets"} {
		r, ok := byText[lbl]
		if !ok || r.W < 40 {
			t.Fatalf("label %q bounds = %+v (found=%v), want full uncrushed width", lbl, r, ok)
		}
	}
	spellShortcut := func(mods sysinput.Modifiers, key sysinput.Key) string {
		name, ok := key.Name()
		if !ok || name == "" {
			t.Fatalf("shortcut key %v has no name", key)
		}
		nm := keymap.NormalizeModifiers(mods, keymap.PlatformCurrent)
		got := keymap.Spell(keymap.NewChord(name, nm), keymap.PlatformCurrent)
		if got == "" {
			t.Fatalf("shortcut (%v, %v) formatted empty", mods, key)
		}
		return got
	}
	for _, pair := range []struct {
		label string
		mods  sysinput.Modifiers
		key   sysinput.Key
	}{
		{"Duplicate", sysinput.ModSuper, sysinput.KeyD},
		{"Export...", sysinput.ModSuper | sysinput.ModShift, sysinput.KeyE},
		{"Move to Trash with 8 Sheets", sysinput.ModSuper, sysinput.KeyBackspace},
	} {
		shortcut := spellShortcut(pair.mods, pair.key)
		lr, lok := byText[pair.label]
		sr, sok := byText[shortcut]
		if !lok || !sok {
			t.Fatalf("missing pair (%q, %q): label=%v shortcut=%v", pair.label, shortcut, lok, sok)
		}
		if lr.X+lr.W > sr.X-12 {
			t.Fatalf("label %q (%+v) overlaps/crowds shortcut %q (%+v)", pair.label, lr, shortcut, sr)
		}
	}
}

func TestMenuEntryStructuredAcceleratorsAndChords(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		in   string
		want string
	}{
		{"Ctrl+X", "Ctrl+X"},
		{"CmdOrCtrl+S", "CmdOrCtrl+S"},
	} {
		var m Menu
		m.Item("Test", nil).Accelerator(tc.in)
		sm := m.sysMenu(nil)
		got := sm.Items()[0].Accelerator
		if got != tc.want {
			t.Errorf("Accelerator(%q) -> nativeAccel=%q, want %q", tc.in, got, tc.want)
		}
		ov := m.overlayItems(nil)
		if ov[0].Shortcut != tc.in {
			t.Errorf("Accelerator(%q) -> overlay Shortcut=%q, want %q", tc.in, ov[0].Shortcut, tc.in)
		}
	}

	var chordMenu Menu
	chordMenu.Item("Bold", nil).Chord(keymap.NewChord("b", keymap.ModifiersPrimary))
	chordItems := chordMenu.sysMenu(nil).Items()
	if chordItems[0].Accelerator != "CmdOrCtrl+b" {
		t.Fatalf("Chord native Accelerator = %q, want CmdOrCtrl+b", chordItems[0].Accelerator)
	}
	if ov := chordMenu.overlayItems(nil); ov[0].Shortcut == "" {
		t.Fatal("Chord overlay Shortcut is empty")
	}

	var editMenu Menu
	editMenu.EditItems(func(string) bool { return true }, func(string) {})
	for _, it := range editMenu.sysMenu(nil).Items() {
		if it.Accelerator == "" {
			t.Fatalf("EditItems entry %q lost native Accelerator", it.Label)
		}
	}
}

func TestMenuIconFromSVGEvenOddAndClip(t *testing.T) {
	t.Parallel()
	// Outer 32x32 square with 16x16 inner hole using fill-rule="evenodd", clipped to left half (x<24).
	raw := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32" width="32" height="32">
		<defs>
			<clipPath id="left"><rect x="0" y="0" width="24" height="32"/></clipPath>
		</defs>
		<g clip-path="url(#left)">
			<path fill="#000000" fill-rule="evenodd" d="M2 2 H30 V30 H2 Z M10 10 H22 V22 H10 Z"/>
		</g>
	</svg>`)
	doc, err := svg.Parse(raw)
	if err != nil {
		t.Fatalf("svg.Parse: %v", err)
	}
	pngBytes, err := menuIconPNG(doc, ui.Hex(0x000000), true)
	if err != nil {
		t.Fatalf("menuIconPNG: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("png.Decode: %v", err)
	}
	// Ring pixel inside clip (6, 16) must be opaque.
	_, _, _, aRing := img.At(6, 16).RGBA()
	if aRing < 0x8000 {
		t.Fatalf("even-odd ring pixel (6,16) alpha = %d, want opaque", aRing)
	}
	// Hole center (16, 16) must be transparent under fill-rule="evenodd".
	_, _, _, aHole := img.At(16, 16).RGBA()
	if aHole != 0 {
		t.Fatalf("even-odd hole center (16,16) alpha = %d, want 0", aHole)
	}
	// Pixel outside clip (27, 16) must be transparent.
	_, _, _, aClipped := img.At(27, 16).RGBA()
	if aClipped != 0 {
		t.Fatalf("clipped-out pixel (27,16) alpha = %d, want 0", aClipped)
	}
}

func TestMenuIconPNGTintedColor(t *testing.T) {
	tint := ui.Hex(0xE07A5F) // coral/rose tint (high R, mid G, low-mid B)
	hardcoded, err := svg.Parse([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="black" stroke-width="2"><path d="M4 12h16"/></svg>`))
	if err != nil {
		t.Fatalf("svg.Parse: %v", err)
	}
	for _, tc := range []struct {
		name string
		doc  *svg.Doc
	}{
		{"group_folder", IconFolder.SVG()},
		{"group_book", IconName("book").SVG()},
		{"hardcoded_stroke_black", hardcoded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pngBytes, err := menuIconPNG(tc.doc, tint, false)
			if err != nil {
				t.Fatalf("menuIconPNG: %v", err)
			}
			img, err := png.Decode(bytes.NewReader(pngBytes))
			if err != nil {
				t.Fatalf("png.Decode: %v", err)
			}
			b := img.Bounds()
			opaqueCount := 0
			for y := b.Min.Y; y < b.Max.Y; y++ {
				for x := b.Min.X; x < b.Max.X; x++ {
					r, g, bl, a := img.At(x, y).RGBA()
					if a < 0x8000 {
						continue
					}
					opaqueCount++
					// Unpremultiply to 8-bit sRGB channels.
					r8 := uint8((r * 255) / a)
					g8 := uint8((g * 255) / a)
					b8 := uint8((bl * 255) / a)
					if r8 < 0xD0 || g8 < 0x6A || b8 < 0x50 {
						t.Fatalf("pixel (%d,%d) got RGB(%d,%d,%d), want tint near (224,122,95)", x, y, r8, g8, b8)
					}
				}
			}
			if opaqueCount == 0 {
				t.Fatal("rendered tinted menu icon had zero opaque pixels")
			}
		})
	}
}

func TestAllIconsUseCurrentColor(t *testing.T) {
	want := [4]float32{0.2, 0.6, 0.8, 1}
	seen := make(map[IconName]bool, len(AllIcons)+len(GroupIcons))
	for _, name := range append(AllIcons[:], GroupIcons[:]...) {
		if seen[name] {
			continue
		}
		seen[name] = true
		doc := name.SVG()
		if doc == nil {
			t.Fatalf("icon %q returned nil *svg.Doc", name)
		}
		drawn := 0
		doc.Emit(geom.RectF{W: 24, H: 24}, svg.DrawOptions{CurrentColor: want}, func(op *svg.Op) {
			if op.Kind != svg.OpFillPath && op.Kind != svg.OpStrokePath {
				return
			}
			drawn++
			if op.Paint.Color != want {
				t.Errorf("icon %q emitted color %v, want CurrentColor %v (hardcoded stroke/fill?)", name, op.Paint.Color, want)
			}
		})
		if drawn == 0 {
			t.Errorf("icon %q emitted 0 draw ops", name)
		}
	}
}

func TestNativeMenuIconCacheBounded(t *testing.T) {
	for i := 0; i < maxNativeMenuIcons+64; i++ {
		col := ui.RGBA(float32(i%255)/255, float32((i/255)%255)/255, 0.5, 1)
		ic := nativeMenuIcon(IconPin.TintedMenuIcon(col))
		if ic == nil {
			t.Fatalf("nativeMenuIcon returned nil at i=%d", i)
		}
	}
	nativeMenuIconsMu.Lock()
	n := len(nativeMenuIcons)
	nativeMenuIconsMu.Unlock()
	if n > maxNativeMenuIcons {
		t.Fatalf("nativeMenuIcons len = %d, exceeds bound %d", n, maxNativeMenuIcons)
	}
}

func TestMenuButtonLazyBuildAndSystemMenus(t *testing.T) {
	prevPopup := popupNativeMenu
	nativeOpened := 0
	var nativeLabels []string
	popupNativeMenu = func(_ *ui.Ctx, m *sysmenu.Menu, _, _ float64) bool {
		nativeOpened++
		for _, it := range m.Items() {
			nativeLabels = append(nativeLabels, it.Label)
		}
		return true
	}
	defer func() { popupNativeMenu = prevPopup }()

	settings := theme.DefaultSettings()
	semantic := settings.Semantic()
	tick := ui.NewState(0)
	buildCount := 0

	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		_ = tick.Get(c)
		theme.Provide(c, settings, semantic, func() {
			// Explicitly provide SystemMenus presentation.
			ui.Provide(c, menuStyleKey, menuStyleConfig{presentation: SystemMenus, semantic: semantic, scale: UIFontSize(c)}, func() {
				MenuButton{
					Key:   "lazy-mb",
					Label: "Options",
					Icon:  IconSettings.SVG(),
					Build: func(m *Menu) {
						buildCount++
						m.Item("Export", nil)
					},
				}.View(c, semantic)
			})
		})
	}, uitest.TestRootOpts{Width: 300, Height: 200, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatalf("NewTestView: %v", err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)
	tick.Set(1)
	tv.StepFrame(16 * time.Millisecond)
	tick.Set(2)
	tv.StepFrame(16 * time.Millisecond)
	if buildCount != 0 {
		t.Fatalf("MenuButton.Build called %d times while closed, want 0", buildCount)
	}

	btn := tv.MustFindByRole(t, sysinput.RoleButton, "Options")
	tv.Click(btn)
	tv.StepFrame(16 * time.Millisecond)
	if nativeOpened != 1 {
		t.Fatalf("native popup count = %d, want 1 under SystemMenus", nativeOpened)
	}
	if buildCount != 1 {
		t.Fatalf("MenuButton.Build called %d times on open, want 1", buildCount)
	}
	if len(nativeLabels) != 1 || nativeLabels[0] != "Export" {
		t.Fatalf("nativeLabels = %v, want [Export]", nativeLabels)
	}
	if _, ok := tv.FindByRole(sysinput.RoleMenu, "Options"); ok {
		t.Fatal("overlay flyout menu opened despite native popup succeeding")
	}
}

func TestEditItemsLocalizedAcrossLocales(t *testing.T) {
	cases := []struct {
		locale string
		want   []string
	}{
		{"en", []string{"Cut", "Copy", "Paste", "Select All"}},
		{"zh-Hans", []string{"剪切", "复制", "粘贴", "全选"}},
		{"zh-Hant", []string{"剪下", "複製", "貼上", "全選"}},
		{"ja", []string{"カット", "コピー", "ペースト", "すべてを選択"}},
	}
	for _, tc := range cases {
		t.Run(tc.locale, func(t *testing.T) {
			t.Setenv("ETCH_LOCALE", tc.locale)
			var m Menu
			m.EditItems(func(string) bool { return true }, func(string) {})
			items := m.overlayItems(nil)
			if len(items) != len(tc.want) {
				t.Fatalf("len = %d, want %d", len(items), len(tc.want))
			}
			for i, want := range tc.want {
				if items[i].Label != want {
					t.Errorf("item %d label = %q, want %q", i, items[i].Label, want)
				}
			}
		})
	}
}

func TestEditContextMenuLocalizedThemedFlyout(t *testing.T) {
	t.Setenv("ETCH_LOCALE", "ja")
	settings := theme.DefaultSettings()
	settings.Appearance = theme.Starfield
	settings.DrawnMenus = true
	semantic := settings.Semantic()
	val := ui.NewState("Hello")

	// 1. OS flyout mode: localized labels + Incipit flyout spec.
	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			Menus(c, semantic, true, func() {
				ui.Col(c).Size(ui.Fill, ui.Fill).PadAll(12).Body(func() {
					edit.TextInput(c, val, edit.TextInputOpts{
						Label:             "Filter",
						ReadClipboard:     func() string { return "clip" },
						WriteClipboard:    func(string) {},
						RenderContextMenu: RenderEditContextMenu(semantic),
					}).Size(ui.Px(200), ui.Px(32))
				})
			})
		})
	}, uitest.TestRootOpts{Width: 400, Height: 240, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatalf("NewTestView: %v", err)
	}
	defer tv.Close()
	host := tv.EnableFlyouts()
	tv.StepFrame(0)

	field := tv.MustFindByRole(t, sysinput.RoleTextField, "Filter")
	tv.RightClick(field)
	tv.StepFrame(0)

	if len(host.Opened) != 1 {
		t.Fatalf("edit context menu flyouts = %d, want 1", len(host.Opened))
	}
	fl := host.Opened[0]
	wantRadius := theme.DefaultControls.PanelRadius
	if !fl.Spec.Material || fl.Spec.Radius != wantRadius || !fl.Spec.FadeIn {
		t.Fatalf("edit flyout spec = %+v, want Material=true Radius=%v FadeIn=true", fl.Spec, wantRadius)
	}
	fl.StepFrame()
	tree := fl.AccessTree()
	if tree == nil {
		t.Fatal("flyout AccessTree is nil")
	}
	found := map[string]bool{}
	for _, n := range tree.Nodes {
		if n.Role == sysinput.RoleMenuItem && n.Label != "" {
			found[n.Label] = true
		}
	}
	for _, want := range []string{"カット", "コピー", "ペースト", "すべてを選択"} {
		if !found[want] {
			t.Fatalf("localized edit menu missing %q; items=%v", want, found)
		}
	}
	fl.Close()

	// 2. In-window fallback with dark app theme while OS env is light: verify dark surface color.
	tv2, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			Menus(c, semantic, true, func() {
				ui.Col(c).Size(ui.Fill, ui.Fill).PadAll(12).Body(func() {
					edit.TextInput(c, val, edit.TextInputOpts{
						Label:             "FilterDark",
						ReadClipboard:     func() string { return "clip" },
						WriteClipboard:    func(string) {},
						RenderContextMenu: RenderEditContextMenu(semantic),
					}).Size(ui.Px(200), ui.Px(32))
				})
			})
		})
	}, uitest.TestRootOpts{Width: 400, Height: 240, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatalf("NewTestView: %v", err)
	}
	defer tv2.Close()
	tv2.SetDark(false)
	tv2.StepFrame(0)

	field2 := tv2.MustFindByRole(t, sysinput.RoleTextField, "FilterDark")
	tv2.RightClick(field2)
	tv2.StepFrame(0)
	menuNode, ok := tv2.FindByRole(sysinput.RoleMenu, "編集")
	if !ok {
		t.Fatal("localized edit menu (編集) did not open")
	}
	img := tv2.Screenshot()
	cx := int(menuNode.Bounds.X + menuNode.Bounds.W/2)
	cy := int(menuNode.Bounds.Y + menuNode.Bounds.H/2)
	px := img.NRGBAAt(cx, cy)
	if px.R > 120 || px.G > 120 || px.B > 120 {
		t.Fatalf("dark app theme edit menu pixel at (%d,%d) = %+v, want dark surface despite light OS env", cx, cy, px)
	}
}

func TestEditContextMenuSystemMenusUsesNativePopup(t *testing.T) {
	t.Setenv("ETCH_LOCALE", "zh-Hans")
	prevPopup := popupNativeMenu
	nativeCalls := 0
	nativeReturn := true
	var gotLabels []string
	popupNativeMenu = func(_ *ui.Ctx, m *sysmenu.Menu, _, _ float64) bool {
		nativeCalls++
		gotLabels = gotLabels[:0]
		for _, it := range m.Items() {
			gotLabels = append(gotLabels, it.Label)
		}
		return nativeReturn
	}
	defer func() { popupNativeMenu = prevPopup }()

	settings := theme.DefaultSettings()
	semantic := settings.Semantic()
	val := ui.NewState("Note")
	tick := ui.NewState(0)

	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		_ = tick.Get(c)
		theme.Provide(c, settings, semantic, func() {
			ui.Provide(c, menuStyleKey, menuStyleConfig{presentation: SystemMenus, semantic: semantic, scale: UIFontSize(c)}, func() {
				edit.TextInput(c, val, edit.TextInputOpts{
					Label:             "Filter",
					ReadClipboard:     func() string { return "clip" },
					WriteClipboard:    func(string) {},
					RenderContextMenu: RenderEditContextMenu(semantic),
				}).Size(ui.Px(200), ui.Px(32))
			})
		})
	}, uitest.TestRootOpts{Width: 320, Height: 180, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatalf("NewTestView: %v", err)
	}
	defer tv.Close()
	host := tv.EnableFlyouts()
	tv.StepFrame(0)

	field := tv.MustFindByRole(t, sysinput.RoleTextField, "Filter")
	tv.RightClick(field)
	tv.StepFrame(0)
	tick.Set(1)
	tv.StepFrame(0)

	if nativeCalls != 1 {
		t.Fatalf("native popup calls = %d, want 1", nativeCalls)
	}
	if len(host.Opened) != 0 {
		t.Fatalf("flyouts opened under SystemMenus = %d, want 0", len(host.Opened))
	}
	want := []string{"剪切", "复制", "粘贴", "全选"}
	if len(gotLabels) != len(want) {
		t.Fatalf("native edit menu labels = %v, want %v", gotLabels, want)
	}
	for i := range want {
		if gotLabels[i] != want[i] {
			t.Fatalf("native edit menu label[%d] = %q, want %q", i, gotLabels[i], want[i])
		}
	}

	// When native popup declines (returns false), fall back to flyout and do not
	// re-probe showNativeMenu on subsequent rebuild frames while open.
	nativeReturn = false
	tv.RightClick(field)
	tv.StepFrame(0)
	tick.Set(2)
	tv.StepFrame(0)
	tick.Set(3)
	tv.StepFrame(0)
	if nativeCalls != 2 {
		t.Fatalf("native popup calls after fallback rebuilds = %d, want 2 (no per-frame re-probe)", nativeCalls)
	}
	if len(host.Opened) != 1 {
		t.Fatalf("fallback flyouts opened = %d, want 1", len(host.Opened))
	}
}

func TestEmptyContextMenuDoesNotOpenFlyoutOrOverlay(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	settings.DrawnMenus = true
	semantic := settings.Semantic()

	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			Menus(c, semantic, true, func() {
				AttachContextMenu(c, semantic, "EmptyTarget", func(*Menu) {}, func(c *ui.Ctx, h ui.Node) {
					h.Size(ui.Fill, ui.Fill).Body(func() {
						ui.Text(c, "EmptyZone", ui.TextStyle{Size: 13})
					})
				})
			})
		})
	}, uitest.TestRootOpts{Width: 320, Height: 200, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatalf("NewTestView: %v", err)
	}
	defer tv.Close()
	host := tv.EnableFlyouts()
	tv.StepFrame(0)

	target, ok := tv.FindByText("EmptyZone")
	if !ok {
		t.Fatal("EmptyZone not found")
	}
	tv.RightClick(target)
	tv.StepFrame(0)

	if len(host.Opened) != 0 {
		t.Fatalf("empty context menu opened %d flyout(s), want 0", len(host.Opened))
	}
	if _, ok := tv.FindByRole(sysinput.RoleMenu, "EmptyTarget"); ok {
		t.Fatal("empty context menu opened an in-window overlay menu")
	}
}

func TestSpecimenContextMenuDoesNotAddExtraFocusStop(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	semantic := settings.Semantic()

	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			Specimen{
				Key:   "spec",
				Title: "Paper",
				Menu: func(m *Menu) {
					m.Item("Duplicate", nil)
				},
			}.View(c, semantic, func() {
				ui.Box(c).H(ui.Px(40))
			})
		})
	}, uitest.TestRootOpts{Width: 320, Height: 200, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatalf("NewTestView: %v", err)
	}
	defer tv.Close()
	tv.StepFrame(0)

	tree := tv.AccessTree()
	if tree == nil {
		t.Fatal("AccessTree is nil")
	}
	var radioCount, focusableGroups int
	for _, n := range tree.Nodes {
		if n.Role == sysinput.RoleRadio && n.Label == "Paper" && n.States&sysinput.AccessFocusable != 0 {
			radioCount++
		}
		if n.Role == sysinput.RoleGroup && n.Label == "Paper" && n.States&sysinput.AccessFocusable != 0 {
			focusableGroups++
		}
	}
	if radioCount != 1 {
		t.Fatalf("RoleRadio specimen count = %d, want 1", radioCount)
	}
	if focusableGroups != 0 {
		t.Fatalf("spurious focusable RoleGroup wrapper count = %d, want 0", focusableGroups)
	}
}

func TestMenuFlyoutLabelDoesNotShrinkAtFractionalDPI(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	settings.DrawnMenus = true
	semantic := settings.Semantic()
	scale := theme.DefaultUIFontSize

	menu := &Menu{}
	MenuItem(menu.Item("打开", nil), IconPin)
	MenuItem(menu.Item("移到废纸篓", nil).Danger().Accelerator("Ctrl+Backspace"), IconTrash)
	ov := menu.overlayItems(nil)

	widthState := ui.NewState[float32](0)
	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			w := widthState.Get(c)
			col := ui.Col(c)
			renderIncipitMenuContainer(c, col, overlay.OverlayState{Open: true, InFlyout: true}, semantic, scale)
			if w > 0 {
				col.W(ui.Px(w))
			}
			col.Body(func() {
				for _, it := range ov {
					row := ui.Row(c)
					renderIncipitMenuItem(c, row, it, overlay.MenuRenderItemState{}, semantic, scale, nil)
				}
			})
		})
	}, uitest.TestRootOpts{Width: 640, Height: 400, Scale: 1.25, Backend: "software"})
	if err != nil {
		t.Fatalf("NewTestView: %v", err)
	}
	defer tv.Close()
	tv.StepFrame(0)

	findMetrics := func() (panelW, labelW, labelRight, shortcutX float64) {
		for _, n := range tv.Root().Dev().TreeSnapshot() {
			if n.Kind == "Col" && panelW == 0 && n.Bounds.W >= 180 {
				panelW = n.Bounds.W
			}
			if n.Kind == "Text" && n.Label == "移到废纸篓" {
				labelW = n.Bounds.W
				labelRight = n.Bounds.X + n.Bounds.W
			}
			if n.Kind == "Text" && n.Label == "Ctrl+Backspace" {
				shortcutX = n.Bounds.X
			}
		}
		return
	}
	panelW, naturalW, _, _ := findMetrics()
	if naturalW <= 0 || panelW < 180 {
		t.Fatalf("unexpected natural menu metrics: panelW=%.2f labelW=%.2f", panelW, naturalW)
	}

	// Simulate Windows 125% DPI integer pixel rounding shrinking the flyout by 0.5 DIPs.
	widthState.Set(float32(panelW - 0.5))
	tv.StepFrame(0)

	_, afterW, labelRight, shortcutX := findMetrics()
	if afterW < naturalW-0.01 {
		t.Fatalf("label 移到废纸篓 shrank from %.2f to %.2f (would ellipsize)", naturalW, afterW)
	}
	if labelRight > shortcutX-12 {
		t.Fatalf("label right %.2f crowds shortcut %.2f", labelRight, shortcutX)
	}
}
