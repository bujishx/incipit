package shell

import (
	"strings"
	"unicode/utf8"

	"github.com/caelyreth/incipit/internal/text/query"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/gfx/text"
	"github.com/ekesti/etch/kit/edit"
	"github.com/ekesti/etch/kit/focus"
	"github.com/ekesti/etch/kit/overlay"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

type queryInput struct {
	completion    query.Completion
	completionRev uint64
	query         string
	caret         int
	suggestion    int
	first         int
	pointer       components.PtF
	pointed       bool
	dismissed     string
	selectAll     bool
	edit          *queryEdit
}

type queryEdit struct {
	from, to int
	text     string
}

type queryField struct {
	Key, Label, Placeholder string
	Value                   *string
	In                      *queryInput
	Scope                   query.Scope
	Fixed, FixedLabel       string
	Focus                   bool
	Animate                 bool
	Keys                    func(ev *ui.InputEvent, text string) bool
}

type suggestionsSnapshot struct {
	open          bool
	completionRev uint64
	suggestion    int
	first         int
	prefix        string
	scope         query.Scope
	width         float32
	scale         float32
	animate       bool
	semantic      theme.Theme
}

type queryFieldSlot struct {
	buf      *edit.TextBuffer
	val      *ui.State[string]
	openSt   *ui.State[bool]
	revSt    *ui.State[int]
	width    float32
	lastSnap suggestionsSnapshot
	hasSnap  bool
}

func (f queryField) View(s *State, c *ui.Ctx, semantic theme.Theme) *ui.Ref {
	scale := s.Settings.UIFontSize
	metrics := theme.DefaultControls.Scaled(scale)
	txtStyle := theme.RowTitle
	in := f.In
	var slot *queryFieldSlot
	var inputRef *ui.Ref
	ui.Key(c, f.Key+"-slot", func() {
		slot = ui.Use(c, func() *queryFieldSlot {
			initV := ""
			if f.Value != nil {
				initV = *f.Value
			}
			return &queryFieldSlot{
				buf:    edit.NewTextBuffer(initV),
				val:    ui.NewState(initV),
				openSt: ui.NewState(false),
				revSt:  ui.NewState(0),
			}
		})
		_ = slot.val.Get(c)
		inputRef = ui.UseRef(c)
	})
	curVal := ""
	if f.Value != nil {
		curVal = *f.Value
	}
	if editCmd := in.edit; editCmd != nil {
		in.edit = nil
		slot.buf.SetSelectionRunes(editCmd.from, editCmd.to)
		slot.buf.ReplaceText(nil, editCmd.text)
		curVal = slot.buf.Text()
		if f.Value != nil {
			*f.Value = curVal
		}
		slot.val.Set(curVal)
	} else if slot.val.Peek() != curVal {
		slot.buf.SelectAll()
		slot.buf.ReplaceText(nil, curVal)
		slot.val.Set(curVal)
	}
	if in.selectAll {
		in.selectAll = false
		slot.buf.SelectAll()
	}

	textSize := txtStyle.Size(scale)
	lineH := txtStyle.LineHeight(scale)
	style := text.Style{
		Family:     theme.UIFontFamily,
		Size:       textSize,
		LineHeight: lineH / max(textSize, 1),
	}

	s.suggestions(c, semantic, in, slot, curVal, f.Value, f.Animate,
		func(c *ui.Ctx, field ui.Handle, _ bool) {
			field.W(ui.Pct(1)).H(ui.Px(metrics.Height)).MinW(ui.Px(0)).
				Radius(metrics.Radius).
				Bg(semantic.Surface.Inset).Cursor(input.CursorText).
				OnLayout(func(b, _ geom.RectF) {
					w := float32(b.W)
					if w != slot.width {
						slot.width = w
						if slot.openSt.Peek() {
							slot.revSt.Touch()
						}
					}
				})

			field.Body(func() {
				ui.Row(c).Fill().
					Pad(ui.Edge{Left: theme.Space08.DIPs(scale), Right: theme.Space04.DIPs(scale)}).
					Align(ui.AlignStart, ui.AlignCenter).Gap(theme.Space06.DIPs(scale)).
					Body(func() {
						components.Icon(c, components.IconSearch.SVG(), 16*scale/theme.DefaultUIFontSize, semantic.Icon.Muted)
						if f.Fixed != "" {
							ui.Key(c, "fixed", func() {
								ui.Row(c).Shrink(0).
									Align(ui.AlignStart, ui.AlignCenter).PadXY(theme.Space04.DIPs(scale), 0).
									Radius(metrics.InnerRadius).Bg(semantic.Accent.Muted).
									Access(ui.Access{Role: input.RoleGroup, Label: f.FixedLabel}).
									Body(func() {
										components.CenteredLabel(c, f.Fixed, theme.RowMeta, semantic.Accent.Foreground)
									})
							})
						}
						edit.TextInput(c, slot.val, edit.TextInputOpts{
							Buffer:            slot.buf,
							Placeholder:       f.Placeholder,
							Label:             f.Label,
							Style:             style,
							RenderContextMenu: components.RenderEditContextMenu(semantic),
							OnChange: func(v string) {
								if f.Value != nil {
									*f.Value = v
								}
								s.markDirty()
							},
							OnKeyDown: func(ev *ui.InputEvent) {
								if s.queryKey(in, slot.buf, ev) || (f.Keys != nil && f.Keys(ev, slot.buf.Text())) {
									if editCmd := in.edit; editCmd != nil {
										in.edit = nil
										slot.buf.SetSelectionRunes(editCmd.from, editCmd.to)
										slot.buf.ReplaceText(nil, editCmd.text)
										if f.Value != nil {
											*f.Value = slot.buf.Text()
										}
										slot.val.Set(slot.buf.Text())
									}
									slot.revSt.Touch()
									s.markDirty()
									ev.StopPropagation()
								}
							},
							Render: func(c *ui.Ctx, st edit.TextInputRenderState) {
								ui.Box(c).W(ui.Pct(1)).MinW(ui.Px(0)).H(ui.Px(lineH)).Align(ui.AlignStart, ui.AlignCenter).Clip(ui.ClipRect).Body(func() {
									for i, sr := range st.SelectionRects {
										ui.Key(c, i, func() {
											ui.Box(c).Float().Pos(float32(sr.X), float32(sr.Y)).Size(ui.Px(float32(sr.W)), ui.Px(float32(sr.H))).
												Bg(semantic.Accent.Muted).PassThrough()
										})
									}
									if st.Empty {
										ui.Text(c, st.Placeholder, style).Fg(semantic.Text.Muted).NoWrap().
											OnLayout(func(bounds, _ geom.RectF) {
												if st.OnTextLayout != nil {
													st.OnTextLayout(bounds)
												}
											})
									} else {
										spans := queryRichSpans(f.prefix(), st.Text, semantic)
										ui.RichText(c, spans...).TextStyle(ui.TextStyle{
											Family:     theme.UIFontFamily,
											Size:       textSize,
											LineHeight: lineH / max(textSize, 1),
										}).NoWrap().TranslateX(-st.ScrollX).OnLayout(func(bounds, _ geom.RectF) {
											if st.OnTextLayout != nil {
												st.OnTextLayout(bounds)
											}
										})
									}
									if st.HasMarked {
										ui.Key(c, "marked", func() {
											for i, mr := range st.MarkedRects {
												ui.Key(c, i, func() {
													ui.Box(c).Float().
														Pos(float32(mr.X), float32(mr.Y+max(mr.H-1.5, 0))).
														Size(ui.Px(float32(mr.W)), ui.Px(1.5)).
														Bg(semantic.Accent.Foreground.ScaleAlpha(0.85)).PassThrough()
												})
											}
										})
									}
									if st.Focused && st.CaretRect.H > 0 {
										ui.Box(c).Float().
											Pos(float32(st.CaretRect.X), float32(st.CaretRect.Y)).
											Size(ui.Px(max(1.5, float32(st.CaretRect.W))), ui.Px(float32(st.CaretRect.H))).
											Bg(semantic.Accent.Foreground).PassThrough()
									}
								})
							},
						}).Ref(inputRef).W(ui.Flex(1)).MinW(ui.Px(0)).H(ui.Pct(1)).Align(ui.AlignStart, ui.AlignCenter).Clip(ui.ClipRect)
						if f.Focus {
							inputRef.Focus(ui.FocusOpts{PreventScroll: true})
						}
						if curVal != "" {
							components.IconButton{
								Key: "clear", Label: locales.Clear(), Icon: components.IconClose.SVG(),
								Style: components.SubtleButton, Size: components.CompactButton,
								IconColor: semantic.Icon.Muted, Animate: f.Animate,
								Action: func() {
									slot.buf.SelectAll()
									slot.buf.ReplaceText(nil, "")
									if f.Value != nil {
										*f.Value = ""
									}
									slot.val.Set("")
									inputRef.Focus(ui.FocusOpts{PreventScroll: true})
									s.markDirty()
								},
							}.View(c, semantic)
						}
					})
			})
			borderCol := semantic.Border.Variant
			if inputRef.IsFocused() {
				borderCol = semantic.Border.Focused
			}
			field.Border(ui.Border{Width: 1, Color: borderCol})
		},
		inputRef, &curVal, f.prefix(), f.Scope,
	)
	return inputRef
}

func (f queryField) prefix() string {
	if f.Fixed == "" {
		return ""
	}
	return f.Fixed + " "
}

func (s *State) complete(in *queryInput, prefix, text string, caret int, scope query.Scope) {
	if in.query == text && in.caret == caret {
		return
	}
	var names func(string) []string
	if s.Library != nil {
		names = s.Library.SearchNames
	}
	in.query, in.caret, in.suggestion, in.first = text, caret, 0, 0
	in.completion = query.Complete(prefix+text, len(prefix)+caret, scope, names)
	in.completion.Span.From = max(in.completion.Span.From-len(prefix), 0)
	in.completion.Span.To = max(in.completion.Span.To-len(prefix), 0)
	in.completionRev++
}

func (in *queryInput) completing(text string) bool {
	return in.query == text && len(in.completion.Items) > 0 && in.dismissed != text
}

const suggestionsShown = 8

func (s *State) suggestions(c *ui.Ctx, semantic theme.Theme, in *queryInput, slot *queryFieldSlot, curVal string, value *string, animate bool, renderTrigger func(c *ui.Ctx, h ui.Handle, open bool), inputRef *ui.Ref, curValPtr *string, prefix string, scope query.Scope) {
	scale := s.Settings.UIFontSize
	metrics := theme.DefaultControls.Scaled(scale)
	pad := theme.Space04.DIPs(scale)
	row := metrics.Height
	overlay.Popover(c, slot.openSt,
		func(c *ui.Ctx, h ui.Handle, open bool) {
			renderTrigger(c, h, open)
			caret := slot.buf.RuneSelection()[1]
			s.complete(in, prefix, *curValPtr, byteOffset(*curValPtr, caret), scope)
			nextOpen := inputRef.IsFocused() && len(in.completion.Items) > 0 && in.dismissed != *curValPtr
			if slot.openSt.Peek() != nextOpen {
				slot.openSt.Set(nextOpen)
			}
			if all := in.completion.Items; len(all) > 0 {
				in.suggestion = min(in.suggestion, len(all)-1)
				in.first = min(max(in.first, in.suggestion-suggestionsShown+1), in.suggestion, max(len(all)-suggestionsShown, 0))
			}
			snap := suggestionsSnapshot{
				open:          nextOpen,
				completionRev: in.completionRev,
				suggestion:    in.suggestion,
				first:         in.first,
				prefix:        prefix,
				scope:         scope,
				width:         slot.width,
				scale:         scale,
				animate:       animate,
				semantic:      semantic,
			}
			if nextOpen && (!slot.hasSnap || slot.lastSnap != snap) {
				slot.lastSnap = snap
				slot.hasSnap = true
				slot.revSt.Touch()
			} else if !nextOpen && slot.hasSnap {
				slot.lastSnap = snap
				slot.hasSnap = false
			}
		},
		func(c *ui.Ctx, p overlay.PopoverContent) {
			_ = slot.revSt.Get(c)
			panel := p.Handle
			all := in.completion.Items
			if len(all) == 0 {
				return
			}
			in.suggestion = min(in.suggestion, len(all)-1)
			chosen := all[in.suggestion]
			in.first = min(max(in.first, in.suggestion-suggestionsShown+1), in.suggestion, max(len(all)-suggestionsShown, 0))
			items := all[in.first:min(in.first+suggestionsShown, len(all))]
			width := slot.width
			if width <= 0 {
				width = 240
			}
			components.OutlinedSurface(panel, semantic, scale).
				W(ui.Px(width)).PadAll(pad).BindOpacity(p.State.Progress).
				Access(ui.Access{Role: input.RoleList, Label: locales.Suggestions()}).
				Input(ui.Input{
					OnPointerMove: func(ev *ui.InputEvent) {
						pt := components.PtF{X: ev.LocalX, Y: ev.LocalY}
						if in.pointed && pt != in.pointer {
							if i := int((ev.LocalY - 1 - pad) / row); i >= 0 && i < len(items) {
								if next := in.first + i; in.suggestion != next {
									in.suggestion = next
									slot.revSt.Touch()
								}
							}
						}
						in.pointer, in.pointed = pt, true
					},
					OnPointerHover: func(entered bool, _ *ui.InputEvent) {
						if !entered {
							in.pointed = false
						}
					},
				})
			panel.Body(func() {
				hlInset := components.Rim + pad
				hl := ui.Box(c).Float().
					InsetLeft(hlInset).InsetRight(hlInset).
					Pos(hlInset, hlInset+float32(in.suggestion-in.first)*row).H(ui.Px(row)).
					Radius(metrics.PanelRadius - pad).Bg(semantic.GhostElement.Hover).ZOrder(-1).
					PassThrough()
				if animate {
					hl.LayoutTransition(ui.LayoutTransitionOpts{Key: shellFLIPKey("qf-hl-" + prefix), Position: true, Spring: components.Settle(components.MotionNormal)})
				}
				for _, item := range items {
					item := item
					ui.Key(c, item.Label, func() {
						btn := ui.Row(c).H(ui.Px(row)).W(ui.Pct(1)).Shrink(0).
							PadXY(theme.Space06.DIPs(scale), 0).Align(ui.AlignStart, ui.AlignCenter).Gap(theme.Space08.DIPs(scale)).
							Cursor(input.CursorPointer).
							Access(ui.Access{Role: input.RoleListItem, Label: item.Label, Actions: input.ActionPress}).
							OnClick(func(*ui.InputEvent) {
								if !in.completing(*curValPtr) || slot.buf.Text() != *curValPtr {
									return
								}
								ed := in.replacement(*curValPtr, item)
								slot.buf.SetSelectionRunes(ed.from, ed.to)
								slot.buf.ReplaceText(nil, ed.text)
								if value != nil {
									*value = slot.buf.Text()
								}
								slot.val.Set(slot.buf.Text())
								slot.revSt.Touch()
								inputRef.Focus(ui.FocusOpts{PreventScroll: true})
								s.markDirty()
							})
						btn.Body(func() {
							if item.Of == "tag" {
								components.TagChip(c, "#"+strings.TrimPrefix(item.Label, "#"), theme.RowNote,
									theme.Space04.DIPs(scale), width, semantic.Tag.Background, semantic.Tag.Foreground)
								ui.Box(c).W(ui.Flex(1))
								if item.Hint != "" {
									components.CenteredLabel(c, item.Hint, theme.RowMeta, semantic.Text.Muted).Shrink(0)
								}
								return
							}
							components.BaselineRow(c).W(ui.Flex(1)).MinW(ui.Px(0)).Gap(theme.Space08.DIPs(scale)).Body(func() {
								color := semantic.Text.Default
								if item.Of == "" {
									color = semantic.Accent.Foreground
									components.Label(c, item.Label, theme.RowTitle, color).MaxLines(1).Shrink(0)
								} else {
									components.Label(c, item.Label, theme.RowTitle, color).MaxLines(1).MinW(ui.Px(0))
								}
								ui.Box(c).W(ui.Flex(1))
								if item.Hint != "" {
									components.Label(c, item.Hint, theme.RowMeta, semantic.Text.Muted).MaxLines(1).Shrink(0)
								}
							})
						})
					})
				}
				if chosen.Help != "" {
					ui.Box(c).W(ui.Pct(1)).PadXY(0, pad).Body(func() {
						components.HorizontalDivider(c, semantic, components.VariantDivider)
					})
					components.Label(c, chosen.Help, theme.RowNote, semantic.Text.Muted).
						W(ui.Pct(1)).PadXY(theme.Space06.DIPs(scale), theme.Space02.DIPs(scale)).
						MaxLines(3)
				}
			})
		},
		overlay.PopoverOpts{
			Anchor: ui.AnchorOpts{
				Side:   ui.AnchorBottom,
				Align:  ui.AnchorStart,
				Offset: pad,
			},
			ZOrder:     200,
			Transition: popTransitionSpec(animate),
			Modal:      false,
			OnDismiss: func(focus.DismissReason) {
				in.dismissed = *curValPtr
				slot.openSt.Set(false)
			},
		},
	)
}

func (in *queryInput) replacement(text string, item query.Suggestion) *queryEdit {
	span := in.completion.Span
	from := max(0, min(span.From, len(text)))
	to := max(from, min(span.To, len(text)))
	ed := &queryEdit{
		from: utf8.RuneCountInString(text[:from]),
		to:   utf8.RuneCountInString(text[:to]),
		text: item.Text,
	}
	if item.Done {
		ed.text += " "
		if strings.HasPrefix(text[to:], " ") {
			ed.to++
		}
	}
	return ed
}

func (s *State) queryKey(in *queryInput, buf *edit.TextBuffer, ev *ui.InputEvent) bool {
	if ev == nil || buf == nil {
		return false
	}
	txt := buf.Text()
	if !in.completing(txt) {
		return false
	}
	items := len(in.completion.Items)
	mods := ev.Mods & shortcutModMask
	switch ev.Key {
	case input.KeyDown, input.KeyUp:
		if mods != 0 {
			return false
		}
		step := 1
		if ev.Key == input.KeyUp {
			step = -1
		}
		in.suggestion = (in.suggestion + step + items) % items
		return true
	case input.KeyTab, input.KeyEnter:
		if mods != 0 {
			return false
		}
		in.edit = in.replacement(txt, in.completion.Items[in.suggestion])
		return true
	case input.KeyEscape:
		in.dismissed = txt
		return true
	}
	return false
}

func queryColors(text string, semantic theme.Theme) []queryColor {
	q := query.Parse(text)
	var out []queryColor
	add := func(sp query.Span, color ui.Color) { out = append(out, queryColor{sp, color}) }
	query.Walk(q.Root, func(n query.Node) {
		switch n := n.(type) {
		case *query.Filter:
			name := query.Span{From: n.From, To: n.To}
			if n.HasValue && !n.Hash {
				name.To = n.ValueSpan.From
				add(n.ValueSpan, semantic.Text.Heading)
			}
			add(name, semantic.Accent.Foreground)
		case *query.Not:
			add(query.Span{From: n.From, To: n.From + 1}, semantic.Text.Muted)
		}
	})
	for _, issue := range q.Issues {
		switch issue.Kind {
		case query.Unknown, query.Invalid:
			add(issue.Span, semantic.Status.Danger.Foreground)
		case query.Inert:
			add(issue.Span, semantic.Text.Muted)
		}
	}
	return out
}

type queryColor struct {
	span  query.Span
	color ui.Color
}

func queryRichSpans(prefix, written string, semantic theme.Theme) []ui.TextSpan {
	if written == "" {
		return nil
	}
	colors := make([]ui.Color, len(written))
	for i := range colors {
		colors[i] = semantic.Text.Default
	}
	for _, qc := range queryColors(prefix+written, semantic) {
		from, to := max(qc.span.From-len(prefix), 0), min(qc.span.To-len(prefix), len(written))
		for i := from; i < to; i++ {
			colors[i] = qc.color
		}
	}
	var spans []ui.TextSpan
	for from := 0; from < len(written); {
		to := from + 1
		for to < len(written) && colors[to] == colors[from] {
			to++
		}
		spans = append(spans, ui.TextSpan{Text: written[from:to], Color: colors[from]})
		from = to
	}
	return spans
}

func (s *State) queryText(c *ui.Ctx, semantic theme.Theme, txt string, size theme.TextSize) ui.Handle {
	scale := s.Settings.UIFontSize
	colors := make([]ui.Color, len(txt))
	for i := range colors {
		colors[i] = semantic.Text.Default
	}
	for _, qc := range queryColors(txt, semantic) {
		for i := qc.span.From; i < qc.span.To && i < len(txt); i++ {
			colors[i] = qc.color
		}
	}
	var spans []ui.TextSpan
	for from := 0; from < len(txt); {
		to := from + 1
		for to < len(txt) && colors[to] == colors[from] {
			to++
		}
		spans = append(spans, ui.TextSpan{
			Text:  txt[from:to],
			Color: colors[from],
		})
		from = to
	}
	sz := size.Size(scale)
	lh := size.LineHeight(scale)
	return ui.RichText(c, spans...).TextStyle(ui.TextStyle{
		Family:     theme.UIFontFamily,
		Size:       sz,
		LineHeight: lh / max(sz, 1),
	})
}

func byteOffset(text string, runes int) int {
	for i := range text {
		if runes == 0 {
			return i
		}
		runes--
	}
	return len(text)
}
