package shell

import (
	"slices"
	"time"

	rtmotion "ekesti.dev/etch/motion"
	"ekesti.dev/etch/ui"
	"github.com/caelyreth/incipit/internal/ui/components"
)

// The field's order is one the eye can read (field-and-desk.md §4.7.5): a
// ranked field stands by nearness to the pill, and an exact order is the
// list's (list.go); a sort chosen stands as its ribbon, the order of
// itself as none; and what arrives, made, moved, put back or pinned, stands where the
// order puts it, the field bringing it into view and marking it a moment.

// arrivalFor is how long what arrives is marked.
const arrivalFor = 1200 * time.Millisecond

// arrival is when the field first looked for something arriving, and
// when it first showed it.
type arrival struct{ looked, seen time.Time }

// arrive marks ids, rows or cards, as arriving.
func (s *State) arrive(ids ...string) {
	if s.field.arrivals == nil {
		s.field.arrivals = map[string]arrival{}
	}
	for _, id := range ids {
		s.field.arrivals[id] = arrival{}
	}
}

// arrivalAt is how strongly id is marked as arriving at now: from full,
// easing away over arrivalFor from when it was first shown.
func (s *State) arrivalAt(id string, now time.Time) float32 {
	a, ok := s.field.arrivals[id]
	if !ok || a.seen.IsZero() {
		return 0
	}
	t := float32(now.Sub(a.seen)) / float32(arrivalFor)
	if t >= 1 || t < 0 {
		return 0
	}
	return (1 - t) * (1 - t)
}

// reveal brings what arrives into view as the field first shows it, f's
// cards at frames; and lets go of what has been marked its while, or was
// never shown in it.
func (s *State) reveal(c *ui.Ctx, frames []stageFrame, f found) {
	// The row the keys go to is brought into view as well.
	if s.field.chosen != s.field.shownChosen {
		if r, ok := s.field.rowRects[s.field.chosen]; ok {
			s.inView(r)
		}
		s.field.shownChosen = s.field.chosen
	}
	if len(s.field.arrivals) == 0 {
		ui.Key(c, "field-arrivals-tween", func() {
			_ = ui.Tween(c, false, 0, 1, rtmotion.TweenSpec{Duration: arrivalFor}, 0)
		})
		return
	}
	now := s.frameNow(c)
	soonest := arrivalFor
	var reset uint64
	for id, a := range s.field.arrivals {
		if a.looked.IsZero() {
			a.looked = now
		}
		switch {
		case !a.seen.IsZero() && now.Sub(a.seen) >= arrivalFor, a.seen.IsZero() && now.Sub(a.looked) >= arrivalFor:
			delete(s.field.arrivals, id)
			continue
		case !a.seen.IsZero():
			if rem := arrivalFor - now.Sub(a.seen); rem < soonest {
				soonest = rem
			}
			reset ^= components.FLIPKey(id) ^ uint64(a.seen.UnixNano())
			continue
		}
		at := slices.IndexFunc(f.cards, func(cd card) bool { return cd.id == id || slices.Contains(cd.rows, id) })
		if at >= 0 && at < len(frames) {
			a.seen = now
			s.inView(frames[at].Rect)
			reset ^= components.FLIPKey(id) ^ uint64(now.UnixNano())
		} else if rem := arrivalFor - now.Sub(a.looked); rem < soonest {
			soonest = rem
		}
		s.field.arrivals[id] = a
	}
	hasMore := len(s.field.arrivals) > 0
	if hasMore {
		c.WakeAfter(max(time.Millisecond, soonest))
	}
	ui.Key(c, "field-arrivals-tween", func() {
		_ = ui.Tween(c, hasMore, 0, 1, rtmotion.TweenSpec{Duration: arrivalFor}, reset)
	})
}

// inView scrolls the field as far as brings r, in the field, clear into
// its viewport.
func (s *State) inView(r stageRect) {
	at := s.scrollAt()
	y := s.field.base - at + r.Y
	over, under := s.field.viewTop, s.field.viewBottom
	to := at
	switch {
	case y < over:
		to -= over - y
	case y+r.H > under:
		to += min(y+r.H-under, y-over)
	}
	if to != at {
		s.field.home, s.field.homeTo = true, max(s.field.lo, min(to, s.field.hi))
	}
}
