package settings

import (
	"slices"
	"testing"

	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

// Found by no words, the settings are all their sections, Appearance's
// first; drawn, nothing changes until a control is used.
func TestTheSectionsStandInOrder(t *testing.T) {
	t.Parallel()
	state := New()
	state.Data = appsettings.DefaultState().Data()
	changes := make([]appsettings.Change, 0)
	state.Apply = func(change appsettings.Change) { changes = append(changes, change) }
	sections := state.Sections("")
	if len(sections) < 3 || sections[0].Category != appsettings.Appearance ||
		sections[len(sections)-1].Category != appsettings.Keymap {
		t.Fatalf("sections = %#v", sections)
	}
	tester := newTester(t, state.cards(appsettings.Appearance), 600, 1200)
	tester.Frame()
	for _, text := range []string{"Typewriter mode", "Theme", "Animations", "Appearance"} {
		if !tester.HasText(text) {
			t.Fatalf("no %q in %#v", text, tester.Texts())
		}
	}
	if len(changes) != 0 {
		t.Fatalf("changes = %#v", changes)
	}
}

// Words find the sections holding them, and in a section the rows.
func TestWordsFindSectionsAndRows(t *testing.T) {
	t.Parallel()
	state, _ := keymapState()
	state.Query = "close"
	titles := []string{}
	for _, sec := range state.Sections(state.Query) {
		titles = append(titles, sec.Title)
	}
	if !slices.Contains(titles, "Pages") || slices.Contains(titles, "Window") {
		t.Fatalf("sections = %v", titles)
	}
	tester := newTester(t, state.cards(), 600, 1200)
	tester.Frame()
	if !tester.HasText("Close sheet") || tester.HasText("Toggle Typewriter mode") {
		t.Fatalf("texts = %#v", tester.Texts())
	}
}

func TestNotebookSectionAndBackupsPopover(t *testing.T) {
	t.Parallel()
	state := New()
	state.Animate = false
	state.Data = appsettings.DefaultState().Data()
	state.NotebookRoot = "/Users/example/Documents/Incipit"
	state.Backups = []BackupOption{
		{Path: "/tmp/b1.db", Date: "Nov 26, 2026, 9:00 AM", Size: "42 KB"},
	}
	var revealed, changed bool
	var restored BackupOption
	state.RevealNotebook = func() { revealed = true }
	state.ChangeNotebook = func() { changed = true }
	state.RestoreBackup = func(opt BackupOption) { restored = opt }

	tester := newTester(t, state.cards(appsettings.Notebook), 640, 2000)
	tester.Frame()
	for _, want := range []string{locales.NotebookLocation(), state.NotebookRoot, locales.NotebookBackups(), locales.NotebookBackupsCount(1)} {
		if !tester.HasText(want) {
			t.Fatalf("missing %q in settings texts: %#v", want, tester.Texts())
		}
	}
	if err := tester.Click(locales.RevealInFileManager()); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click(locales.ChooseFolderEllipsis()); err != nil {
		t.Fatal(err)
	}
	if !revealed || !changed {
		t.Fatalf("revealed=%v changed=%v, want both true", revealed, changed)
	}
	if err := tester.Click(locales.RestoreBackupEllipsis()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if err := tester.Click("Nov 26, 2026, 9:00 AM"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if restored.Path != "/tmp/b1.db" {
		t.Fatalf("restored = %+v, want /tmp/b1.db", restored)
	}

	state.PendingRoot = "/Users/example/Archive/Incipit"
	pendingTester := newTester(t, state.cards(appsettings.Notebook), 640, 2000)
	pendingTester.Frame()
	if !pendingTester.HasText(state.PendingRoot) || !pendingTester.HasText(locales.NotebookChangedDescription()) {
		t.Fatalf("missing pending relocation feedback: %#v", pendingTester.Texts())
	}

	// Keyboard activation on backupsPanel rows (Enter and Space).
	restored = BackupOption{}
	if err := tester.Click(locales.RestoreBackupEllipsis()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	node, ok := tester.AccessByRole(input.RoleListItem, "Nov 26, 2026, 9:00 AM")
	if !ok {
		t.Fatal("missing backup list item accessibility node")
	}
	tester.tv.Focus(node.Key)
	tester.Frame()
	tester.Key(0, input.KeyEnter)
	tester.Frame()
	if restored.Path != "/tmp/b1.db" {
		t.Fatalf("Enter on backup row did not restore: %+v", restored)
	}

	restored = BackupOption{}
	if err := tester.Click(locales.RestoreBackupEllipsis()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	node, ok = tester.AccessByRole(input.RoleListItem, "Nov 26, 2026, 9:00 AM")
	if !ok {
		t.Fatal("missing backup list item accessibility node on reopen")
	}
	tester.tv.Focus(node.Key)
	tester.Frame()
	tester.Key(0, input.KeySpace)
	tester.Frame()
	if restored.Path != "/tmp/b1.db" {
		t.Fatalf("Space on backup row did not restore: %+v", restored)
	}
}

func TestNotebookFolderPathInsetsAndBounds(t *testing.T) {
	t.Parallel()
	state := New()
	state.Animate = false
	state.Data = appsettings.DefaultState().Data()
	longPath := "/Users/example/Documents/Incipit/VeryLongUnbrokenSubfolderNameForLayoutWrappingVerification"
	state.NotebookRoot = "/Users/example/Documents/Incipit"
	state.PendingRoot = longPath

	renderAt := func(cardWidth float32) *settingsTester {
		tester := newTester(t, func(c *ui.Ctx) {
			semantic := state.Theme.Semantic()
			theme.Provide(c, state.Theme, semantic, func() {
				ui.Col(c).Fill().PadAll(16).Body(func() {
					ui.Col(c).W(ui.Px(cardWidth)).Body(func() {
						state.SectionView(c, semantic, appsettings.Notebook.Key()+"/"+notebookStorageKey, "")
					})
				})
			})
		}, int(cardWidth)+64, 900)
		tester.Frame()
		return tester
	}

	inset := float64(theme.Space16.DIPs(state.Theme.UIFontSize))
	for _, w := range []float32{560, 400} {
		tester := renderAt(w)
		card, ok := tester.AccessByRole(input.RoleGroup, locales.NotebookStorageSection())
		if !ok {
			t.Fatalf("width %v: missing Notebook group", w)
		}
		pathRect, ok := tester.Find(longPath)
		if !ok {
			t.Fatalf("width %v: missing pending path text", w)
		}
		if pathRect.X < card.Bounds.X+inset {
			t.Fatalf("width %v: path text %+v is flush with card left edge %+v (want >= %v inset)", w, pathRect, card.Bounds, inset)
		}
		if pathRect.X+pathRect.W > card.Bounds.X+card.Bounds.W-inset {
			t.Fatalf("width %v: path text %+v overflows card right inset %+v", w, pathRect, card.Bounds)
		}
		noticeRect, ok := tester.Find(locales.NotebookChangedDescription())
		if !ok {
			t.Fatalf("width %v: missing pending notice text", w)
		}
		if noticeRect.X < card.Bounds.X+inset || noticeRect.X+noticeRect.W > card.Bounds.X+card.Bounds.W-inset {
			t.Fatalf("width %v: pending notice %+v violates card horizontal inset %+v", w, noticeRect, card.Bounds)
		}
		backupsLabel, ok := tester.Find(locales.NotebookBackups())
		if !ok {
			t.Fatalf("width %v: missing backups label", w)
		}
		if noticeRect.Y+noticeRect.H > backupsLabel.Y-float64(theme.Space12.DIPs(state.Theme.UIFontSize)) {
			t.Fatalf("width %v: pending notice %+v cramped against backups row %+v", w, noticeRect, backupsLabel)
		}
	}
}
