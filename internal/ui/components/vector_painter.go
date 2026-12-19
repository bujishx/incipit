package components

import (
	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/gfx/gpu"
	"ekesti.dev/etch/gfx/svg"
	"ekesti.dev/etch/gfx/text"
	"ekesti.dev/etch/ui"
)

// PtF is a 2D DIP coordinate point shared across vector painting and layout helpers.
type PtF struct {
	X, Y float32
}

// VectorPainter is the screen-and-PDF vector drawing surface shared by
// Incipit components and page renderers. Both *ui.Canvas and Incipit's
// pdf.Recorder satisfy it directly.
type VectorPainter interface {
	FillRect(r geom.RectF, col ui.Color)
	FillRoundedRect(r geom.RectF, radii [4]float32, col ui.Color)
	FillBrush(r geom.RectF, radii [4]float32, br ui.Brush)
	Border(r geom.RectF, radii [4]float32, width float32, col ui.Color)
	Shadow(r geom.RectF, radii [4]float32, sh ui.Shadow)
	Line(p0, p1 [2]float32, width float32, col ui.Color)
	FillPath(p svg.Path, rule svg.FillRule, col ui.Color)
	StrokePath(p svg.Path, st svg.StrokeStyle, col ui.Color)
	DrawText(x, y float32, layout *text.Layout, col ui.Color)
	DrawTextColored(x, y float32, layout *text.Layout, defaultCol ui.Color, spans []ui.TextColorSpan)
	DrawSVG(doc *svg.Doc, dst geom.RectF, opts ...svg.DrawOptions)
	DrawImage(dst geom.RectF, img gpu.ImageHandle, uv geom.RectF, tint ui.Color, radius float32)
	PushTranslate(dx, dy float32)
	PushScale(sx, sy float32)
	PushTransform(m geom.Transform2D)
	PopTransform()
	PushClip(r geom.RectF)
	PushRoundedClip(r geom.RectF, radii [4]float32)
	PopClip()
	PushOpacity(opacity float32)
	PopOpacity()
}

func appendRoundedRect(pb *svg.PathBuilder, x, y, w, h, r float32) {
	if pb == nil || w <= 0 || h <= 0 {
		return
	}
	r = max(0, min(r, w*0.5, h*0.5))
	if r <= 0 {
		pb.Rect(x, y, w, h)
		return
	}
	const k = 0.5522847498
	kr := r * k
	pb.MoveTo(x+r, y)
	pb.LineTo(x+w-r, y)
	pb.CubicTo(x+w-r+kr, y, x+w, y+r-kr, x+w, y+r)
	pb.LineTo(x+w, y+h-r)
	pb.CubicTo(x+w, y+h-r+kr, x+w-r+kr, y+h, x+w-r, y+h)
	pb.LineTo(x+r, y+h)
	pb.CubicTo(x+r-kr, y+h, x, y+h-r+kr, x, y+h-r)
	pb.LineTo(x, y+r)
	pb.CubicTo(x, y+r-kr, x+r-kr, y, x+r, y)
	pb.Close()
}
