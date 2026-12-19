package window

import (
	"fmt"
	"image"
	"runtime"
	"strings"
	"testing"
	"time"

	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
	"ekesti.dev/etch/ui/uitest"
)

func cmdMod() input.Modifiers {
	if runtime.GOOS == "darwin" {
		return input.ModSuper
	}
	return input.ModCtrl
}

type testRect struct {
	X, Y, W, H float32
}

func rectFromGeom(b geom.RectF) testRect {
	return testRect{X: float32(b.X), Y: float32(b.Y), W: float32(b.W), H: float32(b.H)}
}

type testAccessNode struct {
	Name   string
	Bounds testRect
	Role   input.AccessRole
}

type windowTester struct {
	tv    *uitest.TestView
	rev   *ui.State[uint64]
	now   time.Time
	ts    time.Duration
	lastX float64
	lastY float64
	vpW   float64
	vpH   float64
}

func newWindowTester(t testing.TB, build func(*ui.Ctx), w, h int) *windowTester {
	t.Helper()
	rev := ui.NewState[uint64](0)
	wt := &windowTester{
		rev: rev,
		vpW: float64(w),
		vpH: float64(h),
	}
	tv, err := uitest.NewTestView(func(c *ui.Ctx) {
		_ = rev.Get(c)
		wt.now = time.Unix(0, 0).Add(c.Now())
		build(c)
	}, uitest.TestViewOptions{
		Width:   w,
		Height:  h,
		Scale:   1,
		Backend: "noop",
	})
	if err != nil {
		t.Fatalf("uitest.NewTestView: %v", err)
	}
	wt.tv = tv
	on := true
	tv.OverrideEnv(uitest.EnvOverride{Focused: &on, Active: &on})
	tv.SetAccessibility(true)
	t.Cleanup(wt.Close)
	return wt
}

func (wt *windowTester) Close() {
	if wt != nil && wt.tv != nil {
		wt.tv.Close()
		wt.tv = nil
	}
}

func (wt *windowTester) Now() time.Time { return wt.now }

func (wt *windowTester) Frame() {
	wt.rev.Touch()
	wt.tv.StepFrame(16 * time.Millisecond)
	wt.ts += 16 * time.Millisecond
}

func (wt *windowTester) Advance(d time.Duration) {
	if d <= 0 {
		wt.tv.StepFrame(0)
		return
	}
	const step = 16 * time.Millisecond
	rem := d
	for rem > 0 {
		chunk := min(step, rem)
		wt.tv.StepFrame(chunk)
		wt.ts += chunk
		rem -= chunk
	}
	wt.tv.StepFrame(0)
}

func (wt *windowTester) SetSize(w, h int) {
	wt.vpW, wt.vpH = float64(w), float64(h)
	wt.tv.Resize(w, h, 1)
}

func (wt *windowTester) SetTitleBar(tb ui.TitleBar) {
	wt.tv.OverrideEnv(uitest.EnvOverride{TitleBar: &tb})
}

func (wt *windowTester) Move(x, y float32) {
	wt.lastX, wt.lastY = float64(x), float64(y)
	wt.tv.MoveTo(float64(x), float64(y))
}

func (wt *windowTester) ClickAt(x, y float32, mods ...input.Modifiers) {
	var m input.Modifiers
	for _, mod := range mods {
		m |= mod
	}
	wt.lastX, wt.lastY = float64(x), float64(y)
	wt.tv.SendEvent(uitest.Event{Kind: uitest.PointerMove, X: float64(x), Y: float64(y), Mods: m, Timestamp: wt.ts})
	wt.tv.SendEvent(uitest.Event{Kind: uitest.PointerDown, X: float64(x), Y: float64(y), Button: 0, Clicks: 1, Mods: m, Timestamp: wt.ts})
	wt.tv.SendEvent(uitest.Event{Kind: uitest.PointerUp, X: float64(x), Y: float64(y), Button: 0, Clicks: 1, Mods: m, Timestamp: wt.ts})
	wt.tv.StepFrame(16 * time.Millisecond)
	wt.ts += 16 * time.Millisecond
}

func (wt *windowTester) Key(mods input.Modifiers, key input.Key) {
	wt.tv.PressKey(key, mods)
}

func (wt *windowTester) Type(s string) {
	wt.tv.TypeText(s)
}

func (wt *windowTester) clipBounds(b geom.RectF) geom.RectF {
	if wt.vpW <= 0 || wt.vpH <= 0 {
		return b
	}
	if b.X < wt.vpW && b.X+b.W > 0 && b.Y < wt.vpH && b.Y+b.H > 0 {
		x0 := max(b.X, 0)
		y0 := max(b.Y, 0)
		x1 := min(b.X+b.W, wt.vpW)
		y1 := min(b.Y+b.H, wt.vpH)
		if x1 > x0 && y1 > y0 {
			return geom.RectF{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
		}
	}
	return b
}

func (wt *windowTester) findExact(label string, allowGroup bool) (uitest.Node, bool) {
	all := wt.tv.FindAllByText(label)
	if len(all) == 0 {
		return uitest.Node{}, false
	}
	for _, n := range all {
		if n.Label == label && n.Role != input.RoleText && (allowGroup || n.Role != input.RoleGroup) {
			n.Bounds = wt.clipBounds(n.Bounds)
			return n, true
		}
	}
	for _, n := range all {
		if n.Label == label && n.Role != input.RoleText {
			n.Bounds = wt.clipBounds(n.Bounds)
			return n, true
		}
	}
	for _, n := range all {
		if n.Label == label || n.Text == label {
			n.Bounds = wt.clipBounds(n.Bounds)
			return n, true
		}
	}
	return uitest.Node{}, false
}

func (wt *windowTester) Find(label string) (testRect, bool) {
	wt.rev.Touch()
	wt.tv.StepFrame(0)
	n, ok := wt.findExact(label, true)
	if !ok {
		return testRect{}, false
	}
	return rectFromGeom(n.Bounds), true
}

func (wt *windowTester) Click(label string) error {
	wt.rev.Touch()
	wt.tv.StepFrame(0)
	if n, ok := wt.findExact(label, false); ok {
		cx, cy := n.Center()
		wt.ClickAt(float32(cx), float32(cy))
		return nil
	}
	return fmt.Errorf("windowTester: %q not found in %v", label, wt.Texts())
}

func (wt *windowTester) Texts() []string {
	var out []string
	seen := make(map[string]bool)
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	if tree := wt.tv.AccessTree(); tree != nil {
		for _, an := range tree.Nodes {
			add(an.Label)
			add(an.Value)
		}
	}
	for _, n := range wt.tv.FindAllByText(" ") {
		add(n.Text)
		add(n.Label)
	}
	for _, info := range wt.tv.View().Dev().TreeSnapshot() {
		add(info.Text)
		add(info.Label)
	}
	return out
}

func (wt *windowTester) HasText(sub string) bool {
	if _, ok := wt.findExact(sub, true); ok {
		return true
	}
	for _, txt := range wt.Texts() {
		if strings.Contains(txt, sub) {
			return true
		}
	}
	return false
}

func (wt *windowTester) Focused(label string) bool {
	n, ok := wt.tv.FocusedNode()
	if !ok {
		return false
	}
	return n.Label == label || n.Text == label || strings.Contains(n.Label, label)
}

func (wt *windowTester) Access(label string) (testAccessNode, bool) {
	tree := wt.tv.AccessTree()
	if tree == nil {
		return testAccessNode{}, false
	}
	for _, an := range tree.Nodes {
		if an.Label == label {
			return testAccessNode{
				Name:   an.Label,
				Bounds: rectFromGeom(wt.clipBounds(an.Bounds)),
				Role:   an.Role,
			}, true
		}
	}
	return testAccessNode{}, false
}

func (wt *windowTester) AccessByRole(role input.AccessRole, label string) (testAccessNode, bool) {
	tree := wt.tv.AccessTree()
	if tree == nil {
		return testAccessNode{}, false
	}
	for _, an := range tree.Nodes {
		if an.Role == role && an.Label == label {
			return testAccessNode{
				Name:   an.Label,
				Bounds: rectFromGeom(wt.clipBounds(an.Bounds)),
				Role:   an.Role,
			}, true
		}
	}
	return testAccessNode{}, false
}

func (wt *windowTester) Image() image.Image {
	return wt.tv.Screenshot()
}

func (wt *windowTester) TextInputActive() (bool, input.TextInputPurpose) {
	st := wt.tv.Harness().TextInputState()
	return st.Active, st.Purpose
}

func (wt *windowTester) TextCaret() (testRect, bool) {
	st := wt.tv.Harness().TextInputState()
	if !st.Active || st.Caret.H <= 0 {
		return testRect{}, false
	}
	return rectFromGeom(st.Caret), true
}
