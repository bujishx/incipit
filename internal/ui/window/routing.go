package window

import (
	"errors"
	"fmt"
	"runtime"
	"slices"

	"github.com/caelyreth/incipit/internal/app/keymap"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/ui/shell"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/sys/spelling"
	"github.com/ekesti/etch/ui"
)

// ErrUnknownCommand reports a command the window does not answer.
var ErrUnknownCommand = errors.New("window: unknown command")

type hostHandler func(*AppState)

// hostHandlers runs each command the window answers itself, as a visible
// control for it does. Each acts on the scene in front: a key never
// changes what the person cannot see (commandState says when it can).
var hostHandlers = map[keymap.CommandID]hostHandler{
	keymap.NewPage: func(a *AppState) {
		a.newSheet()
		a.Shell.ShowDesk()
	},
	keymap.NextPage:     func(a *AppState) { a.navigatePage(true) },
	keymap.PreviousPage: func(a *AppState) { a.navigatePage(false) },
	keymap.ClosePage:    func(a *AppState) { a.closeActive() },
	keymap.CloseOthers:  func(a *AppState) { a.Shell.CloseOthers() },
	keymap.SplitPage:    func(a *AppState) { a.splitActive() },
	keymap.FormatTools: func(a *AppState) {
		if el := a.pageElement(); el != nil && a.Shell.OnDesk() {
			el.ToggleSelectionTools()
		}
	},
	keymap.FindPage: func(a *AppState) { a.findPage() },
	keymap.Export: func(a *AppState) {
		if id, ok := a.Shell.ExportSubject(); ok {
			a.Export(id)
		}
	},
	keymap.SheetInfo: func(a *AppState) { a.Shell.ToggleInfo() },
	keymap.FindInSheet: func(a *AppState) {
		if !a.Shell.OnDesk() {
			a.findPage()
			return
		}
		a.findInSheet()
	},
	keymap.Typewriter: func(a *AppState) {
		a.togglePresentation(appsettings.PresentationTypewriter, a.Shell.Typewriter)
	},
	keymap.Motion: func(a *AppState) {
		a.setPresentation(appsettings.PresentationMotion, !a.Product.Presentation.Motion)
	},
	keymap.Field:        func(a *AppState) { a.Shell.ToggleField() },
	keymap.Commands:     func(a *AppState) { a.Shell.SearchCommands() },
	keymap.Settings:     func(a *AppState) { a.Shell.ShowSettings() },
	keymap.Shortcuts:    func(a *AppState) { a.Shell.ShowShortcuts() },
	keymap.CheckUpdates: func(a *AppState) { a.checkForUpdates() },

	keymap.CheckSpelling:   func(a *AppState) { a.toggleOption(checkSpellingKey) },
	keymap.CheckGrammar:    func(a *AppState) { a.toggleOption(checkGrammarKey) },
	keymap.CorrectSpelling: func(a *AppState) { a.toggleOption(correctSpellingKey) },
	keymap.PredictSpelling: func(a *AppState) { a.toggleOption(predictSpellingKey) },
}

func init() {
	// The field answers its own verbs (shell.Verb).
	for _, id := range verbCommands {
		hostHandlers[id] = func(a *AppState) { a.Shell.DoVerb(string(id)) }
	}
}

// verbCommands are the commands the field answers.
var verbCommands = [...]keymap.CommandID{
	keymap.NewGroup, keymap.Duplicate, keymap.Rename, keymap.Pin, keymap.Trash, keymap.EmptyTrash,
	keymap.ViewList, keymap.Back, keymap.Forward, keymap.Home, keymap.ShowTrash,
}

// commandState is how a command stands now, as the menu bar shows it:
// what it is called, whether it can be done in the scene in front, and
// whether it is on. The keymap's label stands where the command says
// nothing of its own.
func (a *AppState) commandState(id keymap.CommandID, label string) shell.VerbState {
	sh := a.Shell
	desk := sh.OnDesk()
	open := len(sh.Open)
	state := shell.VerbState{Label: label, Enabled: true}
	declared, _ := a.Product.Keymap.Command(id)
	switch {
	case slices.Contains(verbCommands[:], id):
		state = sh.Verb(string(id))
		if declared.Scope == keymap.ScopeLibrary && desk {
			state.Enabled = false
		}
	case id == keymap.ClosePage, id == keymap.SplitPage, id == keymap.FormatTools:
		state.Enabled = desk
	case id == keymap.CloseOthers, id == keymap.NextPage, id == keymap.PreviousPage:
		state.Enabled = desk && open > 1
	case id == keymap.Field:
		state.Label = map[bool]string{true: locales.CommandShowField(), false: locales.ShowDesk()}[desk]
		state.Enabled = desk || open > 0
	case id == keymap.Export:
		_, state.Enabled = sh.ExportSubject()
		state.Enabled = state.Enabled && a.exporting == nil
	case id == keymap.SheetInfo:
		_, state.Enabled = sh.InfoSubject()
	case id == keymap.Typewriter:
		state.Checked = a.Product.Presentation.Typewriter
	case id == keymap.Motion:
		state.Checked = a.Product.Presentation.Motion
	case id == keymap.CheckSpelling:
		state.Checked = a.optionOn(checkSpellingKey)
		state.Enabled = spelling.Available()
	case id == keymap.CheckGrammar:
		state.Checked = a.optionOn(checkGrammarKey)
		state.Enabled = spelling.Available() && a.optionOn(checkSpellingKey)
	case id == keymap.CorrectSpelling:
		state.Checked = a.optionOn(correctSpellingKey)
		state.Enabled = spelling.Available() && a.optionOn(checkSpellingKey)
	case id == keymap.PredictSpelling:
		state.Checked = a.optionOn(predictSpellingKey)
		state.Enabled = spelling.Available() && a.optionOn(checkSpellingKey)
	}
	// A sheet's information shown, its own command alone puts it away.
	if a.exportWindow != nil || sh.InfoShown() && id != keymap.SheetInfo {
		state.Enabled = false
	}
	return state
}

// routeCommand is the common menu, pill and keyboard entry point.
func (a *AppState) routeCommand(command keymap.CommandID) error {
	if a == nil {
		return fmt.Errorf("window: app state is unavailable")
	}
	handler, ok := hostHandlers[command]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownCommand, command)
	}
	handler(a)
	return nil
}

type globalShortcut struct {
	modifiers input.Modifiers
	key       input.Key
	command   keymap.CommandID
}

func keymapPlatformFor(goos string) keymap.Platform {
	if goos == "darwin" {
		return keymap.PlatformDarwin
	}
	return keymap.PlatformOther
}

func (a *AppState) windowShortcuts() []globalShortcut {
	return a.windowShortcutsFor(runtime.GOOS)
}

func (a *AppState) windowShortcutsFor(goos string) []globalShortcut {
	if a.recording {
		return nil
	}
	km := a.Product.Keymap
	desk := a.Shell != nil && a.Shell.OnDesk() && a.exportWindow == nil
	vis := a.menuVisibilitySig(goos)
	if km != nil && km == a.shortcutMap && goos == a.shortcutOS &&
		a.menu == a.shortcutMenu && desk == a.shortcutDesk && !a.shortcutRecording && vis == a.shortcutVis {
		return a.shortcuts
	}
	a.shortcutMap = km
	a.shortcutOS = goos
	a.shortcutMenu = a.menu
	a.shortcutDesk = desk
	a.shortcutRecording = a.recording
	a.shortcutVis = vis
	a.shortcuts = a.shortcuts[:0]
	if km == nil {
		return nil
	}
	platform := keymapPlatformFor(goos)
	for _, chord := range km.Chords() {
		for _, command := range km.CommandsFor(chord) {
			declared, _ := km.Command(command)
			if declared.Scope == keymap.ScopeEditing {
				continue
			}
			if primary, ok := km.ChordFor(command); a.menuHandlesPrimaryKey(goos, command) && ok && chord == primary {
				continue
			}
			modifiers, key, ok := keymap.Native(chord, platform)
			if ok {
				a.shortcuts = append(a.shortcuts, globalShortcut{modifiers: modifiers, key: key, command: command})
			}
		}
	}
	return a.shortcuts
}

// menuVisibilitySig captures which command items are currently handled by the
// native menu bar on goos so windowShortcutsFor invalidates whenever any
// menu item's visibility changes.
func (a *AppState) menuVisibilitySig(goos string) uint64 {
	if a == nil || a.menu == nil {
		return 0
	}
	var sig uint64 = 1
	for id := range a.menuItems {
		if a.menuHandlesPrimaryKey(goos, id) {
			// Order-independent FNV-1a hash XOR so map iteration order is irrelevant.
			var h uint64 = 14695981039346656037
			for i := 0; i < len(id); i++ {
				h ^= uint64(id[i])
				h *= 1099511628211
			}
			sig ^= h
		}
	}
	return sig
}

// pressedCommands runs the commands whose keys were pressed in the main
// window. A command a visible native menu item carries takes its key through
// the menu, so it is not heard twice; an editing command is the page's, which
// hears its key itself.
func (a *AppState) pressedCommands(c *ui.Ctx, ev *ui.InputEvent) bool {
	return a.pressedCommandsFor(runtime.GOOS, c, ev)
}

func (a *AppState) pressedCommandsFor(goos string, c *ui.Ctx, ev *ui.InputEvent) bool {
	if ev == nil || ev.Kind != ui.EventKeyDown || ev.Repeat || a.recording {
		return false
	}
	mods := ev.Mods & (input.ModCtrl | input.ModAlt | input.ModShift | input.ModSuper)
	// When the platform has no application menu bar (!menu.AppMenuSupported()),
	// standard system-role window accelerators must be answered directly here.
	if !appMenuSupportedFor(goos) {
		if mods == input.ModCtrl && ev.Key == input.KeyQ {
			if a.quitFn != nil {
				a.quitFn()
			} else {
				etch.App.Quit()
			}
			return true
		}
		desk := a.Shell != nil && a.Shell.OnDesk() && a.exportWindow == nil
		if !desk && a.exportWindow == nil && mods == input.ModCtrl && ev.Key == input.KeyW {
			if a.closeWindowFn != nil {
				a.closeWindowFn()
			} else if a.mainWindow != nil && !a.mainWindow.IsDestroyed() {
				a.mainWindow.Close()
			}
			return true
		}
		if mods == 0 && ev.Key == input.KeyF11 {
			if a.toggleFullScreenFn != nil {
				a.toggleFullScreenFn()
			} else if a.mainWindow != nil && !a.mainWindow.IsDestroyed() {
				a.mainWindow.ToggleFullScreen()
			}
			return true
		}
	}
	for _, sc := range a.windowShortcutsFor(goos) {
		if !a.commandState(sc.command, "").Enabled {
			continue
		}
		if sc.key == ev.Key && sc.modifiers == mods {
			if err := a.routeCommand(sc.command); err != nil {
				a.fail(locales.CouldntRunCommand(), err)
			}
			a.bump()
			return true
		}
	}
	return false
}
