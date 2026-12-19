package components

import (
	"math"

	"ekesti.dev/etch/gfx/svg"
	"ekesti.dev/etch/ui"
)

// trimPath flattens cmds to line segments and returns the prefix of total
// arclength within [0, clamp(end, 0, 1)]. When end >= 1 it returns cmds
// unchanged; when end <= 0 it returns nil.
func trimPath(cmds []svg.PathCmd, end float32) []svg.PathCmd {
	if end <= 0 || len(cmds) == 0 {
		return nil
	}
	if end >= 1 {
		return cmds
	}
	type subpoly struct {
		pts  [][2]float32
		lens []float32 // cumulative length at each point (lens[0] == 0)
	}
	var polys []subpoly
	var cur *subpoly
	var startX, startY, curX, curY float32
	total := float32(0)

	addPt := func(x, y float32) {
		if cur == nil {
			polys = append(polys, subpoly{pts: [][2]float32{{x, y}}, lens: []float32{0}})
			cur = &polys[len(polys)-1]
			startX, startY = x, y
			curX, curY = x, y
			return
		}
		last := cur.pts[len(cur.pts)-1]
		seg := float32(math.Hypot(float64(x-last[0]), float64(y-last[1])))
		if seg <= 1e-5 {
			curX, curY = x, y
			return
		}
		total += seg
		cur.pts = append(cur.pts, [2]float32{x, y})
		cur.lens = append(cur.lens, total)
		curX, curY = x, y
	}

	const bezSteps = 16
	for _, c := range cmds {
		switch c.Op {
		case svg.PathMove:
			polys = append(polys, subpoly{pts: [][2]float32{{c.X0, c.Y0}}, lens: []float32{total}})
			cur = &polys[len(polys)-1]
			startX, startY = c.X0, c.Y0
			curX, curY = c.X0, c.Y0
		case svg.PathLine:
			addPt(c.X0, c.Y0)
		case svg.PathQuad:
			x0, y0 := curX, curY
			for i := 1; i <= bezSteps; i++ {
				t := float32(i) / bezSteps
				u := 1 - t
				x := u*u*x0 + 2*u*t*c.X0 + t*t*c.X1
				y := u*u*y0 + 2*u*t*c.Y0 + t*t*c.Y1
				addPt(x, y)
			}
		case svg.PathCubic:
			x0, y0 := curX, curY
			for i := 1; i <= bezSteps; i++ {
				t := float32(i) / bezSteps
				u := 1 - t
				u2, t2 := u*u, t*t
				x := u2*u*x0 + 3*u2*t*c.X0 + 3*u*t2*c.X1 + t2*t*c.X2
				y := u2*u*y0 + 3*u2*t*c.Y0 + 3*u*t2*c.Y1 + t2*t*c.Y2
				addPt(x, y)
			}
		case svg.PathClose:
			if cur != nil {
				addPt(startX, startY)
				cur = nil
			}
		}
	}
	if total <= 0 {
		return nil
	}
	target := total * end
	var pb svg.PathBuilder
	for i := range polys {
		p := &polys[i]
		if len(p.pts) == 0 || p.lens[0] >= target {
			break
		}
		pb.MoveTo(p.pts[0][0], p.pts[0][1])
		for j := 1; j < len(p.pts); j++ {
			if p.lens[j] <= target {
				pb.LineTo(p.pts[j][0], p.pts[j][1])
				continue
			}
			span := p.lens[j] - p.lens[j-1]
			if span > 1e-6 {
				frac := (target - p.lens[j-1]) / span
				lx := p.pts[j-1][0] + (p.pts[j][0]-p.pts[j-1][0])*frac
				ly := p.pts[j-1][1] + (p.pts[j][1]-p.pts[j-1][1])*frac
				pb.LineTo(lx, ly)
			}
			return pb.Commands()
		}
	}
	return pb.Commands()
}

// strokeStyled paints cmds with arbitrary cap, join, and dash styles.
func strokeStyled(p VectorPainter, cmds []svg.PathCmd, st svg.StrokeStyle, col ui.Color) {
	if p == nil || len(cmds) == 0 || st.Width <= 0 || col.Premul()[3] <= 0 {
		return
	}
	path := svg.WrapPath(cmds)
	if !svg.NeedsStrokeExpansion(st) {
		p.StrokePath(path, st, col)
		return
	}
	if expanded := path.ExpandStroke(st); !expanded.Empty() {
		p.FillPath(expanded, svg.FillNonZero, col)
	}
}
