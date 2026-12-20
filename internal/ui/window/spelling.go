package window

import (
	"github.com/caelyreth/incipit/internal/app/keymap"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/editor/policies/spelling"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/sys/menu"
	sysspelling "ekesti.dev/etch/sys/spelling"
)

// systemSpelling adapts the host OS spelling checker to the spelling policy.
type systemSpelling struct{}

func (systemSpelling) Check(text string, grammar bool) []spelling.Issue {
	found := sysspelling.Check(text, grammar)
	if len(found) == 0 {
		return nil
	}
	out := make([]spelling.Issue, len(found))
	for i, is := range found {
		out[i] = spelling.Issue{From: is.From, To: is.To, Grammar: is.Grammar}
	}
	return out
}

func (systemSpelling) Correction(text string, from, to int) string {
	return sysspelling.Correction(text, from, to)
}

func spellingAvailable() bool { return sysspelling.Available() }

// spellingGuesses are the system's corrections for bytes [from:to] of text,
// where it checks spelling.
func spellingGuesses(text string, from, to int) []string {
	return sysspelling.Guesses(text, from, to)
}

func spellingPredict(text string, at int, cb func(string)) {
	sysspelling.Predict(text, at, cb)
}

// useSystemSpelling attaches the system spellchecker when available, before any
// program is compiled.
func useSystemSpelling() {
	if sysspelling.Available() {
		spelling.Use(systemSpelling{})
	}
}

// The spelling options Edit › Spelling and Grammar turns on and off, as
// the system's apps keep them there; Settings shows them too.
var (
	checkSpellingKey   = policy.EnabledKey(spelling.ID)
	checkGrammarKey    = spelling.ID + ".grammar"
	correctSpellingKey = spelling.ID + ".correct"
	predictSpellingKey = spelling.ID + ".predict"
)

// spellingMenu returns Edit's Spelling and Grammar submenu when supported.
func (a *AppState) spellingMenu(command func(keymap.CommandID) *menu.MenuItem) []*menu.MenuItem {
	if !sysspelling.Available() {
		return nil
	}
	return []*menu.MenuItem{menu.Separator(), {
		Label: locales.MenuSpelling(),
		Submenu: []*menu.MenuItem{
			command(keymap.CheckSpelling),
			command(keymap.CheckGrammar),
			command(keymap.CorrectSpelling),
			command(keymap.PredictSpelling),
		},
	}}
}

// optionOn is whether a policy's bool option is on, its default where
// the person has not set it.
func (a *AppState) optionOn(key string) bool {
	if v, ok := a.Product.Policy[key].(bool); ok {
		return v
	}
	for _, p := range a.Product.Program.Catalog().Policies {
		for _, o := range p.Options {
			if o.Key == key {
				on, _ := o.Default.(bool)
				return on
			}
		}
	}
	return false
}

// toggleOption turns a policy's bool option over, as Settings does.
func (a *AppState) toggleOption(key string) {
	a.Settings.Apply(appsettings.SetOption(key, !a.optionOn(key)))
}
