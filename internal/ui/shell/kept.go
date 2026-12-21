package shell

import (
	"slices"
	"strings"

	"github.com/caelyreth/incipit/internal/text/query"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/gfx/svg"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

// The field lane stands at the window's left edge as the desk lane does
// at its right, as wide, so the field and its pill stand in the window's
// middle (field-and-desk.md §4.6). It holds what tunes the field: Home and
// the trash at its top, the queries kept, and the settings at its foot. The queries kept rest in a
// box half out of the window, its edge and the bookmarks standing out of
// it all that shows; the pointer on it, or a ribbon dragged to it, draws
// it out. A bookmark is a smart folder of the notebook's, the newest on
// top: pressed, its query becomes the pill's; its × or its menu deletes
// it, and its menu renames it. Dragged, it goes as its group does, and
// let go over another, it stands over or under it, as the half it was let
// go on says. Each is dyed at its making in the hue the
// others wear least, and keeps it. The query held stands on top as the
// bookmark it would be, drawn in dashes in the hue it would take; pressed,
// or a ribbon dropped on the box, it is kept. Bookmarks come in and go by
// folding open and shut, the box growing and shrinking with them. The lane
// goes aside with the field as the desk comes up.

// queryDrag is a condition dragged from its ribbon, to be kept as a bookmark.
type queryDrag struct{ text string }

func (queryDrag) shellDrag() {}

// bookmarks are the queries kept, the notebook's smart folders, the newest
// first: each is kept after the others.
func (s *State) bookmarks() []GroupItem {
	var out []GroupItem
	var walk func(parent string)
	walk = func(parent string) {
		if s.Library == nil {
			return
		}
		for _, g := range s.Library.Groups(parent) {
			switch {
			case g.Smart():
				out = append(out, g)
			case g.HasGroups:
				walk(g.ID)
			}
		}
	}
	walk("")
	slices.Reverse(out)
	return out
}

// saveQuery keeps text as a bookmark, named as its conditions and words
// say, dyed for good in the hue the next is given.
func (s *State) saveQuery(text string) {
	text = strings.TrimSpace(text)
	if text == "" || s.Library == nil {
		return
	}
	marks := s.bookmarks()
	for _, g := range marks {
		if sameQuery(g.Query, text) {
			return
		}
	}
	if id := s.Library.NewSmartGroup(queryName(text), text); id != "" {
		s.Library.StyleGroup(id, "", nextTint(marks))
	}
}

// nextTint is the hue a bookmark kept after marks, the newest first, is
// dyed in: the one they wear least, looking from the hue after the
// newest's, so that kept one after another they go round the hues.
func nextTint(marks []GroupItem) int {
	hues := len(theme.AllAccents)
	worn := make([]int, hues)
	from := 0
	for i, g := range marks {
		if g.Color < TintHalo || g.Color >= TintHalo+hues {
			continue
		}
		worn[g.Color-TintHalo]++
		if i == 0 {
			from = g.Color - TintHalo + 1
		}
	}
	least := from % hues
	for i := range hues {
		if h := (from + i) % hues; worn[h] < worn[least] {
			least = h
		}
	}
	return TintHalo + least
}

// queryName is a query said in words: its conditions' sentences, then its
// words quoted.
func queryName(text string) string {
	conds, words := splitQuery(text)
	parts := make([]string, 0, len(conds)+1)
	for _, c := range conds {
		if cond, ok := condition(c); ok {
			parts = append(parts, cond.Sentence())
		}
	}
	if w := strings.TrimSpace(words); w != "" {
		parts = append(parts, "“"+w+"”")
	}
	return strings.Join(parts, " · ")
}

// The kept box's measures at the reference type size.
const (
	// settingsSize is the settings button's width.
	settingsSize = 32
	// keptNotch is how deep a bookmark's tail is cut, and keptPull how much
	// further the one in use stands out than the others.
	keptNotch, keptPull = 6, 6
)

// fieldLaneView draws the field lane at the left of the window w by h, as
// look stands the field, and the kept box over it.
func (s *State) fieldLaneView(c *ui.Ctx, semantic theme.Theme, look stageLook, w, h float32, hidden, animate bool) {
	k := s.Settings.UIFontSize / theme.DefaultUIFontSize
	if hidden {
		return
	}
	size, mid := settingsSize*k, s.fieldMargin(w, h)/2
	inset := max(0, mid-size/2)
	barH := titleLine(c)
	homeTop := inset
	if c.Env().TitleBar.Left > 0 {
		homeTop = max(inset, barH+theme.DefaultLayout.ChromeGutter*k)
	}
	trashTop := homeTop + size + 8*k
	listTop := trashTop + size + 20*k
	buttonsFoot := listTop + 2*size
	laneW := max(s.laneRoom(), inset+size)
	lane := ui.Box(c).Absolute().InsetTop(0).InsetLeft(0).Size(ui.Px(laneW), ui.Px(h)).
		Access(ui.Access{Role: input.RoleGroup, Label: locales.FieldLane()})
	if look.Offset.X != 0 {
		lane.TranslateX(look.Offset.X)
	}
	lane.Body(func() {
		ui.Box(c).Absolute().InsetTop(0).InsetLeft(0).InsetRight(0).H(ui.Px(barH)).DragWindow()
		s.homeButton(c, semantic, inset, homeTop, size, animate)
		s.trashButton(c, semantic, inset, trashTop, size, k, animate)
		s.viewSwitch(c, semantic, size, animate).Absolute().InsetLeft(inset).InsetTop(listTop)
		s.settingsButton(c, semantic, size, animate).Absolute().InsetLeft(inset).InsetBottom(inset)
	})
	s.keptBox(c, semantic, look, h, k, buttonsFoot, hidden, animate)
	s.contentsRail(c, semantic, mid, buttonsFoot+16*k, s.field.kept.top-12*k, look.Offset.X, k, animate)
}

func (s *State) trashButton(c *ui.Ctx, semantic theme.Theme, x, y, size, k float32, animate bool) {
	shown := s.inTrash()
	t := takes{sheets: !shown, groups: !shown}
	reach := dropReach * k
	zone, near := s.reachFor(c, "trash-reach", t, s.trashDropped)
	if zone.Key() != 0 {
		zone.InsetLeft(x-reach).InsetTop(y-reach).Size(ui.Px(size+2*reach), ui.Px(size+2*reach))
	}
	label := locales.ShowTrash()
	if shown {
		label = locales.LeaveTrash()
	}
	ui.Key(c, "trash-scope", func() {
		components.AttachContextMenu(c, semantic, locales.Trash(), func(m *components.Menu) {
			s.verbItem(m, VerbShowTrash, label, components.IconTrash, true, s.toggleTrash)
			m.Separator()
			s.verbItem(m, VerbEmptyTrash, locales.EmptyTrashEllipsis(), components.IconTrash, s.Verb(VerbEmptyTrash).Enabled, func() { s.DoVerb(VerbEmptyTrash) })
		}, func(c *ui.Ctx, wrap ui.Node) {
			wrap.Absolute().InsetLeft(x).InsetTop(y).Body(func() {
				btn := laneCircleButton(c, semantic, "trash", components.IconTrash, label, locales.Trash(), s.binding(VerbShowTrash), shown, size, animate, s.toggleTrash)
				over := s.dragOn(c, btn, t, s.trashDropped)
				s.dropHighlight(c, semantic, btn, s.field.drag != nil && t.of(s.field.drag), over || near, animate)
			})
		}, passiveContextMenuOpts())
	})
}

func (s *State) homeButton(c *ui.Ctx, semantic theme.Theme, x, y, size float32, animate bool) {
	home := !s.inTrash() && !s.InSettings()
	ui.Key(c, "home-scope", func() {
		components.AttachContextMenu(c, semantic, locales.Home(), func(m *components.Menu) {
			s.verbItem(m, VerbHome, locales.Home(), components.IconHome, true, s.goHome)
			m.Separator()
			s.verbItem(m, VerbBack, locales.Back(), components.IconBack, s.canGo(-1), func() { s.goPlace(-1) })
			s.verbItem(m, VerbForward, locales.Forward(), components.IconChevronRight, s.canGo(1), func() { s.goPlace(1) })
		}, func(c *ui.Ctx, wrap ui.Node) {
			wrap.Absolute().InsetLeft(x).InsetTop(y).Body(func() {
				laneCircleButton(c, semantic, "home", components.IconHome, locales.Home(), locales.Home(), s.binding(VerbHome), home, size, animate, s.goHome)
			})
		}, passiveContextMenuOpts())
	})
}

// keptBox draws the shelf the queries kept rest in, h being the window's
// height, aligned at the foot of a lower-lane region so it grows upward
// while leaving the upper side lane blank: a query dragged to it is kept,
// and it stays out while a bookmark in it is renamed.
func (s *State) keptBox(c *ui.Ctx, semantic theme.Theme, look stageLook, h, k, buttonsFoot float32, hidden, animate bool) {
	marks := s.bookmarks()
	text := s.FieldQuery()
	// Only what finds sheets is kept: the trash and the settings are
	// places, not searches.
	keep := text != "" && s.mode() == modeLibrary && !s.inTrash() &&
		!slices.ContainsFunc(marks, func(g GroupItem) bool { return sameQuery(g.Query, text) })
	topClearance, bottomClearance := max(80*k, buttonsFoot+36*k), 88*k
	most := min(h*0.36, max(0, h-topClearance-bottomClearance))
	bottomY := max(topClearance+most, min(h*0.86, h-bottomClearance))
	sh := shelf{
		key: "kept", name: locales.Kept(), icon: components.IconBookmark, label: locales.KeptSearches(), count: len(marks), listing: true,
		width: shelfWidth * k, tail: shelfTail * k, top: bottomY, most: most, bottom: true, offset: look.Offset.X,
		takes: takes{queries: true},
		drop:  func(dropped shellDrag) { s.saveQuery(dropped.(queryDrag).text) },
		out:   slices.ContainsFunc(marks, func(g GroupItem) bool { return g.ID == s.field.renaming }),
		dwell: components.DwellOpen,
	}
	s.shelfView(c, semantic, sh, &s.field.kept, k, hidden, animate, func(outCh ui.Channel) {
		s.draftBookmark(c, semantic, keep, text, s.tintFamily(semantic, nextTint(marks)), outCh, k, animate)
		rows := s.keptRows(marks, animate)
		gone := map[string]bool{}
		for _, r := range rows {
			if s.bookmark(c, semantic, r, sameQuery(r.g.Query, text), outCh, k, animate) {
				gone[r.g.ID] = true
			}
		}
		s.field.keptRows = slices.DeleteFunc(rows, func(r keptRow) bool { return gone[r.g.ID] })
	}, func(outCh ui.Channel) {
		if len(marks) == 0 && !keep {
			shelfHint(c, semantic, locales.KeptHint(), false, shelfTail*k, outCh, k, animate)
		}
	})
}

// isBookmark reports whether the group id is a bookmark.
func (s *State) isBookmark(id string) bool {
	g, ok := s.Library.Group(id)
	return ok && g.Smart()
}

// placeBookmark stands the bookmark id over near in the box where above,
// else under it, to be undone. The box shows the newest on top, so over
// is after near among its parent's groups, and under before it.
func (s *State) placeBookmark(id, near string, above bool) {
	parent, to := s.groupPlace(near)
	if to == Last {
		return
	}
	if above {
		to++
	}
	if from, at := s.groupPlace(id); from == parent && at < to {
		to--
	}
	s.arrangeGroup(id, parent, to)
}

// keptRow is a bookmark as the box shows it, or one going, which folds
// shut where it stood.
type keptRow struct {
	g       GroupItem
	leaving bool
}

// keptRows are marks as the box shows them: those it showed and no longer
// holds stay, going, where they stood among them, so that those over one
// going come down as it folds shut, the box standing on its foot.
func (s *State) keptRows(marks []GroupItem, animate bool) []keptRow {
	at := map[string]int{}
	for i, g := range marks {
		at[g.ID] = i
	}
	var out []keptRow
	next := 0
	for _, r := range s.field.keptRows {
		if i, ok := at[r.g.ID]; ok {
			for ; next <= i; next++ {
				out = append(out, keptRow{g: marks[next]})
			}
		} else if animate {
			out = append(out, keptRow{g: r.g, leaving: true})
		}
	}
	for ; next < len(marks); next++ {
		out = append(out, keptRow{g: marks[next]})
	}
	return out
}

// bookmark is a kept query, a bookmark standing out of the box in its
// group's color: pressed, it is the pill's query; its × deletes it, and
// its menu renames or deletes it. The one the pill holds stands further
// out. Its words are shown as much as shown says, gone while the box
// rests. Going, it folds shut where it stands, taking its room with it, so
// that those over it come down as it does; it reports when it is shut.
func (s *State) bookmark(c *ui.Ctx, semantic theme.Theme, r keptRow, current bool, outCh ui.Channel, k float32, animate bool) bool {
	g, tail := r.g, shelfTail*k
	var leavingDone bool

	renderBm := func(c *ui.Ctx, wrap ui.Node) {
		hovered := ui.Use[bool](c)
		wrap.W(ui.Pct(1))
		wrap.Body(func() {
			ui.Scope(c, func(c *ui.Ctx) {
				btn := ui.Row(c).W(ui.Pct(1)).
					Pad(ui.Edge{Top: 7 * k, Right: tail + 14*k, Bottom: 7 * k, Left: 10 * k}).Gap(8 * k).
					Align(ui.AlignStart, ui.AlignCenter).Cursor(input.CursorPointer).
					OnHover(s.hoverSetter(hovered)).
					Access(ui.Access{Role: input.RoleButton, Label: g.Name, Actions: input.ActionPress})
				place := 0
				stayingCh := springHandle(c, btn, "staying", boolFloat(!r.leaving), components.MotionPanel, animate)
				if r.leaving {
					staying := stayingCh.Observe(c)
					if stayingCh.Active(c) {
						ui.OnSettle(c, stayingCh, func() { s.markDirty() })
					}
					h := s.field.keptH[g.ID]
					btn.H(ui.Px(h*staying)).Pad(ui.Edge{Top: 7*k*staying - 6*k*(1-staying), Right: tail + 14*k, Bottom: 7 * k * staying, Left: 10 * k}).
						Clip(ui.ClipRect).PassThrough().Disabled(true).Opacity(staying)
					if staying < 0.01 {
						leavingDone = true
						return
					}
				} else {
					btn.OnLayout(func(b, _ geom.RectF) {
						if b.H > 0 {
							if s.field.keptH == nil {
								s.field.keptH = map[string]float32{}
							}
							s.field.keptH[g.ID] = float32(b.H)
						}
					})
				}
				hoverCh := hoverHandle(c, btn, *hovered, animate)
				f := s.tintFamily(semantic, g.Color)
				pulledCh := springHandle(c, btn, "pulled", boolFloat(current), components.MotionPanel, animate)
				mark := semantic.Accent.Foreground
				if !r.leaving && s.field.renaming != g.ID {
					s.dragFrom(c, btn, groupDrag{id: g.ID})
				}
				if s.field.renaming != g.ID {
					btn.OnClick(func(*ui.InputEvent) {
						s.SetFieldQuery(g.Query)
						s.field.next = change{depth: stageDown}
						s.field.focus = true
					})
				}
				btn.Body(func() {
					ui.Key(c, "bm-bg", func() {
						ui.Scope(c, func(c *ui.Ctx) {
							hover := hoverCh.Observe(c)
							pulled := pulledCh.Observe(c)
							fill := components.Blend(f.Foreground, f.Emphasis, 0.25*hover)
							ui.Box(c).Absolute().Fill().PassThrough().Draw(func(p *ui.Canvas, r geom.RectF) {
								r.W -= float64(keptPull * k * (1 - pulled))
								var ribbon svg.PathBuilder
								bookmarkOutline(&ribbon, r, 5*k, keptNotch*k)
								p.FillPath(svg.WrapPath(ribbon.Commands()), svg.FillNonZero, fill)
								if place != 0 {
									y := float32(r.Y)
									if place > 0 {
										y = float32(r.Y+r.H) - 2*k
									}
									p.FillRoundedRect(geom.RectF{X: r.X, Y: float64(y), W: r.W, H: float64(2 * k)}, [4]float32{k, k, k, k}, mark)
								}
							})
						})
					})
					if d, ok := s.field.drag.(groupDrag); ok && d.id != g.ID && !r.leaving && s.isBookmark(d.id) {
						for _, above := range []bool{true, false} {
							ui.Key(c, above, func() {
								zone := ui.Box(c).
									Absolute().InsetLeft(0).InsetRight(0).H(ui.Pct(0.5))
								if above {
									zone.InsetTop(0)
								} else {
									zone.InsetBottom(0)
								}
								above := above
								over := s.dragOn(c, zone, takes{groups: true}, func(dropped shellDrag) {
									s.placeBookmark(dropped.(groupDrag).id, g.ID, above)
								})
								if over {
									place = map[bool]int{true: -1, false: 1}[above]
								}
							})
						}
					}
					if s.field.renaming == g.ID {
						s.renameInput(c, semantic, g)
						return
					}
					lbl := components.Label(c, g.Name, theme.TextXSmall, semantic.Surface.Page).MaxLines(2).W(ui.Flex(1)).MinW(ui.Px(0))
					lbl.Bind().Opacity(outCh)
					components.Lift(lbl, components.UIOpticalLift(c, s.Settings.UIFontSize))
					countBox := ui.Box(c).Shrink(0).Align(ui.AlignCenter, ui.AlignCenter).Justify(ui.AlignCenter)
					countBox.Bind().Opacity(outCh)
					countBox.Body(func() {
						cnt := components.TabularCenteredLabel(c, thousands(g.Count), theme.TextXSmall, semantic.Surface.Page)
						cnt.Bind().Opacity(ui.Lerp(c, 1, 0, hoverCh))
						cb := s.miniCloseButton(c, semantic, locales.DeleteNamed(g.Name), locales.Delete(), 18*k, 11*k,
							semantic.Surface.Page, semantic.Surface.Page.ScaleAlpha(0.25), animate,
							func() { s.deleteBookmark(g.ID) }).Absolute()
						cb.Bind().Opacity(hoverCh)
						if !*hovered {
							cb.PassThrough().Disabled(true)
						}
					})
				})
			})
		})
	}

	ui.Key(c, g.ID, func() {
		components.AttachContextMenu(c, semantic, g.Name, func(m *components.Menu) {
			components.MenuItem(m.Item(locales.RenameEllipsis(), func() { s.startRename(g.ID) }), components.IconPen)
			m.Separator()
			components.MenuItem(m.Item(locales.Delete(), func() { s.deleteBookmark(g.ID) }), components.IconTrash)
		}, renderBm, passiveContextMenuOpts())
	})
	return leavingDone
}

func (s *State) tintFamily(semantic theme.Theme, tint int) theme.Family {
	if tint >= TintHalo && tint < TintHalo+len(semantic.Families) {
		return semantic.Families[tint-TintHalo]
	}
	return semantic.Families[s.Settings.Accent]
}

func bookmarkOutline(path *svg.PathBuilder, r geom.RectF, radius, notch float32) {
	x0, y0, x1, y1 := float32(r.X), float32(r.Y), float32(r.X+r.W), float32(r.Y+r.H)
	q := radius * (1 - 0.5522848)
	path.MoveTo(x0+radius, y0)
	path.LineTo(x1, y0)
	path.LineTo(x1-notch, (y0+y1)/2)
	path.LineTo(x1, y1)
	path.LineTo(x0+radius, y1)
	path.CubicTo(x0+q, y1, x0, y1-q, x0, y1-radius)
	path.LineTo(x0, y0+radius)
	path.CubicTo(x0, y0+q, x0+q, y0, x0+radius, y0)
	path.Close()
}

type draftBookmarkState struct {
	txt string
	f   theme.Family
}

func (s *State) draftBookmark(c *ui.Ctx, semantic theme.Theme, visible bool, txt string, f theme.Family, outCh ui.Channel, k float32, animate bool) {
	last := ui.Use[draftBookmarkState](c)
	if visible {
		last.txt = txt
		last.f = f
	}
	if last.txt == "" {
		return
	}
	tail := shelfTail * k
	spec := ui.PresenceSpec{
		Enter: components.Settle(components.MotionQuick),
		Exit:  components.Settle(components.MotionQuick),
		From:  ui.PresenceVisual{}.Opacity(0).Scale(0.94),
	}
	if !animate {
		snap := ui.SpringSpec{Instant: true}
		spec.Enter, spec.Exit = snap, snap
	}
	ui.Key(c, "keep-draft", func() {
		ui.Presence(c, visible, spec, func(c *ui.Ctx, _ ui.PresenceState) {
			hovered := ui.Use[bool](c)
			btn := ui.Row(c).W(ui.Pct(1)).
				Pad(ui.Edge{Top: 7 * k, Right: tail + 14*k, Bottom: 7 * k, Left: 10 * k}).Gap(6 * k).
				Align(ui.AlignStart, ui.AlignCenter).Cursor(input.CursorPointer).
				TransformOrigin(0.5, 0.5).
				OnHover(s.hoverSetter(hovered)).
				Access(ui.Access{Role: input.RoleButton, Label: locales.KeepThisSearch(), Actions: input.ActionPress})
			if !visible {
				btn.PassThrough().Disabled(true)
			} else {
				btn.OnClick(func(*ui.InputEvent) { s.saveQuery(last.txt) })
			}
			components.Hint(c, semantic, btn, locales.KeepThisSearch(), "", components.HintAfter)
			hoverCh := hoverHandle(c, btn, *hovered, animate)
			f := last.f
			btn.Body(func() {
				ui.Key(c, "draft-bg", func() {
					ui.Scope(c, func(c *ui.Ctx) {
						hover := hoverCh.Observe(c)
						ui.Box(c).Absolute().Fill().PassThrough().Draw(func(p *ui.Canvas, r geom.RectF) {
							r.W -= float64(keptPull * k)
							var ribbon svg.PathBuilder
							bookmarkOutline(&ribbon, r, 5*k, keptNotch*k)
							p.FillPath(svg.WrapPath(ribbon.Commands()), svg.FillNonZero, f.Foreground.ScaleAlpha(0.10+0.12*hover))
							var edge svg.PathBuilder
							bookmarkOutline(&edge, geom.RectF{X: r.X + 0.5, Y: r.Y + 0.5, W: r.W - 1, H: r.H - 1}, 5*k, keptNotch*k)
							components.StrokeDashed(p, edge.Commands(), 1, 4*k, 3*k, f.Foreground.ScaleAlpha(0.55+0.35*hover))
						})
					})
				})
				ic := components.Icon(c, components.IconPlus.SVG(), 11*k, f.Foreground)
				ic.Bind().Opacity(outCh)
				lbl := components.Label(c, queryName(last.txt), theme.TextXSmall, f.Foreground).MaxLines(2).W(ui.Flex(1)).MinW(ui.Px(0))
				lbl.Bind().Opacity(outCh)
				components.Lift(lbl, components.UIOpticalLift(c, s.Settings.UIFontSize))
			})
		})
	})
}

// splitQuery is text's conditions, each as the language writes it, and
// what is written besides them.
func splitQuery(text string) (conds []string, words string) {
	found := query.Conditions(query.Parse(text))
	for i := len(found) - 1; i >= 0; i-- {
		text = query.Cut(text, found[i].Span)
	}
	for _, c := range found {
		conds = append(conds, c.String())
	}
	return conds, strings.TrimLeft(text, " ")
}
