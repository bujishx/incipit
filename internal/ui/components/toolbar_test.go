package components

import (
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/ui/theme"
	"ekesti.dev/etch/ui"
	"ekesti.dev/etch/ui/uitest"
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
