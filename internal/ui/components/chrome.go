package components

import (
	"time"

	"ekesti.dev/etch/kit/pane"
	"ekesti.dev/etch/ui"
	"github.com/caelyreth/incipit/internal/ui/theme"
)

// Scrollbar returns Incipit's shared overlay scrollbar style for scrollable
// chrome lists, shelves, and pickers.
func Scrollbar(semantic theme.Theme) pane.ScrollbarStyle {
	return pane.ScrollbarStyle{
		Enabled:        true,
		ThumbColor:     semantic.Scrollbar.Thumb,
		HoverColor:     semantic.Scrollbar.ThumbHover,
		Thickness:      6,
		HoverThickness: 8,
		Inset:          2,
		AutoHide:       true,
	}
}

// Floating builds fn's elements inside a high-Z portal layer anchored over window content.
func Floating(c *ui.Ctx, fn func()) {
	ui.Box(c).Fill().PassThrough().Portal(ui.PortalOpts{ZOrder: 50}).Body(fn)
}

// Reveal brings el into view in the scroll containers around it, with
// margin room around it.
func Reveal(c *ui.Ctx, el ui.Node, margin float32, opts ui.ScrollIntoOpts) {
	if c == nil || el.Key() == 0 {
		return
	}
	if opts.Margin == (ui.Edge{}) && margin > 0 {
		opts.Margin = ui.EdgeAll(margin)
	}
	ref := &ui.Ref{}
	el.Ref(ref)
	ref.ScrollIntoView(opts)
}

// RevealMargin is the room Reveal keeps around a row of a list.
func RevealMargin(c *ui.Ctx) float32 { return theme.Space08.DIPs(UIFontSize(c)) }

// Settled holds maximum room briefly when content shrinks so collapsing rows do
// not abruptly clip shrinking siblings.
func Settled[K comparable](c *ui.Ctx, key K, natural float32, settle time.Duration, animate bool) float32 {
	var out float32
	ui.Key(c, key, func() {
		held := ui.Use[float32](c, func(v *float32) {
			*v = natural
		})
		sp := Glide(settle)
		if !animate || natural >= *held {
			*held = natural
			sp.Instant = true
			ui.Spring(c, natural, sp)
			out = natural
			return
		}
		cur := ui.Spring(c, natural, sp).Observe(c)
		*held = cur
		out = max(cur, natural)
	})
	return out
}
