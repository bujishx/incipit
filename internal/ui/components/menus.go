package components

import (
	"runtime"
	"strings"

	"github.com/caelyreth/incipit/internal/app/keymap"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/kit/edit"
	"github.com/ekesti/etch/kit/overlay"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

// MenuPresentation selects between OS-native menus (macOS) and Incipit's
// raised hairline flyout menus.
type MenuPresentation uint8

const (
	SystemMenus MenuPresentation = iota
	FlyoutMenus
)

var menuStyleKey = ui.NewContext(menuStyleConfig{presentation: menuPresentation})

type menuStyleConfig struct {
	presentation MenuPresentation
	semantic     theme.Theme
	scale        float32
}

// Menus binds Incipit's popup menu presentation and theme styling onto c for
// descendant flyout and context menus within body (or updates the active view config).
func Menus(c *ui.Ctx, semantic theme.Theme, drawn bool, body ...func()) {
	presentation := menuPresentation
	if drawn {
		presentation = FlyoutMenus
	}
	cfg := menuStyleConfig{
		presentation: presentation,
		semantic:     semantic,
		scale:        UIFontSize(c),
	}
	if len(body) > 0 && body[0] != nil {
		ui.Provide(c, menuStyleKey, cfg, body[0])
	}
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
		m.Item(editMenuLabel(it.ID, it.Label), it.OnSelect).Disabled(it.Disabled).Accelerator(it.Shortcut)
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
	e.accelerator = a
	e.nativeAccel = parseNativeAccel(a)
	return e
}

// parseNativeAccel preserves "+"-separated accelerators (e.g. "Ctrl+X",
// "CmdOrCtrl+S") and converts macOS symbol notation (e.g. "⌘X", "⇧⌘Z") into
// Etch's sys/menu accelerator grammar so EditMenuItems and symbol shortcuts
// remain intact in native macOS menus.
func parseNativeAccel(a string) string {
	a = strings.TrimSpace(a)
	if a == "" {
		return ""
	}
	if strings.Contains(a, "+") {
		return a
	}
	var mods []string
	rest := a
	for len(rest) > 0 {
		r := []rune(rest)[0]
		switch r {
		case '⌘':
			mods = append(mods, "Super")
		case '⌃':
			mods = append(mods, "Ctrl")
		case '⌥':
			mods = append(mods, "Alt")
		case '⇧':
			mods = append(mods, "Shift")
		default:
			goto keyPart
		}
		rest = rest[len(string(r)):]
	}
keyPart:
	if len(mods) == 0 || rest == "" {
		return ""
	}
	key := rest
	var namedKey input.Key
	switch rest {
	case "⌫":
		namedKey = input.KeyBackspace
	case "⌦":
		namedKey = input.KeyDelete
	case "↩", "↵", "⏎":
		namedKey = input.KeyEnter
	case "⎋":
		namedKey = input.KeyEscape
	case "⇥":
		namedKey = input.KeyTab
	case "↑":
		namedKey = input.KeyUp
	case "↓":
		namedKey = input.KeyDown
	case "←":
		namedKey = input.KeyLeft
	case "→":
		namedKey = input.KeyRight
	case "␣":
		namedKey = input.KeySpace
	}
	if namedKey != 0 {
		if name, ok := namedKey.Name(); ok && name != "" {
			key = name
		}
	}
	return strings.Join(append(mods, key), "+")
}

func formatNativeAccel(mods input.Modifiers, key input.Key) string {
	name, ok := key.Name()
	if !ok || name == "" {
		return ""
	}
	var parts []string
	if mods&input.ModSuper != 0 {
		parts = append(parts, "Super")
	}
	if mods&input.ModCtrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if mods&input.ModAlt != 0 {
		parts = append(parts, "Alt")
	}
	if mods&input.ModShift != 0 {
		parts = append(parts, "Shift")
	}
	parts = append(parts, name)
	return strings.Join(parts, "+")
}

// Shortcut formats mods and key according to Incipit's platform keymap conventions.
func (e *MenuEntry) Shortcut(mods input.Modifiers, key input.Key) *MenuEntry {
	nm := keymap.NormalizeModifiers(mods, keymap.PlatformCurrent)
	if key != 0 {
		e.nativeAccel = formatNativeAccel(mods, key)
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

type contextMenuSlot struct {
	open           *ui.State[bool]
	rev            *ui.State[uint64]
	items          []overlay.MenuItem
	triggerBounds  geom.RectF
	overlayToggled bool
	ignoreClick    bool
	inClick        bool
}

// ContextMenuOpts configures AttachContextMenu.
type ContextMenuOpts struct {
	Focusable *bool
}

// AttachMenu renders a clickable button trigger wrapped in an overlay.Menu built lazily via build.
func AttachMenu(c *ui.Ctx, semantic theme.Theme, label string, build func(*Menu), renderTrigger func(c *ui.Ctx, h ui.Handle, open bool, toggle func())) {
	cfg := menuStyleKey.Get(c)
	scale := UIFontSize(c)
	slot := ui.Use(c, func() *contextMenuSlot {
		return &contextMenuSlot{
			open: ui.NewState(false),
			rev:  ui.NewState(uint64(0)),
		}
	})
	ui.Scope(c, func(c *ui.Ctx) {
		slot.rev.Get(c)
		if slot.open.Get(c) {
			var m Menu
			if build != nil {
				build(&m)
			}
			slot.items = m.overlayItems(slot.rev)
			if len(slot.items) == 0 {
				slot.open.Set(false)
			}
		}
		closeMenu := func() { slot.open.Set(false) }
		toggle := func() {
			inClick := slot.inClick
			ignore := slot.ignoreClick
			overToggled := slot.overlayToggled
			slot.inClick = false
			slot.ignoreClick = false
			slot.overlayToggled = false
			if cfg.presentation == SystemMenus && c != nil && build != nil {
				var m Menu
				build(&m)
				if len(m.items) == 0 {
					slot.open.Set(false)
					return
				}
				if showNativeMenu(c, &m, slot.rev, slot.triggerBounds.X, slot.triggerBounds.Y+slot.triggerBounds.H) {
					slot.open.Set(false)
					return
				}
			}
			if inClick && (ignore || overToggled) {
				return
			}
			slot.open.Set(!slot.open.Peek())
		}
		animate := !ReducedMotion(c) && MotionEnabled(c, true)
		menuOpts := incipitMenuOpts(semantic, scale, label, PopoverTransition(scale, animate))
		menuOpts.OnOpenChange = func(bool) {
			slot.overlayToggled = true
		}
		overlay.Menu(c, slot.open, slot.items,
			func(c *ui.Ctx, h ui.Handle, opened bool) {
				h = h.
					OnLayout(func(bounds, _ geom.RectF) {
						slot.triggerBounds = bounds
					}).
					OnPointerDown(func(*ui.InputEvent) {
						slot.ignoreClick = opened && !slot.open.Peek()
						slot.overlayToggled = false
						slot.inClick = false
					}).
					OnClick(func(*ui.InputEvent) {
						slot.inClick = true
					})
				if renderTrigger != nil {
					renderTrigger(c, h, opened, toggle)
				}
			},
			func(c *ui.Ctx, h ui.Handle, it overlay.MenuItem, st overlay.MenuRenderItemState) {
				renderIncipitMenuItem(c, h, it, st, semantic, scale, closeMenu)
			},
			menuOpts,
		)
	})
}

// AttachContextMenu renders target wrapped in an overlay.ContextMenu built lazily via build.
func AttachContextMenu(c *ui.Ctx, semantic theme.Theme, label string, build func(*Menu), renderTarget func(c *ui.Ctx, h ui.Handle), opts ...ContextMenuOpts) {
	cfg := menuStyleKey.Get(c)
	scale := UIFontSize(c)
	slot := ui.Use(c, func() *contextMenuSlot {
		return &contextMenuSlot{
			open: ui.NewState(false),
			rev:  ui.NewState(uint64(0)),
		}
	})
	ui.Scope(c, func(c *ui.Ctx) {
		slot.rev.Get(c)
		if slot.open.Get(c) {
			var m Menu
			if build != nil {
				build(&m)
			}
			slot.items = m.overlayItems(slot.rev)
			if len(slot.items) == 0 {
				slot.open.Set(false)
			}
		}
		nonFocusable := len(opts) > 0 && opts[0].Focusable != nil && !*opts[0].Focusable
		var onNativeOpen func(x, y float32) bool
		if cfg.presentation == SystemMenus && c != nil && build != nil {
			onNativeOpen = func(x, y float32) bool {
				var m Menu
				build(&m)
				if len(m.items) == 0 {
					return true
				}
				return showNativeMenu(c, &m, slot.rev, float64(x), float64(y))
			}
		}
		closeMenu := func() { slot.open.Set(false) }
		controls := theme.DefaultControls.Scaled(scale)
		inset := theme.Space04.DIPs(scale) + 1
		animate := !ReducedMotion(c) && MotionEnabled(c, true)
		overlay.ContextMenu(c, slot.items, renderTarget,
			func(c *ui.Ctx, h ui.Handle, it overlay.MenuItem, st overlay.MenuRenderItemState) {
				renderIncipitMenuItem(c, h, it, st, semantic, scale, closeMenu)
			},
			overlay.ContextMenuOpts{
				Open:             slot.open,
				NonFocusable:     nonFocusable,
				Label:            label,
				ZOrder:           240,
				OnNativeOpen:     onNativeOpen,
				Transition:       PopoverTransition(scale, animate),
				Flyout:           true,
				FlyoutMaterial:   true,
				FlyoutRadius:     controls.PanelRadius,
				FlyoutFadeIn:     true,
				FlyoutSubmenuPad: inset + Rim,
				RenderContainer: func(c *ui.Ctx, h ui.Handle, st overlay.OverlayState) {
					renderIncipitMenuContainer(c, h, st, semantic, scale)
				},
			},
		)
	})
}

type editContextMenuSlot struct {
	lastOpen bool
	inNative bool
}

// RenderEditContextMenu returns an edit.TextInputOpts.RenderContextMenu callback
// that presents Cut, Copy, Paste, and Select All with Incipit's localized labels,
// active theme, and menu presentation (native popup under SystemMenus, raised
// hairline OS flyout under FlyoutMenus).
//
// Under SystemMenus, Etch's c.PopupMenu defers the OS modal menu loop via
// PostOnMain (never blocking Build), and the rising-edge/re-entrancy gate
// ensures showNativeMenu is attempted at most once per open cycle without
// re-triggering on fallback frames.
func RenderEditContextMenu(semantic theme.Theme) func(*ui.Ctx, edit.TextContextMenuParts) {
	return func(c *ui.Ctx, p edit.TextContextMenuParts) {
		slot := ui.Use(c, func() *editContextMenuSlot { return &editContextMenuSlot{} })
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

		if p.IsOpen {
			var m Menu
			m.EditItems(p.CanCommand, p.RunCommand)
			if cfg.presentation == SystemMenus && !slot.lastOpen && !slot.inNative {
				slot.inNative = true
				opened := showNativeMenu(c, &m, nil, float64(p.X), float64(p.Y))
				slot.inNative = false
				if opened {
					if p.Open != nil {
						p.Open.Set(false)
					} else {
						opts.Open = nil
					}
					opts.Items = nil
					overlay.PopupContextMenu(c, opts)
					return
				}
			}
			slot.lastOpen = true
			opts.Items = m.overlayItems(nil)
		} else {
			slot.lastOpen = false
			opts.Items = nil
		}

		closeMenu := func() {
			if p.Open != nil {
				p.Open.Set(false)
			}
		}
		opts.RenderContainer = func(c *ui.Ctx, h ui.Handle, st overlay.OverlayState) {
			renderIncipitMenuContainer(c, h, st, semantic, scale)
		}
		opts.RenderItem = func(c *ui.Ctx, h ui.Handle, it overlay.MenuItem, st overlay.MenuRenderItemState) {
			renderIncipitMenuItem(c, h, it, st, semantic, scale, closeMenu)
		}
		overlay.PopupContextMenu(c, opts)
	}
}
