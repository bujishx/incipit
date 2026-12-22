package shell

import (
	"math"
	"slices"
	"time"

	rtmotion "ekesti.dev/etch/motion"
	"ekesti.dev/etch/ui"
	"github.com/caelyreth/incipit/internal/ui/components"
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
		s.field.homing = false
		s.field.homingCh = ui.Channel{}
		return
	}
	s.field.axis.CancelWheel(s.field.scroll)
	if !animate {
		s.field.scroll, s.field.home, s.field.homing = s.field.homeTo, false, false
		s.field.homingCh = ui.Channel{}
		s.field.axis.Snap(s.field.scroll)
		return
	}
	if s.field.changeT >= 0 {
		if s.field.homing {
			if s.field.shiftActive && s.field.homingCh != (ui.Channel{}) {
				s.field.scroll = springHandle(c, el, "scroll", s.field.homeTo, components.MotionScene, true).Value()
			}
			s.field.homing = false
			s.field.homingCh = ui.Channel{}
		}
		scroll0 := s.field.scroll
		if over := s.field.axis.Overscroll(); over != 0 {
			scroll0 -= over
			s.field.axis.Snap(s.field.scroll)
		}
		s.field.scroll = s.along(c, el, "scroll", scroll0, s.field.homeTo)
		if s.field.scroll == s.field.homeTo {
			s.field.home, s.field.homing = false, false
			s.field.homingCh = ui.Channel{}
			s.field.axis.Snap(s.field.scroll)
		}
		return
	}
	if !s.field.homing {
		s.field.homingCh = springHandle(c, el, "scroll", s.field.scroll, components.MotionScene, false)
		s.field.homing = true
		c.RequestFrame()
		return
	}
	ch := springHandle(c, el, "scroll", s.field.homeTo, components.MotionScene, true)
	s.field.homingCh = ch
	s.field.scroll = ch.Value()
	if !ch.Active(c) && abs32(s.field.scroll-s.field.homeTo) < 0.05 {
		s.field.scroll = s.field.homeTo
		s.field.home, s.field.homing = false, false
		s.field.homingCh = ui.Channel{}
		return
	}
	ui.OnSettle(c, ch, func() { s.markDirty() })
}

type shiftAnimKey struct {
	node ui.NodeKey
	gen  uint64
}

type liveShift struct {
	ch    ui.Channel
	gen   uint64
	t     float32
	valid bool
}

// peekShift reads the live L1 progress of an active non-swap shift without
// subscribing the enclosing scope to per-frame rebuilds, and syncs s.field.scroll
// before scroll-range clamping or place transitions inspect it.
func (s *State) peekShift(c *ui.Ctx, field ui.Node, animate bool) liveShift {
	if !animate || !s.field.shiftActive || s.field.from == nil || s.field.now.depth == stageSwap {
		return liveShift{t: -1}
	}
	sp := shiftSpring(components.MotionScene)
	var ch ui.Channel
	gen := s.field.shiftGen
	ui.Key(c, shiftAnimKey{node: field.Key(), gen: gen}, func() {
		ch = ui.Spring(c, 1, sp, 0)
	})
	t := max(0, min(1, ch.Value()))
	if !ch.Active(c) && t >= 1-float32(sp.SettleEps) {
		t = 1
	}
	if st, ok := s.field.starts["scroll"]; ok {
		if s.field.home {
			s.field.scroll = st.from + (st.to-st.from)*rest(t, st.t)
		} else {
			delete(s.field.starts, "scroll")
		}
	}
	return liveShift{ch: ch, gen: gen, t: t, valid: true}
}

// snapshotShiftFrames evaluates the live card frames at progress u directly
// from s.field.shiftTracks when present so any per-track origin alignment
// matches what cards.go rendered on screen.
func (s *State) snapshotShiftFrames(visTop, visBot, u float32) []stageFrame {
	if len(s.field.shiftTracks) == 0 {
		return stageShift(s.field.from, s.field.rest, s.field.shiftEnter, s.field.shiftExit, s.field.now.depth, visTop, visBot, u)
	}
	u = max(0, min(1, u))
	stays := make(map[string]bool, len(s.field.rest))
	for _, fr := range s.field.rest {
		stays[fr.ID] = true
	}
	eval := func(id string, sz stageSize) (stageFrame, bool) {
		tr, ok := s.field.shiftTracks[id]
		if !ok {
			return stageFrame{}, false
		}
		fade := u
		if tr.fadeEnd > tr.fadeStart {
			fade = max(0, min(1, (u-tr.fadeStart)/(tr.fadeEnd-tr.fadeStart)))
		}
		return stageFrame{
			ID:    id,
			Size:  sz,
			Rect:  stageLerpRect(tr.startRect, tr.endRect, u),
			Shown: stageLerp(tr.startShown, tr.endShown, fade),
		}, true
	}
	frames := make([]stageFrame, 0, len(s.field.from)+len(s.field.rest))
	if u < 1 {
		for _, fr := range s.field.from {
			if stays[fr.ID] {
				continue
			}
			if out, ok := eval(fr.ID, fr.Size); ok {
				frames = append(frames, out)
			}
		}
	}
	for _, fr := range s.field.rest {
		if out, ok := eval(fr.ID, fr.Size); ok {
			frames = append(frames, out)
		} else {
			frames = append(frames, fr)
		}
	}
	return frames
}

// shift moves the field to frames, the layout at rest of what f found: at
// once, or from what it drew on one spring, the change taking over from
// wherever one under way has got to.
func (s *State) shift(c *ui.Ctx, field ui.Node, frames []stageFrame, f found, shapes []shape, visTop, visBot float32, animate bool, live liveShift) []stageFrame {
	if s.field.shown == nil {
		s.field.shown, s.field.shownShape = map[string]card{}, map[string]shape{}
	}
	// If an L1 shift is currently in flight, snapshot its live GPU progress
	// before deciding whether this build interrupts or retargets it.
	liveT := float32(-1)
	if live.valid {
		liveT = live.t
		u := rest(liveT, s.field.changeFrom)
		s.field.drawn = s.snapshotShiftFrames(visTop, visBot, u)
		if st, ok := s.field.starts["poise-x"]; ok {
			s.field.poise.X = st.from + (st.to-st.from)*rest(liveT, st.t)
		}
		if st, ok := s.field.starts["poise-y"]; ok {
			s.field.poise.Y = st.from + (st.to-st.from)*rest(liveT, st.t)
		}
		if st, ok := s.field.starts["pill-y"]; ok {
			s.field.pillY = st.from + (st.to-st.from)*rest(liveT, st.t)
		}
		if st, ok := s.field.starts["held-above"]; ok {
			s.field.heldAbove = st.from + (st.to-st.from)*rest(liveT, st.t)
		}
		if st, ok := s.field.starts["held-below"]; ok {
			s.field.heldBelow = st.from + (st.to-st.from)*rest(liveT, st.t)
		}
		if st, ok := s.field.starts["pin"]; ok {
			s.field.pin = st.from + (st.to-st.from)*rest(liveT, st.t)
		}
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
	curProgress := s.field.changeT
	if liveT >= 0 {
		curProgress = liveT
	}
	switch {
	case retarget:
		s.field.rest = frames
		switch {
		case s.field.now.depth == stageSwap:
			// A swap's cards rise each on its own part of the clock, from
			// where the swap began.
		case animate && curProgress > lateTurn:
			// Turned late, what is left of the clock is too short to carry
			// them to where they now stand without a leap: the change
			// begins again from where they are drawn, and what goes along
			// with it from where it stands.
			s.field.from, s.field.changeFrom = s.field.drawn, 0
			s.field.starts = map[string]alongStart{}
			s.field.shiftGen++
		default:
			s.field.from, s.field.changeFrom = s.field.drawn, max(0, curProgress)
			s.field.starts = map[string]alongStart{}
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
			s.field.from = nil
			s.field.shiftActive = false
			s.field.shiftTracks = nil
		} else if s.field.now.depth == stageSwap {
			s.field.hold = true
			s.field.shiftActive = false
			s.field.shiftTracks = nil
		} else {
			s.field.shiftGen++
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
		// Its first frame draws where everything was; the swap clock starts on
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
	case animate && s.field.from != nil:
		// A change of the query or group glides on a single L1 spring channel;
		// cards and horizon bind to it directly with zero L2 rebuilds during flight.
		sp := shiftSpring(components.MotionScene)
		var ch ui.Channel
		if live.valid && s.field.shiftGen == live.gen {
			ch = live.ch
		} else {
			ui.Key(c, shiftAnimKey{node: field.Key(), gen: s.field.shiftGen}, func() {
				ch = ui.Spring(c, 1, sp, 0)
			})
		}
		s.field.shiftCh = ch
		t = max(0, min(1, ch.Value()))
		if !ch.Active(c) && t >= 1-float32(sp.SettleEps) {
			t = 1
		} else {
			ui.OnSettle(c, ch, func() { s.markDirty() })
		}
	}
	s.field.changeT, s.field.swapT = -1, -1
	if t >= 1 {
		// The frame a change ends on lands what goes along with it, as
		// the cards land, rather than leaving each its own spring to end.
		if s.field.from != nil {
			s.field.changeT = 1
		}
		s.field.from = nil
		s.field.shiftActive = false
		s.field.shiftTracks = nil
		s.field.drawn = frames
		return frames
	}
	s.field.changeT = t
	if s.field.now.depth == stageSwap {
		s.field.swapT = t
		s.field.shiftActive = false
		s.field.shiftTracks = nil
	} else {
		s.field.shiftActive = true
	}
	var exit stageRect
	for _, fr := range frames {
		if fr.ID == s.field.now.exit {
			exit = fr.Rect
		}
	}
	s.field.shiftEnter, s.field.shiftExit = s.field.now.enter, exit
	if s.field.shiftActive {
		s.field.shiftTracks = stageShiftTracks(s.field.from, frames, s.field.now.enter, exit, s.field.now.depth)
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
			st = alongStart{from: now, to: target, t: t, own: !s.field.shiftActive && t > lateTurn}
			s.field.starts[key] = st
		}
		if st.own {
			return springHandle(c, el, key, target, components.MotionScene, true).Observe(c)
		}
		v := st.from + (target-st.from)*rest(t, st.t)
		if !s.field.shiftActive {
			springHandle(c, el, key, v, components.MotionScene, false)
		}
		return v
	}
	return springHandle(c, el, key, target, components.MotionScene, true).Observe(c)
}

func (s *State) alongRange(key string, fallback float32) (float32, float32) {
	if st, ok := s.field.starts[key]; ok {
		if st.t != s.field.changeFrom {
			if 1-st.t <= 1e-4 {
				return st.to, st.to
			}
			from := st.to - (st.to-st.from)*(1-s.field.changeFrom)/(1-st.t)
			return from, st.to
		}
		return st.from, st.to
	}
	return fallback, fallback
}

// scopeGroup is the group the field is in, where a sheet may be filed:
// none at the top, in the trash, or in a smart folder.
