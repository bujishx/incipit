package shell

import (
	"testing"

	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/app/themes"
	"github.com/caelyreth/incipit/internal/ui/settings"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
)

// realSettings is the app's own settings view as the field shows it, so a
// popover inside a settings card is exercised where the user meets it.
type realSettings struct{ s *settings.State }

func (r realSettings) Sections(find SettingsFind) []SettingsSection {
	found := r.s.Sections(find.Words)
	out := make([]SettingsSection, len(found))
	for i, sec := range found {
		out[i] = SettingsSection{
			ID: sec.ID(), Category: sec.Category.Key(), CategoryTitle: sec.Category.Title(),
			Title: sec.Title, Description: sec.Description,
		}
	}
	return out
}

func (r realSettings) SectionView(c *ui.Ctx, semantic theme.Theme, id string, find SettingsFind) {
	r.s.SectionView(c, semantic, id, find.Words)
}
func (r realSettings) Away()                                             {}
func (r realSettings) KeyName(input.Modifiers, input.Key) (string, bool) { return "", false }
func (r realSettings) Pressing(bool)                                     {}

// The colour-scheme picker inside the Appearance card opens when its
// trigger is clicked, lists the other themes, and takes a choice.
func TestThemePickerOpensInsideTheSettingsField(t *testing.T) {
	t.Parallel()
	state, _, tester := onField(t, 1260, 1600)
	product := appsettings.DefaultState()
	st := settings.New()
	st.Themes = themes.Builtins()
	sync := func() {
		st.Data = product.Data()
		st.Appearance = product.Appearance.Appearance
	}
	st.Apply = func(change appsettings.Change) {
		if _, err := product.Apply(change); err != nil {
			t.Fatalf("apply %+v: %v", change, err)
		}
		sync()
	}
	sync()
	state.AppSettings = realSettings{st}
	settle(tester)

	if err := tester.Click("Show settings"); err != nil {
		t.Fatal(err)
	}
	settle(tester)
	if err := tester.Click(locales.CategoryAppearance()); err != nil {
		t.Fatal(err)
	}
	settle(tester)

	trig, ok := tester.Find(locales.ThemeStarfield())
	if !ok {
		t.Fatalf("theme trigger missing: %v", tester.Texts())
	}
	tester.ClickAt(trig.X+trig.W/2, trig.Y+trig.H/2)
	settle(tester)
	item, ok := tester.Find("Everforest Dark")
	if !ok {
		t.Fatalf("clicking the dark colour scheme trigger should open the picker; texts: %v", tester.Texts())
	}
	// Popover must anchor directly below and right-aligned near the transformed trigger,
	// not detached at the top-left of the window.
	searchBox, ok := tester.Find(locales.SearchThemes())
	if !ok {
		t.Fatalf("theme picker search box missing: %v", tester.Texts())
	}
	if searchBox.Y < trig.Y+trig.H || searchBox.Y > trig.Y+trig.H+48 {
		t.Fatalf("theme picker should open directly below trigger: trig=%+v search=%+v", trig, searchBox)
	}
	if searchBox.X+searchBox.W < trig.X || searchBox.X > trig.X+trig.W+16 {
		t.Fatalf("theme picker should align horizontally near trigger: trig=%+v search=%+v", trig, searchBox)
	}
	tester.ClickAt(item.X+item.W/2, item.Y+item.H/2)
	settle(tester)
	if product.Appearance.DarkTheme != "everforest-dark" {
		t.Fatalf("DarkTheme = %q, want everforest-dark", product.Appearance.DarkTheme)
	}

	// The prose font picker in the same card opens the same way and anchors below its trigger.
	if _, ok := tester.Find(locales.SearchFonts()); ok {
		t.Fatal("font picker should start closed")
	}
	fontTrig, ok := tester.Find(locales.SystemDefault())
	if !ok {
		t.Fatalf("font trigger missing: %v", tester.Texts())
	}
	tester.ClickAt(fontTrig.X+fontTrig.W/2, fontTrig.Y+fontTrig.H/2)
	settle(tester)
	fontSearch, ok := tester.Find(locales.SearchFonts())
	if !ok {
		t.Fatalf("clicking the prose font trigger should open the picker; texts: %v", tester.Texts())
	}
	if fontSearch.Y < fontTrig.Y+fontTrig.H || fontSearch.Y > fontTrig.Y+fontTrig.H+48 {
		t.Fatalf("font picker should open directly below trigger: trig=%+v search=%+v", fontTrig, fontSearch)
	}
	if fontSearch.X+fontSearch.W < fontTrig.X || fontSearch.X > fontTrig.X+fontTrig.W+16 {
		t.Fatalf("font picker should align horizontally near trigger: trig=%+v search=%+v", fontTrig, fontSearch)
	}
}
