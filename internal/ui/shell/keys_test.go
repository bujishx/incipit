package shell

import (
	"slices"
	"strings"
	"testing"

	"github.com/ekesti/etch/sys/input"
)

// The arrows go by place, Tab in the field's order, and Left and Right
// only once the keys are on a row, the caret's until then.
func TestTheKeysGoByPlaceAndByOrder(t *testing.T) {
	t.Parallel()
	state, _, tester := onField(t, 1260, 850)
	state.Search()
	settle(tester)
	tester.Key(0, input.KeyRight)
	settle(tester)
	if state.field.chosen != "" {
		t.Fatalf("Right should be the caret's with no row chosen, not %q.", state.field.chosen)
	}
	tester.Key(0, input.KeyDown)
	settle(tester)
	if state.field.chosen != state.field.ranked[0] {
		t.Fatalf("Down should put the keys on what ranks first, %q, not %q.", state.field.ranked[0], state.field.chosen)
	}
	tester.Key(0, input.KeyDown)
	settle(tester)
	from := state.field.rowRects[state.field.chosen]
	if state.field.chosen != state.field.ranked[1] {
		t.Fatalf("Down again should go to the row under it, %q, not %q.", state.field.ranked[1], state.field.chosen)
	}
	// Across to the other card, whichever side it stands.
	across, sign := input.KeyRight, float32(1)
	for _, r := range state.field.rowRects {
		if r.X+r.W < from.X {
			across, sign = input.KeyLeft, -1
		}
	}
	tester.Key(0, across)
	settle(tester)
	to := state.field.rowRects[state.field.chosen]
	if sign*(to.X-from.X) <= from.W || to.Y+to.H < from.Y || to.Y > from.Y+from.H {
		t.Fatalf("The arrow should go to the row across from %v, not %q at %v.", from, state.field.chosen, to)
	}
	at := slices.Index(state.field.order, state.field.chosen)
	tester.Key(input.ModShift, input.KeyTab)
	settle(tester)
	if want := state.field.order[max(at-1, 0)]; state.field.chosen != want {
		t.Fatalf("Shift-Tab should go back in the field's order to %q, not %q.", want, state.field.chosen)
	}
	tester.Key(0, input.KeyTab)
	settle(tester)
	if want := state.field.order[at]; state.field.chosen != want {
		t.Fatalf("Tab should go on to %q, not %q.", want, state.field.chosen)
	}
}

// Space selects the row the keys are on, a group as a sheet, but the
// Inbox, which nothing moves; the pill's right counts the selection; and
// the query changing lets it go.
func TestSpaceSelectsUntilTheQueryChanges(t *testing.T) {
	t.Parallel()
	state, _, tester := onField(t, 1260, 850)
	state.Search()
	settle(tester)
	state.field.chosen = "group:1"
	space(tester)
	if len(state.field.picked) != 0 {
		t.Fatalf("The Inbox should not be selected: %v.", state.field.picked)
	}
	state.field.chosen = "group:2"
	space(tester)
	tester.Key(0, input.KeyDown)
	space(tester)
	if len(state.field.picked) != 2 || !strings.HasPrefix(state.field.picked[0], "group:") {
		t.Fatalf("Space should select the head's group and the row under it: %v.", state.field.picked)
	}
	if state.field.words != "" {
		t.Fatalf("Space on a row should not be written: %q.", state.field.words)
	}
	if _, ok := tester.Find("1 group and 1 sheet selected"); !ok {
		t.Fatalf("The pill's right should count the selection: %v.", tester.Texts())
	}
	space(tester)
	if len(state.field.picked) != 1 {
		t.Fatalf("Space again should let the row go: %v.", state.field.picked)
	}
	tester.Type("c")
	settle(tester)
	if len(state.field.picked) != 0 || state.field.chosen != "" {
		t.Fatalf("Writing should let the selection and the row go: %v, %q.", state.field.picked, state.field.chosen)
	}
}

// While something is selected, the pill's actions are the selection's:
// moved to the trash together, groups and sheets, they say so once, and
// one Undo brings them all back.
func TestTheSelectionsActionsAreOneUndo(t *testing.T) {
	t.Parallel()
	state, library, tester := onField(t, 1260, 850)
	state.Search()
	settle(tester)
	group, sheet := "group:2", "sheet:8"
	state.pickToggle(group)
	state.pickToggle(sheet)
	settle(tester)
	var labels []string
	for _, a := range state.fieldActions() {
		labels = append(labels, a.label)
	}
	if !slices.Equal(labels, []string{"Open 1 Sheet", "Move To", "Move to Trash"}) {
		t.Fatalf("The selection's actions should stand in place of the place's: %v.", labels)
	}
	if err := tester.Click("Actions"); err != nil {
		t.Fatal(err)
	}
	settle(tester)
	if _, ok := tester.Find("Move To…"); !ok {
		t.Fatal("Move To should stand, offering where.")
	}
	if err := tester.Click("Move to Trash"); err != nil {
		t.Fatal(err)
	}
	settle(tester)
	g, sh := strings.TrimPrefix(group, "group:"), strings.TrimPrefix(sheet, "sheet:")
	if !slices.Contains(library.calls, "trash group "+g) || !slices.Contains(library.calls, "trash "+sh) {
		t.Fatalf("Both should go to the trash: %v.", library.calls)
	}
	if n := state.field.notice; n == nil || n.text != "Moved 1 Group and 1 Sheet to the Trash" {
		t.Fatalf("One notice should say what went: %+v.", state.field.notice)
	}
	if len(state.field.picked) != 0 {
		t.Fatal("Done, the selection should go.")
	}
	if err := tester.Click("Undo"); err != nil {
		t.Fatal(err)
	}
	settle(tester)
	if !slices.Contains(library.calls, "restore group "+g) || !slices.Contains(library.calls, "restore "+sh) {
		t.Fatalf("One Undo should bring both back: %v.", library.calls)
	}
}

// space presses Space as typing it: the input writes it.
func space(tester *shellTester) {
	tester.TypeKey(0, input.KeySpace, " ")
	settle(tester)
}

// A Shift-click takes the run as the field is read on the screen, not as
// it ranks: across a row, what stands between the two, and nothing else.
func TestAShiftClickTakesTheRunAsTheFieldStands(t *testing.T) {
	t.Parallel()
	state, library, tester := onField(t, 1260, 850)
	library.extraSheets = 3
	state.SetFieldQuery("$in:Novel")
	settle(tester)
	var row []string
	for _, id := range state.pickOrder() {
		if r, ok := state.field.rowRects[id]; ok && r.Y > 0 {
			row = append(row, id)
		}
	}
	slices.SortFunc(row, func(a, b string) int {
		return int(state.field.rowRects[a].X - state.field.rowRects[b].X)
	})
	if len(row) < 4 {
		t.Fatalf("Four sheets should stand across under the pill: %v.", row)
	}
	if slices.Index(state.field.ranked, row[0]) < slices.Index(state.field.ranked, row[1]) {
		t.Fatalf("The case needs a row whose rank is not its reading: %v.", state.field.ranked)
	}
	state.pickRow(row[1], 0)
	state.pickRow(row[0], input.ModShift)
	if !slices.Equal(state.field.picked, row[:2]) {
		t.Fatalf("Shift-click to the card beside should take the two: %v, not %v.", row[:2], state.field.picked)
	}
	state.pickRow(row[0], 0)
	state.pickRow(row[3], input.ModShift)
	if !slices.Equal(state.field.picked, row) {
		t.Fatalf("Shift-click across the row should take it all, in order: %v, not %v.", row, state.field.picked)
	}
}

func TestRowRectsUpdatePerCardAndOnTranslationWithoutResize(t *testing.T) {
	t.Parallel()
	state, library, tester := onField(t, 1260, 850)
	settle(tester)
	before, ok := state.field.rowRects["sheet:7"]
	if !ok || before.W <= 0 || before.H <= 0 {
		t.Fatalf("expected initial rowRect for sheet:7, got %+v ok=%v", before, ok)
	}
	// Verify distinct cards do not clobber each other's rowRects with the last card's rect.
	other, ok := state.field.rowRects["group:2"]
	if !ok || other.W <= 0 {
		t.Fatalf("expected initial rowRect for group:2, got %+v ok=%v", other, ok)
	}
	if before == other {
		t.Fatalf("expected distinct rowRects for sheet:7 and group:2, both = %+v", before)
	}
	// Add a new sheet in another group / card that shifts positions without resizing existing cards.
	library.extraSheets = 4
	library.rev++
	state.SetFieldQuery("$sort:title")
	settle(tester)
	after, ok := state.field.rowRects["sheet:7"]
	if !ok || after.W <= 0 || after == before {
		t.Fatalf("expected rowRect for sheet:7 to update after card translation without resize, before=%+v after=%+v ok=%v", before, after, ok)
	}
}

func TestFieldShortcutsWorkWhenLaneHasFocus(t *testing.T) {
	t.Parallel()
	state, library, tester := onField(t, 1260, 850)
	settle(tester)

	// Trash a sheet so Undo/Redo are available on the field.
	state.trashSheets([]string{"7"})
	settle(tester)
	if !slices.Contains(library.calls, "trash 7") {
		t.Fatalf("expected trash 7 call, got %v", library.calls)
	}

	// Click empty space in the left lane so focus leaves the search pill and fieldView entirely.
	tester.ClickAt(8, 400)
	settle(tester)
	if state.textFocused {
		t.Fatal("expected focus to leave text input after clicking left lane")
	}

	// Escape should still dismiss active field selection while lane has focus.
	state.pickToggle("sheet:8")
	settle(tester)
	if len(state.field.picked) != 1 {
		t.Fatalf("picked = %v, want 1", state.field.picked)
	}
	tester.Key(0, input.KeyEscape)
	settle(tester)
	if len(state.field.picked) != 0 {
		t.Fatalf("Escape with lane focus did not clear selection: %v", state.field.picked)
	}

	// Undo / Redo shortcuts should still work while lane has focus.
	tester.Key(primaryMod(), input.KeyZ)
	settle(tester)
	if !slices.Contains(library.calls, "restore 7") {
		t.Fatalf("Undo with lane focus did not restore sheet: %v", library.calls)
	}
	beforeRedo := len(library.calls)
	tester.Key(primaryMod()|input.ModShift, input.KeyZ)
	settle(tester)
	if !slices.Contains(library.calls[beforeRedo:], "trash 7") {
		t.Fatalf("Redo with lane focus did not re-trash sheet: %v", library.calls[beforeRedo:])
	}

	// Action-mode Down / Up / Enter should still work while lane has focus.
	state.toggleActions()
	settle(tester)
	if !state.field.acting || state.field.actionAt != -1 {
		t.Fatalf("expected action mode open with actionAt=-1, got acting=%v at=%d", state.field.acting, state.field.actionAt)
	}
	tester.Key(0, input.KeyDown)
	settle(tester)
	if state.field.actionAt != 0 {
		t.Fatalf("Down in action mode with lane focus: actionAt=%d, want 0", state.field.actionAt)
	}
	tester.Key(0, input.KeyEscape)
	settle(tester)
	if state.field.acting {
		t.Fatal("Escape with lane focus did not close action mode")
	}
}
