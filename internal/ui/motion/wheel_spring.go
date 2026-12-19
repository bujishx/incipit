package motion

import (
	"math"
	"time"
)

const (
	// A wheel's notches ride an overdamped spring of two time constants.
	// wheelSlow is its slow one: a notch sets off on it alone, so the
	// content goes toward where the notches take it at a speed that is
	// that distance over wheelSlow, and slows as a glide does, by the
	// same part of itself in each moment, rather than braking into place.
	// wheelTake is its quick one, by which speed brought from elsewhere,
	// as a pull's return at an edge, joins the glide.
	wheelSlow = 100 * time.Millisecond
	wheelTake = 25 * time.Millisecond
	// The spring rests where the eye can no longer tell.
	wheelSettle = float32(0.25)
	wheelStill  = float32(8)
)

// WheelSpring carries one axis of a mouse wheel's notches to what they
// scroll, a frame at a time, so a notch does not jump its whole distance
// at once: each sets off at once and glides to rest, and a run of them
// reads as one motion. A notch turned the other way drops the travel still
// to come, so the wheel answers at once.
type WheelSpring struct {
	position, to, velocity float32
	updated                time.Time
	moving                 bool
	lastTurn               time.Time
}

// Turn adds a wheel notch delta at now, reversing cleanly if opposite to
// remaining travel and preserving momentum if continuing in the same direction.
func (w *WheelSpring) Turn(delta float32, now time.Time) {
	if delta == 0 {
		return
	}
	if !w.moving {
		w.position, w.velocity, w.updated = w.to, 0, now
	}
	w.lastTurn = now
	if remaining := w.to - w.position; remaining*delta < 0 {
		w.to, w.velocity = w.position+delta, 0
	} else {
		w.to += delta
	}
	// It sets off at once on the glide, or keeps the speed it has if that is more.
	if glide := (w.to - w.position) / seconds32(wheelSlow); w.velocity*sign32(glide) < abs(glide) {
		w.velocity = glide
	}
	w.limit()
	w.moving = w.to != w.position || w.velocity != 0
}

// Carry injects an existing elastic return velocity when turning back from an edge.
func (w *WheelSpring) Carry(updated time.Time, speed float32) {
	w.updated = updated
	if speed != 0 {
		w.velocity = speed
		w.limit()
	}
}

// Step advances the wheel spring to now and returns the incremental travel since
// the previous Step along with whether the spring is still in flight.
func (w *WheelSpring) Step(now time.Time) (float32, bool) {
	if !w.moving {
		return 0, false
	}
	if w.updated.IsZero() {
		w.updated = now
	}
	dt := now.Sub(w.updated)
	if dt <= 0 {
		return 0, true
	}
	w.updated = now
	// Overdamped, solved exactly over dt as its two decays: what goes at
	// the glide's speed stays on the slow one, the rest dies on the quick.
	t := float64(dt.Seconds())
	slow, quick := -1/wheelSlow.Seconds(), -1/wheelTake.Seconds()
	x, v := float64(w.position-w.to), float64(w.velocity)
	b := (v - slow*x) / (quick - slow)
	a := x - b
	es, eq := math.Exp(slow*t), math.Exp(quick*t)
	next := w.to + float32(a*es+b*eq)
	w.velocity = float32(slow*a*es + quick*b*eq)
	delta := next - w.position
	w.position = next
	if abs(w.to-w.position) <= wheelSettle && abs(w.velocity) <= wheelStill {
		delta += w.Finish()
	}
	return delta, w.moving
}

// Finish completes any remaining wheel travel immediately and returns it.
func (w *WheelSpring) Finish() float32 {
	if !w.moving {
		return 0
	}
	rest := w.to - w.position
	w.position, w.velocity, w.moving = w.to, 0, false
	return rest
}

// Cancel discards all un-stepped wheel travel cleanly.
func (w *WheelSpring) Cancel() {
	*w = WheelSpring{}
}

// Remaining returns the wheel travel still pending delivery.
func (w WheelSpring) Remaining() float32 {
	if !w.moving {
		return 0
	}
	return w.to - w.position
}

// Velocity returns the current wheel velocity in DIPs per second.
func (w WheelSpring) Velocity() float32 {
	return w.velocity
}

// Moving reports whether the wheel still has un-settled or un-delivered travel.
func (w WheelSpring) Moving() bool {
	return w.moving
}

// Quiet reports how long has elapsed since the most recent wheel notch.
func (w WheelSpring) Quiet(now time.Time) time.Duration {
	if w.lastTurn.IsZero() {
		return 0
	}
	return max(0, now.Sub(w.lastTurn))
}

func (w *WheelSpring) limit() {
	bound := abs(w.to-w.position) / seconds32(wheelTake)
	w.velocity = max(-bound, min(w.velocity, bound))
}

func seconds32(d time.Duration) float32 { return float32(d.Seconds()) }

func sign32(v float32) float32 {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}
