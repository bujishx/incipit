// Package showcase draws a scripted showcase: a real page, typed by an
// internal/app/showcase player, kept centered on a small stage as it grows.
package settings

import (
	"math"
	"sync"
	"time"

	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/editor/engine"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/internal/ui/motion"
	"github.com/caelyreth/incipit/internal/ui/page"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/gfx/text"
	"github.com/ekesti/etch/ui"
)

const (
	// centerFrequency is how the page recenters as the text grows: slower
	// than the caret, so the line drifts into place behind the typing
	// rather than jumping with each character.
	centerFrequency = float32(9)
	// dimmed is a showcase's strength while its feature is off: it still
	// shows what the feature would do, as a suggestion.
	dimmed = float32(0.55)
)

// ShowcaseStage is one policy's showcase, as wide as its container and
// Height tall: the Editor page shows each policy by it, and the
// onboarding each answer to a choice.
type ShowcaseStage struct {
	Key    string
	Script policy.Showcase
	// Policy is the policy shown, and Values the person's policy values.
	Policy string
	Values policy.Values
	Theme  theme.Theme
	Prose  theme.ProseStyle
	Height float32
	// Padding is the least margin around the text.
	Padding float32
	Radius  float32
	// Off dims the stage, for a feature that is turned off.
	Off bool
	// Animate plays the script; without it the finished page shows still.
	Animate bool
}

const showcaseInitsPerFrame = 2

type showcaseBudget struct {
	at    time.Time
	count int
}

var (
	showcaseBudgetMu sync.Mutex
	showcaseBudgets  = map[*text.System]showcaseBudget{}
)

func claimShowcaseInitSlot(sys *text.System, now time.Time) bool {
	if sys == nil {
		return true
	}
	showcaseBudgetMu.Lock()
	defer showcaseBudgetMu.Unlock()
	b := showcaseBudgets[sys]
	if b.at != now {
		b.at = now
		b.count = 0
	}
	if b.count >= showcaseInitsPerFrame {
		return false
	}
	if len(showcaseBudgets) > 64 {
		clear(showcaseBudgets)
	}
	b.count++
	showcaseBudgets[sys] = b
	return true
}

type stageState struct {
	player  *appsettings.ShowcasePlayer
	element *page.Element
	textSys *text.System
	at      motion.Rect
	placed  bool
	mounted bool
	ready   bool
	boxRef  *ui.Ref
	rev     *ui.State[uint64]
	wait    time.Duration
}

// View builds one leaf box. Everything that moves happens in its drawing:
// the player advances, the page paints and recenters at the display's
// rate without rebuilding the view, and a stage scrolled out of sight
// paints nothing and so plays nothing.
func (s ShowcaseStage) View(c *ui.Ctx) {
	ui.Key(c, s.Key, func() {
		ui.Scope(c, func(c *ui.Ctx) {
			animate := s.Animate && !c.Env().Preferences.ReduceMotion
			state := ui.Use(c, func() *stageState { return &stageState{} })
			state.boxRef = ui.UseRef(c)
			state.rev = ui.Use(c, func() *ui.State[uint64] { return ui.NewState[uint64](0) })
			_ = state.rev.Get(c)
			if sys := c.TextSystem(); sys != nil {
				state.textSys = sys
			}
			now := time.Unix(0, 0).Add(c.Now())
			if state.player != nil {
				state.player.Configure(s.Values, now)
			} else if animate && !state.mounted {
				// Defer heavy engine/editor construction off the mount frame so
				// expanding the Editor settings wall stays responsive.
				state.mounted = true
				c.RequestFrame()
			}
			if state.textSys != nil && state.element != nil {
				state.element.SetTextSystem(state.textSys)
			}
			box := ui.Box(c).Ref(state.boxRef).W(ui.Pct(1)).H(ui.Px(s.Height)).
				Radius(s.Radius).Bg(s.Theme.Surface.Page).
				Border(ui.Border{Width: 1, Color: s.Theme.Border.Variant}).Clip(ui.ClipRounded)
			box.Draw(func(p *ui.Canvas, rect geom.RectF) {
				state.paint(p, rect, s, animate)
			})
			if animate && state.wait > 0 {
				c.WakeAfter(state.wait)
			}
		})
	})
}

// open is the stage's page over a loop's engine: each loop is a new page,
// and motion from the last one has no meaning for it.
func (st *stageState) open(e *engine.Engine) appsettings.ShowcasePage {
	ed := page.NewEditor(e, appsettings.ShowcaseView)
	st.element = page.NewElement(ed)
	if st.textSys != nil {
		st.element.SetTextSystem(st.textSys)
	}
	st.placed = false
	return ed
}

func (st *stageState) paint(p *ui.Canvas, rect geom.RectF, s ShowcaseStage, animate bool) {
	now := time.Unix(0, 0).Add(p.Now())
	if st.player == nil {
		if animate && (!st.ready || !claimShowcaseInitSlot(st.textSys, now)) {
			st.ready = true
			if st.boxRef != nil {
				st.boxRef.RequestDraw()
			}
			return
		}
		st.player = appsettings.NewShowcasePlayer(s.Script, s.Policy, s.Values, st.open, now)
	}
	next := now
	if animate {
		next = st.player.Advance(now)
	} else {
		st.player.Finish()
	}
	if st.element == nil {
		return
	}
	el := st.element
	el.Theme, el.Prose = s.Theme, s.Prose

	// The page centers the text it has: a line grows from the middle, and
	// a second line lifts the first. The offset lands on whole device
	// pixels so glyphs stay as crisp as anywhere else in the app.
	wrap := max(1, float32(rect.W)-2*s.Padding)
	contentW, contentH := el.Still(wrap)
	target := geom.RectF{
		X: float64((float32(rect.W) - min(contentW, wrap)) / 2),
		Y: float64((float32(rect.H) - max(contentH, s.Prose.LineHeight())) / 2),
	}
	if !st.placed || !animate {
		st.at.Hide()
		st.placed = contentH > 0
	}
	st.at.Step(target, now, centerFrequency, animate)
	at := st.at.Value()
	scale := max(float32(1), p.Scale())
	x, y := snap(float32(at.X), scale), snap(float32(at.Y), scale)
	area := text.Rect{X: float32(rect.X) + x, Y: float32(rect.Y) + y, W: wrap, H: float32(rect.H) - y}
	radii := [4]float32{s.Radius, s.Radius, s.Radius, s.Radius}
	p.PushRoundedClip(rect, radii)
	el.PaintStillAt(p, area, now)
	// A curtain of the page's own color fades the story in and out at
	// each loop, and dims it while the feature is off.
	strength := float32(1)
	if animate {
		strength = st.player.Opacity(now)
	}
	if s.Off {
		strength *= dimmed
	}
	if strength < 1 {
		p.FillRoundedRect(rect, radii, s.Theme.Surface.Page.ScaleAlpha(1-strength))
	}
	p.PopClip()
	if !animate || st.boxRef == nil {
		st.wait = 0
		return
	}
	if st.at.Moving() || st.player.Opacity(now) < 1 || el.Animating() {
		st.wait = 0
		st.boxRef.RequestDraw()
	} else if wait := next.Sub(now); wait > 0 {
		w := min(wait, time.Second)
		if st.wait != w {
			st.wait = w
			st.rev.Touch()
		}
	} else {
		st.wait = 0
		st.boxRef.RequestDraw()
	}
}

func snap(value, scale float32) float32 {
	if scale <= 0 {
		scale = 1
	}
	return float32(math.Round(float64(value*scale))) / scale
}
