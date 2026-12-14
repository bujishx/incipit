package page

import (
	"time"

	"github.com/caelyreth/incipit/internal/editor/vocab"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/gfx/text"
	"github.com/ekesti/etch/ui"
)

// selectionToolsView lays the tools over what they stand for: centred
// over it, above it where the page's view has room, else below, kept in
// the view's width. A track the page's height moves with the page's
// scroll at once, so the tools stay with the text as it scrolls: built
// each frame the page moves under them, at the frame's offset.
//
// They show where they stand from their first frame: laid out unseen
// once, they are placed by their measured size and rise in there, from
// the selection's side. Only after do they move, as the selection or
// their groups change, on the bar's own motion.
type toolsViewCache struct {
	r      text.Rect
	groups []components.ToolGroup
	valid  bool
}

type toolsRenderState struct {
	r       text.Rect
	offset  float32
	viewW   float32
	viewH   float32
	top     float32
	armed   bool
	open    string
	version uint64
}

func (el *Element) selectionToolsView(c *ui.Ctx, pl *pageLayout, focused bool) {
	t := &el.tools
	r, wait, ok := el.toolsAnchor(c, pl, focused)
	ui.Key(c, "tools-rest", func() {
		ui.After(c, wait > 0, wait, el.wake)
	})
	t.shown = ok
	if !ok {
		t.open, t.settle = "", components.ToolSettle{}
	} else {
		// The page stands where this frame's paint will step it, at the
		// frame's time, so the track moves with the text as it glides.
		el.stepViewport(time.Unix(0, 0).Add(c.Now()), el.animate)
	}
	cache := ui.Use(c, func() *toolsViewCache { return &toolsViewCache{} })
	if ok {
		cache.r, cache.groups, cache.valid = r, el.Tools(vocab.SurfaceTools), true
	}
	if !cache.valid {
		return
	}
	snap := ui.Use(c, func() *toolsRenderState {
		return &toolsRenderState{}
	})
	if ok {
		*snap = toolsRenderState{
			r:       cache.r,
			offset:  el.offset(),
			viewW:   el.viewport.W,
			viewH:   el.viewport.H,
			top:     el.Top,
			armed:   t.armed,
			open:    t.open,
			version: el.Editor.Engine.Version(),
		}
	}
	animate := el.animate
	ui.Presence(c, ok, toolsTransition(animate, t.rise), func(c *ui.Ctx, st ui.PresenceState) {
		cur := *snap
		r := cur.r
		semantic := el.Theme
		scale := components.UIFontSize(c)
		gap := theme.Space06.DIPs(scale)
		margin := theme.Space08.DIPs(scale)
		trackH := cur.top + cur.viewH
		if pl != nil {
			trackH = cur.top + pl.height + cur.viewH
		}
		track := ui.Box(c).Float().Pos(0, 0).
			Size(ui.Px(cur.viewW), ui.Px(trackH)).
			PassThrough().
			ZOrder(1)
		if st.Exiting {
			track = track.BindOpacity(st.Progress)
		}
		if animate && st.Exiting {
			track = track.BindTranslateY(ui.Lerp(c, -cur.offset+t.rise/2, -cur.offset, st.Progress))
		} else {
			track = track.TranslateY(-cur.offset)
		}
		track.Body(func() {
			sizeSt := ui.Use(c, func() *ui.State[text.Rect] { return ui.NewState(text.Rect{}) })
			size := sizeSt.Get(c)
			placed := ui.Use(c, func() *bool { return new(bool) })
			side := components.HintAbove
			move := false

			rise := theme.Space04.DIPs(scale)
			targetX := margin
			targetY := r.Y + cur.top
			if size.W > 0 {
				at := text.Rect{X: r.X + el.column, Y: r.Y + cur.top - cur.offset, W: r.W, H: r.H}
				above := at.Y-gap-size.H >= margin
				targetX = max(margin, min(at.X+at.W/2-size.W/2, cur.viewW-size.W-margin))
				targetY = r.Y + cur.top - gap - size.H
				if !above {
					targetY, rise, side = r.Y+r.H+cur.top+gap, -rise, components.HintBelow
				}
			}

			holder := ui.Row(c).Float().Pos(0, 0).
				Size(ui.Px(cur.viewW), ui.Px(trackH)).
				Align(ui.AlignStart, ui.AlignStart).PassThrough()
			if size.W <= 0 {
				// Unmeasured: laid out unseen, its rise not begun.
				holder = holder.Pad(ui.Edge{Top: r.Y + cur.top}).Opacity(0)
			} else {
				// Place holder directly at (targetX, targetY) and let ToolBar's L1 LayoutTransition
				// glide both position and width on one unified spring without fighting.
				holder = holder.Pad(ui.Edge{Top: targetY, Left: targetX})
				if animate && !st.Exiting {
					shown := ui.Spring(c, 1, components.Glide(components.MotionNormal), 0)
					holder = holder.BindOpacity(shown).BindTranslateY(ui.Lerp(c, rise, 0, shown))
				}
				t.rise = rise
				move = animate && *placed && !st.Exiting
				*placed = true
			}
			groups := cache.groups
			openPtr := &t.open
			settlePtr := &t.settle
			if st.Exiting {
				openPtr = nil
				settlePtr = nil
			}
			holder.Body(func() {
				components.ToolBar{
					Key: "selection-tools-bar", Label: locales.SelectionTools(), Groups: groups,
					Room: cur.viewW - 2*margin, Animate: animate && !st.Exiting, Side: side,
					Keyed: true, Armed: cur.armed, Open: openPtr, Run: el.RunTool,
					Settle: settlePtr, Size: components.CompactButton, Move: move,
				}.View(c, semantic).Shrink(0).OnLayout(func(b, _ geom.RectF) {
					measured := text.Rect{W: float32(b.W), H: float32(b.H)}
					if measured.W > 0 && measured != sizeSt.Peek() {
						sizeSt.Set(measured)
					}
				})
			})
		})
	})
}

// toolsTransition lets the tools go quickly, back the way they rose. Their coming is their own
// rise, and their moves the bar's: placed at once, the bar goes to its new
// place on the motion of its width (ToolBar.Move), so a group coming or
// going grows it about its middle.
func toolsTransition(animate bool, _ float32) ui.PresenceSpec {
	if !animate {
		snap := ui.SpringSpec{Instant: true}
		return ui.PresenceSpec{Enter: snap, Exit: snap}
	}
	sp := components.Glide(components.MotionQuick)
	return ui.PresenceSpec{Enter: sp, Exit: sp}
}
