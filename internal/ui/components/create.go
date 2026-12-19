package components

import (
	"time"

	"github.com/caelyreth/incipit/internal/ui/theme"
	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/kit/control"
	"ekesti.dev/etch/ui"
)

const (
	DwellOpen  = 350 * time.Millisecond
	DwellClose = 250 * time.Millisecond
)

// CreateArea is a dashed area that makes a thing when clicked.
type CreateArea struct {
	Key                 string
	Label, Text         string
	Icon                IconName
	Reveal, LabelReveal float32
	LabelShift          float32
	Partial             bool
	Compact             bool
	Animate             bool
	Action              func()
}

type createAreaState struct {
	hovered *ui.State[bool]
	focused *ui.State[bool]
	pressed *ui.State[bool]
}

func (a CreateArea) View(c *ui.Ctx, semantic theme.Theme) ui.Handle {
	scale := UIFontSize(c)
	metrics := theme.DefaultControls.Scaled(scale)
	icon := a.Icon
	if icon == "" {
		icon = IconPlus
	}
	reveal, labelReveal := float32(1), float32(1)
	if a.Partial {
		reveal, labelReveal = a.Reveal, a.LabelReveal
	}

	var area ui.Handle
	ui.Key(c, a.Key, func() {
		st := ui.Use(c, func() *createAreaState {
			return &createAreaState{
				hovered: ui.NewState(false),
				focused: ui.NewState(false),
				pressed: ui.NewState(false),
			}
		})
		lit := st.hovered.Get(c) || st.focused.Get(c)
		hoverTarget := float32(0)
		if lit {
			hoverTarget = 1
		}
		hoverSpec := Glide(HoverOut)
		if !a.Animate {
			hoverSpec.Instant = true
		}
		hover := ui.AnimateFloat(c, hoverTarget, hoverSpec)
		pressTarget := float32(0)
		if st.pressed.Get(c) {
			pressTarget = 1
		}
		pressSpec := Glide(MotionQuick)
		if !a.Animate {
			pressSpec.Instant = true
		}
		press := ui.AnimateFloat(c, pressTarget, pressSpec)

		line := Blend(semantic.Border.Default, semantic.Accent.Foreground, hover)
		fill := Blend(ui.Transparent(), semantic.Accent.Tint, hover)
		ink := Blend(semantic.Text.Muted, semantic.Accent.Foreground, hover)

		area = control.Button(c, a.Action, control.ButtonOpts{
			Label:         a.Label,
			PreserveFocus: true,
		}).
			Focusable().
			W(ui.Pct(1)).H(ui.Px(metrics.Height)).Shrink(0).
			PadXY(theme.Space08.DIPs(scale), 0).
			Align(ui.AlignStart, ui.AlignCenter).
			Gap(theme.Space06.DIPs(scale)).
			Radius(metrics.Radius).
			Bg(fill).
			Scale(1 - 0.02*press).
			Input(ui.Input{
				OnPointerHover:  func(entered bool, _ *ui.InputEvent) { st.hovered.Set(entered) },
				OnPointerDown:   func(_ *ui.InputEvent) { st.pressed.Set(true) },
				OnPointerUp:     func(_ *ui.InputEvent) { st.pressed.Set(false) },
				OnPointerCancel: func(_ *ui.InputEvent) { st.pressed.Set(false) },
			}).
			OnFocus(func(visible bool) { st.focused.Set(visible) }).
			OnBlur(func() { st.focused.Set(false) }).
			Draw(func(cv *ui.Canvas, r geom.RectF) {
				DashedOutline(cv, r, metrics.Radius, 1, line)
			})
		if a.Compact {
			area = area.PadXY(0, 0).Align(ui.AlignCenter, ui.AlignCenter)
		}
		area.Body(func() {
			Icon(c, icon.SVG(), 16*scale/theme.DefaultUIFontSize, ink).Shrink(0).Opacity(reveal)
			if a.Compact {
				return
			}
			CenteredLabel(c, a.Text, theme.TextSmall, ink).MinW(ui.Px(0)).
				Opacity(labelReveal).TranslateX(a.LabelShift)
		})
	})
	return area
}

// CreateGap tracks dwell timing for revealable between-row create areas.
type CreateGap struct {
	open  bool
	at    int
	spent bool
	over  bool
	want  int
	since time.Time
	quiet time.Time
}

func (g *CreateGap) Open() (int, bool) { return g.at, g.open }
func (g *CreateGap) Over() bool        { return g.over }

type Clock interface {
	Now() time.Time
	After(d time.Duration)
}

func (g *CreateGap) Follow(c Clock, at int) (int, bool) {
	if now := c.Now(); now.Before(g.quiet) {
		g.Close()
		c.After(g.quiet.Sub(now))
		return g.at, false
	}
	if g.over {
		at = g.at
	}
	g.over = false
	current := -1
	if g.open {
		current = g.at
	}
	if g.spent && at >= 0 || !g.spent && at == current {
		g.since = time.Time{}
		return g.at, g.open
	}
	wait := DwellOpen
	if at < 0 {
		wait = DwellClose
	}
	if !g.wait(c, at, wait) {
		return g.at, g.open
	}
	if g.spent {
		g.spent = false
		return g.at, g.open
	}
	g.open, g.at = at >= 0, max(at, 0)
	return g.at, g.open
}

func (g *CreateGap) wait(c Clock, at int, d time.Duration) bool {
	now := c.Now()
	if g.since.IsZero() || g.want != at {
		g.want, g.since = at, now
	}
	if left := d - now.Sub(g.since); left > 0 {
		c.After(left)
		return false
	}
	g.since = time.Time{}
	return true
}

func (g *CreateGap) Hold(hovered bool) {
	g.over = hovered
}

func (g *CreateGap) HoldOver(over bool) {
	g.over = over
}

func (g *CreateGap) Use() {
	g.open, g.spent, g.since = false, true, time.Time{}
}

func (g *CreateGap) Hush(until time.Time) {
	if until.After(g.quiet) {
		g.quiet = until
	}
}

func (g *CreateGap) Close() {
	g.open, g.over, g.want, g.since = false, false, -1, time.Time{}
}
