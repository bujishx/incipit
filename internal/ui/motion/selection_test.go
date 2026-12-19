package motion

import (
	"testing"
	"time"

	"ekesti.dev/etch/gfx/geom"
)

// A selection grows by gliding: a row keeping its line widens, and new
// rows spread from the drawn row nearest them.
func TestSelectionRowsGrowOutOfTheDrawnSelection(t *testing.T) {
	t.Parallel()
	now := time.Unix(0, 0)
	var s Selection
	row := func(x, y, w float64) geom.RectF { return geom.RectF{X: x, Y: y, W: w, H: 34} }
	s.Step([]geom.RectF{row(0, 0, 30)}, now, testFrequency, true)
	if got := s.Step([]geom.RectF{row(0, 0, 100)}, now, testFrequency, true); got[0].W != 30 {
		t.Fatalf("the row's width jumped: %#v", got)
	}
	targets := []geom.RectF{row(0, 0, 100), row(0, 34, 40), row(0, 68, 70)}
	got := s.Step(targets, now, testFrequency, true)
	if len(got) != 3 || got[1] != got[0] || got[2] != got[0] {
		t.Fatalf("new rows did not start from the drawn row: %#v", got)
	}
	for range 120 {
		now = now.Add(16 * time.Millisecond)
		got = s.Step(targets, now, testFrequency, true)
	}
	for i := range targets {
		if got[i] != targets[i] || s.Moving() {
			t.Fatalf("rows did not settle: %#v", got)
		}
	}
}

// Only a selection appearing from none fades in; growing keeps the fade
// going, and one placed directly shows at once.
func TestSelectionFadesInOnlyWhenAppearing(t *testing.T) {
	t.Parallel()
	now := time.Unix(0, 0)
	var s Selection
	row := func(w float64) geom.RectF { return geom.RectF{W: w, H: 34} }
	s.Step(nil, now, testFrequency, true)
	if s.Opacity() != 1 || s.Moving() {
		t.Fatalf("empty: opacity %v, moving %v", s.Opacity(), s.Moving())
	}
	s.Step([]geom.RectF{row(30)}, now, testFrequency, true)
	if s.Opacity() != 0 || !s.Moving() {
		t.Fatalf("appearing: opacity %v", s.Opacity())
	}
	half := now.Add(SelectionFade / 2)
	s.Step([]geom.RectF{row(60), {Y: 34, W: 20, H: 34}}, half, testFrequency, true)
	if o := s.Opacity(); o <= 0.5 || o >= 1 {
		t.Fatalf("midway opacity %v", o)
	}
	s.Step([]geom.RectF{row(60), {Y: 34, W: 20, H: 34}}, now.Add(SelectionFade), testFrequency, true)
	if s.Opacity() != 1 {
		t.Fatalf("settled opacity %v", s.Opacity())
	}
	s.Step(nil, now, testFrequency, true)
	s.Step([]geom.RectF{row(30)}, now, testFrequency, false)
	if s.Opacity() != 1 {
		t.Fatalf("direct opacity %v", s.Opacity())
	}
}

// After rows placed unanimated, as while dragging, motion resumes from
// them rather than showing the selection anew.
func TestSelectionResumesFromAnUnanimatedDrag(t *testing.T) {
	t.Parallel()
	now := time.Unix(0, 0)
	var s Selection
	rows := []geom.RectF{{W: 80, H: 34}, {Y: 34, W: 40, H: 34}}
	s.Step(rows, now, testFrequency, false)
	got := s.Step(rows, now.Add(16*time.Millisecond), testFrequency, true)
	if s.Opacity() != 1 || s.Moving() || got[0] != rows[0] || got[1] != rows[1] {
		t.Fatalf("the selection replayed: %#v, opacity %v", got, s.Opacity())
	}
}

// testFrequency is a pace of the host's for what follows a place.
const testFrequency = float32(31)
