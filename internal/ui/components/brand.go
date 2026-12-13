package components

import (
	"encoding/xml"
	"fmt"
	"math"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/caelyreth/incipit/assets"
	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/gfx/gpu"
	"github.com/ekesti/etch/gfx/svg"
	"github.com/ekesti/etch/ui"
)

// brandShape is one filled path of the mark: its data and its fill rule.
type brandShape struct {
	data    string
	evenOdd bool
}

var brandArtwork = sync.OnceValues(func() (brandArt, error) { return parseBrand(assets.Profile) })

type brandArt struct {
	w, h   float32
	shapes []brandShape
}

// BrandAspect is the mark's width over its height.
func BrandAspect() float32 {
	art, err := brandArtwork()
	if err != nil || art.h == 0 {
		return 1
	}
	return art.w / art.h
}

const brandStep = 64

const brandStampMSL = `
static inline float brand_hash(float2 p) {
    p = fract(p * float2(123.34f, 456.21f));
    p += dot(p, p + 45.32f);
    return fract(p.x * p.y);
}

static inline float brand_noise(float2 p) {
    float2 i = floor(p);
    float2 f = fract(p);
    float2 u = f * f * (3.0f - 2.0f * f);
    return mix(
        mix(brand_hash(i), brand_hash(i + float2(1.0f, 0.0f)), u.x),
        mix(brand_hash(i + float2(0.0f, 1.0f)), brand_hash(i + float2(1.0f, 1.0f)), u.x),
        u.y
    );
}

float4 etch_main(
    EtchFrag in,
    texture2d<float> tex0,
    texture2d<float> tex1,
    texture2d<float> tex2,
    texture2d<float> tex3,
    sampler samp
) {
    float2 uv = in.uv;
    float cover = tex0.sample(samp, uv).a;
    float drawn = in.u0.x;
    float reached = 1.0f;
    if (drawn < 1.0f) {
        float fibre = 0.65f * brand_noise(uv * 6.0f) + 0.35f * brand_noise(uv * 17.0f + 3.1f);
        float front = drawn * 1.6f - 0.3f - (0.55f * uv.x + 0.45f * (1.0f - uv.y) + (fibre - 0.5f) * 0.4f);
        reached = smoothstep(0.0f, 0.07f, front);
    }
    return in.color * (cover * reached);
}
`

func brandFract(x float32) float32 { return x - float32(math.Floor(float64(x))) }

func brandHash2(x, y float32) float32 {
	px := brandFract(x * 123.34)
	py := brandFract(y * 456.21)
	dot := px*(px+45.32) + py*(py+45.32)
	px += dot
	py += dot
	return brandFract(px * py)
}

func brandNoise2(x, y float32) float32 {
	ix := float32(math.Floor(float64(x)))
	iy := float32(math.Floor(float64(y)))
	fx, fy := x-ix, y-iy
	ux := fx * fx * (3 - 2*fx)
	uy := fy * fy * (3 - 2*fy)
	a := brandHash2(ix, iy)
	b := brandHash2(ix+1, iy)
	c := brandHash2(ix, iy+1)
	d := brandHash2(ix+1, iy+1)
	return a + (b-a)*ux + (c-a+(a-b-c+d)*ux)*uy
}

func brandSmoothstep(edge0, edge1, x float32) float32 {
	t := max(0, min((x-edge0)/(edge1-edge0), 1))
	return t * t * (3 - 2*t)
}

func brandStampSoftwareFrag(in gpu.CustomFragInput) [4]float32 {
	u, v := in.UV[0], in.UV[1]
	cover := in.SampleTex0(u, v)[3]
	drawn := in.U0[0]
	reached := float32(1)
	if drawn < 1 {
		fibre := 0.65*brandNoise2(u*6, v*6) + 0.35*brandNoise2(u*17+3.1, v*17+3.1)
		front := drawn*1.6 - 0.3 - (0.55*u + 0.45*(1-v) + (fibre-0.5)*0.4)
		reached = brandSmoothstep(0, 0.07, front)
	}
	m := cover * reached
	return [4]float32{in.Color[0] * m, in.Color[1] * m, in.Color[2] * m, in.Color[3] * m}
}

// brandShaderSupported reports whether the current OS GPU backend can execute
// BrandMark's custom MSL shader (or software reference). Linux Vulkan requires
// precompiled SPIR-V and Windows D3D12 requires HLSL/DXIL, so non-darwin hosts
// take the vector Paint fallback rather than registering an MSL-only material
// that would render invisibly on GPU.
var brandShaderSupported = func() bool {
	return runtime.GOOS == "darwin"
}

type brandResources struct {
	c     *ui.Ctx
	mat   gpu.MaterialHandle
	matOK bool
	texW  int
	tex   gpu.TextureHandle
	texOK bool
}

func (r *brandResources) ensure(c *ui.Ctx, art brandArt, stepW int) (gpu.MaterialHandle, gpu.TextureHandle, bool) {
	if r == nil || c == nil || stepW <= 0 || art.w <= 0 || !brandShaderSupported() {
		return gpu.MaterialHandle{}, gpu.TextureHandle{}, false
	}
	r.c = c
	if !r.matOK {
		mat, err := c.RegisterMaterial(gpu.MaterialDesc{
			Name:            "incipit-brand-stamp",
			ExpectsTextures: 1,
			BlendMode:       gpu.MaterialBlendPremul,
			MSLSource:       brandStampMSL,
			SoftwareFrag:    brandStampSoftwareFrag,
		})
		if err != nil {
			return gpu.MaterialHandle{}, gpu.TextureHandle{}, false
		}
		r.mat, r.matOK = mat, true
	}
	if !r.texOK || r.texW != stepW {
		hPx := max(1, int(math.Ceil(float64(art.h*float32(stepW)/art.w))))
		pix := rasterizeBrandMask(art, stepW, hPx)
		tex, err := c.RegisterTexture(gpu.ExternalTextureDesc{
			Kind:      gpu.ExternalHandleSoftwareBuffer,
			Width:     stepW,
			Height:    hPx,
			Format:    gpu.TexFormatRGBA8Premul,
			CPUPixels: pix,
			CPUStride: stepW * 4,
		})
		if err != nil {
			return gpu.MaterialHandle{}, gpu.TextureHandle{}, false
		}
		if r.texOK {
			c.DeleteTexture(r.tex)
		}
		r.tex, r.texW, r.texOK = tex, stepW, true
	}
	return r.mat, r.tex, true
}

func (r *brandResources) Dispose() {
	if r == nil || r.c == nil {
		return
	}
	if r.texOK {
		r.c.DeleteTexture(r.tex)
		r.tex, r.texW, r.texOK = gpu.TextureHandle{}, 0, false
	}
	if r.matOK {
		r.c.DeleteMaterial(r.mat)
		r.mat, r.matOK = gpu.MaterialHandle{}, false
	}
	r.c = nil
}

// BrandMark is Incipit's ink-soak brand stamp, backed by a custom Metal +
// Software shader on darwin (and crisp vector Paint fallback elsewhere) over
// a stepped alpha coverage mask of assets.Profile.
type BrandMark struct{}

// View renders the mark at width x height in ink, drawn [0..1] using ui.Shader
// when supported or the vector Paint fallback otherwise.
func (b *BrandMark) View(c *ui.Ctx, width, height float32, ink ui.Color, drawn float32) ui.Handle {
	res := ui.Use(c, func() *brandResources { return &brandResources{c: c} })
	art, err := brandArtwork()
	if err != nil || art.w <= 0 || width <= 0 || height <= 0 || drawn <= 0 {
		return ui.Box(c).Size(ui.Px(max(0, width)), ui.Px(max(0, height)))
	}
	s := min(width/art.w, height/art.h)
	drawW, drawH := art.w*s, art.h*s
	scale := float32(1)
	if c != nil && c.Scale() > 0 {
		scale = c.Scale()
	}
	stepW := brandStep * max(1, int(math.Ceil(float64(drawW*scale)/brandStep)))
	if mat, tex, ok := res.ensure(c, art, stepW); ok {
		return ui.Box(c).Size(ui.Px(width), ui.Px(height)).Align(ui.AlignCenter, ui.AlignCenter).Body(func() {
			ui.Shader(c, mat, ui.ShaderOpts{
				Width:    drawW,
				Height:   drawH,
				Tint:     ink,
				Uniforms: [3][4]float32{{min(drawn, 1), 0, 0, 0}},
				Tex0:     tex,
				Alt:      "Incipit",
			})
		})
	}
	// Fallback when rendered outside an active shader runtime or on non-MSL backends.
	return ui.Box(c).Size(ui.Px(width), ui.Px(height)).Draw(func(cv *ui.Canvas, box geom.RectF) {
		b.Paint(cv, box, ink, drawn)
	})
}

// Paint draws the mark directly into box on cv (fallback vector path for Draw callbacks).
func (b *BrandMark) Paint(cv *ui.Canvas, box geom.RectF, ink ui.Color, drawn float32) {
	art, err := brandArtwork()
	if err != nil || cv == nil || art.w == 0 || box.W <= 0 || box.H <= 0 || drawn <= 0 {
		return
	}
	s := float32(min(float32(box.W)/art.w, float32(box.H)/art.h))
	ox := float32(box.X) + (float32(box.W)-art.w*s)/2
	oy := float32(box.Y) + (float32(box.H)-art.h*s)/2
	col := ink.ScaleAlpha(Smoothstep(min(drawn, 1)))
	cv.PushTranslate(ox, oy)
	defer cv.PopTransform()
	for _, shape := range art.shapes {
		var pb svg.PathBuilder
		if walkPathData(shape.data, s, svgPathSink{&pb}) != nil {
			continue
		}
		rule := svg.FillNonZero
		if shape.evenOdd {
			rule = svg.FillEvenOdd
		}
		cv.FillPath(svg.WrapPath(pb.Commands()), rule, col)
	}
}

type brandEdge struct {
	x0, y0, x1, y1 float32
	dir            int
}

// rasterizeBrandMask rasterizes art into a w x h premultiplied white RGBA8 mask
// with 4x4 subpixel supersampling so the ink-soak Shader has crisp edges.
func rasterizeBrandMask(art brandArt, w, h int) []byte {
	k := float32(w) / art.w
	pix := make([]byte, w*h*4)
	type shapePolys struct {
		edges   []brandEdge
		evenOdd bool
	}
	var all []shapePolys
	for _, s := range art.shapes {
		var pb svg.PathBuilder
		if walkPathData(s.data, k, svgPathSink{&pb}) != nil {
			continue
		}
		edges := flattenBrandEdges(pb.Commands())
		if len(edges) > 0 {
			all = append(all, shapePolys{edges: edges, evenOdd: s.evenOdd})
		}
	}

	const sub = 4
	xs := make([]float32, 0, 16)
	type hit struct {
		x   float32
		dir int
	}
	hits := make([]hit, 0, 16)
	for py := 0; py < h; py++ {
		for px := 0; px < w; px++ {
			covered := 0
			for sy := 0; sy < sub; sy++ {
				y := float32(py) + (float32(sy)+0.5)/sub
				for sx := 0; sx < sub; sx++ {
					x := float32(px) + (float32(sx)+0.5)/sub
					inside := false
					for si := range all {
						sp := &all[si]
						hits = hits[:0]
						for ei := range sp.edges {
							e := sp.edges[ei]
							if (e.y0 <= y && e.y1 > y) || (e.y1 <= y && e.y0 > y) {
								t := (y - e.y0) / (e.y1 - e.y0)
								ix := e.x0 + t*(e.x1-e.x0)
								hits = append(hits, hit{x: ix, dir: e.dir})
							}
						}
						if len(hits) == 0 {
							continue
						}
						if sp.evenOdd {
							xs = xs[:0]
							count := 0
							for _, ht := range hits {
								if ht.x > x {
									count++
								}
							}
							if count%2 == 1 {
								inside = true
								break
							}
						} else {
							sort.Slice(hits, func(i, j int) bool { return hits[i].x < hits[j].x })
							wind := 0
							for _, ht := range hits {
								if ht.x <= x {
									wind += ht.dir
								} else {
									break
								}
							}
							if wind != 0 {
								inside = true
								break
							}
						}
					}
					if inside {
						covered++
					}
				}
			}
			if covered > 0 {
				a := uint8(covered * 255 / (sub * sub))
				off := (py*w + px) * 4
				pix[off+0], pix[off+1], pix[off+2], pix[off+3] = a, a, a, a
			}
		}
	}
	return pix
}

func flattenBrandEdges(cmds []svg.PathCmd) []brandEdge {
	var edges []brandEdge
	var sx, sy, cx, cy float32
	addEdge := func(x0, y0, x1, y1 float32) {
		if y0 == y1 {
			return
		}
		dir := 1
		if y1 < y0 {
			dir = -1
		}
		edges = append(edges, brandEdge{x0: x0, y0: y0, x1: x1, y1: y1, dir: dir})
	}
	const steps = 16
	for _, c := range cmds {
		switch c.Op {
		case svg.PathMove:
			sx, sy = c.X0, c.Y0
			cx, cy = c.X0, c.Y0
		case svg.PathLine:
			addEdge(cx, cy, c.X0, c.Y0)
			cx, cy = c.X0, c.Y0
		case svg.PathQuad:
			px, py := cx, cy
			for i := 1; i <= steps; i++ {
				t := float32(i) / steps
				u := 1 - t
				nx := u*u*cx + 2*u*t*c.X0 + t*t*c.X1
				ny := u*u*cy + 2*u*t*c.Y0 + t*t*c.Y1
				addEdge(px, py, nx, ny)
				px, py = nx, ny
			}
			cx, cy = c.X1, c.Y1
		case svg.PathCubic:
			px, py := cx, cy
			for i := 1; i <= steps; i++ {
				t := float32(i) / steps
				u := 1 - t
				u2, t2 := u*u, t*t
				nx := u2*u*cx + 3*u2*t*c.X0 + 3*u*t2*c.X1 + t2*t*c.X2
				ny := u2*u*cy + 3*u2*t*c.Y0 + 3*u*t2*c.Y1 + t2*t*c.Y2
				addEdge(px, py, nx, ny)
				px, py = nx, ny
			}
			cx, cy = c.X2, c.Y2
		case svg.PathClose:
			addEdge(cx, cy, sx, sy)
			cx, cy = sx, sy
		}
	}
	return edges
}

// parseBrand reads the mark's SVG: its view box and its paths, which use
// absolute moves, lines and cubic curves alone.
func parseBrand(data []byte) (brandArt, error) {
	var doc struct {
		Width  string `xml:"width,attr"`
		Height string `xml:"height,attr"`
		Paths  []struct {
			D        string `xml:"d,attr"`
			FillRule string `xml:"fill-rule,attr"`
		} `xml:"path"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		return brandArt{}, err
	}
	w, err1 := strconv.ParseFloat(doc.Width, 32)
	h, err2 := strconv.ParseFloat(doc.Height, 32)
	if err1 != nil || err2 != nil {
		return brandArt{}, fmt.Errorf("brand: size %q×%q", doc.Width, doc.Height)
	}
	art := brandArt{w: float32(w), h: float32(h)}
	for _, el := range doc.Paths {
		if _, err := ParsePathData(el.D); err != nil {
			return brandArt{}, err
		}
		art.shapes = append(art.shapes, brandShape{data: el.D, evenOdd: el.FillRule == "evenodd"})
	}
	return art, nil
}

// ParsePathData reads an SVG path's data into compiled svg PathCmd steps.
func ParsePathData(d string) ([]svg.PathCmd, error) {
	var pb svg.PathBuilder
	err := walkPathData(d, 1, svgPathSink{&pb})
	return pb.Commands(), err
}

type pathSink interface {
	MoveTo(x, y float32)
	LineTo(x, y float32)
	CubeTo(c1x, c1y, c2x, c2y, x, y float32)
	Close()
}

type svgPathSink struct{ p *svg.PathBuilder }

func (u svgPathSink) MoveTo(x, y float32)             { u.p.MoveTo(x, y) }
func (u svgPathSink) LineTo(x, y float32)             { u.p.LineTo(x, y) }
func (u svgPathSink) CubeTo(a, b, c, d, x, y float32) { u.p.CubicTo(a, b, c, d, x, y) }
func (u svgPathSink) Close()                          { u.p.Close() }

func walkPathData(d string, k float32, path pathSink) error {
	nums, cmd := []float32{}, byte(0)
	var cx, cy, sx, sy float32
	flush := func() error {
		need := map[byte]int{'M': 2, 'L': 2, 'H': 1, 'V': 1, 'C': 6, 'Z': 0}
		upper := cmd &^ 0x20
		n, ok := need[upper]
		if !ok {
			return fmt.Errorf("path: command %q", cmd)
		}
		if n == 0 {
			path.Close()
			cx, cy = sx, sy
			return nil
		}
		if len(nums) == 0 || len(nums)%n != 0 {
			return fmt.Errorf("path: %d numbers for %q", len(nums), cmd)
		}
		rel := cmd != upper
		for i := 0; i < len(nums); i += n {
			v := nums[i : i+n]
			ox, oy := float32(0), float32(0)
			if rel {
				ox, oy = cx, cy
			}
			switch upper {
			case 'M':
				cx, cy = v[0]+ox, v[1]+oy
				if i == 0 {
					path.MoveTo(cx, cy)
					sx, sy = cx, cy
				} else {
					path.LineTo(cx, cy)
				}
			case 'L':
				cx, cy = v[0]+ox, v[1]+oy
				path.LineTo(cx, cy)
			case 'H':
				cx = v[0] + ox
				path.LineTo(cx, cy)
			case 'V':
				cy = v[0] + oy
				path.LineTo(cx, cy)
			case 'C':
				path.CubeTo(v[0]+ox, v[1]+oy, v[2]+ox, v[3]+oy, v[4]+ox, v[5]+oy)
				cx, cy = v[4]+ox, v[5]+oy
			}
		}
		return nil
	}
	i := 0
	for i < len(d) {
		ch := d[i]
		switch {
		case ch == ' ' || ch == ',' || ch == '\n' || ch == '\t' || ch == '\r':
			i++
		case pathCommand(ch):
			if cmd != 0 {
				if err := flush(); err != nil {
					return err
				}
			}
			cmd, nums = ch, nums[:0]
			i++
		default:
			j := i + 1
			for j < len(d) && (d[j] >= '0' && d[j] <= '9' || d[j] == '.' || d[j] == 'e' || d[j] == 'E' ||
				(d[j] == '-' && (d[j-1] == 'e' || d[j-1] == 'E'))) {
				if d[j] == '.' && strings.IndexByte(d[i:j], '.') >= 0 {
					break
				}
				j++
			}
			v, err := strconv.ParseFloat(d[i:j], 32)
			if err != nil {
				return fmt.Errorf("path: number %q", d[i:j])
			}
			nums = append(nums, float32(v)*k)
			i = j
		}
	}
	if cmd != 0 {
		return flush()
	}
	return nil
}

func pathCommand(ch byte) bool {
	switch ch &^ 0x20 {
	case 'M', 'L', 'H', 'V', 'C', 'Z':
		return true
	}
	return false
}
