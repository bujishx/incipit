package shell

import (
	"math"
	"slices"
	"strings"

	"github.com/caelyreth/incipit/internal/text/query"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/gfx/text"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

// What is done to the field's place as a whole stands in one place that
// never moves (field-and-desk.md §4.7.1): a button at the pill's end,
// which opens the place's actions as capsules on the pill's own line at
// its right, ribbon-like but neutral, while the ribbons stand in the
// bands over and under it. One thing opens around the pill at a time:
// the actions put the offered ribbons away, and a key opened closes them.
// Each action is declared once, here, for the capsules and the field's
// menu alike.

// fieldAction is one thing that can be done to the field's place.
type fieldAction struct {
	id, label string
	icon      components.IconName
	// danger asks again before it runs: what cannot be undone.
	danger bool
	run    func()
	// menu, in place of run, is what it offers to choose from, as Move To
	// does.
	menu func(*components.Menu)
}

// actionsMenu adds acts to a menu: what asks again opens the actions,
// ready, and what offers a choice is a submenu.
func (s *State) actionsMenu(m *components.Menu, acts []fieldAction) {
	for _, a := range acts {
		a := a
		switch {
		case a.menu != nil:
			components.MenuItem(m.Submenu(a.label, a.menu), a.icon)
		case a.danger:
			components.MenuItem(m.Item(a.label+"…", func() {
				s.field.acting = true
				s.closeKey()
				s.arm(a.id)
			}), a.icon).Danger()
		default:
			components.MenuItem(m.Item(a.label, func() {
				if a.run != nil {
					a.run()
				}
			}), a.icon)
		}
	}
}

// actionsMost is how many actions stand at once.
const actionsMost = 5

// fieldActions are what the pill's end opens now: the selection's while
// something is selected; otherwise what answers the query as it stands,
// then the place's own.
func (s *State) fieldActions() []fieldAction {
	if s.Library == nil || s.mode() != modeLibrary {
		return nil
	}
	if acts := s.selectionActions(); len(acts) > 0 {
		return acts[:min(len(acts), actionsMost)]
	}
	var out []fieldAction
	if !s.inTrash() && len(s.field.found.cards) == 0 && s.FieldQuery() != "" {
		out = append(out, fieldAction{id: "clear-search", label: locales.ClearSearch(), icon: components.IconClose, run: s.goHome})
	}
	out = append(out, s.placeActions()...)
	return out[:min(len(out), actionsMost)]
}

// placeActions are what can be done to the place the query is in, by its
// conditions and words, whatever the pill is asking: the `>` commands
// list them too.
func (s *State) placeActions() []fieldAction {
	if s.Library == nil || s.InSettings() {
		return nil
	}
	if s.inTrash() {
		if !s.trashHolds() {
			return nil
		}
		return []fieldAction{{id: emptyTrashKey, label: locales.EmptyTrash(), icon: components.IconTrash, danger: true,
			run: s.Library.EmptyTrash}}
	}
	out := []fieldAction{{id: "new-sheet", label: locales.NewSheet(), icon: components.IconNewSheet, run: func() {
		s.Library.NewSheet(s.CurrentGroup(), Last)
		s.ShowDesk()
	}}}
	asked := s.wholeQuery()
	if s.commanding() {
		asked = strings.Join(s.field.conditions, " ")
	}
	scope, _, browse := s.browsing(query.Parse(asked))
	if g, ok := s.Library.Group(scope); browse && (scope == "" || ok && !g.Smart()) {
		out = append(out, fieldAction{id: "new-group", label: locales.NewGroup(), icon: components.IconNewGroup,
			run: func() { s.newGroup(scope) }})
	}
	return out
}

// trashHolds reports whether anything is in the trash: as the field shows
// it, or, while the pill asks the commands, as the library has it.
func (s *State) trashHolds() bool {
	if !s.commanding() {
		return len(s.field.found.cards) > 0
	}
	return len(s.Library.TrashedGroups())+len(s.Library.Sheets(Place{Kind: PlaceTrash})) > 0
}

// actionsStand reports whether the place's actions stand open whatever
// the pill's end says: in the trash, nothing selected, Empty Trash stands
// labelled beside the pill, where Finder keeps it in the trash's own bar,
// and the end has nothing more to hold.
func (s *State) actionsStand() bool {
	return s.inTrash() && len(s.field.picked) == 0 && !s.commanding() && s.trashHolds()
}

// pressAction does a as pressing it does: what asks again turns first,
// and runs on a second press; then the actions close.
func (s *State) pressAction(a fieldAction) {
	if a.danger && s.armedKey != a.id {
		s.arm(a.id)
		return
	}
	s.disarm()
	s.field.acting = false
	a.run()
}

// actionKey moves the keys along the open actions, up and down, and
// Return presses the one they are on, reporting whether it took key.
func (s *State) actionKey(key input.Key) bool {
	acts := s.fieldActions()
	if !s.field.acting || len(acts) == 0 {
		return false
	}
	switch key {
	case input.KeyUp:
		s.field.actionAt = max(0, s.field.actionAt-1)
	case input.KeyDown:
		s.field.actionAt = min(len(acts)-1, s.field.actionAt+1)
	case input.KeyEnter:
		if s.field.actionAt < 0 || s.field.actionAt >= len(acts) {
			return false
		}
		// What offers a choice opens under the pointer alone.
		if acts[s.field.actionAt].menu == nil {
			s.pressAction(acts[s.field.actionAt])
		}
	default:
		return false
	}
	return true
}

// toggleActions opens the place's actions, closing any key, or closes
// them.
func (s *State) toggleActions() {
	s.disarm()
	s.field.acting = !s.field.acting
	// No action is under the keys until an arrow puts them on one.
	s.field.actionAt = -1
	if s.field.acting {
		s.closeKey()
	}
}

// pillInset is how far the pill's end's circles stand in from its edge,
// at the reference type size.
const pillInset = 4

func (s *State) actionsButton(c *ui.Ctx, semantic theme.Theme, acts []fieldAction, pillH, k float32, animate bool) {
	label := locales.Actions()
	if s.field.acting {
		label = locales.HideActions()
	}
	inset := pillInset * k
	pad := max(float32(0), inset-pillBorder)
	width := pillH*1.25 - pillBorder
	if s.queryWritten() {
		width = pillH - pillBorder
	}
	hovered := ui.UseState(c, false)
	end := ui.Row(c).Size(ui.Px(width), ui.Pct(1)).Shrink(0).PadAll(pad).
		Align(ui.AlignEnd, ui.AlignCenter).Justify(ui.AlignEnd).
		PreserveFocus().Cursor(input.CursorDefault).
		Access(ui.Access{Role: input.RoleButton, Label: label, Actions: input.ActionPress}).
		OnPointerDown(func(ev *ui.InputEvent) {
			if ev != nil {
				ev.StopPropagation()
			}
		})
	if len(acts) == 0 {
		end.Disabled(true)
		if hovered.Peek() {
			hovered.Set(false)
		}
	} else {
		end.OnHover(func(entered bool) {
			hovered.Set(entered)
		}).OnClick(func(ev *ui.InputEvent) {
			if ev != nil {
				ev.StopPropagation()
			}
			s.toggleActions()
		})
	}
	hintLabel := locales.Actions()
	if len(s.field.picked) == 0 && !s.inTrash() {
		hintLabel = locales.New()
	}
	creates := len(s.field.picked) == 0 && !s.inTrash()
	components.Hint(c, semantic, end, hintLabel, "", components.HintAbove)
	openCh := springHandle(c, end, "open", boolFloat(s.field.acting), components.MotionQuick, animate)
	face := max(float32(0), pillH-2*(pillBorder+pad))
	end.Body(func() {
		ui.Scope(c, func(c *ui.Ctx) {
			hover := ui.Spring(c, boolFloat(hovered.Get(c)), components.HoverInSpring(animate))
			open := openCh.Observe(c)
			restBg := components.Blend(semantic.GhostElement.Background, semantic.Surface.Chosen, open)
			ui.Row(c).Size(ui.Px(face), ui.Px(face)).Shrink(0).Radius(face/2).
				Align(ui.AlignCenter, ui.AlignCenter).Justify(ui.AlignCenter).PassThrough().
				Bg(ui.Mix(c, restBg, semantic.GhostElement.Hover, hover)).
				Body(func() {
					if creates {
						restInk := components.Blend(semantic.Icon.Muted, semantic.Icon.Default, open)
						components.Icon(c, components.IconPlus.SVG(), face*0.5, ui.Mix(c, restInk, semantic.Icon.Default, hover))
						return
					}
					ink := components.Blend(semantic.Icon.Muted, semantic.Icon.Default, open)
					inkExpr := ui.Mix(c, ink, semantic.Icon.Default, hover)
					dot := 3 * k
					ui.Row(c).Gap(dot).Body(func() {
						for i := range 3 {
							ui.Key(c, i, func() {
								ui.Box(c).Size(ui.Px(dot), ui.Px(dot)).Radius(dot / 2).Bg(inkExpr)
							})
						}
					})
				})
		})
	})
}

func (s *State) actionsView(c *ui.Ctx, semantic theme.Theme, acts []fieldAction, r stageRect, w, gap, k float32, animate bool) {
	if len(acts) == 0 && s.field.acting {
		s.field.acting = false
	}
	standing := s.actionsStand() && len(acts) > 0
	if s.field.acting && !standing {
		ui.Box(c).Absolute().Pos(0, 0).Size(ui.Px(w), ui.Px(s.field.viewH)).
			PreserveFocus().Cursor(input.CursorDefault).
			Access(ui.Access{Role: input.RoleButton, Label: locales.CloseActions(), Actions: input.ActionPress}).
			OnClick(func(*ui.InputEvent) { s.toggleActions() })
	}
	h := ribbonH * k
	box := ui.Box(c).Absolute().Pos(0, 0).TranslateY(r.Y)
	if standing && !s.field.acting {
		box.Bind().Opacity(ui.Lerp(c, 1, 0, s.field.toldCh))
		if s.field.notice != nil || len(s.field.picked) > 0 {
			box.PassThroughSubtree()
		}
	}
	type trackedAction struct {
		a     fieldAction
		x, y  float32
		above bool
		keyed bool
		seen  bool
	}
	tracked := ui.Use[[]trackedAction](c)
	for i := range *tracked {
		(*tracked)[i].seen = false
	}
	box.Body(func() {
		if s.field.acting || standing {
			at := arc(len(acts), r, h, gap, ribbonGap*k)
			lift := max(0, 8*k-(r.Y+at[0].Y)) - max(0, r.Y+at[len(at)-1].Y+h+8*k-s.field.viewH)
			for i, a := range acts {
				x, y := at[i].X, at[i].Y+lift
				above := at[i].Y < (r.H-h)/2
				keyed := i == s.field.actionAt
				idx := slices.IndexFunc(*tracked, func(tr trackedAction) bool { return tr.a.id == a.id })
				if idx >= 0 {
					(*tracked)[idx] = trackedAction{a: a, x: x, y: y, above: above, keyed: keyed, seen: true}
				} else {
					*tracked = append(*tracked, trackedAction{a: a, x: x, y: y, above: above, keyed: keyed, seen: true})
				}
				s.actionCapsule(c, semantic, a, x, y, k, above, keyed, true, animate)
			}
		}
		kept := (*tracked)[:0]
		for _, tr := range *tracked {
			if tr.seen {
				kept = append(kept, tr)
				continue
			}
			if s.actionCapsule(c, semantic, tr.a, tr.x, tr.y, k, tr.above, false, false, animate) {
				kept = append(kept, tr)
			}
		}
		*tracked = kept
	})
}

func arc(n int, r stageRect, h, gap, space float32) []stagePoint {
	step := h + space
	radius := 3 * step
	cx := r.X + r.W + gap - radius
	mid := (r.H - h) / 2
	at := make([]stagePoint, n)
	for i := range at {
		dy := (float32(i) - float32(n-1)/2) * step
		at[i] = stagePoint{X: cx + float32(math.Sqrt(float64(radius*radius-dy*dy))), Y: mid + dy}
	}
	return at
}

func (s *State) actionCapsule(c *ui.Ctx, semantic theme.Theme, a fieldAction, x, y, k float32, above, keyed, visible, animate bool) bool {
	h := ribbonH * k
	armed := a.danger && s.armed(c, a.id)
	label := a.label
	if a.menu != nil {
		label += "…"
	}
	if armed {
		label = locales.CantUndo(label)
	}
	size := theme.TextSmall.Size(s.Settings.UIFontSize)
	textW, _ := measureText(c, 0, label, text.Style{Family: theme.UIFontFamily, Size: size})
	w := 2*ribbonStart*k + 14*k + 6*k + textW + 1
	originY := float32(0)
	shift := -8 * k
	if above {
		originY = 1
		shift = 8 * k
	}

	renderCapsule := func(c *ui.Ctx, btn ui.Node, onClick func()) ui.Node {
		btn.Size(ui.Px(w), ui.Px(h)).PadXY(ribbonStart*k, 0).Gap(6*k).
			Align(ui.AlignStart, ui.AlignCenter).Radius(h/2).PreserveFocus().Cursor(input.CursorPointer).
			Access(ui.Access{Role: input.RoleButton, Label: label, Actions: input.ActionPress})
		if !visible {
			btn.PassThrough().Disabled(true)
		} else if onClick != nil {
			btn.OnClick(func(*ui.InputEvent) { onClick() })
		}
		amountCh, dangerInk := dangerTone(c, btn, semantic, armed, keyed, animate,
			semantic.Surface.Page, semantic.Border.Variant)
		btn.Body(func() {
			ui.Row(c).Fill().Align(ui.AlignStart, ui.AlignCenter).Gap(6 * k).Body(func() {
				components.Icon(c, a.icon.SVG(), 14*k, ui.Mix(c, semantic.Icon.Muted, dangerInk, amountCh))
				components.CenteredLabel(c, label, theme.TextSmall, ui.Mix(c, semantic.Text.Default, dangerInk, amountCh)).
					MaxLines(1).Shrink(0)
			})
		})
		return btn
	}

	mounted := false
	ui.Key(c, a.id, func() {
		spec := ribbonPresenceSpec(animate)
		spec.From = ui.PresenceVisual{}.Opacity(0).Scale(0.93).TranslateY(shift)
		ui.Presence(c, visible, spec, func(c *ui.Ctx, _ ui.PresenceState) {
			mounted = true
			outer := ui.Box(c).Absolute().Pos(x, y).
				TransformOrigin(0.5, originY)
			if !visible {
				outer.PassThrough().Disabled(true)
			}
			outer.Body(func() {
				if a.menu != nil {
					components.AttachMenu(c, semantic, label, a.menu, func(c *ui.Ctx, _ bool) ui.Node {
						return renderCapsule(c, ui.Row(c), nil)
					})
					return
				}
				renderCapsule(c, ui.Row(c), func() { s.pressAction(a) })
			})
		})
	})
	return mounted
}

// actionsAtEnd reports whether the pill's end holds the actions button:
// not with no actions, nor while they stand past the pill instead.
func (s *State) actionsAtEnd(acts []fieldAction) bool {
	return len(acts) > 0 && !s.actionsStand()
}

// queryWritten reports whether the pill holds anything written or
// narrowed by, which its × clears.
func (s *State) queryWritten() bool {
	return s.field.words != "" || len(s.field.conditions) > 0
}
