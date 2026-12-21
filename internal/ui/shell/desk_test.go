package shell

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/ui/theme"
	"ekesti.dev/etch/ui"
)

// onDesk is the shell with a sheet open on the desk.
func onDesk(t *testing.T) (*State, *fakeLibrary, *shellTester) {
	t.Helper()
	state, library := libraryState()
	library.desk = state
	tester := newShellTester(t, state.View, 1260, 850)
	settle(tester)
	return state, library, tester
}

// openOnDesk opens page as the window does: beside the sheet in front, or
// in its place, and in front.
func openOnDesk(state *State, page Page, inPlace bool) {
	at := slices.IndexFunc(state.Open, func(p Page) bool { return p.ID == page.ID })
	if at < 0 {
		front := slices.IndexFunc(state.Open, func(p Page) bool { return p.Column == state.ActiveColumn })
		state.Open = slices.Insert(state.Open, front+1, page)
		if inPlace && front >= 0 {
			state.Open = slices.Delete(state.Open, front, front+1)
		}
	}
	inFront(state, page.ID)
}

// sheetPage is a sheet open in a column of its own, the column named as
// the sheet is.
func sheetPage(id, title string) Page { return Page{ID: id, Column: id, Title: title} }

// inFront brings the column named id, holding sheet id, in front.
func inFront(state *State, id string) { state.ActivePage, state.ActiveColumn = id, id }

// joining opens sheets one after another, each beside the one before.
func joining(state *State, tester *shellTester, pages ...Page) {
	for _, page := range pages {
		openOnDesk(state, page, false)
		tester.Frame()
	}
	settle(tester)
}

func sheetPages(ids ...string) []Page {
	var pages []Page
	for _, id := range ids {
		pages = append(pages, sheetPage(id, "Sheet "+id))
	}
	return pages
}

// gapAfter is where, across the window, the line after the strip's i-th
// column stands.
func gapAfter(state *State, i int) float32 {
	sp := state.desk.spans[i]
	return float32(state.desk.viewport.X) - state.stripX() + sp.End() + columnGap/2
}

// closeColumn presses close in the column labelled column, its head shown
// with the pointer on it.
func closeColumn(tester *shellTester, column, close string) error {
	if col, ok := tester.Find(column); ok {
		tester.Move(col.X+col.W/2, col.Y+col.H/2)
		settle(tester)
	}
	return tester.Click(close)
}

// closeSheet closes the sheet titled title.
func closeSheet(tester *shellTester, title string) error {
	return closeColumn(tester, title, "Close "+title)
}

// columnsOf names the desk's open sheet columns by id.
func columnsOf(state *State) []string {
	var out []string
	for _, col := range state.deskColumns() {
		out = append(out, col.sheet)
	}
	return out
}

// One sheet alone fills the desk, its text at reading measure, centred.
func TestOneSheetFillsTheDesk(t *testing.T) {
	t.Parallel()
	state, _, tester := onDesk(t)
	var frame SheetFrame
	state.Sheet = func(c *ui.Ctx, _ Page, f SheetFrame) { frame = f; ui.Text(c, "Body", ui.TextStyle{}) }
	settle(tester)
	if spans := state.desk.spans; len(spans) != 1 || abs(spans[0].W-float32(state.desk.viewport.W)) > 1 {
		t.Fatalf("One sheet should fill the desk, %v wide, but the strip holds %+v.", float32(state.desk.viewport.W), spans)
	}
	if want := frame.Prose.Inset(frame.LayoutWidth); frame.Inset != want || want <= 0 {
		t.Fatalf("Its text should be centred at reading measure, inset %v, but it is inset %v.", want, frame.Inset)
	}
}

// Two sheets share the desk by halves; more go two or three to a window,
// three where a third still holds a page.
func TestSheetsShareTheDeskByHalvesOrThirds(t *testing.T) {
	t.Parallel()
	for _, window := range []struct {
		width  float32
		sheets []string
		n      float32
	}{{1260, []string{"7"}, 2}, {2600, []string{"7"}, 2}, {2600, []string{"7", "8"}, 3}} {
		state, library := libraryState()
		library.desk = state
		tester := newShellTester(t, state.View, int(window.width), 850)
		settle(tester)
		joining(state, tester, sheetPages(window.sheets...)...)
		want := (window.width - columnGap*(window.n-1)) / window.n
		spans := state.desk.spans
		if len(spans) != len(window.sheets)+1 {
			t.Fatalf("At %v across, the strip should hold %d sheets, but it holds %+v.", window.width, len(window.sheets)+1, spans)
		}
		for _, sp := range spans {
			if abs(sp.W-want) > 1 {
				t.Fatalf("At %v across with %d sheets, each should be %v wide, but the strip holds %+v.",
					window.width, len(window.sheets)+1, want, spans)
			}
		}
	}
}

// A sheet opened in place takes the place of the one in front.
func TestASheetOpenedInPlaceTakesTheFrontsPlace(t *testing.T) {
	t.Parallel()
	state, library, tester := onDesk(t)
	joining(state, tester, sheetPages("7")...)
	inFront(state, "1")
	tester.Frame()
	library.OpenSheet("8", false)
	settle(tester)
	if cols := columnsOf(state); !slices.Equal(cols, []string{"8", "7"}) {
		t.Fatalf("The sheet should take the place of the one in front, but the desk holds %v.", cols)
	}
}

// The desk holds its sheets at once, each written in where it stands; the
// pointer coming onto one brings it in front, and its head closes it.
func TestTheDeskHoldsItsSheetsAtOnce(t *testing.T) {
	t.Parallel()
	state, _, tester := onDesk(t)
	focused := map[string]bool{}
	state.Sheet = func(c *ui.Ctx, page Page, frame SheetFrame) {
		id := page.ID
		focused[id] = frame.Focus
		ui.Text(c, "Body of "+id, ui.TextStyle{})
	}
	var selected, closed []string
	state.SelectColumn = func(id string) { selected = append(selected, id); inFront(state, id) }
	state.CloseColumnID = func(id string) {
		closed = append(closed, id)
		at := slices.IndexFunc(state.Open, func(p Page) bool { return p.Column == id })
		state.Open = slices.Delete(state.Open, at, at+1)
		if state.ActivePage == id {
			inFront(state, "")
			if len(state.Open) > 0 {
				inFront(state, state.Open[min(at, len(state.Open)-1)].ID)
			}
		}
	}
	joining(state, tester, sheetPage("7", "Chapter"), sheetPage("8", "Draft"))
	inFront(state, "7")
	tester.Frame()
	settle(tester)
	if !tester.HasText("Body of 1") || !tester.HasText("Body of 7") || !tester.HasText("Body of 8") {
		t.Fatalf("Every sheet on the desk should stand there, but it shows %#v.", tester.Texts())
	}
	if !focused["7"] || focused["8"] {
		t.Fatalf("Only the sheet in front should take the focus, but the frames ask %v.", focused)
	}
	draft, ok := tester.Find("Body of 8")
	if !ok {
		t.Fatal("Draft should show.")
	}
	tester.Move(draft.X+4, draft.Y+draft.H/2)
	tester.Frame()
	settle(tester)
	if !slices.Equal(selected, []string{"8"}) {
		t.Fatalf("The pointer coming onto a sheet should bring it in front, but the sheets selected are %v.", selected)
	}
	if err := closeSheet(tester, "Draft"); err != nil {
		t.Fatal(err)
	}
	settle(tester)
	if !slices.Equal(closed, []string{"8"}) || state.ActivePage != "7" {
		t.Fatalf("Closing the sheet in front should bring the one beside it in front, but %v closed and %q is in front.",
			closed, state.ActivePage)
	}
}

// The strip goes to the sheet that comes in front, and a drag on the line
// between columns moves it along, coming to rest at a column.
func TestTheStripFollowsTheFrontAndPansByDrag(t *testing.T) {
	t.Parallel()
	state, _, tester := onDesk(t)
	state.Sheet = func(c *ui.Ctx, page Page, _ SheetFrame) { ui.Text(c, "Body of "+page.ID, ui.TextStyle{}) }
	state.SelectColumn = func(id string) { inFront(state, id) }
	joining(state, tester, sheetPages("7", "8", "9", "10")...)
	inFront(state, "7")
	tester.Frame()
	settle(tester)
	before := state.stripX()
	inFront(state, "10")
	tester.Frame()
	settle(tester)
	last := state.stripX()
	if last <= before {
		t.Fatalf("The strip should go to the sheet in front, but it stayed at %v.", last)
	}
	x, y := gapAfter(state, 3), float32(400)
	tester.Press(x, y)
	for i := 1; i <= 10; i++ {
		tester.Move(x+float32(i)*30, y)
		tester.Advance(16 * time.Millisecond)
		tester.Frame()
	}
	if moved := last - state.stripX(); moved < 200 {
		t.Fatalf("A drag on the strip should move it along, but it moved %v.", moved)
	}
	tester.Release(x+300, y)
	tester.Frame()
	settle(tester)
	rest := state.stripX()
	settle(tester)
	if state.stripX() != rest {
		t.Fatalf("The strip should come to rest, but it went on from %v to %v.", rest, state.stripX())
	}
}

// The strip goes where it is scrolled, and pins to a column's start only
// once it comes to rest near one, the fingers lifted; far from any, it
// stays where it stopped.
func TestTheStripPinsToAColumnItComesToRestNear(t *testing.T) {
	t.Parallel()
	state, _, tester := onDesk(t)
	joining(state, tester, sheetPages("7", "8", "9", "10")...)
	state.desk.strip.ScrollTo(0, 0)
	settle(tester)
	rests := stageRests(state.desk.spans, state.stripMaxX())
	scroll := func(dx float32) {
		tester.Scroll(600, 400, dx, 0)
		tester.Frame()
		tester.Scroll(600, 400, 0, 0) // the fingers lift
		settle(tester)
	}
	scroll(rests[1] - 30)
	if abs(state.stripX()-rests[1]) > 1 {
		t.Fatalf("Coming to rest 30 short of a column, the strip should pin to it at %v, but it is at %v.",
			rests[1], state.stripX())
	}
	mid := (rests[1] + rests[2]) / 2
	scroll(mid - state.stripX())
	if abs(state.stripX()-mid) > 1 {
		t.Fatalf("Coming to rest far from any column, the strip should stay at %v, but it went to %v.",
			mid, state.stripX())
	}
}

// The strip stretches past its start, as the lists do, and comes back.
func TestTheStripStretchesPastItsEnds(t *testing.T) {
	t.Parallel()
	state, _, tester := onDesk(t)
	state.desk.strip.ScrollTo(0, 0)
	settle(tester)
	tester.Scroll(600, 400, -80, 0)
	tester.Frame()
	if x := state.stripX(); x >= 0 {
		t.Fatalf("Scrolled past its start, the strip should stretch (offset < 0), got %v.", x)
	}
	tester.Scroll(600, 400, 0, 0)
	settle(tester)
	if x := state.stripX(); x != 0 {
		t.Fatalf("Let go, the strip should come back to its start, but it is at %v.", x)
	}
	// Discrete mouse wheel at start should also overscroll and settle cleanly.
	tester.Wheel(600, 400, -99, 0)
	tester.Frame()
	if x := state.stripX(); x >= 0 {
		t.Fatalf("Wheel past start should overscroll (offset < 0), got %v.", x)
	}
	settle(tester)
	if x := state.stripX(); x != 0 {
		t.Fatalf("Wheel overscroll should settle back to 0, got %v.", x)
	}
}

// The scrubber goes to a column pressed in it, and a drag on it moves the
// strip, coming to rest at a column.
func TestTheScrubberMovesTheStrip(t *testing.T) {
	t.Parallel()
	state, _, tester := onDesk(t)
	joining(state, tester, sheetPages("7", "8", "9", "10")...)
	inFront(state, "7")
	tester.Frame()
	settle(tester)
	// The scrubber shows while the strip moves, as it did coming to the
	// sheet in front.
	state.desk.strip.ScrollTo(1, 0)
	tester.Frame()
	bar, ok := tester.Find("Desk overview")
	if !ok {
		t.Fatal("The scrubber should show while the strip moves.")
	}
	spans := state.desk.spans
	f := (bar.W - 8) / spans[len(spans)-1].End()
	tester.Press(bar.X+4+(spans[3].X+10)*f, bar.Y+bar.H/2)
	tester.Release(bar.X+4+(spans[3].X+10)*f, bar.Y+bar.H/2)
	tester.Frame()
	settle(tester)
	if want := stageRests(state.desk.spans, state.stripMaxX())[3]; abs(state.stripX()-want) > 1 {
		t.Fatalf("A column pressed in the scrubber should come to the strip's start at %v, but the strip is at %v.",
			want, state.stripX())
	}
	x, y := bar.X+bar.W-6, bar.Y+bar.H/2
	before := state.stripX()
	tester.Press(x, y)
	for i := 1; i <= 5; i++ {
		tester.Move(x-float32(i)*8, y)
		tester.Advance(16 * time.Millisecond)
		tester.Frame()
	}
	tester.Release(x-40, y)
	tester.Frame()
	settle(tester)
	if rest := state.stripX(); rest >= before {
		t.Fatalf("A drag back on the scrubber should bring the strip back, but it went from %v to %v.", before, rest)
	}
}

// A column closing at the strip's end closes up where it is: the strip is
// not cut back under it at once, but eases back after it.
func TestClosingAColumnEasesTheStripBack(t *testing.T) {
	t.Parallel()
	state, _, tester := onDesk(t)
	state.Appearance.Motion = true
	state.CloseColumnID = func(id string) {
		at := slices.IndexFunc(state.Open, func(p Page) bool { return p.Column == id })
		if at >= 0 {
			state.Open = slices.Delete(state.Open, at, at+1)
		}
	}
	joining(state, tester, sheetPage("7", "Sheet 7"), sheetPage("8", "Sheet 8"), sheetPage("9", "Sheet 9"))
	settle(tester)
	before := state.stripX()
	if before <= 0 {
		t.Fatal("The test needs the strip scrolled along.")
	}
	if err := closeSheet(tester, "Sheet 9"); err != nil {
		t.Fatal(err)
	}
	tester.Advance(16 * time.Millisecond)
	tester.Frame()
	if jump := before - state.stripX(); jump > 40 {
		t.Fatalf("Closing a column, the strip should ease back, but it jumped %v at once.", jump)
	}
	settle(tester)
	if state.stripX() >= before {
		t.Fatalf("Once it has closed, the strip should have come back, but it stands at %v from %v.",
			state.stripX(), before)
	}
}

// The column in front follows the pointer: moved onto a sheet's column,
// it brings that sheet in front and gives its page the keyboard, the strip
// staying where it is, unless a field of the shell is being written in.
func TestThePointerBringsTheColumnUnderItInFront(t *testing.T) {
	t.Parallel()
	state, _, tester := onDesk(t)
	var claimed []string
	state.Sheet = func(c *ui.Ctx, page Page, frame SheetFrame) {
		id := page.ID
		if frame.Claim {
			claimed = append(claimed, id)
		}
		ui.Text(c, "Body of "+id, ui.TextStyle{})
	}
	state.SelectColumn = func(id string) { inFront(state, id) }
	joining(state, tester, sheetPages("7")...)
	inFront(state, "1")
	tester.Frame()
	settle(tester)
	strip := state.stripX()
	body, ok := tester.Find("Body of 7")
	if !ok {
		t.Fatalf("The second sheet should show, but the strip shows %#v.", tester.Texts())
	}
	tester.Move(body.X+body.W/2, body.Y+body.H/2)
	tester.Frame()
	settle(tester)
	if state.ActivePage != "7" || !slices.Contains(claimed, "7") {
		t.Fatalf("The pointer moved onto a sheet should bring it in front and give it the keyboard, but %q is in front (claimed %v).",
			state.ActivePage, claimed)
	}
	if state.stripX() != strip {
		t.Fatalf("A sheet the pointer brings in front is where it is: the strip should stay at %v, but went to %v.",
			strip, state.stripX())
	}
	// The strip moved under the pointer at rest brings nothing in front.
	state.stripAt(state.stripMaxX())
	tester.Frame()
	settle(tester)
	if state.ActivePage != "7" || state.desk.at != "sheet-7" {
		t.Fatalf("The strip moving under the pointer should bring nothing in front, but %q came.", state.desk.at)
	}
	// Writing in a field of the shell, the keyboard stays there.
	state.FindRequested = true
	claimed = nil
	state.stripAt(0)
	settle(tester)
	if body, ok = tester.Find("Body of 1"); !ok {
		t.Fatalf("The first sheet should show, but the strip shows %#v.", tester.Texts())
	}
	tester.Move(body.X+body.W/2, body.Y+body.H/2)
	tester.Frame()
	settle(tester)
	if state.ActivePage != "1" || len(claimed) != 0 {
		t.Fatalf("Writing in a field, the pointer should bring the sheet in front and leave the keyboard, but %q is in front (claimed %v).",
			state.ActivePage, claimed)
	}
}

// The pill's start and the divider bound one square button back to the
// field, with equal room on its two sides, at every UI size; the sheet's
// close button stands alone at the head's end.
func TestTheSheetHeadPutsBackAtItsStartAndCloseAtItsEnd(t *testing.T) {
	t.Parallel()
	for _, size := range []float32{12, 16, 24} {
		state, _ := libraryState()
		state.Settings.UIFontSize = size
		semantic := state.Settings.Semantic()
		tester := newShellTester(t, func(c *ui.Ctx) {
			theme.Provide(c, state.Settings, semantic, func() {
				ui.Col(c).Fill().Body(func() {
					state.sheetHead(c, semantic, sheetPage("1", "A place to begin"),
						size/theme.DefaultUIFontSize, 0, 0, ui.ConstChannel(1), 1, false)
				})
			})
		}, 520, 80)
		tester.SetTitleBar(ui.TitleBar{Height: 64})
		tester.Frame()
		pill, hasPill := tester.Find("Column")
		back, hasBack := tester.Find("Back to the Field")
		info, hasInfo := tester.Find("Sheet")
		close, hasClose := tester.Find("Close A place to begin")
		if !hasPill || !hasBack || !hasInfo || !hasClose {
			t.Fatal("The sheet's title, its pill, back and close should show.")
		}
		// The divider is one DIP wide, directly before the title group.
		before := back.X - pill.X
		after := info.X - 1 - (back.X + back.W)
		if abs(before-after) > 0.5 || abs(back.W-back.H) > 0.5 {
			t.Fatalf("At UI size %v, back should be square with equal room beside the pill's start and the divider, but it is %v with gaps %v and %v.",
				size, back, before, after)
		}
		if close.X < 400 || close.X <= info.X+info.W {
			t.Fatalf("At UI size %v, close should stand at the head's end, but it is at %v.", size, close)
		}
	}
}

// A column opening beside the only one, as a split does, shares the
// window with it: the strip stays where it is as the two make room, never
// travelling toward where the new one stands on the way and back; one
// opening past the window's edge is travelled to as it opens, only ever
// forward.
func TestAColumnOpeningIsTravelledToWhereItSettles(t *testing.T) {
	t.Parallel()
	state, _, tester := onDesk(t)
	state.Appearance.Motion = true
	state.Open = nil
	joining(state, tester, sheetPage("7", "Seven"))
	split := func() {
		at := slices.IndexFunc(state.Open, func(p Page) bool { return p.Column == state.ActiveColumn })
		state.Open = slices.Insert(state.Open, at+1, Page{ID: state.ActivePage, Column: "split-" + state.ActiveColumn, Title: "Split"})
		state.ActiveColumn = "split-" + state.ActiveColumn
	}
	split()
	for range 40 {
		tester.Advance(16 * time.Millisecond)
		tester.Frame()
		if state.stripX() > 0.5 {
			t.Fatalf("The strip travelled to %v while both columns fit the window.", state.stripX())
		}
	}
	joining(state, tester, sheetPage("8", "Eight"))
	settle(tester)
	split()
	last := state.stripX()
	for range 40 {
		tester.Advance(16 * time.Millisecond)
		tester.Frame()
		if x := state.stripX(); x < last-0.5 {
			t.Fatalf("The strip went back from %v to %v on its way to the new column.", last, x)
		} else {
			last = x
		}
	}
	sp := state.desk.spans[len(state.desk.spans)-1]
	if end := sp.End() - state.stripX(); end > float32(state.desk.viewport.W)+1 {
		t.Fatalf("The new column ends %v past the window's %v.", end, float32(state.desk.viewport.W))
	}
}

// Where the window's buttons stand at the title line's end, as on Windows,
// a sheet's head keeps its close button clear of them, and its start
// stays at the column's edge, no room kept for traffic lights there are
// none of; where the traffic lights stand at its start, as on macOS, the
// head keeps clear of them and its close button goes to the column's end.
func TestTheSheetHeadKeepsClearOfTheWindowsControls(t *testing.T) {
	t.Parallel()
	for _, bar := range []ui.TitleBar{{Height: 32, Right: 138}, {Height: 40, Left: 76}} {
		state, _, tester := onDesk(t)
		tester.SetTitleBar(bar)
		tester.Move(600, 400)
		settle(tester)
		close, ok := tester.Find("Close " + state.Open[0].Title)
		back, ok2 := tester.Find("Back to the Field")
		if !ok || !ok2 {
			t.Fatalf("The head should show its buttons: %v", tester.Texts())
		}
		w := float32(1260)
		if close.X+close.W > w-float32(bar.Right)-chromeInset+0.5 {
			t.Fatalf("Under %+v, close %v should keep clear of the window's buttons.", bar, close)
		}
		if bar.Right == 0 && close.X+close.W < w-chromeInset-2*close.W {
			t.Fatalf("Under %+v, close %v should stand at the column's end.", bar, close)
		}
		if back.X < float32(bar.Left) || bar.Left == 0 && back.X > 2*chromeInset+back.W {
			t.Fatalf("Under %+v, back %v should stand clear of the lights, and no further in.", bar, back)
		}
	}
}

func TestEmptyDeskAndHorizonStatsVisibleInBounds(t *testing.T) {
	state, _, tester := onField(t, 1260, 850)
	if len(state.Open) != 0 {
		state.Open = nil
		tester.Frame()
		settle(tester)
	}

	nodes := tester.tv.Root().Dev().TreeSnapshot()
	var sawSheetUnit, sawWordUnit, sawDigitInStats bool
	var statsY float64 = -1
	var textDump []string
	for _, n := range nodes {
		txt := strings.TrimSpace(n.Text)
		if txt == "" {
			continue
		}
		textDump = append(textDump, fmt.Sprintf("%q@(%.1f,%.1f,%.1fx%.1f,vis=%v)", txt, n.Bounds.X, n.Bounds.Y, n.Bounds.W, n.Bounds.H, n.Visible))
		if txt == "sheet" || txt == "sheets" || txt == "word" || txt == "words" {
			if !n.Visible || n.Bounds.W <= 0 || n.Bounds.H <= 0 || n.Bounds.Y <= 100 || n.Bounds.Y+n.Bounds.H >= 850 {
				t.Fatalf("horizon stats unit %q out of viewport bounds: %+v", txt, n)
			}
			statsY = n.Bounds.Y
			if txt == "sheet" || txt == "sheets" {
				sawSheetUnit = true
			}
			if txt == "word" || txt == "words" {
				sawWordUnit = true
			}
		}
	}
	if !sawSheetUnit || !sawWordUnit {
		t.Fatalf("expected sheet and word units in horizon stats, got texts=%v", textDump)
	}
	for _, n := range nodes {
		txt := strings.TrimSpace(n.Text)
		if len(txt) > 0 && txt[0] >= '0' && txt[0] <= '9' && n.Bounds.Y >= statsY-24 && n.Bounds.Y <= statsY+24 {
			if !n.Visible || n.Bounds.W <= 0 || n.Bounds.H <= 0 {
				t.Fatalf("horizon stats digit %q invisible/zero-sized: %+v", txt, n)
			}
			sawDigitInStats = true
		}
	}
	if !sawDigitInStats {
		t.Fatalf("expected visible rolling digit nodes aligned near horizon stats Y=%.1f; texts=%v", statsY, textDump)
	}

	// Verify empty desk preview geometry sits inside deskRest bounds (not pushed below Y>=850).
	rest := state.deskRest(1260, 850)
	var deskNodeInRest bool
	for _, n := range nodes {
		if n.Visible && n.Bounds.X >= float64(rest.X)-8 && n.Bounds.X+n.Bounds.W <= 1268 &&
			n.Bounds.Y >= float64(rest.Y)-8 && n.Bounds.Y+n.Bounds.H <= float64(rest.Y+rest.H)+8 &&
			n.Bounds.W > 10 && n.Bounds.H > 10 {
			deskNodeInRest = true
		}
		if n.Visible && n.Bounds.X >= float64(rest.X)-8 && n.Bounds.Y >= 850 {
			t.Fatalf("empty desk node overflowed below viewport bottom (broken flow layout): %+v", n)
		}
	}
	if !deskNodeInRest {
		t.Fatalf("expected visible empty desk preview node inside deskRest %+v", rest)
	}
}
