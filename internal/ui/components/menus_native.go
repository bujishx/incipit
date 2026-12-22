package components

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"sort"
	"sync"

	"ekesti.dev/etch"
	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/gfx/svg"
	sysmenu "ekesti.dev/etch/sys/menu"
	"ekesti.dev/etch/ui"
	"golang.org/x/image/vector"
)

const maxNativeMenuIcons = 256

type nativeIconKey struct {
	name   IconName
	hasInk bool
	ink    ui.Color
}

var (
	nativeMenuIconsMu sync.Mutex
	nativeMenuIcons   = map[nativeIconKey]*sysmenu.MenuIcon{}
	nativeMenuOrder   []nativeIconKey
)

var popupNativeMenu = func(c *ui.Ctx, m *sysmenu.Menu, x, y float64) bool {
	return c.PopupMenu(m, x, y)
}

func nativeMenuIcon(ic *MenuIcon) *sysmenu.MenuIcon {
	if ic == nil || ic.Name == "" {
		return nil
	}
	key := nativeIconKey{name: ic.Name, hasInk: ic.HasInk, ink: ic.Ink}
	nativeMenuIconsMu.Lock()
	if cached, ok := nativeMenuIcons[key]; ok {
		nativeMenuIconsMu.Unlock()
		return cached
	}
	nativeMenuIconsMu.Unlock()
	doc := ic.Name.SVG()
	if doc == nil {
		return nil
	}
	var tint ui.Color
	if ic.HasInk {
		tint = ic.Ink
	}
	sysIc, err := menuIconFromSVG(doc, tint, !ic.HasInk)
	if err != nil || sysIc == nil {
		return nil
	}
	nativeMenuIconsMu.Lock()
	defer nativeMenuIconsMu.Unlock()
	if cached, ok := nativeMenuIcons[key]; ok {
		return cached
	}
	for len(nativeMenuIcons) >= maxNativeMenuIcons && len(nativeMenuOrder) > 0 {
		oldest := nativeMenuOrder[0]
		nativeMenuOrder = nativeMenuOrder[1:]
		delete(nativeMenuIcons, oldest)
	}
	nativeMenuIcons[key] = sysIc
	nativeMenuOrder = append(nativeMenuOrder, key)
	return sysIc
}

func showNativeMenu(c *ui.Ctx, m *Menu, rev *ui.State[uint64], x, y float64) bool {
	if c == nil || m == nil {
		return false
	}
	return popupNativeMenu(c, m.sysMenu(rev), x, y)
}

type menuIconClip struct {
	rect image.Rectangle
	mask *image.Alpha
}

func menuIconFromSVG(doc *svg.Doc, tint ui.Color, template bool) (*sysmenu.MenuIcon, error) {
	data, err := menuIconPNG(doc, tint, template)
	if err != nil || len(data) == 0 {
		return nil, err
	}
	return sysmenu.NewMenuIcon(data, template)
}

func menuIconPNG(doc *svg.Doc, tint ui.Color, template bool) ([]byte, error) {
	if doc == nil {
		return nil, nil
	}
	const px = 32
	fullBounds := image.Rect(0, 0, px, px)
	premul := tint.Premul()
	opts := svg.DrawOptions{CurrentColor: premul, Fit: svg.FitContain, AlignX: 0.5, AlignY: 0.5, HasAlign: true}
	if template {
		black := [4]float32{0, 0, 0, 1}
		opts.CurrentColor, opts.OverrideColor, opts.HasOverride = black, black, true
	} else if premul[3] > 0 {
		opts.OverrideColor, opts.HasOverride = premul, true
	}
	dst := image.NewNRGBA(fullBounds)
	xf := geom.Identity()
	var xfStack []geom.Transform2D
	opAlpha := float32(1)
	var opStack []float32
	clipStack := []menuIconClip{{rect: fullBounds}}
	rast := vector.NewRasterizer(px, px)
	doc.Emit(geom.RectF{W: px, H: px}, opts, func(op *svg.Op) {
		switch op.Kind {
		case svg.OpPushTransform:
			xfStack = append(xfStack, xf)
			xf = xf.Mul(op.Transform)
		case svg.OpPopTransform:
			if n := len(xfStack); n > 0 {
				xf = xfStack[n-1]
				xfStack = xfStack[:n-1]
			}
		case svg.OpPushClip:
			parent := clipStack[len(clipStack)-1]
			clipStack = append(clipStack, pushMenuIconClip(parent, xf, op.Rect, op.Radii, rast, px))
		case svg.OpPopClip:
			if len(clipStack) > 1 {
				clipStack = clipStack[:len(clipStack)-1]
			}
		case svg.OpPushOpacity:
			opStack = append(opStack, opAlpha)
			opAlpha *= op.Opacity
		case svg.OpPopOpacity:
			if n := len(opStack); n > 0 {
				opAlpha = opStack[n-1]
				opStack = opStack[:n-1]
			}
		case svg.OpFillPath, svg.OpStrokePath:
			activeClip := clipStack[len(clipStack)-1]
			if activeClip.rect.Empty() {
				return
			}
			path := op.Path
			if op.Kind == svg.OpStrokePath {
				path = path.ExpandStroke(op.Stroke)
			}
			if path.Empty() {
				return
			}
			col := op.Paint.Color
			if op.Paint.Kind == svg.PaintLinearGradient || op.Paint.Kind == svg.PaintRadialGradient {
				if op.Paint.StopCount() > 0 {
					col = op.Paint.StopAt(0).Color
				}
			}
			a := max(0, min(1, col[3]*opAlpha))
			if a <= 1e-4 {
				return
			}
			inv := float32(1)
			if col[3] > 1e-4 {
				inv = 1 / col[3]
			}
			c := color.NRGBA{
				R: uint8(math.Round(float64(max(0, min(1, col[0]*inv))) * 255)),
				G: uint8(math.Round(float64(max(0, min(1, col[1]*inv))) * 255)),
				B: uint8(math.Round(float64(max(0, min(1, col[2]*inv))) * 255)),
				A: uint8(math.Round(float64(a) * 255)),
			}
			if op.Kind == svg.OpFillPath && op.FillRule == svg.FillEvenOdd {
				mask := rasterizeEvenOddMask(path, xf, activeClip.rect)
				if activeClip.mask != nil {
					multiplyAlphaMask(mask, activeClip.mask)
				}
				draw.DrawMask(dst, activeClip.rect, image.NewUniform(c), image.Point{}, mask, activeClip.rect.Min, draw.Over)
				return
			}
			rast.Reset(px, px)
			traceSVGPathToRasterizer(rast, path, xf)
			if activeClip.rect == fullBounds && activeClip.mask == nil {
				rast.DrawOp = draw.Over
				rast.Draw(dst, fullBounds, image.NewUniform(c), image.Point{})
				return
			}
			mask := image.NewAlpha(fullBounds)
			rast.DrawOp = draw.Src
			rast.Draw(mask, fullBounds, image.Opaque, image.Point{})
			if activeClip.mask != nil {
				multiplyAlphaMaskRect(mask, activeClip.mask, activeClip.rect)
			}
			draw.DrawMask(dst, activeClip.rect, image.NewUniform(c), image.Point{}, mask, activeClip.rect.Min, draw.Over)
		}
	})
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func traceSVGPathToRasterizer(rast *vector.Rasterizer, path svg.Path, xf geom.Transform2D) {
	for i := range path.Len() {
		cmd := path.At(i)
		switch cmd.Op {
		case svg.PathMove:
			x0, y0 := xf.Apply(cmd.X0, cmd.Y0)
			rast.MoveTo(x0, y0)
		case svg.PathLine:
			x0, y0 := xf.Apply(cmd.X0, cmd.Y0)
			rast.LineTo(x0, y0)
		case svg.PathQuad:
			x0, y0 := xf.Apply(cmd.X0, cmd.Y0)
			x1, y1 := xf.Apply(cmd.X1, cmd.Y1)
			rast.QuadTo(x0, y0, x1, y1)
		case svg.PathCubic:
			x0, y0 := xf.Apply(cmd.X0, cmd.Y0)
			x1, y1 := xf.Apply(cmd.X1, cmd.Y1)
			x2, y2 := xf.Apply(cmd.X2, cmd.Y2)
			rast.CubeTo(x0, y0, x1, y1, x2, y2)
		case svg.PathClose:
			rast.ClosePath()
		}
	}
}

func pushMenuIconClip(parent menuIconClip, xf geom.Transform2D, rect geom.RectF, radii [4]float32, rast *vector.Rasterizer, px int) menuIconClip {
	xs := [4]float32{float32(rect.X), float32(rect.X + rect.W), float32(rect.X), float32(rect.X + rect.W)}
	ys := [4]float32{float32(rect.Y), float32(rect.Y), float32(rect.Y + rect.H), float32(rect.Y + rect.H)}
	minX, minY := float32(math.Inf(1)), float32(math.Inf(1))
	maxX, maxY := float32(math.Inf(-1)), float32(math.Inf(-1))
	for i := range 4 {
		x, y := xf.Apply(xs[i], ys[i])
		minX, minY = min(minX, x), min(minY, y)
		maxX, maxY = max(maxX, x), max(maxY, y)
	}
	bounds := image.Rect(
		int(math.Floor(float64(minX))),
		int(math.Floor(float64(minY))),
		int(math.Ceil(float64(maxX))),
		int(math.Ceil(float64(maxY))),
	).Intersect(parent.rect)
	out := menuIconClip{rect: bounds, mask: parent.mask}
	if bounds.Empty() {
		return out
	}
	// If rounded or non-axis-aligned, rasterize the clip path into a coverage mask.
	nonAxisAligned := xf[1] != 0 || xf[2] != 0
	if radii != ([4]float32{}) || nonAxisAligned {
		var pb svg.PathBuilder
		x0, y0 := float32(rect.X), float32(rect.Y)
		w, h := float32(rect.W), float32(rect.H)
		if radii == ([4]float32{}) {
			pb.MoveTo(x0, y0)
			pb.LineTo(x0+w, y0)
			pb.LineTo(x0+w, y0+h)
			pb.LineTo(x0, y0+h)
			pb.Close()
		} else {
			tl := min(max(radii[0], 0), w/2, h/2)
			tr := min(max(radii[1], 0), w/2, h/2)
			br := min(max(radii[2], 0), w/2, h/2)
			bl := min(max(radii[3], 0), w/2, h/2)
			const k = 0.5523
			x1, y1 := x0+w, y0+h
			pb.MoveTo(x0+tl, y0)
			pb.LineTo(x1-tr, y0)
			if tr > 0 {
				pb.CubicTo(x1-tr+tr*k, y0, x1, y0+tr-tr*k, x1, y0+tr)
			}
			pb.LineTo(x1, y1-br)
			if br > 0 {
				pb.CubicTo(x1, y1-br+br*k, x1-br+br*k, y1, x1-br, y1)
			}
			pb.LineTo(x0+bl, y1)
			if bl > 0 {
				pb.CubicTo(x0+bl-bl*k, y1, x0, y1-bl+bl*k, x0, y1-bl)
			}
			pb.LineTo(x0, y0+tl)
			if tl > 0 {
				pb.CubicTo(x0, y0+tl-tl*k, x0+tl-tl*k, y0, x0+tl, y0)
			}
			pb.Close()
		}
		rast.Reset(px, px)
		traceSVGPathToRasterizer(rast, pb.Build(), xf)
		full := image.NewAlpha(image.Rect(0, 0, px, px))
		rast.DrawOp = draw.Src
		rast.Draw(full, full.Bounds(), image.Opaque, image.Point{})
		mask := image.NewAlpha(bounds)
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				mask.SetAlpha(x, y, full.AlphaAt(x, y))
			}
		}
		if parent.mask != nil {
			multiplyAlphaMask(mask, parent.mask)
		}
		out.mask = mask
	}
	return out
}

func rasterizeEvenOddMask(path svg.Path, xf geom.Transform2D, bounds image.Rectangle) *image.Alpha {
	type edge struct{ x0, y0, x1, y1 float32 }
	var edges []edge
	addEdge := func(x0, y0, x1, y1 float32) {
		if y0 == y1 {
			return
		}
		edges = append(edges, edge{x0: x0, y0: y0, x1: x1, y1: y1})
	}
	const steps = 16
	var sx, sy, cx, cy float32
	for i := range path.Len() {
		cmd := path.At(i)
		switch cmd.Op {
		case svg.PathMove:
			x0, y0 := xf.Apply(cmd.X0, cmd.Y0)
			sx, sy, cx, cy = x0, y0, x0, y0
		case svg.PathLine:
			x0, y0 := xf.Apply(cmd.X0, cmd.Y0)
			addEdge(cx, cy, x0, y0)
			cx, cy = x0, y0
		case svg.PathQuad:
			x0, y0 := xf.Apply(cmd.X0, cmd.Y0)
			x1, y1 := xf.Apply(cmd.X1, cmd.Y1)
			px0, py0 := cx, cy
			for s := 1; s <= steps; s++ {
				t := float32(s) / steps
				u := 1 - t
				nx := u*u*cx + 2*u*t*x0 + t*t*x1
				ny := u*u*cy + 2*u*t*y0 + t*t*y1
				addEdge(px0, py0, nx, ny)
				px0, py0 = nx, ny
			}
			cx, cy = x1, y1
		case svg.PathCubic:
			x0, y0 := xf.Apply(cmd.X0, cmd.Y0)
			x1, y1 := xf.Apply(cmd.X1, cmd.Y1)
			x2, y2 := xf.Apply(cmd.X2, cmd.Y2)
			px0, py0 := cx, cy
			for s := 1; s <= steps; s++ {
				t := float32(s) / steps
				u := 1 - t
				u2, t2 := u*u, t*t
				nx := u2*u*cx + 3*u2*t*x0 + 3*u*t2*x1 + t2*t*x2
				ny := u2*u*cy + 3*u2*t*y0 + 3*u*t2*y1 + t2*t*y2
				addEdge(px0, py0, nx, ny)
				px0, py0 = nx, ny
			}
			cx, cy = x2, y2
		case svg.PathClose:
			addEdge(cx, cy, sx, sy)
			cx, cy = sx, sy
		}
	}
	mask := image.NewAlpha(bounds)
	if len(edges) == 0 {
		return mask
	}
	const sub = 4
	xs := make([]float32, 0, 16)
	rowCov := make([]int, bounds.Dx())
	for py := bounds.Min.Y; py < bounds.Max.Y; py++ {
		clear(rowCov)
		for sy := 0; sy < sub; sy++ {
			y := float32(py) + (float32(sy)+0.5)/sub
			xs = xs[:0]
			for _, e := range edges {
				if (e.y0 <= y && e.y1 > y) || (e.y1 <= y && e.y0 > y) {
					t := (y - e.y0) / (e.y1 - e.y0)
					xs = append(xs, e.x0+t*(e.x1-e.x0))
				}
			}
			if len(xs) < 2 {
				continue
			}
			sort.Slice(xs, func(i, j int) bool { return xs[i] < xs[j] })
			for k := 0; k+1 < len(xs); k += 2 {
				xStart, xEnd := xs[k], xs[k+1]
				p0 := max(bounds.Min.X, int(math.Floor(float64(xStart))))
				p1 := min(bounds.Max.X-1, int(math.Floor(float64(xEnd))))
				for px := p0; px <= p1; px++ {
					for sx := 0; sx < sub; sx++ {
						x := float32(px) + (float32(sx)+0.5)/sub
						if x >= xStart && x < xEnd {
							rowCov[px-bounds.Min.X]++
						}
					}
				}
			}
		}
		for i, cov := range rowCov {
			if cov > 0 {
				mask.SetAlpha(bounds.Min.X+i, py, color.Alpha{A: uint8(cov * 255 / (sub * sub))})
			}
		}
	}
	return mask
}

func multiplyAlphaMask(dst, by *image.Alpha) {
	multiplyAlphaMaskRect(dst, by, dst.Rect)
}

func multiplyAlphaMaskRect(dst, by *image.Alpha, r image.Rectangle) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			i := dst.PixOffset(x, y)
			dst.Pix[i] = uint8(int(dst.Pix[i]) * int(by.AlphaAt(x, y).A) / 255)
		}
	}
}

func colorHexCSS(c ui.Color) string {
	cr, cg, cb, ca := c.RGBA()
	if ca <= 1e-6 {
		return "#00000000"
	}
	r := uint8(math.Round(float64(max(0, min(1, cr))) * 255))
	g := uint8(math.Round(float64(max(0, min(1, cg))) * 255))
	b := uint8(math.Round(float64(max(0, min(1, cb))) * 255))
	au := uint8(math.Round(float64(max(0, min(1, ca))) * 255))
	if au == 255 {
		return fmt.Sprintf("#%02x%02x%02x", r, g, b)
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", r, g, b, au)
}

func (m *Menu) sysItems(rev *ui.State[uint64]) []*sysmenu.MenuItem {
	if m == nil {
		return nil
	}
	out := make([]*sysmenu.MenuItem, 0, len(m.items))
	for _, e := range m.items {
		if e.isSep {
			out = append(out, sysmenu.Separator())
			continue
		}
		var click func(*sysmenu.MenuItem, *etch.Window)
		if e.onSelect != nil {
			fn := e.onSelect
			click = func(*sysmenu.MenuItem, *etch.Window) {
				fn()
				if rev != nil {
					rev.Update(func(v uint64) uint64 { return v + 1 })
				}
			}
		}
		it := &sysmenu.MenuItem{
			ID:          e.id,
			Label:       e.label,
			Accelerator: e.nativeAccel,
			Disabled:    e.disabled,
			Checked:     e.checked,
			Icon:        nativeMenuIcon(e.icon),
			Click:       click,
		}
		if e.hasSwatch {
			it.Swatch = colorHexCSS(e.swatch)
		}
		switch {
		case e.palette && e.submenu != nil:
			it.Type = sysmenu.MenuItemSubmenu
			it.Palette = true
			it.Submenu = e.submenu.sysItems(rev)
		case e.submenu != nil:
			it.Type = sysmenu.MenuItemSubmenu
			it.Submenu = e.submenu.sysItems(rev)
		case e.radio:
			it.Type = sysmenu.MenuItemRadio
		case e.checked:
			it.Type = sysmenu.MenuItemCheckbox
		}
		out = append(out, it)
	}
	return out
}

func (m *Menu) sysMenu(rev *ui.State[uint64]) *sysmenu.Menu {
	return sysmenu.NewMenu(m.sysItems(rev))
}
