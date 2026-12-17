package settings

import (
	"fmt"
	"slices"
	"strings"

	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/app/themes"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch/kit/focus"
	"github.com/ekesti/etch/kit/overlay"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

type themePickerState struct {
	open         bool
	wasOpen      bool
	dark         bool
	query        string
	active       int
	revealActive bool
	scroll       *ui.ScrollState
}

func (p themePickerState) isOpen(dark bool) bool {
	return p.open && p.dark == dark
}

func (s *State) themeEntries() []themes.Entry {
	if len(s.Themes) > 0 {
		return s.Themes
	}
	return themes.Builtins()
}

func themeDisplayName(entry themes.Entry) string {
	switch entry.Spec.ID {
	case themes.DefaultDarkID:
		return locales.ThemeStarfield()
	case themes.DefaultLightID:
		return locales.ThemeDaybreak()
	default:
		return entry.Spec.Name
	}
}

func (s *State) themeRows(c *ui.Ctx, semantic theme.Theme) {
	scale := s.Theme.UIFontSize
	animate := s.motion(c)
	components.SettingRow{
		Label:       locales.Theme(),
		Description: locales.ThemeDescription(),
		Control: func() {
			choices := []struct {
				key    string
				label  string
				choice appsettings.ThemeChoice
			}{
				{"dark", locales.ThemeDark(), appsettings.Starfield},
				{"light", locales.ThemeLight(), appsettings.Daybreak},
				{"system", locales.ThemeSystem(), appsettings.System},
			}
			options := make([]components.SegmentOption, 0, len(choices))
			for _, ch := range choices {
				ch := ch
				options = append(options, components.SegmentOption{
					Key:      "theme-" + ch.key,
					Label:    ch.label,
					Selected: s.Appearance == ch.choice,
					Action: func() {
						s.apply(appsettings.NewAppearanceChange(appsettings.AppearanceChange{
							Kind: appsettings.SetTheme, Theme: uint8(ch.choice),
						}))
					},
				})
			}
			components.Segmented{
				Key: "theme-choice", Label: locales.Theme(), Options: options,
				Animate: animate,
			}.View(c, semantic)
		},
	}.View(c, semantic)

	s.themePickerRow(c, semantic, true, locales.DarkColorScheme(), locales.DarkColorSchemeDescription())
	s.themePickerRow(c, semantic, false, locales.LightColorScheme(), locales.LightColorSchemeDescription())
	s.customThemesRow(c, semantic, scale, animate)
}

func (s *State) themePickerRow(c *ui.Ctx, semantic theme.Theme, dark bool, label, description string) {
	values := s.Data.AppearanceValues
	selectedID, defaultID, slotKey := values.ResolvedLightTheme(), themes.DefaultLightID, "light"
	if dark {
		selectedID, defaultID, slotKey = values.ResolvedDarkTheme(), themes.DefaultDarkID, "dark"
	}
	current := themes.Resolve(s.themeEntries(), selectedID, dark)

	var reset func()
	if selectedID != defaultID {
		reset = func() { s.chooseThemeScheme(dark, defaultID) }
	}
	scale := s.Theme.UIFontSize
	animate := s.motion(c)
	var (
		openSt  *ui.State[bool]
		revSt   *ui.State[uint64]
		wasOpen *bool
	)
	ui.Key(c, slotKey, func() {
		openSt = ui.Use(c, func() *ui.State[bool] {
			return ui.NewState(false)
		})
		revSt = ui.Use(c, func() *ui.State[uint64] {
			return ui.NewState[uint64](0)
		})
		wantOpen := s.themePicker.isOpen(dark)
		if openSt.Peek() != wantOpen {
			openSt.Set(wantOpen)
		}
		type themeSnapItem struct {
			id, label, author, badge   string
			selected                   bool
			builtin                    bool
			page, border, ink, accent  themes.Color
		}
		type themePickerSnap struct {
			open       bool
			dark       bool
			query      string
			active     int
			selectedID string
			scale      float32
			semantic   theme.Theme
			animate    bool
			items      []themeSnapItem
		}
		prevSnap := ui.Use(c, func() *themePickerSnap { return &themePickerSnap{} })
		if wantOpen {
			items := s.themePickerItems(dark, current.Spec.ID)
			snapItems := make([]themeSnapItem, len(items))
			for i, it := range items {
				p := it.entry.Palette
				snapItems[i] = themeSnapItem{
					id:       it.entry.Spec.ID,
					label:    it.label,
					author:   it.entry.Spec.Author,
					badge:    it.badge,
					selected: it.selected,
					builtin:  it.entry.Builtin,
					page:     p.Page,
					border:   p.BorderDefault,
					ink:      p.TextPrimary,
					accent:   p.Families[p.DefaultAccent].Foreground,
				}
			}
			if !prevSnap.open ||
				prevSnap.dark != dark ||
				prevSnap.query != s.themePicker.query ||
				prevSnap.active != s.themePicker.active ||
				prevSnap.selectedID != current.Spec.ID ||
				prevSnap.scale != scale ||
				prevSnap.semantic != semantic ||
				prevSnap.animate != animate ||
				!slices.Equal(prevSnap.items, snapItems) {
				revSt.Set(revSt.Peek() + 1)
				prevSnap.items = snapItems
			}
		} else {
			prevSnap.items = nil
		}
		prevSnap.open = wantOpen
		prevSnap.dark = dark
		prevSnap.query = s.themePicker.query
		prevSnap.active = s.themePicker.active
		prevSnap.selectedID = current.Spec.ID
		prevSnap.scale = scale
		prevSnap.semantic = semantic
		prevSnap.animate = animate
		wasOpen = ui.Use(c, func() *bool { return new(bool) })
	})

	components.SettingRow{
		Label:       label,
		Description: description,
		Reset:       reset,
		ResetIcon:   components.IconUndo.SVG(),
		Control: func() {
			ui.Key(c, slotKey, func() {
				overlay.Popover(c, openSt,
					func(c *ui.Ctx, trigH ui.Handle, opened bool) {
						if opened && !*wasOpen {
							s.themePicker = themePickerState{open: true, dark: dark}
						} else if !opened && *wasOpen && s.themePicker.dark == dark {
							s.themePicker.open = false
						}
						s.themePicker.wasOpen = *wasOpen
						*wasOpen = opened
						choicePopoverTrigger(c, trigH, semantic, themeDisplayName(current), opened, animate)
					},
					func(c *ui.Ctx, p overlay.PopoverContent) {
						_ = revSt.Get(c)
						items := s.themePickerItems(dark, current.Spec.ID)
						s.themePickerPanel(c, semantic, p, dark, items, label, revSt)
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
						Label:      themeDisplayName(current),
						Transition: components.PopoverTransition(scale, animate),
						OnDismiss: func(_ focus.DismissReason) {
							if s.themePicker.dark == dark {
								s.themePicker.open = false
							}
							*wasOpen = false
						},
					},
				)
			})
		},
	}.View(c, semantic)
}

func (s *State) customThemesRow(c *ui.Ctx, semantic theme.Theme, scale float32, animate bool) {
	inset := theme.Space16.DIPs(scale)
	controls := theme.DefaultControls.Scaled(scale)
	components.SettingRow{
		Label:       locales.CustomThemes(),
		Description: locales.CustomThemesDescription(),
		Footer: func() {
			ui.Col(c).W(ui.Pct(1)).MinW(ui.Px(0)).
				Pad(ui.PadTRBL(0, inset, theme.Space12.DIPs(scale), inset)).
				Gap(theme.Space08.DIPs(scale)).Body(func() {
				ui.Wrap(c).W(ui.Pct(1)).MinW(ui.Px(0)).
					Gap(theme.Space08.DIPs(scale)).Align(ui.AlignStart, ui.AlignCenter).Body(func() {
					components.Button{
						Key:      "theme-import",
						Label:    locales.ImportThemeEllipsis(),
						Style:    components.OutlinedButton,
						Size:     components.MediumButton,
						Disabled: s.ImportTheme == nil,
						Animate:  animate,
						Action:   s.ImportTheme,
					}.View(c, semantic)
					components.Button{
						Key:      "theme-open-folder",
						Label:    locales.OpenThemesFolder(),
						Style:    components.SubtleButton,
						Size:     components.MediumButton,
						Disabled: s.OpenThemesFolder == nil,
						Animate:  animate,
						Action:   s.OpenThemesFolder,
					}.View(c, semantic)
					components.Button{
						Key:      "theme-export",
						Label:    locales.ExportThemeEllipsis(),
						Style:    components.SubtleButton,
						Size:     components.MediumButton,
						Disabled: s.ExportTheme == nil,
						Animate:  animate,
						Action:   func() { s.ExportTheme(semantic.SchemeID) },
					}.View(c, semantic)
				})
				if len(s.ThemeIssues) > 0 {
					ui.Key(c, "theme-issues", func() {
						ui.Col(c).W(ui.Pct(1)).MinW(ui.Px(0)).
							PadXY(theme.Space12.DIPs(scale), theme.Space08.DIPs(scale)).
							Gap(theme.Space02.DIPs(scale)).
							Radius(controls.InnerRadius).
							Border(ui.Border{Width: components.Rim, Color: semantic.Status.Warning.Border}).
							Bg(semantic.Status.Warning.Background).Body(func() {
							components.Label(c, locales.ThemeLoadIssues(len(s.ThemeIssues)), theme.TextSmall, semantic.Status.Warning.Foreground).
								W(ui.Pct(1)).MinW(ui.Px(0))
							for _, issue := range s.ThemeIssues[:min(3, len(s.ThemeIssues))] {
								line := issue.Name
								if issue.Err != nil {
									line = fmt.Sprintf("%s: %v", issue.Name, issue.Err)
								}
								components.Label(c, line, theme.TextXSmall, semantic.Text.Muted).
									W(ui.Pct(1)).MinW(ui.Px(0)).MaxLines(2).Truncate(ui.TruncateEnd)
							}
						})
					})
				}
			})
		},
	}.View(c, semantic)
}

type themePickerItem struct {
	entry    themes.Entry
	label    string
	badge    string
	selected bool
}

func (s *State) themePickerItems(dark bool, selectedID string) []themePickerItem {
	query := fold(s.themePicker.query)
	entries := s.themeEntries()
	items := make([]themePickerItem, 0, len(entries))
	for _, entry := range entries {
		if entry.Palette.Dark != dark {
			continue
		}
		label := themeDisplayName(entry)
		haystack := label + " " + entry.Spec.Name + " " + entry.Spec.ID + " " + entry.Spec.Author
		if query != "" && !containsFold(haystack, query) {
			continue
		}
		badge := ""
		if !entry.Builtin {
			badge = locales.ThemeBadgeCustom()
		}
		items = append(items, themePickerItem{
			entry:    entry,
			label:    label,
			badge:    badge,
			selected: entry.Spec.ID == selectedID,
		})
	}
	return items
}

func (s *State) chooseThemeScheme(dark bool, id string) {
	kind := appsettings.SetLightTheme
	if dark {
		kind = appsettings.SetDarkTheme
	}
	s.apply(appsettings.NewAppearanceChange(appsettings.AppearanceChange{
		Kind:    kind,
		ThemeID: id,
	}))
}

func (s *State) pickActiveTheme(dark bool, items []themePickerItem) {
	if len(items) == 0 {
		return
	}
	idx := max(0, min(len(items)-1, s.themePicker.active))
	s.chooseThemeScheme(dark, items[idx].entry.Spec.ID)
	s.themePicker.open = false
}

func (s *State) themePickerPanel(
	c *ui.Ctx,
	semantic theme.Theme,
	pop overlay.PopoverContent,
	dark bool,
	items []themePickerItem,
	label string,
	revSt *ui.State[uint64],
) {
	scale := s.Theme.UIFontSize
	k := scale / theme.DefaultUIFontSize
	pad := theme.Space08.DIPs(scale)
	controls := theme.DefaultControls.Scaled(scale)
	animate := s.motion(c)

	if s.themePicker.scroll == nil {
		s.themePicker.scroll = ui.NewScrollState()
	}
	if len(items) == 0 {
		s.themePicker.active = 0
	} else {
		s.themePicker.active = max(0, min(len(items)-1, s.themePicker.active))
	}

	pickActive := func() {
		s.pickActiveTheme(dark, items)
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
				s.themePicker.active = (s.themePicker.active + 1) % len(items)
				s.themePicker.revealActive = true
				revSt.Touch()
			}
			ev.StopPropagation()
			s.Bump()
		case input.KeyUp:
			if ev.Mods != 0 {
				return
			}
			if len(items) > 0 {
				s.themePicker.active = (s.themePicker.active - 1 + len(items)) % len(items)
				s.themePicker.revealActive = true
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
		W(ui.Px(320 * k)).MaxW(ui.Pct(1)).PadAll(pad).
		BindOpacity(pop.State.Progress).
		Access(ui.Access{Role: input.RoleDialog, Label: label}).
		OnKeyDown(handleKey)

	panel.Body(func() {
		ui.Col(c).W(ui.Pct(1)).MinW(ui.Px(0)).Gap(theme.Space08.DIPs(scale)).Body(func() {
			components.TextField{
				Key:         "theme-picker-search",
				Label:       locales.SearchThemes(),
				Placeholder: locales.SearchThemes(),
				Value:       &s.themePicker.query,
				Icon:        components.IconSearch.SVG(),
				ClearIcon:   components.IconClose.SVG(),
				Animate:     animate,
				AutoFocus:   !s.themePicker.wasOpen,
				OnKeyDown:   handleKey,
				Submit:      pickActive,
				Changed: func() {
					s.themePicker.active = 0
					revSt.Touch()
					s.Bump()
				},
			}.View(c, semantic)

			if len(items) == 0 {
				ui.Row(c).W(ui.Pct(1)).PadXY(theme.Space08.DIPs(scale), theme.Space12.DIPs(scale)).
					Justify(ui.AlignCenter).Body(func() {
					components.Label(c, locales.NoMatchingThemes(), theme.TextSmall, semantic.Text.Muted)
				})
				return
			}

			autoScrollArea(c, s.themePicker.scroll, semantic, 280*k, func(c *ui.Ctx) {
				ui.Col(c).W(ui.Pct(1)).PadEnd(theme.Space12.DIPs(scale)).Gap(theme.Space02.DIPs(scale)).Body(func() {
					for i, item := range items {
						s.themePickerOption(c, semantic, pop, dark, item, i == s.themePicker.active, controls, k, animate)
					}
				})
			})
		})
	})
}

func (s *State) themePickerOption(
	c *ui.Ctx,
	semantic theme.Theme,
	pop overlay.PopoverContent,
	dark bool,
	item themePickerItem,
	highlighted bool,
	controls theme.ControlMetrics,
	k float32,
	animate bool,
) {
	scale := s.Theme.UIFontSize
	ui.Key(c, item.entry.Spec.ID, func() {
		ui.Row(c).W(ui.Pct(1)).MinW(ui.Px(0)).
			Align(ui.AlignStart, ui.AlignCenter).Gap(theme.Space04.DIPs(scale)).Body(func() {
			activate := func() {
				s.chooseThemeScheme(dark, item.entry.Spec.ID)
				s.themePicker.open = false
				pop.Close()
				s.Bump()
			}
			states := input.AccessFocusable
			if item.selected {
				states |= input.AccessSelected
			}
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
				W(ui.Flex(1)).MinW(ui.Px(0)).MinH(ui.Px(controls.Height)).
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
			if highlighted && s.themePicker.revealActive {
				s.themePicker.revealActive = false
				rowRef.ScrollIntoView(ui.ScrollIntoOpts{Margin: ui.PadAll(4)})
			}

			row.Body(func() {
				mark := ui.Box(c).Size(ui.Px(14*k), ui.Px(14*k)).Shrink(0).Align(ui.AlignCenter, ui.AlignCenter)
				if item.selected {
					mark.Body(func() {
						components.Icon(c, components.IconCheck.SVG(), 14*k, semantic.Accent.Foreground)
					})
				}
				themeSwatch(c, item.entry.Palette, k)
				ui.Col(c).W(ui.Flex(1)).MinW(ui.Px(0)).Gap(1).Body(func() {
					components.Label(c, item.label, theme.TextSmall, semantic.Text.Default).MaxLines(1).Truncate(ui.TruncateEnd)
					if item.entry.Spec.Author != "" {
						components.Label(c, item.entry.Spec.Author, theme.TextXSmall, semantic.Text.Muted).MaxLines(1).Truncate(ui.TruncateEnd)
					}
				})
				if item.badge != "" {
					components.BadgeFrame(ui.Box(c).Bg(semantic.Tag.Background), scale).
						Align(ui.AlignCenter, ui.AlignCenter).Body(func() {
						components.CenteredLabel(c, item.badge, theme.TextXSmall, semantic.Tag.Foreground)
					})
				}
			})
			if !item.entry.Builtin && s.RemoveTheme != nil {
				id := item.entry.Spec.ID
				components.IconButton{
					Key:      "theme-remove-" + id,
					Label:    locales.RemoveTheme(),
					Icon:     components.IconTrash.SVG(),
					IconSize: controls.InlineIcon,
					Size:     components.CompactButton,
					Animate:  animate,
					Action: func() {
						s.themePicker.open = false
						pop.Close()
						s.RemoveTheme(id)
						s.Bump()
					},
				}.View(c, semantic)
			}
		})
	})
}

func themeSwatch(c *ui.Ctx, p themes.ResolvedPalette, k float32) {
	rgb := func(col themes.Color) ui.Color {
		return ui.RGBA(float32(col.R)/255, float32(col.G)/255, float32(col.B)/255, 1)
	}
	accent := p.Families[p.DefaultAccent].Foreground
	ui.Row(c).Shrink(0).Align(ui.AlignStart, ui.AlignCenter).Gap(3*k).
		PadXY(5*k, 3*k).
		Radius(5 * k).
		Bg(rgb(p.Page)).
		Border(ui.Border{Width: components.Rim, Color: rgb(p.BorderDefault)}).Body(func() {
		ui.Box(c).Size(ui.Px(7*k), ui.Px(7*k)).Radius(3.5 * k).Bg(rgb(p.TextPrimary))
		ui.Box(c).Size(ui.Px(7*k), ui.Px(7*k)).Radius(3.5 * k).Bg(rgb(accent))
	})
}

func (s *State) themeSearchWords() string {
	var b strings.Builder
	b.WriteString(locales.ThemeDark() + " " + locales.ThemeLight() + " " +
		locales.DarkColorScheme() + " " +
		locales.LightColorScheme() + " " + locales.CustomThemes())
	for _, entry := range s.themeEntries() {
		b.WriteByte(' ')
		b.WriteString(themeDisplayName(entry))
		b.WriteByte(' ')
		b.WriteString(entry.Spec.Name)
		if entry.Spec.Author != "" {
			b.WriteByte(' ')
			b.WriteString(entry.Spec.Author)
		}
	}
	return b.String()
}
