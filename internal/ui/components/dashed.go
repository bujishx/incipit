package components

import (
	"math"
	"sync"

	"github.com/caelyreth/incipit/internal/ui/theme"
	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/gfx/svg"
	"ekesti.dev/etch/ui"
)

type dashedKey struct {
	w, h, radius, width float32
}

var (
	dashedMu    sync.RWMutex
	dashedCache = map[dashedKey][4][]svg.PathCmd{}
)

// DashedOutline strokes a dashed outline width wide just inside r, its
// corners rounded by radius.
func DashedOutline(p VectorPainter, r geom.RectF, radius, width float32, color ui.Color) {
	if p == nil || width <= 0 || color.Premul()[3] <= 0 {
		return
	}
	inset := width / 2
	x, y, w, h := inset, inset, float32(r.W)-width, float32(r.H)-width
	radius = max(0, min(radius-inset, w/2, h/2))
	if w <= 0 || h <= 0 {
		return
	}
	key := dashedKey{w: w, h: h, radius: radius, width: width}
	dashedMu.RLock()
	cmds, ok := dashedCache[key]
	dashedMu.RUnlock()
	if !ok {
		dash, gap := 4*width, 3*width
		corners := [4][2]float32{
			{x + radius, y + radius}, {x + w - radius, y + radius},
			{x + w - radius, y + h - radius}, {x + radius, y + h - radius},
		}
		sides := [4]float32{w - 2*radius, h - 2*radius, w - 2*radius, h - 2*radius}
		for side := range 4 {
			from := float64(225+90*side) * math.Pi / 180
			length := sides[side] + float32(math.Pi)*radius/2
			n := max(1, float32(math.Round(float64(length/(dash+gap)))))
			scale := length / (n * (dash + gap))
			var run svg.PathBuilder
			start := corners[side]
			end := corners[(side+1)%4]
			arc(&run, start, radius, from, from+math.Pi/4, true)
			arc(&run, end, radius, from+math.Pi/4, from+math.Pi/2, false)
			st := svg.StrokeStyle{
				Width:      width,
				Cap:        svg.CapButt,
				Join:       svg.JoinMiter,
				DashArray:  []float32{dash * scale, gap * scale},
				DashOffset: dash * scale / 2,
			}
			cmds[side] = svg.ExpandStroke(run.Commands(), st)
		}
		dashedMu.Lock()
		if len(dashedCache) >= 256 {
			clear(dashedCache)
		}
		dashedCache[key] = cmds
		dashedMu.Unlock()
	}
	if r.X != 0 || r.Y != 0 {
		p.PushTranslate(float32(r.X), float32(r.Y))
		defer p.PopTransform()
	}
	for side := range 4 {
		if len(cmds[side]) > 0 {
			p.FillPath(svg.WrapPath(cmds[side]), svg.FillNonZero, color)
		}
	}
}

func arc(path *svg.PathBuilder, center [2]float32, radius float32, a0, a1 float64, begin bool) {
	point := func(a float64) (float32, float32) {
		return center[0] + radius*float32(math.Cos(a)), center[1] + radius*float32(math.Sin(a))
	}
	x0, y0 := point(a0)
	x1, y1 := point(a1)
	if begin {
		path.MoveTo(x0, y0)
	} else {
		path.LineTo(x0, y0)
	}
	if radius <= 0 {
		return
	}
	k := radius * float32(4.0/3.0*math.Tan((a1-a0)/4))
	path.CubicTo(
		x0-k*float32(math.Sin(a0)), y0+k*float32(math.Cos(a0)),
		x1+k*float32(math.Sin(a1)), y1-k*float32(math.Cos(a1)),
		x1, y1,
	)
}

// StrokeDashed strokes cmds as a dashed outline of width, dash, and gap DIPs.
func StrokeDashed(p VectorPainter, cmds []svg.PathCmd, width, dash, gap float32, color ui.Color) {
	strokeStyled(p, cmds, svg.StrokeStyle{
		Width:      width,
		Cap:        svg.CapButt,
		Join:       svg.JoinMiter,
		DashArray:  []float32{dash, gap},
		DashOffset: dash / 2,
	}, color)
}

// DropFrame is where something dragged would land: a dashed outline in the
// accent over its faint tint, as a list's drop place and the page's show.
// shown fades it in and out.
func DropFrame(p VectorPainter, r geom.RectF, radius, shown float32, t theme.Theme) {
	if p == nil || r.W <= 0.5 || r.H <= 0.5 || shown <= 0 {
		return
	}
	p.FillRoundedRect(r, [4]float32{radius, radius, radius, radius}, t.Accent.Hint.ScaleAlpha(shown))
	DashedOutline(p, r, radius, 1, t.Accent.Foreground.ScaleAlpha(0.65*shown))
}
