package shell

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch/sys/input"
)

// Resized a little at a time, the field stands each frame as its new
// measures lay it out: nothing springs from where it stood, so no card is
// drawn scaled or over another, and the cards are laid out again only a
// step at a time.
func TestResizingLaysTheFieldOutAtOnce(t *testing.T) {
	t.Parallel()
	state, library, tester := onField(t, 1400, 900)
	groups := []GroupItem{{ID: "1", Name: "Inbox", Inbox: true}}
	for i := range 12 {
		groups = append(groups, GroupItem{ID: fmt.Sprint(100 + i), Name: fmt.Sprintf("Shelf %d", i+1)})
	}
	library.groupTree = map[string][]GroupItem{"": groups}
	library.extraSheets = 6
	library.rev++
	tester.ClickAt(12, 12)
	settle(tester)
	layouts := 0
	for w := 1400; w >= 1000; w -= 2 {
		before := state.field.shapesKey
		tester.SetSize(w, 900)
		tester.Frame()
		if state.field.shapesKey != before {
			layouts++
		}
		if !slices.Equal(state.field.drawn, state.field.rest) {
			t.Fatalf("%d wide, the field should stand as laid out, not on its way there.", w)
		}
		for _, fr := range state.field.drawn {
			if fr.Rect.W != fr.Size.W || fr.Rect.H != fr.Size.H {
				t.Fatalf("%d wide, %s should be drawn at its own size: %v in %v.", w, fr.ID, fr.Size, fr.Rect)
			}
		}
		tester.Advance(16 * time.Millisecond)
	}
	if layouts > 60 {
		t.Fatalf("200 steps of 2 pt should lay the cards out again a step at a time, not %d times.", layouts)
	}
}

// Sweeping window width (800..1600) and height (600..1100) in 1px steps must
// keep left-lane controls monotonic without backward sawtooth jumps, prevent
// lane labels ("Kept", "Desk", "Tray") from oscillating, keep contentsRail
// synced with kept.top, and keep resize animation suppressed across relayouts.
func TestLaneControlsAndLabelsDoNotOscillateDuring1pxResizeSweep(t *testing.T) {
	t.Parallel()
	state, library, tester := onField(t, 800, 600)
	state.Appearance.Motion = true
	// Populate groups, bookmarks, open sheets, tray sheets, and list stops so
	// all left/right lane elements and OnLayout relayout paths are active.
	library.groupTree = map[string][]GroupItem{
		"": {
			{ID: "1", Name: "Inbox", Inbox: true},
			{ID: "2", Name: "Novel"},
			{ID: "s1", Name: "Mark 1", Query: "$tag:a", Color: TintHalo},
			{ID: "s2", Name: "Mark 2", Query: "$tag:b", Color: TintHalo + 1},
			{ID: "s3", Name: "Mark 3", Query: "$tag:c", Color: TintHalo + 2},
		},
	}
	library.extraSheets = 2
	library.rev++
	state.Open = []Page{{ID: "p1", Column: "c1", Title: "One"}}
	state.toTray([]string{"extra-0"})
	state.toggleList()
	settle(tester)

	if len(state.field.rail) < 2 {
		t.Fatalf("expected >= 2 contentsRail stops, got %d", len(state.field.rail))
	}

	controls := []struct {
		label string
		foot  bool
	}{
		{label: locales.Home()},
		{label: locales.ShowTrash()},
		{label: locales.View()},
		{label: locales.ShowSettings(), foot: true},
	}

	findIn := func(nodes []testAccessNode, label string, group bool) (testRect, bool) {
		for _, a := range nodes {
			if a.Name != label {
				continue
			}
			if group && a.Role == input.RoleGroup {
				return a.Bounds, true
			}
			if !group && a.Role != input.RoleText && a.Role != input.RoleGroup {
				return a.Bounds, true
			}
		}
		return testRect{}, false
	}

	laneLabelHasText := func(nodes []testAccessNode, groupLabel string) bool {
		row, ok := findIn(nodes, groupLabel, true)
		if !ok {
			t.Fatalf("missing lane icon group %q", groupLabel)
		}
		for _, a := range nodes {
			if a.Role == input.RoleText && a.Name == groupLabel &&
				a.Bounds.X >= row.X-1 && a.Bounds.X+a.Bounds.W <= row.X+row.W+1 &&
				a.Bounds.Y < row.Y+row.H && a.Bounds.Y+a.Bounds.H > row.Y {
				return true
			}
		}
		return false
	}

	labelKeys := []string{locales.Kept(), locales.Desk(), locales.Tray()}

	// 1) Horizontal sweep in 1px increments: w=800 -> 1600, then w=1600 -> 800.
	for dir, widths := range [2][]int{
		func() []int {
			out := make([]int, 0, 801)
			for w := 800; w <= 1600; w++ {
				out = append(out, w)
			}
			return out
		}(),
		func() []int {
			out := make([]int, 0, 801)
			for w := 1600; w >= 800; w-- {
				out = append(out, w)
			}
			return out
		}(),
	} {
		prevX := make([]float32, len(controls))
		prevNamed := make([]bool, len(labelKeys))
		transitions := make([]int, len(labelKeys))
		for step, w := range widths {
			tester.SetSize(w, 850)
			tester.Frame()
			nodes := tester.AccessAll()
			for i, c := range controls {
				r, ok := findIn(nodes, c.label, false)
				if !ok {
					t.Fatalf("dir=%d w=%d: missing %q", dir, w, c.label)
				}
				if step > 0 {
					delta := r.X - prevX[i]
					if delta < -0.01 || delta > 1.0 {
						t.Fatalf("dir=%d w=%d: control %q X jumped by %.2f (prev=%.2f cur=%.2f)", dir, w, c.label, delta, prevX[i], r.X)
					}
					if abs(delta) > 1.0 {
						t.Fatalf("dir=%d w=%d: |delta|=%.2f > 1px for %q", dir, w, abs(delta), c.label)
					}
				}
				prevX[i] = r.X
			}
			for i, k := range labelKeys {
				cur := laneLabelHasText(nodes, k)
				if step > 0 && cur != prevNamed[i] {
					transitions[i]++
					if transitions[i] > 1 {
						t.Fatalf("dir=%d w=%d: lane label %q oscillated (%d transitions)", dir, w, k, transitions[i])
					}
				}
				prevNamed[i] = cur
			}
		}
	}

	// 2) Vertical sweep in 1px increments: h=600 -> 1100, then h=1100 -> 600.
	viewRect, ok := tester.Find(locales.View())
	if !ok {
		t.Fatalf("missing %q", locales.View())
	}
	railTop := viewRect.Y + 2*settingsSize + 16
	for dir, heights := range [2][]int{
		func() []int {
			out := make([]int, 0, 501)
			for h := 600; h <= 1100; h++ {
				out = append(out, h)
			}
			return out
		}(),
		func() []int {
			out := make([]int, 0, 501)
			for h := 1100; h >= 600; h-- {
				out = append(out, h)
			}
			return out
		}(),
	} {
		var prevBottom, prevRailMid float32
		for step, h := range heights {
			tester.SetSize(1260, h)
			tester.Frame()
			nodes := tester.AccessAll()
			settingsRect, ok := findIn(nodes, locales.ShowSettings(), false)
			if !ok {
				t.Fatalf("dir=%d h=%d: missing settings button", dir, h)
			}
			bottomInset := float32(h) - (settingsRect.Y + settingsRect.H)
			if step > 0 && abs(bottomInset-prevBottom) > 1.0 {
				t.Fatalf("dir=%d h=%d: settings bottom inset jumped by %.2f", dir, h, bottomInset-prevBottom)
			}
			prevBottom = bottomInset

			// Check contentsRail stays synced with kept.top - 12 on the exact same
			// frame with zero 1-frame lag during vertical resize.
			railRect, ok := findIn(nodes, locales.Contents(), true)
			if !ok {
				t.Fatalf("dir=%d h=%d: missing contentsRail", dir, h)
			}
			railBottomLimit := state.field.kept.top - 12
			if railRect.Y+railRect.H > railBottomLimit+0.5 {
				t.Fatalf("dir=%d h=%d: contentsRail bottom %.2f overlapped kept.top-12 (%.2f)", dir, h, railRect.Y+railRect.H, railBottomLimit)
			}
			railMid := railRect.Y + railRect.H/2
			wantMid := (railTop + railBottomLimit) / 2
			if abs(railMid-wantMid) > 0.5 {
				t.Fatalf("dir=%d h=%d: contentsRail mid %.2f != expected %.2f (1-frame lag on kept.top)", dir, h, railMid, wantMid)
			}
			if step > 0 && abs(railMid-prevRailMid) > 1.0 {
				t.Fatalf("dir=%d h=%d: contentsRail mid jumped by %.2f (prev=%.2f cur=%.2f)", dir, h, railMid-prevRailMid, prevRailMid, railMid)
			}
			prevRailMid = railMid

			// Confirm kept box snapped immediately on the resize frame (no mid-resize spring
			// even if OnLayout triggered Pass 1).
			keptBox, ok := findIn(nodes, locales.KeptSearches(), true)
			if !ok {
				t.Fatalf("dir=%d h=%d: missing kept box", dir, h)
			}
			if abs(keptBox.H-state.field.kept.height) > 0.5 {
				t.Fatalf("dir=%d h=%d: keptBox H=%.2f != state.field.kept.height=%.2f", dir, h, keptBox.H, state.field.kept.height)
			}
		}
	}

	// Verify idle frame after resize clears resizing latch so animations resume.
	tester.Frame()
	if state.field.resizing {
		t.Fatal("expected resizing latch to clear on idle frame after resize")
	}
}
