package components

import (
	"fmt"
	"testing"
	"time"

	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
	"ekesti.dev/etch/ui/uitest"
	"github.com/caelyreth/incipit/internal/ui/theme"
)

type selectionFixture struct {
	selected int
	rev      *ui.State[int]
	track    *SelectionTrack
	tops     [3]float32
	at       [3]bool
}

func stepFrames(tv *uitest.TestRoot, d time.Duration) {
	for elapsed := time.Duration(0); elapsed < d; elapsed += 16 * time.Millisecond {
		tv.StepFrame(16 * time.Millisecond)
	}
}

func (f *selectionFixture) view(c *ui.Ctx) {
	if f.rev != nil {
		_ = f.rev.Get(c)
	}
	settings := theme.DefaultSettings()
	semantic := settings.Semantic()
	theme.Provide(c, settings, semantic, func() {
		list := ui.Col(c).W(ui.Px(240)).Gap(2)
		f.track = TrackSelection(c, list, NavigationSelection(c, semantic), true)
		list.Body(func() {
			for index := range f.tops {
				idx := index
				ui.Key(c, idx, func() {
					row := ui.Row(c).
						Access(ui.Access{Role: input.RoleListItem, Label: fmt.Sprintf("Row %d", idx)}).
						W(ui.Pct(1)).
						H(ui.Px(32))
					if f.selected == idx {
						f.track.Mark(row)
					}
					f.at[idx] = f.track.At(row)
				})
			}
		})
	})
}

func TestSelectionTrackAtFollowsTheVisibleHighlight(t *testing.T) {
	t.Parallel()
	fixture := &selectionFixture{selected: 0, rev: ui.NewState(0)}
	tv, err := uitest.NewTestRoot(fixture.view, uitest.TestRootOpts{Width: 300, Height: 200, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)
	stepFrames(tv, time.Second)
	fixture.rev.Set(1)
	tv.StepFrame(16 * time.Millisecond)
	if !fixture.at[0] || fixture.at[2] {
		t.Fatalf("highlight positions = %v", fixture.at)
	}
	fixture.selected = 2
	fixture.rev.Set(2)
	tv.StepFrame(16 * time.Millisecond)
	stepFrames(tv, 48*time.Millisecond)
	fixture.rev.Set(3)
	tv.StepFrame(16 * time.Millisecond)
	if fixture.at[2] {
		t.Fatal("highlight reported arrival while it was still gliding")
	}
	stepFrames(tv, time.Second)
	fixture.rev.Set(4)
	tv.StepFrame(16 * time.Millisecond)
	if !fixture.at[2] || fixture.at[0] {
		t.Fatalf("highlight positions after moving = %v", fixture.at)
	}
}

func (f *selectionFixture) rowY(index int) float32 {
	return f.tops[index] - f.tops[0]
}

func TestSegmentedSharesOneSlidingHighlight(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	selected := "Starfield"
	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		semantic := settings.Semantic()
		theme.Provide(c, settings, semantic, func() {
			options := make([]SegmentOption, 0, 2)
			for _, label := range []string{"Starfield", "Daybreak"} {
				label := label
				options = append(options, SegmentOption{
					Key: "option-" + label, Label: label, Selected: selected == label,
					Action: func() { selected = label },
				})
			}
			Segmented{Key: "theme", Label: "Theme", Options: options, Animate: true}.View(c, semantic)
		})
	}, uitest.TestRootOpts{Width: 300, Height: 100, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)
	stepFrames(tv, time.Second)

	// Measure horizontal center of the highlighted Starfield option before clicking Daybreak.
	starfield := tv.MustFindByText(t, "Starfield")
	daybreak := tv.MustFindByText(t, "Daybreak")
	_, _, before := tv.Readback()

	tv.Click(daybreak)
	stepFrames(tv, 48*time.Millisecond)
	_, _, mid := tv.Readback()

	stepFrames(tv, time.Second)
	_, _, after := tv.Readback()

	diff := func(a, b []byte, x0, x1, y0, y1 int) int {
		sum := 0
		for y := max(0, y0); y < y1; y++ {
			for x := max(0, x0); x < x1; x++ {
				i := (y*300 + x) * 4
				for ch := 0; ch < 3; ch++ {
					d := int(a[i+ch]) - int(b[i+ch])
					if d < 0 {
						d = -d
					}
					sum += d
				}
			}
		}
		return sum
	}
	y0, y1 := int(starfield.Bounds.Y), int(starfield.Bounds.Y+starfield.Bounds.H)
	x0, x1 := int(starfield.Bounds.X), int(daybreak.Bounds.X+daybreak.Bounds.W)
	if diff(before, mid, x0, x1, y0, y1) == 0 || diff(mid, after, x0, x1, y0, y1) == 0 {
		t.Fatalf("segment highlight did not slide through intermediate frame (before->mid=%d mid->after=%d)",
			diff(before, mid, x0, x1, y0, y1), diff(mid, after, x0, x1, y0, y1))
	}
}

func TestSegmentedArrowsMoveFocusAndChoose(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	selected := "Starfield"
	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		semantic := settings.Semantic()
		theme.Provide(c, settings, semantic, func() {
			options := make([]SegmentOption, 0, 2)
			for _, label := range []string{"Starfield", "Daybreak"} {
				label := label
				options = append(options, SegmentOption{
					Key: "option-" + label, Label: label, Selected: selected == label,
					Action: func() { selected = label },
				})
			}
			Segmented{Key: "theme", Label: "Theme", Options: options}.View(c, semantic)
		})
	}, uitest.TestRootOpts{Width: 300, Height: 100, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)
	tv.PressKey(input.KeyTab)
	tv.StepFrame(16 * time.Millisecond)
	if !tv.MustFindByText(t, "Starfield").Focused {
		t.Fatal("Tab did not enter the chosen segment")
	}
	tv.PressKey(input.KeyRight)
	tv.StepFrame(16 * time.Millisecond)
	if selected != "Daybreak" || !tv.MustFindByText(t, "Daybreak").Focused {
		t.Fatalf("Right chose %q with focus on Daybreak=%v", selected, tv.MustFindByText(t, "Daybreak").Focused)
	}
}

func TestSegmentedMouseClickPreservesFocusWithoutFocusVisible(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	semantic := settings.Semantic()
	selected := "Starfield"
	priorRef := &ui.Ref{}
	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			ui.Col(c).Gap(12).PadAll(12).Bg(semantic.Surface.Background).Body(func() {
				ui.Box(c).
					Ref(priorRef).
					Focusable().
					Size(ui.Px(160), ui.Px(28)).
					Bg(semantic.Surface.Inset).
					Access(ui.Access{Role: input.RoleTextField, Label: "Prior focus"})
				options := make([]SegmentOption, 0, 2)
				for _, label := range []string{"Starfield", "Daybreak"} {
					label := label
					options = append(options, SegmentOption{
						Key: "option-" + label, Label: label, Selected: selected == label,
						Action: func() { selected = label },
					})
				}
				Segmented{Key: "theme", Label: "Theme", Options: options, Animate: false}.View(c, semantic)
			})
		})
	}, uitest.TestRootOpts{Width: 320, Height: 140, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)

	// Helper: count pixels along the perimeter of node n close to semantic.Border.Focused.
	fr, fg, fb, _ := semantic.Border.Focused.RGBA()
	wantR, wantG, wantB := int(fr*255+0.5), int(fg*255+0.5), int(fb*255+0.5)
	focusBorderPixels := func(n uitest.Node) int {
		w, h, px := tv.Readback()
		x0, y0 := max(0, int(n.Bounds.X)), max(0, int(n.Bounds.Y))
		x1, y1 := min(w-1, int(n.Bounds.X+n.Bounds.W-1)), min(h-1, int(n.Bounds.Y+n.Bounds.H-1))
		matches := 0
		check := func(x, y int) {
			i := (y*w + x) * 4
			dr := int(px[i]) - wantR
			dg := int(px[i+1]) - wantG
			db := int(px[i+2]) - wantB
			if dr < 0 {
				dr = -dr
			}
			if dg < 0 {
				dg = -dg
			}
			if db < 0 {
				db = -db
			}
			if dr <= 24 && dg <= 24 && db <= 24 {
				matches++
			}
		}
		for x := x0 + 4; x <= x1-4; x++ {
			check(x, y0)
			check(x, y1)
		}
		return matches
	}

	// 1. Clicking a segment with no prior focus chooses it without focusing or showing FocusVisible.
	daybreak := tv.MustFindByText(t, "Daybreak")
	tv.Click(daybreak)
	tv.StepFrame(16 * time.Millisecond)
	if selected != "Daybreak" {
		t.Fatalf("mouse click did not select Daybreak: got %q", selected)
	}
	if key, ok := tv.Root().FocusedKey(); ok {
		t.Fatalf("mouse click on Segmented unexpectedly focused key=%v", key)
	}
	daybreak = tv.MustFindByText(t, "Daybreak")
	if daybreak.Focused {
		t.Fatal("Daybreak segment became focused on mouse click")
	}
	if px := focusBorderPixels(daybreak); px > 0 {
		t.Fatalf("Daybreak segment rendered FocusVisible border after mouse click (%d matching border px)", px)
	}

	// 2. Focus a prior control via keyboard Tab, then click Starfield:
	//    prior focus must be preserved and Segmented must not activate FocusVisible.
	tv.PressKey(input.KeyTab)
	tv.StepFrame(16 * time.Millisecond)
	prior := tv.MustFindByText(t, "Prior focus")
	if !prior.Focused || !priorRef.IsFocused(nil) || !priorRef.IsFocusVisible(nil) {
		t.Fatalf("Prior focus did not receive keyboard focus: node.Focused=%v ref.Focused=%v ref.FocusVisible=%v",
			prior.Focused, priorRef.IsFocused(nil), priorRef.IsFocusVisible(nil))
	}
	priorKey, ok := tv.Root().FocusedKey()
	if !ok {
		t.Fatal("expected FocusedKey to be set on Prior focus")
	}

	starfield := tv.MustFindByText(t, "Starfield")
	tv.Click(starfield)
	tv.StepFrame(16 * time.Millisecond)
	if selected != "Starfield" {
		t.Fatalf("mouse click did not select Starfield: got %q", selected)
	}
	afterKey, ok := tv.Root().FocusedKey()
	if !ok || afterKey != priorKey || !priorRef.IsFocused(nil) {
		t.Fatalf("mouse click on Segmented stole prior focus: before=%v after=%v (ok=%v) priorRef.IsFocused=%v",
			priorKey, afterKey, ok, priorRef.IsFocused(nil))
	}
	starfield = tv.MustFindByText(t, "Starfield")
	daybreak = tv.MustFindByText(t, "Daybreak")
	if starfield.Focused || daybreak.Focused {
		t.Fatalf("segment became focused on mouse click: starfield=%v daybreak=%v", starfield.Focused, daybreak.Focused)
	}
	if px := focusBorderPixels(starfield); px > 0 {
		t.Fatalf("Starfield segment rendered FocusVisible border after mouse click (%d matching border px)", px)
	}

	// 3. Positive control: Tab into Segmented activates keyboard focus and FocusVisible border.
	tv.PressKey(input.KeyTab)
	tv.StepFrame(16 * time.Millisecond)
	starfield = tv.MustFindByText(t, "Starfield")
	if !starfield.Focused {
		t.Fatal("Tab did not move focus to active Starfield segment")
	}
	if px := focusBorderPixels(starfield); px == 0 {
		t.Fatal("expected FocusVisible border on Starfield segment after keyboard Tab (positive control failed)")
	}
}

func TestHoverEasesInQuicklyAndOutGently(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	semantic := settings.Semantic()
	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			ui.Col(c).W(ui.Px(240)).PadAll(20).Body(func() {
				ui.Row(c).
					Access(ui.Access{Role: input.RoleListItem, Label: "Hover me"}).
					W(ui.Pct(1)).
					H(ui.Px(32)).
					Bg(semantic.GhostElement.Background).
					Interactive(ui.Interactive{
						Hover:  ui.Visual{}.Bg(semantic.GhostElement.Hover).HoverOut(HoverOutSpring(true)),
						Spring: HoverInSpring(true),
					})
			})
		})
	}, uitest.TestRootOpts{Width: 300, Height: 120, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)
	row := tv.MustFindByText(t, "Hover me")
	x, y := int(row.Bounds.X+row.Bounds.W-6), int(row.Bounds.Y+row.Bounds.H/2)
	sample := func() int {
		w, _, px := tv.Readback()
		i := (y*w + x) * 4
		return int(px[i]) + int(px[i+1]) + int(px[i+2])
	}
	rest := sample()
	tv.MoveTo(float64(x), float64(y))
	stepFrames(tv, 48*time.Millisecond)
	partway := sample()
	stepFrames(tv, 400*time.Millisecond)
	full := sample()
	if full == rest {
		t.Fatal("hover never tinted the row")
	}
	if partway == rest || partway == full {
		t.Fatalf("hover snapped instead of easing in: rest=%d mid=%d full=%d", rest, partway, full)
	}
	tv.MoveTo(float64(x), 115)
	stepFrames(tv, 96*time.Millisecond)
	if leaving := sample(); leaving == rest || leaving == full {
		t.Fatalf("hover did not ease out: rest=%d mid=%d full=%d", rest, leaving, full)
	}
	stepFrames(tv, 500*time.Millisecond)
	if gone := sample(); gone != rest {
		t.Fatalf("hover tint remained: %d, rest %d", gone, rest)
	}
}
