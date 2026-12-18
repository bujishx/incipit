package page

import (
	"fmt"
	"image"
	"runtime"
	"testing"
	"time"

	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/gfx/text"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/sys/transfer"
	"github.com/ekesti/etch/ui"
	"github.com/ekesti/etch/ui/uitest"
)

type pageTester struct {
	*uitest.TestView
	w, h        int
	rev         *ui.State[uint64]
	axOn        bool
	lastClickAt time.Time
	lastClickX  float32
	lastClickY  float32
	lastClicks  int
}

func newTester(t *testing.T, root func(*ui.Ctx), w, h int) *pageTester {
	t.Helper()
	rev := ui.NewState[uint64](0)
	tv, err := uitest.NewTestView(func(c *ui.Ctx) {
		_ = rev.Get(c)
		root(c)
	}, uitest.TestViewOptions{
		Width:   w,
		Height:  h,
		Scale:   1,
		Backend: "software",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tv.Close)
	tv.StepFrame(0)
	return &pageTester{TestView: tv, w: w, h: h, rev: rev}
}

func (tt *pageTester) SetScale(scale float32) {
	tt.TestView.Resize(tt.w, tt.h, float64(scale))
}

func (tt *pageTester) Frame() {
	if tt.rev != nil {
		tt.rev.Touch()
	}
	tt.TestView.StepFrame(0)
}

func (tt *pageTester) Advance(d time.Duration) time.Duration {
	if d <= 0 {
		return tt.Harness().Advance(0)
	}
	rem := d
	for rem > 0 {
		step := min(rem, 16*time.Millisecond)
		tt.TestView.StepFrame(step)
		rem -= step
	}
	return tt.Harness().Advance(0)
}

func (tt *pageTester) Now() time.Time {
	return time.Unix(0, 0).Add(tt.TestView.View().Now())
}

func (tt *pageTester) Move(x, y float32) {
	tt.TestView.MoveTo(float64(x), float64(y))
}

func (tt *pageTester) Scroll(x, y, dx, dy float32) {
	tt.TestView.Scroll(float64(x), float64(y), float64(dx), float64(dy))
}

func (tt *pageTester) Type(s string) {
	tt.TestView.TypeText(s)
}

func (tt *pageTester) Image() *image.NRGBA {
	return tt.TestView.Screenshot()
}

func (tt *pageTester) ClickAt(x, y float32) {
	now := tt.Now()
	dx := x - tt.lastClickX
	dy := y - tt.lastClickY
	if !tt.lastClickAt.IsZero() && now.Sub(tt.lastClickAt) <= 500*time.Millisecond && dx*dx+dy*dy <= 16 {
		tt.lastClicks++
	} else {
		tt.lastClicks = 1
	}
	tt.lastClickAt, tt.lastClickX, tt.lastClickY = now, x, y
	tt.SendEvent(uitest.Event{Kind: uitest.PointerMove, X: float64(x), Y: float64(y), Pointer: input.PointerMouse})
	tt.SendEvent(uitest.Event{Kind: uitest.PointerDown, X: float64(x), Y: float64(y), Button: 0, Buttons: 1, Clicks: tt.lastClicks, Pointer: input.PointerMouse})
	tt.SendEvent(uitest.Event{Kind: uitest.PointerUp, X: float64(x), Y: float64(y), Button: 0, Buttons: 0, Clicks: tt.lastClicks, Pointer: input.PointerMouse})
	tt.StepFrame(16 * time.Millisecond)
}

func (tt *pageTester) Press(x, y float32) {
	tt.SendEvent(uitest.Event{Kind: uitest.PointerDown, X: float64(x), Y: float64(y), Button: 0, Buttons: 1, Clicks: 1})
	tt.StepFrame(16 * time.Millisecond)
}

func (tt *pageTester) Release(x, y float32) {
	tt.SendEvent(uitest.Event{Kind: uitest.PointerUp, X: float64(x), Y: float64(y), Button: 0, Buttons: 0, Clicks: 1})
	tt.StepFrame(16 * time.Millisecond)
}

func (tt *pageTester) RightClickAt(x, y float32) {
	tt.TestView.RightClickAt(float64(x), float64(y))
}

func (tt *pageTester) LookUp(x, y float32) {
	tt.TestView.LookUp(float64(x), float64(y))
}

func (tt *pageTester) UseScreenReader() {
	tt.axOn = true
	tt.TestView.SetAccessibility(true)
}

func (tt *pageTester) AccessByRole(role input.AccessRole, label string) (uitest.AccessNode, bool) {
	if !tt.axOn {
		return uitest.AccessNode{}, false
	}
	tree := tt.TestView.AccessTree()
	if tree == nil {
		return uitest.AccessNode{}, false
	}
	for _, n := range tree.Nodes {
		if n.Role == role && n.Label == label {
			return n, true
		}
	}
	return uitest.AccessNode{}, false
}

func (tt *pageTester) Menu() []string {
	var labels []string
	for _, n := range tt.FindAllByRole(input.RoleMenuItem) {
		labels = append(labels, n.Label)
	}
	return labels
}

func (tt *pageTester) ChooseMenuItem(label string) error {
	for _, n := range tt.FindAllByRole(input.RoleMenuItem) {
		if n.Label == label {
			tt.TestView.Click(n)
			return nil
		}
	}
	return fmt.Errorf("menu item %q not found", label)
}

func (tt *pageTester) SetFocused(focused bool) {
	if focused {
		tt.SendEvent(uitest.Event{Kind: uitest.SurfaceFocus})
	} else {
		tt.View().Blur()
		tt.SendEvent(uitest.Event{Kind: uitest.SurfaceBlur})
	}
	tt.StepFrame(16 * time.Millisecond)
}

func (tt *pageTester) SetReduceMotion(reduce bool) {
	tt.OverrideEnv(uitest.EnvOverride{ReduceMotion: &reduce})
}

func (tt *pageTester) TextInputActive() (bool, input.TextSelection) {
	st := tt.TestView.TextInputState()
	return st.Active, input.TextSelection{Range: input.TextRange{Start: st.Start, End: st.End}}
}

func (tt *pageTester) TextCaret() (geom.RectF, bool) {
	st := tt.TestView.TextInputState()
	return st.Caret, st.Active
}

func (tt *pageTester) Key(mods input.Modifiers, key input.Key) {
	if mods == 0 {
		tt.TestView.PressKey(key)
		return
	}
	tt.TestView.PressKey(key, mods)
}

func (tt *pageTester) TypeKey(mods input.Modifiers, key input.Key, txt string) {
	tt.Advance(time.Millisecond)
	tt.SendEvent(uitest.Event{Kind: uitest.KeyPressed, Key: key, Mods: mods, Text: txt})
	if txt != "" {
		tt.SendEvent(uitest.Event{Kind: uitest.TextInput, Text: txt})
	}
	tt.Advance(16 * time.Millisecond)
	tt.SendEvent(uitest.Event{Kind: uitest.KeyReleased, Key: key, Mods: mods})
	tt.StepFrame(16 * time.Millisecond)
}

func (tt *pageTester) findNode(label string) (uitest.Node, bool) {
	tree := tt.TestView.AccessTree()
	if tree != nil {
		for _, n := range tree.Nodes {
			if n.Label == label {
				return uitest.Node{ID: n.ID, Role: n.Role, Label: n.Label, Value: n.Value, Bounds: n.Bounds}, true
			}
		}
	}
	return tt.TestView.FindByText(label)
}

func (tt *pageTester) Find(label string) (text.Rect, bool) {
	n, ok := tt.findNode(label)
	if !ok {
		return text.Rect{}, false
	}
	return textRect(n.Bounds), true
}

func (tt *pageTester) Click(label string) error {
	n, ok := tt.findNode(label)
	if !ok {
		return fmt.Errorf("element %q not found", label)
	}
	tt.TestView.Click(n)
	return nil
}

func (tt *pageTester) Texts() []string {
	var out []string
	if tree := tt.TestView.AccessTree(); tree != nil {
		for _, n := range tree.Nodes {
			if n.Label != "" {
				out = append(out, n.Label)
			} else if n.Value != "" {
				out = append(out, n.Value)
			}
		}
	}
	return out
}

func fakeClipboard(ed *Editor) *transfer.Data {
	var stored transfer.Data
	ed.WriteClipboard = func(d transfer.Data) error { stored = d; return nil }
	ed.ReadClipboard = func(...transfer.Format) transfer.Data { return stored }
	ed.ClipboardFormats = func() []transfer.Format { return stored.Formats() }
	return &stored
}

func wordModifier() input.Modifiers {
	if runtime.GOOS == "darwin" {
		return input.ModAlt
	}
	return input.ModCtrl
}

func sendKey(el *Element, mods input.Modifiers, key input.Key, at time.Time) bool {
	prev := el.Editor.clock
	if !at.IsZero() {
		el.Editor.clock = func() time.Time { return at }
	}
	defer func() { el.Editor.clock = prev }()
	return el.handle(&ui.InputEvent{
		Kind: ui.EventKeyDown,
		Mods: mods,
		Key:  key,
	})
}

func sendScroll(el *Element, x, y, dx, dy float32, precise bool, at time.Time) bool {
	prev := el.Editor.clock
	if !at.IsZero() {
		el.Editor.clock = func() time.Time { return at }
	}
	defer func() { el.Editor.clock = prev }()
	el.pointer.X, el.pointer.Y = x, y
	return el.handle(&ui.InputEvent{
		Kind:    ui.EventPointerScroll,
		LocalX:  x,
		LocalY:  y,
		DX:      dx,
		DY:      dy,
		Precise: precise,
	})
}

func sendPointer(el *Element, kind ui.EventKind, button int, x, y float32, clicks int, mods input.Modifiers, at time.Time) bool {
	prev := el.Editor.clock
	if !at.IsZero() {
		el.Editor.clock = func() time.Time { return at }
	}
	defer func() { el.Editor.clock = prev }()
	return el.handle(&ui.InputEvent{
		Kind:   kind,
		Button: button,
		LocalX: x,
		LocalY: y,
		Clicks: clicks,
		Mods:   mods,
	})
}
