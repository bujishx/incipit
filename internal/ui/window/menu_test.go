package window

import (
	"errors"
	"testing"

	"github.com/caelyreth/incipit/internal/app/keymap"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/sys/menu"
	"github.com/ekesti/etch/ui"
)

func TestMainMenuExposesAppAndWorkspaceCommands(t *testing.T) {
	t.Parallel()
	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	appMenu := app.MainMenu()
	items := appMenu.Items()
	if len(items) < 4 {
		t.Fatalf("menu items = %d", len(items))
	}
	if items[0].ID != "" || items[0].Role == "" {
		t.Fatalf("app menu = %#v", items[0])
	}
	settings := appMenu.ItemByID(string(keymap.Settings))
	if settings == nil || settings.Label != "Settings…" || settings.Click == nil {
		t.Fatalf("settings = %#v", settings)
	}
	for _, id := range []string{string(keymap.NewPage), string(keymap.ClosePage), string(keymap.Field), string(keymap.Commands)} {
		if item := appMenu.ItemByID(id); item == nil || item.Click == nil {
			t.Fatalf("%s = %#v", id, item)
		}
	}
}

func TestPillListsEveryCommandButItsOwn(t *testing.T) {
	t.Parallel()
	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	listed := map[keymap.CommandID]string{}
	for _, command := range app.Shell.Commands() {
		if command.Label == "" || command.Group == "" {
			t.Fatalf("incomplete command = %#v", command)
		}
		listed[keymap.CommandID(command.ID)] = command.Group
	}
	for _, command := range appsettings.DefaultState().Keymap.Commands() {
		group, ok := listed[command.ID]
		// The pill lists what can be done now, as the menu bar enables it.
		if command.ID == keymap.Commands || command.Scope == keymap.ScopeEditing || !app.commandState(command.ID, "").Enabled {
			if ok {
				t.Fatalf("the pill lists %s", command.ID)
			}
			continue
		}
		if !ok || group != command.Scope.Title() {
			t.Fatalf("%s listed = %v under %q", command.ID, ok, group)
		}
	}
}

// The menu's keys are the keymap's: a remap moves the item's key, and
// unbinding leaves the item without one.
func TestMenuKeysFollowTheKeymap(t *testing.T) {
	t.Parallel()
	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	appMenu := app.MainMenu()
	app.refreshSettingsData()
	item := appMenu.ItemByID(string(keymap.NewPage))
	if want, _ := keymap.Accelerator(chordFor(t, app, keymap.NewPage), keymap.PlatformCurrent); item.Accelerator != want || want == "" {
		t.Fatalf("new page key %q, want %q", item.Accelerator, want)
	}
	moved := keymap.NewChord("j", keymap.ModifiersPrimary|keymap.ModifiersShift)
	app.Settings.Apply(appsettings.Remap(keymap.NewPage, moved))
	if want, _ := keymap.Accelerator(moved, keymap.PlatformCurrent); item.Accelerator != want {
		t.Fatalf("remapped new page key %q, want %q", item.Accelerator, want)
	}
	if shortcut, ok := app.Settings.Data.Shortcut(keymap.NewPage); !ok || !shortcut.Overridden {
		t.Fatalf("settings did not see the remap: %#v", shortcut)
	}
	app.Settings.Apply(appsettings.Unbind(keymap.NewPage))
	if item.Accelerator != "" {
		t.Fatalf("unbound new page kept %q", item.Accelerator)
	}
	app.Settings.Apply(appsettings.ResetBinding(keymap.NewPage))
	if want, _ := keymap.Accelerator(keymap.NewChord("n", keymap.ModifiersPrimary), keymap.PlatformCurrent); item.Accelerator != want {
		t.Fatalf("reset new page key %q, want %q", item.Accelerator, want)
	}
}

// While a shortcut is recorded every menu item lets go of its key, so the
// recorder hears each chord; the system's keys cannot be given to actions.
func TestMenuStandsDownWhileRecording(t *testing.T) {
	t.Parallel()
	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	m := app.MainMenu()
	app.refreshSettingsData()
	before := map[*menu.MenuItem]string{}
	eachMenuItem(m, func(item *menu.MenuItem) {
		if item.Accelerator != "" {
			before[item] = item.Accelerator
		}
	})
	var quit *menu.MenuItem
	for item := range before {
		if item.Role == menu.RoleQuit {
			quit = item
		}
	}
	if len(before) < 5 || quit == nil {
		t.Fatalf("keyed items %d, quit %v", len(before), quit)
	}

	app.Settings.Recording(true)
	eachMenuItem(m, func(item *menu.MenuItem) {
		if item.Accelerator != "" {
			t.Fatalf("%q kept %q while recording", item.Label, item.Accelerator)
		}
	})
	quitKey, _ := keymap.ParseAccelerator(before[quit], keymap.PlatformCurrent)
	if label, reserved := app.Settings.Reserved(quitKey); !reserved || label != quit.Label {
		t.Fatalf("quit key reserved = %v %q", reserved, label)
	}
	if _, reserved := app.Settings.Reserved(chordFor(t, app, keymap.NewPage)); reserved {
		t.Fatal("a command's own key reported as reserved")
	}

	app.Settings.Recording(false)
	for item, accelerator := range before {
		if item.Accelerator != accelerator {
			t.Fatalf("%q came back as %q, want %q", item.Label, item.Accelerator, accelerator)
		}
	}
}

func TestCloseWindowFallbackAndExportModalCommandLock(t *testing.T) {
	t.Parallel()
	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	m := app.MainMenu()
	var closeWin *menu.MenuItem
	eachMenuItem(m, func(item *menu.MenuItem) {
		if item.Role == menu.RoleClose {
			closeWin = item
		}
	})
	if closeWin == nil {
		t.Fatal("missing RoleClose menu item")
	}
	closeSheet := m.ItemByID(string(keymap.ClosePage))
	if closeSheet == nil {
		t.Fatal("missing ClosePage menu item")
	}

	// On Desk: ClosePage is active with its key, RoleClose yields.
	app.Shell.ShowDesk()
	app.syncMenu()
	if closeSheet.Accelerator == "" || closeWin.Accelerator != "" {
		t.Fatalf("on desk: closeSheet=%q closeWin=%q", closeSheet.Accelerator, closeWin.Accelerator)
	}

	// On Field: ClosePage yields, RoleClose takes CmdOrCtrl+W.
	app.Shell.ShowField()
	app.syncMenu()
	if closeSheet.Accelerator != "" || closeWin.Accelerator == "" {
		t.Fatalf("on field: closeSheet=%q closeWin=%q", closeSheet.Accelerator, closeWin.Accelerator)
	}

	// While exportWindow is present, background document/library commands disable.
	app.Shell.ShowDesk()
	app.exportWindow = &etch.Window{}
	app.syncMenu()
	for _, id := range []keymap.CommandID{keymap.NewPage, keymap.ClosePage, keymap.Trash, keymap.Export} {
		if app.commandState(id, "").Enabled {
			t.Fatalf("command %s remained enabled while modal exportWindow was open", id)
		}
	}
}

func chordFor(t *testing.T, app *AppState, command keymap.CommandID) keymap.Chord {
	t.Helper()
	chord, ok := app.Product.Keymap.ChordFor(command)
	if !ok {
		t.Fatalf("%s has no key", command)
	}
	return chord
}

func TestNonDarwinMenusAndShortcutsExposeSettingsShortcutsQuit(t *testing.T) {
	t.Parallel()
	for _, goos := range []string{"linux", "windows"} {
		t.Run(goos, func(t *testing.T) {
			t.Parallel()
			app, err := NewAppState()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = app.Close() }()

			m := app.mainMenuFor(goos)
			for _, top := range m.Items() {
				if top.Role == menu.RoleAppMenu || top.Role == menu.RoleHelp {
					t.Fatalf("%s top-level menu uses mac-only hidden role %q", goos, top.Role)
				}
			}

			settingsItem := m.ItemByID(string(keymap.Settings))
			if !menuItemVisibleFor(m, settingsItem, goos) {
				t.Fatalf("%s: Settings menu item is missing or hidden: %#v", goos, settingsItem)
			}
			shortcutsItem := m.ItemByID(string(keymap.Shortcuts))
			if !menuItemVisibleFor(m, shortcutsItem, goos) {
				t.Fatalf("%s: Shortcuts menu item is missing or hidden: %#v", goos, shortcutsItem)
			}
			var quitItem *menu.MenuItem
			eachMenuItem(m, func(item *menu.MenuItem) {
				if item.Role == menu.RoleQuit {
					quitItem = item
				}
			})
			if !menuItemVisibleFor(m, quitItem, goos) {
				t.Fatalf("%s: Quit menu item is missing or hidden: %#v", goos, quitItem)
			}

			// If a menu item becomes hidden, windowShortcuts must not skip its chord.
			settingsItem.Hidden = true
			if app.menuHandlesPrimaryKey(goos, keymap.Settings) {
				t.Fatalf("%s: hidden Settings item reported as handled by native menu", goos)
			}
			app.shortcutMap = nil
			foundHiddenSettings := false
			for _, sc := range app.windowShortcutsFor(goos) {
				if sc.command == keymap.Settings {
					foundHiddenSettings = true
					break
				}
			}
			if !foundHiddenSettings {
				t.Fatalf("%s: windowShortcuts skipped hidden Settings command", goos)
			}
			settingsItem.Hidden = false
			app.shortcutMap = nil

			if goos == "linux" {
				// Linux has no-op native app menus, so windowShortcuts must register
				// Settings and Shortcuts directly, and pressedCommands must handle Ctrl+Q.
				hasCmd := map[keymap.CommandID]bool{}
				for _, sc := range app.windowShortcutsFor("linux") {
					hasCmd[sc.command] = true
				}
				for _, want := range []keymap.CommandID{keymap.Settings, keymap.Shortcuts, keymap.NewPage} {
					if !hasCmd[want] {
						t.Fatalf("linux windowShortcuts missing %s", want)
					}
				}
				if mods, key, ok := keymap.Native(chordFor(t, app, keymap.Settings), keymap.PlatformOther); !ok ||
					!app.pressedCommandsFor("linux", nil, &ui.InputEvent{Kind: ui.EventKeyDown, Mods: mods, Key: key}) {
					t.Fatal("linux pressedCommands did not handle Settings shortcut")
				}
				if !app.Shell.InSettings() {
					t.Fatal("linux Settings shortcut did not open Settings")
				}
				if mods, key, ok := keymap.Native(chordFor(t, app, keymap.Shortcuts), keymap.PlatformOther); !ok ||
					!app.pressedCommandsFor("linux", nil, &ui.InputEvent{Kind: ui.EventKeyDown, Mods: mods, Key: key}) {
					t.Fatal("linux pressedCommands did not handle Shortcuts shortcut")
				}
				quitCalled := false
				app.quitFn = func() { quitCalled = true }
				if !app.pressedCommandsFor("linux", nil, &ui.InputEvent{Kind: ui.EventKeyDown, Mods: input.ModCtrl, Key: input.KeyQ}) || !quitCalled {
					t.Fatal("linux pressedCommands did not handle Ctrl+Q Quit")
				}
				// On Field, Ctrl+W closes the window; F11 toggles fullscreen.
				app.Shell.ShowField()
				closeWinCalled := false
				app.closeWindowFn = func() { closeWinCalled = true }
				if !app.pressedCommandsFor("linux", nil, &ui.InputEvent{Kind: ui.EventKeyDown, Mods: input.ModCtrl, Key: input.KeyW}) || !closeWinCalled {
					t.Fatal("linux pressedCommands did not handle Ctrl+W close window on Field")
				}
				fullScreenCalled := false
				app.toggleFullScreenFn = func() { fullScreenCalled = true }
				if !app.pressedCommandsFor("linux", nil, &ui.InputEvent{Kind: ui.EventKeyDown, Key: input.KeyF11}) || !fullScreenCalled {
					t.Fatal("linux pressedCommands did not handle F11 toggle fullscreen")
				}
			}
		})
	}
}

func TestWindowsMenuExcludesWindowMenuAlignsRedoAndInvalidatesShortcuts(t *testing.T) {
	t.Parallel()
	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = app.Close() }()

	m := app.mainMenuFor("windows")
	for _, top := range m.Items() {
		if top.Role == menu.RoleWindowMenu {
			t.Fatal("windows menu must not include RoleWindowMenu")
		}
	}
	if !isMacOnlyRole(menu.RoleWindowMenu) {
		t.Fatal("RoleWindowMenu must be treated as mac-only")
	}
	var pastePlain *menu.MenuItem
	eachMenuItem(m, func(item *menu.MenuItem) {
		if item.Role == menu.RolePasteAndMatchStyle {
			pastePlain = item
		}
	})
	if pastePlain == nil || !menuItemVisibleFor(m, pastePlain, "windows") || pastePlain.Accelerator != "Ctrl+Shift+V" {
		t.Fatalf("windows RolePasteAndMatchStyle = %#v, want visible with Ctrl+Shift+V", pastePlain)
	}

	// On Field on Windows, fieldRedo advertises Ctrl+Y (matching Etch RoleRedo).
	app.Shell.ShowField()
	app.syncMenu()
	if got := app.redoItem.Accelerator; got != "Ctrl+Y" {
		t.Fatalf("windows fieldRedo accelerator = %q, want %q", got, "Ctrl+Y")
	}

	// On Field, ClosePage is hidden so windowShortcutsFor("windows") includes it,
	// whereas after switching to Desk and syncMenu(), ClosePage becomes visible and
	// windowShortcutsFor("windows") must invalidate automatically.
	hasClosePage := func(list []globalShortcut) bool {
		for _, sc := range list {
			if sc.command == keymap.ClosePage {
				return true
			}
		}
		return false
	}
	if !hasClosePage(app.windowShortcutsFor("windows")) {
		t.Fatal("expected ClosePage in windowShortcutsFor on Field when menu item is hidden")
	}
	app.Shell.ShowDesk()
	app.syncMenu()
	if hasClosePage(app.windowShortcutsFor("windows")) {
		t.Fatal("stale ClosePage remained in windowShortcutsFor after switching to Desk")
	}

	// While recording a shortcut, windowShortcutsFor must stay empty and never leak.
	app.Settings.Recording(true)
	if got := app.windowShortcutsFor("windows"); len(got) != 0 {
		t.Fatalf("windowShortcutsFor returned %d shortcuts while recording", len(got))
	}
	app.Settings.Recording(false)
	if got := app.windowShortcutsFor("windows"); len(got) == 0 {
		t.Fatal("windowShortcutsFor did not restore shortcuts after recording ended")
	}
}

func TestLinuxMenuIncludesPasteAndMatchStyle(t *testing.T) {
	t.Parallel()
	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = app.Close() }()

	m := app.mainMenuFor("linux")
	var pastePlain *menu.MenuItem
	eachMenuItem(m, func(item *menu.MenuItem) {
		if item.Role == menu.RolePasteAndMatchStyle {
			pastePlain = item
		}
	})
	if pastePlain == nil || !menuItemVisibleFor(m, pastePlain, "linux") || pastePlain.Accelerator != "Ctrl+Shift+V" {
		t.Fatalf("linux RolePasteAndMatchStyle = %#v, want visible with Ctrl+Shift+V", pastePlain)
	}
}

func TestMenuClickReopensMainWindowWhenNilUnlessClosing(t *testing.T) {
	t.Parallel()
	app, err := OpenAppState(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = app.Close() }()
	app.uiReady.Store(true)

	var order []string
	click := app.menuClickWith(func() error {
		order = append(order, "showMain")
		return nil
	}, func() {
		order = append(order, "action")
	})
	click(nil, nil)
	if len(order) != 2 || order[0] != "showMain" || order[1] != "action" {
		t.Fatalf("order = %v, want [showMain action]", order)
	}

	// Reopen errors are surfaced as a notice.
	reopenErr := errors.New("window creation failed")
	app.menuClickWith(func() error { return reopenErr }, func() {})(nil, nil)
	var sawErr bool
	for _, change := range app.Notices.take() {
		if change.notice.Kind == NoticeError && change.notice.Title == locales.CouldntRunCommand() {
			sawErr = true
		}
	}
	if !sawErr {
		t.Fatal("expected error notice when menuClick fails to reopen main window")
	}

	// While closing, menuClick must not attempt to reopen the main window.
	order = nil
	app.closing.Store(true)
	click(nil, nil)
	if len(order) != 1 || order[0] != "action" {
		t.Fatalf("closing order = %v, want [action]", order)
	}
}
