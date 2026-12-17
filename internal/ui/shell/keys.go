package shell

import (
	"strings"

	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

// The keys go along the field two ways (field-and-desk.md §4.7.7): the
// arrows by place, to the row nearest in their direction, and Tab and
// Shift-Tab in the field's order, which is its rank. Up and Down put the
// keys on the field; once they are on a row, Left and Right go by place
// too, and Space selects it, where writing would have moved the caret or
// written a space (spaceKey). Writing anything changes the query, which
// lets the row go (picks.go). Return opens the row; Cmd-Return opens it
// alongside.

type cardRowPlace struct {
	id  string
	box *geom.RectF
}

// cardPlace is where the card being drawn stands in the field, its scale,
// and its box as laid out, before it is moved there.
type cardPlace struct {
	rect  stageRect
	scale float32
	box   geom.RectF
	rows  []cardRowPlace
}

func (s *State) syncRowPlace(card *cardPlace, id string, b geom.RectF) {
	if id == "" || card == nil || b.W <= 0 || card.box.W <= 0 {
		return
	}
	if s.field.rowRects == nil {
		s.field.rowRects = map[string]stageRect{}
	}
	s.field.rowRects[id] = stageRect{
		X: card.rect.X + (float32(b.X)-float32(card.box.X))*card.scale,
		Y: card.rect.Y + (float32(b.Y)-float32(card.box.Y))*card.scale,
		W: float32(b.W) * card.scale,
		H: float32(b.H) * card.scale,
	}
}

func (s *State) syncCardRowPlaces(card *cardPlace) {
	if card == nil || card.box.W <= 0 {
		return
	}
	for _, r := range card.rows {
		if r.box != nil {
			s.syncRowPlace(card, r.id, *r.box)
		}
	}
}

// rowPlace keeps where the row id, drawn as el in the card being drawn,
// stands in the field, as it was last laid out.
func (s *State) rowPlace(c *ui.Ctx, el ui.Handle, id string) {
	if id == "" {
		return
	}
	card := s.field.drawingPlace
	if card == nil {
		return
	}
	rowBox := ui.Use(c, func() *geom.RectF { return new(geom.RectF) })
	card.rows = append(card.rows, cardRowPlace{id: id, box: rowBox})
	if rowBox.W > 0 && card.box.W > 0 {
		s.syncRowPlace(card, id, *rowBox)
	}
	el.OnLayout(func(b, _ geom.RectF) {
		*rowBox = b
		s.syncRowPlace(card, id, b)
	})
}

// keepRowPlaces lets go of where rows stood that the field no longer
// shows.
func (s *State) keepRowPlaces() {
	if s.field.shownRows == nil {
		s.field.shownRows = map[string]bool{}
	}
	shown := s.field.shownRows
	clear(shown)
	for _, id := range s.field.order {
		shown[id] = true
	}
	for id := range s.field.rowRects {
		if !shown[id] {
			delete(s.field.rowRects, id)
		}
	}
}

// unbuilt stands the rows of cd, a card not built, where the card does.
func (s *State) unbuilt(cd card, r stageRect) {
	if s.field.rowRects == nil {
		s.field.rowRects = map[string]stageRect{}
	}
	for _, id := range cd.rows {
		s.field.rowRects[id] = r
	}
}

// chooseToward moves the keys to the row nearest the one they are on in
// the direction dx, dy, by place; on none yet, to the first. Along the
// way, a row across from it counts for more than one off to the side.
func (s *State) chooseToward(dx, dy float32) {
	from, ok := s.field.rowRects[s.field.chosen]
	if !ok {
		s.choose(0)
		return
	}
	best, bestCost := "", float32(0)
	for _, id := range s.field.order {
		r, ok := s.field.rowRects[id]
		if !ok || id == s.field.chosen {
			continue
		}
		// How far it is along the way, from edge to edge, and how far off
		// to the side, 0 where they overlap.
		var along, aside float32
		switch {
		case dy > 0:
			along, aside = r.Y-(from.Y+from.H), gapBetween(from.X, from.W, r.X, r.W)
		case dy < 0:
			along, aside = from.Y-(r.Y+r.H), gapBetween(from.X, from.W, r.X, r.W)
		case dx > 0:
			along, aside = r.X-(from.X+from.W), gapBetween(from.Y, from.H, r.Y, r.H)
		default:
			along, aside = from.X-(r.X+r.W), gapBetween(from.Y, from.H, r.Y, r.H)
		}
		if along < -1 {
			continue
		}
		if cost := max(along, 0) + 3*aside; best == "" || cost < bestCost {
			best, bestCost = id, cost
		}
	}
	if best != "" {
		s.field.chosen = best
	}
}

// gapBetween is the room between the spans a and b, from at, as long, 0
// where they overlap.
func gapBetween(a, aLen, b, bLen float32) float32 {
	return max(0, max(b-(a+aLen), a-(b+bLen)))
}

// interceptSpaceKey toggles selection when Space is pressed while keyboard
// navigation rests on a group or sheet row, consuming the text input before
// the pill's buffer is mutated.
func (s *State) interceptSpaceKey() bool {
	if strings.HasPrefix(s.field.chosen, "group:") || strings.HasPrefix(s.field.chosen, "sheet:") {
		s.pickToggle(s.field.chosen)
		return true
	}
	return false
}

// fieldKey is what a key does to the field from the pill, before the pill
// takes it as writing, reporting whether it took it.
func (s *State) fieldKey(ev *ui.InputEvent) bool {
	if ev == nil {
		return false
	}
	onRow := s.field.chosen != ""
	mods := ev.Mods & shortcutModMask
	// ⌥ and the arrows move the row along the list's order, as filed.
	if mods == input.ModAlt {
		switch ev.Key {
		case input.KeyLeft, input.KeyUp:
			return s.nudge(-1)
		case input.KeyRight, input.KeyDown:
			return s.nudge(1)
		}
	}
	switch ev.Key {
	case input.KeyTab:
		switch mods {
		case 0:
			s.choose(1)
		case input.ModShift:
			s.choose(-1)
		default:
			return false
		}
	case input.KeyUp, input.KeyDown:
		if mods != 0 {
			return false
		}
		dy := float32(1)
		if ev.Key == input.KeyUp {
			dy = -1
		}
		s.chooseToward(0, dy)
	case input.KeyLeft, input.KeyRight:
		if mods != 0 || !onRow {
			return false
		}
		dx := float32(1)
		if ev.Key == input.KeyLeft {
			dx = -1
		}
		s.chooseToward(dx, 0)
	default:
		return false
	}
	return true
}
