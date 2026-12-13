package settings

import (
	"github.com/caelyreth/incipit/internal/app/keymap"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

// captureLine is the one control that takes a shortcut, in place of a
// Keymap row's keys. It asks for keys, and when the keys are taken it says so in place, in the
// same line, turning from the accent to a warning while its words cross
// over, so a conflict reads as the recording's answer, not as a new row. It
// stays live meanwhile: another chord tries again, Return takes the key
// anyway, Escape gives up.
type captureLine struct {
	Key    string
	Prompt string
	// Compact sets the line at a field's height, as in a toolbar beside
	// other controls; otherwise it is a little taller, to hold a sentence
	// and its buttons with room.
	Compact bool
	// Height, when set, is the line's height, as where it stands in for
	// a row's keys.
	Height float32
	// Live is false for the picture of a closing line: it takes no focus
	// or keys, and its buttons do nothing.
	Live bool
	// Conflict, when set, is the answer to the last chord pressed.
	Conflict *keyConflict
	Chosen   func(keymap.Chord)
	Cancel   func()
	// Clear, Reset and Replace are offered when set: Backspace clears,
	// Use default resets, and Replace takes a key another action holds.
	Clear   func()
	Reset   func()
	Replace func()
}

const (
	captureRecording = "recording"
	captureTaken     = "taken"
	captureReserved  = "reserved"
)

type captureSlot struct {
	wasLive   bool
	live      bool
	canceling bool
	cancel    func()
	line      captureLine
}

func (s *State) captureLine(c *ui.Ctx, semantic theme.Theme, line captureLine) {
	scale := s.Theme.UIFontSize
	metrics := theme.DefaultControls.Scaled(scale)
	animate := s.motion(c)
	state, message, edge := captureRecording, line.Prompt, semantic.Border.Focused
	if conflict := line.Conflict; conflict != nil {
		chord := keymap.Spell(conflict.Target, keymap.PlatformCurrent)
		state, edge = captureTaken, semantic.Status.Warning.Foreground
		message = locales.AssignedTo(chord, conflict.Owner.Label)
		if conflict.Reserved {
			state = captureReserved
			message = locales.KeptInAppMenu(chord, conflict.Owner.Label)
		}
	}
	height := metrics.Height
	switch {
	case line.Height > 0:
		height = line.Height
	case !line.Compact:
		height += theme.Space08.DIPs(scale)
	}
	isWarn := state != captureRecording
	warnFrac := float32(0)
	if isWarn {
		warnFrac = 1
	}
	t := components.Follow(c, "capture-edge-"+line.Key, warnFrac, components.MotionNormal, animate)
	edgeCol := mixColor(semantic.Border.Focused, semantic.Status.Warning.Foreground, t)

	ui.Key(c, line.Key, func() {
		slot := ui.Use(c, func() *captureSlot { return &captureSlot{} })
		slot.line = line
		slot.live = line.Live
		slot.canceling = false
		slot.cancel = line.Cancel
		capRef := ui.UseRef(c)

		capH := ui.Row(c).
			Ref(capRef).
			Access(ui.Access{Role: input.RoleTextField, Label: message}).
			H(ui.Px(height)).W(ui.Pct(1)).MinW(ui.Px(0)).Align(ui.AlignStart, ui.AlignCenter).
			Pad(ui.PadTRBL(0, theme.Space06.DIPs(scale), 0, theme.Space12.DIPs(scale))).
			Radius(metrics.Radius).
			Bg(semantic.Surface.Inset).
			Border(ui.Border{Width: 1, Color: edgeCol}).
			Clip(ui.ClipRounded)

		if line.Live {
			capH = capH.FocusNode(ui.FocusNode{
				CaptureShortcuts: true,
				OnBlur: func() {
					if slot.live && !slot.canceling && slot.cancel != nil {
						slot.canceling = true
						slot.cancel()
						s.bump()
					}
				},
			}).Input(ui.Input{
				OnCommand: func(ev *ui.InputEvent) {
					ev.StopPropagation()
				},
				OnKeyDown: func(ev *ui.InputEvent) {
					cur := slot.line
					switch {
					case ev.Mods == 0 && ev.Key == input.KeyEscape:
						slot.canceling = true
						if cur.Cancel != nil {
							cur.Cancel()
						}
					case ev.Mods == 0 && ev.Key == input.KeyEnter && cur.Conflict != nil &&
						!cur.Conflict.Reserved && cur.Replace != nil:
						slot.canceling = true
						cur.Replace()
					case ev.Mods == 0 && cur.Clear != nil &&
						(ev.Key == input.KeyBackspace || ev.Key == input.KeyDelete):
						slot.canceling = true
						cur.Clear()
					default:
						raw := *ev
						raw.Kind = ui.EventKeyDown
						if chords := keymap.EventChords(raw, keymap.PlatformCurrent); len(chords) > 0 && cur.Chosen != nil {
							cur.Chosen(chords[0])
						}
					}
					ev.StopPropagation()
					s.bump()
				},
			})
			if !slot.wasLive || !capRef.IsFocused() {
				capRef.Focus(ui.FocusOpts{Quiet: true, PreventScroll: true})
			}
		}
		slot.wasLive = line.Live
		_ = edge

		capH.Body(func() {
			ui.Key(c, state+message, func() {
				ui.Row(c).W(ui.Flex(1)).Shrink(1).MinW(ui.Px(0)).
					Align(ui.AlignStart, ui.AlignCenter).Gap(theme.Space06.DIPs(scale)).Body(func() {
					icon, tint := components.IconKeyboard, semantic.Icon.Accent
					if state != captureRecording {
						icon, tint = components.IconWarning, semantic.Status.Warning.Foreground
					}
					components.Icon(c, icon.SVG(), 16*scale/theme.DefaultUIFontSize, tint)
					components.CenteredLabel(c, message, theme.TextSmall, semantic.Text.Default).
						W(ui.Flex(1)).Shrink(1).MinW(ui.Px(0))
					s.captureTrailing(c, semantic, state, line)
				})
			})
		})
	})
}

// captureTrailing is the end of the line: what the keys can do now, and the
// buttons that do the rest.
func (s *State) captureTrailing(c *ui.Ctx, semantic theme.Theme, state string, line captureLine) {
	// The end keeps its size; the message before it is what gives way.
	hint := func(text string) {
		// Set in from the edge as far as a button's words are.
		components.CenteredLabel(c, text, theme.TextXSmall, semantic.Text.Muted).Shrink(0).
			Pad(ui.PadTRBL(0, theme.Space06.DIPs(s.Theme.UIFontSize), 0, 0))
	}
	// Pressed, a button leaves the keyboard with the line, which would
	// otherwise take its losing the focus for giving up.
	button := func(key, label string, style components.ButtonStyle, action func()) {
		components.Button{
			Key: key, Label: label, Style: style, Size: components.CompactButton,
			Animate: s.motion(c),
			Action: func() {
				if line.Live && action != nil {
					action()
					s.bump()
				}
			},
		}.View(c, semantic).PreserveFocus().Shrink(0)
	}
	switch state {
	case captureTaken:
		button("capture-cancel", locales.Cancel(), components.SubtleButton, line.Cancel)
		button("capture-replace", locales.Replace(), components.WarningButton, line.Replace)
	case captureReserved:
		hint(locales.PressAnotherKey())
		button("capture-cancel", locales.Cancel(), components.SubtleButton, line.Cancel)
	default:
		switch {
		case line.Clear != nil:
			clearKey := keymap.Spell(keymap.NewChord("backspace", keymap.ModifiersNone), keymap.PlatformCurrent)
			hint(locales.EscCancelsBackspaceClears(clearKey))
		default:
			hint(locales.EscToCancel())
		}
		if line.Reset != nil {
			button("capture-reset", locales.UseDefault(), components.SubtleButton, line.Reset)
		}
	}
}
