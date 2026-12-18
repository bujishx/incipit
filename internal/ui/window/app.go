package window

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/caelyreth/incipit/internal/app/fonts"
	"github.com/caelyreth/incipit/internal/app/storage"
	"github.com/caelyreth/incipit/internal/ui/onboarding"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch"
	"github.com/ekesti/etch/sys/dialog"
	syslocale "github.com/ekesti/etch/sys/locale"
	"github.com/ekesti/etch/sys/menu"
	"github.com/ekesti/etch/sys/paths"
	sysshell "github.com/ekesti/etch/sys/shell"
	systheme "github.com/ekesti/etch/sys/theme"
	"github.com/ekesti/etch/ui"
)

func Run() error {
	if os.Getenv(storage.HomeVariable) == "" {
		if ok, err := sysshell.RequestSingleInstanceLock(); err == nil && !ok {
			return nil
		}
	}
	useSystemSpelling()
	appFolders(runtime.GOOS)
	userData, _ := paths.Get(paths.UserData)
	logsDir, _ := paths.Get(paths.Logs)
	if logsDir == "" && userData != "" {
		logsDir = filepath.Join(userData, "Logs")
	}
	// Crash logs and stderr go to a local file before anything can panic,
	// rotated when it exceeds the limit.
	if path := keepLog(logsDir); path != "" {
		defer log.SetOutput(os.Stderr)
		log.Printf("Incipit %s started, logging to %s", etch.App.Version(), path)
	}
	var current *AppState
	// closeApp flushes pending writes and releases the store lock. Safe
	// to invoke from multiple shutdown hooks because AppState.Close is
	// idempotent.
	closeApp := func() {
		if current == nil {
			return
		}
		current.closing.Store(true)
		if err := current.Close(); err != nil {
			log.Printf("closing app cleanly: %v", err)
		}
	}
	defer closeApp()
	// If any closing hook fails (as quitting without saving) the user is
	// asked and may cancel the quit before it runs, unless the OS session
	// is ending (logout/restart/shutdown).
	etch.App.OnBeforeQuit(func(e *etch.QuitEvent) {
		if current == nil {
			return
		}
		beforeQuit(e, current.flushForQuit)
	})
	etch.App.OnWillQuit(func(*etch.QuitEvent) { closeApp() })
	root, chosen, locErr := notebookRoot(userData)
	var preopened *AppState
	var lost *onboarding.Lost
	switch {
	case locErr != nil:
		if root == "" {
			root = userData
		}
		lost = lostFromLocationError(root, locErr)
	case chosen:
		preopened, lost = openChosen(root, userData)
		if preopened != nil {
			systheme.SetSource(themeSource(preopened.Product.Appearance.Appearance))
		}
	}
	etch.App.WhenReady(func() {
		if preopened != nil {
			current = preopened
			if err := current.start(); err != nil {
				log.Printf("starting app: %v", err)
				_, _ = dialog.Message(dialog.MessageOptions{
					Type:    dialog.MessageError,
					Title:   locales.CouldntRunCommand(),
					Message: describeNotice(err),
				})
				etch.App.Quit()
			}
			return
		}
		offered := root
		if lost != nil {
			offered, _ = defaultRoot()
		}
		welcome(offered, userData, lost, func(app *AppState) { current = app })
	})
	return etch.App.Run()
}

// beforeQuit runs flush on user-initiated quits and cancels if it fails, while
// skipping interactive prompts when the OS is ending the session.
func beforeQuit(e *etch.QuitEvent, flush func() bool) {
	if e == nil || e.SessionEnding || flush == nil {
		return
	}
	if !flush() {
		e.PreventDefault()
	}
}

// appFolders names the app's data, cache and logs folders in lowercase
// on Linux, in the user's config and cache folders (XDG); on macOS and
// Windows Etch's defaults already match the app's own.
func appFolders(goos string) {
	if goos != "linux" {
		return
	}
	const name = "incipit"
	if config, err := os.UserConfigDir(); err == nil {
		data := filepath.Join(config, name)
		paths.Set(paths.UserData, data)
		paths.Set(paths.Logs, filepath.Join(data, "logs"))
	}
	if dir, err := os.UserCacheDir(); err == nil {
		paths.Set(paths.Cache, filepath.Join(dir, name))
	}
}

func lostFromLocationError(root string, err error) *onboarding.Lost {
	reason := ""
	if err != nil {
		reason = describeNotice(err)
	}
	return &onboarding.Lost{Root: root, Reason: reason}
}

func notebookRoot(userData string) (string, bool, error) {
	if os.Getenv(storage.HomeVariable) != "" {
		root, err := storage.Root("", runtime.GOOS)
		return root, true, err
	}
	root, ok, err := storage.ChosenRoot(userData)
	if err != nil {
		log.Printf("reading where the notebook is: %v", err)
		fallback, _ := defaultRoot()
		return fallback, false, err
	}
	if ok {
		return root, true, nil
	}
	root, err = defaultRoot()
	return root, false, err
}

// defaultRoot is the folder the walkthrough offers for a notebook.
func defaultRoot() (string, error) {
	base, _ := notebookBase(runtime.GOOS)
	return storage.Root(base, runtime.GOOS)
}

// openChosen opens the notebook kept at root, when it was chosen and is
// still what it holds. Returned nil with no lost, the folder it pointed
// to had gone or would not open, and the caller asks where to look
// instead.
func openChosen(root, userData string) (*AppState, *onboarding.Lost) {
	if os.Getenv(storage.HomeVariable) == "" && !storage.Holds(root) {
		return nil, &onboarding.Lost{Root: root}
	}
	app, err := openApp(root, userData)
	if err != nil {
		log.Printf("opening the notebook in %s: %v", root, err)
		return nil, &onboarding.Lost{Root: root, Reason: err.Error()}
	}
	return app, nil
}

// openApp opens the notebook in root, with the fonts kept in userData.
func openApp(root, userData string) (*AppState, error) {
	store, err := storage.Open(root)
	if err != nil {
		return nil, fmt.Errorf("opening the notebook in %s: %w", root, err)
	}
	app, err := OpenAppState(store)
	if err != nil {
		_ = store.Close()
		return nil, err
	}
	app.userDataDir = userData
	if dir, err := fonts.Dir(userData); err == nil {
		app.useFonts(openFonts(dir))
	} else {
		log.Printf("fonts folder: %v", err)
		if app.Notices != nil {
			app.Notices.Post(Notice{
				ID:          "fonts.dir",
				Kind:        NoticeWarning,
				Title:       locales.FontsFolderUnavailable(),
				Description: err.Error(),
			})
		}
	}
	if userData != "" {
		app.useThemes(openThemes(filepath.Join(userData, "themes")))
	}
	app.useUpdater(userData)
	return app, nil
}

// start shows the main window, once the app is ready, and follows the
// system from then on.
func (a *AppState) start() error {
	a.language = syslocale.ChosenLocale()
	systheme.SetSource(themeSource(a.Product.Appearance.Appearance))
	if err := a.showMain(); err != nil {
		return err
	}
	a.uiReady.Store(true)
	a.followSystem()
	syslocale.OnLocaleChanged(func(string) { a.localeChanged() })
	menu.SetAppMenu(a.MainMenu())
	a.Notices.SetWake(a.wake)
	if a.finder != nil {
		a.finder.SetWake(a.wake)
	}
	if a.updater != nil {
		a.updater.Start()
	}
	sysshell.OnSecondInstance(func([]string, string) {
		if !a.closing.Load() {
			if err := a.showMain(); err != nil {
				a.fail(locales.CouldntRunCommand(), err)
			}
		}
	})
	// On macOS Incipit keeps running with its window closed, as Mac
	// apps do, and opens it again from the Dock; elsewhere closing it
	// quits.
	if runtime.GOOS == "darwin" {
		etch.App.OnWindowAllClosed(func() {})
		etch.App.OnActivate(func(visible bool) {
			if !visible && !a.closing.Load() {
				if err := a.showMain(); err != nil {
					a.fail(locales.CouldntRunCommand(), err)
				}
			}
		})
	}
	return nil
}

// notebookBase returns the parent directory holding Incipit's notebook: the
// XDG data folder on Linux, and the user's Documents directory elsewhere.
func notebookBase(goos string) (string, error) {
	if goos == "linux" {
		return storage.XDGDataHome()
	}
	return paths.Get(paths.Documents)
}

// showMain brings the main window forward, opening it again when it was
// closed.
func (a *AppState) showMain() error {
	if w := a.mainWindow; w != nil && !w.IsDestroyed() {
		w.Restore()
		w.Focus()
		return nil
	}
	view := ui.New(a.View)
	window, err := etch.NewWindow(etch.WindowOptions{
		Title:                "Incipit",
		Width:                1260,
		Height:               850,
		MinWidth:             760,
		MinHeight:            420,
		TitleBarStyle:        etch.TitleBarHidden,
		TrafficLightPosition: trafficLights(),
		StateKey:             "incipit.main",
		Content:              view.Content(),
		BackgroundColor:      colorHex(a.Shell.Settings.Semantic().Surface.Background),
	})
	if err != nil {
		log.Printf("opening main window: %v", err)
		return err
	}
	window.OnFocus(func() {
		if a.themes.store != nil {
			a.reloadThemes()
		}
		a.refreshShell()
	})
	window.OnBlur(func() {
		// A shortcut is recorded in the field: leaving the window ends
		// the recording, which gives the menu its keys back.
		a.Settings.StopRecording()
		a.redraw()
	})
	window.OnClose(func(e *etch.CloseEvent) {
		if a.closing.Load() || a.quitConfirmed {
			return
		}
		if a.exportingBusy() {
			e.PreventDefault()
			a.warnExportBusy(a.exportWindow)
			return
		}
		if runtime.GOOS != "darwin" && !a.flushForQuit() {
			e.PreventDefault()
			return
		}
		// Closed, the window draws no frame to tell it by.
		a.noteViewed(time.Now(), false)
	})
	window.OnClosed(func() {
		if a.mainWindow == window {
			if store := a.mainImageStore; store != nil {
				if a.shownPictures != nil {
					a.shownPictures.ReleaseStore(store)
				}
				if a.cardPictures != nil {
					a.cardPictures.ReleaseStore(store)
				}
			}
			a.mainImageStore = nil
			a.mainView = nil
			a.mainWindow = nil
		}
	})
	a.mainView = view
	a.mainWindow = window
	return nil
}

// flushForQuit attempts to persist pending edits and guard against active
// exports before quitting or closing the main window on non-macOS systems.
func (a *AppState) flushForQuit() bool {
	if a == nil || a.quitConfirmed {
		return true
	}
	if a.exportingBusy() {
		a.warnExportBusy(a.exportWindow)
		return false
	}
	if err := a.FlushPending(); err != nil {
		if a.Notices != nil && a.notebook != nil {
			a.Notices.Post(saveFailure(a.notebook.saver, err, a.Notices))
		}
		a.confirmQuitWithUnsaved(err)
		return false
	}
	return true
}

// redraw asks the app's open windows for a frame built anew. Main thread
// only: wake asks it from anywhere.
func (a *AppState) redraw() {
	a.bump()
	a.bumpExport()
	for _, w := range []*etch.Window{a.mainWindow, a.exportWindow} {
		if w != nil && !w.IsDestroyed() {
			w.Invalidate()
		}
	}
}

func (a *AppState) wake() {
	if a == nil || a.closing.Load() {
		return
	}
	etch.PostOnMain(func() {
		if !a.closing.Load() {
			a.redraw()
		}
	})
}

// onUI runs f on the UI thread and redraws the windows open then, at once
// without a window, as in tests. Skips scheduling once shutdown has begun
// so background workers closing on quit cannot deadlock against OnWillQuit.
func (a *AppState) onUI(f func()) {
	if a == nil || a.closing.Load() {
		return
	}
	if !a.uiReady.Load() {
		if a.onUIHook != nil {
			a.onUIHook(f)
			return
		}
		f()
		return
	}
	etch.PostOnMain(func() {
		if a.closing.Load() {
			return
		}
		f()
		a.redraw()
	})
}

func trafficLights() *etch.Point {
	return &etch.Point{X: int(theme.DefaultLayout.ChromeGutter), Y: 13}
}

func MustRun() {
	if err := Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func colorHex(c ui.Color) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("#%02x%02x%02x",
		uint8(max(0, min(255, int(r*255+0.5)))),
		uint8(max(0, min(255, int(g*255+0.5)))),
		uint8(max(0, min(255, int(b*255+0.5)))))
}
