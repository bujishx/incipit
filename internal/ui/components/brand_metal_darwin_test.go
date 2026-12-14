//go:build darwin

package components

import (
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/ekesti/etch/ui"
	"github.com/ekesti/etch/ui/uitest"
)

func TestBrandMarkMetalAOTShaderParity(t *testing.T) {
	settings := theme.DefaultSettings()
	drawnMetal := ui.NewState(float32(0))
	tvMetal, err := uitest.NewTestView(func(c *ui.Ctx) {
		semantic := settings.Semantic()
		theme.Provide(c, settings, semantic, func() {
			ui.Box(c).Fill().Bg(semantic.Surface.Background).Align(ui.AlignCenter, ui.AlignCenter).Body(func() {
				var mark BrandMark
				mark.View(c, 120, 120, semantic.Text.Default, drawnMetal.Get(c))
			})
		})
	}, uitest.TestViewOptions{Width: 160, Height: 160, Scale: 1, Backend: uitest.BackendMetal})
	if err != nil {
		t.Skipf("metal backend unavailable: %v", err)
	}
	defer tvMetal.Close()

	drawnSW := ui.NewState(float32(0))
	tvSW, err := uitest.NewTestView(func(c *ui.Ctx) {
		semantic := settings.Semantic()
		theme.Provide(c, settings, semantic, func() {
			ui.Box(c).Fill().Bg(semantic.Surface.Background).Align(ui.AlignCenter, ui.AlignCenter).Body(func() {
				var mark BrandMark
				mark.View(c, 120, 120, semantic.Text.Default, drawnSW.Get(c))
			})
		})
	}, uitest.TestViewOptions{Width: 160, Height: 160, Scale: 1, Backend: uitest.BackendSoftware})
	if err != nil {
		t.Fatal(err)
	}
	defer tvSW.Close()

	tvMetal.StepFrame(16 * time.Millisecond)
	tvSW.StepFrame(16 * time.Millisecond)
	w, h, emptyPx := tvMetal.Readback()
	emptyPx = append([]byte(nil), emptyPx...)

	drawnMetal.Set(0.45)
	drawnSW.Set(0.45)
	tvMetal.StepFrame(16 * time.Millisecond)
	tvSW.StepFrame(16 * time.Millisecond)
	_, _, midMetal := tvMetal.Readback()
	_, _, midSW := tvSW.Readback()
	midMetal = append([]byte(nil), midMetal...)
	midSW = append([]byte(nil), midSW...)

	drawnMetal.Set(1.0)
	drawnSW.Set(1.0)
	tvMetal.StepFrame(16 * time.Millisecond)
	tvSW.StepFrame(16 * time.Millisecond)
	_, _, fullMetal := tvMetal.Readback()
	_, _, fullSW := tvSW.Readback()
	fullMetal = append([]byte(nil), fullMetal...)
	fullSW = append([]byte(nil), fullSW...)

	diffCount := func(a, b []byte) int {
		n := 0
		for i := 0; i < w*h*4; i += 4 {
			if a[i] != b[i] || a[i+1] != b[i+1] || a[i+2] != b[i+2] {
				n++
			}
		}
		return n
	}
	midDiff := diffCount(emptyPx, midMetal)
	fullDiff := diffCount(emptyPx, fullMetal)
	if midDiff == 0 {
		t.Fatal("Metal AOT BrandMark at drawn=0.45 produced no visible ink")
	}
	if fullDiff <= midDiff {
		t.Fatalf("Metal AOT BrandMark ink soak did not expand: mid=%d full=%d", midDiff, fullDiff)
	}

	// Verify Metal AOT WGSL shader matches Software reference within tight tolerance.
	checkParity := func(label string, a, b []byte) {
		t.Helper()
		var maxDiff int
		var badPixels int
		for i := 0; i < w*h*4; i += 4 {
			for ch := 0; ch < 3; ch++ {
				d := int(a[i+ch]) - int(b[i+ch])
				if d < 0 {
					d = -d
				}
				if d > maxDiff {
					maxDiff = d
				}
				if d > 8 {
					badPixels++
					break
				}
			}
		}
		if badPixels > 0 {
			t.Errorf("%s Metal vs Software mismatch: %d pixels differ >8 (maxDiff=%d)", label, badPixels, maxDiff)
		}
	}
	checkParity("drawn=0.45", midMetal, midSW)
	checkParity("drawn=1.0", fullMetal, fullSW)
}
