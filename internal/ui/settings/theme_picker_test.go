package settings

import (
	"errors"
	"testing"

	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/app/themes"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
)

func TestThemeModeAndColorSchemePicker(t *testing.T) {
	t.Parallel()
	product := appsettings.DefaultState()
	state := New()
	state.Animate = false
	sync := func() {
		state.Data = product.Data()
		state.Appearance = product.Appearance.Appearance
		dark := product.Appearance.Appearance.Resolved(true) != appsettings.Daybreak
		resolved := themes.Resolve(state.Themes, product.Appearance.ResolvedThemeID(true), dark)
		state.Theme = state.Theme.WithPalette(resolved.Palette)
	}
	state.Themes = themes.Builtins()
	var imported, openedFolder bool
	var exportedID string
	state.ImportTheme = func() { imported = true }
	state.OpenThemesFolder = func() { openedFolder = true }
	state.ExportTheme = func(id string) { exportedID = id }
	state.Apply = func(change appsettings.Change) {
		if _, err := product.Apply(change); err != nil {
			t.Fatalf("apply %+v: %v", change, err)
		}
		sync()
	}
	sync()

	tester := newTester(t, state.cards(appsettings.Appearance), 640, 1400)
	tester.Frame()

	// Both Dark and Light color scheme rows are always visible, showing Starfield and Daybreak by default.
	if !tester.HasText(locales.DarkColorScheme()) || !tester.HasText(locales.LightColorScheme()) ||
		!tester.HasText(locales.ThemeStarfield()) || !tester.HasText(locales.ThemeDaybreak()) {
		t.Fatalf("expected dark and light color scheme rows with Starfield/Daybreak, got %#v", tester.Texts())
	}

	// Open picker and choose Everforest Dark.
	if err := tester.Click(locales.ThemeStarfield()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !tester.HasText("Everforest Dark") || !tester.HasText("Nord") {
		t.Fatalf("picker missing built-in dark themes: %#v", tester.Texts())
	}
	if err := tester.Click("Everforest Dark"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if product.Appearance.DarkTheme != "everforest-dark" {
		t.Fatalf("DarkTheme = %q, want everforest-dark", product.Appearance.DarkTheme)
	}

	// Switch to System mode: both Dark and Light color scheme pickers appear.
	if err := tester.Click(locales.ThemeSystem()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !tester.HasText(locales.DarkColorScheme()) || !tester.HasText(locales.LightColorScheme()) {
		t.Fatalf("System mode should show both dark and light scheme pickers: %#v", tester.Texts())
	}

	// Custom theme actions fire callbacks.
	if err := tester.Click(locales.ImportThemeEllipsis()); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click(locales.OpenThemesFolder()); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click(locales.ExportThemeEllipsis()); err != nil {
		t.Fatal(err)
	}
	if !imported || !openedFolder || exportedID != "everforest-dark" {
		t.Fatalf("actions imported=%v folder=%v exported=%q", imported, openedFolder, exportedID)
	}
}

func TestCustomThemesRowShowsLoadIssues(t *testing.T) {
	t.Parallel()
	state := New()
	state.Animate = false
	state.Data = appsettings.DefaultState().Data()
	state.Appearance = appsettings.Starfield
	state.ThemeIssues = []themes.LoadIssue{
		{Name: "broken.json", Err: errors.New("bad hex")},
	}
	tester := newTester(t, state.cards(appsettings.Appearance), 640, 1400)
	tester.Frame()
	if !tester.HasText(locales.ThemeLoadIssues(1)) {
		t.Fatalf("missing load issue warning in %#v", tester.Texts())
	}
}

func TestThemePickerSearchKeyboardAndNarrowLayout(t *testing.T) {
	t.Parallel()
	product := appsettings.DefaultState()
	state := New()
	state.Animate = false
	state.Themes = themes.Builtins()
	state.ImportTheme = func() {}
	state.OpenThemesFolder = func() {}
	state.ExportTheme = func(string) {}
	state.Data = product.Data()
	state.Appearance = product.Appearance.Appearance
	state.Apply = func(change appsettings.Change) {
		if _, err := product.Apply(change); err != nil {
			t.Fatal(err)
		}
		state.Data = product.Data()
		state.Appearance = product.Appearance.Appearance
	}

	// Render the Interface card directly at a narrow width (360px) to verify wrapped custom theme controls stay inside bounds.
	const cardWidth = float32(360)
	tester := newTester(t, func(c *ui.Ctx) {
		semantic := state.Theme.Semantic()
		theme.Provide(c, state.Theme, semantic, func() {
			ui.Col(c).Fill().PadAll(16).Body(func() {
				ui.Col(c).W(ui.Px(cardWidth)).Body(func() {
					state.SectionView(c, semantic, appsettings.Appearance.Key()+"/"+interfaceKey, "")
				})
			})
		})
	}, 420, 1400)
	tester.Frame()
	if !tester.HasText(locales.ImportThemeEllipsis()) || !tester.HasText(locales.OpenThemesFolder()) {
		t.Fatalf("narrow layout missing theme actions: %#v", tester.Texts())
	}
	for _, label := range []string{locales.ImportThemeEllipsis(), locales.OpenThemesFolder(), locales.ExportThemeEllipsis()} {
		rect, ok := tester.Find(label)
		if !ok {
			t.Fatalf("missing %q in narrow layout", label)
		}
		if rect.X+rect.W > 16+float64(cardWidth)+1 {
			t.Fatalf("%q overflowed narrow card: rect=%+v", label, rect)
		}
	}

	// Open picker, filter via query, select with Enter.
	if err := tester.Click(locales.ThemeStarfield()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	state.themePicker.query = "nord"
	tester.Frame()
	if !tester.HasText("Nord") || tester.HasText("Everforest Dark") {
		t.Fatalf("search filter mismatch: %#v", tester.Texts())
	}
	tester.Key(0, input.KeyEnter)
	tester.Frame()
	if product.Appearance.DarkTheme != "nord" {
		t.Fatalf("Enter did not select Nord: DarkTheme=%q", product.Appearance.DarkTheme)
	}
}

func TestThemePickerUpDownScrollsActiveItemIntoView(t *testing.T) {
	t.Parallel()
	product := appsettings.DefaultState()
	state := New()
	state.Animate = false
	state.Themes = themes.Builtins()
	for i := 0; i < 15; i++ {
		e := state.Themes[0]
		e.Spec.ID = "custom-dark-" + string(rune('a'+i))
		e.Spec.Name = "Custom Dark " + string(rune('A'+i))
		e.Builtin = false
		state.Themes = append(state.Themes, e)
	}
	state.Data = product.Data()
	state.Appearance = product.Appearance.Appearance

	tester := newTester(t, state.cards(appsettings.Appearance), 640, 1400)
	tester.Frame()

	if err := tester.Click(locales.ThemeStarfield()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if state.themePicker.scroll == nil {
		t.Fatal("themePicker.scroll not initialized")
	}
	// Navigate down past the 280px scroll viewport height; ScrollIntoView should scroll down.
	for i := 0; i < 12; i++ {
		tester.Key(0, input.KeyDown)
		tester.Frame()
	}
	if _, sy := state.themePicker.scroll.Offset(); sy <= 0 {
		t.Fatalf("expected theme picker scroll Y > 0 after KeyDown navigation (active=%d), got %v", state.themePicker.active, sy)
	}
	// Navigate up back to top; ScrollIntoView should scroll back up.
	for i := 0; i < 12; i++ {
		tester.Key(0, input.KeyUp)
		tester.Frame()
	}
	if _, sy := state.themePicker.scroll.Offset(); sy != 0 {
		t.Fatalf("expected theme picker scroll Y == 0 after KeyUp back to top (active=%d), got %v", state.themePicker.active, sy)
	}
}

func TestSettingsChoiceTriggersLayoutHorizontally(t *testing.T) {
	t.Parallel()
	product := appsettings.DefaultState()
	state := New()
	state.Animate = false
	state.Themes = themes.Builtins()
	state.Data = product.Data()
	state.Appearance = product.Appearance.Appearance

	tester := newTester(t, state.cards(appsettings.Appearance), 640, 1400)
	tester.Frame()

	snap := tester.tv.Root().Dev().TreeSnapshot()
	byID := make(map[ui.NodeID]ui.DevNodeInfo, len(snap))
	for _, n := range snap {
		byID[n.ID] = n
	}
	isDescendant := func(node, ancestor ui.NodeID) bool {
		for cur := node; cur != 0; cur = byID[cur].Parent {
			if cur == ancestor {
				return true
			}
		}
		return false
	}

	scale := state.Theme.UIFontSize
	gap := float64(theme.Space04.DIPs(scale))
	padL := float64(theme.Space08.DIPs(scale))
	padR := float64(theme.Space06.DIPs(scale))

	for _, want := range []struct {
		accessLabel string
		text        string
	}{
		{accessLabel: locales.ThemeStarfield(), text: locales.ThemeStarfield()},
		{accessLabel: locales.ThemeDaybreak(), text: locales.ThemeDaybreak()},
		{accessLabel: locales.ProseFont(), text: locales.SystemDefault()},
	} {
		var trig ui.DevNodeInfo
		found := false
		for _, n := range snap {
			if n.Role == input.RoleButton && n.Label == want.accessLabel {
				trig, found = n, true
				break
			}
		}
		if !found {
			t.Fatalf("settings trigger %q not found", want.accessLabel)
		}
		var lbl, chev ui.DevNodeInfo
		var gotLbl, gotChev bool
		for _, n := range snap {
			if n.ID == trig.ID || !isDescendant(n.ID, trig.ID) {
				continue
			}
			if n.Kind == "Text" && n.Text == want.text {
				lbl, gotLbl = n, true
			} else if n.Kind == "Box" && n.ChildCount == 0 && n.Bounds.W > 0 && n.Bounds.H > 0 {
				chev, gotChev = n, true
			}
		}
		if !gotLbl || !gotChev {
			t.Fatalf("trigger %q missing label/chevron: gotLbl=%v gotChev=%v", want.accessLabel, gotLbl, gotChev)
		}
		if chev.Bounds.X < lbl.Bounds.X+lbl.Bounds.W+gap-0.5 {
			t.Fatalf("trigger %q chevron overlaps label: label=%+v chevron=%+v gap=%.1f", want.accessLabel, lbl.Bounds, chev.Bounds, gap)
		}
		minW := 2 + padL + lbl.Bounds.W + gap + chev.Bounds.W + padR
		if trig.Bounds.W < minW-0.5 {
			t.Fatalf("trigger %q width %.2f too narrow (want >= %.2f): trig=%+v label=%+v chevron=%+v",
				want.accessLabel, trig.Bounds.W, minW, trig.Bounds, lbl.Bounds, chev.Bounds)
		}
	}
}
