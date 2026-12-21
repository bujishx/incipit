package components

import (
	"time"

	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/ui"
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
	natural     ui.State[float32]
	measured    ui.State[bool]
	closedGen   ui.State[uint64]
	openGen     uint64
	wasOpen     bool
	snapInitial bool
	parentGen   uint64
}

// View draws the fold and reports how open it is, from 0 to 1.
func (f Fold) View(c *ui.Ctx, content func()) float32 {
	var alpha float32
	ui.Key(c, f.Key, func() {
		st := ui.Use[foldState](c, func(s *foldState) {
			s.openGen = 1
		})
		st.parentGen++
		if f.Open && !st.wasOpen {
			st.openGen++
		}
		st.wasOpen = f.Open

		settle := f.Settle
		if settle == 0 {
			settle = MotionPanel
		}
		open := float32(0)
		if f.Open {
			open = 1
		}

		closedGen := st.closedGen.Get(c)
		gen := st.openGen

		alpha = 1
		if !f.Open {
			if st.measured.Peek() && (!f.Animate || closedGen == gen) {
				alpha = 0
			} else {
				alpha = 0.001 // closing until settled
			}
		}

		ui.Scope(c, func(c *ui.Ctx) {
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
			alphaCh := ui.Spring(c, alphaTarget, alphaSpec)
			heightCh := ui.Spring(c, heightTarget, heightSpec)
			height := heightCh.Observe(c)

			if !f.Open && measured {
				if !heightCh.Active(c) && !alphaCh.Active(c) && height <= 0.25 && alphaCh.Value() <= 0.001 {
					ui.Col(c).W(ui.Pct(1)).H(ui.Px(0)).Clip(ui.ClipRect)
					if st.closedGen.Peek() != gen {
						st.closedGen.Set(gen)
					}
					return
				}
				markClosedIfDone := func() {
					if !f.Open && !heightCh.Active(c) && !alphaCh.Active(c) && st.closedGen.Peek() != gen {
						st.closedGen.Set(gen)
					}
				}
				ui.OnSettle(c, heightCh, markClosedIfDone)
				ui.OnSettle(c, alphaCh, markClosedIfDone)
			}

			fold := ui.Col(c).W(ui.Pct(1)).Clip(ui.ClipRect)
			fold.Bind().Opacity(alphaCh)
			if measured || !f.Open || f.Appear {
				if height < natural-0.25 || height > natural+0.25 || !measured {
					fold = fold.H(ui.Px(max(0, height)))
				}
			}
			fold.Body(func() {
				ui.Memo(c, st.parentGen, func(c *ui.Ctx, _ uint64) {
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
		})
	})
	return alpha
}
