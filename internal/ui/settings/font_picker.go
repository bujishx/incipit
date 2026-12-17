package settings

import (
	"cmp"
	"slices"
	"strings"

	"github.com/caelyreth/incipit/internal/app/fonts"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch/kit/focus"
	"github.com/ekesti/etch/kit/overlay"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

type fontPickerState struct {
	open         bool
	wasOpen      bool
	query        string
	active       int
	revealActive bool
	scroll       *ui.ScrollState
}

type fontPickerItem struct {
	key        string
	family     string // "" means system default matching Style
	label      string
	note       string
	badge      string
	selected   bool
	registered bool
}

// typefacePreview draws a compact live specimen using the active prose font
// stack so font and style choices give immediate visual feedback.
func (s *State) typefacePreview(c *ui.Ctx, semantic theme.Theme) {
	scale := s.Theme.UIFontSize
	k := scale / theme.DefaultUIFontSize
	inset := theme.Space16.DIPs(scale)
	family := s.previewFamily()
	ui.Col(c).W(ui.Pct(1)).MinW(ui.Px(0)).Body(func() {
		ui.Row(c).W(ui.Pct(1)).MinW(ui.Px(0)).PadXY(inset, theme.Space12.DIPs(scale)).
			Body(func() {
				ui.Col(c).W(ui.Pct(1)).MinW(ui.Px(0)).PadXY(theme.Space16.DIPs(scale), theme.Space12.DIPs(scale)).
					Gap(theme.Space06.DIPs(scale)).
					Radius(theme.DefaultControls.Scaled(scale).Radius).
					Border(ui.Border{Width: components.Rim, Color: semantic.Border.Variant}).
					Bg(semantic.Surface.Inset).Body(func() {
					ui.Row(c).W(ui.Pct(1)).Align(ui.AlignStart, ui.AlignBaseline).Gap(theme.Space12.DIPs(scale)).Body(func() {
						ui.Text(c, "Ag", ui.TextStyle{Family: family, Size: 22 * k, Weight: 600}).
							Fg(semantic.Text.Heading).MaxLines(1).Shrink(0)
						ui.Text(c, locales.TypefaceSample(), ui.TextStyle{Family: family, Size: 14 * k}).
							Fg(semantic.Text.Default).MinW(ui.Px(0)).W(ui.Flex(1))
					})
					ui.Row(c).W(ui.Pct(1)).Align(ui.AlignStart, ui.AlignBaseline).Gap(theme.Space12.DIPs(scale)).Body(func() {
						ui.Text(c, locales.TypefaceSample(), ui.TextStyle{Family: family, Size: 13 * k, Italic: true}).
							Fg(semantic.Text.Muted).MinW(ui.Px(0)).W(ui.Flex(1))
					})
				})
			})
		ui.Row(c).W(ui.Pct(1)).PadStart(inset).Body(func() {
			components.HorizontalDivider(c, semantic, components.VariantDivider)
		})
	})
}

func (s *State) previewFamily() string {
	values := s.Data.AppearanceValues
	base := theme.ProseFontFamily
	if values.Typeface == fonts.Sans {
		base = theme.ProseSansFamily
	}
	if s.Theme.ProseFamily != "" {
		return s.Theme.ProseFamily
	}
	primary := values.ProseFont
	if f, ok := fonts.LookupFamily(primary); ok {
		kept := false
		for _, row := range s.Fonts {
			if row.Face.ID == f.ID && row.Kept {
				kept = true
				break
			}
		}
		if !kept {
			primary = ""
		}
	}
	return fonts.ResolveFamily(base, primary)
}

// fontPickerRow renders the prose font picker SettingRow and its searchable
// font selector popover.
func (s *State) fontPickerRow(c *ui.Ctx, semantic theme.Theme) {
	values := s.Data.AppearanceValues
	current := values.ProseFont
	buttonLabel := current
	if buttonLabel == "" {
		buttonLabel = locales.SystemDefault()
	}
	var reset func()
	if current != "" {
		reset = func() { s.chooseCustomFont("") }
	}
	scale := s.Theme.UIFontSize
	animate := s.motion(c)
	openSt := ui.Use(c, func() *ui.State[bool] {
		return ui.NewState(false)
	})
	revSt := ui.Use(c, func() *ui.State[uint64] {
		return ui.NewState[uint64](0)
	})
	if openSt.Peek() != s.fontPicker.open {
		openSt.Set(s.fontPicker.open)
	}
	type fontPickerSnap struct {
		open     bool
		query    string
		active   int
		scale    float32
		semantic theme.Theme
		animate  bool
		items    []fontPickerItem
	}
	prevSnap := ui.Use(c, func() *fontPickerSnap { return &fontPickerSnap{} })
	if s.fontPicker.open {
		items := s.fontPickerItems()
		if !prevSnap.open ||
			prevSnap.query != s.fontPicker.query ||
			prevSnap.active != s.fontPicker.active ||
			prevSnap.scale != scale ||
			prevSnap.semantic != semantic ||
			prevSnap.animate != animate ||
			!slices.Equal(prevSnap.items, items) {
			revSt.Set(revSt.Peek() + 1)
			prevSnap.items = items
		}
	} else {
		prevSnap.items = nil
	}
	prevSnap.open = s.fontPicker.open
	prevSnap.query = s.fontPicker.query
	prevSnap.active = s.fontPicker.active
	prevSnap.scale = scale
	prevSnap.semantic = semantic
	prevSnap.animate = animate
	wasOpen := ui.Use(c, func() *bool { return new(bool) })

	components.SettingRow{
		Label:       locales.ProseFont(),
		Description: locales.ProseFontDescription(),
		Reset:       reset,
		ResetIcon:   components.IconUndo.SVG(),
		Control: func() {
			overlay.Popover(c, openSt,
				func(c *ui.Ctx, trigH ui.Handle, opened bool) {
					if opened && !*wasOpen {
						s.fontPicker.query = ""
						s.fontPicker.active = 0
					}
					s.fontPicker.wasOpen = *wasOpen
					s.fontPicker.open = opened
					*wasOpen = opened
					choicePopoverTrigger(c, trigH, semantic, buttonLabel, opened, animate)
				},
				func(c *ui.Ctx, p overlay.PopoverContent) {
					_ = revSt.Get(c)
					items := s.fontPickerItems()
					s.fontPickerPanel(c, semantic, p, items, revSt)
				},
				overlay.PopoverOpts{
					Anchor: ui.AnchorOpts{
						Side:   ui.AnchorBottom,
						Align:  ui.AnchorStart,
						Offset: theme.Space04.DIPs(scale),
						Margin: 8,
					},
					ZOrder:     220,
					HasPopup:   input.PopupDialog,
					Label:      locales.ProseFont(),
					Transition: components.PopoverTransition(scale, animate),
					OnDismiss: func(_ focus.DismissReason) {
						s.fontPicker.open = false
						*wasOpen = false
					},
				},
			)
		},
	}.View(c, semantic)
}

func (s *State) chooseCustomFont(family string) {
	s.apply(appsettings.NewAppearanceChange(appsettings.AppearanceChange{
		Kind: appsettings.SetProseFont,
		Font: family,
	}))
}

func (s *State) fontPickerItems() []fontPickerItem {
	values := s.Data.AppearanceValues
	selected := values.ProseFont
	fallback := theme.ProseFontFamily
	if values.Typeface == fonts.Sans {
		fallback = theme.ProseSansFamily
	}
	query := fold(s.fontPicker.query)
	matches := func(str string) bool {
		return query == "" || containsFold(str, query)
	}

	var items []fontPickerItem
	sysLabel := locales.SystemDefault()
	if matches(sysLabel + " " + fallback) {
		items = append(items, fontPickerItem{
			key:      "default",
			family:   "",
			label:    sysLabel,
			note:     locales.SystemDefaultNote(fallback),
			selected: selected == "",
		})
	}

	// Collect kept managed families so we can tag them and surface any not
	// already in SystemFonts (for headless/test runs).
	keptManaged := map[string]bool{}
	for _, row := range s.Fonts {
		if row.Kept {
			keptManaged[strings.ToLower(row.Face.Family)] = true
		}
	}

	families := slices.Clone(s.SystemFonts)
	if len(families) == 0 {
		for _, row := range s.Fonts {
			if row.Kept {
				families = append(families, FontFamily{Name: row.Face.Family, Registered: true})
			}
		}
		slices.SortFunc(families, func(a, b FontFamily) int {
			return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.Name, b.Name))
		})
	}

	seen := map[string]bool{}
	for _, f := range families {
		name := strings.TrimSpace(f.Name)
		if name == "" || strings.HasPrefix(name, ".") {
			continue
		}
		low := strings.ToLower(name)
		if seen[low] {
			continue
		}
		seen[low] = true
		if !matches(name) {
			continue
		}
		badge := ""
		if f.Registered || keptManaged[low] {
			badge = locales.FontBadgeDownloaded()
		} else if f.Monospaced {
			badge = locales.FontBadgeMono()
		}
		items = append(items, fontPickerItem{
			key:        "font-" + name,
			family:     name,
			label:      name,
			badge:      badge,
			selected:   selected != "" && strings.EqualFold(selected, name),
			registered: f.Registered || keptManaged[low],
		})
	}
	return items
}

func (s *State) fontPickerPanel(
	c *ui.Ctx,
	semantic theme.Theme,
	pop overlay.PopoverContent,
	items []fontPickerItem,
	revSt *ui.State[uint64],
) {
	scale := s.Theme.UIFontSize
	k := scale / theme.DefaultUIFontSize
	pad := theme.Space08.DIPs(scale)
	controls := theme.DefaultControls.Scaled(scale)
	animate := s.motion(c)

	if s.fontPicker.scroll == nil {
		s.fontPicker.scroll = ui.NewScrollState()
	}
	if len(items) == 0 {
		s.fontPicker.active = 0
	} else {
		s.fontPicker.active = max(0, min(len(items)-1, s.fontPicker.active))
	}
	pickActive := func() {
		if len(items) == 0 {
			return
		}
		picked := items[max(0, min(len(items)-1, s.fontPicker.active))]
		s.chooseCustomFont(picked.family)
		s.fontPicker.open = false
		pop.Close()
		s.Bump()
	}

	handleKey := func(ev *ui.InputEvent) {
		switch ev.Key {
		case input.KeyDown:
			if ev.Mods != 0 {
				return
			}
			if len(items) > 0 {
				s.fontPicker.active = (s.fontPicker.active + 1) % len(items)
				s.fontPicker.revealActive = true
				revSt.Touch()
			}
			ev.StopPropagation()
			s.Bump()
		case input.KeyUp:
			if ev.Mods != 0 {
				return
			}
			if len(items) > 0 {
				s.fontPicker.active = (s.fontPicker.active - 1 + len(items)) % len(items)
				s.fontPicker.revealActive = true
				revSt.Touch()
			}
			ev.StopPropagation()
			s.Bump()
		case input.KeyEnter:
			if ev.Mods != 0 {
				return
			}
			pickActive()
			ev.StopPropagation()
		}
	}

	panel := components.ElevatedSurface(pop.Handle, semantic, scale, components.PopoverElevation).
		W(ui.Px(310 * k)).MaxW(ui.Pct(1)).PadAll(pad).
		BindOpacity(pop.State.Progress).
		Access(ui.Access{Role: input.RoleDialog, Label: locales.ProseFont()}).
		OnKeyDown(handleKey)

	panel.Body(func() {
		ui.Col(c).W(ui.Pct(1)).MinW(ui.Px(0)).Gap(theme.Space08.DIPs(scale)).Body(func() {
			components.TextField{
				Key:         "font-picker-search",
				Label:       locales.SearchFonts(),
				Placeholder: locales.SearchFonts(),
				Value:       &s.fontPicker.query,
				Icon:        components.IconSearch.SVG(),
				ClearIcon:   components.IconClose.SVG(),
				Animate:     animate,
				AutoFocus:   !s.fontPicker.wasOpen,
				OnKeyDown:   handleKey,
				Submit:      pickActive,
				Changed: func() {
					s.fontPicker.active = 0
					revSt.Touch()
					s.Bump()
				},
			}.View(c, semantic)

			if len(items) == 0 {
				ui.Row(c).W(ui.Pct(1)).PadXY(theme.Space08.DIPs(scale), theme.Space12.DIPs(scale)).
					Justify(ui.AlignCenter).Body(func() {
					components.Label(c, locales.NoMatchingFonts(), theme.TextSmall, semantic.Text.Muted)
				})
				return
			}

			autoScrollArea(c, s.fontPicker.scroll, semantic, 260*k, func(c *ui.Ctx) {
				ui.Col(c).W(ui.Pct(1)).Gap(theme.Space02.DIPs(scale)).Body(func() {
					for i, item := range items {
						s.fontPickerOption(c, semantic, pop, item, i == s.fontPicker.active, controls, k, animate)
					}
				})
			})
		})
	})
}

func (s *State) fontPickerOption(
	c *ui.Ctx,
	semantic theme.Theme,
	pop overlay.PopoverContent,
	item fontPickerItem,
	highlighted bool,
	controls theme.ControlMetrics,
	k float32,
	animate bool,
) {
	scale := s.Theme.UIFontSize
	activate := func() {
		s.chooseCustomFont(item.family)
		s.fontPicker.open = false
		pop.Close()
		s.Bump()
	}
	states := input.AccessFocusable
	if item.selected {
		states |= input.AccessSelected
	}
	ui.Key(c, item.key, func() {
		rowRef := ui.UseRef(c)
		row := ui.Row(c).
			Ref(rowRef).
			Focusable().PreserveFocus().Cursor(input.CursorPointer).
			Access(ui.Access{
				Role:    input.RoleListItem,
				Label:   item.label,
				States:  states,
				Actions: input.ActionPress,
				OnAction: func(kind input.AccessActionKind, _ input.AccessActionEvent) bool {
					if kind == input.AccessPress {
						activate()
						return true
					}
					return false
				},
			}).
			W(ui.Pct(1)).MinW(ui.Px(0)).MinH(ui.Px(controls.Height)).
			PadXY(theme.Space08.DIPs(scale), theme.Space04.DIPs(scale)).
			Gap(theme.Space08.DIPs(scale)).Align(ui.AlignStart, ui.AlignCenter).
			Radius(controls.Radius).
			OnClick(func(*ui.InputEvent) { activate() })

		switch {
		case item.selected:
			row = row.Bg(semantic.Element.Selected)
		case highlighted:
			row = row.Bg(semantic.GhostElement.Hover)
		default:
			row = row.Interactive(ui.Style{}.Bg(semantic.GhostElement.Hover), components.HoverInSpring(animate))
		}
		if highlighted && s.fontPicker.revealActive {
			s.fontPicker.revealActive = false
			rowRef.ScrollIntoView(ui.ScrollIntoOpts{Margin: ui.PadAll(4)})
		}

		row.Body(func() {
			mark := ui.Box(c).Size(ui.Px(14*k), ui.Px(14*k)).Shrink(0).Align(ui.AlignCenter, ui.AlignCenter)
			if item.selected {
				mark.Body(func() {
					components.Icon(c, components.IconCheck.SVG(), 14*k, semantic.Accent.Foreground)
				})
			}
			ui.Col(c).W(ui.Flex(1)).MinW(ui.Px(0)).Gap(1).Body(func() {
				components.Label(c, item.label, theme.TextSmall, semantic.Text.Default).MaxLines(1).Truncate(ui.TruncateEnd)
				if item.note != "" {
					components.Label(c, item.note, theme.TextXSmall, semantic.Text.Muted).MaxLines(1).Truncate(ui.TruncateEnd)
				}
			})
			if item.badge != "" {
				components.BadgeFrame(ui.Box(c).Bg(semantic.Tag.Background), scale).
					Align(ui.AlignCenter, ui.AlignCenter).Body(func() {
					components.CenteredLabel(c, item.badge, theme.TextXSmall, semantic.Tag.Foreground)
				})
			}
		})
	})
}
