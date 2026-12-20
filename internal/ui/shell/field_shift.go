package shell

import (
	"math"
	"slices"
	"time"

	"github.com/caelyreth/incipit/internal/ui/components"
	rtmotion "ekesti.dev/etch/motion"
	"ekesti.dev/etch/ui"
)

// shiftSpring is the field's [0..1] progress spring. Because it drives
// full-list DIP coordinates and scroll distances of several thousand DIPs
// through stageShift and along, a 1e-3 settle epsilon snaps 4+ DIPs on the
// final frame (4x the prior step at 60Hz, 8x at 120Hz). Using 1e-4 keeps the
// landing subpixel and velocity-matched across both 60Hz and 120Hz.
func shiftSpring(d time.Duration) rtmotion.SpringSpec {
	sp := components.Glide(d)
	sec := max(d.Seconds(), 0.001)
	omega := 2 * math.Pi / sec
	sp.SettleEps = 1e-4
	sp.VelocityEps = sp.SettleEps * omega
	return sp
}

// comeHome brings the field to where it goes home, at once or on the
// element's spring, taking the field from the wheel's notches still on
// their way.
func (s *State) comeHome(c *ui.Ctx, el ui.Node, animate bool) {
	if !s.field.home {
		return
	}
	s.field.axis.CancelWheel(s.field.scroll)
	if !animate {
		s.field.scroll, s.field.home, s.field.homing = s.field.homeTo, false, false
		s.field.axis.Snap(s.field.scroll)
		return
	}
	if !s.field.homing {
		jumpHandle(c, el, "scroll", s.field.scroll)
		s.field.homing = true
		c.RequestFrame()
		return
	}
	s.field.scroll = s.along(c, el, "scroll", s.field.scroll, s.field.homeTo)
	if s.field.scroll == s.field.homeTo {
		s.field.home, s.field.homing = false, false
	}
}

// shift moves the field to frames, the layout at rest of what f found: at
// once, or from what it drew on one spring, the change taking over from
// wherever one under way has got to.
func (s *State) shift(c *ui.Ctx, field ui.Node, frames []stageFrame, f found, shapes []shape, visTop, visBot float32, animate bool) []stageFrame {
	if s.field.shown == nil {
		s.field.shown, s.field.shownShape = map[string]card{}, map[string]shape{}
	}
	// The same cards laid out again while a change is under way, with no
	// action of their own, as the settings measure themselves as they come
	// in, go on with that change toward where they now stand: begun anew
	// at each, the change would stand still while they measure, and then
	// leap. They go on from where they are drawn over what is left of its
	// clock, so nothing leaps as they turn and all lands as it ends.
	moved := !slices.Equal(frames, s.field.rest)
	retarget := moved && s.field.from != nil && s.field.next == (change{}) &&
		slices.EqualFunc(frames, s.field.rest, func(a, b stageFrame) bool { return a.ID == b.ID })
	switch {
	case retarget:
		s.field.rest = frames
		switch {
		case s.field.now.depth == stageSwap:
			// A swap's cards rise each on its own part of the clock, from
			// where the swap began.
		case animate && s.field.changeT > lateTurn:
			// Turned late, what is left of the clock is too short to carry
			// them to where they now stand without a leap: the change
			// begins again from where they are drawn, and what goes along
			// with it from where it stands.
			s.field.from, s.field.changeFrom = s.field.drawn, 0
			s.field.starts = map[string]alongStart{}
			jumpHandle(c, field, "shift", 0)
			s.field.hold = true
		default:
			s.field.from, s.field.changeFrom = s.field.drawn, max(0, s.field.changeT)
		}
	case moved:
		// The field's first layout stands at once: there is nothing for it
		// to come from.
		first := s.field.rest == nil
		s.field.from, s.field.changeFrom = s.field.drawn, 0
		s.field.now = s.field.next
		s.field.next = change{}
		s.field.rest = frames
		s.field.swapAt = time.Time{}
		if s.field.now.depth == stageSwap {
			// What was drawn goes as it was. A card the new view shows too,
			// as a group's card that is its divider in the list, goes under
			// an id of its own, so it goes out as it stood and comes in
			// anew; the rest keep theirs, and what was drawn of them.
			shared := make(map[string]bool, len(frames))
			for _, fr := range frames {
				shared[fr.ID] = true
			}
			// Turned again before the last turn ended, a card going out
			// twice goes as the copy coming in, the one more of it shown.
			from := make([]stageFrame, 0, len(s.field.from))
			at := map[string]int{}
			for _, fr := range s.field.from {
				if id := "was:" + fr.ID; shared[fr.ID] {
					s.field.shown[id], s.field.shownShape[id] = s.field.shown[fr.ID], s.field.shownShape[fr.ID]
					fr.ID = id
				}
				if i, ok := at[fr.ID]; ok {
					from[i] = fr
					continue
				}
				at[fr.ID] = len(from)
				from = append(from, fr)
			}
			s.field.from = from
		}
		live := make(map[string]bool, len(frames)+len(s.field.from))
		for _, fr := range frames {
			live[fr.ID] = true
		}
		for _, fr := range s.field.from {
			live[fr.ID] = true
		}
		for id := range s.field.shown {
			if !live[id] {
				delete(s.field.shown, id)
				delete(s.field.shownShape, id)
			}
		}
		// What goes along with the change starts from where it stands.
		s.field.starts = map[string]alongStart{}
		if first || !animate {
			jumpHandle(c, field, "shift", 1)
		} else {
			jumpHandle(c, field, "shift", 0)
			s.field.hold = true
		}
	default:
		// An action that brought nothing new to lay out is spent: what is
		// written next is writing, not it.
		s.field.next = change{}
	}
	for i, cd := range f.cards {
		s.field.shown[cd.id] = cd
		s.field.shownShape[cd.id] = shapes[i]
	}
	t := float32(1)
	switch {
	case animate && s.field.hold:
		// Its first frame draws where everything was; the spring starts on
		// the next, so the time this one takes is not a leap.
		t = 0
	case animate && s.field.now.depth == stageSwap:
		if s.field.swapAt.IsZero() {
			s.field.swapAt = s.frameNow(c)
		}
		elapsed := s.frameNow(c).Sub(s.field.swapAt)
		t = max(0, min(1, float32(elapsed)/float32(components.MotionScene)))
		if t < 1 {
			c.RequestFrame()
		}
	case animate:
		// A change of the query glides on a spring, which the cards follow
		// as it goes: unhurried, and never past their places.
		t = components.FollowSpec(c, handleAnimKey{node: field.Key(), name: "shift"}, 1, shiftSpring(components.MotionScene), animate)
	}
	s.field.changeT, s.field.swapT = -1, -1
	if t >= 1 {
		// The frame a change ends on lands what goes along with it, as
		// the cards land, rather than leaving each its own spring to end.
		if s.field.from != nil {
			s.field.changeT = 1
		}
		s.field.from = nil
		s.field.drawn = frames
		return frames
	}
	s.field.changeT = t
	if s.field.now.depth == stageSwap {
		s.field.swapT = t
	}
	var exit stageRect
	for _, fr := range frames {
		if fr.ID == s.field.now.exit {
			exit = fr.Rect
		}
	}
	s.field.drawn = stageShift(s.field.from, frames, s.field.now.enter, exit, s.field.now.depth, visTop, visBot, rest(t, s.field.changeFrom))
	return s.field.drawn
}

// alongStart is where what goes along with a change stood, from, as the
// change had gone t of its way, going to to; own where it was turned
// late, and goes on a spring of its own.
type alongStart struct {
	from, to, t float32
	own         bool
}

// lateTurn is how far a change has gone past which what it moves, turned
// toward a new place, is no longer squeezed into what is left of its
// clock: that would cover the whole new way in its last few frames.
const lateTurn = 0.5

// rest is how far along what is left of a clock, from t0 on, t is.
func rest(t, t0 float32) float32 {
	if t0 >= 1 {
		return 1
	}
	return max(0, (t-t0)/(1-t0))
}

// along is what goes along with the field's change, named key, standing
// at now and going to target.
func (s *State) along(c *ui.Ctx, el ui.Node, key string, now, target float32) float32 {
	if t := s.field.changeT; t >= 0 {
		if s.field.now.depth == stageSwap {
			t = components.GlideEase(t)
		}
		st, ok := s.field.starts[key]
		if !ok || abs32(st.to-target) > 1e-3 {
			st = alongStart{from: now, to: target, t: t, own: t > lateTurn}
			s.field.starts[key] = st
		}
		if st.own {
			return followHandle(c, el, key, target, components.MotionScene, true)
		}
		v := st.from + (target-st.from)*rest(t, st.t)
		jumpHandle(c, el, key, v)
		return v
	}
	return followHandle(c, el, key, target, components.MotionScene, true)
}

// scopeGroup is the group the field is in, where a sheet may be filed:
// none at the top, in the trash, or in a smart folder.
