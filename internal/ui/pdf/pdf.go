// Package pdf writes what a view painted (Recorder) as a PDF: its
// fills, paths and pictures as vectors and images, its text as glyphs that
// keep what they spell, so a reader selects, searches and copies it. It is its
// own writer, not the window's renderer: the renderer rasterizes glyphs and
// paths into an atlas, and a printed page needs them as curves.
//
// The drawing is one long column; Write cuts it into pages between lines,
// never through a line of text or a picture that fits on a page.
//
// Glyphs are drawn from their outlines as Type 3 fonts, one per font and
// size, up to 255 glyphs each: the outline is the glyph as the page shows
// it, at the weight and style the text system chose, variable fonts' too,
// with no font file to embed or subset. Each font maps its glyphs to the
// text they spell (ToUnicode).
package pdf

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/gfx/gpu"
	"github.com/ekesti/etch/gfx/svg"
	"github.com/ekesti/etch/gfx/text"
	"github.com/ekesti/etch/ui"
)

// ImageData holds CPU-side premultiplied RGBA8 pixels for embedding into a PDF.
type ImageData struct {
	ID     uint64
	W, H   int
	Stride int
	Pix    []byte
}

// Drawing is a vector recording paired with its canvas extent and optional
// image resolver.
type Drawing struct {
	Width, Height float32
	Recorder      *Recorder
	TextSystem    *text.System
	LookupImage   func(gpu.ImageHandle) (*ImageData, bool)
}

func (dr *Drawing) resolveImage(h gpu.ImageHandle) (*ImageData, bool) {
	if dr == nil || !h.Valid() {
		return nil, false
	}
	if dr.LookupImage != nil {
		if img, ok := dr.LookupImage(h); ok && img != nil && img.W > 0 && img.H > 0 {
			return img, true
		}
	}
	return nil, false
}

func (dr *Drawing) resolveOpImage(op RecordOp) (*ImageData, bool) {
	if op.ImageData != nil && op.ImageData.W > 0 && op.ImageData.H > 0 {
		return op.ImageData, true
	}
	return dr.resolveImage(op.Image)
}

// Page is the paper and its margins, in points.
type Page struct {
	Width, Height, Margin float32
}

// A4 is the paper of most of the world, with margins of 2.5 cm: a line of
// body text is then some forty Han characters or seventy Latin letters.
var A4 = Page{Width: 595.28, Height: 841.89, Margin: 70.87}

// Letter is the paper of North America, with margins of an inch.
var Letter = Page{Width: 612, Height: 792, Margin: 72}

// Text is the room between the margins.
func (p Page) Text() (width, height float32) {
	return p.Width - 2*p.Margin, p.Height - 2*p.Margin
}

// PaperFor is the paper of the region of locale, a BCP 47 tag: Letter in
// the Americas that use it and the Philippines, A4 everywhere else.
func PaperFor(locale string) Page {
	region := ""
	for _, part := range strings.Split(strings.ReplaceAll(locale, "_", "-"), "-")[1:] {
		if len(part) == 2 {
			region = strings.ToUpper(part)
			break
		}
	}
	switch region {
	case "US", "CA", "MX", "PH", "CL", "CO", "VE", "GT", "PR":
		return Letter
	}
	return A4
}

// Options are what a document is laid out with.
type Options struct {
	Page  Page
	Title string
	// Ground is the color the pages are, to their edges; zero or white
	// leaves them the paper's.
	Ground ui.Color
	// Made is when the document is made; zero says nothing of it.
	Made time.Time
	// Flow is what the pages are cut by, nil to cut between what is drawn.
	Flow *Flow
	// Foot, when set, draws the feet of pages pages, one under another at
	// the same height, as wide as the drawing: each stands in its page's
	// bottom margin. It may give nil, for none.
	Foot func(pages int) *Drawing
}

// Layout is a drawing laid out on pages.
type Layout struct {
	drawing, foot *Drawing
	options       Options
	// pictures are the glyphs drawn as pictures, having no outline.
	pictures      map[glyphKey]glyphPicture
	nextPictureID uint64
	// outlines caches glyph paths for reuse between Write and Image.
	outlinesMu sync.RWMutex
	outlines   map[glyphKey][]text.PathSeg
	outlineFn  func(*text.Font, uint32) []text.PathSeg
	// scale is a DIP of the drawing in points.
	scale float32
	cuts  []cut
}

// Lay lays d out on pages o.Page, its width fitted between the margins.
func Lay(d *Drawing, o Options) (*Layout, error) {
	return layWithOutline(d, o, text.GlyphPath)
}

func layWithOutline(d *Drawing, o Options, outlineFn func(*text.Font, uint32) []text.PathSeg) (*Layout, error) {
	if o.Page.Width <= 0 {
		o.Page = A4
	}
	if d == nil || d.Recorder == nil || d.Width <= 0 {
		return nil, fmt.Errorf("pdf: nothing drawn")
	}
	if outlineFn == nil {
		outlineFn = text.GlyphPath
	}
	width, height := o.Page.Text()
	l := &Layout{
		drawing:   d,
		options:   o,
		scale:     width / d.Width,
		outlines:  map[glyphKey][]text.PathSeg{},
		outlineFn: outlineFn,
	}
	if tall := height / l.scale; o.Flow != nil {
		l.cuts = o.Flow.cuts(tall)
	} else {
		l.cuts = cutsOf(d, tall)
	}
	if o.Foot != nil {
		l.foot = o.Foot(len(l.cuts))
	}
	out1, miss1 := l.picture(d)
	out2, miss2 := l.picture(l.foot)
	if out1+out2 == 0 && miss1+miss2 > 0 {
		return nil, fmt.Errorf("pdf: text glyph outlining unavailable (%d visible non-color glyph(s) produced zero vector outlines)", miss1+miss2)
	}
	return l, nil
}

// Pages is how many pages the layout takes.
func (l *Layout) Pages() int { return len(l.cuts) }

// Paper is what the pages are on.
func (l *Layout) Paper() Page { return l.options.Page }

// part is a stretch of a drawing as a page shows it: the stretch, and
// where on the paper its top left stands, in points from the paper's.
type part struct {
	drawing *Drawing
	span
	x, y, scale float32
}

// parts are what page i shows.
func (l *Layout) parts(i int) []part {
	paper := l.options.Page
	var out []part
	for _, s := range l.cuts[i].slices() {
		out = append(out, part{l.drawing, s.span, paper.Margin, paper.Margin + s.at*l.scale, l.scale})
	}
	if f := l.foot; f != nil && f.Width > 0 && f.Recorder != nil {
		h := f.Height / float32(len(l.cuts))
		scale := (paper.Width - 2*paper.Margin) / f.Width
		out = append(out, part{f, span{h * float32(i), h * float32(i+1)}, paper.Margin,
			paper.Height - paper.Margin/2 - h*scale/2, scale})
	}
	return out
}

// shown are the ops of p's drawing that draw in its stretch.
func (p part) shown() []RecordOp {
	if p.drawing == nil || p.drawing.Recorder == nil {
		return nil
	}
	var out []RecordOp
	for _, op := range p.drawing.Recorder.Ops() {
		if op.State.Clip.HasClip {
			cr := op.State.Clip.Rect
			if cr.W <= 0 || cr.H <= 0 || float32(cr.Y) >= p.bottom || float32(cr.Y+cr.H) <= p.top {
				continue
			}
		}
		if b, ok := bounds(op); ok && b.Y < p.bottom && b.Y+b.H > p.top {
			out = append(out, op)
		}
	}
	return out
}

// outline returns a glyph's vector path, caching lookups safely for concurrent Image callers.
func (l *Layout) outline(f *text.Font, id uint32) []text.PathSeg {
	if f == nil {
		return nil
	}
	k := glyphKey{f, id}
	l.outlinesMu.RLock()
	segs, ok := l.outlines[k]
	l.outlinesMu.RUnlock()
	if ok {
		return segs
	}
	l.outlinesMu.Lock()
	defer l.outlinesMu.Unlock()
	if segs, ok := l.outlines[k]; ok {
		return segs
	}
	fn := l.outlineFn
	if fn == nil {
		fn = text.GlyphPath
	}
	segs = fn(f, id)
	if l.outlines == nil {
		l.outlines = map[glyphKey][]text.PathSeg{}
	}
	l.outlines[k] = segs
	return segs
}

// Write writes d as a PDF laid out with o, and says how many pages it took.
func Write(w io.Writer, d *Drawing, o Options) (pages int, err error) {
	l, err := Lay(d, o)
	if err != nil {
		return 0, err
	}
	return l.Pages(), l.Write(w)
}

// Write writes the pages as a PDF.
func (l *Layout) Write(w io.Writer) error {
	doc := newDocument(l)
	for i := range l.cuts {
		doc.page(l.parts(i))
	}
	doc.outline()
	return doc.write(w)
}

// span is a stretch of the drawing's height, in DIPs.
type span struct{ top, bottom float32 }

func (s span) tall() float32 { return s.bottom - s.top }

type rectF struct {
	X, Y, W, H float32
}

// bounds is where an item draws in the drawing, in DIPs.
func bounds(op RecordOp) (rectF, bool) {
	var r rectF
	switch op.Kind {
	case OpFillRect, OpBorder, OpImage:
		r = rectF{X: float32(op.Rect.X), Y: float32(op.Rect.Y), W: float32(op.Rect.W), H: float32(op.Rect.H)}
	case OpFillPath, OpStrokePath:
		if op.Path.Empty() {
			return r, false
		}
		gb := op.Path.Bounds()
		pad := op.StrokeWidth
		r = rectF{
			X: float32(gb.X) - pad,
			Y: float32(gb.Y) - pad,
			W: float32(gb.W) + 2*pad,
			H: float32(gb.H) + 2*pad,
		}
	case OpText:
		if op.TextLayout == nil || len(op.TextLayout.Lines) == 0 {
			return r, false
		}
		top, bottom := float32(math.Inf(1)), float32(math.Inf(-1))
		left, right := float32(math.Inf(1)), float32(math.Inf(-1))
		anyGlyph := false
		for li := range op.TextLayout.Lines {
			line := &op.TextLayout.Lines[li]
			for gi := range line.Glyphs {
				g := line.Glyphs[gi]
				if g.Object {
					continue
				}
				anyGlyph = true
				size := g.Size
				if size <= 0 {
					size = op.TextLayout.Params.Style.FontSize()
				}
				gx := op.TextPos[0] + g.X
				gy := op.TextPos[1] + line.GlyphY(g)
				// The ink of a line: an em's ascenders and descenders.
				top, bottom = min(top, gy-size*0.8), max(bottom, gy+size*0.22)
				left, right = min(left, gx), max(right, gx+max(g.Advance, size*0.5))
			}
		}
		if !anyGlyph {
			r = rectF{
				X: op.TextPos[0], Y: op.TextPos[1],
				W: op.TextLayout.Width, H: op.TextLayout.Height,
			}
		} else {
			r = rectF{X: left, Y: top, W: right - left, H: bottom - top}
		}
	default:
		return r, false
	}
	if t := op.State.Transform; t != geom.Identity() {
		xs := [4]float32{r.X, r.X + r.W, r.X, r.X + r.W}
		ys := [4]float32{r.Y, r.Y, r.Y + r.H, r.Y + r.H}
		minX, minY, maxX, maxY := float32(math.Inf(1)), float32(math.Inf(1)), float32(math.Inf(-1)), float32(math.Inf(-1))
		for i := range 4 {
			x := t[0]*xs[i] + t[2]*ys[i] + t[4]
			y := t[1]*xs[i] + t[3]*ys[i] + t[5]
			minX, minY, maxX, maxY = min(minX, x), min(minY, y), max(maxX, x), max(maxY, y)
		}
		r = rectF{X: minX, Y: minY, W: maxX - minX, H: maxY - minY}
	}
	return r, true
}

// document is a PDF being made: its objects, numbered from 1, and what
// its pages share.
type document struct {
	objects   [][]byte
	pages     []int
	layout    *Layout
	bookmarks int
	fonts     map[*text.Font]*fontSet
	order     []*fontSet
	images    map[uint64]int
	alphas    map[uint8]string
}

func newDocument(l *Layout) *document {
	d := &document{
		layout: l,
		fonts:  map[*text.Font]*fontSet{},
		images: map[uint64]int{},
		alphas: map[uint8]string{},
	}
	d.reserve() // 1: the catalog
	d.reserve() // 2: the page tree
	d.reserve() // 3: the opacities, every page's ExtGState
	return d
}

func (d *document) reserve() int {
	d.objects = append(d.objects, nil)
	return len(d.objects)
}

func (d *document) set(n int, body string) { d.objects[n-1] = []byte(body) }

func (d *document) add(body string) int {
	n := d.reserve()
	d.set(n, body)
	return n
}

// stream adds a compressed stream with the dictionary entries dict.
func (d *document) stream(dict string, data []byte) int {
	var z bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&z, zlib.BestCompression)
	zw.Write(data)
	zw.Close()
	return d.rawStream(dict+" /Filter /FlateDecode", z.Bytes())
}

func (d *document) rawStream(dict string, data []byte) int {
	var b bytes.Buffer
	fmt.Fprintf(&b, "<< %s /Length %d >>\nstream\n", dict, len(data))
	b.Write(data)
	b.WriteString("\nendstream")
	n := d.reserve()
	d.objects[n-1] = b.Bytes()
	return n
}

type subGlyphKey struct {
	id  uint32
	txt string
}

// fontSet is a font's glyphs, split into Type 3 fonts of 255 each.
type fontSet struct {
	font  *text.Font
	codes map[subGlyphKey]glyphCode
	subs  []*subFont
}

type subFont struct {
	name   string
	obj    int
	glyphs []uint32 // by code - 1
	texts  []string
	widths []float32
}

type glyphCode struct {
	sub  int
	code byte
}

func (d *document) glyph(font *text.Font, id uint32, advance float32, txt string) (string, byte) {
	fs := d.fonts[font]
	if fs == nil {
		fs = &fontSet{font: font, codes: map[subGlyphKey]glyphCode{}}
		d.fonts[font] = fs
		d.order = append(d.order, fs)
	}
	key := subGlyphKey{id: id, txt: txt}
	gc, ok := fs.codes[key]
	if !ok {
		if len(fs.subs) == 0 || len(fs.subs[len(fs.subs)-1].glyphs) == 255 {
			fs.subs = append(fs.subs, &subFont{name: fmt.Sprintf("T%d", d.fontCount()+1), obj: d.reserve()})
		}
		sub := fs.subs[len(fs.subs)-1]
		sub.glyphs = append(sub.glyphs, id)
		sub.texts = append(sub.texts, txt)
		sub.widths = append(sub.widths, advance)
		gc = glyphCode{sub: len(fs.subs) - 1, code: byte(len(sub.glyphs))}
		fs.codes[key] = gc
	}
	return fs.subs[gc.sub].name, gc.code
}

func (d *document) fontCount() int {
	n := 0
	for _, fs := range d.order {
		n += len(fs.subs)
	}
	return n
}

// alpha is the graphics state of an opacity, by its name.
func (d *document) alpha(a uint8) string {
	if name, ok := d.alphas[a]; ok {
		return name
	}
	name := fmt.Sprintf("A%d", len(d.alphas)+1)
	d.alphas[a] = name
	return name
}

// content is a page's drawing as PDF operators.
type content struct {
	b       strings.Builder
	fill    [3]uint8
	hasFill bool
	alpha   uint8
	stack   []gstate
	images  map[string]int
}

type gstate struct {
	fill    [3]uint8
	hasFill bool
	alpha   uint8
}

func (c *content) f(format string, args ...any) { fmt.Fprintf(&c.b, format, args...) }

func (c *content) save() {
	c.stack = append(c.stack, gstate{c.fill, c.hasFill, c.alpha})
	c.b.WriteString("q\n")
}

func (c *content) restore() {
	if len(c.stack) == 0 {
		return
	}
	s := c.stack[len(c.stack)-1]
	c.stack = c.stack[:len(c.stack)-1]
	c.fill, c.hasFill, c.alpha = s.fill, s.hasFill, s.alpha
	c.b.WriteString("Q\n")
}

func colorAlpha(col ui.Color) float32 {
	_, _, _, a := col.RGBA()
	return a
}

func colorChannels(col ui.Color) (r, g, b, a uint8) {
	clamp := func(v float32) uint8 {
		if v <= 0 {
			return 0
		}
		if v >= 1 {
			return 255
		}
		return uint8(v*255 + 0.5)
	}
	ur, ug, ub, ua := col.RGBA()
	return clamp(ur), clamp(ug), clamp(ub), clamp(ua)
}

// color sets the fill and stroke color and the opacity of what follows.
func (c *content) color(d *document, col ui.Color) {
	rc, gc, bc, ac := colorChannels(col)
	rgb := [3]uint8{rc, gc, bc}
	if !c.hasFill || c.fill != rgb {
		r, g, b := float32(rc)/255, float32(gc)/255, float32(bc)/255
		c.f("%s %s %s rg %s %s %s RG\n", num(r), num(g), num(b), num(r), num(g), num(b))
		c.fill, c.hasFill = rgb, true
	}
	if c.alpha != ac {
		c.f("/%s gs\n", d.alpha(ac))
		c.alpha = ac
	}
}

func num(v float32) string { return decimal(v, 3) }

// fine is a scale, which a long drawing's heights are multiplied by: what
// num rounds off one would show far down it.
func fine(v float32) string { return decimal(v, 8) }

func decimal(v float32, places int) string {
	s := fmt.Sprintf("%.*f", places, v)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "-0" || s == "" {
		return "0"
	}
	return s
}

func isWhite(col ui.Color) bool {
	r, g, b, a := colorChannels(col)
	return r == 255 && g == 255 && b == 255 && a == 255
}

// page adds the page showing parts.
func (d *document) page(parts []part) {
	paper := d.layout.options.Page
	c := &content{alpha: 255, images: map[string]int{}}
	fonts := map[string]bool{}
	if ground := d.layout.options.Ground; colorAlpha(ground) > 0 && !isWhite(ground) {
		c.save()
		c.color(d, ground)
		c.f("0 0 %s %s re f\n", num(paper.Width), num(paper.Height))
		c.restore()
	}
	for _, p := range parts {
		c.save()
		// Points from the paper's bottom left, y up, to DIPs from the
		// drawing's top left, y down.
		c.f("%s 0 0 %s %s %s cm\n", fine(p.scale), fine(-p.scale), num(p.x), num(paper.Height-p.y+p.scale*p.top))
		c.f("0 %s %s %s re W n\n", num(p.top), num(p.drawing.Width), num(p.bottom-p.top))
		depth := len(c.stack)
		for _, op := range p.shown() {
			hasClip := op.State.Clip.HasClip
			hasXform := op.State.Transform != geom.Identity()
			if hasClip || hasXform {
				c.save()
				if hasClip {
					cr := op.State.Clip.Rect
					roundRect(c, rectF{X: float32(cr.X), Y: float32(cr.Y), W: float32(cr.W), H: float32(cr.H)}, op.State.Clip.Radii)
					c.b.WriteString("W n\n")
				}
				if hasXform {
					c.transform(op.State.Transform)
				}
			}
			switch op.Kind {
			case OpFillRect:
				d.drawFill(c, op)
			case OpBorder:
				d.drawBorder(c, op)
			case OpFillPath, OpStrokePath:
				d.drawPath(c, op)
			case OpImage:
				imgScale := p.scale
				if hasXform {
					t := op.State.Transform
					imgScale *= float32(math.Hypot(float64(t[0]), float64(t[1])))
				}
				d.drawImage(c, p.drawing, op, imgScale)
			case OpText:
				d.drawText(c, op, p.scale, fonts)
			}
			if hasClip || hasXform {
				c.restore()
			}
		}
		for len(c.stack) >= depth {
			c.restore()
		}
	}
	contents := d.stream("", []byte(c.b.String()))
	var res strings.Builder
	res.WriteString("<< /ProcSet [/PDF /Text /ImageC /ImageB]")
	if len(fonts) > 0 {
		res.WriteString(" /Font <<")
		for _, name := range sortedKeys(fonts) {
			fmt.Fprintf(&res, " /%s %s", name, ref(d.fontObj(name)))
		}
		res.WriteString(" >>")
	}
	if len(c.images) > 0 {
		res.WriteString(" /XObject <<")
		for _, name := range sortedKeys(c.images) {
			fmt.Fprintf(&res, " /%s %s", name, ref(c.images[name]))
		}
		res.WriteString(" >>")
	}
	res.WriteString(" /ExtGState 3 0 R")
	res.WriteString(" >>")
	n := d.add(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %s %s] /Contents %s /Resources %s >>",
		num(paper.Width), num(paper.Height), ref(contents), res.String()))
	d.pages = append(d.pages, n)
}

func (d *document) fontObj(name string) int {
	for _, fs := range d.order {
		for _, sub := range fs.subs {
			if sub.name == name {
				return sub.obj
			}
		}
	}
	return 0
}

func ref(n int) string { return fmt.Sprintf("%d 0 R", n) }

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func (c *content) transform(t geom.Transform2D) {
	if t != geom.Identity() {
		c.f("%s %s %s %s %s %s cm\n", fine(t[0]), fine(t[1]), fine(t[2]), fine(t[3]), num(t[4]), num(t[5]))
	}
}

func roundRect(c *content, r rectF, radii [4]float32) {
	for i := range radii {
		radii[i] = min(abs(radii[i]), r.W/2, r.H/2)
	}
	if radii == [4]float32{} {
		c.f("%s %s %s %s re\n", num(r.X), num(r.Y), num(r.W), num(r.H))
		return
	}
	const k = 0.5523
	x0, y0, x1, y1 := r.X, r.Y, r.X+r.W, r.Y+r.H
	tl, tr, br, bl := radii[0], radii[1], radii[2], radii[3]
	c.f("%s %s m\n", num(x0+tl), num(y0))
	c.f("%s %s l\n", num(x1-tr), num(y0))
	c.f("%s %s %s %s %s %s c\n", num(x1-tr+tr*k), num(y0), num(x1), num(y0+tr-tr*k), num(x1), num(y0+tr))
	c.f("%s %s l\n", num(x1), num(y1-br))
	c.f("%s %s %s %s %s %s c\n", num(x1), num(y1-br+br*k), num(x1-br+br*k), num(y1), num(x1-br), num(y1))
	c.f("%s %s l\n", num(x0+bl), num(y1))
	c.f("%s %s %s %s %s %s c\n", num(x0+bl-bl*k), num(y1), num(x0), num(y1-bl+bl*k), num(x0), num(y1-bl))
	c.f("%s %s l\n", num(x0), num(y0+tl))
	c.f("%s %s %s %s %s %s c h\n", num(x0), num(y0+tl-tl*k), num(x0+tl-tl*k), num(y0), num(x0+tl), num(y0))
}

func abs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func (d *document) drawFill(c *content, op RecordOp) {
	if colorAlpha(op.Color) <= 0 {
		return
	}
	c.color(d, op.Color)
	r := rectF{X: float32(op.Rect.X), Y: float32(op.Rect.Y), W: float32(op.Rect.W), H: float32(op.Rect.H)}
	roundRect(c, r, op.Radii)
	c.b.WriteString("f\n")
}

func (d *document) drawBorder(c *content, op RecordOp) {
	if colorAlpha(op.Color) <= 0 || op.BorderWidth <= 0 {
		return
	}
	c.color(d, op.Color)
	r := rectF{X: float32(op.Rect.X), Y: float32(op.Rect.Y), W: float32(op.Rect.W), H: float32(op.Rect.H)}
	roundRect(c, r, op.Radii)
	w := op.BorderWidth
	inner := rectF{X: r.X + w, Y: r.Y + w, W: r.W - 2*w, H: r.H - 2*w}
	var radii [4]float32
	for i := range radii {
		radii[i] = max(abs(op.Radii[i])-w, 0)
	}
	if inner.W > 0 && inner.H > 0 {
		roundRect(c, inner, radii)
	}
	c.b.WriteString("f*\n")
}

func writePathCmds(c *content, p svg.Path) {
	var at, from [2]float32
	for i := range p.Len() {
		cmd := p.At(i)
		switch cmd.Op {
		case svg.PathMove:
			c.f("%s %s m\n", num(cmd.X0), num(cmd.Y0))
			from = [2]float32{cmd.X0, cmd.Y0}
			at = from
		case svg.PathLine:
			c.f("%s %s l\n", num(cmd.X0), num(cmd.Y0))
			at = [2]float32{cmd.X0, cmd.Y0}
		case svg.PathQuad:
			qx, qy, ex, ey := cmd.X0, cmd.Y0, cmd.X1, cmd.Y1
			c1x := at[0] + 2*(qx-at[0])/3
			c1y := at[1] + 2*(qy-at[1])/3
			c2x := ex + 2*(qx-ex)/3
			c2y := ey + 2*(qy-ey)/3
			c.f("%s %s %s %s %s %s c\n", num(c1x), num(c1y), num(c2x), num(c2y), num(ex), num(ey))
			at = [2]float32{ex, ey}
		case svg.PathCubic:
			c.f("%s %s %s %s %s %s c\n", num(cmd.X0), num(cmd.Y0), num(cmd.X1), num(cmd.Y1), num(cmd.X2), num(cmd.Y2))
			at = [2]float32{cmd.X2, cmd.Y2}
		case svg.PathClose:
			c.b.WriteString("h\n")
			at = from
		}
	}
}

func writeGlyphSegs(c *content, segs []text.PathSeg) {
	var at, from [2]float32
	for _, s := range segs {
		switch s.Op {
		case text.PathMove:
			c.f("%s %s m\n", num(s.Pts[0][0]), num(s.Pts[0][1]))
			from = s.Pts[0]
			at = from
		case text.PathLine:
			c.f("%s %s l\n", num(s.Pts[0][0]), num(s.Pts[0][1]))
			at = s.Pts[0]
		case text.PathQuad:
			q, e := s.Pts[0], s.Pts[1]
			c1 := [2]float32{at[0] + 2*(q[0]-at[0])/3, at[1] + 2*(q[1]-at[1])/3}
			c2 := [2]float32{e[0] + 2*(q[0]-e[0])/3, e[1] + 2*(q[1]-e[1])/3}
			c.f("%s %s %s %s %s %s c\n", num(c1[0]), num(c1[1]), num(c2[0]), num(c2[1]), num(e[0]), num(e[1]))
			at = e
		case text.PathCubic:
			c.f("%s %s %s %s %s %s c\n", num(s.Pts[0][0]), num(s.Pts[0][1]), num(s.Pts[1][0]), num(s.Pts[1][1]), num(s.Pts[2][0]), num(s.Pts[2][1]))
			at = s.Pts[2]
		case text.PathClose:
			c.b.WriteString("h\n")
			at = from
		}
	}
}

func (d *document) drawPath(c *content, op RecordOp) {
	if colorAlpha(op.Color) <= 0 || op.Path.Empty() {
		return
	}
	c.color(d, op.Color)
	writePathCmds(c, op.Path)
	switch {
	case op.Kind == OpStrokePath && op.StrokeWidth > 0:
		c.f("%s w 1 J 1 j S\n", num(op.StrokeWidth))
	case op.FillRule == svg.FillEvenOdd:
		c.b.WriteString("f*\n")
	default:
		c.b.WriteString("f\n")
	}
}

func glyphLetterSpacing(lay *text.Layout, cl int) float32 {
	tr := lay.Params.Style.LetterSpacing
	if cl >= 0 {
		for _, sp := range lay.Params.Spans {
			if cl < sp.End {
				if sp.LetterSpacing != 0 || sp.SpacingSet {
					tr = sp.LetterSpacing
				}
				break
			}
		}
	}
	return tr
}

func (d *document) drawText(c *content, op RecordOp, scale float32, fonts map[string]bool) {
	lay := op.TextLayout
	if lay == nil || len(lay.Lines) == 0 {
		return
	}
	type placedPic struct {
		pic   glyphPicture
		gx    float32
		gy    float32
		alpha uint8
	}
	var pics []placedPic
	c.b.WriteString("BT\n")
	current := ""
	var seenClusters map[int]bool
	for li := range lay.Lines {
		line := &lay.Lines[li]
		clear(seenClusters)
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
			txt := ""
			if cl >= 0 && g.Runes > 0 && !seenClusters[cl] {
				if seenClusters == nil {
					seenClusters = make(map[int]bool, len(line.Glyphs))
				}
				seenClusters[cl] = true
				txt = glyphText(lay, line, g)
			}
			adv := g.Advance
			if tr := glyphLetterSpacing(lay, cl); tr != 0 && adv > tr {
				adv -= tr
			}
			name, code := d.glyph(g.Font, g.ID, adv, txt)
			if name != current {
				// At its size, its glyphs drawn at it (setFont): a reader tells a
				// space from a kern by it.
				c.f("/%s %s Tf\n", name, num(emOf(g.Font)))
				current = name
				fonts[name] = true
			}
			c.color(d, col)
			gx := op.TextPos[0] + g.X
			gy := op.TextPos[1] + line.GlyphY(g)
			// The text space upright, y up as text is, its origin on the
			// glyph's baseline.
			c.f("1 0 0 -1 %s %s Tm <%02x> Tj\n", num(gx), num(gy), code)
			if pic, ok := d.layout.pictures[glyphKey{g.Font, g.ID}]; ok {
				_, _, _, a := colorChannels(col)
				pics = append(pics, placedPic{pic: pic, gx: gx, gy: gy, alpha: a})
			}
		}
	}
	c.b.WriteString("ET\n")
	// A glyph that is a picture is drawn over its place in the text, where
	// the blank one it is there spells it.
	for _, pp := range pics {
		d.drawImageData(c, pp.pic.data, geom.RectF{}, pp.pic.rectAt(pp.gx, pp.gy), pp.alpha, scale)
	}
}

// drawImage draws a picture, its pixels kept no finer than print needs:
// 300 dots an inch at the size it stands.
func (d *document) drawImage(c *content, dr *Drawing, op RecordOp, scale float32) {
	img, ok := dr.resolveOpImage(op)
	if !ok {
		return
	}
	src := geom.RectF{X: op.UV.X * float64(img.W), Y: op.UV.Y * float64(img.H), W: op.UV.W * float64(img.W), H: op.UV.H * float64(img.H)}
	r := rectF{X: float32(op.Rect.X), Y: float32(op.Rect.Y), W: float32(op.Rect.W), H: float32(op.Rect.H)}
	_, _, _, ac := colorChannels(op.Color)
	if op.Radii != [4]float32{} {
		c.save()
		roundRect(c, r, op.Radii)
		c.b.WriteString("W n\n")
		d.drawImageData(c, img, src, r, ac, scale)
		c.restore()
		return
	}
	d.drawImageData(c, img, src, r, ac, scale)
}

func (d *document) drawImageData(c *content, img *ImageData, src geom.RectF, r rectF, ac uint8, scale float32) {
	if img == nil || img.W <= 0 || img.H <= 0 || ac == 0 {
		return
	}
	if src.W <= 0 || src.H <= 0 {
		src = geom.RectF{W: float64(img.W), H: float64(img.H)}
	}
	n, ok := d.images[img.ID]
	if !ok {
		n = d.addImage(img, max(r.W, r.H)*scale*300/72)
		d.images[img.ID] = n
	}
	name := fmt.Sprintf("I%d", n)
	c.images[name] = n
	c.save()
	if ac < 255 {
		c.f("/%s gs\n", d.alpha(ac))
	}
	// The image's unit square onto r, its first row on top; Src as the
	// part of it r shows.
	c.f("%s %s %s %s re W n\n", num(r.X), num(r.Y), num(r.W), num(r.H))
	sx, sy := r.W/float32(src.W), r.H/float32(src.H)
	fw, fh := float32(img.W)*sx, float32(img.H)*sy
	c.f("%s 0 0 %s %s %s cm /%s Do\n", num(fw), num(-fh), num(r.X-float32(src.X)*sx), num(r.Y-float32(src.Y)*sy+fh), name)
	c.restore()
}

func (d *document) addImage(img *ImageData, side float32) int {
	w, h, stride, pix := img.W, img.H, img.Stride, img.Pix
	if stride <= 0 {
		stride = w * 4
	}
	if long := max(w, h); side > 0 && float32(long) > side*1.25 {
		w, h, pix = shrink(img, stride, side/float32(long))
		stride = w * 4
	}
	rgb := make([]byte, 0, w*h*3)
	alpha := make([]byte, 0, w*h)
	opaque := true
	for y := 0; y < h; y++ {
		row := pix[y*stride:]
		for x := 0; x < w; x++ {
			r, g, b, a := row[4*x], row[4*x+1], row[4*x+2], row[4*x+3]
			if a < 255 {
				opaque = false
				if a > 0 {
					r, g, b = byte(int(r)*255/int(a)), byte(int(g)*255/int(a)), byte(int(b)*255/int(a))
				}
			}
			rgb = append(rgb, r, g, b)
			alpha = append(alpha, a)
		}
	}
	dict := fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8", w, h)
	if opaque {
		// A photograph as a JPEG, at a quality print does not tell apart.
		rgba := &image.NRGBA{Pix: make([]byte, 4*w*h), Stride: 4 * w, Rect: image.Rect(0, 0, w, h)}
		for i := 0; i < w*h; i++ {
			copy(rgba.Pix[4*i:], rgb[3*i:3*i+3])
			rgba.Pix[4*i+3] = 255
		}
		var j bytes.Buffer
		if err := jpeg.Encode(&j, rgba, &jpeg.Options{Quality: 90}); err == nil {
			return d.rawStream(dict+" /Filter /DCTDecode", j.Bytes())
		}
	}
	if !opaque {
		mask := d.stream(fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8", w, h), alpha)
		dict += " /SMask " + ref(mask)
	}
	return d.stream(dict, rgb)
}

// shrink scales premultiplied pixels down by f, averaging the pixels
// each new one covers.
func shrink(img *ImageData, stride int, f float32) (int, int, []byte) {
	w, h := max(int(float32(img.W)*f), 1), max(int(float32(img.H)*f), 1)
	out := make([]byte, 4*w*h)
	for y := range h {
		y0, y1 := y*img.H/h, max((y+1)*img.H/h, y*img.H/h+1)
		for x := range w {
			x0, x1 := x*img.W/w, max((x+1)*img.W/w, x*img.W/w+1)
			var sum [4]int
			for sy := y0; sy < y1; sy++ {
				row := img.Pix[sy*stride:]
				for sx := x0; sx < x1; sx++ {
					for k := range 4 {
						sum[k] += int(row[4*sx+k])
					}
				}
			}
			n := (y1 - y0) * (x1 - x0)
			for k := range 4 {
				out[4*(y*w+x)+k] = byte(sum[k] / n)
			}
		}
	}
	return w, h, out
}

// write writes the document: its fonts and opacities, then every object
// and the table that finds them.
func (d *document) write(w io.Writer) error {
	outlined, missing := 0, 0
	for _, fs := range d.order {
		for _, sub := range fs.subs {
			o, m := d.setFont(fs.font, sub)
			outlined += o
			missing += m
		}
	}
	if outlined == 0 && missing > 0 {
		return fmt.Errorf("pdf: text glyph outlining unavailable (%d visible non-color glyph(s) produced zero vector outlines)", missing)
	}
	var alphas strings.Builder
	alphas.WriteString("<<")
	for _, a := range sortedAlphas(d.alphas) {
		fmt.Fprintf(&alphas, " /%s << /Type /ExtGState /ca %s /CA %s >>", d.alphas[a], num(float32(a)/255), num(float32(a)/255))
	}
	alphas.WriteString(" >>")
	d.set(3, alphas.String())
	kids := make([]string, len(d.pages))
	for i, p := range d.pages {
		kids[i] = ref(p)
	}
	catalog := "<< /Type /Catalog /Pages 2 0 R"
	if d.bookmarks != 0 {
		catalog += " /Outlines " + ref(d.bookmarks)
	}
	if d.layout.options.Title != "" {
		// A reader's window is named by the title, not the file.
		catalog += " /ViewerPreferences << /DisplayDocTitle true >>"
	}
	d.set(1, catalog+" >>")
	d.set(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(d.pages)))
	info := d.add(fmt.Sprintf("<< /Title %s /Creator (Incipit) /Producer (Incipit)%s >>", textString(d.layout.options.Title), dates(d.layout.options.Made)))

	var out bytes.Buffer
	out.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	offsets := make([]int, len(d.objects))
	for i, body := range d.objects {
		offsets[i] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n", i+1)
		out.Write(body)
		out.WriteString("\nendobj\n")
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(d.objects)+1)
	for _, o := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R /Info %s >>\nstartxref\n%d\n%%%%EOF\n", len(d.objects)+1, ref(info), xref)
	_, err := w.Write(out.Bytes())
	return err
}

func sortedAlphas(m map[uint8]string) []uint8 {
	keys := make([]uint8, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// setFont writes the Type 3 font of sub's glyphs, drawn from their
// outlines, and the text each spells. It reports how many glyphs had vector
// outlines and how many visible non-color glyphs had neither an outline nor a
// rasterized color picture.
func (d *document) setFont(font *text.Font, sub *subFont) (outlined, missing int) {
	var procs strings.Builder
	var diffs strings.Builder
	minX, minY, maxX, maxY := float32(0), float32(0), float32(0), float32(0)
	for i, id := range sub.glyphs {
		c := &content{}
		segs := d.layout.outline(font, id)
		gx0, gy0, gx1, gy1 := float32(0), float32(0), float32(0), float32(0)
		if len(segs) > 0 {
			outlined++
			first := true
			for _, seg := range segs {
				var count int
				switch seg.Op {
				case text.PathMove, text.PathLine:
					count = 1
				case text.PathQuad:
					count = 2
				case text.PathCubic:
					count = 3
				}
				for k := 0; k < count; k++ {
					pt := seg.Pts[k]
					if first {
						gx0, gy0, gx1, gy1, first = pt[0], pt[1], pt[0], pt[1], false
					}
					gx0, gy0, gx1, gy1 = min(gx0, pt[0]), min(gy0, pt[1]), max(gx1, pt[0]), max(gy1, pt[1])
				}
			}
		} else if _, hasPic := d.layout.pictures[glyphKey{font, id}]; !hasPic && !font.Color() && isVisibleGlyphText(sub.texts[i]) {
			missing++
		}
		c.f("%s 0 %s %s %s %s d1\n", num(sub.widths[i]), num(gx0), num(gy0), num(gx1), num(gy1))
		if len(segs) > 0 {
			writeGlyphSegs(c, segs)
			c.b.WriteString("f\n")
		}
		n := d.stream("", []byte(c.b.String()))
		fmt.Fprintf(&procs, " /g%d %s", i+1, ref(n))
		fmt.Fprintf(&diffs, " /g%d", i+1)
		minX, minY, maxX, maxY = min(minX, gx0), min(minY, gy0), max(maxX, gx1), max(maxY, gy1)
	}
	ws := make([]string, len(sub.widths))
	for i, w := range sub.widths {
		ws[i] = num(w)
	}
	widths := strings.Join(ws, " ")
	cmap := d.stream("", []byte(toUnicode(sub)))
	d.set(sub.obj, fmt.Sprintf("<< /Type /Font /Subtype /Type3 /FontBBox [%s %s %s %s] /FontMatrix [%s 0 0 %s 0 0] /CharProcs <<%s >> /Encoding << /Type /Encoding /Differences [1%s] >> /FirstChar 1 /LastChar %d /Widths [%s] /ToUnicode %s /Resources << >> >>",
		num(minX), num(minY), num(maxX), num(maxY), fine(1/emOf(font)), fine(1/emOf(font)), procs.String(), diffs.String(), len(sub.glyphs), widths, ref(cmap)))
	return outlined, missing
}

// emOf is a font's size as the PDF sets it, in DIPs.
func emOf(f *text.Font) float32 {
	if f == nil || f.Size <= 1 {
		return 1
	}
	return f.Size
}

// toUnicode is the CMap mapping each of sub's codes to the text its glyph
// spells; a glyph that spells nothing of its own, as the second of a
// cluster, maps to nothing.
func toUnicode(sub *subFont) string {
	var b strings.Builder
	b.WriteString("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n/CMapName /Incipit-UCS def\n/CMapType 2 def\n1 begincodespacerange\n<01> <ff>\nendcodespacerange\n")
	var lines []string
	for i, t := range sub.texts {
		if t == "" {
			continue
		}
		var hex strings.Builder
		for _, u := range utf16Of(t) {
			fmt.Fprintf(&hex, "%04X", u)
		}
		lines = append(lines, fmt.Sprintf("<%02X> <%s>", i+1, hex.String()))
	}
	for len(lines) > 0 {
		n := min(len(lines), 100)
		fmt.Fprintf(&b, "%d beginbfchar\n%s\nendbfchar\n", n, strings.Join(lines[:n], "\n"))
		lines = lines[n:]
	}
	b.WriteString("endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend\n")
	return b.String()
}

func utf16Of(s string) []uint16 {
	var out []uint16
	for _, r := range s {
		if r >= 0x10000 {
			r -= 0x10000
			out = append(out, uint16(0xD800+(r>>10)), uint16(0xDC00+(r&0x3FF)))
			continue
		}
		out = append(out, uint16(r))
	}
	return out
}

// textString is s as a PDF text string: UTF-16 with its byte order mark.
func textString(s string) string {
	var b strings.Builder
	b.WriteString("<FEFF")
	for _, u := range utf16Of(s) {
		fmt.Fprintf(&b, "%04X", u)
	}
	b.WriteString(">")
	return b.String()
}

// dates are the entries of when the document was made.
func dates(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	at = at.UTC()
	date := at.Format("(D:20060102150405Z)")
	return " /CreationDate " + date + " /ModDate " + date
}

// bookmark is a heading in a reader's outline, and those under it.
type bookmark struct {
	Mark
	obj  int
	kids []*bookmark
}

// outline adds the outline a reader navigates by: the flow's headings,
// each under the last one of a lesser level, going to where it stands.
func (d *document) outline() {
	l := d.layout
	if l.options.Flow == nil || len(l.options.Flow.Marks) == 0 {
		return
	}
	root := &bookmark{}
	path := []*bookmark{root}
	for _, m := range l.options.Flow.Marks {
		if strings.TrimSpace(m.Title) == "" {
			continue
		}
		for len(path) > 1 && path[len(path)-1].Level >= m.Level {
			path = path[:len(path)-1]
		}
		b := &bookmark{Mark: m, obj: d.reserve()}
		under := path[len(path)-1]
		under.kids = append(under.kids, b)
		path = append(path, b)
	}
	if len(root.kids) == 0 {
		return
	}
	root.obj = d.reserve()
	d.bookmarks = root.obj
	d.set(root.obj, fmt.Sprintf("<< /Type /Outlines%s >>", d.under(root)))
}

// under writes b's kids, and is the entries that name them.
func (d *document) under(b *bookmark) string {
	if len(b.kids) == 0 {
		return ""
	}
	for i, k := range b.kids {
		links := ""
		if i > 0 {
			links += " /Prev " + ref(b.kids[i-1].obj)
		}
		if i+1 < len(b.kids) {
			links += " /Next " + ref(b.kids[i+1].obj)
		}
		page, y := d.layout.placeOf(k.Y)
		d.set(k.obj, fmt.Sprintf("<< /Title %s /Parent %s%s%s /Dest [%s /XYZ null %s null] >>",
			textString(strings.TrimSpace(k.Title)), ref(b.obj), links, d.under(k), ref(d.pages[page]), num(y)))
	}
	return fmt.Sprintf(" /First %s /Last %s /Count %d", ref(b.kids[0].obj), ref(b.kids[len(b.kids)-1].obj), b.count())
}

// count is how many bookmarks are under b, at any depth.
func (b *bookmark) count() int {
	n := len(b.kids)
	for _, k := range b.kids {
		n += k.count()
	}
	return n
}

// placeOf is where a height of the drawing stands: its page, and how far
// up it, in points.
func (l *Layout) placeOf(y float32) (page int, up float32) {
	for i, c := range l.cuts {
		if y < c.body.bottom || i == len(l.cuts)-1 {
			at := max(y-c.body.top, 0) + c.head.tall()
			return i, l.options.Page.Height - l.options.Page.Margin - at*l.scale
		}
	}
	return 0, l.options.Page.Height
}
