package components

import (
	"math"
	"slices"
	"time"

	"github.com/caelyreth/incipit/internal/ui/motion"
	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/gfx/svg"
	"ekesti.dev/etch/ui"
)

type pickedRow struct {
	id     string
	bounds geom.RectF
	picked bool
}

type pickRun struct {
	ids   []string
	frame geom.RectF
}

type pickBlock struct {
	ids         []string
	top, bottom motion.Spring
	left, width float32
	presence    motion.Spring
	leaving     bool
	run         int
}

const pickInset = 6

// Pick records row, in the list's order, by id and whether it is picked.
func (t *SelectionTrack) Pick(row ui.Handle, id string, picked bool) {
	if t == nil {
		return
	}
	t.observe(row)
	t.picks = append(t.picks, pickedRow{id: id, bounds: t.relative(row), picked: picked && id != ""})
}

// Ring rings the rows ids, as those a menu open on the list acts on.
func (t *SelectionTrack) Ring(ids []string) {
	if t != nil {
		t.ring = ids
	}
}

// Covers is how strongly the picked rows' fill is over row, 0 to 1.
func (t *SelectionTrack) Covers(row ui.Handle) float32 {
	if t == nil {
		return 0
	}
	t.observe(row)
	bounds := t.relative(row)
	strength := float32(0)
	for _, block := range t.blocks {
		if float64(block.top.Value()) < bounds.Y+bounds.H && float64(block.bottom.Value()) > bounds.Y {
			strength = max(strength, block.presence.Value())
		}
	}
	return strength
}

// Beneath fills row in color under the picked rows' fill.
func (t *SelectionTrack) Beneath(row ui.Handle, color ui.Color) {
	if t == nil || color.Premul()[3] == 0 {
		return
	}
	t.observe(row)
	t.beneath = append(t.beneath, beneathRow{bounds: t.relative(row), color: color})
}

type beneathRow struct {
	bounds geom.RectF
	color  ui.Color
}

func (t *SelectionTrack) paintBeneath(p VectorPainter, rect geom.RectF, style SelectionStyle) {
	radii := [4]float32{style.Radius, style.Radius, style.Radius, style.Radius}
	for _, row := range t.beneath {
		row.bounds.X += rect.X
		row.bounds.Y += rect.Y
		p.FillRoundedRect(row.bounds, radii, row.color)
	}
}

func (t *SelectionTrack) runs(in func(pickedRow) bool) []pickRun {
	var runs []pickRun
	open := false
	for _, row := range t.picks {
		if !in(row) || row.bounds.W <= 0 || row.bounds.H <= 0 {
			open = false
			continue
		}
		if !open {
			runs = append(runs, pickRun{frame: row.bounds})
			open = true
		}
		run := &runs[len(runs)-1]
		run.ids = append(run.ids, row.id)
		run.frame.H = row.bounds.Y + row.bounds.H - run.frame.Y
	}
	return runs
}

func shared(a, b []string) int {
	n := 0
	for _, id := range a {
		if slices.Contains(b, id) {
			n++
		}
	}
	return n
}

func (t *SelectionTrack) followRuns(runs []pickRun, now time.Time) {
	followed := make([]bool, len(runs))
	for index := range t.blocks {
		block := &t.blocks[index]
		block.run = -1
		if block.leaving {
			continue
		}
		best := 0
		for r, run := range runs {
			if n := shared(block.ids, run.ids); n > best {
				best, block.run = n, r
			}
		}
		if block.run < 0 {
			block.leaving = true
			continue
		}
		followed[block.run] = true
	}
	origins := make([]int, len(t.blocks))
	for index := range origins {
		origins[index] = index
	}
	for r, run := range runs {
		if followed[r] {
			continue
		}
		from := -1
		for index := range t.blocks {
			if !t.blocks[index].leaving && shared(t.blocks[index].ids, run.ids) > 0 {
				from = index
				break
			}
		}
		if from >= 0 {
			split := t.blocks[from]
			split.ids = slices.Clone(split.ids)
			split.run = r
			t.blocks = append(t.blocks, split)
			origins = append(origins, from)
			continue
		}
		center := float32(run.frame.Y + run.frame.H/2)
		short := float32(run.frame.H) / 2 * 0.9
		t.blocks = append(t.blocks, pickBlock{
			top:      motion.NewSpring(center-short, now),
			bottom:   motion.NewSpring(center+short, now),
			presence: motion.NewUnitSpring(0, now),
			run:      r,
		})
		origins = append(origins, -1)
	}
	t.part(runs, origins, now)
	for index := range t.blocks {
		if block := &t.blocks[index]; block.run >= 0 {
			block.ids = slices.Clone(runs[block.run].ids)
			block.left, block.width = float32(runs[block.run].frame.X), float32(runs[block.run].frame.W)
		}
	}
}

func (t *SelectionTrack) part(runs []pickRun, origins []int, now time.Time) {
	for origin := range t.blocks {
		if origins[origin] != origin || t.blocks[origin].run < 0 {
			continue
		}
		var fragments []int
		for index, from := range origins {
			if from == origin && t.blocks[index].run >= 0 {
				fragments = append(fragments, index)
			}
		}
		if len(fragments) < 2 {
			continue
		}
		slices.SortFunc(fragments, func(a, b int) int { return t.blocks[a].run - t.blocks[b].run })
		for n := 1; n < len(fragments); n++ {
			above, below := &t.blocks[fragments[n-1]], &t.blocks[fragments[n]]
			upper, lower := runs[above.run].frame, runs[below.run].frame
			middle := float32(upper.Y+upper.H+lower.Y) / 2
			above.bottom = motion.NewSpring(middle, now)
			below.top = motion.NewSpring(middle, now)
		}
	}
}

func (t *SelectionTrack) paintPicks(p VectorPainter, rect geom.RectF, style SelectionStyle) {
	now := t.frameNow()
	runs := t.runs(func(row pickedRow) bool { return row.picked })
	if !t.animate {
		t.blocks = t.blocks[:0]
		for r, run := range runs {
			t.blocks = append(t.blocks, pickBlock{
				ids:      run.ids,
				top:      motion.NewSpring(float32(run.frame.Y), now),
				bottom:   motion.NewSpring(float32(run.frame.Y+run.frame.H), now),
				left:     float32(run.frame.X),
				width:    float32(run.frame.W),
				presence: motion.NewUnitSpring(1, now),
				run:      r,
			})
		}
	} else {
		t.followRuns(runs, now)
	}
	moving := false
	for index := range t.blocks {
		block := &t.blocks[index]
		presence := float32(0)
		if block.run >= 0 {
			run := runs[block.run].frame
			block.top.Step(float32(run.Y), now, selectionGlide)
			block.bottom.Step(float32(run.Y+run.H), now, selectionGlide)
			presence = 1
		}
		block.presence.Step(presence, now, selectionFade)
		moving = moving || block.top.Moving() || block.bottom.Moving() || block.presence.Moving()
	}
	t.blocks = slices.DeleteFunc(t.blocks, func(block pickBlock) bool {
		return block.leaving && block.presence.Value() <= 0.001
	})
	for index := len(t.blocks) - 1; index > 0; index-- {
		block := t.blocks[index]
		if block.run < 0 {
			continue
		}
		for _, other := range t.blocks[:index] {
			if other.run == block.run &&
				abs32(other.top.Value()-block.top.Value()) < 0.5 &&
				abs32(other.bottom.Value()-block.bottom.Value()) < 0.5 {
				t.blocks = slices.Delete(t.blocks, index, index+1)
				break
			}
		}
	}
	if moving {
		t.requestFrame()
	}
	var whole svg.PathBuilder
	filled := false
	for _, block := range t.blocks {
		a := block.presence.Value()
		if a <= 0.001 {
			continue
		}
		inset := pickInset * (1 - a)
		sx := float32(rect.X) + block.left + inset
		sy := float32(rect.Y) + block.top.Value()
		sw := block.width - 2*inset
		sh := block.bottom.Value() - block.top.Value()
		if a >= 0.999 {
			appendRoundedRect(&whole, sx, sy, sw, sh, style.Radius)
			filled = true
			continue
		}
		var pb svg.PathBuilder
		appendRoundedRect(&pb, sx, sy, sw, sh, style.Radius)
		p.FillPath(svg.WrapPath(pb.Commands()), svg.FillNonZero, style.Picked.ScaleAlpha(a))
	}
	if filled {
		p.FillPath(svg.WrapPath(whole.Commands()), svg.FillNonZero, style.Picked)
	}
}

func (t *SelectionTrack) paintRing(p VectorPainter, rect geom.RectF, style SelectionStyle) {
	now := t.frameNow()
	target := float32(0)
	if len(t.ring) > 0 {
		target = 1
		if !slices.Equal(t.ring, t.ringShown) {
			t.ringShown = slices.Clone(t.ring)
			t.ringAmount = motion.NewUnitSpring(0, now)
		}
		t.ringRuns = t.ringRuns[:0]
		for _, run := range t.runs(func(row pickedRow) bool { return slices.Contains(t.ring, row.id) }) {
			t.ringRuns = append(t.ringRuns, run.frame)
		}
	} else {
		t.ringShown = nil
	}
	if !t.animate {
		t.ringAmount = motion.NewUnitSpring(target, now)
	}
	a := t.ringAmount.Step(target, now, selectionFade)
	if t.ringAmount.Moving() {
		t.requestFrame()
	}
	if a <= 0.001 {
		t.ringRuns = t.ringRuns[:0]
		return
	}
	for _, run := range t.ringRuns {
		run.X += rect.X
		run.Y += rect.Y
		PaintRing(p, t.scale, run, style.Radius, style.RingOutset, style.Ring.ScaleAlpha(a))
	}
}

// PaintRing rings box, standing outset out from it, its corners rounded
// about radius: a point-wide line on whole pixels.
func PaintRing(p VectorPainter, scale float32, box geom.RectF, radius, outset float32, color ui.Color) {
	if p == nil {
		return
	}
	if scale < 1 {
		scale = 1
	}
	snap := func(v float32) float32 { return float32(math.Round(float64(v*scale))) / scale }
	width := max(1/scale, snap(1))
	left, top := snap(float32(box.X)-outset), snap(float32(box.Y)-outset)
	right, bottom := snap(float32(box.X+box.W)+outset), snap(float32(box.Y+box.H)+outset)
	ring := geom.RectF{X: float64(left), Y: float64(top), W: float64(right - left), H: float64(bottom - top)}
	r := radius + outset
	p.Border(ring, [4]float32{r, r, r, r}, width, color)
}

func abs32(v float32) float32 { return max(v, -v) }
