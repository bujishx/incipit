package window

import (
	"sync/atomic"
	"testing"

	"github.com/caelyreth/incipit/internal/app/fonts"
	"github.com/caelyreth/incipit/internal/ui/settings"
	"github.com/ekesti/etch/gfx/text"
)

func TestFontStateFamilyResolution(t *testing.T) {
	t.Parallel()
	fs := openFonts("")
	if got := fs.family(fonts.Serif, "", ""); got != "serif" {
		t.Fatalf("default serif = %q, want %q", got, "serif")
	}
	if got := fs.family(fonts.Sans, "", ""); got != "sans-serif" {
		t.Fatalf("default sans = %q, want %q", got, "sans-serif")
	}
	// Unkept managed Noto falls back to system generic until downloaded.
	if got := fs.family(fonts.Serif, "Noto Serif", ""); got != "serif" {
		t.Fatalf("unkept Noto Serif = %q, want %q", got, "serif")
	}
	// User-installed system font works immediately without managed download.
	if got := fs.family(fonts.Serif, "Georgia", ""); got != "Georgia, serif" {
		t.Fatalf("custom system font = %q, want %q", got, "Georgia, serif")
	}
	// Once kept, managed Latin and CJK chain cleanly around system fallback.
	fs.kept["serif-latin"] = true
	fs.kept["serif-sc"] = true
	if got := fs.family(fonts.Serif, "Noto Serif", "sc"); got != "Noto Serif, serif, Noto Serif SC" {
		t.Fatalf("kept Noto Serif + SC = %q", got)
	}
	if got := fs.family(fonts.Serif, "Georgia", "sc"); got != "Georgia, serif, Noto Serif SC" {
		t.Fatalf("custom font + SC = %q", got)
	}
	if got := fs.family(fonts.Sans, "", "sc"); got != "sans-serif" {
		t.Fatalf("style mismatch sc under sans = %q, want sans-serif", got)
	}
}

func TestFontActLatinAndRemoveResetsActiveFont(t *testing.T) {
	t.Parallel()
	app, err := OpenAppState(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	app.fonts = openFonts(t.TempDir())
	app.fonts.kept["serif-latin"] = true
	app.refreshSettingsData()

	app.fontAct("serif-latin", settings.FontChoose)
	if got := app.Product.Appearance.ProseFont; got != "Noto Serif" {
		t.Fatalf("after choose kept serif-latin, ProseFont = %q, want %q", got, "Noto Serif")
	}

	app.fontAct("serif-latin", settings.FontRemove)
	if got := app.Product.Appearance.ProseFont; got != "" {
		t.Fatalf("after remove serif-latin, ProseFont = %q, want empty", got)
	}
	if app.fonts.kept["serif-latin"] {
		t.Fatal("serif-latin still marked kept after removal")
	}
}

func TestFontEnumerationDeferredUntilRefreshFontsAsync(t *testing.T) {
	t.Parallel()
	app, err := OpenAppState(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	var calls atomic.Int32
	fs := openFonts("")
	fs.listFonts = func() []text.FontFamily {
		calls.Add(1)
		return []text.FontFamily{{Name: "Georgia"}, {Name: "Consolas", Monospaced: true}}
	}
	app.useFonts(fs)
	app.refreshSettingsData()
	if got := calls.Load(); got != 0 {
		t.Fatalf("useFonts/refreshSettingsData enumerated fonts synchronously (%d calls)", got)
	}
	if len(app.Settings.SystemFonts) != 0 {
		t.Fatalf("SystemFonts populated synchronously on startup: %+v", app.Settings.SystemFonts)
	}

	app.refreshFontsAsync()
	app.fontsWg.Wait()
	app.syncSystemFontsToSettings()
	if got := calls.Load(); got != 1 {
		t.Fatalf("refreshFontsAsync calls = %d, want 1", got)
	}
	if len(app.Settings.SystemFonts) != 2 || app.Settings.SystemFonts[0].Name != "Georgia" || !app.Settings.SystemFonts[1].Monospaced {
		t.Fatalf("SystemFonts = %+v", app.Settings.SystemFonts)
	}

	// Second async request uses cache without re-enumerating.
	app.refreshFontsAsync()
	app.fontsWg.Wait()
	if got := calls.Load(); got != 1 {
		t.Fatalf("cached refreshFontsAsync re-enumerated fonts (%d calls)", got)
	}
}
