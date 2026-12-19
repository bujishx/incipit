package pdf

import "sort"

// Flow is what a drawing's pages are cut by, where what drew it knows: the
// places it may be cut and how well each reads, the stretches shown again
// where a page cuts something, and the headings a reader's outline lists.
// All of it is in the drawing's DIPs. A drawing without one is cut between
// whatever it draws (cutsOf).
type Flow struct {
	// Breaks are the places a page may end, from the top.
	Breaks []Break
	// Heads are shown again at the head of a page that starts within what
	// they are of, as a table's header over its rows, and Tails at the end
	// of one that ends there, as the foot of a panel.
	Heads, Tails []Again
	// Marks are the headings, in order.
	Marks []Mark
	// End is where the drawing's content ends.
	End float32
}

// Break is a place a page may end: at End, the next going on at Start, the
// room between them, as between two paragraphs, on neither. Cost is how
// ill it reads: nothing between paragraphs, more within one, and as much
// as a page left empty past what Keep forbids. A page ends at the break
// that costs least, the room it leaves empty counted.
type Break struct {
	End, Start, Cost float32
}

// Keep is the cost of a break that parts what belongs together, as a
// heading and its text: taken only where there is no other.
const Keep float32 = 1000

// empty is what a page left wholly empty costs; a part of one costs the
// square of its share.
const empty = 100

// Again is a stretch shown again by each page that is cut between From and
// To.
type Again struct {
	Top, Bottom float32
	From, To    float32
}

// at is the stretch of again that a cut at y shows, if any; one too tall to
// leave half the page is not.
func at(again []Again, y, tall float32) span {
	for _, a := range again {
		if y > a.From-0.5 && y < a.To-0.5 && a.Bottom-a.Top < tall/2 {
			return span{a.Top, a.Bottom}
		}
	}
	return span{}
}

// Mark is a heading: its words, its level from 1, and where it stands.
type Mark struct {
	Title string
	Level int
	Y     float32
}

// cut is what a page shows of the drawing: a stretch of it, between those
// it shows again, where they are not empty.
type cut struct {
	head, body, tail span
}

// slices are the stretches a page shows, each with how far down the page's
// text it starts.
func (c cut) slices() []slice {
	var out []slice
	down := float32(0)
	for _, s := range [3]span{c.head, c.body, c.tail} {
		if s.tall() > 0 {
			out = append(out, slice{s, down})
			down += s.tall()
		}
	}
	return out
}

type slice struct {
	span
	at float32
}

// cuts parts the flow into pages tall DIPs high.
func (f *Flow) cuts(tall float32) []cut {
	var out []cut
	next := 0
	for top := float32(0); top < f.End-0.5; {
		c := cut{head: at(f.Heads, top, tall)}
		room := tall - c.head.tall()
		if f.End-top <= room+0.5 {
			c.body = span{top, f.End}
			return append(out, c)
		}
		best, cost := -1, float32(0)
		for i := next; i < len(f.Breaks); i++ {
			b := f.Breaks[i]
			if b.End > top+room+0.5 {
				break
			}
			if b.End <= top+0.5 || b.Start <= top+0.5 {
				next = i + 1
				continue
			}
			used := b.End - top + at(f.Tails, b.End, tall).tall()
			if used > room+0.5 {
				continue
			}
			left := 1 - used/room
			if c := b.Cost + empty*left*left; best < 0 || c <= cost {
				best, cost = i, c
			}
		}
		if best < 0 {
			// Nothing that may be cut fits: cut where the page is full.
			c.body = span{top, top + room}
			top += room
		} else {
			c.body = span{top, f.Breaks[best].End}
			c.tail = at(f.Tails, c.body.bottom, tall)
			top = f.Breaks[best].Start
		}
		out = append(out, c)
	}
	if len(out) == 0 {
		out = append(out, cut{body: span{0, tall}})
	}
	return out
}

// cutsOf cuts a drawing no flow tells of: each page ends between lines, at
// the lowest place in its last half that no line of text, picture or small
// mark stands across, else where it is full.
func cutsOf(d *Drawing, tall float32) []cut {
	var keep []span
	end := float32(0)
	if d != nil && d.Recorder != nil {
		for _, op := range d.Recorder.Ops() {
			b, ok := bounds(op)
			if !ok {
				continue
			}
			end = max(end, b.Y+b.H)
			switch op.Kind {
			case OpText, OpImage, OpFillPath, OpStrokePath:
			case OpFillRect:
				if b.H > 24 {
					continue // a panel or a bar, which may run on
				}
			default:
				continue
			}
			if b.H < tall {
				keep = append(keep, span{b.Y, b.Y + b.H})
			}
		}
	}
	sort.Slice(keep, func(i, j int) bool { return keep[i].top < keep[j].top })
	crosses := func(y float32) bool {
		for _, k := range keep {
			if k.top >= y {
				return false
			}
			if k.bottom > y {
				return true
			}
		}
		return false
	}
	var out []cut
	for top := float32(0); top < end-0.5; {
		bottom := top + tall
		if bottom < end {
			for y := bottom; y > top+tall/2; y-- {
				if !crosses(y) {
					bottom = y
					break
				}
			}
		}
		out = append(out, cut{body: span{top, min(bottom, end)}})
		top = bottom
	}
	if len(out) == 0 {
		out = append(out, cut{body: span{0, tall}})
	}
	return out
}
