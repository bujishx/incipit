package shell

import (
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch/gfx/text"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

type laneState struct {
	preview stageRect
	tray    shelfState
	held    []SheetItem
	heldRev uint64
}

const laneWidth = 52

func (s *State) laneRoom() float32 {
	return laneWidth * s.Settings.UIFontSize / theme.DefaultUIFontSize
}

func (s *State) laneShown() float32 {
	return (laneWidth - fieldGap) * s.Settings.UIFontSize / theme.DefaultUIFontSize
}

// fieldMargin is the smooth clearance between a window edge and the field's
// normal outer columns (the lane plus the field's horizontal gutter), free of
// column-count jumps or 8px measure quantization.
func (s *State) fieldMargin(w, k float32) float32 {
	return min(w/2, s.laneRoom()+theme.DefaultLayout.ContentGutter*k)
}

func (s *State) laneRest(w, h float32) stageRect {
	k := s.Settings.UIFontSize / theme.DefaultUIFontSize
	visible := s.laneShown()
	ph := max(2*visible*h/max(w, 1), min(h*0.38, max(0, h-120*k)))
	pw := ph * w / max(h, 1)
	return stageRect{X: w - visible, Y: h/2 - ph/2, W: pw, H: ph}
}

func (s *State) laneIcon(c *ui.Ctx, semantic theme.Theme, key string, icon components.IconName, name string, count int, rest stageRect, left bool, k float32) ui.Handle {
	inset, gap, iconSize := 10*k, 4*k, 14*k
	w, _ := viewportSize(c)
	size := theme.TextXSmall.Size(components.UIFontSize(c))
	words := name
	if count > 0 {
		words += " " + thousands(count)
	}
	wordsW, _ := measureText(c, 0, words, text.Style{Family: theme.UIFontFamily, Size: size, Features: "tnum"})
	named := inset+iconSize+gap+wordsW+4*k <= s.fieldMargin(w, k)
	var row ui.Handle
	ui.Key(c, key, func() {
		row = ui.Row(c).Float().InsetTop(rest.Y-24*k).Gap(gap).Align(ui.AlignStart, ui.AlignCenter).
			Access(ui.Access{Role: input.RoleGroup, Label: name})
		if left {
			row.InsetLeft(inset)
		} else {
			row.InsetRight(inset)
		}
		row.Body(func() {
			mark := func() { components.Icon(c, icon.SVG(), iconSize, semantic.Icon.Muted) }
			if left {
				mark()
			}
			if named {
				components.CenteredLabel(c, name, theme.TextXSmall, semantic.Text.Muted).Shrink(0).
					Access(ui.Access{Role: input.RoleText, Label: name})
			}
			if count > 0 {
				lbl := thousands(count)
				components.TabularCenteredLabel(c, lbl, theme.TextXSmall, semantic.Text.Muted).Shrink(0).
					Access(ui.Access{Role: input.RoleText, Label: lbl})
			}
			if !left {
				mark()
			}
		})
	})
	return row
}

func (s *State) laneView(c *ui.Ctx, semantic theme.Theme, w, h float32, hidden, animate bool) {
	k := s.Settings.UIFontSize / theme.DefaultUIFontSize
	s.lane.preview = s.laneRest(w, h)
	if hidden {
		return
	}
	ui.Box(c).Float().InsetTop(0).InsetRight(0).Size(ui.Px(s.laneRoom()), ui.Px(h)).
		Body(func() {
			ui.Box(c).Float().InsetTop(0).InsetLeft(0).InsetRight(0).H(ui.Px(titleLine(c))).DragWindow()
		})
	s.laneIcon(c, semantic, "desk-label", components.IconDesk, locales.Desk(), len(s.Open), s.lane.preview, false, k)
	s.trayView(c, semantic, h, k, hidden, animate)
}
