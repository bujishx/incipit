package components

import (
	"math"
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/ui/theme"
	"ekesti.dev/etch/ui"
	"ekesti.dev/etch/ui/uitest"
)

func TestSmoothstepMatchesIncipitChromeCurve(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		input float32
		want  float32
	}{
		{-1, 0},
		{0, 0},
		{0.25, 0.15625},
		{0.5, 0.5},
		{0.75, 0.84375},
		{1, 1},
		{2, 1},
	} {
		if got := Smoothstep(test.input); math.Abs(float64(got-test.want)) > 0.0001 {
			t.Fatalf("Smoothstep(%v) = %v, want %v", test.input, got, test.want)
		}
	}
}

func TestMotionEnabledCombinesWindowAndDesktopPolicy(t *testing.T) {
	t.Parallel()
	enabled := ui.NewState(true)
	var got bool
	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		got = MotionEnabled(c, enabled.Get(c))
		ui.Box(c).Fill()
	}, uitest.TestRootOpts{Width: 100, Height: 100, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)
	if !got {
		t.Fatal("active window with motion enabled did not animate")
	}
	f, tr := false, true
	tv.OverrideEnv(uitest.EnvOverride{Active: &f})
	if !got {
		t.Fatal("unfocused visible window stopped animating")
	}
	tv.OverrideEnv(uitest.EnvOverride{Active: &tr, Occluded: &tr})
	if got {
		t.Fatal("hidden window animated")
	}
	tv.OverrideEnv(uitest.EnvOverride{Occluded: &f})
	enabled.Set(false)
	tv.StepFrame(16 * time.Millisecond)
	if got {
		t.Fatal("disabled motion animated")
	}
	enabled.Set(true)
	tv.OverrideEnv(uitest.EnvOverride{ReduceMotion: &tr})
	if got {
		t.Fatal("reduced motion animated")
	}
}

func TestProvideReducedMotionScopedPerView(t *testing.T) {
	t.Parallel()
	reducedA := ui.NewState(true)
	reducedB := ui.NewState(false)
	var gotA, gotB, enabledA, enabledB bool

	tvA, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		ProvideReducedMotion(c, reducedA.Get(c), func() {
			gotA = ReducedMotion(c)
			enabledA = MotionEnabled(c, true)
			ui.Box(c).Fill()
		})
	}, uitest.TestRootOpts{Width: 100, Height: 100, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	tvB, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		ProvideReducedMotion(c, reducedB.Get(c), func() {
			gotB = ReducedMotion(c)
			enabledB = MotionEnabled(c, true)
			ui.Box(c).Fill()
		})
	}, uitest.TestRootOpts{Width: 100, Height: 100, Scale: 1, Backend: "software"})
	if err != nil {
		tvA.Close()
		t.Fatal(err)
	}
	defer tvB.Close()

	tvA.StepFrame(16 * time.Millisecond)
	tvB.StepFrame(16 * time.Millisecond)
	if !gotA || enabledA {
		t.Fatalf("view A with ProvideReducedMotion(true): gotA=%v enabledA=%v", gotA, enabledA)
	}
	if gotB || !enabledB {
		t.Fatalf("view B with ProvideReducedMotion(false): gotB=%v enabledB=%v", gotB, enabledB)
	}

	// OS ReduceMotion overrides ProvideReducedMotion(false).
	tr := true
	tvB.OverrideEnv(uitest.EnvOverride{ReduceMotion: &tr})
	if !gotB || enabledB {
		t.Fatalf("view B with OS ReduceMotion: gotB=%v enabledB=%v", gotB, enabledB)
	}
	fa := false
	tvB.OverrideEnv(uitest.EnvOverride{ReduceMotion: &fa})
	if gotB || !enabledB {
		t.Fatalf("view B after clearing OS ReduceMotion: gotB=%v enabledB=%v", gotB, enabledB)
	}

	// Closing tvA cleans up its View context without affecting tvB.
	tvA.Close()
	tvB.StepFrame(16 * time.Millisecond)
	if gotB || !enabledB {
		t.Fatalf("closing view A affected view B: gotB=%v enabledB=%v", gotB, enabledB)
	}
}

func TestFoldOpensClosesAndReopensSmoothly(t *testing.T) {
	t.Parallel()
	open := ui.NewState(false)
	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		Fold{Key: "fold", Open: open.Get(c), Animate: true}.View(c, func() {
			ui.Box(c).W(ui.Px(200)).H(ui.Px(100))
		})
	}, uitest.TestRootOpts{Width: 240, Height: 200, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.Settle()
	open.Set(true)
	tv.StepFrame(16 * time.Millisecond)
	tv.StepFrame(16 * time.Millisecond)
	tv.StepFrame(16 * time.Millisecond)

	// Re-closing and reopening must animate smoothly through intermediate heights.
	tv.Settle()
	open.Set(false)
	tv.Settle()
	open.Set(true)
	tv.StepFrame(16 * time.Millisecond)
	tv.StepFrame(16 * time.Millisecond)
	tv.StepFrame(16 * time.Millisecond)
	var foldH float64
	for _, n := range tv.Root().Dev().TreeSnapshot() {
		if n.Bounds.W == 240 && n.Bounds.H > 0 && n.Bounds.H < 100 {
			foldH = n.Bounds.H
			break
		}
	}
	if foldH <= 0 || foldH >= 100 {
		t.Fatalf("reopened Fold height at 48ms = %v, want smooth intermediate (0..100)", foldH)
	}
	tv.Settle()
}

func TestRollingNumberPrunesSettledEntries(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	semantic := settings.Semantic()
	val := ui.NewState(10)
	var rn RollingNumber
	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		v := val.Get(c)
		theme.Provide(c, settings, semantic, func() {
			rn.View(c, "rn", v, 14, 20, semantic.Text.Default, true)
		})
	}, uitest.TestRootOpts{Width: 200, Height: 60, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.Settle()
	val.Set(25)
	tv.StepFrame(16 * time.Millisecond)
	if len(rn.entries) < 2 {
		t.Fatalf("during animation entries = %d, want >= 2", len(rn.entries))
	}
	tv.Settle()
	if len(rn.entries) != 1 || rn.entries[0].value != 25 {
		t.Fatalf("after settle entries = %+v, want single settled entry 25", rn.entries)
	}
}
