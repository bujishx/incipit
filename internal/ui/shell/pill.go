package shell

import (
	"math"
	"strconv"
	"strings"

	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/gfx/text"
	"ekesti.dev/etch/kit/edit"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
)

// The pill is where the field's query is written, and the query's
// conditions stand around it as ribbons.
const horizonSide = 140

// horizonView is what stands on the horizon at r: the pill, the ribbons
// around it as rl lays them out, Incipit's name before it, and the
// field's live statistics after it, in the room the pill leaves them once
// it is restW wide, as it is going to be.
func (s *State) horizonView(c *ui.Ctx, semantic theme.Theme, r stageRect, pillWCh ui.Channel, restW float32, rl ribbonLayout, w, k float32, animate bool) {
	gap := 12 * k
	actingCh := components.SpringChannel(c, "horizon-acting", boolFloat(s.field.acting), components.MotionQuick, animate)
	s.field.actingCh = actingCh
	s.field.actingShown = actingCh.Value()
	// Pressed, Incipit's name goes home, as the field lane's Home does.
	mark := ui.Row(c).Absolute().InsetTop(0).InsetRight(w/2+gap).H(ui.Px(r.H)).
		TranslateY(r.Y).
		Align(ui.AlignStart, ui.AlignCenter).PreserveFocus().Cursor(input.CursorPointer).
		Access(ui.Access{
			Role:    input.RoleButton,
			Label:   "Incipit",
			Actions: input.ActionPress,
		}).
		OnClick(func(*ui.InputEvent) { s.goHome() })
	mark.Bind().TranslateX(pillWCh.Mul(c, -0.5))
	components.Hint(c, semantic, mark, locales.Home(), s.binding(VerbHome), components.HintAbove)
	mark.Body(func() {
		components.Wordmark(c, "name", semantic, 22*k)
	})
	acts := s.fieldActions()
	s.noticeView(c, semantic, r, pillWCh, restW, w, gap, k, animate)
	s.horizonStats(c, semantic, r, pillWCh, (w-restW)/2-2*gap, w, gap, animate)
	// Carry the pill's vertical offset on an unclipped parent so each
	// ribbon's Scale transition never scales the horizon translation.
	ui.Box(c).Absolute().Pos(0, 0).TranslateY(r.Y).Body(func() {
		s.drawRibbons(c, semantic, rl.places, k, animate)
	})
	s.pillView(c, semantic, r, pillWCh, w, acts, k, animate)
	ui.Key(c, "actions-view", func() {
		ui.Scope(c, func(c *ui.Ctx) {
			ar := r
			if s.field.acting || (s.actionsStand() && len(acts) > 0) {
				pw := max(0, min(w, pillWCh.Observe(c)))
				ar.W = pw
				ar.X = w/2 - pw/2
			}
			s.actionsView(c, semantic, acts, ar, w, gap, k, animate)
		})
	})
}

type fieldStatsState struct {
	count, words components.RollingNumber
	lastWords    int
}

func (s *State) horizonStats(c *ui.Ctx, semantic theme.Theme, r stageRect, pillWCh ui.Channel, room, w, gap float32, animate bool) {
	if s.Library == nil || room <= 0 {
		return
	}
	st := s.field.found.stats
	size := theme.TextXSmall.Size(s.Settings.UIFontSize)
	lineH := theme.TextXSmall.LineHeight(s.Settings.UIFontSize)
	ink := semantic.Text.Muted
	spaceGapW, _ := measureText(c, 0, "0 0", text.Style{Family: theme.UIFontFamily, Size: size})
	pairW, _ := measureText(c, 0, "00", text.Style{Family: theme.UIFontFamily, Size: size})
	spaceW := max(size*0.25, spaceGapW-pairW)
	sepW, _ := measureText(c, 0, "·", text.Style{Family: theme.UIFontFamily, Size: size})

	var unit string
	switch st.mode {
	case statCommands:
		unit = locales.UnitCommands(st.count)
	case statSettings:
		unit = locales.UnitSections(st.count)
	default:
		unit = locales.UnitSheets(st.count)
		s.field.stats.lastWords = st.words
	}
	wordCount := s.field.stats.lastWords
	wordUnit := locales.UnitWords(wordCount)
	measure := func(txt, features string) float32 {
		tw, _ := measureText(c, 0, txt, text.Style{Family: theme.UIFontFamily, Size: size, Features: features})
		return tw
	}
	needed := measure(components.Thousands(st.count), "tnum") + spaceW + measure(unit, "") +
		4*spaceW + sepW + measure(components.Thousands(wordCount), "tnum") + spaceW + measure(wordUnit, "")
	if s.queryWritten() {
		needed += 4*spaceW + sepW + measure(locales.ClearWord(), "")
	}
	lift := components.UIOpticalLift(c, s.Settings.UIFontSize)
	wrap := ui.Box(c).Absolute().
		InsetLeft(w/2 + gap).H(ui.Px(r.H)).
		TranslateY(r.Y)
	if !s.queryWritten() {
		wrap.PassThrough()
	}
	standingCh := components.SpringChannel(c, "horizon-standing", boolFloat(s.actionsStand()), components.MotionQuick, animate)
	away := s.field.acting || s.actionsStand() || s.field.notice != nil || len(s.field.picked) > 0
	wrap.Bind().TranslateX(pillWCh.Mul(c, 0.5)).Opacity(ui.Lerp(c, 1, 0, s.field.actingCh)).Body(func() {
		mid := ui.Box(c).H(ui.Px(r.H))
		if !s.queryWritten() {
			mid.PassThrough()
		}
		mid.Bind().Opacity(ui.Lerp(c, 1, 0, standingCh)).Body(func() {
			row := ui.Row(c).H(ui.Px(r.H)).
				Pad(ui.Edge{Bottom: 2 * lift}).
				Align(ui.AlignStart, ui.AlignCenter)
			if !s.queryWritten() {
				row.PassThrough()
			}
			row.Bind().Opacity(ui.Lerp(c, 1, 0, s.field.toldCh)).Body(func() {
				s.field.stats.count.View(c, "stat-count", st.count, size, lineH, ink, animate)
				ui.Box(c).W(ui.Px(spaceW)).Shrink(0)
				components.AnimatedText(c, "stat-unit", unit, size, lineH, ink, animate)

				targetShown := float32(0)
				if st.mode == statLibrary && needed <= room {
					targetShown = 1
				}
				ui.Key(c, "stats-words-scope", func() {
					ui.Scope(c, func(c *ui.Ctx) {
						shownCh := components.SpringChannel(c, "shown", targetShown, components.MotionPanel, animate)
						shown := max(0, min(1, shownCh.Observe(c)))
						sec := ui.Row(c).H(ui.Px(lineH)).Shrink(0).Align(ui.AlignStart, ui.AlignCenter).Clip(ui.ClipRect)
						sec.Bind().Opacity(shownCh.Clamp(c, 0, 1))
						var wordsW, wordUnitW float32
						if shown > 0.001 {
							sec.Body(func() {
								ui.Text(c, "·", text.Style{
									Family:     theme.UIFontFamily,
									Size:       size,
									LineHeight: lineH / max(size, 1),
								}).Fg(ink).NoWrap().Shrink(0).PadXY(2*spaceW, 0)
								wordsW = s.field.stats.words.View(c, "stat-words", wordCount, size, lineH, ink, animate)
								ui.Box(c).W(ui.Px(spaceW)).Shrink(0)
								wordUnitW = components.AnimatedText(c, "stat-word-unit", wordUnit, size, lineH, ink, animate)
							})
							if shown < 0.999 {
								naturalW := 4*spaceW + sepW + wordsW + spaceW + wordUnitW
								sec.W(ui.Px(naturalW * shown))
							}
						} else {
							sec.W(ui.Px(0))
						}
					})
				})
				s.statsClear(c, semantic, size, lineH, ink, spaceW, sepW, away, animate)
			})
		})
	})
}

const (
	pillGap    = 8
	pillBorder = 1
)

type pillInputSlot struct {
	buf      *edit.TextBuffer
	val      ui.State[string]
	inputRef ui.Ref
}

func (s *State) pillView(c *ui.Ctx, semantic theme.Theme, r stageRect, pillWCh ui.Channel, w float32, acts []fieldAction, k float32, animate bool) {
	ui.Key(c, "pill-view", func() {
		ui.Scope(c, func(c *ui.Ctx) {
			pillW := max(0, min(w, pillWCh.Observe(c)))
			r.W = pillW
			r.X = w/2 - pillW/2
			slot := ui.Use[pillInputSlot](c, func(p *pillInputSlot) {
				p.buf = edit.NewTextBuffer(s.field.words)
				p.val.Set(s.field.words)
			})
			if e := s.field.edit; e != nil {
				s.field.edit = nil
				slot.buf.SelectAll()
				slot.buf.ReplaceText(nil, *e)
				slot.buf.SetSelectionRunes(math.MaxInt, math.MaxInt)
				slot.val.Set(*e)
				s.field.words = *e
			} else if slot.val.Peek() != s.field.words {
				slot.buf.SelectAll()
				slot.buf.ReplaceText(nil, s.field.words)
				slot.val.Set(s.field.words)
			}

			rightPad := r.H * 0.35
			if s.actionsAtEnd(acts) {
				rightPad = 0
			}
			pill := ui.Row(c).Absolute().Pos(r.X, 0).Size(ui.Px(r.W), ui.Px(r.H)).
				TranslateY(r.Y).
				Radius(r.H/2).Bg(semantic.Surface.Page).
				Pad(ui.Edge{Left: r.H * 0.4, Right: rightPad}).Gap(pillGap*k).Align(ui.AlignStart, ui.AlignCenter).
				Cursor(input.CursorText).
				Access(ui.Access{Role: input.RoleSearch, Label: locales.Search()})

			var inputRef *ui.Ref
			textSize := theme.TextDefault.Size(s.Settings.UIFontSize)
			lineH := theme.TextDefault.LineHeight(s.Settings.UIFontSize)
			pillStyle := text.Style{
				Family:     theme.UIFontFamily,
				Size:       textSize,
				LineHeight: lineH / max(textSize, 1),
			}
			textColor := semantic.Text.Heading
			placeholderColor := semantic.Text.Muted

			pill.Body(func() {
				ui.Key(c, "pill-input", func() {
					inputRef = &slot.inputRef
					edit.TextInput(c, &slot.val, edit.TextInputOpts{
						Buffer:            slot.buf,
						Placeholder:       s.pillPlaceholder(),
						Label:             locales.Search(),
						Style:             pillStyle,
						TextColor:         textColor,
						PlaceholderColor:  placeholderColor,
						RenderContextMenu: components.RenderEditContextMenu(semantic),
						OnFocus: func(bool) {
							s.markDirty()
						},
						OnBlur: func() {
							s.markDirty()
						},
						OnChange: func(v string) {
							s.field.words = v
							if strings.HasSuffix(s.field.words, " ") && strings.TrimSpace(s.field.words) != "" {
								if s.takeConditions(s.field.words) {
									s.setWords(s.field.words)
								}
							}
							s.markDirty()
						},
						OnTextInput: func(ev *ui.InputEvent) {
							if ev.Text == " " && s.interceptSpaceKey() {
								ev.PreventDefault()
								s.markDirty()
							}
						},
						OnKeyDown: func(ev *ui.InputEvent) {
							if s.pillKey(ev, slot.buf.Text()) {
								ev.StopPropagation()
								s.markDirty()
							}
						},
						Render: func(c *ui.Ctx, st edit.TextInputRenderState) {
							ui.Box(c).W(ui.Pct(1)).MinW(ui.Px(0)).H(ui.Px(lineH)).Align(ui.AlignStart, ui.AlignCenter).Clip(ui.ClipRect).Body(func() {
								for i, sr := range st.SelectionRects {
									ui.Key(c, i, func() {
										ui.Box(c).Absolute().Pos(float32(sr.X), float32(sr.Y)).Size(ui.Px(float32(sr.W)), ui.Px(float32(sr.H))).
											Bg(semantic.Accent.Muted).PassThrough()
									})
								}
								if st.Empty {
									ui.Key(c, "empty", func() {
										ui.Text(c, st.Placeholder, pillStyle).Fg(placeholderColor).NoWrap().
											OnLayout(func(bounds, _ geom.RectF) {
												if st.OnTextLayout != nil {
													st.OnTextLayout(bounds)
												}
											})
									})
								} else {
									ui.Key(c, "text", func() {
										ui.Text(c, st.DisplayText, pillStyle).Fg(textColor).NoWrap().
											TranslateX(-st.ScrollX).
											OnLayout(func(bounds, _ geom.RectF) {
												if st.OnTextLayout != nil {
													st.OnTextLayout(bounds)
												}
											})
									})
								}
								if st.HasMarked {
									ui.Key(c, "marked", func() {
										for i, mr := range st.MarkedRects {
											ui.Key(c, i, func() {
												ui.Box(c).Absolute().
													Pos(float32(mr.X), float32(mr.Y+max(mr.H-1.5, 0))).
													Size(ui.Px(float32(mr.W)), ui.Px(1.5)).
													Bg(semantic.Accent.Foreground.ScaleAlpha(0.85)).PassThrough()
											})
										}
									})
								}
								if st.CaretVisible && st.CaretRect.H > 0 {
									ui.Key(c, "caret", func() {
										ui.Box(c).Absolute().
											Pos(float32(st.CaretRect.X), float32(st.CaretRect.Y)).
											Size(ui.Px(max(1.5, float32(st.CaretRect.W))), ui.Px(float32(st.CaretRect.H))).
											Bg(semantic.Accent.Foreground).PassThrough().
											Bind().Opacity(st.CaretOpacity)
									})
								}
							})
						},
					}).Ref(inputRef).W(ui.Flex(1)).MinW(ui.Px(0)).H(ui.Pct(1)).Align(ui.AlignStart, ui.AlignCenter).Clip(ui.ClipRect)
					if s.field.focus && !s.OnDesk() && !s.field.hidden {
						s.field.focus = false
						inputRef.Focus(ui.FocusOpts{PreventScroll: true})
					}
				})
				if s.actionsAtEnd(acts) {
					ui.Key(c, "actions-end", func() {
						s.actionsButton(c, semantic, acts, r.H, k, animate)
					})
				}
			})

			caret := slot.buf.RuneSelection()[1]
			needFrame := s.offer(byteOffset(s.field.words, caret))
			focused := c.Env().Focused && inputRef.IsFocused(c)
			if pressing := focused && !s.OnDesk() && !s.field.hidden && s.pressesKeys(); pressing != s.field.pressing && s.AppSettings != nil {
				s.field.pressing = pressing
				s.AppSettings.Pressing(pressing)
			}
			open := focused
			if open != s.field.open {
				s.field.open = open
				if !open {
					s.settleQuery()
				}
				needFrame = true
			}
			if needFrame {
				s.markDirty()
				c.RequestFrame()
			}
			pill.Input(ui.Input{
				OnPointerDown: func(*ui.InputEvent) {
					if !s.field.home {
						s.homeward()
					}
				},
				OnClick: func(*ui.InputEvent) {
					if !focused {
						s.field.focus = true
					}
				},
			})
			activeCh := springHandle(c, pill, "focus", boolFloat(focused), components.MotionQuick, animate)
			pill.Border(ui.Border{Width: pillBorder, Color: ui.Mix(c, semantic.Border.Variant, semantic.Border.Focused, activeCh)})
		})
	})
}

func (s *State) pressesKeys() bool {
	k := s.completing()
	return k != nil && k == s.field.opened && k.Name == "key" && s.InSettings() && s.AppSettings != nil
}

func pressedChord(ev *ui.InputEvent) bool {
	if ev == nil {
		return false
	}
	if (ev.Mods &^ input.ModShift) != 0 {
		return true
	}
	switch ev.Key {
	case input.KeyF1, input.KeyF2, input.KeyF3, input.KeyF4, input.KeyF5, input.KeyF6,
		input.KeyF7, input.KeyF8, input.KeyF9, input.KeyF10, input.KeyF11, input.KeyF12:
		return true
	}
	return false
}

func (s *State) pillPlaceholder() string {
	switch {
	case s.pressesKeys():
		return locales.PressKeys()
	case s.field.opened != nil:
		return s.field.opened.Prompt()
	case s.InSettings():
		return locales.SearchSettings()
	case s.commanding():
		return locales.SearchCommands()
	case s.inTrash():
		return locales.SearchTrash()
	}
	if g, ok := s.scopeGroup(); ok {
		return locales.SearchGroup(g.Title())
	}
	return locales.SearchAllSheets()
}

const ribbonH, ribbonGap = 28, 6

func (s *State) pillKey(ev *ui.InputEvent, words string) bool {
	if ev == nil {
		return false
	}
	if s.pressesKeys() && pressedChord(ev) {
		if name, ok := s.AppSettings.KeyName(ev.Mods, ev.Key); ok {
			s.toggleValue(s.field.opened, name)
		}
		return true
	}
	mods := ev.Mods & shortcutModMask
	plain := mods == 0
	if plain && s.actionKey(ev.Key) {
		return true
	}
	switch ev.Key {
	case input.KeyEscape:
		if len(s.field.picked) > 0 || s.field.acting || s.field.opened != nil || s.offered() {
			s.escapeField()
		} else {
			s.field.quiet = true
		}
		return true
	case input.KeyBackspace:
		switch {
		case words != "":
		case s.field.opened != nil:
			s.closeKey()
			return true
		case len(s.field.conditions) > 0:
			s.broaden(len(s.field.conditions) - 1)
			return true
		}
	case input.KeyTab, input.KeyEnter:
		if ev.Key == input.KeyTab && !plain {
			break
		}
		switch {
		case s.field.opened != nil:
			s.takeOpened()
			return true
		case s.offered():
			s.activate("suggest:"+strconv.Itoa(s.suggested()), false)
			return true
		}
		if ev.Key == input.KeyTab {
			break
		}
		aside := mods&(primaryMod()|input.ModAlt) != 0
		if s.field.holding {
			s.field.takeNext, s.field.entered, s.field.enteredAside = true, true, aside
			return true
		}
		s.enter(aside)
		return true
	case input.KeyDown, input.KeyUp:
		if plain && s.offered() {
			step := 1
			if ev.Key == input.KeyUp {
				step = -1
			}
			s.stepSuggestion(step)
			return true
		}
	}
	return s.fieldKey(ev)
}

func (s *State) enter(aside bool) {
	id := s.field.chosen
	if id == "" {
		for _, row := range s.field.ranked {
			if strings.HasPrefix(row, "sheet:") || strings.HasPrefix(row, "command:") {
				id = row
				break
			}
		}
	}
	s.activate(id, aside)
}
