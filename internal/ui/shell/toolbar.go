package shell

import (
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch/ui"
)

// dockState is the dock's between frames.
type dockState struct {
	// open is the tool choice whose menu shows, and settle holds its
	// groups while what they are offered for keeps changing.
	open   string
	settle components.ToolSettle
}

// dockGroups are the dock's own actions, after the page's tools: the
// writing modes, drawn in c.
func (s *State) dockGroups(c *ui.Ctx, semantic theme.Theme, animate bool) []components.ActionGroup {
	typewriter := func() {
		components.IconButton{
			Key: "typewriter", Label: locales.Typewriter(), Binding: s.Toolbar.Bindings.Typewriter,
			Icon:  components.IconTypewriter.SVG(),
			Style: components.SubtleButton, Size: components.MediumButton,
			Selected: s.Toolbar.Typewriter, Disabled: !s.Toolbar.TypewriterEnabled, Animate: animate,
			IconColor: semantic.Icon.Muted, Action: func() {
				if s.Typewriter != nil {
					s.Typewriter(!s.Toolbar.Typewriter)
				}
			},
		}.View(c, semantic)
	}
	return []components.ActionGroup{{Key: "presentation", Label: locales.Presentation(), Actions: []func(){typewriter}}}
}

func (s *State) formatBar(c *ui.Ctx, semantic theme.Theme, room float32) {
	animate := s.animate(c)
	var tools []components.ToolGroup
	if s.Tools != nil {
		tools = s.Tools()
	}
	components.ToolBar{
		Key: "writing-actions", Label: locales.WritingActions(), Groups: tools, Extra: s.dockGroups(c, semantic, animate),
		Room: room, Animate: animate, Side: components.HintAbove, Open: &s.actionDock.open,
		Settle: &s.actionDock.settle, Move: true,
		Run: func(id string) {
			if s.RunTool != nil {
				s.RunTool(id)
			}
		},
	}.View(c, semantic)
}

// dock floats over the desk's foot: the writing actions, or a sheet's find
// in their place while it is open.
func (s *State) dock(c *ui.Ctx, semantic theme.Theme, viewCh ui.Float, flying bool) {
	scale := s.Settings.UIFontSize
	animate := s.animate(c)
	pad := theme.Space16.DIPs(scale)
	width, _ := viewportSize(c)
	room := width - 2*pad
	h := ui.ZStack(c).Float().
		InsetLeft(0).InsetRight(0).
		InsetBottom(theme.DefaultLayout.DockOffset*scale/theme.DefaultUIFontSize).
		PadXY(pad, 0).
		Align(ui.AlignCenter, ui.AlignCenter).
		PassThrough()
		// It comes in over the last half of the way to the desk, and goes in
		// the first half of the way back.
		// Under the desk's switcher it fades with the desk behind the
		// guard, and takes no pointer.
	dim := 1 - guardDim*s.desk.switcher.grown
	if flying {
		op := viewCh.Remap(c, 0.5, 1, 0, 1).Clamp(c, 0, 1)
		if dim < 1 {
			op = op.Mul(c, dim)
	}
		h = h.BindOpacity(op)
	} else {
		opacity := max(0, min(1, s.view*2-1)) * dim
		if opacity < 0.999 {
			h = h.Opacity(opacity)
		}
	}
	if s.desk.switcher.open || !s.OnDesk() || flying {
		h = h.PassThroughSubtree()
	}
	h.Body(func() {
		if !s.finder.open {
			ui.Key(c, "format-bar", func() {
				s.formatBar(c, semantic, room)
			})
		}
		ui.Key(c, "find-bar", func() {
			s.findBarView(c, semantic, animate)
		})
	})
}
