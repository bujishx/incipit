package components

import (
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch/gfx/svg"
	"github.com/ekesti/etch/gfx/text"
	"github.com/ekesti/etch/kit/edit"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

type TextField struct {
	Key            string
	Label          string
	Placeholder    string
	Value          *string
	Icon           *svg.Doc
	ClearIcon      *svg.Doc
	Animate        bool
	AutoFocus      bool
	FocusRequested bool
	OnKeyDown      func(*ui.InputEvent)
	Submit         func()
	Changed        func()
	Prominent      bool
}

type textFieldSlot struct {
	buf          *edit.TextBuffer
	didAutoFocus bool
	lastSynced   string
}

func (f TextField) View(c *ui.Ctx, semantic theme.Theme) ui.Handle {
	scale := UIFontSize(c)
	metrics := theme.DefaultControls.Scaled(scale)
	height, ts, iconSize := metrics.Height, theme.TextSmall, 16*scale/theme.DefaultUIFontSize
	if f.Prominent {
		height, ts, iconSize = metrics.Row, theme.TextDefault, metrics.Icon
	}

	var field ui.Handle
	ui.Key(c, f.Key, func() {
		slot := ui.Use(c, func() *textFieldSlot {
			initVal := ""
			if f.Value != nil {
				initVal = *f.Value
			}
			b := edit.NewTextBuffer(initVal)
			return &textFieldSlot{buf: b, lastSynced: initVal}
		})
		if f.Value != nil && *f.Value != slot.lastSynced && *f.Value != slot.buf.Text() {
			slot.buf.SetTextSilent(*f.Value)
			slot.lastSynced = *f.Value
		}

		inputRef := ui.UseRef(c)
		pt := ts.Size(scale)
		style := text.Style{
			Family:     theme.UIFontFamily,
			Size:       pt,
			LineHeight: ts.LineHeight(scale) / max(pt, 1),
		}

		borderCol := semantic.Border.Variant
		field = ui.Row(c).
			W(ui.Pct(1)).
			H(ui.Px(height)).
			MinW(ui.Px(0)).
			Pad(ui.PadTRBL(0, theme.Space04.DIPs(scale), 0, theme.Space08.DIPs(scale))).
			Align(ui.AlignStart, ui.AlignCenter).
			Gap(theme.Space06.DIPs(scale)).
			Radius(metrics.Radius).
			Border(ui.Border{Width: 1, Color: borderCol}).
			Bg(semantic.Surface.Inset).
			Cursor(input.CursorText).
			OnClick(func(*ui.InputEvent) {
				if !inputRef.IsFocused() {
					inputRef.Focus(ui.FocusOpts{PreventScroll: true})
				}
			})

		field.Body(func() {
			if f.Icon != nil {
				Icon(c, f.Icon, iconSize, semantic.Icon.Muted)
			}
			phCol := semantic.Text.Muted
			fgCol := semantic.Text.Default
			edit.TextInput(c, nil, edit.TextInputOpts{
				Buffer:            slot.buf,
				Placeholder:       f.Placeholder,
				Style:             style,
				TextColor:         fgCol,
				PlaceholderColor:  phCol,
				CaretColor:        semantic.Accent.Foreground,
				SelectionColor:    semantic.Prose.Selection,
				Label:             f.Label,
				OnKeyDown:         f.OnKeyDown,
				RenderContextMenu: RenderEditContextMenu(semantic),
				OnChange: func(v string) {
					slot.lastSynced = v
					if f.Value != nil {
						*f.Value = v
					}
					if f.Changed != nil {
						f.Changed()
					}
				},
				OnSubmit: func(_ string) {
					if f.Submit != nil {
						f.Submit()
					}
				},
			}).Ref(inputRef).W(ui.Flex(1)).MinW(ui.Px(0)).Clip(ui.ClipRect)
			curVal := slot.buf.Text()
			if f.Value != nil && *f.Value != "" {
				curVal = *f.Value
			}
			if curVal != "" && f.ClearIcon != nil {
				IconButton{
					Key:       f.Key + "-clear",
					Label:     locales.Clear(),
					Icon:      f.ClearIcon,
					Style:     SubtleButton,
					Size:      CompactButton,
					IconColor: semantic.Icon.Muted,
					Animate:   f.Animate,
					Action: func() {
						slot.buf.SelectAll()
						slot.buf.ReplaceText(nil, "")
						v := slot.buf.Text()
						slot.lastSynced = v
						if f.Value != nil {
							*f.Value = v
						}
						if f.Changed != nil {
							f.Changed()
						}
						inputRef.Focus(ui.FocusOpts{PreventScroll: true})
					},
				}.View(c, semantic)
			}
		})

		if (f.AutoFocus && !slot.didAutoFocus) || f.FocusRequested {
			slot.didAutoFocus = true
			inputRef.Focus(ui.FocusOpts{PreventScroll: true})
		}
		if inputRef.IsFocused() {
			field = field.Border(ui.Border{Width: 1, Color: semantic.Border.Focused})
		}
	})
	return field
}
