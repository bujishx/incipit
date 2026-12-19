package shell

import (
	"fmt"
	"slices"
	"strings"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/page"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch/gfx/text"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

// view is what a block holds: a group's head and rows, taking sheets and
// groups dropped on it.
func (b block) view(s *State, c *ui.Ctx, semantic theme.Theme, box ui.Handle, fr stageFrame, sh shape, current bool, m blockMetrics, animate bool) {
	if b.divider || b.section != "" {
		s.dividerView(c, semantic, b, box, fr, m, animate)
		return
	}
	// Its rows come and go as what it holds changes, sheets made, trashed
	// or brought back, the rest making room: those pushed past its room
	// go into its count, and those it has room for again come out of it.
	box.Gap(m.headGap).Body(func() {
		if !b.single && !b.create {
			s.blockHead(c, semantic, b, fr, m, animate)
		}
		cardRows(c, sh, m, func(r row) {
			switch {
			case r.group != nil:
				s.groupRow(c, semantic, *r.group, fr, m, animate)
			case r.entry != nil:
				s.entryRow(c, semantic, *r.entry, b.trashed, r.h, b.single, m, animate)
			case r.create:
				g := *b.group
				components.CreateArea{Key: "create", Label: locales.NewSheetArea(), Text: locales.NewSheetAreaText(), Animate: animate, Action: func() {
					s.Library.NewSheet(g.ID, Last)
					s.ShowDesk()
				}}.View(c, semantic).H(ui.Px(r.h)).LayoutTransition(ui.LayoutTransitionOpts{Key: shellFLIPKey("create-" + g.ID), Position: true, Spring: listSpring(animate)})
			default:
				s.moreRow(c, semantic, b, sh.more, fr, m, animate)
			}
		})
	})
}

// dividerView is a list's divider: a group's head across the list, as the
// head of its card does, or a sort's step, named.
func (s *State) dividerView(c *ui.Ctx, semantic theme.Theme, b block, box ui.Handle, fr stageFrame, m blockMetrics, animate bool) {
	// Its head alone, standing where a card's words do.
	over := m
	box.PadAll(0).Body(func() {
		ui.Row(c).W(ui.Pct(1)).PadXY(m.pad, 0).Shrink(0).Body(func() {
			if b.section != "" {
				ui.Row(c).H(ui.Px(over.head)).PadXY(8*m.k, 0).Align(ui.AlignStart, ui.AlignCenter).Body(func() {
					components.CenteredLabel(c, b.section, theme.TextLarge, semantic.Text.Heading)
				})
			} else {
				s.blockHead(c, semantic, b, fr, over, animate)
			}
		})
	})
}

func (b block) name() string {
	if b.group != nil {
		return b.group.Title()
	}
	return locales.Trash()
}

// blockHead is a block's head: its group's icon, the groups it is in from
// the one the query is in, its name and count, pressed to go into it.
func (s *State) blockHead(c *ui.Ctx, semantic theme.Theme, b block, fr stageFrame, m blockMetrics, animate bool) {
	ui.Row(c).H(ui.Px(m.head)).W(ui.Pct(1)).Align(ui.AlignStart, ui.AlignCenter).Gap(4 * m.k).Shrink(0).Body(func() {
		g := b.group
		icon, ink := components.IconTrash, semantic.Icon.Muted
		if g != nil {
			icon = groupIcon(*g)
			ink = groupInk(semantic, *g, ink)
		}
		buildHead := func(c *ui.Ctx, head ui.Handle) {
			head = head.W(ui.Pct(1)).H(ui.Pct(1)).PadXY(8*m.k, 0).Gap(8*m.k).
				Align(ui.AlignStart, ui.AlignCenter).Radius(8 * m.k).PreserveFocus().
				Access(ui.Access{Role: input.RoleButton, Label: b.name(), Actions: input.ActionPress})
			if g == nil {
				head = head.Bg(semantic.GhostElement.Background).
					Interactive(ui.Style{}.Bg(semantic.GhostElement.Hover), components.HoverInSpring(animate))
			} else {
				id := "group:" + g.ID
				s.rowFill(c, semantic, head, id, animate)
				if !b.trashed && !g.Inbox && s.field.renaming != g.ID {
					s.dragFrom(c, head, groupDrag{id: g.ID})
				}
				if !b.trashed && !g.Smart() {
					gg := *g
					over := s.dropOn(c, semantic, head, filing(gg), animate, func(dropped shellDrag) {
						s.fileInto(gg, dropped)
					})
					s.springLoad(c, id, gg, over, fr.Rect)
				}
				if s.field.renaming != g.ID && !b.trashed {
					gg := *g
					head = head.Cursor(input.CursorPointer).OnClick(func(ev *ui.InputEvent) {
						if !s.pickRow(id, ev.Mods) {
							s.into(gg, fr.Rect)
						}
					})
				}
			}
			head.Body(func() {
				components.Icon(c, icon.SVG(), 15*m.k, ink).Shrink(0)
				if g != nil && s.field.renaming == g.ID {
					s.renameInput(c, semantic, *g)
					return
				}
				components.BaselineRow(c).W(ui.Flex(1)).MinW(ui.Px(0)).Gap(8 * m.k).Body(func() {
					ui.Row(c).W(ui.Flex(1)).MinW(ui.Px(0)).Gap(4*m.k).Align(ui.AlignStart, ui.AlignBaseline).Body(func() {
						if len(b.path) > 0 {
							components.Label(c, strings.Join(b.path, " › ")+" ›", theme.TextDefault, semantic.Text.Muted).MinW(ui.Px(0)).MaxLines(1)
						}
						components.Label(c, b.name(), theme.TextDefault, semantic.Text.Heading).Shrink(0).MaxW(ui.Pct(1)).MaxLines(1)
					})
					if g != nil {
						components.TabularLabel(c, thousands(g.Count), theme.TextXSmall, semantic.Text.Muted).
							MaxLines(1).Shrink(0)
					}
				})
				if g != nil {
					taskRing(c, semantic, g.Tasks, m)
				}
				if g != nil && g.Listed {
					listBadge(c, semantic, m)
				}
				if g != nil && g.Pinned {
					pinBadge(c, semantic, m)
				}
			})
		}
		if g != nil {
			id := "group:" + g.ID
			components.AttachContextMenu(c, semantic, b.name(), s.rowMenu(id, s.groupMenu(semantic, *g, b.trashed)), func(c *ui.Ctx, wrap ui.Handle) {
				wrap.W(ui.Flex(1)).MinW(ui.Px(0)).H(ui.Pct(1)).Body(func() {
					buildHead(c, ui.Row(c))
				})
			}, passiveContextMenuOpts())
		} else {
			buildHead(c, ui.Row(c).W(ui.Flex(1)).MinW(ui.Px(0)))
		}
		if g != nil && b.trashed && s.armed(c, deleteKey("group:"+g.ID)) {
			s.confirmButton(c, semantic, deleteKey("group:"+g.ID), "", locales.Delete(), animate, func() { s.Library.DeleteGroup(g.ID) })
		}
	})
}

// badge is a small mark on a row, a line of the smallest text tall, in a
// family's color with the dark ink: an icon, and what it counts if it
// does. Badges say what a row is beside what it shows: pinned, open on
// the desk.
func badge(c *ui.Ctx, semantic theme.Theme, key, label string, family theme.Accent, icon components.IconName, text string, m blockMetrics) {
	line := theme.TextXSmall.LineHeight(m.scale)
	ink := semantic.Accent.OnAccent
	ui.Key(c, key, func() {
		row := ui.Row(c).H(ui.Px(line)).MinW(ui.Px(line)).Shrink(0).Gap(3*m.k).Radius(line/2).
			Align(ui.AlignCenter, ui.AlignCenter).Bg(semantic.Families[family].Foreground).
			PassThrough().Access(ui.Access{Label: label})
		if text != "" {
			row = row.PadXY(5*m.k, 0)
		}
		row.Body(func() {
			components.Icon(c, icon.SVG(), line*0.7, ink)
			if text != "" {
				components.TabularCenteredLabel(c, text, theme.TextXSmall, ink).MaxLines(1)
			}
		})
	})
}

// pinBadge says a group or sheet is pinned: a thumbtack on Remnant.
func pinBadge(c *ui.Ctx, semantic theme.Theme, m blockMetrics) {
	badge(c, semantic, "pin-badge", locales.Pinned(), theme.Remnant, components.IconPin, "", m)
}

// taskRing is how far a sheet's or a group's tasks are done, as a ring
// that fills as they are, a line of the smallest text across, checked once
// all are; nothing where there are none. Its count is a hint, the pointer
// resting on it, so the card stays as quiet as the ring.
func taskRing(c *ui.Ctx, semantic theme.Theme, t Tasks, m blockMetrics) {
	if t.All() == 0 {
		return
	}
	line := theme.TextXSmall.LineHeight(m.scale)
	label := locales.TasksDone(fmt.Sprint(t.Done), fmt.Sprint(t.All()))
	ring := components.ProgressRing(c, "task-ring", line*0.8, 2*m.k, float32(t.Done)/float32(t.All()),
		semantic.Border.Default, semantic.Accent.Foreground, label)
	components.Hint(c, semantic, ring, locales.TasksDoneHint(fmt.Sprint(t.Done), fmt.Sprint(t.All())), "", components.HintAbove)
}

// listBadge says a group is kept shown as a list: what is kept is said
// where it is kept, so turning the view in it is never a guess at what
// lasts.
func listBadge(c *ui.Ctx, semantic theme.Theme, m blockMetrics) {
	badge(c, semantic, "list-badge", locales.AlwaysShownAsList(), theme.Unripe, components.IconList, "", m)
}

// rowFill is a row's ground: the selection's where the keys are on it,
// the picked fill where it is selected, a step of the ink under the
// pointer, the accent's tint a moment as it arrives; and pressed, it
// gives a little. A sheet open on the desk is never a fill, which would
// read as a hover left behind, but its strip (openMark). It keeps where
// the row stands, for the arrows (keys.go).
func (s *State) rowFill(c *ui.Ctx, semantic theme.Theme, el ui.Handle, id string, animate bool) {
	base, hover, hasHover := semantic.GhostElement.Background, semantic.GhostElement.Hover, true
	selection := components.NavigationSelection(c, semantic)
	switch {
	case s.isPicked(id):
		base, hover, hasHover = selection.Picked, selection.PickedHover, true
	case s.field.chosen == id:
		base, hasHover = selection.Fill, false
	}
	arrival := s.arrivalAt(id, s.frameNow(c))
	focused := ui.Use(c, func() *ui.State[bool] { return ui.NewState(false) })
	pressed := ui.Use(c, func() *ui.State[bool] { return ui.NewState(false) })
	bdr := ui.Border{}
	if focused.Get(c) {
		bdr = ui.Border{Width: 1, Color: semantic.Border.Focused}
	}
	el = el.Bg(components.Blend(base, semantic.Accent.Tint, arrival)).
		TransformOrigin(0.5, 0.5).
		Border(bdr).
		OnFocus(func(visible bool) { focused.Set(visible) }).
		OnBlur(func() { focused.Set(false) }).
		Input(ui.Input{
			OnPointerDown:   func(*ui.InputEvent) { pressed.Set(true) },
			OnPointerUp:     func(*ui.InputEvent) { pressed.Set(false) },
			OnPointerCancel: func(*ui.InputEvent) { pressed.Set(false) },
		})
	if pressed.Get(c) {
		el = el.Opacity(0.85)
	}
	if hasHover {
		el.Interactive(ui.Style{}.Bg(components.Blend(hover, semantic.Accent.Tint, arrival)), components.HoverInSpring(animate))
	}
	s.rowPlace(c, el, id)
}

// groupRow is a group inside a block: pressed, the query goes into it.
func (s *State) groupRow(c *ui.Ctx, semantic theme.Theme, g GroupItem, fr stageFrame, m blockMetrics, animate bool) {
	id := "group:" + g.ID
	ui.Key(c, id, func() {
		components.AttachContextMenu(c, semantic, g.Title(), s.rowMenu(id, s.groupMenu(semantic, g, false)), func(c *ui.Ctx, wrap ui.Handle) {
			rowWrap := wrap.W(ui.Pct(1)).H(ui.Px(m.groupRow))
			if animate {
				rowWrap = rowWrap.LayoutTransition(ui.LayoutTransitionOpts{Key: shellFLIPKey("group-" + g.ID), Position: true, Spring: listSpring(animate)})
			}
			rowWrap.Body(func() {
				btn := ui.Row(c).Fill().PadXY(rowPad(m.scale), 0).
					Gap(8*m.k).Align(ui.AlignStart, ui.AlignCenter).Radius(theme.DefaultControls.Scaled(m.scale).Radius).
					PreserveFocus().
					Access(ui.Access{Role: input.RoleButton, Label: g.Title(), Actions: input.ActionPress})
				if s.field.renaming != g.ID {
					btn = btn.Cursor(input.CursorPointer).OnClick(func(ev *ui.InputEvent) {
						if !s.pickRow(id, ev.Mods) {
							s.into(g, fr.Rect)
						}
					})
				}
				s.rowFill(c, semantic, btn, id, animate)
				// What is dropped on the row is filed in its group, not in the block's,
				// and held there it goes into it.
				over := s.dropOn(c, semantic, btn, filing(g), animate, func(dropped shellDrag) {
					s.fileInto(g, dropped)
				})
				s.springLoad(c, id, g, over, fr.Rect)
				if !g.Inbox && s.field.renaming != g.ID {
					s.dragFrom(c, btn, groupDrag{id: g.ID})
				}
				ink := groupInk(semantic, g, semantic.Icon.Muted)
				btn.Body(func() {
					components.Icon(c, groupIcon(g).SVG(), 14*m.k, ink).Shrink(0)
					if s.field.renaming == g.ID {
						s.renameInputStyled(c, semantic, g, theme.TextSmall.Size(s.Settings.UIFontSize), semantic.Text.Default)
						return
					}
					components.BaselineRow(c).W(ui.Flex(1)).MinW(ui.Px(0)).Gap(8 * m.k).Body(func() {
						components.Label(c, g.Title(), theme.TextSmall, semantic.Text.Default).W(ui.Flex(1)).MinW(ui.Px(0)).MaxLines(1)
						components.TabularLabel(c, thousands(g.Count), theme.TextXSmall, semantic.Text.Muted).MaxLines(1).Shrink(0)
					})
					taskRing(c, semantic, g.Tasks, m)
					if g.Listed {
						listBadge(c, semantic, m)
					}
					if g.Pinned {
						pinBadge(c, semantic, m)
					}
				})
			})
		}, passiveContextMenuOpts())
	})
}

// filing is what g takes to be filed in it: sheets, the tray, and groups
// but in the Inbox.
func (s *State) entryRow(c *ui.Ctx, semantic theme.Theme, e entry, trashed bool, h float32, single bool, m blockMetrics, animate bool) {
	sh := e.sheet
	id := "sheet:" + sh.ID
	pad, gap := rowPad(m.scale), rowGap(m.scale)
	confirming := trashed && s.armed(c, deleteKey(id))
	front := sh.ID == s.ActivePage
	var accStates input.AccessStates
	if front {
		accStates |= input.AccessSelected
	}
	ui.Key(c, id, func() {
		components.AttachContextMenu(c, semantic, sheetTitle(sh), s.rowMenu(id, s.sheetMenu(sh.ID, sh.Pinned, trashed)), func(c *ui.Ctx, wrap ui.Handle) {
			entryWrap := wrap.W(ui.Pct(1)).H(ui.Px(h)).Shrink(0).Align(ui.AlignStart, ui.AlignStart)
			if animate {
				entryWrap = entryWrap.LayoutTransition(ui.LayoutTransitionOpts{Key: shellFLIPKey("entry-" + sh.ID), Position: true, Spring: listSpring(animate)})
			}
			entryWrap.Body(func() {
				btn := ui.Row(c).W(ui.Pct(1)).H(ui.Px(h)).Shrink(0).PadAll(pad).
					Align(ui.AlignStart, ui.AlignStart).Radius(theme.DefaultControls.Scaled(m.scale).Radius).
					PreserveFocus().Cursor(input.CursorPointer).
					Access(ui.Access{
						Role:    input.RoleButton,
						Label:   sheetTitle(sh),
						States:  accStates,
						Actions: input.ActionPress,
					})
				s.rowFill(c, semantic, btn, id, animate)
				// Dragged, a sheet that is a card of its own goes as the card, on the
				// card's ground, what it leaves standing dimmed in its place; a row of
				// a group's card is a chip of its title alone.
				dragged := !trashed && s.dragFrom(c, btn, sheetDrag{id: sh.ID})
				// Selected with the one dragged, it goes too, and dims as it does.
				if d, ok := s.field.drag.(sheetDrag); ok && !dragged && d.id != sh.ID && slices.Contains(s.carried(d), sh.ID) {
					btn = btn.Opacity(0.4)
				}
				switch {
				case dragged && single:
					btn = btn.Bg(semantic.Surface.Page).Border(ui.Border{Width: 1, Color: semantic.Border.Variant}).Radius(12 * m.k)
				case dragged:
					// Its title line tall, the rest of its place kept below it, so
					// nothing around it moves.
					chip := components.Around(theme.TextSmall.LineHeight(m.scale), pad)
					btn = btn.H(ui.Px(chip)).Bg(semantic.Surface.Elevated).Border(ui.Border{Width: components.Rim, Color: semantic.Border.Default})
				}
				if !confirming {
					btn = btn.OnClick(func(ev *ui.InputEvent) {
						if !s.pickRow(id, ev.Mods) {
							s.activate(id, ev.Mods&input.ModAlt != 0)
						}
					}).OnKeyDown(func(ev *ui.InputEvent) {
						if ev.Key == input.KeyEnter && (ev.Mods&shortcutModMask) == 0 {
							s.activate(id, false)
							ev.StopPropagation()
						}
					})
				}
				lines := 2
				if single {
					lines = 4
				}
				title := semantic.Text.Default
				if front || s.isPicked(id) {
					title = semantic.Text.Heading
				}
				btn.Body(func() {
					if dragged {
						dragCount(c, semantic, len(s.carried(sheetDrag{id: sh.ID})), m)
					}
					at := s.deskPlace(sh.ID)
					if at > 0 {
						openMark(c, semantic, h, m)
					}
					if at > 0 || sh.Pinned || sh.Tasks.All() > 0 {
						ui.Row(c).Float().InsetRight(pad).InsetBottom(pad).Gap(4*m.k).Align(ui.AlignStart, ui.AlignCenter).Body(func() {
							taskRing(c, semantic, sh.Tasks, m)
							if sh.Pinned {
								pinBadge(c, semantic, m)
							}
							if at > 0 {
								badge(c, semantic, "open-badge", locales.OpenOnDesk(fmt.Sprint(at)), theme.Halo,
									components.IconDesk, fmt.Sprint(at), m)
							}
						})
					}
					ui.Col(c).W(ui.Flex(1)).MinW(ui.Px(0)).Gap(gap).Body(func() {
						if confirming {
							ui.Row(c).W(ui.Pct(1)).Align(ui.AlignStart, ui.AlignCenter).Gap(pad).Body(func() {
								components.CenteredLabel(c, sheetTitle(sh), theme.TextSmall, title).W(ui.Flex(1)).MinW(ui.Px(0))
								s.confirmButton(c, semantic, deleteKey(id), "", locales.Delete(), animate, func() { s.Library.DeleteSheet(sh.ID) })
							})
						} else {
							components.BaselineRow(c).W(ui.Pct(1)).Gap(pad).Body(func() {
								components.Label(c, sheetTitle(sh), theme.TextSmall, title).W(ui.Flex(1)).MinW(ui.Px(0)).MaxLines(1)
								if !sh.Updated.IsZero() {
									components.TabularLabel(c, when(sh.Updated, s.frameNow(c)), theme.TextXSmall, semantic.Text.Muted).
										MaxLines(1).Shrink(0)
								}
							})
						}
						// A chip is its title alone; a card goes whole.
						if dragged && !single {
							return
						}
						if body := entryBody(e); body != "" || sh.Picture != "" {
							ui.Row(c).W(ui.Pct(1)).Gap(pad).Align(ui.AlignStart, ui.AlignStart).Body(func() {
								if body != "" {
									components.Label(c, body, theme.TextXSmall, semantic.Text.Muted).W(ui.Flex(1)).MinW(ui.Px(0)).MaxLines(lines)
								} else {
									ui.Box(c).W(ui.Flex(1))
								}
								if sh.Picture != "" {
									s.thumbnail(c, semantic, sh.Picture, thumbSide(m, lines), m)
								}
							})
						}
						s.rowTags(c, semantic, sh.Tags, m)
						foot := words(sh.Words)
						if e.in != "" {
							foot = e.in + " · " + foot
						}
						components.TabularLabel(c, foot, theme.TextXSmall, semantic.Text.Muted).MaxLines(1).Opacity(0.7)
					})
				})
			})
		}, passiveContextMenuOpts())
	})
}

// dragCount marks what is dragged with how many sheets go with it, where
// more than one does: a round count in the accent on its corner, as a
// Mac's files dragged together are counted.
func dragCount(c *ui.Ctx, semantic theme.Theme, n int, m blockMetrics) {
	if n < 2 {
		return
	}
	line := theme.TextXSmall.LineHeight(m.scale)
	ui.Row(c).Float().InsetTop(-line/3).InsetRight(-line/3).H(ui.Px(line)).MinW(ui.Px(line)).
		PadXY(4*m.k, 0).Radius(line/2).Align(ui.AlignCenter, ui.AlignCenter).
		Bg(semantic.Accent.Foreground).PassThrough().Access(ui.Access{Label: locales.SheetsCount(n)}).Body(func() {
		components.TabularCenteredLabel(c, fmt.Sprint(n), theme.TextXSmall, semantic.Accent.OnAccent).MaxLines(1)
	})
}

// thumbnail is a sheet's first picture, side across, cropped to fill its
// rounded square: its place, inset, while it is read, and a muted mark
// where it cannot show.
func (s *State) thumbnail(c *ui.Ctx, semantic theme.Theme, media string, side float32, m blockMetrics) {
	var bitmap *page.DecodedImage
	shows := true
	if s.Thumbnail != nil {
		bitmap, shows = s.Thumbnail(media, s.frameNow(c))
	}
	frame := ui.Box(c).Size(ui.Px(side), ui.Px(side)).Shrink(0).Radius(6*m.k).Clip(ui.ClipRounded).
		Bg(semantic.Surface.Inset).Border(ui.Border{Width: components.Rim, Color: semantic.Border.Variant}).
		Align(ui.AlignCenter, ui.AlignCenter).PassThrough()
	frame.Body(func() {
		switch {
		case bitmap != nil:
			if img, ok := bitmap.HandleFor(c.Resources()); ok {
				inner := components.Within(side, 0)
				ui.Image(c, img, ui.ImageOpts{Fit: ui.ImageFitCover, Width: inner, Height: inner})
			}
		case !shows:
			components.Icon(c, components.IconImageOff.SVG(), side*0.4, semantic.Text.Muted)
		}
	})
}

// deskPlace is where the sheet id stands on the desk, counted from one as
// the desk's columns go, 0 where it is not open.
func (s *State) deskPlace(id string) int {
	for i, page := range s.Open {
		if page.ID == id {
			return i + 1
		}
	}
	return 0
}

// openMark marks a sheet's row h tall as open on the desk
// (field-and-desk.md §4.7.4): a strip in the accent along its leading
// edge, in the card's margin, as the sheet list's was; its badge, of the
// desk and the number for its column in Halo, stands at the foot's end.
func openMark(c *ui.Ctx, semantic theme.Theme, h float32, m blockMetrics) {
	thin, inset := 3*m.k, 6*m.k
	ui.Box(c).Float().Pos(-m.pad/2-thin/2, inset).Size(ui.Px(thin), ui.Px(h-2*inset)).Radius(thin / 2).
		Bg(semantic.Accent.Foreground).PassThrough()
}

// rowTags are a sheet's tags on one line, as many as fit, the rest
// counted.
func (s *State) rowTags(c *ui.Ctx, semantic theme.Theme, tags []string, m blockMetrics) {
	if len(tags) == 0 {
		return
	}
	pad, gap := theme.Space06.DIPs(m.scale), theme.Space06.DIPs(m.scale)
	style := text.Style{Family: theme.UIFontFamily, Size: theme.TextXSmall.Size(m.scale)}
	room := m.col - 2*rowPad(m.scale)
	chip := func(txt string) float32 {
		w, _ := measureText(c, 0, txt, style)
		return w + 2*pad
	}
	shown, used := 0, float32(0)
	for i, tag := range tags {
		w := chip("#" + tag)
		rest := float32(0)
		if i < len(tags)-1 {
			rest = gap + chip(fmt.Sprintf("+%d", len(tags)-i-1))
		}
		if used+w+rest > room && shown > 0 {
			break
		}
		used += w + gap
		shown++
	}
	ui.Row(c).W(ui.Pct(1)).H(ui.Px(tagsHeight(m.scale))).Gap(gap).Align(ui.AlignStart, ui.AlignCenter).
		PadXY(0, theme.Space04.DIPs(m.scale)).Clip(ui.ClipRect).Body(func() {
		for _, tag := range tags[:shown] {
			ui.Key(c, tag, func() {
				components.TagChip(c, "#"+tag, theme.TextXSmall, pad, room, semantic.Tag.Background, semantic.Tag.Foreground).Shrink(0)
			})
		}
		if hidden := len(tags) - shown; hidden > 0 {
			rest := strings.Join(tags[shown:], locales.ListSeparator())
			more := components.TagChip(c, fmt.Sprintf("+%d", hidden), theme.TextXSmall, pad, room, semantic.Tag.Background, semantic.Text.Muted).
				Shrink(0).Access(ui.Access{Label: rest})
			components.Hint(c, semantic, more, rest, "", components.HintAbove)
		}
	})
}

// moreRow says how many sheets a block leaves out; pressed, the query goes
// into its group, where it shows more.
func (s *State) moreRow(c *ui.Ctx, semantic theme.Theme, b block, more int, fr stageFrame, m blockMetrics, animate bool) {
	label := locales.More(thousands(more))
	moreID := "more"
	if b.group != nil {
		moreID = "more-" + b.group.ID
	}
	btn := ui.Row(c).W(ui.Pct(1)).H(ui.Px(m.groupRow)).PadXY(rowPad(m.scale), 0).
		Align(ui.AlignStart, ui.AlignCenter).Radius(theme.DefaultControls.Scaled(m.scale).Radius).
		PreserveFocus().Cursor(input.CursorPointer).
		Access(ui.Access{Role: input.RoleButton, Label: label, Actions: input.ActionPress})
	if animate {
		btn = btn.LayoutTransition(ui.LayoutTransitionOpts{Key: shellFLIPKey(moreID), Position: true, Spring: listSpring(animate)})
	}
	if b.group != nil {
		g := *b.group
		btn = btn.OnClick(func(*ui.InputEvent) { s.into(g, fr.Rect) })
	}
	s.rowFill(c, semantic, btn, "", animate)
	btn.Body(func() {
		components.TabularCenteredLabel(c, label, theme.TextXSmall, semantic.Text.Muted)
	})
}

func sheetTitle(sh SheetItem) string {
	if sh.Title == "" {
		return locales.Untitled()
	}
	return sh.Title
}

func (s *State) renameInput(c *ui.Ctx, semantic theme.Theme, g GroupItem) {
	s.renameInputStyled(c, semantic, g, theme.TextDefault.Size(s.Settings.UIFontSize), semantic.Text.Heading)
}

func (s *State) renameInputStyled(c *ui.Ctx, semantic theme.Theme, g GroupItem, fontSize float32, color ui.Color) {
	autoFocus := s.field.renameFocus
	s.field.renameFocus = false
	style := text.Style{
		Family: theme.UIFontFamily,
		Size:   fontSize,
	}
	h, action := inlineNameInput(c, semantic, "rename-"+g.ID, &s.field.renameName, style, color, locales.GroupName(), autoFocus)
	h.W(ui.Flex(1)).MinW(ui.Px(0))
	switch action {
	case nameCancel:
		s.field.renaming = ""
	case nameCommit:
		s.field.renaming = ""
		name := strings.TrimSpace(s.field.renameName)
		if name == "" || name == g.Name {
			return
		}
		s.renameGroup(g.ID, name)
	}
}
