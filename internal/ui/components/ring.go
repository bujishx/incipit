package components

import (
	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/gfx/svg"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

// ProgressRing is a ring size across that fills clockwise from the top as
// far as done says, from 0 to 1.
func ProgressRing(c *ui.Ctx, key string, size, width, done float32, track, ink ui.Color, label string) ui.Handle {
	done = max(0, min(done, 1))
	var out ui.Handle
	ui.Key(c, key, func() {
		out = ui.Box(c).Size(ui.Px(size), ui.Px(size)).Shrink(0).
			Access(ui.Access{Role: input.RoleImage, Label: label}).
			Draw(func(cv *ui.Canvas, r geom.RectF) {
				cx := float32(r.X + r.W/2)
				cy := float32(r.Y + r.H/2)
				rad := (float32(min(r.W, r.H)) - width) / 2
				var ring svg.PathBuilder
				topCircle(&ring, cx, cy, rad)
				strokeStyled(cv, ring.Commands(), svg.StrokeStyle{Width: width}, track)
				if done > 0 {
					var arc svg.PathBuilder
					topCircle(&arc, cx, cy, rad)
					strokeStyled(cv, trimPath(arc.Commands(), done), svg.StrokeStyle{
						Width: width,
						Cap:   svg.CapRound,
						Join:  svg.JoinRound,
					}, ink)
				}
				if done >= 1 {
					var check svg.PathBuilder
					in := rad - width
					check.MoveTo(cx-in*0.55, cy+in*0.02)
					check.LineTo(cx-in*0.12, cy+in*0.45)
					check.LineTo(cx+in*0.6, cy-in*0.4)
					strokeStyled(cv, check.Commands(), svg.StrokeStyle{Width: width * 0.85}, ink)
				}
			})
	})
	return out
}

func topCircle(path *svg.PathBuilder, cx, cy, r float32) {
	const k = 0.5522847498
	path.MoveTo(cx, cy-r)
	path.CubicTo(cx+r*k, cy-r, cx+r, cy-r*k, cx+r, cy)
	path.CubicTo(cx+r, cy+r*k, cx+r*k, cy+r, cx, cy+r)
	path.CubicTo(cx-r*k, cy+r, cx-r, cy+r*k, cx-r, cy)
	path.CubicTo(cx-r, cy-r*k, cx-r*k, cy-r, cx, cy-r)
}
