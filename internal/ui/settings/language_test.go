package settings

import (
	"slices"
	"testing"

	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"ekesti.dev/etch/ui"
)

func TestLanguageOffersEachByItsOwnName(t *testing.T) {
	t.Parallel()
	state := New()
	state.Data = appsettings.DefaultState().Data()
	state.Languages = []string{"en", "zh-Hans", "ja"}
	state.Language = "zh-Hans"
	var asked []string
	state.SetLanguage = func(tag string) {
		asked = append(asked, tag)
		state.Language = tag
	}

	tester := newTester(t, func(c *ui.Ctx) {
		semantic := state.Theme.Semantic()
		theme.Provide(c, state.Theme, semantic, func() {
			ui.Col(c).Fill().PadAll(16).Body(func() {
				ui.Col(c).W(ui.Px(560)).Body(func() {
					state.SectionView(c, semantic, appsettings.Appearance.Key()+"/"+interfaceKey, "")
				})
			})
		})
	}, 620, 1600)
	tester.Frame()

	for _, txt := range []string{"Interface", "Language", "System", "English", "简体中文", "日本語"} {
		if !tester.HasText(txt) {
			t.Fatalf("missing %q in %v", txt, tester.Texts())
		}
	}

	for _, label := range []string{"日本語", "Follows the languages of this computer", "简体中文"} {
		if err := tester.Click(label); err != nil {
			t.Fatalf("click %q: %v", label, err)
		}
		tester.Frame()
	}
	if want := []string{"ja", "", "zh-Hans"}; !slices.Equal(asked, want) {
		t.Errorf("asked %q, want %q", asked, want)
	}
}
