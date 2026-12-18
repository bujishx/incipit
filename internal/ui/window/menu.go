package window

import (
	"runtime"
	"strings"

	"github.com/caelyreth/incipit/internal/app/keymap"
	"github.com/caelyreth/incipit/internal/editor/engine"
	"github.com/caelyreth/incipit/internal/editor/vocab"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch"
	"github.com/ekesti/etch/sys/menu"
)

// MainMenu builds the application menu from the keymap's commands: every
// verb the app has stands in it, under its name, with its key, enabled
// only where it acts on what is in front (commandState), so the menu bar
// teaches the app and Help's search finds any verb. Edit's text items
// keep Etch's roles, so text fields anywhere still cut, copy and paste.
func (a *AppState) MainMenu() *menu.Menu {
	return a.mainMenuFor(runtime.GOOS)
}

func (a *AppState) mainMenuFor(goos string) *menu.Menu {
	a.menuOS = goos
	a.menuItems = map[keymap.CommandID]*commandItem{}
	a.menuShown = map[*menu.MenuItem]menuShown{}
	a.menuOffers = map[vocab.CommandID]engine.Offered{}
	a.menuKeys = nil
	a.offerItems = nil
	a.undoField = nil
	command := func(id keymap.CommandID) *menu.MenuItem {
		declared, _ := a.Product.Keymap.Command(id)
		item := &menu.MenuItem{ID: string(id), Label: declared.Label(), Click: a.menuClick(func() {
			if err := a.routeCommand(id); err != nil {
				a.fail(locales.CouldntRunCommand(), err)
			}
		})}
		switch id {
		case keymap.Typewriter, keymap.Motion, keymap.ShowTrash, keymap.ViewList,
			keymap.CheckSpelling, keymap.CheckGrammar, keymap.CorrectSpelling, keymap.PredictSpelling:
			item.Type = menu.MenuItemCheckbox
		}
		a.menuItems[id] = &commandItem{item: item, label: item.Label, scope: declared.Scope}
		return item
	}
	ellipsis := func(item *menu.MenuItem) *menu.MenuItem {
		item.Label += "…"
		c := a.menuItems[keymap.CommandID(item.ID)]
		c.label, c.ellipsis = item.Label, true
		return item
	}
	mac := goos == "darwin"
	fileItems := []*menu.MenuItem{
		command(keymap.NewPage),
		command(keymap.NewGroup),
		menu.Separator(),
		ellipsis(command(keymap.FindPage)),
		menu.Separator(),
		command(keymap.Duplicate),
		ellipsis(command(keymap.Rename)),
		command(keymap.Pin),
		command(keymap.SheetInfo),
		menu.Separator(),
		ellipsis(command(keymap.Export)),
		menu.Separator(),
		command(keymap.SplitPage),
		menu.Separator(),
		command(keymap.ClosePage),
		command(keymap.CloseOthers),
		{Role: menu.RoleClose, Label: locales.CommandCloseWindow()},
		menu.Separator(),
		command(keymap.Trash),
		ellipsis(command(keymap.EmptyTrash)),
	}
	if !mac {
		fileItems = append(fileItems,
			menu.Separator(),
			ellipsis(command(keymap.Settings)),
			menu.Separator(),
			&menu.MenuItem{Role: menu.RoleQuit},
		)
	}
	editItems := []*menu.MenuItem{
		a.fieldUndo(),
		a.fieldRedo(),
		{Role: menu.RoleUndo},
		{Role: menu.RoleRedo},
		menu.Separator(),
		{Role: menu.RoleCut},
		{Role: menu.RoleCopy},
		{Role: menu.RolePaste},
	}
	var pastePlain *menu.MenuItem
	if mac {
		editItems = append(editItems, &menu.MenuItem{Role: menu.RolePasteAndMatchStyle})
	} else {
		pastePlain = &menu.MenuItem{Role: menu.RolePasteAndMatchStyle, Accelerator: "Ctrl+Shift+V"}
		editItems = append(editItems, pastePlain)
	}
	editItems = append(editItems,
		&menu.MenuItem{Role: menu.RoleDelete},
		&menu.MenuItem{Role: menu.RoleSelectAll},
		menu.Separator(),
		ellipsis(command(keymap.FindInSheet)),
	)
	editItems = append(editItems, a.spellingMenu(command)...)

	helpItems := []*menu.MenuItem{command(keymap.Shortcuts)}
	if !mac {
		helpItems = append(helpItems, menu.Separator(), ellipsis(command(keymap.CheckUpdates)))
	}
	helpMenu := &menu.MenuItem{
		Label:   locales.MenuHelp(),
		Submenu: helpItems,
	}
	if mac {
		helpMenu.Role = menu.RoleHelp
	}

	var top []*menu.MenuItem
	if mac {
		top = append(top, &menu.MenuItem{
			Role: menu.RoleAppMenu,
			Submenu: []*menu.MenuItem{
				{Role: menu.RoleAbout},
				menu.Separator(),
				ellipsis(command(keymap.CheckUpdates)),
				menu.Separator(),
				ellipsis(command(keymap.Settings)),
				menu.Separator(),
				{Role: menu.RoleServices},
				menu.Separator(),
				{Role: menu.RoleHide},
				{Role: menu.RoleHideOthers},
				{Role: menu.RoleUnhide},
				menu.Separator(),
				{Role: menu.RoleQuit},
			},
		})
	}
	top = append(top,
		&menu.MenuItem{
			Role:    menu.RoleFileMenu,
			Label:   locales.MenuFile(),
			Submenu: fileItems,
		},
		&menu.MenuItem{
			Label:   locales.MenuEdit(),
			Submenu: editItems,
		},
		&menu.MenuItem{
			Label:   locales.MenuFormat(),
			Submenu: append(a.offeredItems(), command(keymap.FormatTools)),
		},
		&menu.MenuItem{
			Label: locales.MenuView(),
			Submenu: []*menu.MenuItem{
				command(keymap.Field),
				command(keymap.ViewList),
				menu.Separator(),
				command(keymap.Typewriter),
				command(keymap.Motion),
				menu.Separator(),
				ellipsis(command(keymap.Commands)),
				menu.Separator(),
				{Role: menu.RoleToggleFullScreen},
			},
		},
		&menu.MenuItem{
			Label: locales.MenuGo(),
			Submenu: []*menu.MenuItem{
				command(keymap.Back),
				command(keymap.Forward),
				menu.Separator(),
				command(keymap.Home),
				command(keymap.ShowTrash),
				menu.Separator(),
				command(keymap.NextPage),
				command(keymap.PreviousPage),
			},
		},
	)
	if mac {
		top = append(top, &menu.MenuItem{Role: menu.RoleWindowMenu})
	}
	top = append(top, helpMenu)
	appMenu := menu.NewMenu(top)
	if pastePlain != nil {
		pastePlain.SetVisible(true)
	}
	a.menu = appMenu
	a.shortcutMap = nil
	// The system's items keep the keys their roles gave them; they stand
	// down while recording, and come back from here.
	a.systemKeys = make(map[*menu.MenuItem]string)
	eachMenuItem(appMenu, func(item *menu.MenuItem) {
		if item.Accelerator != "" && !a.carries(item) {
			a.systemKeys[item] = item.Accelerator
		}
	})
	a.syncMenu()
	return appMenu
}

// menuClick runs fn for a menu item, in the main window, which opens
// again if it was closed (macOS keeps the app running without it).
func (a *AppState) menuClick(fn func()) func(*menu.MenuItem, *etch.Window) {
	return a.menuClickWith(a.showMain, fn)
}

func (a *AppState) needsMainWindow() bool {
	return a.uiReady.Load() && !a.closing.Load() && (a.mainWindow == nil || a.mainWindow.IsDestroyed())
}

func (a *AppState) menuClickWith(showMain func() error, fn func()) func(*menu.MenuItem, *etch.Window) {
	return func(*menu.MenuItem, *etch.Window) {
		if a.needsMainWindow() {
			if err := showMain(); err != nil {
				a.fail(locales.CouldntRunCommand(), err)
			}
		}
		fn()
		a.redraw()
	}
}

// commandItem is the menu's item for a keymap command: its words, as the
// menu was built in the language it shows, its scope, and its key as
// spelled for the keymap last read (menuKeys). The words change only as
// the menu is built again and the key as the keymap does, so syncMenu
// reads neither the catalog nor the keymap for them each frame.
type commandItem struct {
	item        *menu.MenuItem
	label       string
	ellipsis    bool
	scope       keymap.Scope
	accelerator string
}

// offerItem is an item of the Format menu and the command the rules
// offer it for (vocab.SurfaceMenuBar), whose key and state it shows; its
// key is spelled as a commandItem's is.
type offerItem struct {
	item        *menu.MenuItem
	id          vocab.CommandID
	accelerator string
}

// offeredItems are the Format menu's items for what the rules offer in
// the menu bar, a group each, each followed by a separator: built once
// from what the policies declare, each item kept in step with what is
// offered for the page in front (syncOffers).
func (a *AppState) offeredItems() []*menu.MenuItem {
	labels := map[keymap.CommandID]string{}
	for _, c := range keymap.Declared(a.Product.Program.Catalog()) {
		labels[c.ID] = c.Label()
	}
	var out []*menu.MenuItem
	for _, g := range a.Product.Program.Offered() {
		if g.Group.In&vocab.SurfaceMenuBar == 0 {
			continue
		}
		for _, c := range g.Commands {
			id := c.ID
			item := &menu.MenuItem{ID: "offer-" + string(id), Label: labels[keymap.CommandID(id)], Click: a.menuClick(func() {
				if el := a.pageElement(); el != nil && a.Shell.OnDesk() {
					el.RunTool(string(id))
					a.refreshEditorChrome()
				}
			})}
			if g.Group.Shape != vocab.OfferActions {
				item.Type = menu.MenuItemCheckbox
			}
			a.offerItems = append(a.offerItems, offerItem{item: item, id: id})
			out = append(out, item)
		}
		out = append(out, menu.Separator())
	}
	return out
}

// menuShown is what an item was last given, so syncMenu tells the
// system only of what changed.
type menuShown struct {
	accelerator, label string
	enabled, checked   bool
}

// carries reports whether item runs one of the app's commands, whose key
// is the keymap's.
func (a *AppState) carries(item *menu.MenuItem) bool {
	for _, held := range a.menuItems {
		if held.item == item {
			return true
		}
	}
	for _, f := range a.offerItems {
		if f.item == item {
			return true
		}
	}
	return false
}

// syncMenu gives each item its command's key, name and state for the
// scene in front: the library's keys only while the field is, so the
// page hears its own on the desk, and the Format menu's only on the
// desk. While a shortcut is being recorded every item lets go of its
// key, the system's too, so the recorder hears each chord as keys: a
// disabled item would not do, as macOS validates the edit items enabled
// and still lets them take their keys.
func (a *AppState) syncMenu() {
	if a == nil || a.menu == nil || a.Shell == nil {
		return
	}
	if keys := a.Product.Keymap; a.menuKeys != keys {
		a.spellKeys(keys)
	}
	desk := a.Shell.OnDesk() && a.exportWindow == nil
	closeWindow := !desk
	for id, c := range a.menuItems {
		state := a.commandState(id, c.label)
		accelerator := ""
		if !a.recording && (c.scope != keymap.ScopeLibrary || !desk) {
			if id != keymap.ClosePage || state.Enabled {
				accelerator = c.accelerator
			}
		}
		if id == keymap.ClosePage {
			if c.item.Hidden != closeWindow {
				c.item.SetVisible(!closeWindow)
				a.shortcutMap = nil
			}
		}
		label := state.Label
		if c.ellipsis && !strings.HasSuffix(label, "…") {
			label += "…"
		}
		a.showItem(c.item, menuShown{accelerator: accelerator, label: label, enabled: state.Enabled, checked: state.Checked})
	}
	mounted := false
	if a.Workspace != nil {
		_, mounted = a.Workspace.Mounted()
	}
	hasPage := desk && mounted
	// The offered items are as the rules offer them for the page in
	// front: enabled where they can run, checked where they are on.
	offers := a.menuOffers
	clear(offers)
	if el := a.pageElement(); hasPage && el != nil {
		for _, g := range el.Editor.Engine.Offers(el.Editor.View, vocab.SurfaceMenuBar) {
			for _, o := range g.Offers {
				offers[o.Command] = o
			}
		}
	}
	for _, f := range a.offerItems {
		accelerator := ""
		if hasPage && !a.recording {
			accelerator = f.accelerator
		}
		o := offers[f.id]
		a.showItem(f.item, menuShown{accelerator: accelerator, label: f.item.Label, enabled: o.Available && hasPage, checked: o.On})
	}
	// While the field is in front, Undo and Redo are its own, named for
	// what they take back; elsewhere, the system's, which the page and
	// text fields answer.
	field := a.Shell.FieldUndoes() && a.exportWindow == nil
	redoKey := "CmdOrCtrl+Shift+Z"
	if a.effectiveMenuOS() == "windows" {
		redoKey = "Ctrl+Y"
	}
	for _, u := range [...]struct {
		item  *menu.MenuItem
		verb  string
		named func(string) string
		can   func() (string, bool)
		key   string
	}{
		{a.undoItem, locales.Undo(), locales.UndoAction, a.Shell.CanUndo, "CmdOrCtrl+Z"},
		{a.redoItem, locales.Redo(), locales.RedoAction, a.Shell.CanRedo, redoKey},
	} {
		if u.item == nil {
			continue
		}
		what, ok := u.can()
		label := u.verb
		if ok {
			label = u.named(what)
		}
		accelerator := u.key
		if !field || a.recording {
			accelerator = ""
		}
		a.showItem(u.item, menuShown{accelerator: accelerator, label: label, enabled: ok && field})
	}
	if a.undoField == nil || *a.undoField != field {
		a.undoField = &field
		for _, item := range []*menu.MenuItem{a.undoItem, a.redoItem} {
			if item != nil {
				item.SetVisible(field)
			}
		}
		for item := range a.systemKeys {
			if item.Role == menu.RoleUndo || item.Role == menu.RoleRedo {
				item.SetVisible(!field)
			}
		}
	}
	for item, accelerator := range a.systemKeys {
		if item.Role == menu.RoleClose {
			item.SetVisible(closeWindow)
			item.SetEnabled(closeWindow)
		}
		if a.recording ||
			field && (item.Role == menu.RoleUndo || item.Role == menu.RoleRedo) ||
			!closeWindow && item.Role == menu.RoleClose {
			accelerator = ""
		}
		setAccelerator(item, accelerator)
	}
}

// spellKeys spells each item's key as keys binds it, and keeps keys as
// the keymap the menu read.
func (a *AppState) spellKeys(keys *keymap.Keymap) {
	spell := func(id keymap.CommandID) string {
		chord, ok := keys.ChordFor(id)
		if !ok {
			return ""
		}
		accelerator, _ := keymap.Accelerator(chord, keymap.PlatformCurrent)
		return accelerator
	}
	for id, c := range a.menuItems {
		c.accelerator = spell(id)
	}
	for i := range a.offerItems {
		a.offerItems[i].accelerator = spell(keymap.CommandID(a.offerItems[i].id))
	}
	a.menuKeys = keys
}

// fieldUndo is Edit's Undo for the field's changes.
func (a *AppState) fieldUndo() *menu.MenuItem {
	a.undoItem = &menu.MenuItem{ID: "field-undo", Label: locales.Undo(), Click: a.menuClick(func() { a.Shell.Undo() })}
	return a.undoItem
}

// fieldRedo is Edit's Redo for the field's changes.
func (a *AppState) fieldRedo() *menu.MenuItem {
	a.redoItem = &menu.MenuItem{ID: "field-redo", Label: locales.Redo(), Click: a.menuClick(func() { a.Shell.Redo() })}
	return a.redoItem
}

// showItem gives item what shown says, telling the system only what
// changed.
func (a *AppState) showItem(item *menu.MenuItem, shown menuShown) {
	was, ok := a.menuShown[item]
	if ok && was == shown {
		return
	}
	a.menuShown[item] = shown
	setAccelerator(item, shown.accelerator)
	if !ok || was.label != shown.label {
		item.SetLabel(shown.label)
	}
	if !ok || was.enabled != shown.enabled {
		item.SetEnabled(shown.enabled)
	}
	if item.Type == menu.MenuItemCheckbox && (!ok || was.checked != shown.checked) {
		item.SetChecked(shown.checked)
	}
}

func setAccelerator(item *menu.MenuItem, accelerator string) {
	if item.Accelerator != accelerator {
		item.SetAccelerator(accelerator)
	}
}

// setRecording stands the menu's keys down while a shortcut is recorded,
// and setPressing while the pill takes the keys pressed as $key's value.
func (a *AppState) setRecording(recording bool) { a.recordingKey = recording; a.standKeysDown() }

func (a *AppState) setPressing(pressing bool) { a.pressingKey = pressing; a.standKeysDown() }

// standKeysDown stands the menu's keys down while anything takes them.
func (a *AppState) standKeysDown() {
	if down := a.recordingKey || a.pressingKey; a.recording != down {
		a.recording = down
		a.shortcutMap = nil
		a.syncMenu()
	}
}

func (a *AppState) effectiveMenuOS() string {
	if a != nil && a.menuOS != "" {
		return a.menuOS
	}
	return runtime.GOOS
}

// reservedKey names the menu item that keeps chord for itself: a key of the
// system's items, as Quit's, which no keymap command can be given, as the
// menu would always take it first.
func (a *AppState) reservedKey(chord keymap.Chord) (string, bool) {
	if a == nil {
		return "", false
	}
	for item, accelerator := range a.systemKeys {
		if held, ok := keymap.ParseAccelerator(accelerator, keymap.PlatformCurrent); ok && held == chord {
			return item.Label, true
		}
	}
	return "", false
}

func eachMenuItem(m *menu.Menu, visit func(*menu.MenuItem)) {
	eachItem(m.Items(), visit)
}

func eachItem(items []*menu.MenuItem, visit func(*menu.MenuItem)) {
	for _, item := range items {
		visit(item)
		eachItem(item.Submenu, visit)
	}
}

func isMacOnlyRole(role menu.MenuRole) bool {
	switch role {
	case menu.RoleAbout, menu.RoleHide, menu.RoleHideOthers, menu.RoleUnhide, menu.RoleFront,
		menu.RoleServices, menu.RoleStartSpeaking, menu.RoleStopSpeaking, menu.RoleAppMenu,
		menu.RoleWindow, menu.RoleWindowMenu, menu.RoleHelp:
		return true
	}
	return false
}

// menuItemVisibleFor reports whether target stands on a visible path in m on
// goos (neither target nor any enclosing submenu is hidden).
func menuItemVisibleFor(m *menu.Menu, target *menu.MenuItem, goos string) bool {
	if m == nil || target == nil {
		return false
	}
	var walk func([]*menu.MenuItem) bool
	walk = func(items []*menu.MenuItem) bool {
		for _, it := range items {
			if it == nil || it.Hidden || (goos != "darwin" && isMacOnlyRole(it.Role)) {
				continue
			}
			if it == target {
				return true
			}
			if walk(it.Submenu) {
				return true
			}
		}
		return false
	}
	return walk(m.Items())
}

// appMenuSupportedFor reports whether the application menu bar is supported on
// goos, querying Etch's live backend capability when goos matches runtime.GOOS.
func appMenuSupportedFor(goos string) bool {
	if goos == runtime.GOOS {
		return menu.AppMenuSupported()
	}
	return goos == "darwin" || goos == "windows"
}

// menuHandlesPrimaryKey reports whether the native application menu bar on
// goos delivers id's primary chord directly. Platforms without an application
// menu bar (!menu.AppMenuSupported()) and hidden menu items never fire
// accelerators, so windowShortcuts must keep those chords active.
func (a *AppState) menuHandlesPrimaryKey(goos string, id keymap.CommandID) bool {
	if !appMenuSupportedFor(goos) || a == nil || a.menu == nil {
		return false
	}
	c := a.menuItems[id]
	if c == nil || c.item == nil {
		return false
	}
	return menuItemVisibleFor(a.menu, c.item, goos)
}
