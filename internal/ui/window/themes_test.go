package window

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/app/export"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/app/themes"
	"github.com/caelyreth/incipit/internal/ui/theme"
)

func TestAppStateAppliesBuiltInAndCustomColorSchemes(t *testing.T) {
	t.Parallel()
	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = app.Close() }()

	dir := t.TempDir()
	custom := `{
		"kind": "incipit.theme",
		"version": 1,
		"id": "forest-custom",
		"name": "Forest Custom",
		"appearance": "dark",
		"surfaces": { "background": "#101614", "page": "#141c19" },
		"borders": { "default": "#26332e" },
		"text": { "primary": "#d6e2dc", "muted": "#7d8f87" },
		"families": {
			"accent": "life",
			"halo": "#7fb8c9",
			"afterglow": "#e27d7d",
			"remnant": "#d08fb4",
			"unripe": "#d9c278",
			"life": "#7ec495",
			"regolith": "#e39c6b"
		}
	}`
	if err := os.WriteFile(filepath.Join(dir, "forest-custom.incipit-theme.json"), []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}
	app.useThemes(openThemes(dir))

	// Select custom dark theme through Settings.Apply.
	app.Settings.Apply(appsettings.NewAppearanceChange(appsettings.AppearanceChange{
		Kind:    appsettings.SetDarkTheme,
		ThemeID: "forest-custom",
	}))
	got := app.Shell.Settings.Semantic()
	if got.SchemeID != "forest-custom" || got.AccentFamily != theme.Life {
		t.Fatalf("active theme = id %q accent %v, want forest-custom / Life", got.SchemeID, got.AccentFamily)
	}

	// Open sheet editor follows the active scheme and retargets when switching to another dark scheme.
	col, _ := app.Workspace.Front()
	pageID, _ := app.Workspace.ColumnPage(col)
	session := app.sessions[pageID]
	now := time.Unix(1_700_000_000, 0)
	first, _ := app.sheetTheme(session, sheetName(pageID), now)
	if first.SchemeID != "forest-custom" {
		t.Fatalf("sheet theme = %q, want forest-custom", first.SchemeID)
	}

	app.Settings.Apply(appsettings.NewAppearanceChange(appsettings.AppearanceChange{
		Kind:    appsettings.SetDarkTheme,
		ThemeID: "nord",
	}))
	next, moving := app.sheetTheme(session, sheetName(pageID), now.Add(50*time.Millisecond))
	if next.SchemeID != "nord" || !moving {
		t.Fatalf("switching dark->dark did not transition sheet theme: id=%q moving=%v", next.SchemeID, moving)
	}

	// Missing custom theme falls back to Starfield on render while preserving preference.
	app.Settings.Apply(appsettings.NewAppearanceChange(appsettings.AppearanceChange{
		Kind:    appsettings.SetDarkTheme,
		ThemeID: "not-on-this-machine",
	}))
	if app.Product.Appearance.DarkTheme != "not-on-this-machine" {
		t.Fatalf("preference lost: %q", app.Product.Appearance.DarkTheme)
	}
	if app.Shell.Settings.Semantic().SchemeID != themes.DefaultDarkID {
		t.Fatalf("missing custom theme did not fall back to %s, got %q", themes.DefaultDarkID, app.Shell.Settings.Semantic().SchemeID)
	}
}

func TestExportViewAndReopenedMainViewCompleteThemeTransition(t *testing.T) {
	t.Parallel()
	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = app.Close() }()
	app.Product.Presentation.Motion = true
	app.Shell.Appearance.Motion = true

	// Simulate a long-running main window whose frame clock advances well past 0.
	first := newWindowTester(t, app.View, 1000, 700)
	first.Frame()
	first.Advance(5 * time.Second)
	first.Close()

	// Switch appearance after the window closed (macOS keeps app running).
	app.Settings.Apply(appsettings.NewAppearanceChange(appsettings.AppearanceChange{
		Kind:  appsettings.SetTheme,
		Theme: uint8(appsettings.Daybreak),
	}))

	// Reopen a fresh main window (c.Now() restarts at 0) and confirm the theme
	// transition completes and settles idle without spinning RequestFrame().
	reopened := newWindowTester(t, app.View, 1000, 700)
	reopened.Frame()
	reopened.Advance(1200 * time.Millisecond)
	got, changing := app.colors.At(app.Shell.Settings, app.colors.Now())
	wantDay := app.Shell.Settings.Semantic()
	if changing || got.Surface.Background != wantDay.Surface.Background {
		t.Fatalf("reopened main view did not settle theme transition: changing=%v bg=%v want=%v", changing, got.Surface.Background, wantDay.Surface.Background)
	}
	if st := reopened.tv.IdleStatus(); !st.Idle {
		t.Fatalf("reopened main view failed to settle idle after theme transition: %+v", st)
	}

	// Open an export window (separate ui.View with c.Now() starting at 0) and
	// switch theme while it is open.
	app.exporting = &exportJob{
		name: "Notes",
		dir:  t.TempDir(),
		plan: &export.Plan{},
	}
	exp := newWindowTester(t, app.exportView, 900, 620)
	exp.Frame()

	app.Settings.Apply(appsettings.NewAppearanceChange(appsettings.AppearanceChange{
		Kind:  appsettings.SetTheme,
		Theme: uint8(appsettings.Starfield),
	}))
	exp.Frame()
	exp.Advance(1200 * time.Millisecond)
	got, changing = app.colors.At(app.Shell.Settings, app.colors.Now())
	wantDark := app.Shell.Settings.Semantic()
	if changing || got.Surface.Background != wantDark.Surface.Background {
		t.Fatalf("exportView did not settle theme transition: changing=%v bg=%v want=%v", changing, got.Surface.Background, wantDark.Surface.Background)
	}
	if st := exp.tv.IdleStatus(); !st.Idle {
		t.Fatalf("exportView failed to settle idle after theme transition: %+v", st)
	}
}
