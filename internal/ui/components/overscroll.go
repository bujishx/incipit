package components

import (
	"cmp"
	"math"
	"time"

	"github.com/caelyreth/incipit/internal/ui/theme"
	rtmotion "ekesti.dev/etch/motion"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

const (
	// touchHoldTimeout releases a precise touchpad overscroll pull if the host
	// stops delivering events without an explicit ScrollPhaseEnded.
	touchHoldTimeout = 90 * time.Millisecond
	// scrollMaxStep caps one frame's physics step so a stalled frame eases
	// smoothly instead of jumping.
	scrollMaxStep = 50 * time.Millisecond
)

// OverscrollStyle configures one custom-offset surface's edge behavior on
// Etch's motion.ScrollState. Its rubber band reaches Share of the viewport
// (at least Minimum DIPs at DefaultUIFontSize) with Resistance, returning on a
// spring with period Response (seconds) and DampingRatio.
type OverscrollStyle struct {
	Share        float32
	Minimum      float32
	Resistance   float32
	Response     float32
	DampingRatio float32
}

// Overscroll presets for Incipit's custom-drawn / custom-offset surfaces.
var (
	OverscrollEditor = OverscrollStyle{
		Share: 0.35, Minimum: 120,
		Resistance: 0.4, Response: 0.55, DampingRatio: 1,
	}
	OverscrollPanel = OverscrollStyle{
		Share: 0.3, Minimum: 100,
		Resistance: 0.36, Response: 0.5, DampingRatio: 1,
	}
)

// Limit returns the rubber-band extent over viewport at uiFontSize.
func (s OverscrollStyle) Limit(viewport, uiFontSize float32) float32 {
	if uiFontSize <= 0 {
		uiFontSize = theme.DefaultUIFontSize
	}
	return max(s.Minimum*uiFontSize/theme.DefaultUIFontSize, viewport*s.Share)
}

// Spec builds an Etch motion.ScrollSpec with WheelOverscroll enabled for [low, high].
func (s OverscrollStyle) Spec(low, high, viewport, uiFontSize float32) rtmotion.ScrollSpec {
	resp := s.Response
	if resp <= 0 {
		resp = 0.7
	}
	damp := s.DampingRatio
	if damp <= 0 {
		damp = 1
	}
	omega := 2 * math.Pi / float64(resp)
	return rtmotion.ScrollSpec{
		MinOffset:        low,
		MaxOffset:        high,
		ViewportSize:     viewport,
		BounceStiffness:  omega * omega,
		BounceDamping:    2 * float64(damp) * omega,
		OverscrollResist: float64(s.Resistance),
		OverscrollLimit:  float64(s.Limit(viewport, uiFontSize)),
		WheelOverscroll:  true,
	}
}

// ScrollAxis drives one axis of a custom-offset scroll surface (Editor, Field,
// CodeBlock, Table) on top of Etch's motion.ScrollState with WheelOverscroll.
type ScrollAxis struct {
	state     rtmotion.ScrollState
	low, high float32
	last      time.Time
	touchAt   time.Time
	holding   bool
	synced    bool
	lastPos   float32
}

// Overscroll returns the visual edge displacement past [low, high], positive
// when pulled past the start edge and negative when pulled past the end edge.
func (a *ScrollAxis) Overscroll() float32 {
	if a == nil || !a.synced {
		return 0
	}
	off := a.state.Offset()
	clamped := max(a.low, min(off, a.high))
	return clamped - off
}

// Moving reports whether wheel smoothing, return bounce, or a held edge pull is active.
func (a *ScrollAxis) Moving() bool {
	if a == nil {
		return false
	}
	return a.state.Active() || a.holding
}

// WheelMoving reports whether discrete mouse-wheel smoothing is currently in flight.
func (a *ScrollAxis) WheelMoving() bool {
	if a == nil {
		return false
	}
	return a.state.WheelSmoothing()
}

// Snap places the axis immediately at pos and stops all active scroll/overscroll motion.
func (a *ScrollAxis) Snap(pos float32) {
	if a == nil {
		return
	}
	a.state.Snap(pos)
	a.holding = false
	a.last = time.Time{}
	a.touchAt = time.Time{}
	a.lastPos = pos
	a.synced = true
}

// CancelWheel stops any in-flight discrete mouse-wheel glide while allowing an
// active overscroll stretch to settle smoothly if present.
func (a *ScrollAxis) CancelWheel(pos float32) {
	if a == nil {
		return
	}
	if a.Overscroll() == 0 {
		a.Snap(pos)
		return
	}
	if a.state.WheelSmoothing() {
		a.state.AnimateTo(max(a.low, min(a.state.Offset(), a.high)))
	}
}

func (a *ScrollAxis) syncExternal(pos float32) {
	if !a.synced || pos != a.lastPos {
		a.Snap(pos)
	}
}

func (a *ScrollAxis) configure(spec rtmotion.ScrollSpec) {
	a.low, a.high = spec.MinOffset, spec.MaxOffset
	if a.holding {
		return
	}
	cur := a.state.Spec()
	if cur.MinOffset != spec.MinOffset ||
		cur.MaxOffset != spec.MaxOffset ||
		cur.ViewportSize != spec.ViewportSize ||
		cur.BounceStiffness != spec.BounceStiffness ||
		cur.BounceDamping != spec.BounceDamping ||
		cur.OverscrollResist != spec.OverscrollResist ||
		cur.OverscrollLimit != spec.OverscrollLimit ||
		cur.WheelOverscroll != spec.WheelOverscroll {
		a.state.Configure(spec)
	}
}

// ScrollAt applies one pointer scroll event to axis at now and returns the
// updated clamped content position.
func (s OverscrollStyle) ScrollAt(
	axis *ScrollAxis,
	position, delta, low, high, viewport, uiFontSize float32,
	event ui.InputEvent,
	now time.Time,
) float32 {
	if axis == nil {
		return position
	}
	rangeLow, rangeHigh := min(low, position), max(high, position)
	axis.syncExternal(position)
	axis.configure(s.Spec(rangeLow, rangeHigh, viewport, uiFontSize))

	evTime := now
	if evTime.IsZero() && event.Timestamp != 0 {
		evTime = time.Unix(0, 0).Add(event.Timestamp)
	}
	var phase, momentum input.ScrollPhase
	switch {
	case event.Momentum:
		momentum = cmp.Or(event.ScrollPhase, input.ScrollPhaseChanged)
	case event.Precise && event.DX == 0 && event.DY == 0 && event.ScrollPhase == input.ScrollPhaseNone:
		// Legacy/headless empty precise event signals fingers lifted.
		phase = input.ScrollPhaseEnded
	default:
		phase = event.ScrollPhase
	}

	wasMoving := axis.state.Active() || axis.holding
	if !event.Precise || event.Momentum || phase == input.ScrollPhaseEnded || phase == input.ScrollPhaseCancelled {
		axis.holding = false
	}

	axis.state.ApplyWheelEvent(delta, event.Precise, phase, momentum, scrollEventDur(event, evTime))

	if event.Precise && !event.Momentum && phase != input.ScrollPhaseEnded && phase != input.ScrollPhaseCancelled {
		off := axis.state.Offset()
		if off < rangeLow || off > rangeHigh {
			axis.holding = true
			axis.touchAt = evTime
		} else {
			axis.holding = false
		}
	}
	if !wasMoving && !evTime.IsZero() {
		axis.last = evTime
	}

	clamped := max(rangeLow, min(axis.state.Offset(), rangeHigh))
	axis.lastPos, axis.synced = clamped, true
	return clamped
}

// Step advances axis to now and returns the updated clamped content position
// and whether another animation frame is needed.
func (s OverscrollStyle) Step(
	axis *ScrollAxis,
	position, low, high, viewport, uiFontSize float32,
	now time.Time,
	animate bool,
) (float32, bool) {
	if axis == nil {
		return position, false
	}
	rangeLow, rangeHigh := min(low, position), max(high, position)
	axis.syncExternal(position)
	axis.configure(s.Spec(rangeLow, rangeHigh, viewport, uiFontSize))

	if !animate {
		if axis.state.Active() {
			axis.state.Step(time.Millisecond, true)
		}
		clamped := max(rangeLow, min(axis.state.Offset(), rangeHigh))
		if axis.holding || axis.state.Offset() != clamped {
			axis.Snap(clamped)
		} else {
			axis.lastPos, axis.synced = clamped, true
		}
		return clamped, false
	}

	var dt time.Duration
	if !axis.last.IsZero() && now.After(axis.last) {
		dt = min(now.Sub(axis.last), scrollMaxStep)
	}
	if !now.IsZero() && (axis.last.IsZero() || now.After(axis.last)) {
		axis.last = now
	}

	if axis.holding {
		if !axis.touchAt.IsZero() && now.Sub(axis.touchAt) >= touchHoldTimeout {
			axis.holding = false
			axis.state.ApplyWheelEvent(0, true, input.ScrollPhaseEnded, input.ScrollPhaseNone, scrollEventDur(ui.InputEvent{}, now))
		} else {
			clamped := max(rangeLow, min(axis.state.Offset(), rangeHigh))
			axis.lastPos, axis.synced = clamped, true
			return clamped, true
		}
	}

	if dt > 0 && axis.state.Active() {
		axis.state.Step(dt, false)
	}
	clamped := max(rangeLow, min(axis.state.Offset(), rangeHigh))
	axis.lastPos, axis.synced = clamped, true
	return clamped, axis.state.Active() || axis.holding
}

func scrollEventDur(ev ui.InputEvent, now time.Time) time.Duration {
	if ev.Timestamp > 0 {
		return ev.Timestamp
	}
	if !now.IsZero() {
		return now.Sub(time.Unix(0, 0))
	}
	return 0
}
