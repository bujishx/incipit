package components

import (
	"time"

	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/kit/control"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

// inkDraw is how long a ring of ink takes to draw itself round a choice.
const inkDraw = 640 * time.Millisecond

// Specimen is one answer to a choice, shown as what it does rather than
// named on a switch: a preview of its effect over its name and a line
// saying what it means.
type Specimen struct {
	Key      string
	Title    string
	Caption  string
	Selected bool
	Animate  bool
	Seed     float32
	Ink      ui.Color
	Action   func()
	Menu     func(m *Menu)
}

type specimenState struct {
	hovered *ui.State[bool]
	pressed *ui.State[bool]
}

func (s Specimen) View(c *ui.Ctx, semantic theme.Theme, preview func()) ui.Handle {
	scale := UIFontSize(c)
	controls := theme.DefaultControls.Scaled(scale)
	pad := theme.Space08.DIPs(scale)
	ink := s.Ink
	if ink == (ui.Color{}) {
		ink = semantic.Accent.Foreground
	}

	var out ui.Handle
	ui.Key(c, s.Key, func() {
		ui.Scope(c, func(c *ui.Ctx) {
			st := ui.Use(c, func() *specimenState {
				return &specimenState{
					hovered: ui.NewState(false),
					pressed: ui.NewState(false),
				}
			})
			ringTarget := float32(0)
			if s.Selected {
				ringTarget = 1
			}
			ringSpec := Glide(inkDraw)
			if !s.Animate {
				ringSpec.Instant = true
			}
			ring := ui.AnimateFloat(c, ringTarget, ringSpec)

			pressedVal := float32(0)
			if st.pressed.Get(c) {
				pressedVal = 1
			}
			pressSpec := Glide(MotionQuick)
			if !s.Animate {
				pressSpec.Instant = true
			}
			press := ui.AnimateFloat(c, pressedVal, pressSpec)

			var states input.AccessStates = input.AccessFocusable
			if s.Selected {
				states |= input.AccessChecked | input.AccessSelected
			}

			renderCard := func(c *ui.Ctx, base ui.Handle) ui.Handle {
				ref := ui.UseRef(c)
				h := base
				if h.Key() == 0 {
					h = control.Button(c, s.Action, control.ButtonOpts{
						Label:         s.Title,
						Description:   s.Caption,
						Role:          input.RoleRadio,
						States:        states,
						PreserveFocus: true,
					})
				} else {
					h = h.OnClick(func(_ *ui.InputEvent) {
						if s.Action != nil {
							s.Action()
						}
					}).OnKeyDown(func(ev *ui.InputEvent) {
						if ev != nil && (ev.Key == input.KeyEnter || ev.Key == input.KeySpace) {
							if s.Action != nil {
								s.Action()
							}
							ev.StopPropagation()
						}
					}).PreserveFocus().Access(ui.Access{
						Role:        input.RoleRadio,
						Label:       s.Title,
						Description: s.Caption,
						States:      states,
					})
				}
				borderCol := semantic.Border.Variant
				if ref.IsFocusVisible() {
					borderCol = semantic.Border.Focused
				}
				h = h.Ref(ref).
					Focusable().
					Cursor(input.CursorPointer).
					PadAll(pad).
					Radius(controls.PanelRadius).
					W(ui.Flex(1)).Shrink(1).MinW(ui.Px(0)).
					Bg(semantic.Surface.Page).
					InteractiveOpts(ui.InteractiveOpts{
						Hover:    ui.Style{}.Bg(Blend(semantic.Surface.Page, semantic.Surface.Elevated, 0.5)).Border(ui.Border{Width: 1, Color: semantic.Border.Default}),
						HoverIn:  HoverInSpring(s.Animate),
						HoverOut: HoverOutSpring(s.Animate),
						Pressed:  st.pressed.Get(c),
					}).
					Border(ui.Border{Width: 1, Color: borderCol}).
					Input(ui.Input{
						OnPointerHover:  func(entered bool, _ *ui.InputEvent) { st.hovered.Set(entered) },
						OnPointerDown:   func(_ *ui.InputEvent) { st.pressed.Set(true) },
						OnPointerUp:     func(_ *ui.InputEvent) { st.pressed.Set(false) },
						OnPointerCancel: func(_ *ui.InputEvent) { st.pressed.Set(false) },
					}).
					Scale(1 - 0.012*press).
					DrawOver(func(cv *ui.Canvas, r geom.RectF) {
						if ring <= 0.001 {
							return
						}
						InkRing(cv, geom.RectF{X: r.X + 2, Y: r.Y + 2, W: r.W - 4, H: r.H - 4}, ink, 2*scale/theme.DefaultUIFontSize, s.Seed, ring)
					})
				h.Body(func() {
					ui.Col(c).W(ui.Pct(1)).Gap(theme.Space08.DIPs(scale)).Body(func() {
						ui.Box(c).W(ui.Pct(1)).Radius(controls.InnerRadius).Clip(ui.ClipRounded).Body(preview)
						ui.Col(c).W(ui.Pct(1)).Pad(ui.PadTRBL(0, theme.Space04.DIPs(scale), theme.Space02.DIPs(scale), theme.Space04.DIPs(scale))).
							Gap(theme.Space02.DIPs(scale)).Body(func() {
							pt := theme.TextDefault.Size(scale)
							ui.Text(c, s.Title, ui.TextStyle{
								Family:     theme.UIFontFamily,
								Size:       pt,
								LineHeight: theme.TextDefault.LineHeight(scale) / max(pt, 1),
								Weight:     600,
							}).Fg(semantic.Text.Heading).MaxLines(1)
							if s.Caption != "" {
								Label(c, s.Caption, theme.TextSmall, semantic.Text.Muted)
							}
						})
					})
				})
				return h
			}

			if s.Menu != nil {
				nonFocusable := false
				AttachContextMenu(c, semantic, s.Title, s.Menu, func(c *ui.Ctx, h ui.Handle) {
					out = renderCard(c, h)
				}, ContextMenuOpts{Focusable: &nonFocusable})
				return
			}
			out = renderCard(c, ui.Handle{})
		})
	})
	return out
}
