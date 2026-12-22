package shell

import (
	"slices"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

// The tray is a box at the desk lane's foot, under the desk and as wide
// (field-and-desk.md §4.6): sheets are set aside in it for a while. A
// sheet dragged to it from the field leaves the field for the tray, though
// it stays filed where it is. It goes out only where it is taken: dragged
// onto a group, a group's row, or the field in a group, it is filed there;
// onto the desk it opens; let go anywhere else, it stays in the tray. The tray dragged out
// whole does so with them all. Its menu is the menu for picked sheets, and
// a sheet's menu puts it back. It holds them only for now: emptied, or
// with the app closed, each is back where it was. It is a shelf
// (shelf.go), sunk and of a fixed size, filling the lane under the desk,
// its sheets drawn as the field draws them, smaller.

// trayDrag is the tray dragged out whole.
type trayDrag struct{}

func (trayDrag) shellDrag() {}

// inTray reports whether the tray holds the sheet id.
func (s *State) inTray(id string) bool {
	return slices.ContainsFunc(s.lane.held, func(sh SheetItem) bool { return sh.ID == id })
}

// trayIDs are the sheets the tray holds.
func (s *State) trayIDs() []string {
	ids := make([]string, len(s.lane.held))
	for i, sh := range s.lane.held {
		ids[i] = sh.ID
	}
	return ids
}

// toTray sets the sheets ids aside in the tray, after those it holds, as
// the field shows them.
func (s *State) toTray(ids []string) {
	for _, id := range ids {
		if sh, ok := s.shownSheet(id); ok && !s.inTray(id) {
			s.lane.held = append(slices.Clip(s.lane.held), sh)
		}
	}
	s.lane.heldRev++
}

// outOfTray puts the sheets ids back where they were.
func (s *State) outOfTray(ids []string) {
	// A new list, as a frame may still be drawing the old.
	var kept []SheetItem
	for _, sh := range s.lane.held {
		if !slices.Contains(ids, sh.ID) {
			kept = append(kept, sh)
		}
	}
	s.lane.held = kept
	s.lane.heldRev++
}

// shownSheet is the sheet id as the field shows it.
func (s *State) shownSheet(id string) (SheetItem, bool) {
	for _, cd := range s.field.found.cards {
		if b, ok := cd.kind.(block); ok {
			for _, e := range b.entries {
				if e.sheet.ID == id {
					return e.sheet, true
				}
			}
		}
	}
	return SheetItem{}, false
}

// carried is the sheets d carries: the sheet dragged, with the others
// selected with it, or all the tray holds.
func (s *State) carried(d shellDrag) []string {
	switch d := d.(type) {
	case sheetDrag:
		// A sheet selected with others goes with them, as a Mac's files
		// do; out of the tray, it goes alone.
		if !d.tray && s.isPicked("sheet:"+d.id) {
			if picked := s.pickedOf("sheet:"); len(picked) > 1 {
				return picked
			}
		}
		return []string{d.id}
	case trayDrag:
		return s.trayIDs()
	}
	return nil
}

// trashDropped puts what was dropped on the trash in it: the sheets d
// carries, out of the tray if they came from it, or a group.
func (s *State) trashDropped(d shellDrag) {
	switch d := d.(type) {
	case sheetDrag, trayDrag:
		s.trashSheets(s.carried(d))
		s.delivered(d)
	case groupDrag:
		if g, ok := s.Library.Group(d.id); ok && !g.Inbox {
			s.trashGroup(g)
		}
	}
}

// delivered lets the tray go of what d took out of it, once a drop has
// taken it.
func (s *State) delivered(d shellDrag) {
	switch d := d.(type) {
	case sheetDrag:
		if d.tray {
			s.outOfTray([]string{d.id})
		}
	case trayDrag:
		s.outOfTray(s.trayIDs())
	}
}

// trayView draws the tray in the desk lane, under where the desk rests and
// as wide, in the window h tall.
func (s *State) trayView(c *ui.Ctx, semantic theme.Theme, h, k float32, hidden, animate bool) {
	if s.Library == nil {
		return
	}
	held, ids := s.lane.held, s.trayIDs()
	desk := s.lane.preview
	top := desk.Y + desk.H + 48*k
	sh := shelf{
		key: "tray", name: locales.Tray(), icon: components.IconTray, label: locales.SheetsInTray(), count: len(held), right: true,
		width: desk.W, top: top, most: h - top - 24*k, fixed: true, inset: true, takes: takes{sheets: true},
		drop: func(dropped shellDrag) {
			if d, isSheet := dropped.(sheetDrag); isSheet && !d.tray {
				in := s.carried(d)
				s.field.picked = nil
				s.toTray(in)
			}
		},
	}
	if len(held) > 0 {
		sh.drag = trayDrag{}
		sh.menu = func(m *components.Menu) {
			s.sheetsMenu(ids, func() { s.outOfTray(ids) })(m)
			m.Separator()
			components.MenuItem(m.Item(locales.EmptyTray(), func() { s.outOfTray(ids) }), components.IconTray)
		}
	}
	inner := max(0, desk.W-2*10*k-12*k)
	cols := max(1, min(2, int((inner+8*k)/(180*k+8*k))))
	s.shelfView(c, semantic, sh, &s.lane.tray, k, hidden, animate, func(outCh ui.Channel) {
		for at := 0; at < len(held); at += cols {
			ui.Key(c, at, func() {
				ui.Row(c).W(ui.Pct(1)).Gap(8 * k).Align(ui.AlignStart, ui.AlignStretch).Body(func() {
					cardW := max(0, (inner-float32(cols-1)*8*k)/float32(cols))
					for _, sheet := range held[at:min(at+cols, len(held))] {
						s.trayCard(c, semantic, sheet, cardW, outCh, k, animate)
					}
				})
			})
		}
	}, func(outCh ui.Channel) {
		if len(held) == 0 {
			ui.Col(c).W(ui.Pct(1)).H(ui.Flex(1)).Justify(ui.AlignCenter).Align(ui.AlignCenter, ui.AlignCenter).Body(func() {
				shelfHint(c, semantic, locales.TrayHint(), true, 0, outCh, k, animate)
			})
		}
	})
}

func (s *State) trayCard(c *ui.Ctx, semantic theme.Theme, sh SheetItem, width float32, outCh ui.Channel, k float32, animate bool) {
	renderCard := func(c *ui.Ctx, btn ui.Node) {
		btn.W(ui.Px(width)).Shrink(0).PadXY(12*k, 10*k).Gap(4*k).
			Align(ui.AlignStart, ui.AlignStart).Radius(8*k).PreserveFocus().Cursor(input.CursorPointer).
			Access(ui.Access{Role: input.RoleButton, Label: sheetTitle(sh), Actions: input.ActionPress}).
			OnClick(func(ev *ui.InputEvent) {
				s.Library.OpenSheet(sh.ID, ev != nil && (ev.Mods&input.ModAlt) != 0)
				s.ShowDesk()
			}).
			Bg(semantic.Surface.Page).
			Border(ui.Border{Width: 1, Color: semantic.Border.Variant}).
			Interactive(ui.Interactive{
				Hover: ui.Visual{}.
					Bg(components.Blend(semantic.Surface.Page, semantic.GhostElement.Hover, 1)).
					Border(ui.Border{Width: 1, Color: semantic.Border.Default}),
				Spring: components.HoverInSpring(animate),
			})
		dragging := s.dragFrom(c, btn, sheetDrag{id: sh.ID, tray: true})
		btn.Body(func() {
			col := ui.Col(c).W(ui.Pct(1)).Gap(4 * k)
			if dragging {
				col.Opacity(1)
			} else {
				col.Bind().Opacity(outCh)
			}
			col.Body(func() {
				components.Label(c, sheetTitle(sh), theme.TextSmall, semantic.Text.Default).MaxLines(1)
				if sh.Excerpt != "" {
					components.Label(c, sh.Excerpt, theme.TextXSmall, semantic.Text.Muted).MaxLines(2)
				}
				if sh.Words > 0 {
					components.TabularLabel(c, locales.WordsCount(sh.Words, thousands(sh.Words)), theme.TextXSmall, semantic.Text.Muted).MaxLines(1)
				}
			})
		})
	}
	ui.Key(c, sh.ID, func() {
		components.AttachContextMenu(c, semantic, sheetTitle(sh), func(m *components.Menu) {
			s.sheetMenu(sh.ID, sh.Pinned, false)(m)
			m.Separator()
			components.MenuItem(m.Item(locales.PutBack(), func() { s.outOfTray([]string{sh.ID}) }), components.IconUndo)
		}, renderCard, passiveContextMenuOpts())
	})
}

func (s *State) sheetsMenu(ids []string, done func()) func(*components.Menu) {
	return func(m *components.Menu) {
		n := len(ids)
		components.MenuItem(m.Item(locales.OpenSheets(n), func() {
			for _, sh := range ids {
				s.Library.OpenSheet(sh, true)
			}
			done()
			s.ShowDesk()
		}), components.IconFileText)
		m.Separator()
		s.moveMenu(m, func(group string) {
			s.moveSheets(ids, group)
			done()
		}, "")
		m.Separator()
		components.MenuItem(m.Item(locales.MoveSheetsToTrash(n), func() {
			s.trashSheets(ids)
			done()
		}), components.IconTrash)
	}
}
