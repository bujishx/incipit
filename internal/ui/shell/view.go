package shell

import (
	"runtime"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"ekesti.dev/etch/kit/focus"
	"ekesti.dev/etch/kit/overlay"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

// FocusWithin reports whether the keyboard focus is anywhere in the shell,
// what floats over it among it: a press on what takes no focus, as a
// pane's background, leaves it nowhere.
func (s *State) FocusWithin(c *ui.Ctx) bool {
	return s.rootRef.FocusWithin(c)
}

// Typing reports whether a field of the shell is open for typing, or about
// to take the focus as it opens: a sheet's find, the pill on the field, or
// a group's name being written.
func (s *State) Typing() bool {
	return s.FindRequested || s.finder.open || s.desk.switcher.open || !s.OnDesk() || s.field.renaming != ""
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
	if changing {
		c.RequestFrame()
	}
	followWait := s.follow(now)
	w, h := viewportSize(c)
	layout := theme.DefaultLayout
	rootRef := ui.Use[ui.Ref](c)
	root := ui.Box(c).Ref(rootRef).Fill().Bg(semantic.Surface.Background).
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
			if s.OnDesk() {
				if matchesShortcut(ev, 0, input.KeyEscape) {
					if s.deskEscape(s.frameNow(c)) {
						ev.StopPropagation()
					}
				}
				return
			}
			if c.FocusTakesText() {
				return
			}
			switch {
			case matchesShortcut(ev, 0, input.KeyEscape):
				s.escapeField()
				ev.StopPropagation()
			case !s.InSettings() && matchesShortcut(ev, primaryMod(), input.KeyZ):
				s.Undo()
				ev.StopPropagation()
			case !s.InSettings() && (matchesShortcut(ev, primaryMod()|input.ModShift, input.KeyZ) || (runtime.GOOS != "darwin" && matchesShortcut(ev, primaryMod(), input.KeyY))):
				s.Redo()
				ev.StopPropagation()
			case s.field.acting && matchesShortcut(ev, 0, input.KeyUp):
				s.actionKey(input.KeyUp)
				ev.StopPropagation()
			case s.field.acting && matchesShortcut(ev, 0, input.KeyDown):
				s.actionKey(input.KeyDown)
				ev.StopPropagation()
			case s.field.acting && matchesShortcut(ev, 0, input.KeyEnter):
				s.actionKey(input.KeyEnter)
				ev.StopPropagation()
			}
		})
	s.rootRef = rootRef
	animate := s.animate(c)
	s.field.drag = activeShellDrag(c)
	s.keepDesk()
	viewCh, at, settled := s.viewSpring(c, root, w, animate)
	viewClamped := viewCh.Clamp(c, 0, 1)
	flying := !settled
	hidden := s.OnDesk() && settled
	root.Body(func() {
		overlay.ProvideTooltipGroup(c, focus.HoverDelayOpts{OpenDelay: theme.TooltipDelay}, func() {
			ui.Provide(c, ui.EnvFg(), semantic.Text.Default, func() {
				components.Menus(c, semantic, s.Settings.DrawnMenus, func() {
					room := fieldRoom{w - 2*s.laneRoom(), h, s.Settings.UIFontSize}
					resized := !hidden && (room != s.field.room || s.field.resizing)
					if resized {
						s.field.resizing = true
					}
					fieldAnimate := animate && !s.field.hidden && !resized && settled
					fieldLook := stageLook{Scale: 1, Shown: 1}
					fieldStage := ui.Box(c).Absolute().Pos(0, 0).Size(ui.Px(w), ui.Px(h)).PassThrough()
					if s.OnDesk() || flying {
						fieldStage = fieldStage.PassThroughSubtree()
					}
					if s.OnDesk() {
						fieldStage = fieldStage.Disabled(true)
					}
					if flying {
						fieldStage.Bind().TranslateX(ui.Lerp(c, 0, -aside.Shift*w, viewClamped))
					} else if !hidden && at > 0.001 {
						fieldStage = fieldStage.TranslateX(-at * aside.Shift * w)
					}
					fieldStage.Body(func() {
						ui.Key(c, "field-scope", func() {
							ui.Scope(c, func(c *ui.Ctx) {
								s.fieldView(c, semantic, fieldLook, s.laneRoom(), w-2*s.laneRoom(), h, hidden, fieldAnimate)
							})
						})
						ui.Key(c, "field-lane-scope", func() {
							ui.Scope(c, func(c *ui.Ctx) {
								s.fieldLaneView(c, semantic, fieldLook, w, h, hidden, fieldAnimate)
							})
						})
					})
					ui.Key(c, "lane-scope", func() {
						ui.Scope(c, func(c *ui.Ctx) {
							s.laneView(c, semantic, w, h, hidden, fieldAnimate)
						})
					})
					rest := s.deskRest(w, h)
					scene := buildStage(w, h, at, rest, aside)
					if !hidden && (flying || at > 0.001) {
						// The field darkens behind the desk coming up: a veil over it,
						// so the field is not painted anew each frame of the way.
						ui.Key(c, "veil", func() {
							veil := ui.Box(c).Absolute().Pos(0, 0).Size(ui.Px(w), ui.Px(h)).PassThrough().
								Bg(semantic.Surface.Background)
							if flying {
								veil.Bind().Opacity(ui.Lerp(c, 0, aside.Dim, viewClamped))
							} else {
								veil.Opacity(1 - scene.Field.Shown)
							}
						})
					}
					ui.Key(c, "desk-view", func() {
						ui.Scope(c, func(c *ui.Ctx) {
							s.deskView(c, semantic, layout, scene, rest, viewClamped, settled, w, h, animate)
						})
					})
					components.Floating(c, func() {
						if len(s.desk.columns) > 0 && (s.OnDesk() || flying || at > 0.5) {
							ui.Key(c, "dock", func() {
								s.dock(c, semantic, viewClamped, flying)
							})
						}
					})
					s.infoView(c, semantic, animate)
				})
			})
		})
		if followWait > 0 {
			c.WakeAfter(followWait)
		}
	})
	s.textFocused = c.FocusTakesText()
}
