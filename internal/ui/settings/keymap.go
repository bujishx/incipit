package settings

import (
	"slices"
	"strings"

	"github.com/caelyreth/incipit/internal/app/keymap"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

// The keymap lists every action by what it acts on: the pages, the
// window, the app, each a section. The query finds actions by name or by
// their keys, written or as $key names one; each row records a new
// shortcut in place, warns before taking one another action holds, and
// resets or clears its own. While any key is changed, a section puts
// every one back.

// changedKey names the section that puts every changed key back.
const changedKey = "changed"

// shortcutGroup is a group of actions, as many of them as a query finds:
// its scope's key names its section.
type shortcutGroup struct {
	key, title, description string
	shortcuts               []appsettings.Shortcut
}

// shortcutGroups are the groups of actions query finds, in order: every
// one, or the one keyed only.
func (s *State) shortcutGroups(query, only string) []shortcutGroup {
	var out []shortcutGroup
	for start := 0; start < len(s.Data.Shortcuts); {
		first := s.Data.Shortcuts[start]
		end := start + 1
		for end < len(s.Data.Shortcuts) && s.Data.Shortcuts[end].Scope == first.Scope {
			end++
		}
		if key := first.Scope.Key(); only == "" || key == only {
			group := shortcutGroup{key: key, title: first.Group, description: first.Scope.Description()}
			for _, shortcut := range s.Data.Shortcuts[start:end] {
				if s.shortcutMatches(shortcut, query) {
					group.shortcuts = append(group.shortcuts, shortcut)
				}
			}
			if len(group.shortcuts) > 0 {
				out = append(out, group)
			}
		}
		start = end
	}
	return out
}

// keymapSection draws the keymap's section sec, as query finds it.
func (s *State) keymapSection(c *ui.Ctx, semantic theme.Theme, sec Section, query string) {
	if sec.Key == changedKey {
		s.section(c, semantic, sec, func() { s.changedKeys(c, semantic) })
		return
	}
	for _, group := range s.shortcutGroups(query, sec.Key) {
		s.section(c, semantic, sec, func() {
			for index, shortcut := range group.shortcuts {
				s.shortcutRow(c, semantic, shortcut, index == len(group.shortcuts)-1, 0)
			}
		})
	}
}

// shortcutMatches reports whether query and the $key the query names find
// shortcut: by its name, its scope, or its keys spelled or said; the key,
// by one of its keys, spelled or said whole.
func (s *State) shortcutMatches(shortcut appsettings.Shortcut, query string) bool {
	if s.Key != "" && !slices.ContainsFunc(shortcut.Bindings, func(binding keymap.Chord) bool {
		return keyNames(binding, s.Key)
	}) {
		return false
	}
	if query == "" {
		return true
	}
	haystack := shortcutWords(shortcut)
	for _, binding := range shortcut.Bindings {
		haystack += " " + keymap.Spell(binding, keymap.PlatformCurrent) +
			" " + keymap.Words(binding, keymap.PlatformCurrent)
	}
	return strings.Contains(strings.ToLower(haystack), query)
}

// shortcutWords is what a search by name matches: the action and its scope.
func shortcutWords(shortcut appsettings.Shortcut) string {
	return shortcut.Label + " " + shortcut.Group
}

// keyNames reports whether key, as a $key value, names binding: spelled
// as the Keymap spells it, or said in its words, case aside.
func keyNames(binding keymap.Chord, key string) bool {
	key = strings.TrimSpace(key)
	return strings.EqualFold(keymap.Spell(binding, keymap.PlatformCurrent), key) ||
		strings.EqualFold(keymap.Words(binding, keymap.PlatformCurrent), key)
}

// KeyNames are the keys the actions hold, spelled, each once, in the
// Keymap's order: the values $key takes.
func (s *State) KeyNames() []string {
	var out []string
	seen := map[string]bool{}
	for _, shortcut := range s.Data.Shortcuts {
		for _, binding := range shortcut.Bindings {
			if name := keymap.Spell(binding, keymap.PlatformCurrent); !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	return out
}

// customized are the actions whose keys differ from the default.
func (s *State) customized() []keymap.CommandID {
	var out []keymap.CommandID
	for _, shortcut := range s.Data.Shortcuts {
		if shortcut.Overridden {
			out = append(out, shortcut.Command)
		}
	}
	return out
}

// changedKeys puts every changed key back as it was.
func (s *State) changedKeys(c *ui.Ctx, semantic theme.Theme) {
	scale := s.Theme.UIFontSize
	inset := theme.Space16.DIPs(scale)
	changed := s.customized()
	ui.Wrap(c).W(ui.Pct(1)).MinW(ui.Px(0)).Align(ui.AlignStart, ui.AlignCenter).Gap(theme.Space08.DIPs(scale)).
		Pad(ui.EdgeTRBL(theme.Space12.DIPs(scale), inset, theme.Space12.DIPs(scale), inset)).Body(func() {
		components.Label(c, locales.ResetKeysDescription(), theme.TextSmall, semantic.Text.Muted).
			W(ui.Flex(1)).MinW(ui.Px(180 * scale / theme.DefaultUIFontSize)).MaxW(ui.Pct(1))
		components.Button{
			Key: "keymap-reset-all", Label: locales.ResetAll(),
			Style: components.OutlinedButton, Animate: s.motion(c),
			Action: func() {
				for _, command := range changed {
					s.apply(appsettings.ResetBinding(command))
				}
				s.Bump()
			},
		}.View(c, semantic)
	})
}

// shortcutRow is one action: its name, and its shortcut as keycaps that
// record a new one when clicked, with reset and clear actions. It records
// in place: the keys give way to the capture line in the row's own line,
// so nothing under it moves, and a key another action holds is answered
// there.
func (s *State) shortcutRow(
	c *ui.Ctx,
	semantic theme.Theme,
	shortcut appsettings.Shortcut,
	last bool,
	indent float32,
) {
	scale := s.Theme.UIFontSize
	animate := s.motion(c)
	inset := theme.Space16.DIPs(scale)
	start := inset + indent
	host := "row-" + string(shortcut.Command)
	recording := s.keyEditing == shortcut.Command && s.keyHost == host
	ui.Key(c, shortcut.Command, func() {
		hovered := ui.Use[bool](c)
		hoverTarget := float32(0)
		if *hovered && !recording {
			hoverTarget = 1
		}
		hoverCh := components.SpringChannel(c, "sc-hov-f-"+string(shortcut.Command), hoverTarget, components.MotionQuick, animate)
		block := ui.Col(c).
			Shrink(0).W(ui.Pct(1)).MinW(ui.Px(0)).
			OnHover(func(entered bool) {
				*hovered = entered
				s.Bump()
			})

		swap := func(key string, grow float32, content func()) {
			ui.Key(c, key, func() {
				part := ui.Row(c).Align(ui.AlignStart, ui.AlignCenter).Gap(theme.Space12.DIPs(scale))
				if grow > 0 {
					part = part.W(ui.Flex(grow)).MinW(ui.Px(0))
				} else {
					part = part.Shrink(0)
				}
				if animate {
					part = part.Animate(ui.Anim{Key: settingsFLIPKey(string(shortcut.Command) + "/" + key), Props: ui.AnimPos, Spring: components.Settle(components.MotionNormal)})
				}
				part.Body(content)
			})
		}
		block.Body(func() {
			ui.Row(c).W(ui.Pct(1)).MinW(ui.Px(0)).Align(ui.AlignStart, ui.AlignCenter).
				MinH(ui.Px(theme.DefaultControls.Scaled(scale).Row + theme.Space08.DIPs(scale))).
				Gap(theme.Space12.DIPs(scale)).
				Pad(ui.EdgeTRBL(theme.Space08.DIPs(scale), inset, theme.Space08.DIPs(scale), start)).
				Body(func() {
					ui.Row(c).W(ui.Flex(1)).MinW(ui.Px(0)).Align(ui.AlignStart, ui.AlignCenter).
						Gap(theme.Space08.DIPs(scale)).Body(func() {
						components.Label(c, shortcut.Label, theme.TextDefault, semantic.Text.Default).
							MinW(ui.Px(0)).MaxLines(1).Truncate(ui.TruncateEnd)
						if shortcut.Overridden {
							ui.Key(c, "custom", func() {
								s.tag(c, semantic, locales.Custom())
							})
						}
						s.policyBadge(c, semantic, shortcut)
					})
					if recording {
						conflict := s.keyConflict
						swap("capture", 1.6, func() {
							// As tall as the keys it stands in for, so the row
							// keeps its height.
							line := s.shortcutCapture(shortcut.Command, true, conflict)
							line.Height = keysHeight(scale)
							s.captureLine(c, semantic, line)
						})
						return
					}
					swap("keys", 0, func() {
						s.shortcutActions(c, semantic, shortcut, hoverCh)
						s.shortcutKeys(c, semantic, shortcut, host)
					})
				})
			if !last {
				ui.Row(c).W(ui.Pct(1)).PadStart(start).Body(func() {
					components.HorizontalDivider(c, semantic, components.VariantDivider)
				})
			}
		})
	})
}

// shortcutActions resets a customized shortcut, always shown while it
// differs from the default, and clears one, shown as the row is hovered.
func (s *State) shortcutActions(
	c *ui.Ctx,
	semantic theme.Theme,
	shortcut appsettings.Shortcut,
	hoverCh ui.Channel,
) {
	animate := s.motion(c)
	command := shortcut.Command
	ui.Row(c).Align(ui.AlignStart, ui.AlignCenter).Gap(theme.Space02.DIPs(s.Theme.UIFontSize)).Body(func() {
		if len(shortcut.Bindings) > 0 {
			clearBtn := components.IconButton{
				Key: "clear-" + string(command), Label: locales.ClearShortcut(),
				Icon: components.IconClose.SVG(), Style: components.SubtleButton,
				Size: components.CompactButton, Animate: animate,
				IconColor: semantic.Icon.Muted,
				Action: func() {
					s.apply(appsettings.Unbind(command))
					s.Bump()
				},
			}.View(c, semantic)
			clearBtn.Bind().Opacity(hoverCh)
		}
		if shortcut.Overridden {
			components.IconButton{
				Key: "reset-" + string(command), Label: locales.ResetShortcut(),
				Icon: components.IconUndo.SVG(), Style: components.SubtleButton,
				Size: components.CompactButton, Animate: animate,
				IconColor: semantic.Icon.Muted,
				Action: func() {
					s.apply(appsettings.ResetBinding(command))
					s.Bump()
				},
			}.View(c, semantic)
		}
	})
}

// shortcutKeys shows the bindings as keycaps; clicking them records anew,
// in their place (shortcutRow).
func (s *State) shortcutKeys(c *ui.Ctx, semantic theme.Theme, shortcut appsettings.Shortcut, host string) {
	scale := s.Theme.UIFontSize
	metrics := theme.DefaultControls.Scaled(scale)
	animate := s.motion(c)
	tkey := triggerKey(host, shortcut.Command)
	btnRef := ui.Use[ui.Ref](c)
	// The keys draw their own ring, the one a key in a sentence draws, for
	// a focus the keyboard brought; given back after recording, quietly.
	ringCh := s.keyRingChannel(c, btnRef, tkey, false, animate)

	activate := func() {
		s.startRecording(shortcut.Command, host)
		s.Bump()
	}

	button := ui.Row(c).
		Ref(btnRef).
		Focusable().
		Cursor(input.CursorPointer).
		Access(ui.Access{
			Role:    input.RoleButton,
			Label:   shortcutLabel(shortcut, shortcut.Command),
			States:  input.AccessFocusable,
			Actions: input.ActionPress,
			OnAction: func(kind input.AccessActionKind, _ input.AccessActionEvent) bool {
				if kind == input.AccessPress {
					activate()
					return true
				}
				return false
			},
		}).
		H(ui.Px(keysHeight(scale))).
		Align(ui.AlignStart, ui.AlignCenter).Gap(theme.Space06.DIPs(scale)).
		PadXY(theme.Space04.DIPs(scale), 0).
		Radius(metrics.Radius).
		Border(ui.Border{Width: 1, Color: ui.Mix(c, ui.Transparent(), semantic.Border.Focused, ringCh)}).
		Interactive(ui.Interactive{
			Hover:  ui.Visual{}.Bg(semantic.GhostElement.Hover),
			Spring: components.HoverInSpring(animate),
		}).
		OnFocus(func(bool) { s.Bump() }).
		OnBlur(func() { s.Bump() }).
		OnClick(func(*ui.InputEvent) { activate() }).
		OnKeyDown(func(ev *ui.InputEvent) {
			if ev.Key == input.KeyEnter || ev.Key == input.KeySpace {
				activate()
				ev.StopPropagation()
			}
		})
	if animate {
		button = button.Animate(ui.Anim{Key: settingsFLIPKey("keys-" + tkey), Props: ui.AnimPos, Spring: components.Settle(components.MotionNormal)})
	}
	button.Body(func() {
		if len(shortcut.Bindings) == 0 {
			ui.Key(c, "unbound", func() {
				ui.Row(c).Align(ui.AlignStart, ui.AlignCenter).Body(func() {
					components.CenteredLabel(c, locales.AddShortcut(), theme.TextSmall, semantic.Text.Muted)
				})
			})
			return
		}
		for _, binding := range shortcut.Bindings {
			binding := binding
			ui.Key(c, binding.String(), func() {
				ui.Row(c).Align(ui.AlignStart, ui.AlignCenter).Body(func() {
					s.keycaps(c, semantic, binding, false)
				})
			})
		}
	})
	s.returnFocus(btnRef, tkey)
}

// keysHeight is how tall a row's keys stand, and the capture line that
// records in their place.
func keysHeight(scale float32) float32 {
	return theme.DefaultControls.Scaled(scale).InlineHeight + theme.Space04.DIPs(scale)
}

// keycaps draws one binding as a run of keys.
func (s *State) keycaps(c *ui.Ctx, semantic theme.Theme, chord keymap.Chord, compact bool) {
	components.Keycaps(c,
		components.KeycapStyle(semantic, s.Theme.UIFontSize, compact),
		keymap.Keycaps(chord, keymap.PlatformCurrent),
		keymap.Spell(chord, keymap.PlatformCurrent))
}

func (s *State) tag(c *ui.Ctx, semantic theme.Theme, text string) {
	scale := s.Theme.UIFontSize
	tag := ui.Row(c)
	components.BadgeFrame(tag, scale).
		Bg(semantic.Surface.Inset).Body(func() {
		components.CenteredLabel(c, text, theme.TextXSmall, semantic.Text.Muted)
	})
}

// policyBadge names the policy declaring an editing command, and finds
// its card.
func (s *State) policyBadge(c *ui.Ctx, semantic theme.Theme, shortcut appsettings.Shortcut) {
	title := ""
	for _, card := range s.Data.Policies {
		if card.ID == shortcut.Policy {
			title = card.Title
		}
	}
	if title == "" {
		return
	}
	scale := s.Theme.UIFontSize
	animate := s.motion(c)
	activate := func() {
		if s.Find != nil {
			s.Find(title)
		}
	}
	badge := ui.Row(c).
		Access(ui.Access{
			Role:    input.RoleButton,
			Label:   locales.OpenPolicy(title),
			States:  input.AccessFocusable,
			Actions: input.ActionPress,
			OnAction: func(kind input.AccessActionKind, _ input.AccessActionEvent) bool {
				if kind == input.AccessPress {
					activate()
					return true
				}
				return false
			},
		}).
		Focusable().Cursor(input.CursorPointer).
		Bg(semantic.Surface.Inset).
		Interactive(ui.Interactive{
			Hover:  ui.Visual{}.Bg(components.Blend(semantic.Surface.Inset, semantic.Accent.Hint, 1)),
			Spring: components.HoverInSpring(animate),
		}).
		OnClick(func(*ui.InputEvent) { activate() }).
		OnKeyDown(func(ev *ui.InputEvent) {
			if ev.Key == input.KeyEnter || ev.Key == input.KeySpace {
				activate()
				ev.StopPropagation()
			}
		})
	components.BadgeFrame(badge, scale).Body(func() {
		components.CenteredLabel(c, title, theme.TextXSmall, semantic.Text.Muted)
	})
}

// recordShortcut assigns chord to command, unless another action holds it
// or the system keeps it: then the recording stays open and its line says
// so, for the person to replace, try another chord or give up.
func settingsFLIPKey(key string) uint64 {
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

func (s *State) recordShortcut(command keymap.CommandID, chord keymap.Chord) {
	if s.Reserved != nil {
		if label, reserved := s.Reserved(chord); reserved {
			s.keyConflict = &keyConflict{
				Command: command, Target: chord, Reserved: true,
				Owner: appsettings.Shortcut{Label: label},
			}
			return
		}
	}
	owner, taken := s.Data.Owner(chord)
	if taken && owner.Command != command {
		s.keyConflict = &keyConflict{Command: command, Target: chord, Owner: owner}
		return
	}
	s.stopRecording()
	if !taken {
		s.apply(appsettings.Remap(command, chord))
	}
}
