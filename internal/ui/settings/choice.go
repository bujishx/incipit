package settings

import (
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

// choiceOption is one option of a list of them, of which one is chosen,
// as the glyph forms and the languages are: a radio, its label and a note
// under it, pressed it is chosen. mark stands in place of the radio,
// actions after the option, and footer under it, where they are not nil.
type choiceOption struct {
	key, label, note string
	chosen           bool
	choose           func()
	mark             func()
	actions          func()
	footer           func()
}

// choiceView draws o as wide as its list, the option inset as a setting's
// row is.
func (s *State) choiceView(c *ui.Ctx, semantic theme.Theme, o choiceOption) {
	scale := s.Theme.UIFontSize
	k := scale / theme.DefaultUIFontSize
	pad := theme.Space16.DIPs(scale)
	inner := theme.Space08.DIPs(scale)
	animate := s.motion(c)
	ui.Key(c, o.key, func() {
		ui.Col(c).W(ui.Pct(1)).MinW(ui.Px(0)).Body(func() {
			ui.Row(c).W(ui.Pct(1)).MinW(ui.Px(0)).Align(ui.AlignStart, ui.AlignCenter).Gap(inner).
				Pad(ui.PadTRBL(0, pad-inner, 0, pad-inner)).Body(func() {
				states := input.AccessFocusable
				if o.chosen {
					states |= input.AccessChecked
				}
				activate := func() {
					if !o.chosen && o.choose != nil {
						o.choose()
						s.Bump()
					}
				}
				hovered := ui.Use(c, func() *bool { return new(bool) })
				focused := ui.Use(c, func() *ui.State[bool] { return ui.NewState(false) })
				bdrCol := ui.Transparent()
				if focused.Get(c) {
					bdrCol = semantic.Border.Focused
				}
				option := ui.Row(c).
					Focusable().
					PreserveFocus().
					Cursor(input.CursorPointer).
					Access(ui.Access{
						Role:    input.RoleRadio,
						Label:   o.label,
						States:  states,
						Actions: input.ActionPress,
						OnAction: func(kind input.AccessActionKind, _ input.AccessActionEvent) bool {
							if kind == input.AccessPress {
								activate()
								return true
							}
							return false
						},
					}).
					W(ui.Flex(1)).MinW(ui.Px(0)).
					Align(ui.AlignStart, ui.AlignCenter).Gap(theme.Space12.DIPs(scale)).
					PadAll(inner).
					Radius(theme.DefaultControls.Scaled(scale).Radius).
					Border(ui.Border{Width: 1.5, Color: bdrCol}).
					OnFocus(func(visible bool) { focused.Set(visible) }).
					OnBlur(func() { focused.Set(false) }).
					OnHover(func(entered bool) {
						*hovered = entered
						s.Bump()
					}).
					OnClick(func(*ui.InputEvent) {
						activate()
					}).
					OnKeyDown(func(ev *ui.InputEvent) {
						if ev.Key == input.KeyEnter || ev.Key == input.KeySpace {
							activate()
							ev.StopPropagation()
						}
					})
				if !o.chosen {
					option = option.Interactive(ui.Style{}.Bg(semantic.GhostElement.Hover), components.HoverInSpring(animate))
				}
				option.Body(func() {
					if o.mark != nil {
						o.mark()
					} else {
						radio(c, semantic, o.chosen, *hovered && !o.chosen, k)
					}
					ui.Col(c).W(ui.Flex(1)).MinW(ui.Px(0)).Gap(theme.Space02.DIPs(scale)).Body(func() {
						components.Label(c, o.label, theme.TextDefault, semantic.Text.Default).MaxLines(1).Truncate(ui.TruncateEnd)
						if o.note != "" {
							scale := s.Theme.UIFontSize
							pt := theme.TextSmall.Size(scale)
							ui.Text(c, o.note, ui.TextStyle{
								Family:     theme.UIFontFamily,
								Size:       pt,
								LineHeight: theme.TextSmall.LineHeight(scale) / max(pt, 1),
								Features:   "tnum",
							}).Fg(semantic.Text.Muted).MaxLines(1).Truncate(ui.TruncateEnd)
						}
					})
				})
				if o.actions != nil {
					ui.Row(c).Gap(inner).Align(ui.AlignStart, ui.AlignCenter).Shrink(0).Body(o.actions)
				}
			})
			if o.footer != nil {
				o.footer()
			}
		})
	})
}

// radio is an option's mark: a ring, filled with the accent's dot when
// chosen. The ring is a control's edge, in the muted ink, so it reads on
// either ground; over a hovered row it takes the text's own.
func radio(c *ui.Ctx, semantic theme.Theme, on, hovered bool, k float32) {
	size := 16 * k
	ring := ui.Box(c).Size(ui.Px(size), ui.Px(size)).Shrink(0).Radius(size/2).
		Align(ui.AlignCenter, ui.AlignCenter)
	if !on {
		ink := semantic.Text.Muted
		if hovered {
			ink = semantic.Text.Default
		}
		ring.Border(ui.Border{Width: 1.5 * k, Color: ink})
		return
	}
	ring.Bg(semantic.Accent.Foreground).Body(func() {
		ui.Box(c).Size(ui.Px(6*k), ui.Px(6*k)).Radius(3 * k).Bg(semantic.Accent.OnAccent)
	})
}
