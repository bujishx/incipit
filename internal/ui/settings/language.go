package settings

import (
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/i18n"
	"ekesti.dev/etch/ui"
)

// languageRows draws the Language section row and radio choices in the Interface
// card: System first, followed by each language the app supports by its autonym.
func (s *State) languageRows(c *ui.Ctx, semantic theme.Theme) {
	scale := s.Theme.UIFontSize
	components.SettingRow{Label: locales.Language(), Description: locales.LanguageDescription(), Last: true}.View(c, semantic)
	ui.Col(c).W(ui.Pct(1)).MinW(ui.Px(0)).Pad(ui.Edge{Bottom: theme.Space08.DIPs(scale)}).Body(func() {
		s.choiceView(c, semantic, s.languageOption("", locales.LanguageSystem(), locales.LanguageSystemNote()))
		for _, tag := range s.Languages {
			s.choiceView(c, semantic, s.languageOption(tag, i18n.Autonym(tag), ""))
		}
	})
}

func (s *State) languageOption(tag, label, note string) choiceOption {
	return choiceOption{
		key:    "language-" + tag,
		label:  label,
		note:   note,
		chosen: i18n.Normalize(s.Language) == i18n.Normalize(tag),
		choose: func() {
			if s.SetLanguage != nil {
				s.SetLanguage(tag)
			}
		},
	}
}
