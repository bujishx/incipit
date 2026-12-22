package components

import (
	"math"
	"testing"
	"time"

	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
	"ekesti.dev/etch/ui/uitest"
	"github.com/caelyreth/incipit/internal/ui/theme"
)

// A bar's groups hold while what they are offered for keeps changing, as
// a selection being dragged: a new set is taken once it has stood, each
// group shown taking its tools' states as they are meanwhile.
func TestToolGroupsSettleBeforeTheyChange(t *testing.T) {
	t.Parallel()
	marks := ToolGroup{Key: "marks", Tools: []Tool{{ID: "strong"}}}
	kind := ToolGroup{Key: "kind", Tools: []Tool{{ID: "paragraph"}}}
	on := ToolGroup{Key: "marks", Tools: []Tool{{ID: "strong", On: true}}}
	var s ToolSettle
	at := time.Unix(100, 0)
	keys := func(groups []ToolGroup) []string {
		var out []string
		for _, g := range groups {
			out = append(out, g.Key)
		}
		return out
	}

	s.settled([]ToolGroup{kind, marks}, at)
	got, wait := s.settled([]ToolGroup{on}, at.Add(50*time.Millisecond))
	if len(got) != 2 || wait <= 0 || !got[1].Tools[0].On {
		t.Fatalf("A new set at once shows %v (wait %v), want both held, the marks as they are now.", keys(got), wait)
	}
	s.settled([]ToolGroup{kind, marks}, at.Add(100*time.Millisecond))
	got, _ = s.settled([]ToolGroup{on}, at.Add(250*time.Millisecond))
	if len(got) != 2 {
		t.Fatalf("A set that changed back and forth was taken before it stood: %v.", keys(got))
	}
	got, wait = s.settled([]ToolGroup{on}, at.Add(500*time.Millisecond))
	if len(got) != 1 || wait != 0 {
		t.Fatalf("A set that stood is not taken: %v.", keys(got))
	}
}

func TestPopoverTransitionFlipsWithAttachment(t *testing.T) {
	t.Parallel()
	tr := PopoverTransition(theme.DefaultUIFontSize, true)
	if tr.Instant || tr.Duration <= 0 || tr.Curve == nil {
		t.Fatalf("PopoverTransition = %+v, want animated curve", tr)
	}

	settings := theme.DefaultSettings()
	semantic := settings.Semantic()
	open := ""
	var settle ToolSettle
	groups := []ToolGroup{{
		Key:   "kind",
		Label: "Block",
		Shape: ToolChoice,
		Tools: []Tool{
			{ID: "paragraph", Label: "Paragraph", Enabled: true, On: true},
			{ID: "heading", Label: "Heading 1", Enabled: true},
		},
	}}
	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			ui.Col(c).Fill().Align(ui.AlignEnd, ui.AlignStart).PadAll(12).Body(func() {
				ToolBar{
					Key:     "dock",
					Label:   "Dock",
					Groups:  groups,
					Room:    400,
					Animate: true,
					Side:    HintAbove,
					Open:    &open,
					Settle:  &settle,
				}.View(c, semantic)
			})
		})
	}, uitest.TestRootOpts{Width: 440, Height: 260, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)
	trigger := tv.MustFindByText(t, "Paragraph")
	tv.Click(trigger)
	tv.StepFrame(16 * time.Millisecond)

	item := tv.MustFindByText(t, "Heading 1")
	if item.Bounds.Y+item.Bounds.H > trigger.Bounds.Y {
		t.Fatalf("bottom-docked choice popover item %v did not flip above trigger %v", item.Bounds, trigger.Bounds)
	}
}

func TestToolChoiceOpensAndRunsUnderParentRebuilds(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	semantic := settings.Semantic()
	open := ""
	var settle ToolSettle
	var ran string
	groups := []ToolGroup{{
		Key:   "kind",
		Label: "Turn Into",
		Shape: ToolChoice,
		Tools: []Tool{
			{ID: "blocks.paragraph", Label: "Paragraph", Enabled: true, On: true},
			{ID: "blocks.heading1", Label: "Heading 1", Enabled: true},
		},
	}}
	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		// Simulate an active parent view rebuilding on the same frame as clicks.
		c.RequestFrame()
		theme.Provide(c, settings, semantic, func() {
			ui.Col(c).Fill().Align(ui.AlignEnd, ui.AlignStart).PadAll(12).Body(func() {
				ToolBar{
					Key:     "dock",
					Label:   "Dock",
					Groups:  groups,
					Room:    400,
					Animate: true,
					Side:    HintAbove,
					Open:    &open,
					Settle:  &settle,
					Run:     func(id string) { ran = id },
				}.View(c, semantic)
			})
		})
	}, uitest.TestRootOpts{Width: 440, Height: 260, Scale: 1, Backend: "noop"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)
	trigger := tv.MustFindByText(t, "Paragraph")
	tv.Click(trigger)
	tv.StepFrame(16 * time.Millisecond)
	if open != "kind" {
		t.Fatalf("choice did not open under parent rebuild: open=%q", open)
	}
	item := tv.MustFindByText(t, "Heading 1")
	tv.Click(item)
	tv.StepFrame(16 * time.Millisecond)
	if ran != "blocks.heading1" {
		t.Fatalf("clicking Heading 1 ran %q, want %q", ran, "blocks.heading1")
	}
	if open != "" {
		t.Fatalf("choice stayed open after selecting item: open=%q", open)
	}
}

func TestToolChoiceMenuRowsSpanPanelWithoutOverlap(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	semantic := settings.Semantic()
	open := "kind"
	var settle ToolSettle
	groups := []ToolGroup{{
		Key:   "kind",
		Label: "Turn Into",
		Shape: ToolChoice,
		Tools: []Tool{
			{ID: "paragraph", Label: "Paragraph", Binding: "⌥⌘0", Cap: "P", Enabled: true, On: true},
			{ID: "heading3", Label: "Heading 3", Binding: "⌥⌘3", Cap: "3", Enabled: true},
			{ID: "quote", Label: "Quote", Cap: "Q", Enabled: true},
			{ID: "code", Label: "Code Block", Cap: "C", Enabled: true},
		},
	}}
	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			ui.Col(c).Fill().Align(ui.AlignStart, ui.AlignStart).PadAll(12).Body(func() {
				ToolBar{
					Key:     "dock",
					Label:   "Dock",
					Groups:  groups,
					Room:    440,
					Animate: false,
					Keyed:   true,
					Armed:   true,
					Side:    HintBelow,
					Open:    &open,
					Settle:  &settle,
				}.View(c, semantic)
			})
		})
	}, uitest.TestRootOpts{Width: 500, Height: 420, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)

	menu := tv.MustFindByRole(t, input.RoleMenu, "Turn Into")
	if menu.Bounds.W < 219.5 {
		t.Fatalf("menu width = %.1f, want >= 220", menu.Bounds.W)
	}
	rows := tv.FindAllByRole(input.RoleMenuItem)
	if len(rows) != len(groups[0].Tools) {
		t.Fatalf("menu item count = %d, want %d", len(rows), len(groups[0].Tools))
	}

	// All menu rows must span the menu panel's inner width uniformly.
	wantRowW := rows[0].Bounds.W
	if wantRowW < 200 {
		t.Fatalf("menu row width = %.1f, want full inner menu width (>= 200)", wantRowW)
	}
	for i, r := range rows {
		if math.Abs(r.Bounds.W-wantRowW) > 1.0 {
			t.Fatalf("row %d (%q) width %.1f != row 0 width %.1f", i, r.Label, r.Bounds.W, wantRowW)
		}
	}

	// Labels must not collapse or overlap trailing bindings, and bindings must align along the right side.
	findInRow := func(row uitest.Node, text string) uitest.Node {
		t.Helper()
		for _, n := range tv.FindAllByText(text) {
			if n.Key == row.Key || n.Role == input.RoleMenuItem || n.Text != text {
				continue
			}
			if n.Bounds.Y >= row.Bounds.Y-1 && n.Bounds.Y+n.Bounds.H <= row.Bounds.Y+row.Bounds.H+1 &&
				n.Bounds.X >= row.Bounds.X-1 && n.Bounds.X <= row.Bounds.X+row.Bounds.W+1 {
				return n
			}
		}
		t.Fatalf("text %q not found inside row %q (bounds=%v)", text, row.Label, row.Bounds)
		return uitest.Node{}
	}

	var bindRights []float64
	for i, tool := range groups[0].Tools {
		row := rows[i]
		lbl := findInRow(row, tool.Label)
		if lbl.Bounds.W < 80 {
			t.Fatalf("row %q label did not expand with Flex(1): width=%.1f (row=%v)", tool.Label, lbl.Bounds.W, row.Bounds)
		}
		if tool.Binding != "" {
			bind := findInRow(row, tool.Binding)
			if lbl.Bounds.X+lbl.Bounds.W > bind.Bounds.X+0.5 {
				t.Fatalf("row %q label %v overlaps binding %v", tool.Label, lbl.Bounds, bind.Bounds)
			}
			// Binding must leave room for the trailing keycap + right padding inside the row.
			if bind.Bounds.X+bind.Bounds.W >= row.Bounds.X+row.Bounds.W-16 {
				t.Fatalf("row %q binding %v crowds right edge of row %v", tool.Label, bind.Bounds, row.Bounds)
			}
			bindRights = append(bindRights, bind.Bounds.X+bind.Bounds.W)
		} else if lbl.Bounds.X+lbl.Bounds.W >= row.Bounds.X+row.Bounds.W-16 {
			t.Fatalf("row %q label %v crowds trailing keycap at right edge of row %v", tool.Label, lbl.Bounds, row.Bounds)
		}
	}
	for i := 1; i < len(bindRights); i++ {
		if math.Abs(bindRights[i]-bindRights[0]) > 2.0 {
			t.Fatalf("binding %d right %.1f not aligned with binding 0 right %.1f", i, bindRights[i], bindRights[0])
		}
	}
}
