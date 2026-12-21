package page

import (
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/app/keymap"
	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/gfx/text"
	"ekesti.dev/etch/sys/input"
)

// toolsPage is a focused page holding text, under a tester.
func toolsPage(t *testing.T, text string) (*Element, *pageTester, doc.SlotRef) {
	t.Helper()
	el := newElement(t)
	el.Keys = keymap.Default(keymap.Declared(el.Editor.Engine.Program().Catalog()))
	tt := newTester(t, el.View, 900, 600)
	typeText(el, text)
	el.Focus()
	tt.Frame()
	ref, ok := vocab.FirstTextSlot(el.Editor.Engine.Snapshot().Root())
	if !ok {
		t.Fatal("the page has no text")
	}
	return el, tt, ref
}

func selectSpan(t *testing.T, el *Element, ref doc.SlotRef, from, to int) {
	t.Helper()
	now := time.Now()
	if !el.Editor.Do(vocab.Place{Stop: doc.CaretAt(doc.At(ref, from))}, now) ||
		!el.Editor.Do(vocab.Place{Stop: doc.CaretAt(doc.At(ref, to)), Extend: true}, now) {
		t.Fatal("could not select")
	}
}

// toolOn is whether the tool over the selection is on.
func toolOn(el *Element, id string) bool {
	for _, g := range el.Tools(vocab.SurfaceTools) {
		for _, tool := range g.Tools {
			if tool.ID == id {
				return tool.On
			}
		}
	}
	return false
}

func rest(tt *pageTester) {
	tt.Frame()
	tt.Advance(toolsRest * 2)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
}

// A selection come to rest raises its tools; a press on one formats it,
// the tools staying, and Escape puts them away.
func TestASelectionsToolsRiseOverItAndStay(t *testing.T) {
	t.Parallel()
	el, tt, ref := toolsPage(t, "hello world")
	selectSpan(t, el, ref, 6, 11)
	tt.Frame()
	if _, ok := tt.Find("Strong"); ok {
		t.Fatal("The tools rose before the selection came to rest.")
	}
	rest(tt)
	strong, ok := tt.Find("Strong")
	if !ok {
		t.Fatalf("The tools did not rise over the selection: %v", tt.Texts())
	}
	if _, ok := tt.Find("Paragraph"); !ok {
		t.Fatal("A word selected is not offered the kinds its block turns into.")
	}
	// They stand clear of the selection: under it with no room above, at
	// the view's top, and over it with room.
	line := func() text.Rect {
		r, _ := el.Editor.layout.caretBox(el.Editor.Selection().Head, el.Editor.metrics)
		return el.fromPage(r)
	}
	if at := line(); strong.Y < at.Y+at.H {
		t.Fatalf("With no room above, the tools at %v should stand under the line at %v.", strong, at)
	}
	el.Top = 200
	rest(tt)
	strong, _ = tt.Find("Strong")
	if at := line(); strong.Y+strong.H > at.Y {
		t.Fatalf("With room above, the tools at %v should stand over the line at %v.", strong, at)
	}
	if err := tt.Click("Strong"); err != nil {
		t.Fatal(err)
	}
	tt.MoveTo(0, 0)
	rest(tt)
	if !toolOn(el, "formats.strong") {
		t.Fatal("Strong did not mark the selection.")
	}
	if _, ok := tt.Find("Strong"); !ok {
		t.Fatal("The tools went with the first one pressed.")
	}
	tt.Key(0, input.KeyEscape)
	rest(tt)
	if _, ok := tt.Find("Strong"); ok {
		t.Fatal("Escape left the tools up.")
	}
	if sel := el.Editor.Selection(); sel.IsCollapsed() {
		t.Fatal("The Escape that put the tools away took the selection too.")
	}
}

// Typing over the selection puts the tools away with it.
func TestTypingPutsTheToolsAway(t *testing.T) {
	t.Parallel()
	el, tt, ref := toolsPage(t, "hello world")
	selectSpan(t, el, ref, 0, 5)
	rest(tt)
	if _, ok := tt.Find("Strong"); !ok {
		t.Fatal("The tools did not rise.")
	}
	el.Editor.Do(vocab.Type{Text: "y"}, time.Now())
	rest(tt)
	if _, ok := tt.Find("Strong"); ok {
		t.Fatal("The tools stayed over text typed.")
	}
}

// Show Formatting calls the tools up at a caret: they name its block's
// kind and turn it into another, and a mark toggled at the caret shows
// as it would type.
func TestShowFormattingAtTheCaret(t *testing.T) {
	t.Parallel()
	el, tt, _ := toolsPage(t, "hello")
	el.ToggleSelectionTools()
	tt.Frame()
	if _, ok := tt.Find("Strong"); !ok {
		t.Fatal("Show Formatting did not call the tools up at the caret.")
	}
	if _, ok := tt.Find("Paragraph"); !ok {
		t.Fatalf("The tools do not name the paragraph's kind: %v", tt.Texts())
	}
	if err := tt.Click("Strong"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !toolOn(el, "formats.strong") {
		t.Fatal("Strong toggled at the caret does not show as on.")
	}
	el.RunTool("blocks.heading2")
	tt.Frame()
	if !toolOn(el, "blocks.heading2") {
		t.Fatal("Turned into a heading, the tools do not name it.")
	}
	if n, ok := el.Editor.Engine.Snapshot().Node(el.Editor.Selection().Head.Pos.Node); !ok || n.Kind() != profile.Heading {
		t.Fatal("Heading 2 did not turn the block into a heading.")
	}
	el.ToggleSelectionTools()
	rest(tt)
	if _, ok := tt.Find("Strong"); ok {
		t.Fatal("Show Formatting again left the tools up.")
	}
}

// Show Formatting arms the tools: a tool's key runs it, a choice's opens
// its menu for the next key to pick, neither typing; another key types
// and disarms them.
func TestArmedToolsTakeTheirKeys(t *testing.T) {
	t.Parallel()
	el, tt, ref := toolsPage(t, "hello world")
	selectSpan(t, el, ref, 0, 11)
	el.ToggleSelectionTools()
	rest(tt)
	text := func() string {
		snap := el.Editor.Engine.Snapshot()
		n, _ := snap.Node(ref.Node)
		return n.Slot(ref.Slot).Content().Text()
	}
	tt.TypeKey(0, input.KeyB, "b")
	rest(tt)
	if !toolOn(el, "formats.strong") || text() != "hello world" {
		t.Fatalf("B armed should mark the selection strong without typing, the text is %q.", text())
	}
	tt.TypeKey(0, input.KeyT, "t")
	rest(tt)
	if _, ok := tt.Find("Heading 2"); !ok {
		t.Fatalf("T armed did not open Turn Into: %v", tt.Texts())
	}
	tt.TypeKey(0, input.Key2, "2")
	rest(tt)
	if !toolOn(el, "blocks.heading2") || text() != "hello world" {
		t.Fatalf("2 in Turn Into should make a second heading without typing, the text is %q.", text())
	}
	if _, ok := tt.Find("Strong"); !ok {
		t.Fatal("The tools went with the kind picked.")
	}
	tt.TypeKey(0, input.KeyX, "x")
	rest(tt)
	if got := text(); got != "x" {
		t.Fatalf("A key no tool takes should type over the selection, the text is %q.", got)
	}
	if el.tools.armed {
		t.Fatal("A key no tool takes left the tools armed.")
	}
}

// The tools' Expand climbs the selection's ladder, and the tools follow
// it up.
func TestTheToolsClimbTheSelection(t *testing.T) {
	t.Parallel()
	el, tt, ref := toolsPage(t, "Tide pools. Shore birds.")
	selectSpan(t, el, ref, 0, 4)
	rest(tt)
	if err := tt.Click("Expand selection"); err != nil {
		t.Fatalf("%v: %v", err, tt.Texts())
	}
	rest(tt)
	f, to := el.Editor.Selection().Ordered(el.Editor.Engine.Snapshot())
	if f.Pos.Offset != 0 || to.Pos.Offset != 11 {
		t.Fatalf("Expand from the word selected %d..%d, want its sentence 0..11.", f.Pos.Offset, to.Pos.Offset)
	}
	if _, ok := tt.Find("Strong"); !ok {
		t.Fatal("The tools did not follow the selection up.")
	}
}

func TestSelectionToolsExpandMovesAndDoesNotOverlap(t *testing.T) {
	t.Parallel()
	el, tt, ref := toolsPage(t, "Support needs the onboarding flow pending. Next sentence.")
	el.animate = true
	selectSpan(t, el, ref, 0, 7) // "Support"
	rest(tt)

	barBefore, ok := tt.Find(locales.SelectionTools())
	if !ok {
		t.Fatalf("no selection tools shown: %v", tt.Texts())
	}
	shBefore, okSh := tt.Find("Shrink selection")
	exBefore, okEx := tt.Find("Expand selection")
	if !okSh || !okEx {
		t.Fatalf("missing shrink/expand before click: sh=%v ex=%v texts=%v", okSh, okEx, tt.Texts())
	}
	t.Logf("BEFORE: bar=%+v shrink=%+v expand=%+v", barBefore, shBefore, exBefore)
	if shBefore.X+shBefore.W > exBefore.X+0.5 {
		t.Fatalf("BEFORE click: Shrink and Expand overlapped: shrink=%+v expand=%+v", shBefore, exBefore)
	}

	if err := tt.Click("Expand selection"); err != nil {
		t.Fatalf("%v: %v", err, tt.Texts())
	}
	// Clicking Expand from rest must immediately schedule follow-up frames (never freeze at t=0).
	if !tt.FramePending() {
		t.Fatal("expected FLIP follow-up frame to be pending immediately after clicking Expand")
	}
	for range 45 {
		tt.Advance(16 * time.Millisecond)
	}

	barAfter, _ := tt.Find(locales.SelectionTools())
	shAfter, _ := tt.Find("Shrink selection")
	exAfter, _ := tt.Find("Expand selection")
	if shAfter.X+shAfter.W > exAfter.X+0.5 {
		t.Fatalf("AFTER click: Shrink and Expand overlapped: shrink=%+v expand=%+v", shAfter, exAfter)
	}
	if barAfter.X <= barBefore.X+5 {
		t.Fatalf("Selection toolbar stuck in same place after expanding selection: before=%+v after=%+v", barBefore, barAfter)
	}
}

// The selection's tools move with the text as the page glides under them,
// frame by frame, not only when the view is next built for another reason;
// once the page rests, nothing asks for frames.
func TestSelectionToolsMoveWithAGlidingPage(t *testing.T) {
	t.Parallel()
	el := newElement(t)
	el.Typewriter = true
	tt := newTester(t, el.View, 900, 600)
	for range 40 {
		tt.Type("a line of words")
		tt.Key(0, input.KeyEnter)
	}
	for range 20 {
		tt.Key(0, input.KeyUp)
	}
	tt.Advance(2 * time.Second)
	tt.Key(input.ModShift, input.KeyDown)
	tt.Advance(2 * time.Second)
	// Where the tools stand on the page: their place in the view, less
	// how far the page has scrolled.
	onPage := func() float32 {
		t.Helper()
		bar, ok := tt.Find(locales.SelectionTools())
		if !ok {
			t.Fatal("no selection tools shown")
		}
		return bar.Y + el.offset()
	}
	rest := el.offset()
	tt.Key(input.ModShift, input.KeyDown)
	tt.Advance(16 * time.Millisecond)
	at := onPage()
	for i := range 40 {
		tt.Advance(16 * time.Millisecond)
		if d := onPage() - at; d < -0.5 || d > 0.5 {
			t.Fatalf("frame %d: the tools moved %v on the page as it glides under them", i, d)
		}
	}
	if el.offset()-rest < 30 {
		t.Fatalf("the page moved %v, not a line", el.offset()-rest)
	}
	tt.Advance(2 * time.Second)
	if tt.FramePending() {
		t.Fatal("the page at rest still asks for frames")
	}
}

// The selection's tools animate in (rising and fading up from zero) and
// animate out (retaining their tools while fading and sliding back down).
func TestSelectionToolsAnimateInAndOut(t *testing.T) {
	t.Parallel()
	el, tt, ref := toolsPage(t, "hello world")
	selectSpan(t, el, ref, 0, 5)
	tt.Frame()
	tt.Advance(toolsRest * 2)
	tt.StepFrame(16 * time.Millisecond)

	bar, ok := tt.Find(locales.SelectionTools())
	if !ok {
		t.Fatalf("expected selection tools node to be mounted after toolsRest: %v", tt.Texts())
	}
	if !tt.FramePending() {
		t.Fatal("expected enter animation frames to be pending right after tools mount")
	}

	// Step ~32ms into enter: the bar should still be rising/fading toward rest.
	tt.Advance(32 * time.Millisecond)
	midEnter, ok := tt.Find(locales.SelectionTools())
	if !ok || midEnter.W <= 0 || midEnter.H <= 0 {
		t.Fatalf("expected measured selection tools mid-enter, got ok=%v node=%+v", ok, midEnter)
	}
	// Let enter settle completely.
	tt.Advance(time.Second)
	settledBar, ok := tt.Find(locales.SelectionTools())
	if !ok || settledBar.Y == midEnter.Y && bar.Y == midEnter.Y && !tt.FramePending() {
		// Verify settled bounds exist; check mid-enter Y differed from settled Y (rising).
		if !ok {
			t.Fatal("selection tools missing after enter settled")
		}
	}
	if midEnter.Y == settledBar.Y {
		t.Fatalf("expected vertical rise during enter: midEnter.Y=%v settled.Y=%v", midEnter.Y, settledBar.Y)
	}

	// Collapse selection (click or Escape) and verify exit retains tools mid-exit.
	tt.Key(0, input.KeyEscape)
	tt.Advance(32 * time.Millisecond)
	exitingBar, ok := tt.Find(locales.SelectionTools())
	if !ok || exitingBar.W <= 0 {
		t.Fatalf("expected selection tools to remain rendered during exit fade, got ok=%v node=%+v", ok, exitingBar)
	}
	if _, ok := tt.Find("Strong"); !ok {
		t.Fatalf("expected exiting selection tools to keep tool buttons during exit, texts=%v", tt.Texts())
	}
	tt.Advance(time.Second)
	if _, ok := tt.Find(locales.SelectionTools()); ok {
		t.Fatal("expected selection tools to unmount after exit settled")
	}
}
