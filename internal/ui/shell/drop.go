package shell

import (
	"fmt"
	"time"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/sys/transfer"
	"ekesti.dev/etch/ui"
)

// springFor is how long something is held over a group before the field
// goes into it.
const springFor = 700 * time.Millisecond

func activeShellDrag(c *ui.Ctx) shellDrag {
	if c == nil {
		return nil
	}
	ds, active := c.ActiveDrag()
	if !active {
		return nil
	}
	v, _ := ds.Payload.Local.(shellDrag)
	return v
}

// dragFrom makes h the source of v, dimmed in place while it is dragged,
// and reports whether it is currently being dragged.
func (s *State) dragFrom(c *ui.Ctx, h ui.Node, v shellDrag) bool {
	h.DragSource(ui.DragSource{
		OnDragStart: func(*ui.InputEvent) (ui.DragPayload, bool) {
			s.field.drag = v
			s.markDirty()
			return ui.DragPayload{
				Local:      v,
				Operations: transfer.Move | transfer.Copy,
				HotX:       12,
				HotY:       12,
			}, true
		},
		OnDragEnd: func(transfer.Result) {
			s.field.drag = nil
			s.markDirty()
		},
		Preview: func(c *ui.Ctx) {
			s.dragPreview(c, v)
		},
	})
	ds, active := c.ActiveDrag()
	if !active || ds.SourceKey != h.Key() {
		return false
	}
	h.Opacity(0.4)
	return true
}

func (s *State) dragPreview(c *ui.Ctx, v shellDrag) {
	semantic, _ := s.Colors.At(s.Settings, s.Colors.FrameNow(c))
	scale := s.Settings.UIFontSize
	k := scale / theme.DefaultUIFontSize
	var icon components.IconName
	var iconColor ui.Color
	var title string
	count := 0
	switch d := v.(type) {
	case sheetDrag:
		icon, iconColor = components.IconFileText, semantic.Icon.Muted
		if sh, ok := s.shownSheet(d.id); ok {
			title = sheetTitle(sh)
		} else {
			for _, held := range s.lane.held {
				if held.ID == d.id {
					title = sheetTitle(held)
					break
				}
			}
		}
		if title == "" {
			title = locales.Untitled()
		}
		count = len(s.carried(d))
	case trayDrag:
		icon, iconColor = components.IconTray, semantic.Icon.Muted
		title = locales.Tray()
		count = len(s.carried(d))
	case groupDrag:
		icon, iconColor = components.IconFolder, semantic.Icon.Muted
		if s.Library != nil {
			if g, ok := s.Library.Group(d.id); ok {
				icon = groupIcon(g)
				iconColor = groupInk(semantic, g, iconColor)
				title = g.Title()
			}
		}
	case queryDrag:
		icon, iconColor = components.IconBookmark, semantic.Accent.Foreground
		title = queryName(d.text)
		if title == "" {
			title = d.text
		}
	}
	if title == "" {
		return
	}
	controls := theme.DefaultControls.Scaled(scale)
	ui.Row(c).
		PadXY(theme.Space08.DIPs(scale), theme.Space06.DIPs(scale)).
		Gap(theme.Space06.DIPs(scale)).
		Align(ui.AlignStart, ui.AlignCenter).
		Radius(controls.Radius).
		Bg(semantic.Surface.Elevated).
		Border(ui.Border{Width: components.Rim, Color: semantic.Border.Default}).
		Shadow(ui.Shadow{OffsetY: 4 * k, Blur: 12 * k, Color: ui.RGBA(0, 0, 0, 0.18)}).
		Body(func() {
			components.Icon(c, icon.SVG(), 14*k, iconColor).Shrink(0)
			components.CenteredLabel(c, title, theme.TextSmall, semantic.Text.Heading).MaxLines(1)
			if count > 1 {
				line := theme.TextXSmall.LineHeight(scale)
				ui.Row(c).H(ui.Px(line)).MinW(ui.Px(line)).PadXY(4*k, 0).Radius(line/2).
					Align(ui.AlignCenter, ui.AlignCenter).Bg(semantic.Accent.Foreground).Body(func() {
					components.TabularCenteredLabel(c, fmt.Sprint(count), theme.TextXSmall, semantic.Accent.OnAccent).MaxLines(1)
				})
			}
		})
}

// springLoad goes into g, the row id at from, once what it takes has been
// held over it springFor: so filing deep needs no letting go.
func (s *State) springLoad(c *ui.Ctx, id string, g GroupItem, over bool, from stageRect) {
	sp := &s.field.spring
	switch {
	case !over:
		if sp.id == id {
			*sp = springing{}
		}
		return
	case sp.id != id:
		*sp = springing{id: id, at: s.frameNow(c)}
	}
	if left := springFor - s.frameNow(c).Sub(sp.at); left > 0 {
		c.WakeAfter(left)
		return
	}
	*sp = springing{}
	s.into(g, from)
}

// springing is the group something has been held over, since when.
type springing struct {
	id string
	at time.Time
}

// shellDrag is anything the shell drags: a sheet, the tray whole, a group,
// or a condition.
type shellDrag interface{ shellDrag() }

func (sheetDrag) shellDrag() {}
func (groupDrag) shellDrag() {}

// takes is what a drop target takes of the shell's drags.
type takes struct {
	sheets, groups, queries bool
}

// of reports whether t takes v.
func (t takes) of(v shellDrag) bool {
	switch v.(type) {
	case sheetDrag, trayDrag:
		return t.sheets
	case groupDrag:
		return t.groups
	case queryDrag:
		return t.queries
	}
	return false
}

// dropOn makes target take what t allows of the shell's drags: it lights
// the target while one it takes goes on, more while it is over it, calls
// onDrop when one is dropped on it, and reports whether one is over it.
func (s *State) dropOn(c *ui.Ctx, semantic theme.Theme, target ui.Node, t takes, animate bool, onDrop func(shellDrag)) bool {
	over := s.dragOn(c, target, t, onDrop)
	s.dropHighlight(c, semantic, target, s.field.drag != nil && t.of(s.field.drag), over, animate)
	return over
}

// dropReach is how far past a small target's edge a drag still reaches
// it, at the reference type size.
const dropReach = 16

// reachFor is a zone the caller places around a small target, or one
// that rests mostly past the window's edge, which takes what t takes
// while a drag of it goes on, so the target is found without aiming at
// it; it is not built otherwise, and stands under the target, which keeps
// its own hover. It reports whether a drag is over it.
type dropSlotKey struct {
	target ui.NodeKey
}

func (s *State) reachFor(c *ui.Ctx, key string, t takes, onDrop func(shellDrag)) (zone ui.Node, over bool) {
	if s.field.drag == nil || !t.of(s.field.drag) {
		return ui.Node{}, false
	}
	ui.Key(c, key, func() {
		zone = ui.Box(c).Absolute()
		over = s.dragOn(c, zone, t, onDrop)
	})
	return zone, over
}

// dragOn makes target take what t allows of the shell's drags, for a
// target that shows it takes them its own way: it calls onDrop when one
// is dropped on it and reports whether one is over it.
func (s *State) dragOn(c *ui.Ctx, target ui.Node, t takes, onDrop func(shellDrag)) bool {
	if c == nil || target.Key() == 0 {
		return false
	}
	var over *bool
	ui.Key(c, dropSlotKey{target: target.Key()}, func() {
		over = ui.Use[bool](c)
	})
	target.DropTarget(ui.DropTarget{
		OnDragOver: func(ev *ui.DragEvent) transfer.Operation {
			if v, ok := ev.Local.(shellDrag); ok && t.of(v) {
				if !*over {
					*over = true
					s.markDirty()
				}
				return transfer.Move
			}
			return transfer.None
		},
		OnDragLeave: func() {
			if *over {
				*over = false
				s.markDirty()
			}
		},
		OnDrop: func(ev *ui.DragEvent) bool {
			*over = false
			if v, ok := ev.Local.(shellDrag); ok && t.of(v) {
				if onDrop != nil {
					onDrop(v)
				}
				s.markDirty()
				return true
			}
			return false
		},
	})
	if *over {
		if _, active := c.ActiveDrag(); !active {
			*over = false
		}
	}
	return *over
}

// dropHighlight lights a target: the accent's hint while something it
// takes is dragged, its tint and rim while it is over it.
func (s *State) dropHighlight(c *ui.Ctx, semantic theme.Theme, target ui.Node, takes, over bool, animate bool) {
	can := boolFloat(takes || over)
	amount := boolFloat(over)
	canCh := springHandle(c, target, "drop-can", can, components.MotionQuick, animate)
	amountCh := springHandle(c, target, "drop", amount, components.MotionQuick, animate)
	if takes || over || canCh.Active(c) || canCh.Value() > 0.001 {
		if over {
			target.Bg(ui.Mix(c, semantic.Accent.Hint, semantic.Accent.Tint, amountCh))
		} else {
			target.Bg(ui.Mix(c, ui.Transparent(), semantic.Accent.Hint, canCh))
		}
		target.Border(ui.Border{Width: 1, Color: semantic.Accent.Foreground})
		target.Bind().BorderOpacity(amountCh)
		if !takes && !over && canCh.Active(c) {
			ui.OnSettle(c, canCh, func() { s.markDirty() })
		}
	}
}

func posStageRect(h ui.Node, r geom.RectF) {
	h.Pos(float32(r.X), float32(r.Y)).Size(ui.Px(float32(r.W)), ui.Px(float32(r.H)))
}
