package components

import (
	"github.com/caelyreth/incipit/internal/ui/theme"
	"ekesti.dev/etch/ui"
)

// Wordmark is Incipit's name as the app sets it wherever it names
// itself, size DIPs: the UI face, bold and drawn a little tight, in the
// text's ink, its full stop in the accent's, the two on one baseline.
func Wordmark(c *ui.Ctx, key string, semantic theme.Theme, size float32) ui.Handle {
	var out ui.Handle
	ui.Key(c, key, func() {
		out = ui.Row(c).Align(ui.AlignStart, ui.AlignEnd).Body(func() {
			ui.Text(c, "Incipit", ui.TextStyle{
				Family:        theme.UIFontFamily,
				Size:          size,
				Weight:        700,
				LetterSpacing: -0.02 * size,
			}).Fg(semantic.Text.Default).MaxLines(1)
			ui.Text(c, ".", ui.TextStyle{
				Family: theme.UIFontFamily,
				Size:   size,
				Weight: 700,
			}).Fg(semantic.Accent.Foreground).MaxLines(1)
		})
	})
	return out
}
