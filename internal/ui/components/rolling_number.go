package components

import (
	"ekesti.dev/etch/gfx/text"
	"ekesti.dev/etch/i18n"
	"ekesti.dev/etch/ui"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
)

// RollingNumber animates integer changes by sliding old and new digits
// vertically inside a width-animated clip box.
type RollingNumber struct {
	ready   bool
	current int
	seq     int
	entries []rollEntry
}

type rollEntry struct {
	seq      int
	value    int
	mountDir float32 // +1 enters from below, -1 enters from above, 0 initial
	exitDir  float32 // +1 exits upward (-lineH), -1 exits downward (+lineH)
	active   bool
}

func measureTextWidth(c *ui.Ctx, txt, features string, size float32) float32 {
	var sys *text.System
	if c != nil && c.TextSystem() != nil {
		sys = c.TextSystem()
	} else {
		sys = text.Shared()
	}
	l := sys.Layout(text.Params{
		Text: txt,
		Style: text.Style{
			Family:   theme.UIFontFamily,
			Size:     size,
			Features: features,
		},
		NoWrap: true,
	})
	if l == nil {
		return 0
	}
	return l.Width
}

// View renders the current value with tabular numerals and returns the
// animated width.
func (n *RollingNumber) View(c *ui.Ctx, key string, value int, size, lineH float32, ink ui.Color, animate bool) float32 {
	if !n.ready {
		n.ready = true
		n.current = value
		n.seq = 1
		n.entries = []rollEntry{{seq: 1, value: value, active: true}}
	} else if value != n.current {
		dir := float32(-1)
		if value > n.current {
			dir = 1
		}
		n.current = value
		if !animate {
			n.seq++
			n.entries = []rollEntry{{seq: n.seq, value: value, active: true}}
		} else {
			for i := range n.entries {
				if n.entries[i].active {
					n.entries[i].active = false
					n.entries[i].exitDir = dir
				}
			}
			n.seq++
			n.entries = append(n.entries, rollEntry{
				seq:      n.seq,
				value:    value,
				mountDir: dir,
				active:   true,
			})
		}
	}
	if !animate && len(n.entries) > 1 {
		n.entries = []rollEntry{{seq: n.seq, value: n.current, active: true}}
	}

	targetW := measureTextWidth(c, Thousands(n.current), "tnum", size)
	spring := Settle(MotionPanel)
	var w float32
	ui.Key(c, key, func() {
		wSpec := spring
		if !animate {
			wSpec.Instant = true
		}
		wCh := ui.Spring(c, targetW, wSpec)
		w = max(0, wCh.Value())

		ui.Scope(c, func(c *ui.Ctx) {
			curW := max(0, wCh.Observe(c))

			pruneTick := ui.UseState(c, 0)
			_ = pruneTick.Get(c)
			inBuild := true
			defer func() { inBuild = false }()

			kept := n.entries[:0]
			ui.Box(c).Size(ui.Px(curW), ui.Px(lineH)).Shrink(0).Clip(ui.ClipRect).Body(func() {
				for i := range n.entries {
					e := n.entries[i]
					yTarget := float32(0)
					aTarget := float32(1)
					if !e.active {
						yTarget = -e.exitDir
						aTarget = 0
					}
					initialY := e.mountDir
					initialA := float32(1)
					if e.mountDir != 0 {
						initialA = 0
					}
					y := ui.Channel{}.Add(c, yTarget)
					a := ui.Channel{}.Add(c, aTarget)
					settled := false
					ui.Key(c, e.seq, func() {
						exitSettled := ui.Use[bool](c)
						if animate {
							y = ui.Spring(c, yTarget, spring, initialY)
							a = ui.Spring(c, aTarget, spring, initialA)
							e.mountDir = 0
						}
						if !e.active && animate {
							ui.OnSettle(c, a, func() {
								*exitSettled = true
								if !inBuild {
									pruneTick.Update(func(v int) int { return v + 1 })
								}
							})
						}
						settled = *exitSettled
						ui.Text(c, Thousands(e.value), ui.TextStyle{
							Family:     theme.UIFontFamily,
							Size:       size,
							LineHeight: lineH / max(size, 1),
							Features:   "tnum",
						}).NoWrap().Fg(ink).Pos(0, 0).Bind().TranslateY(ui.Lerp(c, 0, lineH, y)).Opacity(a)
					})

					if e.active || (animate && !settled) {
						kept = append(kept, e)
					}
				}
			})
			n.entries = kept
		})
	})
	return w
}

// AnimatedText renders a single-line label inside a spring-animated width
// clip box and returns the current animated width.
func AnimatedText(c *ui.Ctx, key, txt string, size, lineH float32, ink ui.Color, animate bool) float32 {
	targetW := measureTextWidth(c, txt, "", size)
	var w float32
	ui.Key(c, key, func() {
		wSpec := Settle(MotionPanel)
		if !animate {
			wSpec.Instant = true
		}
		wCh := ui.Spring(c, targetW, wSpec)
		w = max(0, wCh.Value())
		ui.Scope(c, func(c *ui.Ctx) {
			curW := max(0, wCh.Observe(c))
			ui.Box(c).Size(ui.Px(curW), ui.Px(lineH)).Shrink(0).Clip(ui.ClipRect).Body(func() {
				ui.Text(c, txt, ui.TextStyle{
					Family:     theme.UIFontFamily,
					Size:       size,
					LineHeight: lineH / max(size, 1),
				}).NoWrap().Fg(ink).Pos(0, 0)
			})
		})
	})
	return w
}

// Thousands writes n with locale-appropriate thousands grouping.
func Thousands(n int) string {
	return i18n.FormatInt(i18n.Locale(), int64(n))
}

// Bytes formats a byte count using Finder decimal units.
func Bytes(n int64) string {
	switch {
	case n < 1000:
		return locales.Bytes(i18n.FormatInt(i18n.Locale(), n))
	case n < 1_000_000:
		return locales.Kilobytes(i18n.FormatInt(i18n.Locale(), (n+500)/1000))
	}
	return Megabytes(n)
}

// Megabytes formats a byte count in megabytes to one decimal place.
func Megabytes(n int64) string {
	return locales.Megabytes(i18n.FormatNumber(i18n.Locale(), float64(n)/1e6,
		i18n.NumberOptions{MinFractionDigits: 1, MaxFractionDigits: 1}))
}
