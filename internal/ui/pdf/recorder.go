package pdf

import (
	"math"

	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/gfx/gpu"
	"github.com/ekesti/etch/gfx/svg"
	"github.com/ekesti/etch/gfx/text"
	"github.com/ekesti/etch/ui"
)

type OpKind uint8

const (
	OpFillRect OpKind = iota + 1
	OpBorder
	OpFillPath
	OpStrokePath
	OpImage
	OpText
)

type ClipState struct {
	HasClip bool
	Rect    geom.RectF
	Radii   [4]float32
}

type RecordState struct {
	Transform geom.Transform2D
	Clip      ClipState
	Opacity   float32
}

type RecordOp struct {
	Kind           OpKind
	State          RecordState
	Rect           geom.RectF
	Radii          [4]float32
	Color          ui.Color
	BorderWidth    float32
	Path           svg.Path
	FillRule       svg.FillRule
	StrokeWidth    float32
	TextLayout     *text.Layout
	TextPos        [2]float32
	TextColorSpans []ui.TextColorSpan
	Image          gpu.ImageHandle
	ImageData      *ImageData
	UV             geom.RectF
}

// Recorder captures vector drawing operations for PDF export and satisfies
// components.VectorPainter directly.
type Recorder struct {
	ops   []RecordOp
	xf    geom.Transform2D
	xfStk []geom.Transform2D
	clip  ClipState
	clStk []ClipState
	op    float32
	opStk []float32
}

// NewRecorder returns an initialized PDF vector Recorder.
func NewRecorder() *Recorder {
	return &Recorder{
		xf: geom.Identity(),
		op: 1,
	}
}

func (r *Recorder) Ops() []RecordOp {
	if r == nil {
		return nil
	}
	return r.ops
}

// GlyphOutlineCount returns the total number of glyphs emitted in text operations.
func (r *Recorder) GlyphOutlineCount() int {
	if r == nil {
		return 0
	}
	n := 0
	for _, op := range r.ops {
		if op.Kind != OpText || op.TextLayout == nil {
			continue
		}
		for i := range op.TextLayout.Lines {
			n += len(op.TextLayout.Lines[i].Glyphs)
		}
	}
	return n
}

func (r *Recorder) state() RecordState {
	return RecordState{
		Transform: r.xf,
		Clip:      r.clip,
		Opacity:   r.op,
	}
}

func (r *Recorder) applyOpacity(col ui.Color) ui.Color {
	if r.op >= 1 {
		return col
	}
	if r.op <= 0 {
		return ui.Transparent()
	}
	return col.ScaleAlpha(r.op)
}

func (r *Recorder) FillRect(rect geom.RectF, col ui.Color) {
	r.FillRoundedRect(rect, [4]float32{}, col)
}

func (r *Recorder) FillRoundedRect(rect geom.RectF, radii [4]float32, col ui.Color) {
	if r == nil || rect.W <= 0 || rect.H <= 0 || colorAlpha(col) <= 0 {
		return
	}
	c := r.applyOpacity(col)
	if colorAlpha(c) <= 0 {
		return
	}
	r.ops = append(r.ops, RecordOp{
		Kind:  OpFillRect,
		State: r.state(),
		Rect:  rect,
		Radii: radii,
		Color: c,
	})
}

func (r *Recorder) FillBrush(rect geom.RectF, radii [4]float32, br ui.Brush) {
	// PDF printing records solid vector/text/image geometry; gradient brushes are screen-only chrome.
	_ = rect
	_ = radii
	_ = br
}

func (r *Recorder) Border(rect geom.RectF, radii [4]float32, width float32, col ui.Color) {
	if r == nil || rect.W <= 0 || rect.H <= 0 || width <= 0 || colorAlpha(col) <= 0 {
		return
	}
	c := r.applyOpacity(col)
	if colorAlpha(c) <= 0 {
		return
	}
	r.ops = append(r.ops, RecordOp{
		Kind:        OpBorder,
		State:       r.state(),
		Rect:        rect,
		Radii:       radii,
		BorderWidth: width,
		Color:       c,
	})
}

func (r *Recorder) Shadow(rect geom.RectF, radii [4]float32, sh ui.Shadow) {
	// PDF printing records flat ink geometry; drop shadows are screen chrome.
	_ = rect
	_ = radii
	_ = sh
}

func (r *Recorder) Line(p0, p1 [2]float32, width float32, col ui.Color) {
	if r == nil || width <= 0 || colorAlpha(col) <= 0 {
		return
	}
	var pb svg.PathBuilder
	pb.MoveTo(p0[0], p0[1])
	pb.LineTo(p1[0], p1[1])
	r.StrokePath(pb.Build(), svg.StrokeStyle{Width: width}, col)
}

func (r *Recorder) FillPath(p svg.Path, rule svg.FillRule, col ui.Color) {
	if r == nil || p.Empty() || colorAlpha(col) <= 0 {
		return
	}
	c := r.applyOpacity(col)
	if colorAlpha(c) <= 0 {
		return
	}
	r.ops = append(r.ops, RecordOp{
		Kind:     OpFillPath,
		State:    r.state(),
		Path:     p,
		FillRule: rule,
		Color:    c,
	})
}

func (r *Recorder) StrokePath(p svg.Path, st svg.StrokeStyle, col ui.Color) {
	if r == nil || p.Empty() || st.Width <= 0 || colorAlpha(col) <= 0 {
		return
	}
	c := r.applyOpacity(col)
	if colorAlpha(c) <= 0 {
		return
	}
	r.ops = append(r.ops, RecordOp{
		Kind:        OpStrokePath,
		State:       r.state(),
		Path:        p,
		StrokeWidth: st.Width,
		Color:       c,
	})
}

func (r *Recorder) DrawText(x, y float32, layout *text.Layout, col ui.Color) {
	r.DrawTextColored(x, y, layout, col, nil)
}

func (r *Recorder) DrawTextColored(x, y float32, layout *text.Layout, defaultCol ui.Color, spans []ui.TextColorSpan) {
	if r == nil || layout == nil || len(layout.Lines) == 0 {
		return
	}
	var copiedSpans []ui.TextColorSpan
	if len(spans) > 0 {
		copiedSpans = make([]ui.TextColorSpan, len(spans))
		for i, sp := range spans {
			sp.Color = r.applyOpacity(sp.Color)
			copiedSpans[i] = sp
		}
	}
	r.ops = append(r.ops, RecordOp{
		Kind:           OpText,
		State:          r.state(),
		TextLayout:     layout,
		TextPos:        [2]float32{x, y},
		Color:          r.applyOpacity(defaultCol),
		TextColorSpans: copiedSpans,
	})
}

func paintColor(p svg.Paint) ui.Color {
	if p.Kind == svg.PaintLinearGradient || p.Kind == svg.PaintRadialGradient {
		if p.StopCount() > 0 {
			c := p.StopAt(0).Color
			return ui.PremulRGBA(c[0], c[1], c[2], c[3])
		}
		return ui.Transparent()
	}
	c := p.Color
	return ui.PremulRGBA(c[0], c[1], c[2], c[3])
}

func (r *Recorder) DrawSVG(doc *svg.Doc, dst geom.RectF, opts ...svg.DrawOptions) {
	if r == nil || doc == nil || dst.W <= 0 || dst.H <= 0 || r.op <= 0 {
		return
	}
	var o svg.DrawOptions
	if len(opts) > 0 {
		o = opts[0]
	}
	doc.Emit(dst, o, func(op *svg.Op) {
		switch op.Kind {
		case svg.OpPushTransform:
			r.PushTransform(op.Transform)
		case svg.OpPopTransform:
			r.PopTransform()
		case svg.OpPushClip:
			r.PushRoundedClip(op.Rect, op.Radii)
		case svg.OpPopClip:
			r.PopClip()
		case svg.OpPushOpacity:
			r.PushOpacity(op.Opacity)
		case svg.OpPopOpacity:
			r.PopOpacity()
		case svg.OpFillPath:
			r.FillPath(op.Path, op.FillRule, paintColor(op.Paint))
		case svg.OpStrokePath:
			r.StrokePath(op.Path, op.Stroke, paintColor(op.Paint))
		case svg.OpDrawText:
			r.DrawText(op.TextX, op.TextY, op.TextLayout, paintColor(op.Paint))
		}
	})
}

func (r *Recorder) DrawImage(dst geom.RectF, img gpu.ImageHandle, uv geom.RectF, tint ui.Color, radius float32) {
	if r == nil || dst.W <= 0 || dst.H <= 0 || !img.Valid() {
		return
	}
	if tint == (ui.Color{}) {
		tint = ui.RGBA(1, 1, 1, 1)
	}
	c := r.applyOpacity(tint)
	if colorAlpha(c) <= 0 {
		return
	}
	r.ops = append(r.ops, RecordOp{
		Kind:  OpImage,
		State: r.state(),
		Rect:  dst,
		Radii: [4]float32{radius, radius, radius, radius},
		UV:    uv,
		Color: c,
		Image: img,
	})
}

// DrawImageData records a CPU-side premultiplied RGBA8 image directly without
// requiring a GPU ImageHandle.
func (r *Recorder) DrawImageData(dst geom.RectF, img *ImageData, uv geom.RectF, tint ui.Color, radius float32) {
	if r == nil || dst.W <= 0 || dst.H <= 0 || img == nil || img.W <= 0 || img.H <= 0 {
		return
	}
	if tint == (ui.Color{}) {
		tint = ui.RGBA(1, 1, 1, 1)
	}
	c := r.applyOpacity(tint)
	if colorAlpha(c) <= 0 {
		return
	}
	r.ops = append(r.ops, RecordOp{
		Kind:      OpImage,
		State:     r.state(),
		Rect:      dst,
		Radii:     [4]float32{radius, radius, radius, radius},
		UV:        uv,
		Color:     c,
		ImageData: img,
	})
}

func (r *Recorder) PushTranslate(dx, dy float32) {
	r.PushTransform(geom.Translate(dx, dy))
}

func (r *Recorder) PushScale(sx, sy float32) {
	r.PushTransform(geom.Scale(sx, sy))
}

func (r *Recorder) PushTransform(m geom.Transform2D) {
	if r == nil {
		return
	}
	r.xfStk = append(r.xfStk, r.xf)
	r.xf = r.xf.Mul(m)
}

func (r *Recorder) PopTransform() {
	if r == nil || len(r.xfStk) == 0 {
		return
	}
	r.xf = r.xfStk[len(r.xfStk)-1]
	r.xfStk = r.xfStk[:len(r.xfStk)-1]
}

func (r *Recorder) PushClip(rect geom.RectF) {
	r.PushRoundedClip(rect, [4]float32{})
}

func transformClipRect(t geom.Transform2D, rect geom.RectF) geom.RectF {
	if t == geom.Identity() {
		return rect
	}
	xs := [4]float32{float32(rect.X), float32(rect.X + rect.W), float32(rect.X), float32(rect.X + rect.W)}
	ys := [4]float32{float32(rect.Y), float32(rect.Y), float32(rect.Y + rect.H), float32(rect.Y + rect.H)}
	minX, minY := float32(math.Inf(1)), float32(math.Inf(1))
	maxX, maxY := float32(math.Inf(-1)), float32(math.Inf(-1))
	for i := range 4 {
		x, y := t.Apply(xs[i], ys[i])
		minX, minY = min(minX, x), min(minY, y)
		maxX, maxY = max(maxX, x), max(maxY, y)
	}
	return geom.RectF{X: float64(minX), Y: float64(minY), W: float64(maxX - minX), H: float64(maxY - minY)}
}

func transformClipRadii(t geom.Transform2D, radii [4]float32) [4]float32 {
	if t == geom.Identity() || radii == ([4]float32{}) {
		return radii
	}
	sx := float32(math.Hypot(float64(t[0]), float64(t[1])))
	sy := float32(math.Hypot(float64(t[2]), float64(t[3])))
	s := min(sx, sy)
	for i := range radii {
		radii[i] *= s
	}
	return radii
}

func (r *Recorder) PushRoundedClip(rect geom.RectF, radii [4]float32) {
	if r == nil {
		return
	}
	r.clStk = append(r.clStk, r.clip)
	next := transformClipRect(r.xf, rect)
	scaledRadii := transformClipRadii(r.xf, radii)
	if !r.clip.HasClip {
		r.clip = ClipState{HasClip: true, Rect: next, Radii: scaledRadii}
		return
	}
	prev := r.clip.Rect
	x0 := max(prev.X, next.X)
	y0 := max(prev.Y, next.Y)
	x1 := min(prev.X+prev.W, next.X+next.W)
	y1 := min(prev.Y+prev.H, next.Y+next.H)
	outRadii := scaledRadii
	if outRadii == ([4]float32{}) && x0 == prev.X && y0 == prev.Y && x1 == prev.X+prev.W && y1 == prev.Y+prev.H {
		outRadii = r.clip.Radii
	}
	r.clip = ClipState{
		HasClip: true,
		Rect:    geom.RectF{X: x0, Y: y0, W: max(0, x1-x0), H: max(0, y1-y0)},
		Radii:   outRadii,
	}
}

func (r *Recorder) PopClip() {
	if r == nil || len(r.clStk) == 0 {
		return
	}
	r.clip = r.clStk[len(r.clStk)-1]
	r.clStk = r.clStk[:len(r.clStk)-1]
}

func (r *Recorder) PushOpacity(opacity float32) {
	if r == nil {
		return
	}
	r.opStk = append(r.opStk, r.op)
	if opacity < 0 {
		opacity = 0
	}
	if opacity > 1 {
		opacity = 1
	}
	r.op *= opacity
}

func (r *Recorder) PopOpacity() {
	if r == nil || len(r.opStk) == 0 {
		return
	}
	r.op = r.opStk[len(r.opStk)-1]
	r.opStk = r.opStk[:len(r.opStk)-1]
}
