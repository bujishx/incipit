package pdf

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/gfx/svg"
	"github.com/ekesti/etch/gfx/text"
	"github.com/ekesti/etch/ui"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
	"golang.org/x/image/vector"
)

// Image draws page i as it prints, width pixels wide, on its ground. It
// reads the layout alone: pages may be drawn at once, on any goroutine.
func (l *Layout) Image(i, width int) *image.RGBA {
	paper := l.options.Page
	k := float32(width) / paper.Width
	height := max(int(math.Round(float64(paper.Height*k))), 1)
	c := &canvas{img: image.NewRGBA(image.Rect(0, 0, width, height)), layout: l}
	draw.Draw(c.img, c.img.Bounds(), image.White, image.Point{}, draw.Src)
	if g := l.options.Ground; colorAlpha(g) > 0 {
		r, gg, b, a := colorChannels(g)
		draw.Draw(c.img, c.img.Bounds(), image.NewUniform(color.NRGBA{R: r, G: gg, B: b, A: a}), image.Point{}, draw.Over)
	}
	if i < 0 || i >= len(l.cuts) {
		return c.img
	}
	for _, p := range l.parts(i) {
		s := p.scale * k
		at := affine{s, 0, 0, s, p.x * k, p.y*k - s*p.top}
		c.clips = []clip{{rect: c.img.Bounds()}}
		c.pushClip(at, rectF{Y: p.top, W: p.drawing.Width, H: p.bottom - p.top}, [4]float32{})
		for _, op := range p.shown() {
			c.op(at, p.drawing, op)
		}
	}
	return c.img
}

// affine maps x, y to a*x + c*y + x, b*x + d*y + y.
type affine struct{ a, b, c, d, x, y float32 }

func (m affine) at(x, y float32) (float32, float32) {
	return m.a*x + m.c*y + m.x, m.b*x + m.d*y + m.y
}

// under is m after t.
func (m affine) under(t geom.Transform2D) affine {
	if t == geom.Identity() {
		return m
	}
	x, y := m.at(t[4], t[5])
	return affine{
		m.a*t[0] + m.c*t[1],
		m.b*t[0] + m.d*t[1],
		m.a*t[2] + m.c*t[3],
		m.b*t[2] + m.d*t[3],
		x, y,
	}
}

// clip is what may be drawn on: a rectangle of pixels and, where its edge
// is not the rectangle's, how far each is within it.
type clip struct {
	rect image.Rectangle
	mask *image.Alpha
}

// canvas draws recorded operations on a page's picture, shapes as coverage by
// their nonzero winding.
type canvas struct {
	img    *image.RGBA
	layout *Layout
	clips  []clip
	z      vector.Rasterizer
	shape  shape
}

func (c *canvas) op(page affine, dr *Drawing, op RecordOp) {
	pushed := false
	if op.State.Clip.HasClip {
		cr := op.State.Clip.Rect
		c.pushClip(page, rectF{X: float32(cr.X), Y: float32(cr.Y), W: float32(cr.W), H: float32(cr.H)}, op.State.Clip.Radii)
		pushed = true
	}
	defer func() {
		if pushed && len(c.clips) > 1 {
			c.clips = c.clips[:len(c.clips)-1]
		}
	}()
	m := page.under(op.State.Transform)
	switch op.Kind {
	case OpFillRect:
		if colorAlpha(op.Color) <= 0 {
			return
		}
		r := rectF{X: float32(op.Rect.X), Y: float32(op.Rect.Y), W: float32(op.Rect.W), H: float32(op.Rect.H)}
		c.shape.reset(m)
		c.shape.roundRect(r, op.Radii, false)
		c.fill(op.Color)
	case OpBorder:
		if colorAlpha(op.Color) <= 0 || op.BorderWidth <= 0 {
			return
		}
		r := rectF{X: float32(op.Rect.X), Y: float32(op.Rect.Y), W: float32(op.Rect.W), H: float32(op.Rect.H)}
		w := op.BorderWidth
		c.shape.reset(m)
		c.shape.roundRect(r, op.Radii, false)
		inner := rectF{X: r.X + w, Y: r.Y + w, W: r.W - 2*w, H: r.H - 2*w}
		var radii [4]float32
		for i := range radii {
			radii[i] = max(abs(op.Radii[i])-w, 0)
		}
		if inner.W > 0 && inner.H > 0 {
			c.shape.roundRect(inner, radii, true)
		}
		c.fill(op.Color)
	case OpFillPath, OpStrokePath:
		if colorAlpha(op.Color) <= 0 || op.Path.Empty() {
			return
		}
		c.shape.reset(m)
		if op.Kind == OpStrokePath && op.StrokeWidth > 0 {
			c.shape.stroke(op.Path, op.StrokeWidth)
		} else {
			c.shape.svgPath(op.Path)
		}
		c.fill(op.Color)
	case OpText:
		lay := op.TextLayout
		if lay == nil || len(lay.Lines) == 0 {
			return
		}
		for li := range lay.Lines {
			line := &lay.Lines[li]
			for gi := range line.Glyphs {
				g := line.Glyphs[gi]
				if g.Object || g.Font == nil {
					continue
				}
				cl := line.GlyphCluster(g)
				col := glyphColor(op, cl)
				if colorAlpha(col) <= 0 {
					continue
				}
				gx := op.TextPos[0] + g.X
				gy := op.TextPos[1] + line.GlyphY(g)
				if pic, ok := c.layout.pictures[glyphKey{g.Font, g.ID}]; ok {
					_, _, _, a := colorChannels(col)
					c.imageData(m, pic.data, geom.RectF{}, pic.rectAt(gx, gy), a)
					continue
				}
				if segs := c.layout.outline(g.Font, g.ID); len(segs) > 0 {
					// text.GlyphPath is y-up from the baseline; flip Y into y-down page coords.
					c.shape.reset(m.under(geom.Transform2D{1, 0, 0, -1, gx, gy}))
					c.shape.glyphSegs(segs)
					c.fill(col)
				}
			}
		}
	case OpImage:
		img, ok := dr.resolveOpImage(op)
		if !ok {
			return
		}
		r := rectF{X: float32(op.Rect.X), Y: float32(op.Rect.Y), W: float32(op.Rect.W), H: float32(op.Rect.H)}
		if op.Radii != [4]float32{} {
			c.pushClip(m, r, op.Radii)
			defer func() {
				if len(c.clips) > 1 {
					c.clips = c.clips[:len(c.clips)-1]
				}
			}()
		}
		src := geom.RectF{X: op.UV.X * float64(img.W), Y: op.UV.Y * float64(img.H), W: op.UV.W * float64(img.W), H: op.UV.H * float64(img.H)}
		_, _, _, a := colorChannels(op.Color)
		c.imageData(m, img, src, r, a)
	}
}

// pushClip clips what follows to r, its corners rounded by radii.
func (c *canvas) pushClip(m affine, r rectF, radii [4]float32) {
	in := c.clips[len(c.clips)-1]
	c.shape.reset(m)
	c.shape.roundRect(r, radii, false)
	out := clip{rect: c.shape.bounds().Intersect(in.rect), mask: in.mask}
	if radii != [4]float32{} && !out.rect.Empty() {
		out.mask = image.NewAlpha(out.rect)
		c.trace(out.rect)
		c.z.Draw(out.mask, out.rect, image.Opaque, image.Point{})
		if in.mask != nil {
			multiply(out.mask, in.mask)
		}
	}
	c.clips = append(c.clips, out)
}

// multiply scales mask by what of it by leaves.
func multiply(mask, by *image.Alpha) {
	r := mask.Rect
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			i := mask.PixOffset(x, y)
			mask.Pix[i] = uint8(int(mask.Pix[i]) * int(by.AlphaAt(x, y).A) / 255)
		}
	}
}

type pathKind uint8

const (
	pathMove pathKind = iota
	pathLine
	pathQuad
	pathCube
	pathClose
)

// trace sets the rasterizer to the shape, in the pixels r.
func (c *canvas) trace(r image.Rectangle) {
	c.z.Reset(r.Dx(), r.Dy())
	dx, dy := float32(r.Min.X), float32(r.Min.Y)
	for _, o := range c.shape.ops {
		p := o.pts
		switch o.op {
		case pathMove:
			c.z.MoveTo(p[0][0]-dx, p[0][1]-dy)
		case pathLine:
			c.z.LineTo(p[0][0]-dx, p[0][1]-dy)
		case pathQuad:
			c.z.QuadTo(p[0][0]-dx, p[0][1]-dy, p[1][0]-dx, p[1][1]-dy)
		case pathCube:
			c.z.CubeTo(p[0][0]-dx, p[0][1]-dy, p[1][0]-dx, p[1][1]-dy, p[2][0]-dx, p[2][1]-dy)
		case pathClose:
			c.z.ClosePath()
		}
	}
}

// fill fills the shape with col, within the clip.
func (c *canvas) fill(col ui.Color) {
	in := c.clips[len(c.clips)-1]
	r := c.shape.bounds().Intersect(in.rect)
	if r.Empty() {
		return
	}
	rc, gc, bc, ac := colorChannels(col)
	src := image.NewUniform(color.NRGBA{R: rc, G: gc, B: bc, A: ac})
	c.trace(r)
	if in.mask == nil {
		c.z.Draw(c.img, r, src, image.Point{})
		return
	}
	mask := image.NewAlpha(r)
	c.z.Draw(mask, r, image.Opaque, image.Point{})
	multiply(mask, in.mask)
	draw.DrawMask(c.img, r, src, image.Point{}, mask, r.Min, draw.Over)
}

// imageData draws a picture's pixels, smoothed to the size they show at.
func (c *canvas) imageData(m affine, img *ImageData, src geom.RectF, dst rectF, alpha uint8) {
	if img == nil || img.W <= 0 || img.H <= 0 || alpha == 0 {
		return
	}
	in := c.clips[len(c.clips)-1]
	if src.W <= 0 || src.H <= 0 {
		src = geom.RectF{W: float64(img.W), H: float64(img.H)}
	}
	c.shape.reset(m)
	c.shape.roundRect(dst, [4]float32{}, false)
	r := c.shape.bounds().Intersect(in.rect)
	if r.Empty() || src.W <= 0 || src.H <= 0 {
		return
	}
	stride := img.Stride
	if stride <= 0 {
		stride = 4 * img.W
	}
	pix := &image.RGBA{Pix: img.Pix, Stride: stride, Rect: image.Rect(0, 0, img.W, img.H)}
	part := image.Rect(int(src.X), int(src.Y), int(math.Ceil(src.X+src.W)), int(math.Ceil(src.Y+src.H))).Intersect(pix.Rect)
	if part.Empty() {
		return
	}
	sx, sy := dst.W/float32(src.W), dst.H/float32(src.H)
	to := m.under(geom.Transform2D{sx, 0, 0, sy, dst.X - float32(src.X)*sx, dst.Y - float32(src.Y)*sy})
	layer := image.NewRGBA(r)
	xdraw.CatmullRom.Transform(layer, f64.Aff3{float64(to.a), float64(to.c), float64(to.x), float64(to.b), float64(to.d), float64(to.y)},
		pix, part, xdraw.Src, nil)
	mask := image.NewAlpha(r)
	draw.Draw(mask, r, image.NewUniform(color.Alpha{A: alpha}), image.Point{}, draw.Src)
	if in.mask != nil {
		multiply(mask, in.mask)
	}
	draw.DrawMask(c.img, r, layer, r.Min, mask, r.Min, draw.Over)
}

// shape is an outline in the page's pixels.
type shape struct {
	m                      affine
	ops                    []shapeOp
	minX, minY, maxX, maxY float32
}

type shapeOp struct {
	op  pathKind
	pts [3][2]float32
}

func (s *shape) reset(m affine) {
	inf := float32(math.Inf(1))
	s.m, s.ops, s.minX, s.minY, s.maxX, s.maxY = m, s.ops[:0], inf, inf, -inf, -inf
}

// bounds are the pixels the shape touches.
func (s *shape) bounds() image.Rectangle {
	if s.minX > s.maxX {
		return image.Rectangle{}
	}
	const far = 1 << 20
	in := func(v float32) float64 { return float64(max(min(v, far), -far)) }
	return image.Rect(int(math.Floor(in(s.minX))), int(math.Floor(in(s.minY))), int(math.Ceil(in(s.maxX))), int(math.Ceil(in(s.maxY))))
}

func (s *shape) add(op pathKind, pts ...[2]float32) {
	o := shapeOp{op: op}
	for i, p := range pts {
		x, y := s.m.at(p[0], p[1])
		o.pts[i] = [2]float32{x, y}
		s.minX, s.minY, s.maxX, s.maxY = min(s.minX, x), min(s.minY, y), max(s.maxX, x), max(s.maxY, y)
	}
	s.ops = append(s.ops, o)
}

func (s *shape) svgPath(p svg.Path) {
	open := false
	for i := range p.Len() {
		cmd := p.At(i)
		if cmd.Op == svg.PathMove && open {
			s.add(pathClose)
		}
		switch cmd.Op {
		case svg.PathMove:
			s.add(pathMove, [2]float32{cmd.X0, cmd.Y0})
			open = true
		case svg.PathLine:
			s.add(pathLine, [2]float32{cmd.X0, cmd.Y0})
			open = true
		case svg.PathQuad:
			s.add(pathQuad, [2]float32{cmd.X0, cmd.Y0}, [2]float32{cmd.X1, cmd.Y1})
			open = true
		case svg.PathCubic:
			s.add(pathCube, [2]float32{cmd.X0, cmd.Y0}, [2]float32{cmd.X1, cmd.Y1}, [2]float32{cmd.X2, cmd.Y2})
			open = true
		case svg.PathClose:
			s.add(pathClose)
			open = false
		}
	}
	if open {
		s.add(pathClose)
	}
}

func (s *shape) glyphSegs(segs []text.PathSeg) {
	open := false
	for _, seg := range segs {
		if seg.Op == text.PathMove && open {
			s.add(pathClose)
		}
		switch seg.Op {
		case text.PathMove:
			s.add(pathMove, seg.Pts[0])
			open = true
		case text.PathLine:
			s.add(pathLine, seg.Pts[0])
			open = true
		case text.PathQuad:
			s.add(pathQuad, seg.Pts[0], seg.Pts[1])
			open = true
		case text.PathCubic:
			s.add(pathCube, seg.Pts[0], seg.Pts[1], seg.Pts[2])
			open = true
		case text.PathClose:
			s.add(pathClose)
			open = false
		}
	}
	if open {
		s.add(pathClose)
	}
}

// roundRect adds r, its corners rounded by radii, wound the other way
// round where it is a hole.
func (s *shape) roundRect(r rectF, radii [4]float32, hole bool) {
	for i := range radii {
		radii[i] = min(abs(radii[i]), r.W/2, r.H/2)
	}
	const k = 1 - 0.5523
	x0, y0, x1, y1 := r.X, r.Y, r.X+r.W, r.Y+r.H
	tl, tr, br, bl := radii[0], radii[1], radii[2], radii[3]
	corners := [4][4][2]float32{
		{{x0, y0 + tl}, {x0, y0 + tl*k}, {x0 + tl*k, y0}, {x0 + tl, y0}},
		{{x1 - tr, y0}, {x1 - tr*k, y0}, {x1, y0 + tr*k}, {x1, y0 + tr}},
		{{x1, y1 - br}, {x1, y1 - br*k}, {x1 - br*k, y1}, {x1 - br, y1}},
		{{x0 + bl, y1}, {x0 + bl*k, y1}, {x0, y1 - bl*k}, {x0, y1 - bl}},
	}
	for i := range 4 {
		c := corners[i]
		if hole {
			c = corners[3-i]
			c[0], c[1], c[2], c[3] = c[3], c[2], c[1], c[0]
		}
		op := pathLine
		if i == 0 {
			op = pathMove
		}
		s.add(op, c[0])
		if c[0] != c[3] {
			s.add(pathCube, c[1], c[2], c[3])
		}
	}
	s.add(pathClose)
}

// stroke adds cmds's line, width wide, its ends and joins round.
func (s *shape) stroke(p svg.Path, width float32) {
	half := width / 2
	disc := func(q [2]float32) {
		s.roundRect(rectF{X: q[0] - half, Y: q[1] - half, W: width, H: width}, [4]float32{half, half, half, half}, false)
	}
	var at, from [2]float32
	line := func(to [2]float32) {
		dx, dy := to[0]-at[0], to[1]-at[1]
		if n := float32(math.Hypot(float64(dx), float64(dy))); n > 1e-4 {
			nx, ny := -dy/n*half, dx/n*half
			s.add(pathMove, [2]float32{at[0] - nx, at[1] - ny})
			s.add(pathLine, [2]float32{to[0] - nx, to[1] - ny})
			s.add(pathLine, [2]float32{to[0] + nx, to[1] + ny})
			s.add(pathLine, [2]float32{at[0] + nx, at[1] + ny})
			s.add(pathClose)
		}
		disc(to)
		at = to
	}
	const pieces = 12
	for idx := range p.Len() {
		cmd := p.At(idx)
		a := at
		switch cmd.Op {
		case svg.PathMove:
			at = [2]float32{cmd.X0, cmd.Y0}
			from = at
			disc(at)
		case svg.PathLine:
			line([2]float32{cmd.X0, cmd.Y0})
		case svg.PathQuad:
			for i := 1; i <= pieces; i++ {
				t := float32(i) / pieces
				u := 1 - t
				line([2]float32{u*u*a[0] + 2*u*t*cmd.X0 + t*t*cmd.X1, u*u*a[1] + 2*u*t*cmd.Y0 + t*t*cmd.Y1})
			}
		case svg.PathCubic:
			for i := 1; i <= pieces; i++ {
				t := float32(i) / pieces
				u := 1 - t
				b0, b1, b2, b3 := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
				line([2]float32{b0*a[0] + b1*cmd.X0 + b2*cmd.X1 + b3*cmd.X2, b0*a[1] + b1*cmd.Y0 + b2*cmd.Y1 + b3*cmd.Y2})
			}
		case svg.PathClose:
			line(from)
		}
	}
}
