package window

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/app/library"
	"github.com/caelyreth/incipit/internal/app/storage"
	"github.com/caelyreth/incipit/internal/app/workspace"
	"github.com/caelyreth/incipit/internal/editor/vocab"
	"github.com/caelyreth/incipit/internal/ui/shell"
)

func TestMoveSheetUsesItsFinalIndex(t *testing.T) {
	t.Parallel()
	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	inbox := strconv.Itoa(int(library.Inbox))
	app.NewSheet(inbox, shell.Last)
	app.NewSheet(inbox, shell.Last)
	before := app.library.Sheets(library.Inbox)
	if len(before) != 3 {
		t.Fatalf("Inbox sheets = %v", before)
	}
	first := before[0]
	session, ok := app.sessionFor(first.ID)
	if !ok {
		t.Fatal("first sheet has no session")
	}
	app.MoveSheet(sheetName(session.page), inbox, 2)
	after := app.library.Sheets(library.Inbox)
	if len(after) != 3 || after[2].ID != first.ID {
		t.Fatalf("Inbox after moving to the final index = %v", after)
	}
}

func TestNewSheetsGoToTheInboxOrTheGroupTheFieldIsIn(t *testing.T) {
	t.Parallel()
	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := app.Shell.CurrentGroup(), strconv.Itoa(int(library.Inbox)); got != want {
		t.Fatalf("A new sheet should go to the Inbox, %q, but goes to %q.", want, got)
	}
	novel := app.NewGroup("", shell.Last)
	app.RenameGroup(novel, "Novel")
	app.Shell.SetFieldQuery("$in:Novel")
	if got := app.Shell.CurrentGroup(); got != novel {
		t.Fatalf("In a group, a new sheet should go there, %q, but goes to %q.", novel, got)
	}
}

func TestLibraryProjectionsFollowCurrentSessions(t *testing.T) {
	t.Parallel()
	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	nameActivePage(t, app, "First needle")
	first := activeSession(t, app)
	app.NewSheet("1", shell.Last)
	nameActivePage(t, app, "Second needle")
	if got := searchSettled(app, "NEEDLE"); len(got) != 2 {
		t.Fatalf("search = %+v, want both sessions", got)
	}
	app.dropSession(first.page)
	if got := app.Sheets(shell.Place{Kind: shell.PlaceAll}); len(got) != 1 || got[0].Title != "Second needle" {
		t.Fatalf("all sheets after removal = %+v", got)
	}
	if got := searchSettled(app, "needle"); len(got) != 1 || got[0].Title != "Second needle" {
		t.Fatalf("search after removal = %+v", got)
	}
	app.putSession(first.page, first)
	if got := searchSettled(app, "needle"); len(got) != 2 {
		t.Fatalf("search after restoring session = %+v", got)
	}
	app.TrashSheet(sheetName(first.page))
	app.RestoreSheet(sheetName(first.page))
	if got := app.Sheets(shell.Place{Kind: shell.PlaceGroup, Group: "1"}); len(got) != 2 {
		t.Fatalf("Inbox after trashing and restoring = %+v", got)
	}
}

func TestLibraryProjectionsAreKeptWhileNothingChanges(t *testing.T) {
	t.Parallel()
	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	nameActivePage(t, app, "First")
	all := shell.Place{Kind: shell.PlaceAll}
	first := app.Sheets(all)
	if again := app.Sheets(all); &again[0] != &first[0] {
		t.Fatal("sheets were projected again with nothing changed")
	}
	app.NewSheet("1", shell.Last)
	if got := app.Sheets(all); len(got) != 2 {
		t.Fatalf("sheets after a new sheet = %+v, want two", got)
	}
	kept := app.Sheets(all)
	app.dropSession(activeSession(t, app).page)
	if got := app.Sheets(all); len(got) != 1 || &got[0] == &kept[0] {
		t.Fatalf("sheets after a session went = %+v, want one projected anew", got)
	}
}

func TestTrashingAncestorReconcilesSelectedGroup(t *testing.T) {
	t.Parallel()
	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	parent := app.NewGroup("", shell.Last)
	child := app.NewGroup(parent, shell.Last)
	app.RenameGroup(child, "Child")
	app.Shell.SetFieldQuery("$in:Child")
	app.TrashGroup("1") // The Inbox cannot be trashed.
	if got := app.Shell.FieldQuery(); got != "$in:Child" {
		t.Fatalf("A failed trash changed the field's query to %q.", got)
	}
	app.TrashGroup(parent)
	if got := app.Shell.FieldQuery(); got != "" {
		t.Fatalf("The field should leave a group gone to the trash, but its query is %q.", got)
	}
}

func TestFailedSheetFilingRollsBackNewAndDuplicatePages(t *testing.T) {
	t.Parallel()
	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	first := activeSession(t, app)
	active, _ := app.Workspace.Active()
	for _, create := range []func(){
		func() { app.NewSheet("1", shell.Last) },
		func() { app.DuplicateSheet(sheetName(first.page)) },
	} {
		app.nextKey = first.key
		create()
		if current, ok := app.Workspace.Active(); !ok || current != active || activeSession(t, app) != first {
			t.Fatalf("failed filing changed the mounted page: %v, %v", current, ok)
		}
		if len(app.Workspace.Pages()) != 1 || len(app.sessions) != 1 || len(app.library.Records().Sheets) != 1 {
			t.Fatalf("failed filing left pages or duplicate records: pages %v, sessions %d, records %+v",
				app.Workspace.Pages(), len(app.sessions), app.library.Records())
		}
	}
}

func TestDuplicateSheetPreservesFullContent(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	app := openNotebookApp(t, root)
	el := app.pageElement()
	now := time.Now()
	for _, r := range "# Harbor Log\nThe tide turned at dusk." {
		if r == '\n' {
			if !el.Editor.Do(vocab.Break{}, now) {
				t.Fatal("Break failed")
			}
		} else if !el.Editor.Do(vocab.Type{Text: string(r)}, now) {
			t.Fatalf("Type %q failed", string(r))
		}
	}
	orig := activeSession(t, app)
	origName := sheetName(orig.page)

	// Case 1: duplicate an open sheet before save flushes, then open immediately.
	dupName := app.DuplicateSheet(origName)
	if dupName == "" {
		t.Fatal("DuplicateSheet returned empty name")
	}
	app.OpenSheet(dupName, false)
	app.summarize()
	if got := pageText(app); got != "heading:Harbor Log\nparagraph:The tide turned at dusk." {
		t.Fatalf("opened duplicate content = %q", got)
	}
	dup := activeSession(t, app)
	if dup.summary.Title != "Harbor Log" || dup.summary.Words == 0 {
		t.Fatalf("duplicate summary reset: %+v", dup.summary)
	}
	// Editing the duplicate must not alter the original sheet.
	typeIntoActivePage(t, app, "Edited ")
	if got := pageText(app); !strings.Contains(got, "Edited ") {
		t.Fatalf("expected duplicate edit to apply, got %q", got)
	}
	app.OpenSheet(origName, false)
	if got := pageText(app); got != "heading:Harbor Log\nparagraph:The tide turned at dusk." {
		t.Fatalf("editing duplicate mutated original: %q", got)
	}
	if err := app.Close(); err != nil {
		t.Fatal(err)
	}

	// Case 2: reopen and duplicate an unopened sheet loaded from SQLite.
	reopened := openNotebookApp(t, root)
	for _, s := range reopened.sessions {
		if s.engine != nil {
			s.close()
		}
	}
	var targetName string
	for _, s := range reopened.sessions {
		if s.summary.Title == "Harbor Log" {
			targetName = sheetName(s.page)
			break
		}
	}
	if targetName == "" {
		t.Fatal("could not find unopened original sheet after reopen")
	}
	dup2Name := reopened.DuplicateSheet(targetName)
	if dup2Name == "" {
		t.Fatal("DuplicateSheet on unopened sheet returned empty name")
	}
	// Close without ever opening dup2, then reopen and verify content survived.
	if err := reopened.Close(); err != nil {
		t.Fatal(err)
	}

	final := openNotebookApp(t, root)
	defer final.Close()
	if len(final.sessions) != 3 {
		t.Fatalf("expected 3 sheets after two duplications, got %d", len(final.sessions))
	}
	harborCount, editedCount := 0, 0
	for _, s := range final.sessions {
		final.OpenSheet(sheetName(s.page), false)
		got := pageText(final)
		switch {
		case got == "heading:Harbor Log\nparagraph:The tide turned at dusk.":
			harborCount++
		case strings.Contains(got, "Edited ") && strings.Contains(got, "The tide turned at dusk."):
			editedCount++
		default:
			t.Fatalf("unexpected sheet content after restart: %q", got)
		}
	}
	if harborCount != 2 || editedCount != 1 {
		t.Fatalf("expected 2 original/unopened-dup sheets and 1 edited dup, got harbor=%d edited=%d", harborCount, editedCount)
	}
}

func BenchmarkLibrarySessionLookup(b *testing.B) {
	for _, size := range []int{100, 1000} {
		app := &AppState{sessions: make(map[workspace.PageID]*sheetSession, size), library: library.New()}
		for index := range size {
			app.sessions[workspace.PageID(index)] = &sheetSession{key: storage.PageKey(index + 1)}
		}
		b.Run(fmt.Sprintf("linear/%d", size), func(b *testing.B) {
			for range b.N {
				for id := 1; id <= size; id++ {
					if _, ok := app.sessionFor(library.SheetID(id)); !ok {
						b.Fatal("missing session")
					}
				}
			}
		})
		b.Run(fmt.Sprintf("indexed/%d", size), func(b *testing.B) {
			for range b.N {
				app.sessionsRev++
				sessions := app.sessionsBySheet()
				for id := 1; id <= size; id++ {
					if sessions[library.SheetID(id)] == nil {
						b.Fatal("missing session")
					}
				}
			}
		})
	}
}

// searchSettled runs a query once the index took what changed.
func searchSettled(app *AppState, query string) []shell.FoundSheet {
	settleSearch(app)
	return app.Search(query).Sheets
}
