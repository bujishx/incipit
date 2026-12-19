package theme

import (
	"math"
	"reflect"
	"sync"
	"time"

	"github.com/caelyreth/incipit/internal/ui/motion"
	"ekesti.dev/etch/ui"
)

// ThemeTransition is about how long a theme or accent change takes to
// settle from rest.
const ThemeTransition = 360 * time.Millisecond

// colorFrequency settles a channel's spring in about ThemeTransition.
const colorFrequency = float32(18)

// clockStart anchors monotonic frame clocks to wall-clock time so views and
// non-view callers (such as appearance changes) share one monotonic timeline.
var clockStart = time.Now()

type frameClockAnchor struct {
	offset time.Duration
}

// Transition carries the app's colors from one theme to the next. Every
// window reads the same one, so a change crosses the whole app together
// instead of each window snapping when it next happens to rebuild.
//
// Each color channel follows its target on a critically damped spring, so
// a change made while another is under way takes over at the speed the
// colors are already moving: flipping the theme back and forth eases
// through rather than jerking at each reversal.
type Transition struct {
	mu           sync.Mutex
	target       Theme
	targetValues []float32
	channels     []motion.Spring
	lastNow      time.Time
	set          bool
	settled      bool
}

// Now returns a monotonic timestamp in this transition's clock domain,
// suitable for callers outside a ui.Ctx (such as appearance switches).
func (t *Transition) Now() time.Time {
	wall := clockStart.Add(time.Since(clockStart))
	if t == nil {
		return wall
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.lastNow.After(wall) {
		return t.lastNow
	}
	t.lastNow = wall
	return wall
}

// FrameNow returns the current frame timestamp for c in this transition's
// clock domain. Must be called during UI build: it anchors once per ui.View
// via ui.Use so multiple windows and reopened windows stay synchronized with
// Now while preserving deterministic TestView stepping.
func (t *Transition) FrameNow(c *ui.Ctx) time.Time {
	if c == nil {
		return t.Now()
	}
	cNow := c.Now()
	anchor := ui.Use(c, func() *frameClockAnchor {
		return &frameClockAnchor{offset: t.Now().Sub(clockStart) - cNow}
	})
	now := clockStart.Add(anchor.offset + cNow)
	if t == nil {
		return now
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if now.Before(t.lastNow) {
		anchor.offset = t.lastNow.Sub(clockStart) - cNow
		now = t.lastNow
	} else {
		t.lastNow = now
	}
	return now
}

// Retarget heads every color for target from wherever it is at now.
func (t *Transition) Retarget(target Theme, now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if now.After(t.lastNow) {
		t.lastNow = now
	}
	if !t.set {
		t.place(target, now)
		return
	}
	// Bring every channel to now under the old target, then aim it at the
	// new one from there, keeping its velocity.
	t.step(now)
	t.target = target
	t.targetValues = channelsOf(target)
	t.settled = !t.step(now)
}

// Jump shows target at once, for an app that is not animating.
func (t *Transition) Jump(target Theme) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.place(target, time.Time{})
}

// At is the theme showing at now for settings, and whether it is still
// changing. A transition never told of settings yields them as they are.
func (t *Transition) At(settings Settings, now time.Time) (Theme, bool) {
	if t == nil {
		return settings.Semantic(), false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if now.After(t.lastNow) {
		t.lastNow = now
	}
	if !t.set {
		t.place(settings.Semantic(), now)
	}
	if t.settled {
		return t.target, false
	}
	moving := t.step(now)
	if !moving {
		t.settled = true
		return t.target, false
	}
	result := t.target
	colors := colorsOf(&result)
	for index, color := range colors {
		*color = ui.RGBA(
			float32(channel(t.channels[4*index]))/255,
			float32(channel(t.channels[4*index+1]))/255,
			float32(channel(t.channels[4*index+2]))/255,
			float32(channel(t.channels[4*index+3]))/255,
		)
	}
	return result, true
}

func (t *Transition) place(target Theme, now time.Time) {
	t.target, t.set, t.settled = target, true, true
	values := channelsOf(target)
	t.targetValues = values
	if cap(t.channels) < len(values) {
		t.channels = make([]motion.Spring, len(values))
	} else {
		t.channels = t.channels[:len(values)]
	}
	for index, value := range values {
		t.channels[index] = motion.NewSpring(value, now)
	}
}

// step advances every channel toward the target to now and reports whether
// any is still moving.
func (t *Transition) step(now time.Time) bool {
	moving := false
	for index, value := range t.targetValues {
		t.channels[index].Step(value, now, colorFrequency)
		moving = moving || t.channels[index].Moving()
	}
	return moving
}

func channel(spring motion.Spring) uint8 {
	return uint8(max(0, min(255, math.Round(float64(spring.Value())))))
}

// channelsOf lists theme's colors as straight RGBA [0..255] channels in field order.
func channelsOf(theme Theme) []float32 {
	colors := colorsOf(&theme)
	values := make([]float32, 0, 4*len(colors))
	for _, color := range colors {
		r, g, b, a := color.RGBA()
		if a <= 1e-6 {
			values = append(values, 0, 0, 0, 0)
			continue
		}
		values = append(values, r*255, g*255, b*255, a*255)
	}
	return values
}

var colorType = reflect.TypeFor[ui.Color]()

// colorsOf points at every color in theme, in field order.
func colorsOf(theme *Theme) []*ui.Color {
	colors := make([]*ui.Color, 0, 48)
	var walk func(reflect.Value)
	walk = func(value reflect.Value) {
		switch {
		case value.Type() == colorType:
			colors = append(colors, value.Addr().Interface().(*ui.Color))
		case value.Kind() == reflect.Struct:
			for index := range value.NumField() {
				walk(value.Field(index))
			}
		case value.Kind() == reflect.Array:
			for index := range value.Len() {
				walk(value.Index(index))
			}
		}
	}
	walk(reflect.ValueOf(theme).Elem())
	return colors
}
