package shell

import (
	"slices"

	"github.com/caelyreth/incipit/internal/text/query"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
)

func filing(g GroupItem) takes {
	return takes{sheets: true, groups: !g.Inbox}
}

// fileInto files what was dropped on g in it: the sheets it carries, out
// of the tray if they came from it, or a group.
func (s *State) fileInto(g GroupItem, dropped shellDrag) {
	switch d := dropped.(type) {
	case sheetDrag, trayDrag:
		s.moveSheets(s.carried(d), g.ID)
		s.delivered(d)
	case groupDrag:
		if d.id != g.ID {
			s.moveGroup(d.id, g.ID)
		}
	}
}

// entryRow is a sheet in a block, in full, as the sheet list showed it:
// pressed it opens on the desk, with Option alongside the sheets open;
// Cmd or Shift selects it (picks.go), and a menu on it, selected with
// others, is for the selection.

func deleteKey(id string) string { return "delete-" + id }

// groupMenu is the menu of the group g, its colors in semantic's hues.
func (s *State) groupMenu(semantic theme.Theme, g GroupItem, trashed bool) func(*components.Menu) {
	return func(m *components.Menu) {
		if trashed {
			components.MenuItem(m.Item(locales.PutBack(), func() { s.restoreGroup(g) }), components.IconUndo)
			m.Separator()
			components.MenuItem(m.Item(deleteGroupLabel(g), func() { s.arm(deleteKey("group:" + g.ID)) }), components.IconTrash).Danger()
			return
		}
		if !g.Smart() {
			components.MenuItem(m.Item(locales.NewSheet(), func() {
				s.Library.NewSheet(g.ID, Last)
				s.ShowDesk()
			}), components.IconNewSheet)
		}
		s.verbItem(m, verbExport, locales.ExportEllipsis(), components.IconExport, true, func() { s.Library.Export("group:" + g.ID) })
		if g.Inbox {
			return
		}
		if !g.Smart() {
			components.MenuItem(m.Item(locales.NewGroupInside(), func() { s.newGroup(g.ID) }), components.IconNewGroup)
		}
		m.Separator()
		s.pinItem(m, "group:"+g.ID, g.Pinned)
		s.keepItem(m, g)
		if !g.Smart() {
			s.verbItem(m, VerbRename, locales.RenameEllipsis(), components.IconPen, true, func() { s.startRename(g.ID) })
		}
		// Its colors stand in a row of swatches, each a disc of its hue.
		components.MenuItem(m.Palette(locales.Color(), func(m *components.Menu) {
			for color := TintMoonveil; color < TintHalo+len(theme.AllAccents); color++ {
				color := color
				m.Item(tintName(color), func() {
					s.styleGroup(g, g.Icon, color)
				}).Swatch(tintInk(semantic, color)).Radio(g.Color == color)
			}
		}), components.IconPalette)
		s.moveMenu(m, func(target string) { s.moveGroup(g.ID, target) }, g.ID)
		m.Separator()
		s.verbItem(m, VerbTrash, trashGroupLabel(g), components.IconTrash, true, func() { s.trashGroup(g) })
	}
}

// pinItem is the menu's Pin, or Unpin, of the object id, which then
// stands where its pin puts it, brought into view.
func (s *State) pinItem(m *components.Menu, id string, pinned bool) {
	s.verbItem(m, VerbPin, map[bool]string{true: locales.Unpin(), false: locales.Pin()}[pinned], components.IconPin, true, func() { s.pin(id, !pinned) })
}

// sheetMenu is the menu of the sheet id, pinned or not. It holds the sheet
// by its id alone: a row's menu is made at every frame it is drawn, and
// what the menu does reads the sheet as it is once chosen.
func (s *State) sheetMenu(id string, pinned, trashed bool) func(*components.Menu) {
	return func(m *components.Menu) {
		if trashed {
			s.verbItem(m, VerbTrash, locales.PutBack(), components.IconUndo, true, func() { s.restoreSheets([]string{id}) })
			s.verbItem(m, verbInfo, locales.CommandSheetInfo(), components.IconInfo, true, func() { s.ShowInfo(id) })
			m.Separator()
			components.MenuItem(m.Item(locales.DeleteImmediately(), func() { s.arm(deleteKey("sheet:" + id)) }), components.IconTrash).Danger()
			return
		}
		components.MenuItem(m.Item(locales.Open(), func() {
			s.Library.OpenSheet(id, false)
			s.ShowDesk()
		}), components.IconFileText)
		components.MenuItem(m.Item(locales.OpenAlongside(), func() {
			s.Library.OpenSheet(id, true)
			s.ShowDesk()
		}), components.IconColumns)
		if g := s.Library.SheetGroup(id); g != "" && g != s.scope() {
			components.MenuItem(m.Item(locales.ShowInGroup(), func() { s.showInGroup(id) }), components.IconFolderSearch)
		}
		m.Separator()
		s.verbItem(m, VerbDuplicate, locales.Duplicate(), components.IconDuplicate, true, func() { s.duplicate([]string{id}) })
		s.pinItem(m, "sheet:"+id, pinned)
		s.moveMenu(m, func(group string) { s.moveSheets([]string{id}, group) }, "")
		s.verbItem(m, verbExport, locales.ExportEllipsis(), components.IconExport, true, func() { s.Library.Export("sheet:" + id) })
		s.verbItem(m, verbInfo, locales.CommandSheetInfo(), components.IconInfo, true, func() { s.ShowInfo(id) })
		m.Separator()
		s.verbItem(m, VerbTrash, locales.MoveToTrash(), components.IconTrash, true, func() { s.trashSheets([]string{id}) })
	}
}

// showInGroup goes to the field in the group the sheet is filed in, the
// sheet brought into view and marked: where a sheet found is kept.
func (s *State) showInGroup(sheet string) {
	g, ok := s.groupOf(sheet)
	if !ok {
		return
	}
	s.ShowField()
	s.field.picked = nil
	s.SetFieldQuery((&query.Condition{Key: mustKey("in"), Value: g.Name}).String())
	if g.Inbox {
		s.SetFieldQuery("")
	}
	s.arrive("sheet:" + sheet)
}

// deskMenu is the menu of an open sheet's head: what is done to it as it
// stands on the desk.
func (s *State) deskMenu(page Page) func(*components.Menu) {
	return func(m *components.Menu) {
		key := func(it *components.MenuEntry, id string) *components.MenuEntry {
			if s.KeyOf != nil {
				if mods, k, ok := s.KeyOf(id); ok {
					it.Shortcut(mods, k)
				}
			}
			return it
		}
		key(components.MenuItem(m.Item(locales.SplitSheet(), func() { s.SplitColumn(page.Column) }), components.IconColumns), "page.split")
		m.Separator()
		key(components.MenuItem(m.Item(locales.CloseSheet(), func() { s.CloseColumn(page.Column) }), components.IconClose), "page.close")
		key(m.Item(locales.CloseOtherSheets(), func() { s.closeOthers(page.Column) }), "page.close-others").Disabled(len(s.Open) < 2)
		m.Separator()
		components.MenuItem(m.Item(locales.ShowInGroup(), func() { s.showInGroup(page.ID) }), components.IconFolderSearch)
		if s.Library != nil {
			components.MenuItem(m.Item(locales.Duplicate(), func() { s.duplicate([]string{page.ID}) }), components.IconDuplicate)
			// Their keys act on the sheet in front, so only that one's
			// menu shows them.
			export := components.MenuItem(m.Item(locales.ExportEllipsis(), func() { s.Library.Export("sheet:" + page.ID) }), components.IconExport)
			info := components.MenuItem(m.Item(locales.CommandSheetInfo(), func() { s.ShowInfo(page.ID) }), components.IconInfo)
			if page.Column == s.ActiveColumn {
				key(export, verbExport)
				key(info, verbInfo)
			}
			m.Separator()
			components.MenuItem(m.Item(locales.MoveToTrash(), func() { s.trashSheets([]string{page.ID}) }), components.IconTrash)
		}
	}
}

// closeOthers closes every column but keep.
func (s *State) closeOthers(keep string) {
	for _, page := range slices.Clone(s.Open) {
		if page.Column != keep {
			s.CloseColumn(page.Column)
		}
	}
}

// CloseOthers closes every column but the one in front.
func (s *State) CloseOthers() { s.closeOthers(s.ActiveColumn) }
