package components

import (
	"math"
	"sync"

	"ekesti.dev/etch/gfx/text"
	"ekesti.dev/etch/ui"
	"github.com/caelyreth/incipit/internal/ui/theme"
)

// UIFontSize returns the window's current rem size in DIPs.
func UIFontSize(c *ui.Ctx) float32 {
	if c == nil {
		return theme.DefaultUIFontSize
	}
	size := theme.UseSettings(c).UIFontSize
	if size <= 0 {
		return theme.DefaultUIFontSize
	}
	return size
}

// UIOpticalLift returns how far single-line UI-face chrome text at the UI
// size scale rises to center inside a line box or control (capLift).
func UIOpticalLift(c *ui.Ctx, scale float32) float32 {
	if scale <= 0 {
		scale = theme.DefaultUIFontSize
	}
	return capLift(c, scale)
}

// capLifts caches capLift answers by rounded tenth-DIP size.
var capLifts sync.Map

func capLift(c *ui.Ctx, size float32) float32 {
	var sys *text.System
	if c != nil && c.TextSystem() != nil {
		sys = c.TextSystem()
	}
	return capLiftSys(sys, size)
}

func capLiftSys(sys *text.System, size float32) float32 {
	key := int(math.Round(float64(size * 10)))
	if v, ok := capLifts.Load(key); ok {
		return v.(float32)
	}
	if sys == nil {
		sys = text.Shared()
	}
	if sys != nil {
		style := text.Style{Family: theme.UIFontFamily, Size: size}
		asc, desc, _ := sys.Metrics(style)
		capH := sys.CapHeight(style)
		if capH > 0 {
			lift := (asc - desc - capH) / 2
			capLifts.Store(key, lift)
			return lift
		}
	}
	return size * 0.04
}

// InlineCapMiddle returns how far above a sentence's text baseline the optical
// middle of inline UI-face cap/lowercase ink sits.
func InlineCapMiddle(fontSize float32) float32 {
	return 0.33 * fontSize
}

// GlyphCenterBaseline returns the drawing baseline Y that centers UI-face
// glyphs of size glyphSize vertically around centerY.
func GlyphCenterBaseline(centerY, glyphSize float32) float32 {
	return centerY + 0.36*glyphSize
}

func labelStyled(c *ui.Ctx, text string, size theme.TextSize, color ui.Color, features string) ui.Node {
	scale := UIFontSize(c)
	pt := size.Size(scale)
	return ui.Text(c, text, ui.TextStyle{
		Family:     theme.UIFontFamily,
		Size:       pt,
		LineHeight: size.LineHeight(scale) / max(pt, 1),
		Features:   features,
	}).Fg(color)
}

// Label applies Incipit's chrome type scale, including its paired line height.
func Label(
	c *ui.Ctx,
	text string,
	size theme.TextSize,
	color ui.Color,
) ui.Node {
	return labelStyled(c, text, size, color, "")
}

// StrongLabel is Label in semibold weight (600) for card titles and headings.
func StrongLabel(
	c *ui.Ctx,
	text string,
	size theme.TextSize,
	color ui.Color,
) ui.Node {
	return labelStyled(c, text, size, color, "").Weight(600)
}

// TabularLabel is Label with tabular numerals ("tnum") enabled.
func TabularLabel(
	c *ui.Ctx,
	text string,
	size theme.TextSize,
	color ui.Color,
) ui.Node {
	return labelStyled(c, text, size, color, "tnum")
}

// CenteredLabel returns a single-line UI-face label lifted so its
// capitals center vertically inside buttons, chips, tabs, and rows
// (capLift, at the label's own size).
func CenteredLabel(
	c *ui.Ctx,
	text string,
	size theme.TextSize,
	color ui.Color,
) ui.Node {
	scale := UIFontSize(c)
	return Lift(Label(c, text, size, color).NoWrap(), capLift(c, size.Size(scale)))
}

// TabularCenteredLabel is CenteredLabel with tabular numerals ("tnum") enabled.
func TabularCenteredLabel(
	c *ui.Ctx,
	text string,
	size theme.TextSize,
	color ui.Color,
) ui.Node {
	scale := UIFontSize(c)
	return Lift(TabularLabel(c, text, size, color).NoWrap(), capLift(c, size.Size(scale)))
}

// BaselineRow returns a horizontal row that aligns mixed-size chrome labels on
// a shared baseline and lifts them optically as a group.
func BaselineRow(c *ui.Ctx) ui.Node {
	return Lift(ui.Row(c).Align(ui.AlignStart, ui.AlignBaseline), UIOpticalLift(c, UIFontSize(c)))
}

// Lift raises h optically by lift DIPs in its layout via asymmetric vertical
// padding so text stays pixel-snapped without fractional transform resampling.
func Lift(h ui.Node, lift float32) ui.Node {
	if lift == 0 {
		return h
	}
	return h.PadTRBL(-lift, 0, lift, 0)
}

// Headline applies the settings-page heading scale and alpha=1.4 leading.
func Headline(
	c *ui.Ctx,
	text string,
	size theme.HeadlineSize,
	color ui.Color,
) ui.Node {
	scale := UIFontSize(c)
	return ui.Text(c, text, ui.TextStyle{
		Family:     theme.UIFontFamily,
		Size:       size.Size(scale),
		LineHeight: theme.HeadlineLineHeight,
	}).Fg(color)
}
