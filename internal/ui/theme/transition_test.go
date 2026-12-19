package theme

import (
	"sync"
	"testing"
	"time"

	"ekesti.dev/etch/ui"
	"ekesti.dev/etch/ui/uitest"
)

// sameColors compares only colors; labels always name the target.
func sameColors(a, b Theme) bool {
	a.Dark, a.SchemeID, a.AccentFamily = b.Dark, b.SchemeID, b.AccentFamily
	return a == b
}

func TestTransitionCarriesAChangeAndSettles(t *testing.T) {
	t.Parallel()
	starfield, daybreak := DefaultSettings(), DefaultSettings()
	daybreak.Appearance = Daybreak
	start := time.Unix(1_700_000_000, 0)
	var colors Transition
	if got, moving := colors.At(starfield, start); !sameColors(got, starfield.Semantic()) || moving {
		t.Fatal("an untouched transition must show its settings, still")
	}
	colors.Retarget(daybreak.Semantic(), start)
	mid, moving := colors.At(daybreak, start.Add(ThemeTransition/3))
	if !moving || sameColors(mid, starfield.Semantic()) || sameColors(mid, daybreak.Semantic()) {
		t.Fatal("partway through a change shows neither end")
	}
	from, to := starfield.Semantic().Surface.Background.Premul()[0], daybreak.Semantic().Surface.Background.Premul()[0]
	if got := mid.Surface.Background.Premul()[0]; got <= from || got >= to {
		t.Fatalf("background red partway = %v, want between %v and %v", got, from, to)
	}
	if settled, moving := colors.At(daybreak, start.Add(3*ThemeTransition)); moving ||
		!sameColors(settled, daybreak.Semantic()) {
		t.Fatal("the change never settled")
	}
	colors.Jump(starfield.Semantic())
	if got, moving := colors.At(starfield, start.Add(3*ThemeTransition)); moving ||
		!sameColors(got, starfield.Semantic()) {
		t.Fatal("a jump did not show its theme at once")
	}
}

// Flipping back mid-change neither jumps nor reverses instantly: the colors
// keep their momentum for a moment, then ease back.
func TestReversingAChangeKeepsItsMomentum(t *testing.T) {
	t.Parallel()
	starfield, daybreak := DefaultSettings(), DefaultSettings()
	daybreak.Appearance = Daybreak
	start := time.Unix(1_700_000_000, 0)
	var colors Transition
	colors.Jump(starfield.Semantic())
	colors.Retarget(daybreak.Semantic(), start)
	flip := start.Add(ThemeTransition / 4)
	before, _ := colors.At(daybreak, flip)
	colors.Retarget(starfield.Semantic(), flip)
	same, _ := colors.At(starfield, flip)
	if !sameColors(same, before) {
		t.Fatal("reversing a change jumped")
	}
	// Still brightening just after the flip, toward Daybreak, before
	// turning back.
	later, _ := colors.At(starfield, flip.Add(8*time.Millisecond))
	if later.Surface.Background.Premul()[0] <= before.Surface.Background.Premul()[0] {
		t.Fatalf("the reversal snapped direction: %v then %v",
			before.Surface.Background.Premul()[0], later.Surface.Background.Premul()[0])
	}
	if settled, moving := colors.At(starfield, flip.Add(3*ThemeTransition)); moving ||
		!sameColors(settled, starfield.Semantic()) {
		t.Fatal("the reversal never settled")
	}
}

func TestTransitionFrameNowUnifiedAcrossViewsAndReopen(t *testing.T) {
	t.Parallel()
	starfield, daybreak := DefaultSettings(), DefaultSettings()
	daybreak.Appearance = Daybreak

	var colors Transition
	colors.Jump(starfield.Semantic())

	// Simulate an initial window running for 5 seconds of uptime, then closing
	// (macOS close-and-reopen resets the new ui.View's c.Now() to 0).
	var v1Got Theme
	var v1Moving bool
	tv1, err := uitest.NewTestView(func(c *ui.Ctx) {
		v1Got, v1Moving = colors.At(starfield, colors.FrameNow(c))
	}, uitest.TestViewOptions{Width: 100, Height: 100, Scale: 1, Backend: "noop"})
	if err != nil {
		t.Fatalf("NewTestView(v1): %v", err)
	}
	tv1.StepFrame(5 * time.Second)
	tv1.Close()
	if v1Moving || !sameColors(v1Got, starfield.Semantic()) {
		t.Fatalf("initial view should be settled on starfield, moving=%v", v1Moving)
	}

	// Reopened main view (c.Now() == 0) + simultaneous second view (e.g. export).
	var v2Got, v3Got Theme
	var v2Moving, v3Moving bool
	var nilNow time.Time
	rev2 := ui.NewState(uint64(0))
	rev3 := ui.NewState(uint64(0))
	tv2, err := uitest.NewTestView(func(c *ui.Ctx) {
		_ = rev2.Get(c)
		nilNow = (*Transition)(nil).FrameNow(c)
		v2Got, v2Moving = colors.At(daybreak, colors.FrameNow(c))
	}, uitest.TestViewOptions{Width: 100, Height: 100, Scale: 1, Backend: "noop"})
	if err != nil {
		t.Fatalf("NewTestView(v2): %v", err)
	}
	defer tv2.Close()

	tv3, err := uitest.NewTestView(func(c *ui.Ctx) {
		_ = rev3.Get(c)
		v3Got, v3Moving = colors.At(daybreak, colors.FrameNow(c))
	}, uitest.TestViewOptions{Width: 100, Height: 100, Scale: 1, Backend: "noop"})
	if err != nil {
		t.Fatalf("NewTestView(v3): %v", err)
	}
	defer tv3.Close()

	tv2.StepFrame(0)
	tv3.StepFrame(0)
	if nilNow.IsZero() {
		t.Fatal("nil Transition.FrameNow returned zero time")
	}

	// Retarget outside any ui.Ctx (as showAppearance does), then advance both views.
	colors.Retarget(daybreak.Semantic(), colors.Now())
	rev2.Touch()
	rev3.Touch()
	tv2.StepFrame(ThemeTransition / 3)
	tv3.StepFrame(ThemeTransition / 3)
	if !v2Moving || sameColors(v2Got, starfield.Semantic()) || sameColors(v2Got, daybreak.Semantic()) {
		t.Fatalf("reopened view did not animate after retarget: moving=%v", v2Moving)
	}
	if !v3Moving || sameColors(v3Got, starfield.Semantic()) || sameColors(v3Got, daybreak.Semantic()) {
		t.Fatalf("secondary view did not animate after retarget: moving=%v", v3Moving)
	}

	rev2.Touch()
	rev3.Touch()
	tv2.StepFrame(3 * ThemeTransition)
	tv3.StepFrame(3 * ThemeTransition)
	if v2Moving || !sameColors(v2Got, daybreak.Semantic()) {
		t.Fatalf("reopened view did not settle to daybreak: moving=%v", v2Moving)
	}
	if v3Moving || !sameColors(v3Got, daybreak.Semantic()) {
		t.Fatalf("secondary view did not settle to daybreak: moving=%v", v3Moving)
	}
}

func TestTransitionConcurrentAccessRaceFree(t *testing.T) {
	t.Parallel()
	starfield, daybreak := DefaultSettings(), DefaultSettings()
	daybreak.Appearance = Daybreak
	var colors Transition
	colors.Jump(starfield.Semantic())

	var wg sync.WaitGroup
	for i := range 4 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := range 50 {
				now := colors.Now()
				if (id+j)%2 == 0 {
					colors.Retarget(daybreak.Semantic(), now)
					_, _ = colors.At(daybreak, now.Add(time.Millisecond))
				} else {
					colors.Retarget(starfield.Semantic(), now)
					_, _ = colors.At(starfield, now.Add(time.Millisecond))
				}
			}
		}(i)
	}
	wg.Wait()
}
