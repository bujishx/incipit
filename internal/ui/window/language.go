package window

import (
	"github.com/caelyreth/incipit/locales"
	syslocale "github.com/ekesti/etch/sys/locale"
	"github.com/ekesti/etch/sys/menu"
)

// chooseLanguage switches the active application language ("" follows System)
// and updates Settings state.
func (a *AppState) chooseLanguage(tag string) {
	a.language = tag
	syslocale.SetLocale(tag)
	a.refreshSettingsData()
}

// localeChanged rebuilds the menu bar, Settings data, and shell state after
// the active locale changes.
func (a *AppState) localeChanged() {
	a.language = syslocale.ChosenLocale()
	menu.SetAppMenu(a.MainMenu())
	a.syncMenu()
	a.Settings.Languages = locales.Languages()
	if a.updater != nil {
		a.updater.RefreshLocale()
	}
	a.refreshSettingsData()
	a.refreshShell()
	a.redraw()
}
