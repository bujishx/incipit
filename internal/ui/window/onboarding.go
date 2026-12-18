package window

import (
	"log"
	"path/filepath"
	"runtime"

	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/app/storage"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/onboarding"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch"
	"github.com/ekesti/etch/sys/dialog"
	sysshell "github.com/ekesti/etch/sys/shell"
	systheme "github.com/ekesti/etch/sys/theme"
	"github.com/ekesti/etch/ui"
)

// The walkthrough's window opens at this size and grows no smaller: each
// page is laid out for at least this much room. It fits a 13-inch
// laptop's screen.
const (
	onboardingWidth     = 1200
	onboardingHeight    = 820
	onboardingMinWidth  = 860
	onboardingMinHeight = 620
)

// welcome opens the first launch's walkthrough in a window of its own,
// the notebook offered in defaultRoot; with lost, a notebook recorded
// that is not there, or would not open, it begins by saying so. Finished, it opens the notebook in
// the folder chosen, records that folder in userData, applies what was
// chosen through the settings as any change in Settings is, hands the app
// to opened and gives way to the main window. Closed before it finishes,
// nothing is kept, and the next launch begins it again: a lost notebook's
// record stands until another folder is chosen.
func welcome(defaultRoot, userData string, lost *onboarding.Lost, opened func(*AppState)) {
	var window *etch.Window
	var view *ui.View
	wakeWindow := func() {
		if window != nil && !window.IsDestroyed() {
			window.Invalidate()
		}
	}
	// A second launch brings the walkthrough forward while it runs.
	second := func() {}
	state := onboarding.New(defaultRoot, onboarding.Platform{Mac: runtime.GOOS == "darwin"}, onboarding.Host{
		Holds: storage.Holds,
		ChooseFolder: func(current string, chosen func(string)) {
			go func() {
				paths, err := dialog.Open(dialog.OpenOptions{
					Parent: window, Title: locales.OnboardingNotebookChoose(), DefaultPath: filepath.Dir(current),
					Directory: true, CreateDirectories: true, ButtonLabel: locales.ChooseFolder(),
				})
				if err != nil {
					_, _ = dialog.Message(dialog.MessageOptions{
						Parent:  window,
						Type:    dialog.MessageError,
						Title:   locales.CouldntOpenDialog(),
						Message: describeNotice(err),
					})
					return
				}
				if len(paths) == 0 {
					return
				}
				etch.RunOnMain(func() {
					if window == nil || window.IsDestroyed() {
						return
					}
					chosen(paths[0])
					wakeWindow()
				})
			}()
		},
		Backups: func(root string) []onboarding.Backup {
			raw, err := storage.ListBackups(root)
			if err != nil || len(raw) == 0 {
				return nil
			}
			out := make([]onboarding.Backup, 0, len(raw))
			for _, b := range raw {
				out = append(out, onboarding.Backup{
					Path: b.Path,
					Date: formatBackupTime(b.Taken),
					Size: components.Bytes(b.Size),
				})
			}
			return out
		},
		RestoreBackup: func(root string, backup onboarding.Backup, done func(bool, error)) {
			go func() {
				res, err := dialog.Message(dialog.MessageOptions{
					Parent:             window,
					Type:               dialog.MessageWarning,
					Title:              locales.RestoreBackupConfirmTitle(),
					Message:            locales.RestoreBackupConfirmMessage(backup.Date, backup.Size),
					Buttons:            []string{locales.Cancel(), locales.RestoreBackupConfirmAction()},
					DefaultButton:      0,
					CancelButton:       0,
					DestructiveButtons: []int{1},
				})
				if err != nil {
					etch.RunOnMain(func() {
						if window == nil || window.IsDestroyed() {
							return
						}
						done(false, err)
						wakeWindow()
					})
					return
				}
				if res.Button != 1 {
					etch.RunOnMain(func() {
						if window == nil || window.IsDestroyed() {
							return
						}
						done(false, nil)
						wakeWindow()
					})
					return
				}
				restoreErr := storage.RestoreBackup(root, backup.Path)
				etch.RunOnMain(func() {
					if window == nil || window.IsDestroyed() {
						return
					}
					done(restoreErr == nil, restoreErr)
					wakeWindow()
				})
			}()
		},
		SystemDark: systheme.SystemIsDark,
		Appearance: func(choice appsettings.ThemeChoice) {
			if window == nil || window.IsDestroyed() {
				return
			}
			systheme.SetSource(themeSource(choice))
			settings := theme.DefaultSettings()
			settings.Appearance = theme.Appearance(choice.Resolved(systheme.SystemIsDark()))
			_ = window.SetBackgroundColor(colorHex(settings.Semantic().Surface.Background))
		},
		FinishAsync: func(result onboarding.Result, done func(error)) {
			go func() {
				app, err := openApp(result.Root, userData)
				if err != nil {
					etch.RunOnMain(func() {
						if window == nil || window.IsDestroyed() {
							return
						}
						done(err)
						wakeWindow()
					})
					return
				}
				if err := storage.ChooseRoot(userData, result.Root); err != nil {
					_ = app.Close()
					etch.RunOnMain(func() {
						if window == nil || window.IsDestroyed() {
							return
						}
						done(err)
						wakeWindow()
					})
					return
				}
				etch.RunOnMain(func() {
					if window == nil || window.IsDestroyed() {
						_ = app.Close()
						return
					}
					for _, change := range result.Changes {
						app.Settings.Apply(change)
					}
					if err := app.start(); err != nil {
						_ = app.Close()
						done(err)
						wakeWindow()
						return
					}
					done(nil)
					second()
					opened(app)
					if !window.IsDestroyed() {
						window.Close()
					}
				})
			}()
		},
	})
	if lost != nil {
		state.Lost(*lost)
	}
	first := appsettings.DefaultAppearance().Appearance
	systheme.SetSource(themeSource(first))
	settings := theme.DefaultSettings()
	settings.Appearance = initialOnboardingAppearance(first, systheme.SystemIsDark())
	view = ui.New(state.View)
	var err error
	window, err = etch.NewWindow(etch.WindowOptions{
		Title:                locales.OnboardingTitle(),
		Width:                onboardingWidth,
		Height:               onboardingHeight,
		MinWidth:             onboardingMinWidth,
		MinHeight:            onboardingMinHeight,
		TitleBarStyle:        etch.TitleBarHidden,
		TrafficLightPosition: trafficLights(),
		Content:              view.Content(),
		BackgroundColor:      colorHex(settings.Semantic().Surface.Background),
	})
	if err != nil {
		log.Printf("opening onboarding window: %v", err)
		etch.App.Quit()
		return
	}
	second = sysshell.OnSecondInstance(func([]string, string) {
		if window != nil && !window.IsDestroyed() {
			window.Focus()
		}
	})
}

func initialOnboardingAppearance(choice appsettings.ThemeChoice, systemDark bool) theme.Appearance {
	return theme.Appearance(choice.Resolved(systemDark))
}
