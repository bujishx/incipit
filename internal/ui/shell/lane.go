package shell

import (
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/gfx/text"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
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

// fieldMargin is how far from the window's left edge the field's normal
// columns begin, the window being w by h: the lane, and half of what the
// columns leave of the field's width, steady across query modes.
func (s *State) fieldMargin(w, h float32) float32 {
	room := s.laneRoom()
	z := s.fieldMetrics(w-2*room, h).horizon
	return room + (w-2*room-(float32(z.Cols)*z.Col+float32(z.Cols-1)*z.Gap))/2
}

func (s *State) laneRest(w, h float32) stageRect {
	k := s.Settings.UIFontSize / theme.DefaultUIFontSize
	visible := s.laneShown()
	ph := max(2*visible*h/max(w, 1), min(h*0.38, max(0, h-120*k)))
	pw := ph * w / max(h, 1)
	return stageRect{X: w - visible, Y: h/2 - ph/2, W: pw, H: ph}
}

func (s *State) laneIcon(c *ui.Ctx, semantic theme.Theme, key string, icon components.IconName, name string, count int, rest stageRect, left bool, k float32) ui.Node {
	inset, gap, iconSize := 10*k, 4*k, 14*k
	w, h := viewportSize(c)
	size := theme.TextXSmall.Size(components.UIFontSize(c))
	words := name
	if count > 0 {
		words += " " + thousands(count)
	}
	wordsW, _ := measureText(c, 0, words, text.Style{Family: theme.UIFontFamily, Size: size, Features: "tnum"})
	named := inset+iconSize+gap+wordsW+8*k <= s.fieldMargin(w, h)
	var row ui.Node
	ui.Key(c, key, func() {
		row = ui.Row(c).Absolute().InsetTop(rest.Y-24*k).Gap(gap).Align(ui.AlignStart, ui.AlignCenter).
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
	ui.Box(c).Absolute().InsetTop(0).InsetRight(0).Size(ui.Px(s.laneRoom()), ui.Px(h)).
		Body(func() {
			ui.Box(c).Absolute().InsetTop(0).InsetLeft(0).InsetRight(0).H(ui.Px(titleLine(c))).DragWindow()
		})
	s.laneIcon(c, semantic, "desk-label", components.IconDesk, locales.Desk(), len(s.Open), s.lane.preview, false, k)
	s.trayView(c, semantic, h, k, hidden, animate)
}
