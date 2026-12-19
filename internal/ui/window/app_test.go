package window

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caelyreth/incipit/internal/app/storage"
	"ekesti.dev/etch"
	"ekesti.dev/etch/sys/paths"
)

func TestNotebookBaseByPlatform(t *testing.T) {
	xdg := filepath.Join(t.TempDir(), "xdg-data")
	docs := filepath.Join(t.TempDir(), "docs")
	t.Setenv(storage.HomeVariable, "")
	t.Setenv("XDG_DATA_HOME", xdg)
	paths.Set(paths.Documents, docs)
	t.Cleanup(func() { paths.Set(paths.Documents, "") })

	base, err := notebookBase("linux")
	if err != nil || base != xdg {
		t.Fatalf("notebookBase(\"linux\") = %q, %v; want %q", base, err, xdg)
	}
	root, err := storage.Root(base, "linux")
	if want := filepath.Join(xdg, "incipit"); err != nil || root != want {
		t.Fatalf("linux root = %q, %v; want %q", root, err, want)
	}

	for _, goos := range []string{"darwin", "windows"} {
		base, err := notebookBase(goos)
		if err != nil || base != docs {
			t.Fatalf("notebookBase(%q) = %q, %v; want %q", goos, base, err, docs)
		}
		if root, err := storage.Root(base, goos); err != nil || root != filepath.Join(docs, "Incipit") {
			t.Fatalf("%s root = %q, %v; want %q", goos, root, err, filepath.Join(docs, "Incipit"))
		}
	}
}

// TestAppFoldersOnLinux names the app's data, cache and logs folders in
// lowercase on Linux, in the user's config and cache folders.
func TestAppFoldersOnLinux(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), "cache"))
	config, _ := os.UserConfigDir()
	cache, _ := os.UserCacheDir()
	want := map[paths.Name]string{
		paths.UserData: filepath.Join(config, "incipit"),
		paths.Logs:     filepath.Join(config, "incipit", "logs"),
		paths.Cache:    filepath.Join(cache, "incipit"),
	}
	for name := range want {
		t.Cleanup(func() { paths.Set(name, "") })
	}
	appFolders("linux")
	for name, path := range want {
		if got, _ := paths.Get(name); got != path {
			t.Errorf("%s = %q, want %q", name, got, path)
		}
	}
}

func TestBeforeQuitSkipsPromptWhenSessionEnding(t *testing.T) {
	t.Parallel()
	flushed := 0
	ev := &etch.QuitEvent{SessionEnding: true}
	beforeQuit(ev, func() bool {
		flushed++
		return false
	})
	if flushed != 0 {
		t.Fatalf("expected SessionEnding quit to skip interactive flush, called %d times", flushed)
	}
	if ev.DefaultPrevented() {
		t.Fatal("expected SessionEnding quit not to be prevented")
	}

	evFail := &etch.QuitEvent{}
	beforeQuit(evFail, func() bool {
		flushed++
		return false
	})
	if flushed != 1 || !evFail.DefaultPrevented() {
		t.Fatalf("expected failed interactive flush to prevent quit (flushed=%d prevented=%v)", flushed, evFail.DefaultPrevented())
	}

	evOK := &etch.QuitEvent{}
	beforeQuit(evOK, func() bool {
		flushed++
		return true
	})
	if flushed != 2 || evOK.DefaultPrevented() {
		t.Fatalf("expected successful interactive flush to allow quit (flushed=%d prevented=%v)", flushed, evOK.DefaultPrevented())
	}
}
