package components

import (
	"math"

	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/gfx/svg"
	"ekesti.dev/etch/ui"
)

// Ink is the hand's mark on a page: a ring drawn around what is chosen,
// a line drawn under a title, a check. Each wavers as a pen does, the
// same way for the same seed, so a mark stays itself from frame to frame,
// and draws itself on as drawn goes from 0 to 1.

// wobble is a smooth, repeatable waver from -1 to 1 along t, for seed.
func wobble(seed, t float32) float32 {
	s := float64(seed)
	x := float64(t)
	return float32(0.55*math.Sin(x*1.7+s*2.3) + 0.3*math.Sin(x*3.9+s*5.1) + 0.15*math.Sin(x*7.3+s*1.3))
}

// InkRing draws a loop around box, a little larger than it, as a pen
// circles a word: it starts at the upper left, goes round once and a bit
// past where it began, and leans as a hand does. The loop is a
// superellipse hugging the box's corners, so it never cuts across what
// it circles. width
// is the pen's.
func InkRing(p VectorPainter, box geom.RectF, ink ui.Color, width, seed, drawn float32) {
	if p == nil || drawn <= 0 || box.W <= 0 || box.H <= 0 {
		return
	}
	steps := 64
	if max(box.W, box.H) < 32 {
		steps = 24
	}
	const turn = 1.08 // once round and past the start
	cx, cy := float32(box.X+box.W/2), float32(box.Y+box.H/2)
	rx, ry := float32(box.W/2)+width*3, float32(box.H/2)+width*3
	// 2 would be an ellipse, which cuts a card's corners; 4 and more
	// square the loop toward the box's corners, the more the wider it is.
	// A small mark, as a dot circled, keeps a round loop.
	n := 4 + 2*min(1, max(0, max(float32(box.W), float32(box.H))/min(float32(box.W), float32(box.H))-1)/2)
	if max(box.W, box.H) < 32 {
		n = 2
	}
	var pb svg.PathBuilder
	start := float32(-2.4) + 0.15*wobble(seed, 0)
	for i := 0; i <= steps; i++ {
		u := float32(i) / float32(steps)
		a := float64(start + u*turn*2*math.Pi)
		c, s := math.Cos(a), math.Sin(a)
		ex := float32(math.Copysign(math.Pow(math.Abs(c), 2/float64(n)), c))
		ey := float32(math.Copysign(math.Pow(math.Abs(s), 2/float64(n)), s))
		// The loop opens as it ends, so its two ends pass each other.
		grow := 1 + 0.012*wobble(seed, u*6) + 0.03*u
		x := cx + (rx*grow+width*0.6*wobble(seed+7, u*5))*ex
		y := cy + (ry*grow+width*0.8*wobble(seed+3, u*4))*ey
		if i == 0 {
			pb.MoveTo(x, y)
		} else {
			pb.LineTo(x, y)
		}
	}
	trimmed := trimPath(pb.Commands(), Smoothstep(drawn))
	strokeStyled(p, trimmed, svg.StrokeStyle{
		Width: width,
		Cap:   svg.CapRound,
		Join:  svg.JoinRound,
	}, ink)
}

// InkCheck draws a check in box, its short stroke then its long one.
func InkCheck(p VectorPainter, box geom.RectF, ink ui.Color, width, drawn float32) {
	if p == nil || drawn <= 0 {
		return
	}
	var pb svg.PathBuilder
	x, y, w, h := float32(box.X), float32(box.Y), float32(box.W), float32(box.H)
	pb.MoveTo(x+w*0.12, y+h*0.55)
	pb.QuadTo(x+w*0.3, y+h*0.68, x+w*0.4, y+h*0.86)
	pb.QuadTo(x+w*0.58, y+h*0.4, x+w*0.92, y+h*0.12)
	trimmed := trimPath(pb.Commands(), Smoothstep(drawn))
	strokeStyled(p, trimmed, svg.StrokeStyle{
		Width: width,
		Cap:   svg.CapRound,
		Join:  svg.JoinRound,
	}, ink)
}

// InkStar draws a small four-pointed spark at (x, y), size across, as a
// margin doodle, twinkling as glow goes from 0 to 1.
func InkStar(p VectorPainter, x, y, size float32, ink ui.Color, glow float32) {
	if p == nil {
		return
	}
	r := size / 2 * (0.8 + 0.2*glow)
	w := r * 0.22
	var pb svg.PathBuilder
	pb.MoveTo(x, y-r)
	pb.QuadTo(x+w, y-w, x+r, y)
	pb.QuadTo(x+w, y+w, x, y+r)
	pb.QuadTo(x-w, y+w, x-r, y)
	pb.QuadTo(x-w, y-w, x, y-r)
	pb.Close()
	p.FillPath(svg.WrapPath(pb.Commands()), svg.FillNonZero, ink.ScaleAlpha(0.45+0.55*glow))
}
