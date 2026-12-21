package shell

import (
	"runtime"
	"time"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/gfx/svg"
	"ekesti.dev/etch/gfx/text"
	"ekesti.dev/etch/kit/pane"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

func shellTextSystem(c *ui.Ctx) *text.System {
	if c != nil && c.TextSystem() != nil {
		return c.TextSystem()
	}
	return text.Shared()
}

var wallClockEpoch = time.Now()

func frameNow(c *ui.Ctx) time.Time {
	if c == nil {
		return wallClockEpoch
	}
	return wallClockEpoch.Add(c.Now())
}

// syncClock aligns the shell's view-relative clock epoch to now (from
// s.Colors.FrameNow(c)) so build and event callbacks share the exact same
// per-View timeline across window reopens and deterministic TestView stepping.
func (s *State) syncClock(c *ui.Ctx, now time.Time) {
	if s == nil || c == nil {
		return
	}
	s.clockEpoch = now.Add(-c.Now())
}

// frameNow returns the current frame timestamp for c in the shell's active
// view clock domain without invoking UI hooks, so it is safe in both build
// code and event callbacks.
func (s *State) frameNow(c *ui.Ctx) time.Time {
	if s != nil && !s.clockEpoch.IsZero() {
		if c == nil {
			return s.clockEpoch
		}
		return s.clockEpoch.Add(c.Now())
	}
	return frameNow(c)
}

func shellFLIPKey(key string) uint64 {
	var h uint64 = 14695981039346656037
	for i := 0; i < len(key); i++ {
		h ^= uint64(key[i])
		h *= 1099511628211
	}
	if h == 0 {
		return 1
	}
	return h
}

// measureText lays out txt at maxW (<=0 disables wrapping) and returns its DIP size.
func measureText(c *ui.Ctx, maxW float32, txt string, style text.Style) (w, h float32) {
	if txt == "" {
		return 0, 0
	}
	sys := shellTextSystem(c)
	l := sys.Layout(text.Params{
		Text:   txt,
		Style:  style,
		Width:  maxW,
		NoWrap: maxW <= 0,
	})
	if l == nil {
		return 0, 0
	}
	return l.Width, l.Height
}

// primaryMod returns the platform primary shortcut modifier (Super on macOS, Ctrl elsewhere).
func primaryMod() input.Modifiers {
	if runtime.GOOS == "darwin" {
		return input.ModSuper
	}
	return input.ModCtrl
}

const shortcutModMask = input.ModCtrl | input.ModAlt | input.ModShift | input.ModSuper

func matchesShortcut(ev *ui.InputEvent, mods input.Modifiers, key input.Key) bool {
	return ev != nil && ev.Key == key && (ev.Mods&shortcutModMask) == mods
}

func (s *State) hoverSetter(hovered *bool) func(bool) {
	return func(e bool) {
		if *hovered != e {
			*hovered = e
			s.markDirty()
		}
	}
}

type handleAnimKey struct {
	node ui.NodeKey
	name string
}

func handleKey(h ui.Node, name string) handleAnimKey {
	return handleAnimKey{node: h.Key(), name: name}
}

func springHandle(c *ui.Ctx, h ui.Node, name string, target float32, d time.Duration, animate bool) ui.Channel {
	if c == nil {
		return ui.ConstChannel(target)
	}
	return components.SpringChannel(c, handleAnimKey{node: h.Key(), name: name}, target, d, animate)
}

func springHandleSpec(c *ui.Ctx, h ui.Node, name string, target float32, spec ui.SpringSpec, animate bool) ui.Channel {
	if c == nil {
		return ui.ConstChannel(target)
	}
	return components.SpringChannelSpec(c, handleAnimKey{node: h.Key(), name: name}, target, spec, animate)
}

func springHandleFrom(c *ui.Ctx, h ui.Node, name string, initial, target float32, d time.Duration, animate bool) ui.Channel {
	if c == nil {
		return ui.ConstChannel(target)
	}
	return components.SpringChannelFrom(c, handleAnimKey{node: h.Key(), name: name}, initial, target, d, animate)
}

func followHandle(c *ui.Ctx, h ui.Node, name string, target float32, d time.Duration, animate bool) float32 {
	if c == nil {
		return target
	}
	return components.Follow(c, handleAnimKey{node: h.Key(), name: name}, target, d, animate)
}

func followHandleFrom(c *ui.Ctx, h ui.Node, name string, initial, target float32, d time.Duration, animate bool) float32 {
	if c == nil {
		return target
	}
	return components.FollowFrom(c, handleAnimKey{node: h.Key(), name: name}, initial, target, d, animate)
}

func jumpHandle(c *ui.Ctx, h ui.Node, name string, value float32) {
	if c == nil {
		return
	}
	components.Jump(c, handleAnimKey{node: h.Key(), name: name}, value)
}

func hoverAmount(c *ui.Ctx, h ui.Node, hovered, animate bool) float32 {
	target := float32(0)
	if hovered {
		target = 1
	}
	if !animate || c == nil {
		return target
	}
	d := components.HoverOut
	if hovered {
		d = components.HoverIn
	}
	return followHandle(c, h, "hover", target, d, true)
}

func themedScrollbar(semantic theme.Theme) pane.ScrollbarStyle {
	return pane.ScrollbarStyle{
		Enabled:        true,
		ThumbColor:     semantic.Scrollbar.Thumb,
		HoverColor:     semantic.Scrollbar.ThumbHover,
		Thickness:      6,
		HoverThickness: 8,
		Inset:          2,
		AutoHide:       true,
	}
}

func passiveContextMenuOpts() components.ContextMenuOpts {
	f := false
	return components.ContextMenuOpts{Focusable: &f}
}

func viewportSize(c *ui.Ctx) (w, h float32) {
	if c == nil {
		return 0, 0
	}
	vp := c.Viewport()
	return float32(vp.W), float32(vp.H)
}

func pointInRect(px, py float32, r geom.RectF) bool {
	return float64(px) >= r.X && float64(px) <= r.X+r.W && float64(py) >= r.Y && float64(py) <= r.Y+r.H
}

func rectFromStage(r stageRect) geom.RectF {
	return geom.RectF{X: float64(r.X), Y: float64(r.Y), W: float64(r.W), H: float64(r.H)}
}

func boolFloat(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

func strokeRoundedRect(p components.VectorPainter, r geom.RectF, radius, width float32, color ui.Color) {
	if r.W <= 0 || r.H <= 0 || width <= 0 {
		return
	}
	inset := width / 2
	x0, y0 := float32(r.X)+inset, float32(r.Y)+inset
	x1, y1 := float32(r.X+r.W)-inset, float32(r.Y+r.H)-inset
	rad := max(0, min(radius-inset, (x1-x0)/2, (y1-y0)/2))
	q := rad * (1 - 0.5522848)
	var pb svg.PathBuilder
	pb.MoveTo(x0+rad, y0)
	pb.LineTo(x1-rad, y0)
	pb.CubicTo(x1-q, y0, x1, y0+q, x1, y0+rad)
	pb.LineTo(x1, y1-rad)
	pb.CubicTo(x1, y1-q, x1-q, y1, x1-rad, y1)
	pb.LineTo(x0+rad, y1)
	pb.CubicTo(x0+q, y1, x0, y1-q, x0, y1-rad)
	pb.LineTo(x0, y0+rad)
	pb.CubicTo(x0, y0+q, x0+q, y0, x0+rad, y0)
	pb.Close()
	p.StrokePath(svg.WrapPath(pb.Commands()), svg.StrokeStyle{Width: width}, color)
}
