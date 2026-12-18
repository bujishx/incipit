package shell

import (
	"slices"
	"testing"

	"github.com/ekesti/etch/sys/input"
)

// The trash is emptied from Empty Trash, which stands labelled beside the
// pill while the trash holds anything, the pill's end holding nothing
// more: asking once more before it runs, and gone once it has.
func TestTheTrashEmptiesFromThePillsActions(t *testing.T) {
	t.Parallel()
	state, library, tester := onField(t, 1260, 850)
	if err := tester.Click("Show Trash"); err != nil {
		t.Fatal(err)
	}
	settle(tester)
	if !slices.ContainsFunc(state.fieldActions(), func(a fieldAction) bool { return a.id == emptyTrashKey }) {
		t.Fatal("A trash holding something should be one to empty.")
	}
	if err := tester.Click("Actions"); err == nil {
		t.Fatal("In the trash, the pill's end should hold nothing Empty Trash does not show.")
	}
	pill, _ := tester.Find("Search")
	empty, ok := tester.Find("Empty Trash")
	if !ok || empty.X < pill.X+pill.W || abs(empty.Y+empty.H/2-(pill.Y+pill.H/2)) > 1 {
		t.Fatalf("Empty Trash should stand on the pill's line past its end (%v), at %v.", pill, empty)
	}
	if err := tester.Click("Empty Trash"); err != nil {
		t.Fatal(err)
	}
	settle(tester)
	if slices.Contains(library.calls, "empty trash") {
		t.Fatal("One press should only ask; the trash should not empty yet.")
	}
	if err := tester.Click("Empty Trash — Can’t Undo"); err != nil {
		t.Fatal(err)
	}
	settle(tester)
	if !slices.Contains(library.calls, "empty trash") || state.field.acting {
		t.Fatalf("Pressed again, the trash should empty and the actions close: %v, open %v.", library.calls, state.field.acting)
	}
	// The fake library keeps what it holds: a trash found empty offers
	// nothing.
	state.field.found.cards = nil
	if state.actionsStand() {
		t.Fatal("An empty trash should stand no Empty Trash.")
	}
}

// One thing opens around the pill at a time: the actions put the offered
// keys away, and Escape closes them, the keys coming back.
func TestTheActionsAndTheKeysTakeTurns(t *testing.T) {
	t.Parallel()
	state, _, tester := onField(t, 1260, 850)
	state.Search()
	settle(tester)
	if _, ok := tester.Find("Tag"); !ok {
		t.Fatal("The open pill should offer its keys.")
	}
	if err := tester.Click("Actions"); err != nil {
		t.Fatal(err)
	}
	settle(tester)
	if _, ok := tester.Find("New Sheet"); !ok {
		t.Fatal("At home, the actions should offer a new sheet.")
	}
	if _, ok := tester.Find("Tag"); ok {
		t.Fatal("With the actions open, the keys should be put away.")
	}
	tester.Key(0, input.KeyEscape)
	settle(tester)
	if _, ok := tester.Find("New Sheet"); ok || state.field.acting {
		t.Fatal("Escape should close the actions.")
	}
	if _, ok := tester.Find("Tag"); !ok {
		t.Fatal("The actions closed, the keys should come back.")
	}
}

// The open pill offers no key for the trash: the lane's button is the way
// in, and $trash, written, still stands first among the conditions.
func TestThePillOffersNoTrashKey(t *testing.T) {
	t.Parallel()
	if slices.Contains(filterKeys, "trash") {
		t.Fatal("The open pill should not offer the trash.")
	}
	if keyRank("trash") > keyRank("in") {
		t.Fatal("$trash, written, should still stand before what it is in.")
	}
}

// The actions stand centred on the pill's line, about its end, and close
// on a press anywhere else in the field, the pill too.
func TestTheActionsStandAboutThePillsEnd(t *testing.T) {
	t.Parallel()
	state, _, tester := onField(t, 1260, 850)
	if err := tester.Click("Actions"); err != nil {
		t.Fatal(err)
	}
	settle(tester)
	pill, _ := tester.Find("Search")
	first, _ := tester.Find("New Sheet")
	second, _ := tester.Find("New Group")
	mid := pill.Y + pill.H/2
	if abs((first.Y+first.H/2+second.Y+second.H/2)/2-mid) > 1 || first.X < pill.X+pill.W {
		t.Fatalf("The actions should stand centred on the pill's line (%v), past its end: %v, %v.", pill, first, second)
	}
	tester.ClickAt(pill.X-200, pill.Y+pill.H+200)
	settle(tester)
	if state.field.acting {
		t.Fatal("A press elsewhere should close the actions.")
	}
	if err := tester.Click("Actions"); err != nil {
		t.Fatal(err)
	}
	settle(tester)
	tester.ClickAt(pill.X+pill.W/3, pill.Y+pill.H/2)
	settle(tester)
	if state.field.acting {
		t.Fatal("A press on the pill should close the actions too.")
	}
}

// Five actions stand in an arc: the middle furthest out, those over and
// under it alike, each further one nearer the pill.
func TestFiveActionsStandInAnArc(t *testing.T) {
	t.Parallel()
	at := arc(5, stageRect{X: 100, Y: 0, W: 400, H: 40}, 28, 12, 6)
	if at[2].X != 512 || at[2].Y != 6 {
		t.Fatalf("The middle should stand on the pill's line, gap past its end: %v.", at[2])
	}
	for i := range 2 {
		if at[i].X != at[4-i].X || at[i].X >= at[i+1].X || at[i+1].Y-at[i].Y != 34 {
			t.Fatalf("The arc should be even about the line, nearer the pill further out: %v.", at)
		}
	}
}

// The actions button sits flush inside the pill's 1px border on its
// top, bottom, and right sides, both empty and while searching.
func TestTheActionsButtonFitsInsideThePillsEnd(t *testing.T) {
	t.Parallel()
	_, _, tester := onField(t, 1260, 850)
	check := func(ctx string) {
		t.Helper()
		pill, ok := tester.Find("Search")
		if !ok {
			t.Fatalf("%s: Search pill not found", ctx)
		}
		actions, ok := tester.Find("Actions")
		if !ok {
			t.Fatalf("%s: Actions button not found", ctx)
		}
		if pill.H < 30 {
			t.Fatalf("%s: expected outer Search pill bounds, got %v", ctx, pill)
		}
		topGap := actions.Y - pill.Y
		bottomGap := (pill.Y + pill.H) - (actions.Y + actions.H)
		rightGap := (pill.X + pill.W) - (actions.X + actions.W)
		if abs(topGap-pillBorder) > 0.5 || abs(bottomGap-pillBorder) > 0.5 || abs(rightGap-pillBorder) > 0.5 {
			t.Fatalf("%s: actions %v should sit %dpx inside pill %v (top=%.2f, bottom=%.2f, right=%.2f)",
				ctx, actions, pillBorder, pill, topGap, bottomGap, rightGap)
		}
	}
	check("empty")
	tester.Type("chap")
	settle(tester)
	check("written")
}

// Clicking + while the search pill is unfocused must never focus the pill on
// pointer-down and flash transient suggestion ribbons before pointer-up opens
// the actions.
func TestClickingPlusWhileUnfocusedNeverOpensKeyRibbons(t *testing.T) {
	t.Parallel()
	state, _, tester := onField(t, 1260, 850)
	// Blur the search pill first.
	tester.Key(0, input.KeyEscape)
	settle(tester)
	if state.field.open || state.field.acting {
		t.Fatalf("expected unfocused closed pill, got open=%v acting=%v", state.field.open, state.field.acting)
	}
	actions, ok := tester.Find("Actions")
	if !ok {
		t.Fatal("Actions button not found")
	}
	cx, cy := actions.X+actions.W/2, actions.Y+actions.H/2
	tester.Press(cx, cy)
	for range 3 {
		tester.Frame()
		if state.field.open && !state.field.acting {
			t.Fatal("pointer-down on + opened the pill before pointer-up toggled acting")
		}
		if _, ok := tester.Find("Tag"); ok {
			t.Fatal("pointer-down on + flashed transient Tag ribbon")
		}
	}
	tester.Release(cx, cy)
	tester.Frame()
	if !state.field.acting {
		t.Fatal("pointer-up on + should open actions")
	}
	if _, ok := tester.Find("Tag"); ok {
		t.Fatal("opening actions from unfocused pill should never show Tag ribbon")
	}
	settle(tester)
	if _, ok := tester.Find("New Sheet"); !ok {
		t.Fatal("New Sheet action capsule should appear after clicking +")
	}
}
