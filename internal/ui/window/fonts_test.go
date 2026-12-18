package window

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/app/fonts"
	"github.com/caelyreth/incipit/internal/ui/settings"
	"github.com/caelyreth/incipit/locales"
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

func TestDownloadFontCanceledOnCloseAndRemove(t *testing.T) {
	t.Parallel()
	face, ok := fonts.Lookup("serif-latin")
	if !ok {
		t.Fatal("serif-latin missing from catalog")
	}

	// Subtest 1: Close() cancels an in-flight download and returns promptly.
	t.Run("CloseCancelsDownload", func(t *testing.T) {
		t.Parallel()
		started := make(chan struct{}, 1)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case started <- struct{}{}:
			default:
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("partial"))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			<-r.Context().Done()
		}))
		defer srv.Close()

		app, err := OpenAppState(nil)
		if err != nil {
			t.Fatal(err)
		}
		app.onUIHook = func(func()) {}
		fs := openFonts(t.TempDir())
		fs.store.Hosts = []string{srv.URL}
		fs.store.Client = srv.Client()
		app.useFonts(fs)

		app.downloadFont(face)
		select {
		case <-started:
		case <-time.After(3 * time.Second):
			t.Fatal("download never reached server")
		}
		done := make(chan error, 1)
		go func() {
			app.closing.Store(true)
			done <- app.Close()
		}()
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("Close returned error: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("Close blocked waiting on uncanceled font download")
		}
	})

	// Subtest 2: FontRemove during an active download defers cleanup until Install
	// exits and removes the .part file cleanly without racing.
	t.Run("RemoveDuringDownloadCleansPart", func(t *testing.T) {
		t.Parallel()
		started := make(chan struct{}, 1)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case started <- struct{}{}:
			default:
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("partial-bytes"))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			<-r.Context().Done()
		}))
		defer srv.Close()

		dir := t.TempDir()
		app, err := OpenAppState(nil)
		if err != nil {
			t.Fatal(err)
		}
		defer app.Close()
		uiQueue := make(chan func(), 32)
		app.onUIHook = func(fn func()) { uiQueue <- fn }
		fs := openFonts(dir)
		fs.store.Hosts = []string{srv.URL}
		fs.store.Client = srv.Client()
		app.useFonts(fs)

		app.downloadFont(face)
		select {
		case <-started:
		case <-time.After(3 * time.Second):
			t.Fatal("download never reached server")
		}
		app.fontAct(face.ID, settings.FontRemove)
		app.fontsWg.Wait()
		for {
			select {
			case fn := <-uiQueue:
				fn()
			default:
				goto drained
			}
		}
	drained:

		for _, file := range face.Files {
			part := filepath.Join(dir, filepath.Base(file.Name)+".part")
			if _, err := os.Stat(part); !os.IsNotExist(err) {
				t.Fatalf("expected .part file %s removed after FontRemove, got err=%v", part, err)
			}
		}
		if app.fonts.coming[face.ID] != nil {
			t.Fatalf("expected coming entry cleared after FontRemove")
		}
	})
}

func TestFontRemoveFailureKeepsKeptAndActiveChoice(t *testing.T) {
	t.Parallel()
	face, ok := fonts.Lookup("serif-latin")
	if !ok {
		t.Fatal("serif-latin missing from catalog")
	}
	dir := t.TempDir()
	// Put a non-empty directory at the font's path so Store.Remove fails reliably on all platforms.
	blocker := filepath.Join(dir, filepath.Base(face.Files[0].Name))
	if err := os.MkdirAll(filepath.Join(blocker, "locked"), 0o755); err != nil {
		t.Fatal(err)
	}

	app, err := OpenAppState(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	fs := openFonts(dir)
	fs.kept[face.ID] = true
	app.useFonts(fs)
	app.chooseProseFont(face.Family)

	app.fontAct(face.ID, settings.FontRemove)

	if !fs.kept[face.ID] {
		t.Fatal("fs.kept cleared despite Store.Remove failure")
	}
	if got := app.Product.Appearance.ProseFont; got != face.Family {
		t.Fatalf("ProseFont = %q, want %q preserved after failed removal", got, face.Family)
	}
	var sawErr bool
	for _, change := range app.Notices.take() {
		if change.notice.Kind == NoticeError && change.notice.Title == locales.CouldntRemoveFont() {
			sawErr = true
		}
	}
	if !sawErr {
		t.Fatal("expected error notice when FontRemove fails")
	}
}

func TestFontRowsReadsComingConcurrently(t *testing.T) {
	t.Parallel()
	face, ok := fonts.Lookup("serif-latin")
	if !ok {
		t.Fatal("serif-latin missing from catalog")
	}
	fs := openFonts(t.TempDir())
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := range 200 {
			d := &fontDownload{done: int64(i), total: 200, cancel: func() {}}
			fs.mu.Lock()
			fs.coming[face.ID] = d
			fs.mu.Unlock()
			fs.mu.Lock()
			d.done = int64(i + 1)
			fs.mu.Unlock()
			fs.mu.Lock()
			delete(fs.coming, face.ID)
			fs.mu.Unlock()
		}
		close(done)
	}()
	go func() {
		defer wg.Done()
		for {
			_ = fs.rows()
			select {
			case <-done:
				return
			default:
			}
		}
	}()
	wg.Wait()
}
