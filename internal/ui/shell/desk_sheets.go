package shell

import (
	"time"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

// The strip holds a column for each open sheet, each a page written in
// where it stands. The sheet in front is the one the writing actions act
// on; the pointer coming onto another, or writing in it, brings it in
// front (desk_front.go), and the strip goes as far as brings one that
// comes in front otherwise into view.

// sheetPad is the room beside a sheet's page in its column and below it
// past the writing dock, at the reference type size.
const sheetPad = 16

// openColumn is an open sheet's column, w wide: its page, set at reading
// measure in the width settled the column comes to and centered in the
// column, so as the column opens out or closes up its text moves with it,
// set once, and its head (sheetHead) over it.
func (s *State) openColumn(c *ui.Ctx, semantic theme.Theme, page Page, w, settled, origin float32, interactive, animate bool) {
	size := components.UIFontSize(c)
	k := size / theme.DefaultUIFontSize
	col, colRef, colHovered, front, shown := s.column(c, deskColumn{sheet: page.ID, column: page.Column}, w, settled, origin, interactive, animate)
	col.Access(ui.Access{Role: input.RoleGroup, Label: page.Title}).Clip(ui.ClipRect).Bg(semantic.Surface.Page)
	if s.deskColumnCulled(c, colRef, page.Column, shown) {
		return
	}
	// The keyboard comes to it as the pointer does (desk_front.go).
	claim := s.desk.claim == page.Column
	if claim {
		s.desk.claim = ""
	}
	// Its head floats over the page's reading margin (headShown).
	lead, trail := clearOfControls(c, shown)
	headTarget := s.headShown(c, colHovered)
	headCh := springHandle(c, col, "head-shown", headTarget, components.MotionNormal, animate)
	side := sheetPad * k
	prose := s.Settings.Prose()
	width := max(0, settled-2*side)
	dock := theme.DefaultLayout.DockClearance() * k
	frame := SheetFrame{
		Prose: prose, UIFontSize: s.Settings.UIFontSize, LayoutWidth: width, Inset: prose.Inset(width),
		Top:    theme.DefaultLayout.ReadingTop * k * 3 / 2,
		Bottom: dock + side, Dock: dock,
		Focus: s.OnDesk() && page.Column == s.ActiveColumn, Claim: claim && s.OnDesk(),
	}
	colH := float32(s.desk.viewport.H)
	if colH <= 0 {
		_, colH = viewportSize(c)
	}
	col.Body(func() {
		showsCh, showsTarget := s.columnShows(c, col, front, animate)
		ui.Col(c).W(ui.Px(settled)).Shrink(0).AlignSelf(ui.AlignCenter).H(ui.Flex(1)).MinH(ui.Px(0)).PadXY(side, 0).Body(func() {
			if s.Sheet != nil {
				s.Sheet(c, page, frame)
			}
			if showsTarget < 0.999 || showsCh.Active(c) || showsCh.Value() < 0.999 {
				veil := ui.Box(c).Absolute().Fill().ZOrder(2).PassThrough().Bg(semantic.Surface.Page)
				veil.Bind().Opacity(ui.Lerp(c, 1, 0, showsCh))
				if showsTarget >= 0.999 && showsCh.Active(c) {
					ui.OnSettle(c, showsCh, func() { s.markDirty() })
				}
			}
		})
		if s.OnDesk() && front && page.Column == s.ActiveColumn {
			s.pageRail(c, semantic, page.Column, settled, side+frame.Inset, frame.Top, colH-frame.Dock-16*k, k, interactive, animate)
		}
		s.sheetHead(c, semantic, page, k, lead, trail, headCh, headTarget, animate)
	})
}

// headRest is how much of a column's head shows at rest, the pointer off
// it: enough to find the way back to the field, quiet enough to write
// beside. headQuiet is how long after the last input the heads come back.
const (
	headRest  = 0.35
	headQuiet = 2 * time.Second
)

// headShown is how much of col's head shows: whole while the pointer is
// on the column, at rest dimmed, and none while the writer writes, on any
// sheet, until headQuiet after.
func (s *State) headShown(c *ui.Ctx, hovered bool) float32 {
	if s.Wrote != nil {
		// The page tells when on its own clock; the head goes by the
		// frame's, from the frame that first saw the page written.
		if wrote := s.Wrote(); !wrote.Equal(s.desk.wrote) {
			s.desk.wrote, s.desk.wroteAt = wrote, s.frameNow(c)
		}
		if since := s.frameNow(c).Sub(s.desk.wroteAt); !s.desk.wroteAt.IsZero() && since < headQuiet {
			c.WakeAfter(headQuiet - since)
			return 0
		}
	}
	if hovered {
		return 1
	}
	return headRest
}

// sheetHead is a sheet's head (columnHead): its group's mark and its
// title, and what closes it, at the type's size k.
func (s *State) sheetHead(c *ui.Ctx, semantic theme.Theme, page Page, k, lead, trail float32, shownCh ui.Channel, shownTarget float32, animate bool) {
	group, grouped := s.groupOf(page.ID)
	ink, muted := groupInk(semantic, group, semantic.Icon.Muted), semantic.Text.Muted
	info := func() {
		ui.Row(c).Align(ui.AlignStart, ui.AlignCenter).Gap(6*k).PadXY(12*k, 0).Body(func() {
			if grouped {
				components.Icon(c, groupIcon(group).SVG(), 14*k, ink).Shrink(0)
			}
			components.CenteredLabel(c, page.Title, theme.TextSmall, muted).MaxW(ui.Px(240 * k))
		})
	}
	// It names its sheet, which its tooltip need not.
	s.columnHead(c, semantic, "sheet-head", lead, trail, shownCh, shownTarget, info, chromeButton{
		key: "sheet-close-" + page.Column, label: locales.CloseNamed(page.Title), tooltip: locales.CloseSheet(),
		binding: s.binding("page.close"), side: components.HintBelow,
		action: func() { s.CloseColumn(page.Column) },
	}, s.deskMenu(page), animate)
}

// deskColumnCulled reports whether an off-viewport sheet column can skip
// building its page editor subtree while preserving its column slot width:
// on the desk, one a view or more out of it; away from it, any out of it.
// Which rule holds changes with the desk being left or come to, never on
// the way: the desk is one picture then (leanDesk), drawn again whole
// whenever what it holds changes, so a change in its last frames would
// stall it just short of its place.
func (s *State) deskColumnCulled(c *ui.Ctx, colRef *ui.Ref, column string, shown geom.RectF) bool {
	if shown.W <= 0 || s.desk.viewport.W <= 0 || column == s.ActiveColumn || colRef.FocusWithin(c) {
		return false
	}
	vw := float32(s.desk.viewport.W)
	sx, sw := float32(shown.X), float32(shown.W)
	if !s.OnDesk() {
		return sx+sw <= 0 || sx >= vw
	}
	return sx+sw < -vw || sx > 2*vw
}

// groupOf is the group a sheet is filed in.
func (s *State) groupOf(sheet string) (GroupItem, bool) {
	if s.Library == nil {
		return GroupItem{}, false
	}
	id := s.Library.SheetGroup(sheet)
	if id == "" {
		return GroupItem{}, false
	}
	return s.Library.Group(id)
}

// openPage is the open sheet id, or one of that id alone.
func (s *State) openPage(id string) Page {
	for _, page := range s.Open {
		if page.ID == id {
			return page
		}
	}
	return Page{ID: id}
}

// isOpen reports whether a sheet is open.
func (s *State) isOpen(id string) bool {
	for _, page := range s.Open {
		if page.ID == id {
			return true
		}
	}
	return false
}
