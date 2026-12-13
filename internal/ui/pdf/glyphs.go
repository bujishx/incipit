package pdf

import (
	"strings"
	"unicode"

	"github.com/ekesti/etch/gfx/text"
	"github.com/ekesti/etch/ui"
)

// A color glyph, as an emoji, has no outline: it is a picture in its font.
// It is drawn as one here, rasterized via Etch's text system at print
// resolution; in the PDF it stands over a blank glyph that spells it.

// glyphPixels is how many pixels an em of such a glyph is read at: 300 dots
// an inch at a large heading's size.
const glyphPixels = 128

type glyphKey struct {
	font *text.Font
	id   uint32
}

// glyphPicture is a glyph's picture, and where it stands from the glyph's
// place on the baseline, in DIPs.
type glyphPicture struct {
	data *ImageData
	box  rectF
}

func (p glyphPicture) rectAt(gx, gy float32) rectF {
	box := p.box
	box.X += gx
	box.Y += gy
	return box
}

func isVisibleGlyphText(txt string) bool {
	return strings.ContainsFunc(txt, unicode.IsGraphic) && strings.TrimSpace(txt) != ""
}

// picture reads the pictures of d's glyphs that have no outline and are seen,
// and pre-warms all glyph outlines so concurrent Layout.Image calls only read.
// It returns how many visible glyphs produced vector outlines and how many
// visible non-color glyphs produced neither an outline nor a color picture.
func (l *Layout) picture(d *Drawing) (outlined, missing int) {
	if d == nil || d.Recorder == nil {
		return 0, 0
	}
	sys := d.TextSystem
	if sys == nil {
		sys = text.Shared()
	}
	tried := map[glyphKey]bool{}
	for _, op := range d.Recorder.Ops() {
		if op.Kind != OpText || op.TextLayout == nil {
			continue
		}
		lay := op.TextLayout
		for li := range lay.Lines {
			line := &lay.Lines[li]
			for gi := range line.Glyphs {
				g := line.Glyphs[gi]
				if g.Object || g.Font == nil {
					continue
				}
				if colorAlpha(glyphColor(op, line.GlyphCluster(g))) <= 0 {
					continue
				}
				k := glyphKey{g.Font, g.ID}
				segs := l.outline(g.Font, g.ID)
				if len(segs) > 0 {
					outlined++
					continue
				}
				txt := glyphText(lay, line, g)
				if !isVisibleGlyphText(txt) {
					continue
				}
				if _, ok := l.pictures[k]; ok {
					continue
				}
				if !tried[k] {
					tried[k] = true
					if pic := readGlyph(sys, g.Font, g.ID, l.nextPictureID); pic.data != nil {
						l.nextPictureID++
						if l.pictures == nil {
							l.pictures = map[glyphKey]glyphPicture{}
						}
						l.pictures[k] = pic
						continue
					}
				}
				if !g.Font.Color() {
					missing++
				}
			}
		}
	}
	return outlined, missing
}

func glyphText(lay *text.Layout, line *text.Line, g text.Glyph) string {
	cl := line.GlyphCluster(g)
	if cl < 0 || cl >= len(lay.Runes) || g.Runes <= 0 {
		return ""
	}
	end := min(cl+g.Runes, len(lay.Runes))
	return string(lay.Runes[cl:end])
}

func glyphColor(op RecordOp, cl int) ui.Color {
	col := op.Color
	for _, sp := range op.TextColorSpans {
		if cl >= sp.Start && cl < sp.End {
			return sp.Color
		}
		if sp.Start > cl {
			break
		}
	}
	return col
}

// readGlyph rasterizes a color glyph (such as an emoji) at print resolution
// directly via Etch's text.System without modifying the GPU atlas.
func readGlyph(sys *text.System, font *text.Font, id uint32, n uint64) glyphPicture {
	if sys == nil || font == nil {
		return glyphPicture{}
	}
	size := font.Size
	if size <= 0 {
		return glyphPicture{}
	}
	scale := max(float32(1), glyphPixels/size)
	left, top, w, h, pix, ok := sys.ColorGlyphBitmap(font, id, scale)
	if !ok || w <= 0 || h <= 0 || len(pix) == 0 {
		return glyphPicture{}
	}
	return glyphPicture{
		data: &ImageData{
			ID:     1<<63 | n,
			W:      w,
			H:      h,
			Stride: w * 4,
			Pix:    pix,
		},
		box: rectF{
			X: float32(left) / scale,
			Y: float32(top) / scale,
			W: float32(w) / scale,
			H: float32(h) / scale,
		},
	}
}
