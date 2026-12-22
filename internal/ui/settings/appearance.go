package settings

import (
	"runtime"
	"strconv"

	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/i18n"
	"ekesti.dev/etch/ui"
)

// sectionInfo is a section's key, which names it in every language, its
// title and description, and the words it is found by.
type sectionInfo struct {
	key, title, description, words string
}

// The Appearance sections' keys.
const (
	interfaceKey   = "interface"
	environmentKey = "environment"
)

func (s *State) interfaceInfo() sectionInfo {
	words := locales.Interface() + " " + locales.InterfaceKeywords() + " " + locales.Theme() + " " +
		s.themeSearchWords() + " " + locales.UiFontSize() + " " + locales.Language() + " " + locales.LanguageSystem()
	if runtime.GOOS == "darwin" {
		words += " " + locales.Menus() + " " + locales.MenusDescription()
	}
	for _, tag := range s.Languages {
		words += " " + i18n.Autonym(tag)
	}
	return sectionInfo{interfaceKey, locales.Interface(), locales.InterfaceDescription(), words}
}

// appearanceSections are the Appearance sections, with what each is found
// by: its title, description and rows.
func (s *State) appearanceSections() []sectionInfo {
	environment := locales.WritingEnvironment() + " " + locales.WritingEnvironmentKeywords() + " " +
		locales.HighlightEmphasis() + " " + locales.HighlightEmphasisDescription() + " " +
		locales.CaretMotion() + " " + locales.CaretMotionDescription()
	for _, setting := range s.Data.Appearance {
		environment += " " + setting.Label + " " + setting.Description
	}
	return []sectionInfo{
		s.interfaceInfo(),
		{environmentKey, locales.WritingEnvironment(), locales.WritingEnvironmentDescription(), environment},
		s.typefaceInfo(),
	}
}

// appearanceSection draws the Appearance section sec.
func (s *State) appearanceSection(c *ui.Ctx, semantic theme.Theme, sec Section) {
	switch sec.Key {
	case interfaceKey:
		s.section(c, semantic, sec, func() {
			s.themeRows(c, semantic)
			components.SettingRow{
				Label:       locales.UiFontSize(),
				Description: locales.UiFontSizeDescription(),
				Control: func() {
					s.fontStepper(c, semantic, true)
				},
			}.View(c, semantic)
			if runtime.GOOS == "darwin" {
				s.menusRow(c, semantic)
			}
			s.languageRows(c, semantic)
		})
	case typefaceKey:
		s.typefaceSection(c, semantic, sec)
	case environmentKey:
		s.section(c, semantic, sec, func() {
			components.SettingRow{
				Label:       locales.DocumentTextSize(),
				Description: locales.DocumentTextSizeDescription(),
				Control: func() {
					s.fontStepper(c, semantic, false)
				},
			}.View(c, semantic)
			components.SettingRow{
				Label:       locales.Spacing(),
				Description: locales.SpacingDescription(),
				Control: func() {
					s.spacingStepper(c, semantic)
				},
			}.View(c, semantic)
			for _, setting := range s.Data.Appearance {
				setting := setting
				components.SettingRow{
					Label: setting.Label, Description: setting.Description,
					Control: func() {
						components.Switch{
							Key: setting.Selector, Label: setting.Label,
							Selected: setting.Value, Animate: s.motion(c),
							Action: func(value bool) {
								s.apply(appsettings.SetPresentation(setting.Mode, value))
							},
						}.View(c, semantic)
					},
				}.View(c, semantic)
			}
			s.highlightEmphasisRow(c, semantic)
			s.caretMotionRow(c, semantic)
		})
	}
}

// highlightEmphasisRow toggles whether bold and italic text are tinted with
// a soft highlight or drawn in plain weight and italics.
func (s *State) highlightEmphasisRow(c *ui.Ctx, semantic theme.Theme) {
	components.SettingRow{
		Label:       locales.HighlightEmphasis(),
		Description: locales.HighlightEmphasisDescription(),
		Control: func() {
			components.Switch{
				Key:      "appearance-highlight-emphasis",
				Label:    locales.HighlightEmphasis(),
				Selected: !s.Data.AppearanceValues.PlainEmphasis,
				Animate:  s.motion(c),
				Action: func(value bool) {
					s.apply(appsettings.NewAppearanceChange(appsettings.AppearanceChange{
						Kind: appsettings.SetPlainEmphasis, PlainEmphasis: !value,
					}))
				},
			}.View(c, semantic)
		},
	}.View(c, semantic)
}

// caretMotionRow chooses how the editor's caret glides: smooth, fast, or instant.
func (s *State) caretMotionRow(c *ui.Ctx, semantic theme.Theme) {
	components.SettingRow{
		Label:       locales.CaretMotion(),
		Description: locales.CaretMotionDescription(),
		Last:        true,
		Control: func() {
			choices := []struct {
				key, label string
				mode       appsettings.CaretMotion
			}{
				{"smooth", locales.CaretMotionSmooth(), appsettings.CaretSmooth},
				{"fast", locales.CaretMotionFast(), appsettings.CaretFast},
				{"instant", locales.CaretMotionInstant(), appsettings.CaretInstant},
			}
			options := make([]components.SegmentOption, 0, len(choices))
			for _, ch := range choices {
				options = append(options, components.SegmentOption{
					Key: "caret-motion-" + ch.key, Label: ch.label,
					Selected: s.Data.AppearanceValues.CaretMotion == ch.mode,
					Action: func() {
						s.apply(appsettings.NewAppearanceChange(appsettings.AppearanceChange{
							Kind: appsettings.SetCaretMotion, CaretMotion: ch.mode,
						}))
					},
				})
			}
			components.Segmented{
				Key: "caret-motion-choice", Label: locales.CaretMotion(), Options: options,
				Animate: s.motion(c),
			}.View(c, semantic)
		},
	}.View(c, semantic)
}

// menusRow chooses, on macOS, the system's menus or the app's own, drawn
// as on Windows and Linux, where there is no choice.
func (s *State) menusRow(c *ui.Ctx, semantic theme.Theme) {
	components.SettingRow{
		Label:       locales.Menus(),
		Description: locales.MenusDescription(),
		Control: func() {
			choices := []struct {
				key, label string
				drawn      bool
			}{
				{"native", locales.MenusNative(), false},
				{"incipit", locales.MenusIncipit(), true},
			}
			options := make([]components.SegmentOption, 0, len(choices))
			for _, ch := range choices {
				options = append(options, components.SegmentOption{
					Key: "menus-" + ch.key, Label: ch.label,
					Selected: s.Theme.DrawnMenus == ch.drawn,
					Action: func() {
						s.apply(appsettings.NewAppearanceChange(appsettings.AppearanceChange{
							Kind: appsettings.SetDrawnMenus, Drawn: ch.drawn,
						}))
					},
				})
			}
			components.Segmented{
				Key: "menus-choice", Label: locales.Menus(), Options: options,
				Animate: s.motion(c),
			}.View(c, semantic)
		},
	}.View(c, semantic)
}

func (s *State) fontStepper(c *ui.Ctx, semantic theme.Theme, uiFont bool) {
	value := s.Theme.ProseFontSize
	minV, maxV := appsettings.MinProseFontSize, appsettings.MaxProseFontSize
	key, label := "prose", locales.DocumentTextSize()
	kind := appsettings.SetProseFontSize
	if uiFont {
		value = s.Theme.UIFontSize
		minV, maxV = appsettings.MinUIFontSize, appsettings.MaxUIFontSize
		key, label = "ui", locales.UiFontSize()
		kind = appsettings.SetUIFontSize
	}
	components.NumberField{
		Key: "number-" + key, Label: label,
		Value:       locales.Pixels(strconv.FormatFloat(float64(value), 'f', 0, 32)),
		CanDecrease: value > minV, CanIncrease: value < maxV,
		Animate:  s.motion(c),
		Decrease: func() { s.setFontSize(kind, value-1) },
		Increase: func() { s.setFontSize(kind, value+1) },
	}.View(c, semantic)
}

func (s *State) spacingStepper(c *ui.Ctx, semantic theme.Theme) {
	value := s.Theme.LineSpacing
	step := appsettings.LineSpacingStep
	set := func(spacing float32) {
		s.apply(appsettings.NewAppearanceChange(appsettings.AppearanceChange{
			Kind: appsettings.SetLineSpacing, Spacing: spacing,
		}))
	}
	components.NumberField{
		Key: "number-spacing", Label: locales.Spacing(),
		Value:       strconv.FormatFloat(float64(value), 'f', 1, 32) + "×",
		CanDecrease: value > appsettings.MinLineSpacing+step/2,
		CanIncrease: value < appsettings.MaxLineSpacing-step/2,
		Animate:     s.motion(c),
		Decrease:    func() { set(value - step) },
		Increase:    func() { set(value + step) },
	}.View(c, semantic)
}

func (s *State) setFontSize(kind appsettings.AppearanceKind, value float32) {
	s.apply(appsettings.NewAppearanceChange(appsettings.AppearanceChange{
		Kind: kind, FontSize: value,
	}))
}
