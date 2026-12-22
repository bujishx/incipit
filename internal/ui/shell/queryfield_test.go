package shell

import (
	"slices"
	"testing"
	"time"

	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
	"github.com/caelyreth/incipit/internal/text/query"
	"github.com/caelyreth/incipit/locales"
)

func TestQueryFieldFindInSheetReactivity(t *testing.T) {
	t.Parallel()
	state, _, tester := onDesk(t)
	var finds []string
	state.Find = func(q string) {
		finds = append(finds, q)
		if q == "$sheet draft" {
			state.FindCount = FindCount{Current: 1, Total: 3}
		} else {
			state.FindCount = FindCount{}
		}
	}
	state.StartFind("")
	tester.Frame()
	settle(tester)
	if !slices.Contains(finds, "$sheet ") {
		t.Fatalf("StartFind should trigger initial Find, got %v", finds)
	}

	tester.Type("draft")
	tester.Frame()
	if state.FindQuery != "draft" {
		t.Fatalf("FindQuery = %q, want %q", state.FindQuery, "draft")
	}
	if !slices.Contains(finds, "$sheet draft") {
		t.Fatalf("typing in Find-in-Sheet should trigger Find immediately, got %v", finds)
	}
	if _, ok := tester.Find("1 of 3"); !ok {
		t.Fatalf("expected FindCount label \"1 of 3\" to update immediately, texts=%v", tester.Texts())
	}

	// Clearing via the clear button should update FindQuery and notify Find immediately.
	if err := tester.Click("Clear"); err != nil {
		t.Fatalf("clicking Clear button failed: %v", err)
	}
	tester.Frame()
	if state.FindQuery != "" {
		t.Fatalf("after Clear, FindQuery = %q, want empty", state.FindQuery)
	}
	if len(finds) == 0 || finds[len(finds)-1] != "$sheet " {
		t.Fatalf("clearing Find-in-Sheet should trigger Find(\"$sheet \"), got %v", finds)
	}

	// Completing a suggestion in Find-in-Sheet should also update FindQuery immediately.
	tester.Type("$h")
	tester.Frame()
	tester.Key(0, input.KeyTab)
	tester.Frame()
	if state.FindQuery == "$h" || state.FindQuery == "" {
		t.Fatalf("Tab completion should complete query in Find-in-Sheet, got %q", state.FindQuery)
	}
	if len(finds) == 0 || finds[len(finds)-1] != "$sheet "+state.FindQuery {
		t.Fatalf("completing in Find-in-Sheet should trigger Find with %q, got %v", "$sheet "+state.FindQuery, finds)
	}
}

func TestQueryFieldSwitcherReactivity(t *testing.T) {
	t.Parallel()
	state, _, tester := onDesk(t)
	joining(state, tester, sheetPages("7", "8")...)
	if !state.OpenSwitcher() {
		t.Fatal("OpenSwitcher failed")
	}
	tester.Frame()
	settle(tester)

	tester.Type("Draft")
	tester.Frame()
	if state.desk.switcher.query != "Draft" {
		t.Fatalf("switcher query = %q, want %q", state.desk.switcher.query, "Draft")
	}
	tester.Advance(switchPause + 20*time.Millisecond)
	tester.Frame()
	if state.desk.switcher.applied != "Draft" {
		t.Fatalf("switcher applied = %q after pause, want %q", state.desk.switcher.applied, "Draft")
	}

	if err := tester.Click("Clear"); err != nil {
		t.Fatalf("clicking Clear in switcher failed: %v", err)
	}
	tester.Frame()
	if state.desk.switcher.query != "" || state.desk.switcher.applied != "" {
		t.Fatalf("clearing switcher should reset query and applied immediately, got query=%q applied=%q",
			state.desk.switcher.query, state.desk.switcher.applied)
	}
}

func TestDeskKeyStableAcrossFieldDeskToggle(t *testing.T) {
	t.Parallel()
	state, _, tester := onDesk(t)
	mounts := 0
	state.Sheet = func(c *ui.Ctx, page Page, _ SheetFrame) {
		ui.Use[int](c, func(n *int) {
			mounts++
			*n = mounts
		})
		ui.Text(c, "Body of "+page.ID, ui.TextStyle{})
	}
	tester.Frame()
	settle(tester)
	if mounts != 1 {
		t.Fatalf("expected initial sheet mount count = 1, got %d", mounts)
	}

	state.ShowField()
	tester.Frame()
	settle(tester)
	state.ShowDesk()
	tester.Frame()
	settle(tester)
	if mounts != 1 {
		t.Fatalf("Field <-> Desk toggle remounted sheet editor (mounts = %d, want 1)", mounts)
	}
}

func TestQueryFieldSuggestionsPopoverSettlesToIdle(t *testing.T) {
	t.Parallel()
	state, _, tester := onDesk(t)
	state.StartFind("")
	tester.Frame()
	settle(tester)

	// Typing "$h" opens the query suggestions popover while focused.
	tester.Type("$h")
	tester.Frame()
	settle(tester)

	if !state.finder.input.completing(state.FindQuery) {
		t.Fatalf("expected active completion for %q, items=%d", state.FindQuery, len(state.finder.input.completion.Items))
	}
	if _, ok := tester.Find(locales.Suggestions()); !ok {
		t.Fatalf("expected suggestions popover (%q) to be open, nodes=%v", locales.Suggestions(), tester.Texts())
	}
	// With animations enabled, the focused TextInput drives its caret blink via a
	// single sparse L1 CurveStep channel; there must be zero L2 timers, pending
	// frames, or pending scopes from popover rebuilds.
	if st := tester.tv.IdleStatus(); tester.FramePending() || st.PendingScopes != 0 || st.ActiveTimers != 0 || st.ActiveChannels != 1 {
		t.Fatalf("suggestions popover caused continuous rebuilds: framePending=%v status=%+v", tester.FramePending(), st)
	}

	// With ReduceMotion enabled (no L1 caret-blink channel), the entire view
	// must settle cleanly to IdleStatus().Idle == true with the popover still open.
	tester.SetPreferences(ui.EnvPreferences{ReduceMotion: true})
	tester.Frame()
	settle(tester)
	if _, ok := tester.Find(locales.Suggestions()); !ok {
		t.Fatalf("expected suggestions popover to remain open, nodes=%v", tester.Texts())
	}
	if st := tester.tv.IdleStatus(); !st.Idle {
		t.Fatalf("suggestions popover did not settle to idle (continuous rebuild loop): %+v", st)
	}

	// Highlighting a different suggestion updates the popover and settles cleanly back to idle.
	if len(state.finder.input.completion.Items) > 1 {
		before := state.finder.input.suggestion
		tester.Key(0, input.KeyDown)
		tester.Frame()
		settle(tester)
		if state.finder.input.suggestion == before {
			t.Fatalf("KeyDown did not advance suggestion index (still %d)", before)
		}
		if st := tester.tv.IdleStatus(); !st.Idle {
			t.Fatalf("suggestions popover did not settle to idle after KeyDown: %+v", st)
		}
	}

	// Typing another character updates suggestions and still settles cleanly to idle.
	tester.Type("e")
	tester.Frame()
	settle(tester)
	if st := tester.tv.IdleStatus(); !st.Idle {
		t.Fatalf("suggestions popover did not settle to idle after further typing: %+v", st)
	}
}

func TestQueryInputReplacementClampsOutOfBoundsSpanAndGuardsStaleCompletion(t *testing.T) {
	t.Parallel()
	in := &queryInput{
		query: "$has:formula",
		completion: query.Completion{
			Span: query.Span{From: 5, To: 12},
			Items: []query.Suggestion{
				{Label: "formula", Text: "formula", Done: true},
			},
		},
	}
	// Shorter text than completion.Span must not panic.
	ed := in.replacement("$h", in.completion.Items[0])
	if ed.from != 2 || ed.to != 2 || ed.text != "formula " {
		t.Fatalf("clamped replacement on short text = %+v", ed)
	}
	// Negative From and huge To must clamp safely.
	in.completion.Span = query.Span{From: -3, To: 999}
	ed = in.replacement("abc", in.completion.Items[0])
	if ed.from != 0 || ed.to != 3 {
		t.Fatalf("clamped replacement on negative/huge span = %+v", ed)
	}
	// Stale completion check must reject mismatched text.
	if in.completing("$h") {
		t.Fatal("in.completing should be false when text != in.query")
	}
}

func TestSwitcherAndFindBarLayoutAndImmediateFocus(t *testing.T) {
	t.Parallel()
	state, _, tester := onDesk(t)
	var editorLeaked string
	state.Sheet = func(c *ui.Ctx, page Page, frame SheetFrame) {
		ref := ui.Use[ui.Ref](c)
		box := ui.Box(c).Ref(ref).Fill().Focusable().
			Access(ui.Access{Role: input.RoleTextField, Label: "Editor-" + page.ID}).
			Input(ui.Input{
				OnTextInput: func(ev *ui.InputEvent) {
					editorLeaked += ev.Text
				},
			})
		if frame.Claim {
			ref.Focus(ui.FocusOpts{PreventScroll: true})
		}
		box.Body(func() {
			ui.Text(c, "Body of "+page.ID, ui.TextStyle{})
		})
	}
	joining(state, tester, sheetPages("7", "8")...)
	settle(tester)

	// 1. Find-in-Sheet (Ctrl+F) queryField must not collapse to 0x30.
	state.StartFind("")
	tester.Frame()
	settle(tester)
	findField, ok := tester.tv.FindByRole(input.RoleTextField, locales.FindInSheet())
	if !ok {
		t.Fatal("Find-in-Sheet text field not found")
	}
	if findField.Bounds.W < 100 || findField.Bounds.H < 20 {
		t.Fatalf("Find-in-Sheet text field collapsed: bounds=%+v, want W>=100 H>=20", findField.Bounds)
	}
	state.endFind()
	tester.Frame()
	settle(tester)

	// Focus the Desk editor before opening Ctrl+P switcher.
	edNode, ok := tester.tv.FindByRole(input.RoleTextField, "Editor-7")
	if !ok {
		t.Fatal("Desk editor node not found")
	}
	tester.tv.Focus(edNode.Key)
	tester.Frame()

	// 2. Open Ctrl+P switcher: typing on the very first frame must go to the switcher, never leak to the editor.
	if !state.OpenSwitcher() {
		t.Fatal("OpenSwitcher failed")
	}
	tester.Frame()
	tester.Type("T")
	tester.Frame()
	if editorLeaked != "" {
		t.Fatalf("first typed key after OpenSwitcher leaked into Desk editor: %q", editorLeaked)
	}
	if state.desk.switcher.query != "T" {
		t.Fatalf("switcher query after immediate typing = %q, want %q", state.desk.switcher.query, "T")
	}

	// Clear query and settle to verify full-width search field and switcher rows.
	state.desk.switcher.query = ""
	state.desk.switcher.applied = ""
	tester.Frame()
	settle(tester)

	switchField, ok := tester.tv.FindByRole(input.RoleTextField, locales.GoToSheet())
	if !ok {
		t.Fatal("Switcher text field not found")
	}
	if switchField.Bounds.W < 250 || switchField.Bounds.H < 20 {
		t.Fatalf("Switcher text field collapsed: bounds=%+v, want W>=250 H>=20", switchField.Bounds)
	}

	snap := tester.tv.Root().Dev().TreeSnapshot()
	var rows int
	for _, n := range snap {
		if n.Role == input.RoleListItem && n.Bounds.H > 0 {
			rows++
			if n.Bounds.W < 300 {
				t.Fatalf("Switcher row %q crushed to W=%.1f, want >=300", n.Label, n.Bounds.W)
			}
		}
	}
	if rows == 0 {
		t.Fatal("no switcher rows found")
	}
}

func TestQueryFieldSuggestionsPopoverStacksRowsVertically(t *testing.T) {
	t.Parallel()
	state, _, tester := onDesk(t)
	state.StartFind("")
	tester.Frame()
	settle(tester)

	// Typing "$" opens the query suggestions popover with multiple rows + help text.
	tester.Type("$")
	tester.Frame()
	settle(tester)

	if !state.finder.input.completing(state.FindQuery) {
		t.Fatalf("expected active completion for %q", state.FindQuery)
	}
	listNode, ok := tester.tv.FindByRole(input.RoleList, locales.Suggestions())
	if !ok {
		t.Fatalf("missing suggestions popover list %q", locales.Suggestions())
	}
	var itemRects []ui.DevNodeInfo
	for _, n := range tester.tv.Root().Dev().TreeSnapshot() {
		if n.Role == input.RoleListItem && n.Bounds.H > 0 &&
			n.Bounds.X >= listNode.Bounds.X-1 && n.Bounds.X+n.Bounds.W <= listNode.Bounds.X+listNode.Bounds.W+1 &&
			n.Bounds.Y >= listNode.Bounds.Y-1 && n.Bounds.Y+n.Bounds.H <= listNode.Bounds.Y+listNode.Bounds.H+1 {
			itemRects = append(itemRects, n)
		}
	}
	if len(itemRects) < 2 {
		t.Fatalf("expected at least 2 suggestion rows inside popover, got %d", len(itemRects))
	}
	for i := 1; i < len(itemRects); i++ {
		prev, cur := itemRects[i-1], itemRects[i]
		if cur.Bounds.Y < prev.Bounds.Y+prev.Bounds.H-0.5 {
			t.Fatalf("suggestion row %d (%q, Y=%.1f) overlapped row %d (%q, Y=%.1f..%.1f)",
				i, cur.Label, cur.Bounds.Y, i-1, prev.Label, prev.Bounds.Y, prev.Bounds.Y+prev.Bounds.H)
		}
	}
	chosen := state.finder.input.completion.Items[state.finder.input.suggestion]
	if chosen.Help != "" {
		last := itemRects[len(itemRects)-1]
		helpNode, ok := tester.tv.FindByText(chosen.Help)
		if !ok {
			t.Fatalf("missing suggestion help label %q", chosen.Help)
		}
		if helpNode.Bounds.Y < last.Bounds.Y+last.Bounds.H-0.5 {
			t.Fatalf("suggestion help (Y=%.1f) overlapped last row (%q, Y=%.1f..%.1f)",
				helpNode.Bounds.Y, last.Label, last.Bounds.Y, last.Bounds.Y+last.Bounds.H)
		}
	}
	tester.tv.AssertNoDevWarnings(t)
}
