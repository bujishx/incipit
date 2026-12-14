package components

import (
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/ui"
	"github.com/ekesti/etch/ui/uitest"
)

func TestBrandMarkProgressiveInkSoak(t *testing.T) {
	t.Parallel()
	if aspect := BrandAspect(); aspect <= 0 {
		t.Fatalf("BrandAspect = %v", aspect)
	}
	settings := theme.DefaultSettings()
	drawn := ui.NewState(float32(0))
	tv, err := uitest.NewTestView(func(c *ui.Ctx) {
		semantic := settings.Semantic()
		theme.Provide(c, settings, semantic, func() {
			ui.Box(c).Fill().Bg(semantic.Surface.Background).Align(ui.AlignCenter, ui.AlignCenter).Body(func() {
				var mark BrandMark
				mark.View(c, 120, 120, semantic.Text.Default, drawn.Get(c))
			})
		})
	}, uitest.TestViewOptions{Width: 160, Height: 160, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	nonGround := func() int {
		_, _, bg := tv.Readback()
		_ = bg
		return 0
	}
	_ = nonGround

	tv.StepFrame(16 * time.Millisecond)
	w, h, emptyPx := tv.Readback()

	drawn.Set(0.45)
	tv.StepFrame(16 * time.Millisecond)
	_, _, midPx := tv.Readback()

	drawn.Set(1.0)
	tv.StepFrame(16 * time.Millisecond)
	_, _, fullPx := tv.Readback()

	diffCount := func(a, b []byte) int {
		n := 0
		for i := 0; i < w*h*4; i += 4 {
			if a[i] != b[i] || a[i+1] != b[i+1] || a[i+2] != b[i+2] {
				n++
			}
		}
		return n
	}
	midDiff := diffCount(emptyPx, midPx)
	fullDiff := diffCount(emptyPx, fullPx)
	if midDiff == 0 {
		t.Fatal("BrandMark at drawn=0.45 produced no visible ink")
	}
	if fullDiff <= midDiff {
		t.Fatalf("BrandMark ink soak did not expand: mid=%d full=%d", midDiff, fullDiff)
	}
}

func TestBrandStampAssetMetadata(t *testing.T) {
	t.Parallel()
	if !BrandStamp.Valid() {
		t.Fatal("BrandStamp shader asset is not valid")
	}
	if got := BrandStamp.Name(); got != "brand_stamp" {
		t.Fatalf("BrandStamp.Name() = %q, want %q", got, "brand_stamp")
	}
	if got := BrandStamp.ExpectsTextures(); got != 1 {
		t.Fatalf("BrandStamp.ExpectsTextures() = %d, want 1", got)
	}
	u := BrandStampParams{Drawn: 0.45}.Uniforms()
	if u[0][0] != 0.45 {
		t.Fatalf("BrandStampParams.Uniforms()[0][0] = %v, want 0.45", u[0][0])
	}
}

func TestBrandMarkFallbackRendersVisibly(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	drawn := ui.NewState(float32(0))
	tv, err := uitest.NewTestView(func(c *ui.Ctx) {
		semantic := settings.Semantic()
		theme.Provide(c, settings, semantic, func() {
			ui.Box(c).Fill().Bg(semantic.Surface.Background).Align(ui.AlignCenter, ui.AlignCenter).Body(func() {
				var mark BrandMark
				d := drawn.Get(c)
				ui.Box(c).Size(ui.Px(120), ui.Px(120)).Draw(func(cv *ui.Canvas, box geom.RectF) {
					mark.Paint(cv, box, semantic.Text.Default, d)
				})
			})
		})
	}, uitest.TestViewOptions{Width: 160, Height: 160, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)
	w, h, emptyPx := tv.Readback()

	drawn.Set(1.0)
	tv.StepFrame(16 * time.Millisecond)
	_, _, fullPx := tv.Readback()

	diff := 0
	for i := 0; i < w*h*4; i += 4 {
		if emptyPx[i] != fullPx[i] || emptyPx[i+1] != fullPx[i+1] || emptyPx[i+2] != fullPx[i+2] {
			diff++
		}
	}
	if diff == 0 {
		t.Fatal("BrandMark fallback Paint path produced no visible ink")
	}
}

func TestBrandMarkViewScopedResourceDisposal(t *testing.T) {
	t.Parallel()
	settings := theme.DefaultSettings()
	show := ui.NewState(true)
	size := ui.NewState(float32(60))
	tv, err := uitest.NewTestView(func(c *ui.Ctx) {
		semantic := settings.Semantic()
		theme.Provide(c, settings, semantic, func() {
			ui.Box(c).Fill().Bg(semantic.Surface.Background).Align(ui.AlignCenter, ui.AlignCenter).Body(func() {
				if show.Get(c) {
					sz := size.Get(c)
					var mark BrandMark
					mark.View(c, sz, sz, semantic.Text.Default, 1.0)
				}
			})
		})
	}, uitest.TestViewOptions{Width: 200, Height: 200, Scale: 1, Backend: "software"})
	if err != nil {
		t.Fatal(err)
	}
	defer tv.Close()

	tv.StepFrame(16 * time.Millisecond)
	// Resize across brandStep boundary so old texture is deleted and replaced.
	size.Set(140)
	tv.StepFrame(16 * time.Millisecond)
	// Unmount so ui.Use disposer releases the mask texture cleanly.
	show.Set(false)
	tv.StepFrame(16 * time.Millisecond)
	// Re-mount to ensure fresh registration works cleanly after disposal.
	show.Set(true)
	tv.StepFrame(16 * time.Millisecond)
	w, h, px := tv.Readback()
	r0, g0, b0 := px[0], px[1], px[2]
	ink := 0
	for i := 0; i < w*h*4; i += 4 {
		if px[i] != r0 || px[i+1] != g0 || px[i+2] != b0 {
			ink++
		}
	}
	if ink == 0 {
		t.Fatal("BrandMark did not render visibly after unmount/remount cycle")
	}
}
