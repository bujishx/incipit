package motion

import (
	"sync/atomic"
	"time"

	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

// ScrollState mirrors a scrollable host container's mutable offsets and bounds
// for edge-physics calculation.
type ScrollState struct {
	X, Y       float32
	MaxX, MaxY float32
}

// EventTime converts a SurfaceEvent monotonic Timestamp duration into a time.Time,
// preserving zero when Timestamp is zero.
func EventTime(ts time.Duration) time.Time {
	if ts == 0 {
		return time.Time{}
	}
	return time.Unix(0, 0).Add(ts)
}

// Axis says which ways a surface scrolls.
type Axis uint8

const (
	Vertical Axis = 1 << iota
	Horizontal
)

// Overscroll holds the physical displacement of one scroll surface.
type Overscroll struct {
	x   Elastic
	y   Elastic
	rev atomic.Pointer[ui.State[uint64]]
}

func (o *Overscroll) state() *ui.State[uint64] {
	if st := o.rev.Load(); st != nil {
		return st
	}
	st := ui.NewState(uint64(0))
	if o.rev.CompareAndSwap(nil, st) {
		return st
	}
	return o.rev.Load()
}

func (o *Overscroll) bump() {
	if o == nil {
		return
	}
	if st := o.rev.Load(); st != nil {
		st.Set(st.Peek() + 1)
	}
}

// Handle takes scroll input the surface cannot use at an edge, and a
// touchpad move that crosses an edge in one event gets its exact remaining
// travel at once. Pulling back from a stretched edge returns to the
// content whatever passes through the edge.
func (o *Overscroll) Handle(
	event ui.InputEvent,
	state *ScrollState,
	axis Axis,
	limit float32,
	profile Profile,
) bool {
	if o == nil || state == nil || event.Kind != ui.EventPointerScroll {
		return false
	}
	dx, dy := float32(event.DX), float32(event.DY)
	if event.Mods&input.ModShift != 0 && dx == 0 {
		dx, dy = dy, 0
	}
	in := Phase(event.Precise, event.Momentum)
	if in == Direct && dx == 0 && dy == 0 {
		// An empty direct event: the fingers lifted.
		wasPulled := o.x.Offset() != 0 || o.y.Offset() != 0
		o.x.Lift()
		o.y.Lift()
		if wasPulled {
			o.bump()
		}
		return false
	}
	evTime := EventTime(event.Timestamp)
	handled := false
	if axis&Horizontal != 0 && dx != 0 {
		if position, ok := pull(&o.x, dx, state.X, state.MaxX, in, evTime, limit, profile); ok {
			state.X = position
			handled = true
		}
	} else {
		o.x.Observe(0, in, evTime)
	}
	if axis&Vertical != 0 && dy != 0 {
		if position, ok := pull(&o.y, dy, state.Y, state.MaxY, in, evTime, limit, profile); ok {
			state.Y = position
			handled = true
		}
	} else {
		o.y.Observe(0, in, evTime)
	}
	if handled {
		o.bump()
	}
	return handled
}

// Step advances both axes and reports whether another frame is needed.
func (o *Overscroll) Step(now time.Time, animate bool) (x, y float32, moving bool) {
	if o == nil {
		return 0, 0, false
	}
	x, mx := o.x.Step(now, animate)
	y, my := o.y.Step(now, animate)
	return x, y, mx || my
}

// Offset is the current visual displacement from both edges.
func (o *Overscroll) Offset() (x, y float32) {
	if o == nil {
		return 0, 0
	}
	return o.x.Offset(), o.y.Offset()
}

// Apply moves content by the current physical edge displacement.
func (o *Overscroll) Apply(c *ui.Ctx, content ui.Handle, animate bool) ui.Handle {
	if o == nil || c == nil {
		return content
	}
	st := o.state()
	st.Get(c)
	x, y, moving := o.Step(time.Unix(0, 0).Add(c.Now()), animate)
	if moving {
		st.Set(st.Peek() + 1)
	}
	if x != 0 || y != 0 {
		content = content.Translate(x, y)
	}
	return content
}

// Reset returns the surface to rest at its edge.
func (o *Overscroll) Reset() {
	if o == nil {
		return
	}
	wasPulled := o.x.Offset() != 0 || o.y.Offset() != 0
	o.x.Reset()
	o.y.Reset()
	if wasPulled {
		o.bump()
	}
}

// pull gives an axis the part of a scroll by delta that goes past an edge
// of content scrolled to position of maximum, and reports where the
// content goes and whether the input was taken. A wheel notch is left to
// the container until the content is at its edge, as the container glides
// notches there itself.
func pull(
	elastic *Elastic,
	delta, position, maximum float32,
	input InputPhase,
	at time.Time,
	limit float32,
	profile Profile,
) (float32, bool) {
	result := AxisScroll(elastic, delta, position, 0, maximum, input, at, limit, profile, AxisPolicy{
		EdgeTolerance: 0.5,
		Container:     true,
	})
	return result.Position, result.Handled
}

// AxisPolicy distinguishes a view that owns its scroll position from one
// where Etch owns ordinary scrolling and only edge input is intercepted.
type AxisPolicy struct {
	EdgeTolerance float32
	Container     bool
}

// AxisResult reports the new position and whether a host scroll container
// should consume this input. An owning viewport always consumes it.
type AxisResult struct {
	Position float32
	Handled  bool
}

// AxisScroll applies one axis of input of delta at at, allowing arbitrary
// content bounds. A container leaves notches and ordinary in-bounds input
// to Etch; an owning viewport handles all phases and exact bounds itself.
// Input past an edge carries the elastic: a touchpad's fingers by what
// goes past, anything else by the speed it brought (Elastic.Observe).
// Input going back from a carried edge takes the edge back first when the
// fingers hold it; otherwise it scrolls the content while the edge
// returns.
func AxisScroll(
	elastic *Elastic,
	delta, position, low, high float32,
	input InputPhase,
	at time.Time,
	limit float32,
	profile Profile,
	policy AxisPolicy,
) AxisResult {
	if elastic == nil {
		return AxisResult{Position: position}
	}
	if !policy.Container && input == Direct && elastic.phase == Notch && delta != 0 && elastic.offset != 0 {
		// A partial wheel increment can arrive as precise input. Keep
		// using the active wheel band instead of switching to a touchpad pull.
		if delta*elastic.offset < 0 {
			elastic.stretchWheel(-delta, 0, elastic.limit, elastic.spring, at)
			return AxisResult{Position: position, Handled: true}
		}
		delta = elastic.retract(delta, 0, at)
		if delta == 0 {
			return AxisResult{Position: position, Handled: true}
		}
	}
	elastic.Observe(delta, input, at)
	if !policy.Container {
		// A position the range left behind, as when the content shrank
		// under it, is where the range reaches: input scrolls it back in,
		// and only input going past it meets an edge.
		low, high = min(low, position), max(high, position)
	}
	if elastic.offset != 0 {
		rest := -elastic.Add(-delta, limit, input, profile)
		if rest == 0 {
			return AxisResult{Position: position, Handled: true}
		}
		if policy.Container && input != Direct {
			// Scrolling away from a carried edge: the container takes it
			// as it would, while the edge returns.
			return AxisResult{Position: position}
		}
		if policy.Container {
			return AxisResult{Position: max(low, min(position+rest, high)), Handled: true}
		}
		delta = rest
	}
	if !policy.Container {
		next := position + delta
		beyond := float32(0)
		switch {
		case next < low:
			beyond, next = low-next, low
		case next > high:
			beyond, next = high-next, high
		default:
			return AxisResult{Position: next, Handled: true}
		}
		elastic.Add(beyond, limit, input, profile)
		return AxisResult{Position: next, Handled: true}
	}
	beyond, edge := float32(0), position
	switch {
	case delta > 0 && position >= high-policy.EdgeTolerance:
		beyond = delta
	case delta < 0 && position <= low+policy.EdgeTolerance:
		beyond = delta
	case input == Notch:
		return AxisResult{Position: position}
	case position+delta > high:
		beyond, edge = position+delta-high, high
	case position+delta < low:
		beyond, edge = position+delta-low, low
	default:
		return AxisResult{Position: position}
	}
	elastic.Add(-beyond, limit, input, profile)
	return AxisResult{Position: edge, Handled: true}
}

// Phase converts native scroll flags to the shared edge-physics input phase.
func Phase(precise, momentum bool) InputPhase {
	if momentum {
		return Momentum
	}
	if precise {
		return Direct
	}
	return Notch
}
