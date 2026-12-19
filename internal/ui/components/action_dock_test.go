package components

import (
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/ui/theme"
	"ekesti.dev/etch/kit/edit"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
	"ekesti.dev/etch/ui/uitest"
)

func TestActionDockKeepsDocumentTextInputFocus(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	text := ""
	buf := edit.NewTextBuffer(text)
	clicked := false
	tv, err := uitest.NewTestView(func(c *ui.Ctx) {
		semantic := settings.Semantic()
		theme.Provide(c, settings, semantic, func() {
			ui.Col(c).Fill().PadAll(12).Body(func() {
				didFocus := ui.Use(c, func() *bool { return new(bool) })
				docRef := ui.UseRef(c)
				doc := edit.TextInput(c, nil, edit.TextInputOpts{
					Buffer:   buf,
					Label:    "Document",
					OnChange: func(v string) { text = v },
				}).Ref(docRef)
				_ = doc
				if !*didFocus {
					*didFocus = true
					docRef.Focus(ui.FocusOpts{PreventScroll: true})
				}
				ActionDock{
					Key: "actions", Label: "Writing actions",
					Groups: []ActionGroup{{
						Label: "Formatting",
						Actions: []func(){
							func() {
								IconButton{
									Key: "bold", Label: "Bold", Icon: IconBold.SVG(),
									Style: SubtleButton, Size: MediumButton,
									Action: func() { clicked = true },
								}.View(c, semantic)
							},
						},
					}},
				}.View(c, semantic)
			})
		})
	}, uitest.TestViewOptions{Width: 500, Height: 160, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)
	if !tv.TextInputState().Active {
		t.Fatal("document input was not active")
	}
	tv.Click(tv.MustFindByText(t, "Bold"))
	if !clicked {
		t.Fatal("dock action did not run")
	}
	if !tv.TextInputState().Active {
		t.Fatal("dock action removed document text-input focus")
	}
}

func TestActionDockIsOneKeyboardFocusGroup(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	semantic := settings.Semantic()
	tv, err := uitest.NewTestView(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			ui.Col(c).Fill().PadAll(12).Body(func() {
				Button{Key: "before", Label: "Before"}.View(c, semantic)
				ActionDock{
					Key: "actions", Label: "Writing actions",
					Groups: []ActionGroup{{
						Label: "Formatting",
						Actions: []func(){
							func() {
								IconButton{Key: "bold", Label: "Bold", Icon: IconBold.SVG()}.
									View(c, semantic)
							},
							func() {
								IconButton{Key: "italic", Label: "Italic", Icon: IconItalic.SVG()}.
									View(c, semantic)
							},
						},
					}},
				}.View(c, semantic)
				Button{Key: "after", Label: "After"}.View(c, semantic)
			})
		})
	}, uitest.TestViewOptions{Width: 500, Height: 220, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)
	tv.PressKey(input.KeyTab)
	tv.StepFrame(16 * time.Millisecond)
	if !tv.MustFindByText(t, "Before").Focused {
		t.Fatal("Tab did not enter the controls before the dock")
	}
	tv.PressKey(input.KeyTab)
	tv.StepFrame(16 * time.Millisecond)
	if !tv.MustFindByText(t, "Bold").Focused {
		t.Fatal("the dock is not one Tab stop")
	}
	tv.PressKey(input.KeyRight)
	tv.StepFrame(16 * time.Millisecond)
	if !tv.MustFindByText(t, "Italic").Focused {
		t.Fatal("Right did not move within the dock")
	}
	tv.PressKey(input.KeyTab)
	tv.StepFrame(16 * time.Millisecond)
	if !tv.MustFindByText(t, "After").Focused {
		t.Fatal("Tab did not leave the dock")
	}
}

// A group coming into a dock grows the dock about it, its width going
// through those between, not at once.
func TestActionDockGrowsAsAGroupComes(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	semantic := settings.Semantic()
	more := ui.NewState(false)
	tv, err := uitest.NewTestView(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			button := func(key string) func() {
				return func() {
					IconButton{Key: key, Label: key, Icon: IconBold.SVG(), Style: SubtleButton, Size: MediumButton}.View(c, semantic)
				}
			}
			groups := []ActionGroup{{Key: "first", Label: "First", Actions: []func(){button("One"), button("Two")}}}
			if more.Get(c) {
				groups = append(groups, ActionGroup{Key: "more", Label: "More", Actions: []func(){button("Three")}})
			}
			ui.Row(c).Fill().Bg(semantic.Surface.Background).Align(ui.AlignCenter, ui.AlignCenter).Body(func() {
				ActionDock{Key: "actions", Label: "Writing actions", Groups: groups, Room: 400, Animate: true}.View(c, semantic)
			})
		})
	}, uitest.TestViewOptions{Width: 500, Height: 160, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)
	from := renderedDockWidth(tv)
	more.Set(true)
	tv.StepFrame(16 * time.Millisecond)
	for elapsed := time.Duration(0); elapsed < MotionScene/3; elapsed += 16 * time.Millisecond {
		tv.StepFrame(16 * time.Millisecond)
	}
	between := renderedDockWidth(tv)
	for elapsed := time.Duration(0); elapsed < MotionScene*3; elapsed += 16 * time.Millisecond {
		tv.StepFrame(16 * time.Millisecond)
	}
	to := renderedDockWidth(tv)
	if !(from < between && between < to) {
		t.Fatalf("The dock should grow from %v to %v through the widths between, but stood at %v on the way.",
			from, to, between)
	}
}

// A group leaving from the front of the dock (such as the style choice in the
// desk toolbar) shrinks the dock smoothly through intermediate widths.
func TestActionDockShrinksAsFirstGroupLeaves(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	semantic := settings.Semantic()
	showFirst := ui.NewState(true)
	tv, err := uitest.NewTestView(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			renderBtn := func(ctx *ui.Ctx, key string) {
				IconButton{Key: key, Label: key, Icon: IconBold.SVG(), Style: SubtleButton, Size: MediumButton}.View(ctx, semantic)
			}
			var groups []ActionGroup
			if showFirst.Get(c) {
				groups = append(groups, ActionGroup{
					Key: "style", Label: "Style",
					Render: func(ctx *ui.Ctx) { renderBtn(ctx, "Style"); renderBtn(ctx, "Choice") },
				})
			}
			groups = append(groups, ActionGroup{
				Key: "marks", Label: "Marks",
				Render: func(ctx *ui.Ctx) { renderBtn(ctx, "Bold"); renderBtn(ctx, "Italic") },
			})
			ui.Row(c).Fill().Bg(semantic.Surface.Background).Align(ui.AlignCenter, ui.AlignCenter).Body(func() {
				ActionDock{Key: "actions", Label: "Writing actions", Groups: groups, Room: 400, Animate: true}.View(c, semantic)
			})
		})
	}, uitest.TestViewOptions{Width: 500, Height: 160, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)
	from := renderedDockWidth(tv)
	showFirst.Set(false)
	tv.StepFrame(16 * time.Millisecond)
	for elapsed := time.Duration(0); elapsed < MotionScene/3; elapsed += 16 * time.Millisecond {
		tv.StepFrame(16 * time.Millisecond)
	}
	between := renderedDockWidth(tv)
	for elapsed := time.Duration(0); elapsed < MotionScene*3; elapsed += 16 * time.Millisecond {
		tv.StepFrame(16 * time.Millisecond)
	}
	to := renderedDockWidth(tv)
	if !(from > between && between > to && to > 0) {
		t.Fatalf("The dock should shrink from %v to %v through intermediate widths, but stood at %v on the way.",
			from, to, between)
	}
}

// Changing the primary dropdown text inside a kept group smoothly animates the
// dock pill width via L1 LayoutTransition rather than jumping in one frame.
func TestActionDockResizesSmoothlyOnDropdownLabelChange(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	semantic := settings.Semantic()
	label := ui.NewState("Text")
	tv, err := uitest.NewTestView(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			cur := label.Get(c)
			groups := []ToolGroup{{
				Key: "style", Label: "Style", Shape: ToolChoice,
				Tools: []Tool{
					{ID: "p", Label: "Text", Enabled: true, On: cur == "Text"},
					{ID: "ul", Label: "Bulleted List Item", Enabled: true, On: cur == "Bulleted List Item"},
				},
			}, {
				Key: "marks", Label: "Marks", Shape: ToolToggles,
				Tools: []Tool{{ID: "bold", Label: "Bold", Icon: IconBold, Enabled: true}},
			}}
			ui.Row(c).Fill().Bg(semantic.Surface.Background).Align(ui.AlignCenter, ui.AlignCenter).Body(func() {
				ToolBar{Key: "writing-actions", Label: "Writing actions", Groups: groups, Room: 460, Animate: true, Move: true}.View(c, semantic)
			})
		})
	}, uitest.TestViewOptions{Width: 500, Height: 160, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)
	from := renderedDockWidth(tv)
	label.Set("Bulleted List Item")
	tv.StepFrame(16 * time.Millisecond)
	for elapsed := time.Duration(0); elapsed < MotionScene/4; elapsed += 16 * time.Millisecond {
		tv.StepFrame(16 * time.Millisecond)
	}
	between := renderedDockWidth(tv)
	for elapsed := time.Duration(0); elapsed < MotionScene*3; elapsed += 16 * time.Millisecond {
		tv.StepFrame(16 * time.Millisecond)
	}
	to := renderedDockWidth(tv)
	if !(from < between && between < to) {
		t.Fatalf("The dock should grow smoothly on dropdown label change from %v to %v, got %v mid-flight", from, to, between)
	}
}

// Shrink and Expand selection buttons inside one ToolGroup must never squeeze
// or overlap when toggled repeatedly.
func TestToolBarShrinkExpandNoOverlap(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	semantic := settings.Semantic()
	canShrink := ui.NewState(false)
	tv, err := uitest.NewTestView(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			groups := []ToolGroup{
				{Key: "marks", Label: "Marks", Shape: ToolToggles, Tools: []Tool{
					{ID: "bold", Label: "Bold", Icon: IconBold, Enabled: true},
					{ID: "italic", Label: "Italic", Icon: IconItalic, Enabled: true},
				}},
				{Key: "selection", Label: "Selection", Shape: ToolActions, Tools: []Tool{
					{ID: "scopes.shrink", Label: "Shrink selection", Icon: IconShrinkSelection, Enabled: canShrink.Get(c)},
					{ID: "scopes.expand", Label: "Expand selection", Icon: IconExpandSelection, Enabled: true},
				}},
			}
			ui.Row(c).Fill().Bg(semantic.Surface.Background).Align(ui.AlignCenter, ui.AlignCenter).Body(func() {
				ToolBar{Key: "selection-tools-bar", Label: "Selection tools", Groups: groups, Room: 460, Animate: true, Move: true, Size: CompactButton}.View(c, semantic)
			})
		})
	}, uitest.TestViewOptions{Width: 500, Height: 160, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)
	for range 3 {
		canShrink.Set(!canShrink.Peek())
		tv.StepFrame(16 * time.Millisecond)
		for range 30 {
			tv.StepFrame(16 * time.Millisecond)
		}
		sh := tv.MustFindByText(t, "Shrink selection")
		ex := tv.MustFindByText(t, "Expand selection")
		if sh.Bounds.X+sh.Bounds.W > ex.Bounds.X+0.5 {
			t.Fatalf("Shrink and Expand buttons overlapped: shrink=%+v expand=%+v", sh.Bounds, ex.Bounds)
		}
	}
}

// When a middle group exits (e.g. Paragraph leaving between Insert and Marks),
// its exiting fade overlay must stay at its dock-relative slot and never jump
// to (0, 0) on top of the leading group.
func TestActionDockExitingMiddleGroupStaysInPlaceNoZeroJump(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	semantic := settings.Semantic()
	showKind := ui.NewState(true)
	tv, err := uitest.NewTestView(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			groups := []ToolGroup{{
				Key: "insert", Label: "Insert", Shape: ToolActions,
				Tools: []Tool{
					{ID: "picture", Label: "Picture", Icon: IconImage, Enabled: true},
					{ID: "table", Label: "Table", Icon: IconTable, Enabled: true},
				},
			}}
			if showKind.Get(c) {
				groups = append(groups, ToolGroup{
					Key: "kind", Label: "Turn Into", Shape: ToolChoice,
					Tools: []Tool{{ID: "p", Label: "Paragraph", Enabled: true, On: true}},
				})
			}
			groups = append(groups, ToolGroup{
				Key: "marks", Label: "Marks", Shape: ToolToggles,
				Tools: []Tool{{ID: "bold", Label: "Bold", Icon: IconBold, Enabled: true}},
			})
			ui.Row(c).Fill().Bg(semantic.Surface.Background).Align(ui.AlignCenter, ui.AlignCenter).Body(func() {
				ToolBar{Key: "writing-actions", Label: "Writing actions", Groups: groups, Room: 460, Animate: true, Move: true}.View(c, semantic)
			})
		})
	}, uitest.TestViewOptions{Width: 500, Height: 160, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)
	tableBefore := tv.MustFindByText(t, "Table")
	paraBefore := tv.MustFindByText(t, "Paragraph")

	showKind.Set(false)
	tv.StepFrame(0)

	// On the very first exit frame, exiting Paragraph must remain to the right of Table
	// and vertically aligned with its previous slot (never at dock (0, 0)).
	paraExit, ok := tv.FindByText("Paragraph")
	if !ok {
		t.Fatalf("expected exiting Paragraph overlay to remain rendered on exit frame 0")
	}
	tableAfter := tv.MustFindByText(t, "Table")
	if paraExit.Bounds.X < tableAfter.Bounds.X+tableAfter.Bounds.W-1 {
		t.Fatalf("exiting Paragraph overlapped leading Insert group: table=%+v paraExit=%+v (before: table=%+v para=%+v)",
			tableAfter.Bounds, paraExit.Bounds, tableBefore.Bounds, paraBefore.Bounds)
	}
	if dy := paraExit.Bounds.Y - paraBefore.Bounds.Y; dy < -1 || dy > 1 {
		t.Fatalf("exiting Paragraph jumped vertically on frame 0: beforeY=%v exitY=%v", paraBefore.Bounds.Y, paraExit.Bounds.Y)
	}
}

func TestActionDockEnteringGroupDoesNotSnapOnFrame2(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	semantic := settings.Semantic()
	more := ui.NewState(false)
	tick := ui.NewState(0)
	tv, err := uitest.NewTestView(func(c *ui.Ctx) {
		_ = tick.Get(c)
		theme.Provide(c, settings, semantic, func() {
			button := func(key string) func() {
				return func() {
					IconButton{Key: key, Label: key, Icon: IconBold.SVG(), Style: SubtleButton, Size: MediumButton}.View(c, semantic)
				}
			}
			groups := []ActionGroup{{Key: "first", Label: "First", Actions: []func(){button("One")}}}
			if more.Get(c) {
				groups = append(groups, ActionGroup{Key: "more", Label: "More", Actions: []func(){button("Three")}})
			}
			ui.Row(c).Fill().Bg(semantic.Surface.Background).Align(ui.AlignCenter, ui.AlignCenter).Body(func() {
				ActionDock{Key: "actions", Label: "Writing actions", Groups: groups, Room: 400, Animate: true}.View(c, semantic)
			})
		})
	}, uitest.TestViewOptions{Width: 400, Height: 140, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)
	// Trigger entering group.
	more.Set(true)
	tv.StepFrame(0)
	// Force a rebuild on frame 2 (the exact case where ephemeral enterKeys snapped opacity/scale to 1).
	tick.Set(1)
	tv.StepFrame(16 * time.Millisecond)

	// Measure ink intensity inside the entering button on frame 2 vs after settling.
	three := tv.MustFindByText(t, "Three")
	sampleRegionDiff := func() int {
		w, h, px := tv.Readback()
		r0, g0, b0 := px[0], px[1], px[2]
		x0 := max(0, int(three.Bounds.X))
		y0 := max(0, int(three.Bounds.Y))
		x1 := min(w, int(three.Bounds.X+three.Bounds.W))
		y1 := min(h, int(three.Bounds.Y+three.Bounds.H))
		sum := 0
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				i := (y*w + x) * 4
				dr := int(px[i]) - int(r0)
				if dr < 0 {
					dr = -dr
				}
				dg := int(px[i+1]) - int(g0)
				if dg < 0 {
					dg = -dg
				}
				db := int(px[i+2]) - int(b0)
				if db < 0 {
					db = -db
				}
				sum += dr + dg + db
			}
		}
		return sum
	}
	frame2Ink := sampleRegionDiff()
	tv.Settle()
	settledInk := sampleRegionDiff()
	if !(frame2Ink < settledInk) {
		t.Fatalf("entering group snapped to full opacity on frame 2 rebuild: frame2Ink=%d settledInk=%d", frame2Ink, settledInk)
	}
}

func renderedDockWidth(tv *uitest.TestView) float32 {
	w, h, px := tv.Readback()
	r0, g0, b0 := px[0], px[1], px[2]
	minX, maxX := w, -1
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 4
			if px[i] != r0 || px[i+1] != g0 || px[i+2] != b0 {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
			}
		}
	}
	if maxX < minX {
		return 0
	}
	return float32(maxX - minX + 1)
}
