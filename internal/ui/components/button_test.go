package components

import (
	"math"
	"testing"
	"time"

	"ekesti.dev/etch/kit/overlay"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
	"ekesti.dev/etch/ui/uitest"
	"github.com/caelyreth/incipit/internal/ui/theme"
)

func TestButtonsUseSourceGeometryAndActions(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	semantic := settings.Semantic()
	var clicked []string
	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			ui.Col(c).Gap(8).Body(func() {
				Button{
					Key: "medium", Label: "Medium",
					Action: func() { clicked = append(clicked, "medium") },
				}.View(c, semantic)
				Button{
					Key: "compact", Label: "Compact", Size: CompactButton, Style: SubtleButton,
					Action: func() { clicked = append(clicked, "compact") },
				}.View(c, semantic)
			})
		})
	}, uitest.TestRootOpts{Width: 400, Height: 160, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)
	medium, ok := tv.FindByText("Medium")
	if !ok || float32(medium.Bounds.H) != theme.DefaultControls.Height {
		t.Fatalf("medium button = %#v, %v (want H=%v)", medium, ok, theme.DefaultControls.Height)
	}
	compact, ok := tv.FindByText("Compact")
	if !ok || float32(compact.Bounds.H) != theme.DefaultControls.InlineHeight {
		t.Fatalf("compact button = %#v, %v (want H=%v)", compact, ok, theme.DefaultControls.InlineHeight)
	}
	tv.Click(medium)
	tv.Click(compact)
	if len(clicked) != 2 || clicked[0] != "medium" || clicked[1] != "compact" {
		t.Fatalf("actions = %#v", clicked)
	}
}

func TestDisabledButtonDoesNotAct(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	semantic := settings.Semantic()
	acted := false
	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			Button{
				Key: "disabled", Label: "Disabled", Disabled: true,
				Action: func() { acted = true },
			}.View(c, semantic)
		})
	}, uitest.TestRootOpts{Width: 300, Height: 100, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)
	tv.Click(tv.MustFindByText(t, "Disabled"))
	if acted {
		t.Fatal("disabled button ran its action")
	}
}

// A button with no words of its own takes a hint naming it and its key,
// once the pointer rests; one whose words say it takes none.
func TestOnlyWordlessButtonsTakeHints(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	semantic := settings.Semantic()
	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			ui.Box(c).Fill().PadAll(20).Body(func() {
				ui.Row(c).Gap(40).Body(func() {
					IconButton{Key: "bold", Label: "Bold", Binding: "⌘B", Icon: IconClose.SVG()}.View(c, semantic)
					Button{Key: "save", Label: "Save"}.View(c, semantic)
				})
			})
		})
	}, uitest.TestRootOpts{Width: 320, Height: 140, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)
	for _, probe := range []struct {
		name string
		hint bool
	}{{"Bold", true}, {"Save", false}} {
		node := tv.MustFindByText(t, probe.name)
		tv.Hover(node)
		for elapsed := time.Duration(0); elapsed < time.Second; elapsed += 16 * time.Millisecond {
			tv.StepFrame(16 * time.Millisecond)
		}
		tv.StepFrame(16 * time.Millisecond)
		_, got := tv.FindByText("⌘B")
		if got != probe.hint {
			t.Fatalf("%s hint shown %v, want %v", probe.name, got, probe.hint)
		}
		tv.MoveTo(0, 0)
		for elapsed := time.Duration(0); elapsed < time.Second; elapsed += 16 * time.Millisecond {
			tv.StepFrame(16 * time.Millisecond)
		}
		tv.StepFrame(16 * time.Millisecond)
	}
}

func TestSwitchToggles(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	semantic := settings.Semantic()
	selected := false
	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			Switch{
				Key: "switch", Label: "Enable pairs", Selected: selected,
				Action: func(value bool) { selected = value },
			}.View(c, semantic)
		})
	}, uitest.TestRootOpts{Width: 200, Height: 80, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)
	n := tv.MustFindByText(t, "Enable pairs")
	tv.Click(n)
	if !selected {
		t.Fatal("switch did not report its new value")
	}
}

func TestSwitchThumbGeometryAndKeyboardSpring(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	semantic := settings.Semantic()
	selected := ui.NewState(false)
	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		sel := selected.Get(c)
		theme.Provide(c, settings, semantic, func() {
			Switch{
				Key: "switch-geom", Label: "Smart quotes", Selected: sel, Animate: true,
				Action: func(value bool) { selected.Set(value) },
			}.View(c, semantic)
		})
	}, uitest.TestRootOpts{Width: 200, Height: 80, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.Settle()
	// Locate the track and float thumb nodes from TreeSnapshot.
	snapThumb := func() (track, thumb ui.DevNodeInfo, ok bool) {
		nodes := tv.Root().Dev().TreeSnapshot()
		for i := range nodes {
			nd := nodes[i]
			if len(nd.Border) > 0 && nd.Border[0] > 0 && nd.Radius[0] > 0 && nd.ChildCount == 1 {
				for j := range nodes {
					if nodes[j].Parent == nd.ID {
						return nd, nodes[j], true
					}
				}
			}
		}
		return ui.DevNodeInfo{}, ui.DevNodeInfo{}, false
	}

	track0, thumb0, ok := snapThumb()
	if !ok {
		t.Fatal("failed to locate switch track and thumb nodes")
	}
	leftGap := thumb0.Bounds.X - track0.Bounds.X
	topGap := thumb0.Bounds.Y - track0.Bounds.Y
	bottomGap := (track0.Bounds.Y + track0.Bounds.H) - (thumb0.Bounds.Y + thumb0.Bounds.H)
	if math.Abs(leftGap-topGap) > 0.25 || math.Abs(topGap-bottomGap) > 0.25 {
		t.Fatalf("unchecked switch thumb off-center: left=%.2f top=%.2f bottom=%.2f (track=%+v thumb=%+v)", leftGap, topGap, bottomGap, track0.Bounds, thumb0.Bounds)
	}

	// Focus switch and toggle via keyboard Space -> thumb animates to symmetric right margin.
	tv.Focus(ui.NodeKey(0))
	n := tv.MustFindByText(t, "Smart quotes")
	tv.Click(n)
	if !selected.Peek() {
		t.Fatal("expected click to select switch")
	}
	tv.PressKey(input.KeySpace)
	if selected.Peek() {
		t.Fatal("expected Space key to toggle switch back off")
	}
	tv.PressKey(input.KeySpace)
	if !selected.Peek() {
		t.Fatal("expected Space key to toggle switch back on")
	}
	tv.Settle()

	track1, _, ok := snapThumb()
	if !ok {
		t.Fatal("failed to locate switch track and thumb after keyboard toggle")
	}
	// Verify via pixel snapshot that L1 BindTranslateX slid the thumb to the right end of the track.
	img := tv.Screenshot()
	midY := int(math.Round(track1.Bounds.Y + track1.Bounds.H*0.5))
	leftX := int(math.Round(track1.Bounds.X + topGap + thumb0.Bounds.W*0.5))
	rightX := int(math.Round(track1.Bounds.X + track1.Bounds.W - topGap - thumb0.Bounds.W*0.5))
	bgSample := img.NRGBAAt(int(math.Round(track1.Bounds.X+track1.Bounds.W/2)), int(math.Round(track1.Bounds.Y+2)))
	leftSample := img.NRGBAAt(leftX, midY)
	rightSample := img.NRGBAAt(rightX, midY)
	if leftSample == rightSample || rightSample == bgSample {
		t.Fatalf("expected checked thumb pixel at rightX=%d (%v) to differ from leftX=%d (%v) and track=%v", rightX, rightSample, leftX, leftSample, bgSample)
	}
}

func TestButtonShortcutPreserveFocusAndMenuButtonAX(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	semantic := settings.Semantic()
	val := "abc"
	shortcutCount := 0
	menuSelected := false
	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			ui.Col(c).Gap(8).PadAll(12).Body(func() {
				TextField{
					Key: "tf", Label: "Query", Value: &val, AutoFocus: true,
				}.View(c, semantic)
				Button{
					Key:      "save",
					Label:    "Save",
					Shortcut: ButtonKey{Mods: input.ModSuper | input.ModShift, Key: input.KeyS, Cap: "S"},
					Action:   func() { shortcutCount++ },
				}.View(c, semantic)
				MenuButton{
					Key:   "more",
					Label: "More",
					Icon:  IconClose.SVG(),
					Build: func(m *Menu) {
						m.Item("Run", func() { menuSelected = true })
					},
				}.View(c, semantic)
			})
		})
	}, uitest.TestRootOpts{Width: 400, Height: 240, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)
	if !tv.TextInputState().Active {
		t.Fatal("expected TextField to have initial focus")
	}

	saveBtn := tv.MustFindByRole(t, input.RoleButton, "Save")
	findAX := func(id uint64) (uitest.AccessNode, bool) {
		for _, an := range tv.AccessTree().Nodes {
			if an.ID == id {
				return an, true
			}
		}
		return uitest.AccessNode{}, false
	}
	saveAX, ok := findAX(saveBtn.ID)
	if !ok || saveAX.KeyShortcuts == "" || saveAX.KeyShortcuts == "s" {
		t.Fatalf("Button AX KeyShortcuts = %q (ok=%v), want modifiers included", saveAX.KeyShortcuts, ok)
	}

	// Clicking standalone Button preserves focus on TextField.
	tv.Click(saveBtn)
	tv.StepFrame(16 * time.Millisecond)
	if shortcutCount != 1 {
		t.Fatalf("click count = %d, want 1", shortcutCount)
	}
	if !tv.TextInputState().Active {
		t.Fatal("standalone Button click stole focus from TextField")
	}

	// Window shortcut triggers Button even while TextField is focused.
	tv.PressKey(input.KeyS, input.ModSuper|input.ModShift)
	tv.StepFrame(16 * time.Millisecond)
	if shortcutCount != 2 {
		t.Fatalf("shortcut count = %d, want 2", shortcutCount)
	}

	// MenuButton wires overlay.Menu trigger handle (PopupMenu + Expanded + open).
	moreBtn := tv.MustFindByRole(t, input.RoleButton, "More")
	moreAX, ok := findAX(moreBtn.ID)
	if !ok || moreAX.HasPopup != input.PopupMenu {
		t.Fatalf("MenuButton HasPopup = %v (ok=%v), want PopupMenu", moreAX.HasPopup, ok)
	}
	tv.Click(moreBtn)
	tv.Settle()
	moreOpen := tv.MustFindByRole(t, input.RoleButton, "More")
	if !moreOpen.IsExpanded() {
		t.Fatal("MenuButton did not report AccessExpanded after click")
	}
	runItem := tv.MustFindByText(t, "Run")
	tv.Click(runItem)
	tv.Settle()
	if !menuSelected {
		t.Fatal("MenuButton item did not fire")
	}
}

func TestUnmodifiedButtonShortcutDoesNotHijackTextInput(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	semantic := settings.Semantic()
	val := ""
	unmodCount := 0
	modCount := 0
	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			ui.Col(c).Gap(8).PadAll(12).Body(func() {
				TextField{
					Key: "tf", Label: "Query", Value: &val, AutoFocus: true,
				}.View(c, semantic)
				Button{
					Key:      "plain",
					Label:    "Plain",
					Shortcut: ButtonKey{Key: input.KeyS, Cap: "S"},
					Action:   func() { unmodCount++ },
				}.View(c, semantic)
				Button{
					Key:      "modified",
					Label:    "Modified",
					Shortcut: ButtonKey{Mods: input.ModSuper, Key: input.KeyS, Cap: "S"},
					Action:   func() { modCount++ },
				}.View(c, semantic)
			})
		})
	}, uitest.TestRootOpts{Width: 400, Height: 200, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)
	if !tv.TextInputState().Active {
		t.Fatal("expected TextField to have focus")
	}
	tv.PressKey(input.KeyS)
	tv.StepFrame(16 * time.Millisecond)
	if unmodCount != 0 {
		t.Fatalf("unmodified button shortcut hijacked focused TextField: count=%d", unmodCount)
	}
	tv.PressKey(input.KeyS, input.ModSuper)
	tv.StepFrame(16 * time.Millisecond)
	if modCount != 1 {
		t.Fatalf("modified button shortcut count=%d, want 1", modCount)
	}
}

func TestStyleChoiceTriggerPopoverHorizontalLayout(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	semantic := settings.Semantic()
	scale := settings.UIFontSize
	openSt := ui.NewState(false)

	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			ui.Col(c).Gap(12).PadAll(16).Body(func() {
				overlay.Popover(c, openSt,
					func(c *ui.Ctx, trigH ui.Node, opened bool) {
						StyleChoiceTrigger(c, trigH, semantic, "Starfield", opened, false)
					},
					func(c *ui.Ctx, p overlay.PopoverContent) {
						p.Handle.PadAll(8).Bg(semantic.Surface.Elevated).Body(func() {
							CenteredLabel(c, "Popover content", theme.TextSmall, semantic.Text.Default)
						})
					},
					overlay.PopoverOpts{
						Label:    "Starfield",
						HasPopup: input.PopupDialog,
					},
				)
				ChoiceButton{
					Key:   "ref-choice",
					Label: "Starfield",
					Size:  MediumButton,
				}.View(c, semantic)
			})
		})
	}, uitest.TestRootOpts{Width: 400, Height: 200, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)

	snap := tv.Root().Dev().TreeSnapshot()
	byID := make(map[ui.NodeID]ui.DevNodeInfo, len(snap))
	for _, n := range snap {
		byID[n.ID] = n
	}
	isDescendant := func(node, ancestor ui.NodeID) bool {
		for cur := node; cur != 0; cur = byID[cur].Parent {
			if cur == ancestor {
				return true
			}
		}
		return false
	}
	findParts := func(root ui.DevNodeInfo, wantLabel string) (lbl, chev ui.DevNodeInfo) {
		t.Helper()
		var gotLbl, gotChev bool
		for _, n := range snap {
			if n.ID == root.ID || !isDescendant(n.ID, root.ID) {
				continue
			}
			if n.Kind == "Text" && n.Text == wantLabel {
				lbl, gotLbl = n, true
			} else if n.Kind == "Box" && n.ChildCount == 0 && n.Bounds.W > 0 && n.Bounds.H > 0 {
				chev, gotChev = n, true
			}
		}
		if !gotLbl || !gotChev {
			t.Fatalf("trigger %q missing parts: gotLbl=%v gotChev=%v", wantLabel, gotLbl, gotChev)
		}
		return lbl, chev
	}

	var buttons []ui.DevNodeInfo
	for _, n := range snap {
		if n.Role == input.RoleButton && n.Label == "Starfield" {
			buttons = append(buttons, n)
		}
	}
	if len(buttons) != 2 {
		t.Fatalf("expected 2 Starfield buttons (popover trigger + ChoiceButton), got %d", len(buttons))
	}
	trig, refBtn := buttons[0], buttons[1]
	lbl, chev := findParts(trig, "Starfield")
	refLbl, refChev := findParts(refBtn, "Starfield")

	gap := float64(theme.Space04.DIPs(scale))
	padL := float64(theme.Space08.DIPs(scale))
	padR := float64(theme.Space06.DIPs(scale))

	// Chevron must sit strictly to the right of the label with gap (zero overlap).
	if chev.Bounds.X < lbl.Bounds.X+lbl.Bounds.W+gap-0.5 {
		t.Fatalf("chevron overlaps or crowds label: label=%+v chevron=%+v gap=%.1f", lbl.Bounds, chev.Bounds, gap)
	}
	// Trigger width must fit border + padL + label + gap + chevron + padR + border.
	minW := 2 + padL + lbl.Bounds.W + gap + chev.Bounds.W + padR
	if trig.Bounds.W < minW-0.5 {
		t.Fatalf("trigger width %.2f too narrow for contents (want >= %.2f): trig=%+v label=%+v chevron=%+v",
			trig.Bounds.W, minW, trig.Bounds, lbl.Bounds, chev.Bounds)
	}
	// Geometry and alignment must match ChoiceButton{Size: MediumButton}.
	if math.Abs(trig.Bounds.W-refBtn.Bounds.W) > 0.5 || math.Abs(trig.Bounds.H-refBtn.Bounds.H) > 0.5 {
		t.Fatalf("StyleChoiceTrigger bounds %+v do not match ChoiceButton %+v", trig.Bounds, refBtn.Bounds)
	}
	trigRelLblX := lbl.Bounds.X - trig.Bounds.X
	refRelLblX := refLbl.Bounds.X - refBtn.Bounds.X
	trigRelChevX := chev.Bounds.X - trig.Bounds.X
	refRelChevX := refChev.Bounds.X - refBtn.Bounds.X
	if math.Abs(trigRelLblX-refRelLblX) > 0.5 || math.Abs(trigRelChevX-refRelChevX) > 0.5 {
		t.Fatalf("relative X mismatch: trigger(lbl=%.2f chev=%.2f) vs ChoiceButton(lbl=%.2f chev=%.2f)",
			trigRelLblX, trigRelChevX, refRelLblX, refRelChevX)
	}
	trigCenterY := trig.Bounds.Y + trig.Bounds.H/2
	chevCenterY := chev.Bounds.Y + chev.Bounds.H/2
	if math.Abs(chevCenterY-trigCenterY) > 1.0 {
		t.Fatalf("chevron not vertically centered in trigger: trig=%+v chevron=%+v", trig.Bounds, chev.Bounds)
	}

	// Clicking the chevron side of the trigger opens the popover (full hit area).
	tv.ClickAt(chev.Bounds.X+chev.Bounds.W/2, chev.Bounds.Y+chev.Bounds.H/2)
	tv.StepFrame(16 * time.Millisecond)
	if !openSt.Peek() {
		t.Fatal("clicking chevron on StyleChoiceTrigger did not open popover")
	}
	if _, ok := tv.FindByText("Popover content"); !ok {
		t.Fatal("popover content not rendered after clicking chevron")
	}
}
