package settings

import (
	"strings"

	"github.com/caelyreth/incipit/internal/app/keymap"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/gfx/text"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

// Every key the settings show is live and records in place, wherever it is:
// a key named in a sentence ("Press ⇥ to leave a pair") and a key at the end
// of a shortcut row are the same control. Pressing one opens the recorder
// under the row or sentence that holds it, and a taken key is resolved there,
// so recording behaves the same on the Editor and Keymap pages.

// keyText is how a command's key reads in text: its first binding.
func (s *State) keyText(command keymap.CommandID) string {
	shortcut, ok := s.Data.Shortcut(command)
	if !ok || len(shortcut.Bindings) == 0 {
		return locales.NoKey()
	}
	return keymap.Spell(shortcut.Bindings[0], keymap.PlatformCurrent)
}

// spell writes text's key references as their keys, for search and for
// assistive technology.
func (s *State) spell(text string) string {
	return appsettings.Spell(text, s.keyText)
}

// spellWords also writes each key the way the keymap search reads it.
func (s *State) spellWords(text string) string {
	return appsettings.Spell(text, func(command keymap.CommandID) string {
		shortcut, ok := s.Data.Shortcut(command)
		words := s.keyText(command)
		if ok && len(shortcut.Bindings) > 0 {
			words += " " + keymap.Words(shortcut.Bindings[0], keymap.PlatformCurrent)
		}
		return words
	})
}

// phrase draws settings text whose key references are live keys. host names
// the row or sentence that holds them, where their recorder opens.
//
// Each key is an inline control laid out along the wrapping line, drawn as
// keycaps, one per key, as the Keymap draws them.
func (s *State) phrase(
	c *ui.Ctx,
	semantic theme.Theme,
	host string,
	raw string,
	size theme.TextSize,
	color ui.Color,
) ui.Node {
	if !strings.ContainsRune(raw, '{') {
		return components.Label(c, raw, size, color)
	}
	scale := s.Theme.UIFontSize
	geometry := chipGeometryFor(scale)
	row := ui.Wrap(c).Align(ui.AlignStart, ui.AlignCenter).
		Access(ui.Access{Role: input.RoleText, Label: s.spell(raw)})
	row.Body(func() {
		for _, fragment := range appsettings.Phrase(raw) {
			if fragment.Command == "" {
				emitPhraseText(c, fragment.Text, size, color)
				continue
			}
			s.keyChip(c, semantic, host, fragment.Command, size.Size(scale), geometry)
		}
	})
	return row
}

func isCJKBreakableRune(r rune) bool {
	return (r >= 0x2E80 && r <= 0x9FFF) ||
		(r >= 0xF900 && r <= 0xFAFF) ||
		(r >= 0xFE30 && r <= 0xFE4F) ||
		(r >= 0xFF00 && r <= 0xFFEF) ||
		(r >= 0x20000 && r <= 0x2FA1F)
}

func isCJKTrailingPunct(r rune) bool {
	switch r {
	case '，', '。', '、', '；', '：', '！', '？', '）', '》', '」', '』', '】', '〕', '〉', '”', '’', '…', '—':
		return true
	}
	return false
}

// emitPhraseText breaks literal text runs into wrappable word/CJK segments
// (keeping trailing spaces or CJK closing punctuation attached) so both Latin
// and CJK sentences wrap cleanly alongside inline keycaps.
func emitPhraseText(c *ui.Ctx, s string, size theme.TextSize, color ui.Color) {
	runes := []rune(s)
	i := 0
	for i < len(runes) {
		j := i
		if isCJKBreakableRune(runes[j]) {
			j++
			for j < len(runes) && (isCJKTrailingPunct(runes[j]) || runes[j] == ' ') {
			j++
		}
		} else {
			for j < len(runes) && runes[j] != ' ' && !isCJKBreakableRune(runes[j]) {
			j++
		}
			for j < len(runes) && runes[j] == ' ' {
				j++
			}
		}
		if j > i {
			components.Label(c, string(runes[i:j]), size, color).Shrink(0)
		}
		i = j
	}
}

// chipGeometry sizes keycaps in a sentence: the Keymap's caps, a margin of
// target around them, and the line that holds them.
type chipGeometry struct {
	cap, gap, margin, line, radius, glyph float32
}

func chipGeometryFor(scale float32) chipGeometry {
	unit := scale / theme.DefaultUIFontSize
	return chipGeometry{
		cap:    22 * unit,
		gap:    2 * unit,
		margin: 3 * unit,
		line:   30 * unit,
		radius: 5 * unit,
		glyph:  theme.TextXSmall.Size(scale),
	}
}

// keyCap is one cap of a key: its shaped layout, its width, and its place
// and width within the key.
type keyCap struct {
	label  string
	layout *text.Layout
	ink    float32
	x, w   float32
}

// layoutCaps sets labels as caps, left to right: a square cap for one glyph,
// a wider one for a word.
func layoutCaps(c *ui.Ctx, labels []string, style text.Style, geometry chipGeometry) ([]keyCap, float32) {
	sys := text.Shared()
	if c != nil && c.TextSystem() != nil {
		sys = c.TextSystem()
	}
	caps := make([]keyCap, 0, len(labels))
	x := float32(0)
	for index, label := range labels {
		lay := sys.Layout(text.Params{
			Text:   label,
			Style:  style,
			NoWrap: true,
		})
		ink := float32(0)
		if lay != nil {
			ink = lay.Width
		}
		w := max(geometry.cap, ink+0.6*geometry.cap)
		if index > 0 {
			x += geometry.gap
		}
		caps = append(caps, keyCap{label: label, layout: lay, ink: ink, x: x, w: w})
		x += w
	}
	return caps, x
}

// keyChip is a key inside a sentence. Its target is the whole object, the
// caps and a margin around them. When the key changes, the caps reshape to
// the new key, each easing to its new width and place while the sentence
// makes room, and the old glyphs are gone before the new ones arrive, so
// two keys never show at once. The faces warm on hover and take the accent
// while recording.
func (s *State) keyChip(
	c *ui.Ctx,
	semantic theme.Theme,
	host string,
	command keymap.CommandID,
	fontSize float32,
	geometry chipGeometry,
) {
	shortcut, known := s.Data.Shortcut(command)
	editable := known
	animate := s.motion(c)
	labels, unbound := []string{locales.NoKey()}, true
	if known && len(shortcut.Bindings) > 0 {
		labels, unbound = keymap.Keycaps(shortcut.Bindings[0], keymap.PlatformCurrent), false
	}
	key := strings.Join(labels, "\x00")
	tkey := triggerKey(host, command)
	recordingNow := s.keyEditing == command && s.keyHost == host

	chipRef := ui.Use[ui.Ref](c)
	var ring float32
	ui.Key(c, struct{ host, cmd string }{host, string(command)}, func() {
		ui.Scope(c, func(c *ui.Ctx) {
			chipH := ui.Box(c).Ref(chipRef)
			st := ui.Use[chipState](c)
			style := text.Style{
				Family:     theme.UIFontFamily,
				Size:       geometry.glyph,
				LineHeight: 1.25,
				Features:   "tnum",
			}

			if st.key != key {
				caps, width := layoutCaps(c, labels, style, geometry)
				if st.key != "" && animate {
					st.leaving, st.leavingW = st.at(st.lastSwap)
					st.swapGen++
				} else if st.key != "" {
					st.leaving = nil
				}
				st.key, st.shown, st.shownW = key, caps, width
			}
			swap := float32(1)
			if animate && st.swapGen > 0 {
				swap = components.SpringChannelFrom(c, chipSwapKey{tkey: tkey, gen: st.swapGen}, 0, 1, components.MotionPanel, true).Observe(c)
			}
			st.lastSwap = swap
			if swap >= 1 {
				st.leaving = nil
			}
			ease := components.Smoothstep(swap)
			width := st.shownW
			if st.leaving != nil {
				width = st.leavingW + (st.shownW-st.leavingW)*ease
			}

			recording := float32(0)
			if recordingNow {
				recording = 1
			}
			if animate {
				recording = components.SpringChannel(c, "chip-rec-"+tkey, recording, components.MotionQuick, animate).Observe(c)
			}
			hoverTarget := float32(0)
			if editable && st.hovered {
				hoverTarget = 1
			}
			hover := components.SpringChannel(c, "chip-hov-"+tkey, hoverTarget, components.MotionQuick, animate).Observe(c)
			ring = s.keyRingChannel(c, chipRef, tkey, recordingNow, animate).Observe(c)

		height := geometry.cap + 2*geometry.margin
		_ = fontSize
		activate := func() {
			if editable {
				s.startRecording(command, host)
				s.Bump()
			}
		}

		var states input.AccessStates
		if editable {
			states = input.AccessFocusable
			chipH = chipH.
				Focusable().
				Cursor(input.CursorPointer).
				OnHover(func(entered bool) {
					st.hovered = entered
					s.Bump()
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
		}
		chipH = chipH.
			Size(ui.Px(width+2*geometry.margin), ui.Px(height)).
			Shrink(0).
			Access(ui.Access{
				Role:    input.RoleButton,
				Label:   shortcutLabel(shortcut, command),
				States:  states,
				Actions: input.ActionPress,
				OnAction: func(kind input.AccessActionKind, _ input.AccessActionEvent) bool {
					if kind == input.AccessPress && editable {
						activate()
						return true
					}
					return false
				},
			})
		s.returnFocus(chipRef, tkey)

		ink := semantic.Text.Default
		if unbound {
			ink = semantic.Text.Muted
		}
		ink = mixColor(ink, semantic.Accent.Foreground, recording)
		face := mixColor(components.Blend(semantic.Surface.Inset, semantic.GhostElement.Hover, hover),
			semantic.Accent.Muted, recording)
		edge := mixColor(semantic.Border.Variant, semantic.Border.Focused, ring)
		shown, leaving := st.shown, st.leaving
		out, in := swapGlyphs(swap)
		lift := components.UIOpticalLift(c, geometry.glyph)

		chipH.Draw(func(p *ui.Canvas, r geom.RectF) {
			x0 := float32(r.X) + geometry.margin
			top := float32(r.Y) + (float32(r.H)-geometry.cap)/2
			for index := range max(len(shown), len(leaving)) {
				now, was := capAt(shown, index), capAt(leaving, index)
				hasNow, hasWas := index < len(shown), index < len(leaving)
				x, w := now.x, now.w
				if leaving != nil {
					x, w = morph(leaving, shown, index, ease)
				}
				if w < 0.5 {
					continue
				}
				capRect := geom.RectF{X: float64(x0 + x), Y: float64(top), W: float64(w), H: float64(geometry.cap)}
				// A cap coming or going is only as solid as it is wide.
				solid := min(1, 2*w/geometry.cap)
				p.FillRoundedRect(capRect, [4]float32{geometry.radius, geometry.radius, geometry.radius, geometry.radius}, face.ScaleAlpha(solid))
				if unbound && leaving == nil {
					components.DashedOutline(p, capRect, geometry.radius, 1, edge)
				} else {
					p.Border(capRect, [4]float32{geometry.radius, geometry.radius, geometry.radius, geometry.radius}, 1, edge.ScaleAlpha(solid))
				}
				drawCapGlyph := func(capItem keyCap, alpha float32) {
					if capItem.layout == nil || alpha <= 0 {
						return
					}
					gx := float32(capRect.X) + (float32(capRect.W)-capItem.ink)/2
					gy := float32(capRect.Y) + (float32(capRect.H)-capItem.layout.Height)/2 - lift
					p.DrawText(gx, gy, capItem.layout, ink.ScaleAlpha(alpha))
				}
				p.PushRoundedClip(capRect, [4]float32{geometry.radius, geometry.radius, geometry.radius, geometry.radius})
				if leaving == nil {
					drawCapGlyph(now, 1)
				} else {
					if hasWas && out > 0 {
						drawCapGlyph(was, out)
					}
					if hasNow && in > 0 {
						drawCapGlyph(now, in)
					}
				}
				p.PopClip()
			}
		})
		})
	})
}

// morph is where cap index stands at ease between two keys. A cap one key
// lacks grows out of, or shrinks into, the other key's end, which is where
// the key's box ends too, so a cap never stands outside it.
func morph(from, to []keyCap, index int, ease float32) (x, w float32) {
	was, now := capAt(from, index), capAt(to, index)
	if index >= len(from) {
		was = keyCap{x: capsEnd(from)}
	}
	if index >= len(to) {
		now = keyCap{x: capsEnd(to)}
	}
	return was.x + (now.x-was.x)*ease, was.w + (now.w-was.w)*ease
}

func capsEnd(caps []keyCap) float32 {
	if len(caps) == 0 {
		return 0
	}
	last := caps[len(caps)-1]
	return last.x + last.w
}

// swapGlyphs is how much of the old and new glyphs show at swap: the old
// are out by a third of the way and the new come in only after, so two keys
// never show in one cap.
func swapGlyphs(swap float32) (out, in float32) {
	return 1 - components.Smoothstep(swap*3), components.Smoothstep((swap - 0.35) / 0.65)
}

func capAt(caps []keyCap, index int) keyCap {
	if index < len(caps) {
		return caps[index]
	}
	return keyCap{}
}

// chipState is the key a chip shows and, while it changes, the caps it is
// leaving, as they showed when the change began.
type chipSwapKey struct {
	tkey string
	gen  uint64
}

type chipState struct {
	key              string
	hovered          bool
	shown, leaving   []keyCap
	shownW, leavingW float32
	swapGen          uint64
	lastSwap         float32
}

// at is what shows at swap: the caps settled, or, mid-change, the caps of
// whichever key is in view at the places they have eased to.
func (st *chipState) at(swap float32) ([]keyCap, float32) {
	if st.leaving == nil || swap >= 1 {
		return st.shown, st.shownW
	}
	ease := components.Smoothstep(swap)
	source := st.shown
	if swap < 0.35 {
		source = st.leaving
	}
	caps := make([]keyCap, len(source))
	for index := range source {
		caps[index] = source[index]
		caps[index].x, caps[index].w = morph(st.leaving, st.shown, index, ease)
	}
	return caps, st.leavingW + (st.shownW-st.leavingW)*ease
}
