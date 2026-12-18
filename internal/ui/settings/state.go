// Package settings draws the app's settings, from declarative settings
// data, as sections the field shows as cards (view.go). Validation stays
// in the application layer.
package settings

import (
	"sync/atomic"

	"github.com/caelyreth/incipit/internal/app/keymap"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/app/themes"
	appupdater "github.com/caelyreth/incipit/internal/app/updater"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/ekesti/etch/ui"
)

// FontFamily describes one installed or bundled font family available to pick.
type FontFamily struct {
	Name       string
	Registered bool
	Monospaced bool
}

type State struct {
	// Query is the words the sections are found by, as last drawn.
	Query string
	// Key is the shortcut the query's $key names, spelled as the Keymap
	// spells it: the actions it finds are those it runs.
	Key   string
	Data  appsettings.Data
	Theme theme.Settings
	// Appearance is the theme mode chosen, System among them, which Theme shows
	// resolved.
	Appearance appsettings.ThemeChoice
	// Languages are the application's supported language tags, Language the
	// chosen override ("" for System), and SetLanguage changes it.
	Languages   []string
	Language    string
	SetLanguage func(string)
	Apply       func(appsettings.Change)
	// Themes are all available color schemes (built-in and custom) and any
	// load issues found in the custom themes folder.
	Themes           []themes.Entry
	ThemeIssues      []themes.LoadIssue
	ImportTheme      func()
	OpenThemesFolder func()
	ExportTheme      func(id string)
	RemoveTheme      func(id string)

	// Recording hears when a shortcut recording starts and ends, so the
	// host can stand its menu's keys down meanwhile. Reserved names what
	// keeps a key for itself, as a menu item of the system's, which no
	// action can be given.
	Recording func(bool)
	Reserved  func(keymap.Chord) (string, bool)
	// Find searches the settings for words, as a card that names another
	// asks to show it.
	Find    func(words string)
	Animate bool
	// Fonts are the downloadable faces for Latin, Chinese and Japanese, and
	// Font does what the Typeface section asks of one. SystemFonts lists the
	// available font families (app-registered and system-installed) for the
	// prose font picker.
	Fonts       []FontRow
	Font        func(id string, act FontAct)
	SystemFonts []FontFamily

	// Notebook holds the active notebook location, verified backups, and
	// user actions for revealing, relocating, or restoring a backup.
	NotebookRoot   string
	PendingRoot    string
	Backups        []BackupOption
	RevealNotebook func()
	ChangeNotebook func()
	RestoreBackup  func(BackupOption)

	// Updates holds the current updater state and callbacks wired to the
	// background updater service.
	Updates                appupdater.Snapshot
	UpdateCheck            func()
	UpdateDownload         func()
	UpdateCancel           func()
	UpdateSkip             func()
	UpdateRestart          func()
	UpdateSetAutoChecks    func(bool)
	UpdateSetAutoDownloads func(bool)
	UpdateSetChannel       func(string)
	UpdateOpenURL          func(string)

	// In any section, the command whose shortcut is being recorded and the
	// row or sentence it was started from, and a recorded shortcut another
	// command already holds, awaiting a decision there.
	keyEditing  keymap.CommandID
	keyHost     string
	keyReturn   string
	keyConflict *keyConflict
	// recorders is what each open or closing recorder shows, by host.
	recorders map[string]recorderView
	// reported is the recording last told to Recording.
	reported    bool
	fontPicker  fontPickerState
	themePicker themePickerState
	backupsOpen bool
	rev         atomic.Pointer[ui.State[uint64]]
}

// BackupOption describes one verified notebook backup selectable in Settings.
type BackupOption struct {
	Path string
	Date string
	Size string
}

type keyConflict struct {
	Command keymap.CommandID
	Target  keymap.Chord
	Owner   appsettings.Shortcut
	// Reserved marks a key the system keeps, which no action can take.
	Reserved bool
}

func New() *State {
	return &State{Theme: theme.DefaultSettings(), Animate: true}
}

func (s *State) apply(change appsettings.Change) {
	if s.Apply != nil {
		s.Apply(change)
	}
	s.Bump()
}

func (s *State) motion(c *ui.Ctx) bool {
	return s != nil && components.MotionEnabled(c, s.Animate)
}

func (s *State) stateRev() *ui.State[uint64] {
	if st := s.rev.Load(); st != nil {
		return st
	}
	st := ui.NewState(uint64(0))
	if s.rev.CompareAndSwap(nil, st) {
		return st
	}
	return s.rev.Load()
}

// Bump invalidates the reactive settings view state so setting changes redraw.
func (s *State) Bump() {
	if s == nil {
		return
	}
	if st := s.rev.Load(); st != nil {
		st.Touch()
	}
}

func mixColor(a, b ui.Color, t float32) ui.Color {
	return a.Mix(b, max(0, min(t, 1)))
}
