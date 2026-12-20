package shell

import (
	"math"
	"time"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

// The window looks at the field or at the desk (buildStage). The field
// is where the window opens and where it comes back to: a sheet opened
// goes to the desk, and the desk left, or its last sheet closed, comes
// back to the field. On the field the desk rests in its lane at the
// window's right edge (lane.go), there with nothing open too; going to it,
// the field goes aside to the left and the desk comes up out of the lane,
// and leaving, it goes back into it.

// aside is how the field stands aside as the desk comes up.
var aside = stageAside{Shift: 0.18, Dim: 0.5}

// OnDesk reports whether the window looks at the desk, or is going there.
func (s *State) OnDesk() bool { return s.onDesk && len(s.Open) > 0 }

// ShowDesk has the window go to the desk, its sheet in front taking the
// keyboard, where there is one open.
func (s *State) ShowDesk() {
	if len(s.Open) == 0 {
		return
	}
	s.onDesk = true
	s.field.focus = false
	s.desk.claim = s.ActiveColumn
	s.actionDock.settle = components.ToolSettle{}
	s.leaveSettings()
}

// ShowField has the window go to the field, its pill taking the keyboard.
func (s *State) ShowField() {
	s.onDesk, s.field.rerank = false, true
	s.field.focus = true
	s.desk.wroteAt = time.Time{}
	s.actionDock.settle = components.ToolSettle{}
}

// SearchCommands has the window go to the field, the pill set to name the
// app's commands.
func (s *State) SearchCommands() {
	s.ShowField()
	s.setWords(">")
}

// escapeTwice is how soon after one Escape on the desk a second goes to
// the field.
const escapeTwice = 400 * time.Millisecond

// deskEscape hears Escape on the desk: pressed twice in quick succession,
// and not taken by what has the keyboard, it goes back to the field.
func (s *State) deskEscape(now time.Time) bool {
	if !s.OnDesk() {
		return false
	}
	if s.desk.switcher.open {
		// The switcher open, Escape puts it away, and no more.
		s.escapedAt = time.Time{}
		s.closeSwitcher()
		return true
	}
	if now.Sub(s.escapedAt) > escapeTwice {
		s.escapedAt = now
		return true
	}
	s.escapedAt = time.Time{}
	s.returnToField()
	return true
}

// returnToField goes back from the desk to the field, the keyboard with
// the field, not its pill: going back is not setting out to search.
func (s *State) returnToField() {
	s.onDesk, s.field.rerank = false, true
	s.field.quiet = true
	s.desk.wroteAt = time.Time{}
	s.actionDock.settle = components.ToolSettle{}
}

// ToggleField goes to the field from the desk, and back: arriving at the
// field as every way back does (returnToField), the keyboard with the
// field.
func (s *State) ToggleField() {
	if s.OnDesk() {
		s.returnToField()
		return
	}
	s.ShowDesk()
}

// viewSpring returns the L1 GPU-driven transition progress [0..1] from Field (0)
// to Desk (1), its current snapshot value, and whether it has settled at target.
func (s *State) viewSpring(c *ui.Ctx, root ui.Node, w float32, animate bool) (ui.Channel, float32, bool) {
	target := float32(0)
	if s.OnDesk() {
		target = 1
	}
	spec := components.Glide(components.MotionScene)
	eps := 0.05 / float64(max(w, 1))
	spec.SettleEps = eps
	spec.VelocityEps = eps * math.Sqrt(max(spec.Stiffness, 1))
	if !animate {
		spec.Instant = true
	}
	var ch ui.Channel
	var settled bool
	ui.Key(c, handleAnimKey{node: root.Key(), name: "view"}, func() {
		ch = ui.Spring(c, target, spec)
		settled = !animate || (!ch.Active(c) && abs32(ch.Value()-target) <= float32(eps))
		if !settled {
			ui.OnSettle(c, ch, func() {
				s.markDirty()
			})
		}
	})
	at := max(0, min(1, ch.Value()))
	s.view = at
	return ch, at, settled
}

// deskRest is where the desk rests this frame: in the lane.
func (s *State) deskRest(w, h float32) stageRect {
	if !s.lane.preview.Empty() {
		return s.lane.preview
	}
	return stageRect{X: w, W: w, H: h}
}

// deskFrame is how the desk is cut away from filling the window: the
// radius of its corners, and the width and color of its edge, in its own
// points.
type deskFrame struct {
	corner, width float32
	edge          ui.Color
	cornerCh, widthCh    ui.Channel
	edgeCh               ui.Channel
	geomBound, edgeBound bool
}

// leanDesk stands the desk where the scene says, and returns how it is
// cut (deskView). Away from the desk, the desk takes no input but a press,
// which brings it up, or opens a sheet when empty.
func (s *State) leanDesk(c *ui.Ctx, area ui.Node, semantic theme.Theme, look stageLook, rest stageRect, viewCh ui.Channel, w, h, upright float32, flying bool) deskFrame {
	var frame deskFrame
	if flying {
		vc := viewCh.Clamp(c, 0, 1)
		k := s.Settings.UIFontSize / theme.DefaultUIFontSize
		restScale := max(rest.W/max(w, 1), 0.01)
		restOffX := rest.X + rest.W/2 - w/2
		restOffY := rest.Y + rest.H/2 - h/2
		scaleCh := ui.Lerp(c, restScale, 1, vc)
		cornerScreenCh := ui.Lerp(c, laneRadius*k, 0, vc.Smoothstep(c, 1-deskSquaring, 1))
		frame.cornerCh = ui.Div(c, cornerScreenCh, scaleCh)
		frame.widthCh = ui.Recip(c, scaleCh)
		frame.corner, frame.width = frame.cornerCh.Value(), frame.widthCh.Value()
		frame.geomBound = true
		if len(s.Open) > 0 {
			frame.edge = semantic.Border.Default
			frame.edgeCh = ui.Lerp(c, 1, 0, vc.Smoothstep(c, deskEdgeFull, 1-deskEdgeGone))
			frame.edgeBound = true
		}
		area.TransformOrigin(0.5, 0.5).Bind().
			Scale(scaleCh).
			TranslateX(ui.Lerp(c, restOffX, 0, vc)).
			TranslateY(ui.Lerp(c, restOffY, 0, vc)).
			Radius(frame.cornerCh)
	} else if upright < 1 {
		k := s.Settings.UIFontSize / theme.DefaultUIFontSize
		away, inv := 1-upright, 1/max(look.Scale, 0.01)
		frame.corner, frame.width = deskCorner(k, away)*inv, inv
		if edge := deskEdge(away); edge > 0 && len(s.Open) > 0 {
			frame.edge = semantic.Border.Default.ScaleAlpha(edge)
		}
		area.TransformOrigin(0.5, 0.5).Scale(look.Scale).
			Translate(look.Offset.X, look.Offset.Y).Radius(frame.corner)
	}
	if s.OnDesk() {
		return frame
	}
	area.Cursor(input.CursorPointer)
	if len(s.Open) == 0 {
		area.Access(ui.Access{
			Role:    input.RoleButton,
			Label:   locales.NewSheetOnDesk(),
			Actions: input.ActionPress,
		}).OnClick(func(*ui.InputEvent) {
			if s.Library != nil {
				s.Library.NewSheet(s.CurrentGroup(), Last)
				s.ShowDesk()
			}
		})
		return frame
	}
	area.Access(ui.Access{
		Role:    input.RoleButton,
		Label:   locales.GoToDesk(),
		Actions: input.ActionPress,
	}).OnClick(func(*ui.InputEvent) {
		s.ShowDesk()
	})
	return frame
}

// deskCorner is how round the desk's corners are, in the window's points,
// at away from filling it (1 resting in its lane, 0 filling the window):
// as round as the shelves in the lane, squaring over the last of the way
// up, so they come to the window's own corners without a seam of the
// field showing between, nor a jump as the desk arrives.
func deskCorner(k, away float32) float32 {
	return laneRadius * k * components.Smoothstep(away/deskSquaring)
}

// deskEdge is how much of its line the desk shows at away from filling
// the window: gone early on the way up, before it nears the window's own
// edges, and coming back late on the way down.
func deskEdge(away float32) float32 {
	return components.Smoothstep((away - deskEdgeGone) / (1 - deskEdgeGone - deskEdgeFull))
}

// deskSquaring is how much of the way up the desk's corners square over;
// deskEdgeGone how far from the window its line is gone, and deskEdgeFull
// how near its lane it is whole.
const deskSquaring, deskEdgeGone, deskEdgeFull = 0.35, 0.6, 0.1

// openSheetsMenu lists the sheets open on the desk, in their order, the
// one in front checked: chosen, the desk comes up on it. It says what the
// desk resting in its lane holds, which is too small to read.
func (s *State) openSheetsMenu(m *components.Menu) {
	for _, page := range s.Open {
		page := page
		title := page.Title
		if title == "" {
			title = locales.Untitled()
		}
		m.Item(title, func() {
			if s.SelectColumn != nil {
				s.SelectColumn(page.Column)
			}
			s.ShowDesk()
		}).ID("open-" + page.Column).Checked(page.Column == s.ActiveColumn)
	}
	m.Separator()
	s.verbItem(m, "page.new", locales.NewSheet(), components.IconNewSheet, s.Library != nil, func() {
		s.Library.NewSheet(s.CurrentGroup(), Last)
		s.ShowDesk()
	})
}
