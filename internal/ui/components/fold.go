package components

import (
	"time"

	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/ui"
)

// Fold opens and closes content in place. Its height follows the content's
// measured height on a spring, open or not, so what sits below slides rather
// than jumps.
type Fold struct {
	Key     string
	Open    bool
	Animate bool
	// Appear opens a fold that is first built open from shut.
	Appear bool
	// Settle is how long it takes to open or close; MotionPanel when zero.
	Settle time.Duration
}

type foldState struct {
	natural     *ui.State[float32]
	measured    *ui.State[bool]
	snapInitial bool
}

// View draws the fold and reports how open it is, from 0 to 1.
func (f Fold) View(c *ui.Ctx, content func()) float32 {
	var alpha float32
	ui.Key(c, f.Key, func() {
		st := ui.Use(c, func() *foldState {
			return &foldState{
				natural:  ui.NewState(float32(0)),
				measured: ui.NewState(false),
			}
		})
		settle := f.Settle
		if settle == 0 {
			settle = MotionPanel
		}
		open := float32(0)
		if f.Open {
			open = 1
		}

		measured := st.measured.Get(c)
		natural := st.natural.Get(c)
		snap := st.snapInitial
		st.snapInitial = false

		alphaSpec := Glide(settle)
		heightSpec := Glide(settle).ForDIP()
		if !f.Animate || !measured || snap {
			alphaSpec.Instant = true
			heightSpec.Instant = true
		}

		alphaTarget := open
		heightTarget := natural * open
		if !measured {
			if f.Open && !f.Appear {
				alphaTarget = 1
			} else {
				alphaTarget = 0
			}
			heightTarget = 0
		}

		alpha = ui.AnimateFloat(c, alphaTarget, alphaSpec)
		height := ui.AnimateFloat(c, heightTarget, heightSpec)

		if !f.Open && alpha <= 0.001 && height <= 0.25 && measured {
			ui.Col(c).W(ui.Pct(1)).H(ui.Px(0)).Clip(ui.ClipRect)
			alpha = 0
			return
		}

		fold := ui.Col(c).W(ui.Pct(1)).Clip(ui.ClipRect).Opacity(alpha)
		if measured || !f.Open || f.Appear {
			if height < natural-0.25 || height > natural+0.25 || !measured {
				fold = fold.H(ui.Px(max(0, height)))
			}
		}
		fold.Body(func() {
			ui.Col(c).W(ui.Pct(1)).Shrink(0).
				OnLayout(func(bounds, _ geom.RectF) {
					bh := float32(bounds.H)
					if bh > 0 && (bh != st.natural.Peek() || !st.measured.Peek()) {
						if !st.measured.Peek() && f.Open && !f.Appear {
							st.snapInitial = true
						}
						st.natural.Set(bh)
						st.measured.Set(true)
					}
				}).
				Body(content)
		})
	})
	return alpha
}
