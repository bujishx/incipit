package shell

import (
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/ekesti/etch/kit/focus"
	"github.com/ekesti/etch/kit/overlay"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

// FocusWithin reports whether the keyboard focus is anywhere in the shell,
// what floats over it among it: a press on what takes no focus, as a
// pane's background, leaves it nowhere.
func (s *State) FocusWithin(c *ui.Ctx) bool {
	return s.rootRef.FocusWithin() || s.dockRef.FocusWithin()
}

// Typing reports whether a field of the shell is open for typing, or about
// to take the focus as it opens: a sheet's find, the pill on the field, or
// a group's name being written.
func (s *State) Typing() bool {
	return s.FindRequested || s.finder.open || !s.OnDesk() || s.field.renaming != ""
}

// View draws the field and the desk where the window looks (scene.go),
// and the writing actions floating over them.
func (s *State) View(c *ui.Ctx) {
	_ = s.revState().Get(c)
	relayout := s.field.relayoutDirty
	s.field.relayoutDirty = false
	if !relayout {
		s.field.resizing = false
	}
	now := s.Colors.FrameNow(c)
	s.syncClock(c, now)
	semantic, changing := s.Colors.At(s.Settings, now)
	s.requestNextFrame(c, "view-colors", changing)
	followWait := s.follow(now)
	w, h := viewportSize(c)
	layout := theme.DefaultLayout
	rootRef := ui.UseRef(c)
	root := ui.Box(c).Ref(rootRef).Fill().Bg(semantic.Surface.Background).Clip(ui.ClipRect).
		Input(ui.Input{
			OnCapture: func(ev *ui.InputEvent) {
				if ev == nil {
					return
				}
				switch ev.Kind {
				case ui.EventPointerDown, ui.EventPointerUp:
					s.markDirty()
				}
			},
			OnScroll: func(*ui.InputEvent) {
				s.markDirty()
			},
			OnTextInput: func(*ui.InputEvent) {
				s.markDirty()
			},
		}).
		OnKeyDown(func(ev *ui.InputEvent) {
			s.markDirty()
			if matchesShortcut(ev, 0, input.KeyEscape) {
				if s.deskEscape(s.frameNow(c)) {
					ev.StopPropagation()
				}
			}
		})
	s.rootRef = rootRef
	animate := s.animate(c)
	s.field.drag, s.field.dragNext = s.field.dragNext, nil
	at := s.viewAt(c, root, w, animate)
	root.Body(func() {
		overlay.ProvideTooltipGroup(c, focus.HoverDelayOpts{OpenDelay: theme.TooltipDelay}, func() {
			ui.Provide(c, ui.EnvFg(), semantic.Text.Default, func() {
				components.Menus(c, semantic, s.Settings.DrawnMenus, func() {
					hidden := at >= 0.999
					room := fieldRoom{w - 2*s.laneRoom(), h, s.Settings.UIFontSize}
					resized := !hidden && (room != s.field.room || s.field.resizing)
					if resized {
						s.field.resizing = true
					}
					fieldAnimate := animate && !s.field.hidden && !resized
					look := buildStage(w, h, at, stageRect{W: w, H: h}, aside).Field
					s.fieldView(c, semantic, look, s.laneRoom(), w-2*s.laneRoom(), h, hidden, fieldAnimate)
					s.fieldLaneView(c, semantic, look, w, h, hidden, fieldAnimate)
					s.laneView(c, semantic, w, h, hidden, fieldAnimate)
					scene := buildStage(w, h, at, s.deskRest(w, h), aside)
					if at > 0.001 {
						// The field darkens behind the desk coming up: a veil over it,
						// so the field is not painted anew each frame of the way.
						ui.Key(c, "veil", func() {
							ui.Box(c).Float().Pos(0, 0).Size(ui.Px(w), ui.Px(h)).PassThrough().
								Bg(semantic.Surface.Background.ScaleAlpha(1 - scene.Field.Shown))
						})
					}
					ui.Key(c, "desk-view", func() {
						s.deskView(c, semantic, layout, scene, w, h, animate)
					})
					components.Floating(c, func() {
						if len(s.desk.columns) > 0 && s.view > 0.5 {
							ui.Key(c, "dock", func() {
								s.dock(c, semantic)
							})
						}
					})
					s.infoView(c, semantic, animate)
				})
			})
		})
		if followWait > 0 {
			after(c, "follow", followWait)
		}
	})
	s.textFocused = c.FocusTakesText()
}
