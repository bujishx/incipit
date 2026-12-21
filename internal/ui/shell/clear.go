package shell

import (
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/gfx/text"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

// statsClear ends the counts beside the pill while a query is written, or
// narrowed by: "· Clear", in Afterglow, which clears it, as the field
// lane's Home does. It stands by what it changes, the count of what the
// query finds, leaving the pill its room for what is written; it comes and
// goes as the word count does, and takes no press while the place's
// actions stand where the counts are (away).
func (s *State) statsClear(c *ui.Ctx, semantic theme.Theme, size, lineH float32, ink ui.Color, spaceW, sepW float32, away, animate bool) {
	target := float32(0)
	if s.queryWritten() {
		target = 1
	}
	ui.Key(c, "stats-clear-scope", func() {
		ui.Scope(c, func(c *ui.Ctx) {
			shownCh := components.SpringChannel(c, "shown", target, components.MotionPanel, animate)
			shown := max(0, min(1, shownCh.Observe(c)))
			sec := ui.Row(c).H(ui.Px(lineH)).Shrink(0).Align(ui.AlignStart, ui.AlignCenter).Clip(ui.ClipRect)
			sec.Bind().Opacity(shownCh.Clamp(c, 0, 1))
			if shown <= 0.001 {
				sec.W(ui.Px(0))
				return
			}
			var clearW float32
			sec.Body(func() {
				ui.Text(c, "·", text.Style{
					Family:     theme.UIFontFamily,
					Size:       size,
					LineHeight: lineH / max(size, 1),
				}).Fg(ink).NoWrap().Shrink(0).PadXY(2*spaceW, 0)

				btn := ui.Row(c).H(ui.Px(lineH)).Shrink(0).Align(ui.AlignStart, ui.AlignCenter).
					PreserveFocus().Cursor(input.CursorDefault).
					Access(ui.Access{
						Role:    input.RoleButton,
						Label:   locales.ClearSearch(),
						Actions: input.ActionPress,
					})
				if target < 1 || away {
					btn.PassThrough().Disabled(true)
				} else {
					btn.OnClick(func(*ui.InputEvent) { s.goHome() })
				}
				components.Hint(c, semantic, btn, locales.ClearSearch(), s.binding(VerbHome), components.HintAbove)
				red := semantic.Status.Danger.Foreground
				btn.Body(func() {
					lbl := ui.Text(c, locales.ClearWord(), text.Style{
						Family:     theme.UIFontFamily,
						Size:       size,
						LineHeight: lineH / max(size, 1),
					}).Fg(red.ScaleAlpha(0.8)).NoWrap()
					if target >= 1 && !away {
						lbl.Interactive(ui.Interactive{
							Hover:  ui.Visual{}.Fg(red),
							Spring: components.HoverInSpring(animate),
						})
					}
				})
				clearW, _ = measureText(c, 0, locales.ClearWord(), text.Style{Family: theme.UIFontFamily, Size: size})
			})
			if shown < 0.999 {
				sec.W(ui.Px((4*spaceW + sepW + clearW) * shown))
			}
		})
	})
}
