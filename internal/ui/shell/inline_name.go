package shell

import (
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/ekesti/etch/gfx/text"
	"github.com/ekesti/etch/kit/edit"
	"github.com/ekesti/etch/ui"
)

type nameEditAction uint8

const (
	nameContinue nameEditAction = iota
	nameCancel
	nameCommit
)

type inlineNameSlot struct {
	buf      *edit.TextBuffer
	val      *ui.State[string]
	rev      *ui.State[int]
	action   nameEditAction
	selected bool
}

// inlineNameInput mounts an inline rename TextInput with SelectAll on first mount,
// Escape to cancel, and Enter/Blur/OutsidePress to commit.
func inlineNameInput(c *ui.Ctx, semantic theme.Theme, key string, val *string, style text.Style, fg ui.Color, label string, autoFocus bool) (ui.Handle, nameEditAction) {
	var slot *inlineNameSlot
	var act nameEditAction
	var h ui.Handle
	var nameRef *ui.Ref
	ui.Key(c, key, func() {
		slot = ui.Use(c, func() *inlineNameSlot {
			initV := ""
			if val != nil {
				initV = *val
			}
			return &inlineNameSlot{
				buf: edit.NewTextBuffer(initV),
				val: ui.NewState(initV),
				rev: ui.NewState(0),
			}
		})
		_ = slot.rev.Get(c)
		nameRef = ui.UseRef(c)
		if val != nil && slot.val.Peek() != *val {
			slot.buf.SelectAll()
			slot.buf.ReplaceText(nil, *val)
			slot.val.Set(*val)
		}
		act = slot.action
		slot.action = nameContinue

		h = edit.TextInput(c, slot.val, edit.TextInputOpts{
			Buffer:            slot.buf,
			Label:             label,
			Style:             style,
			TextColor:         fg,
			RenderContextMenu: components.RenderEditContextMenu(semantic),
			OnChange: func(v string) {
				if val != nil {
					*val = v
				}
			},
			OnSubmit: func(string) {
				slot.action = nameCommit
				slot.rev.Touch()
			},
			OnCancel: func() {
				slot.action = nameCancel
				slot.rev.Touch()
			},
			OnBlur: func() {
				if slot.action == nameContinue {
					slot.action = nameCommit
					slot.rev.Touch()
				}
			},
		}).Ref(nameRef).OnOutsidePress(func(*ui.InputEvent) {
			if slot.action == nameContinue {
				slot.action = nameCommit
				slot.rev.Touch()
			}
		})
	})
	if autoFocus {
		nameRef.Focus(ui.FocusOpts{PreventScroll: true})
	}
	if !slot.selected {
		slot.selected = true
		slot.buf.SelectAll()
	}
	return h, act
}
