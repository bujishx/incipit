package components

import (
	"fmt"
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/ui/theme"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
	"ekesti.dev/etch/ui/uitest"
)

type selectionFixture struct {
	selected int
	rev      *ui.State[int]
	track    *SelectionTrack
	tops     [3]float32
	at       [3]bool
}

func stepFrames(tv *uitest.TestView, d time.Duration) {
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
	tv, err := uitest.NewTestView(fixture.view, uitest.TestViewOptions{Width: 300, Height: 200, Scale: 1, Backend: "software"})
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
	tv, err := uitest.NewTestView(func(c *ui.Ctx) {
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
	}, uitest.TestViewOptions{Width: 300, Height: 100, Scale: 1, Backend: "software"})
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
	tv, err := uitest.NewTestView(func(c *ui.Ctx) {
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
	}, uitest.TestViewOptions{Width: 300, Height: 100, Scale: 1, Backend: "software"})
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

func TestHoverEasesInQuicklyAndOutGently(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	semantic := settings.Semantic()
	tv, err := uitest.NewTestView(func(c *ui.Ctx) {
		theme.Provide(c, settings, semantic, func() {
			ui.Col(c).W(ui.Px(240)).PadAll(20).Body(func() {
				ui.Row(c).
					Access(ui.Access{Role: input.RoleListItem, Label: "Hover me"}).
					W(ui.Pct(1)).
					H(ui.Px(32)).
					Bg(semantic.GhostElement.Background).
					InteractiveOpts(ui.InteractiveOpts{
						Hover:    ui.Style{}.Bg(semantic.GhostElement.Hover),
						HoverIn:  HoverInSpring(true),
						HoverOut: HoverOutSpring(true),
					})
			})
		})
	}, uitest.TestViewOptions{Width: 300, Height: 120, Scale: 1, Backend: "software"})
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
