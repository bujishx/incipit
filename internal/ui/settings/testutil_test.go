package settings

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
	"ekesti.dev/etch/ui/uitest"
)

type settingsTester struct {
	tv  *uitest.TestView
	rev *ui.State[uint64]
}

func newTester(t testing.TB, build func(*ui.Ctx), w, h int) *settingsTester {
	t.Helper()
	rev := ui.NewState[uint64](0)
	tv, err := uitest.NewTestView(func(c *ui.Ctx) {
		_ = rev.Get(c)
		build(c)
	}, uitest.TestViewOptions{
		Width:   w,
		Height:  h,
		Scale:   1,
		Backend: "software",
	})
	if err != nil {
		t.Fatalf("uitest.NewTestView: %v", err)
	}
	st := &settingsTester{tv: tv, rev: rev}
	t.Cleanup(st.Close)
	return st
}

func (st *settingsTester) Close() {
	if st != nil && st.tv != nil {
		st.tv.Close()
		st.tv = nil
	}
}

func (st *settingsTester) Frame() {
	st.rev.Touch()
	st.tv.StepFrame(16 * time.Millisecond)
}

func (st *settingsTester) Advance(d time.Duration) {
	if d <= 0 {
		st.tv.StepFrame(0)
		return
	}
	const step = 16 * time.Millisecond
	rem := d
	for rem > 0 {
		chunk := min(step, rem)
		st.tv.StepFrame(chunk)
		rem -= chunk
	}
	st.tv.StepFrame(0)
}

func (st *settingsTester) Click(label string) error {
	st.rev.Touch()
	st.tv.StepFrame(0)
	if n, ok := st.findExact(label); ok {
		st.tv.Click(n)
		return nil
	}
	return fmt.Errorf("settingsTester: %q not found in %v", label, st.Texts())
}

func (st *settingsTester) ClickAt(x, y float32) {
	st.tv.ClickAt(float64(x), float64(y))
}

func (st *settingsTester) Key(mods input.Modifiers, key input.Key) {
	ev := uitest.Event{Kind: uitest.KeyPressed, Key: key, Mods: mods}
	st.tv.SendEvent(ev)
}

func (st *settingsTester) Type(s string) {
	st.tv.TypeText(s)
}

func (st *settingsTester) Command(cmd string) {
	st.tv.SendEvent(uitest.Event{Kind: uitest.SurfaceCommand, Text: cmd})
}

func (st *settingsTester) Find(label string) (geom.RectF, bool) {
	n, ok := st.findExact(label)
	if !ok {
		return geom.RectF{}, false
	}
	return n.Bounds, true
}

func (st *settingsTester) findExact(label string) (uitest.Node, bool) {
	all := st.tv.FindAllByText(label)
	if len(all) == 0 {
		return uitest.Node{}, false
	}
	for _, n := range all {
		if n.Label == label && n.Role != 0 {
			return n, true
		}
	}
	for _, n := range all {
		if n.Label == label || n.Text == label {
			return n, true
		}
	}
	return uitest.Node{}, false
}

func (st *settingsTester) AccessByRole(role input.AccessRole, label string) (uitest.Node, bool) {
	return st.tv.FindByRole(role, label)
}

func (st *settingsTester) HasText(sub string) bool {
	if len(st.tv.FindAllByText(sub)) > 0 {
		return true
	}
	for _, txt := range st.Texts() {
		if strings.Contains(txt, sub) {
			return true
		}
	}
	return false
}

func (st *settingsTester) Texts() []string {
	var out []string
	seen := make(map[string]bool)
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	if tree := st.tv.AccessTree(); tree != nil {
		for _, an := range tree.Nodes {
			add(an.Label)
			add(an.Value)
		}
	}
	for _, n := range st.tv.FindAllByText(" ") {
		add(n.Text)
		add(n.Label)
	}
	for _, info := range st.tv.View().Dev().TreeSnapshot() {
		add(info.Text)
		add(info.Label)
	}
	return out
}

func (st *settingsTester) Focused(label string) bool {
	n, ok := st.tv.FocusedNode()
	if !ok {
		return false
	}
	return n.Label == label || n.Text == label || strings.Contains(n.Label, label)
}

func (st *settingsTester) Image() image.Image {
	return st.tv.Screenshot()
}

// cards draws the sections the query finds, of the categories given or of
// all, one under another as wide as the field's cards, as the field shows
// them.
func (s *State) cards(categories ...appsettings.Category) func(*ui.Ctx) {
	return func(c *ui.Ctx) {
		semantic := s.Theme.Semantic()
		theme.Provide(c, s.Theme, semantic, func() {
			ui.Col(c).Fill().Bg(semantic.Surface.Background).PadAll(16).Gap(24).Body(func() {
				for _, sec := range s.Sections(s.Query) {
					if len(categories) > 0 && !slices.Contains(categories, sec.Category) {
						continue
					}
					ui.Key(c, sec.ID(), func() {
						ui.Col(c).W(ui.Px(560)).Shrink(0).Body(func() {
							s.SectionView(c, semantic, sec.ID(), s.Query)
						})
					})
				}
			})
		})
	}
}
