package components

import (
	"runtime"
	"strings"

	"github.com/caelyreth/incipit/internal/app/keymap"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/kit/edit"
	"ekesti.dev/etch/kit/nav"
	"ekesti.dev/etch/kit/overlay"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

// MenuPresentation selects between OS-native menus (macOS) and Incipit's
// raised hairline flyout menus.
type MenuPresentation uint8

const (
	SystemMenus MenuPresentation = iota
	FlyoutMenus
)

var menuStyleKey = ui.NewEnvKey(menuStyleConfig{presentation: menuPresentation})

type menuStyleConfig struct {
	presentation MenuPresentation
	semantic     theme.Theme
	scale        float32
}

// Menus binds Incipit's popup menu presentation and theme styling onto c for
// descendant flyout and context menus within body.
func Menus(c *ui.Ctx, semantic theme.Theme, drawn bool, body func()) {
	presentation := menuPresentation
	if drawn {
		presentation = FlyoutMenus
	}
	cfg := menuStyleConfig{
		presentation: presentation,
		semantic:     semantic,
		scale:        UIFontSize(c),
	}
	ui.Provide(c, menuStyleKey, cfg, body)
}

// Menu collects items and separators to present in an Incipit flyout or context menu.
type Menu struct {
	items []*MenuEntry
}

// MenuEntry describes a single item, checkbox, radio, swatch palette, separator, or submenu in a Menu.
type MenuEntry struct {
	id          string
	label       string
	accelerator string
	nativeAccel string
	disabled    bool
	checked     bool
	radio       bool
	danger      bool
	palette     bool
	hasSwatch   bool
	swatch      ui.Color
	isSep       bool
	icon        *MenuIcon
	onSelect    func()
	submenu     *Menu
}

// Item appends a clickable menu entry and returns it for optional configuration.
func (m *Menu) Item(label string, onSelect func()) *MenuEntry {
	e := &MenuEntry{label: label, onSelect: onSelect}
	m.items = append(m.items, e)
	return e
}

// Submenu appends a cascading submenu entry populated by build.
func (m *Menu) Submenu(label string, build func(*Menu)) *MenuEntry {
	e := &MenuEntry{label: label}
	e.Submenu(build)
	m.items = append(m.items, e)
	return e
}

// Palette appends a horizontal row of clickable swatch entries populated by build.
func (m *Menu) Palette(label string, build func(*Menu)) *MenuEntry {
	e := &MenuEntry{label: label, palette: true}
	if build != nil {
		sub := &Menu{}
		build(sub)
		e.submenu = sub
	}
	m.items = append(m.items, e)
	return e
}

// Separator appends a visual separator rule to the menu.
func (m *Menu) Separator() {
	m.items = append(m.items, &MenuEntry{isSep: true})
}

// EditItems appends standard Cut, Copy, Paste, and Select All entries backed by overlay.EditMenuItems.
func (m *Menu) EditItems(enabled func(cmd string) bool, run func(cmd string)) {
	for _, it := range overlay.EditMenuItems(enabled, run) {
		e := m.Item(editMenuLabel(it.ID, it.Label), it.OnSelect).Disabled(it.Disabled)
		e.accelerator = it.Shortcut
		e.nativeAccel = it.NativeAccelerator()
	}
}

func editMenuLabel(id, fallback string) string {
	switch id {
	case "cut":
		return locales.MenuCut()
	case "copy":
		return locales.MenuCopy()
	case "paste":
		return locales.MenuPaste()
	case "selectAll":
		return locales.MenuSelectAll()
	default:
		return fallback
	}
}

func (e *MenuEntry) ID(id string) *MenuEntry        { e.id = id; return e }
func (e *MenuEntry) Disabled(v bool) *MenuEntry     { e.disabled = v; return e }
func (e *MenuEntry) Checked(v bool) *MenuEntry      { e.checked = v; return e }
func (e *MenuEntry) Radio(v bool) *MenuEntry        { e.radio = true; e.checked = v; return e }
func (e *MenuEntry) Danger() *MenuEntry             { e.danger = true; return e }
func (e *MenuEntry) Swatch(col ui.Color) *MenuEntry { e.hasSwatch = true; e.swatch = col; return e }
func (e *MenuEntry) Accelerator(a string) *MenuEntry {
	a = strings.TrimSpace(a)
	e.accelerator = a
	if strings.Contains(a, "+") {
		e.nativeAccel = a
	}
	return e
}

// Chord sets both the platform display shortcut and canonical sys/menu accelerator from chord.
func (e *MenuEntry) Chord(chord keymap.Chord) *MenuEntry {
	e.accelerator = keymap.Spell(chord, keymap.PlatformCurrent)
	if accel, ok := keymap.Accelerator(chord, keymap.PlatformCurrent); ok {
		e.nativeAccel = accel
	}
	return e
}

// Shortcut formats mods and key according to Incipit's platform keymap conventions.
func (e *MenuEntry) Shortcut(mods input.Modifiers, key input.Key) *MenuEntry {
	nm := keymap.NormalizeModifiers(mods, keymap.PlatformCurrent)
	if key != 0 {
		e.nativeAccel = (overlay.MenuItem{ShortcutMods: mods, ShortcutKey: key}).NativeAccelerator()
		if name, ok := key.Name(); ok {
			e.accelerator = keymap.Spell(keymap.NewChord(name, nm), keymap.PlatformCurrent)
		}
		return e
	}
	if nm != 0 {
		caps := keymap.Keycaps(keymap.NewChord("", nm), keymap.PlatformCurrent)
		if len(caps) > 1 {
			modsOnly := caps[:len(caps)-1]
			if runtime.GOOS == "darwin" {
				e.accelerator = strings.Join(modsOnly, "")
			} else {
				e.accelerator = strings.Join(modsOnly, "+")
			}
		}
	}
	return e
}

func (e *MenuEntry) Icon(ic *MenuIcon) *MenuEntry { e.icon = ic; return e }
func (e *MenuEntry) Submenu(build func(*Menu)) *MenuEntry {
	if build != nil {
		sub := &Menu{}
		build(sub)
		e.submenu = sub
	}
	return e
}

// MenuItem attaches icon n to entry and returns it for fluent chaining.
func MenuItem(e *MenuEntry, n IconName) *MenuEntry {
	return AssignMenuIcon(e, n)
}

type menuSlot struct {
	open ui.State[bool]
	rev  ui.State[uint64]
}

// ContextMenuOpts configures AttachContextMenu.
type ContextMenuOpts struct {
	Focusable *bool
}

// AttachMenu attaches an Incipit popup menu built lazily via build to the trigger
// handle returned by renderTrigger using overlay.AttachMenu.
func AttachMenu(c *ui.Ctx, semantic theme.Theme, label string, build func(*Menu), renderTrigger func(c *ui.Ctx, open bool) ui.Node) ui.Node {
	cfg := menuStyleKey.Get(c)
	scale := UIFontSize(c)
	slot := ui.Use[menuSlot](c)
	var out ui.Node
	render := func(c *ui.Ctx) {
		slot.rev.Get(c)
		opened := slot.open.Get(c)
		if renderTrigger == nil {
			return
		}
		trig := renderTrigger(c, opened)
		if !trig.Valid() {
			return
		}
		animate := !ReducedMotion(c) && MotionEnabled(c, true)
		menuOpts := incipitMenuOpts(semantic, scale, label, PopoverTransition(scale, animate))
		menuOpts.Disabled = trig.IsDisabled()
		menuOpts.ItemsFunc = func() []overlay.MenuItem {
			if build == nil {
				return nil
			}
			var m Menu
			build(&m)
			return m.overlayItems(&slot.rev)
		}
		if cfg.presentation == SystemMenus && c != nil && build != nil {
			menuOpts.OnNativeOpen = func(anchor geom.RectF) bool {
				var m Menu
				build(&m)
				if len(m.items) == 0 {
					return true
				}
				return showNativeMenu(c, &m, &slot.rev, anchor.X, anchor.Y+anchor.H)
			}
		}
		closeMenu := func() { slot.open.Set(false) }
		out = overlay.AttachMenu(c, trig, &slot.open, nil,
			func(c *ui.Ctx, h ui.Node, it overlay.MenuItem, st overlay.MenuRenderItemState) {
				renderIncipitMenuItem(c, h, it, st, semantic, scale, closeMenu)
			},
			menuOpts,
		)
	}
	if nav.CurrentToolbar(c) != nil {
		render(c)
	} else {
		ui.Scope(c, render)
	}
	return out
}

// AttachContextMenu renders target wrapped in an overlay.ContextMenu built lazily via build.
func AttachContextMenu(c *ui.Ctx, semantic theme.Theme, label string, build func(*Menu), renderTarget func(c *ui.Ctx, h ui.Node), opts ...ContextMenuOpts) {
	cfg := menuStyleKey.Get(c)
	scale := UIFontSize(c)
	slot := ui.Use[menuSlot](c)
	ui.Scope(c, func(c *ui.Ctx) {
		slot.rev.Get(c)
		nonFocusable := len(opts) > 0 && opts[0].Focusable != nil && !*opts[0].Focusable
		var onNativeOpen func(x, y float32) bool
		if cfg.presentation == SystemMenus && c != nil && build != nil {
			onNativeOpen = func(x, y float32) bool {
				var m Menu
				build(&m)
				if len(m.items) == 0 {
					return true
				}
				return showNativeMenu(c, &m, &slot.rev, float64(x), float64(y))
			}
		}
		closeMenu := func() { slot.open.Set(false) }
		controls := theme.DefaultControls.Scaled(scale)
		inset := theme.Space04.DIPs(scale) + 1
		animate := !ReducedMotion(c) && MotionEnabled(c, true)
		overlay.ContextMenu(c, nil, renderTarget,
			func(c *ui.Ctx, h ui.Node, it overlay.MenuItem, st overlay.MenuRenderItemState) {
				renderIncipitMenuItem(c, h, it, st, semantic, scale, closeMenu)
			},
			overlay.ContextMenuOpts{
				Open:         &slot.open,
				NonFocusable: nonFocusable,
				Label:        label,
				ZOrder:       240,
				ItemsFunc: func() []overlay.MenuItem {
					if build == nil {
						return nil
					}
					var m Menu
					build(&m)
					return m.overlayItems(&slot.rev)
				},
				OnNativeOpen:     onNativeOpen,
				Transition:       PopoverTransition(scale, animate),
				Flyout:           true,
				FlyoutMaterial:   true,
				FlyoutRadius:     controls.PanelRadius,
				FlyoutFadeIn:     true,
				FlyoutSubmenuPad: inset + Rim,
				RenderContainer: func(c *ui.Ctx, h ui.Node, st overlay.OverlayState) {
					renderIncipitMenuContainer(c, h, st, semantic, scale)
				},
			},
		)
	})
}

// RenderEditContextMenu returns an edit.TextInputOpts.RenderContextMenu callback
// that presents Cut, Copy, Paste, and Select All with Incipit's localized labels,
// active theme, and menu presentation (native popup under SystemMenus, raised
// hairline OS flyout under FlyoutMenus).
func RenderEditContextMenu(semantic theme.Theme) func(*ui.Ctx, edit.TextContextMenuParts) {
	return func(c *ui.Ctx, p edit.TextContextMenuParts) {
		cfg := menuStyleKey.Get(c)
		scale := UIFontSize(c)
		controls := theme.DefaultControls.Scaled(scale)
		inset := theme.Space04.DIPs(scale) + 1
		animate := !ReducedMotion(c) && MotionEnabled(c, true)

		opts := p.MenuOpts()
		opts.Label = locales.MenuEdit()
		opts.Transition = PopoverTransition(scale, animate)
		opts.Flyout = true
		opts.FlyoutMaterial = true
		opts.FlyoutRadius = controls.PanelRadius
		opts.FlyoutFadeIn = true
		opts.FlyoutSubmenuPad = inset + Rim
		opts.Items = nil
		opts.ItemsFunc = func() []overlay.MenuItem {
			var m Menu
			m.EditItems(p.CanCommand, p.RunCommand)
			return m.overlayItems(nil)
		}
		if cfg.presentation == SystemMenus {
			opts.OnNativeOpen = func(x, y float32) bool {
				var m Menu
				m.EditItems(p.CanCommand, p.RunCommand)
				return showNativeMenu(c, &m, nil, float64(x), float64(y))
			}
		}

		closeMenu := func() {
			if p.Open != nil {
				p.Open.Set(false)
			}
		}
		opts.RenderContainer = func(c *ui.Ctx, h ui.Node, st overlay.OverlayState) {
			renderIncipitMenuContainer(c, h, st, semantic, scale)
		}
		opts.RenderItem = func(c *ui.Ctx, h ui.Node, it overlay.MenuItem, st overlay.MenuRenderItemState) {
			renderIncipitMenuItem(c, h, it, st, semantic, scale, closeMenu)
		}
		overlay.PopupContextMenu(c, opts)
	}
}
