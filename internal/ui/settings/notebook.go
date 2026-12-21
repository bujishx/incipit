package settings

import (
	"slices"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/kit/focus"
	"ekesti.dev/etch/kit/overlay"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

const notebookStorageKey = "storage"

// syncPopoverOpen pushes the settings' own idea of whether a popover is open
// into its state only when that idea changes. The popover's trigger tells the
// settings it opened from inside the popover's build, which can come after a
// rebuild of the whole view in the same frame (a click that also blurs the
// field's search does that); pushing the stale "closed" every build would
// shut the popover the moment it opened.
func syncPopoverOpen(open *ui.State[bool], seen *bool, want bool) {
	if want == *seen {
		return
	}
	*seen = want
	if open.Peek() != want {
		open.Set(want)
	}
}

func choicePopoverTrigger(c *ui.Ctx, h ui.Node, semantic theme.Theme, label string, selected, animate bool) ui.Node {
	scale := components.UIFontSize(c)
	k := scale / theme.DefaultUIFontSize
	metrics := theme.DefaultControls.Scaled(scale)
	rest, hover := semantic.GhostElement.Background, semantic.GhostElement.Hover
	ink, chevron := semantic.Text.Default, semantic.Icon.Muted
	if selected {
		rest, hover = semantic.Surface.Inverse, semantic.Text.Default
		ink, chevron = semantic.Text.OnInverse, semantic.Text.OnInverse
	}
	press := components.Blend(rest, semantic.GhostElement.Selected, 1)
	if selected {
		press = components.Blend(hover, semantic.Text.Muted, 0.35)
	}
	return h.
		PreserveFocus().
		H(ui.Px(metrics.Height)).
		Shrink(0).
		Pad(ui.EdgeTRBL(0, theme.Space06.DIPs(scale), 0, theme.Space08.DIPs(scale))).
		Gap(theme.Space04.DIPs(scale)).
		Align(ui.AlignStart, ui.AlignCenter).
		Radius(metrics.Radius).
		Border(ui.Border{Width: 1, Color: ui.Transparent()}).
		Bg(rest).
		Interactive(ui.Interactive{
			Hover:  ui.Visual{}.Bg(hover),
			Press:  ui.Visual{}.Bg(press),
			Focus:  ui.Visual{}.Border(ui.Border{Width: 1.5, Color: semantic.Border.Focused}),
			Spring: components.HoverInSpring(animate),
		}).
		Body(func() {
			components.CenteredLabel(c, label, theme.TextSmall, ink).Shrink(0)
			components.Icon(c, components.IconChevronDown.SVG(), 12*k, chevron)
		})
}

func (s *State) notebookSections(add func(key, title, description string, match func() bool), only, query string) {
	if only != "" && only != notebookStorageKey {
		return
	}
	words := locales.CategoryNotebook() + " " + locales.CategoryNotebookDescription() + " " +
		locales.NotebookStorageSection() + " " + locales.NotebookLocation() + " " +
		locales.NotebookLocationDescription() + " " + locales.NotebookBackups() + " " +
		locales.RestoreBackupEllipsis() + " " + locales.RevealInFileManager() + " " +
		locales.ChooseFolderEllipsis()
	add(notebookStorageKey, locales.NotebookStorageSection(), locales.CategoryNotebookDescription(), func() bool {
		return query == "" || containsFold(words, query)
	})
}

func (s *State) notebookSection(c *ui.Ctx, semantic theme.Theme, sec Section) {
	scale := s.Theme.UIFontSize
	inset := theme.Space16.DIPs(scale)
	controls := theme.DefaultControls.Scaled(scale)
	animate := s.motion(c)
	s.section(c, semantic, sec, func() {
		components.SettingRow{
			Label:       locales.NotebookLocation(),
			Description: locales.NotebookLocationDescription(),
			Footer: func() {
				shown := s.NotebookRoot
				pending := s.PendingRoot != "" && s.PendingRoot != s.NotebookRoot
				if pending {
					shown = s.PendingRoot
				}
				if shown == "" {
					return
				}
				ui.Col(c).W(ui.Pct(1)).MinW(ui.Px(0)).
					Pad(ui.EdgeTRBL(0, inset, theme.Space12.DIPs(scale), inset)).
					Gap(theme.Space06.DIPs(scale)).Body(func() {
					ui.Row(c).W(ui.Pct(1)).MinW(ui.Px(0)).
						Align(ui.AlignStart, ui.AlignCenter).Gap(theme.Space08.DIPs(scale)).
						PadXY(theme.Space12.DIPs(scale), theme.Space08.DIPs(scale)).
						Radius(controls.InnerRadius).
						Border(ui.Border{Width: components.Rim, Color: semantic.Border.Variant}).
						Bg(semantic.Surface.Inset).Body(func() {
						components.Icon(c, components.IconFolder.SVG(), controls.InlineIcon, semantic.Icon.Muted).Shrink(0)
						pt := theme.TextSmall.Size(scale)
						ui.Text(c, shown, ui.TextStyle{
							Family:     theme.MonoFontFamily,
							Size:       pt,
							LineHeight: 1.4,
						}).Fg(semantic.Text.Muted).W(ui.Flex(1)).MinW(ui.Px(0)).Selectable()
					})
					if pending {
						components.Label(c, locales.NotebookChangedDescription(), theme.TextXSmall, semantic.Status.Info.Foreground).
							W(ui.Pct(1)).MinW(ui.Px(0))
					}
				})
			},
			Control: func() {
				ui.Wrap(c).MinW(ui.Px(0)).MaxW(ui.Pct(1)).Gap(theme.Space08.DIPs(scale)).Align(ui.AlignStart, ui.AlignCenter).Body(func() {
					components.Button{
						Key:      "reveal-notebook",
						Label:    locales.RevealInFileManager(),
						Style:    components.SubtleButton,
						Size:     components.MediumButton,
						Disabled: (s.NotebookRoot == "" && s.PendingRoot == "") || s.RevealNotebook == nil,
						Animate:  animate,
						Action:   s.RevealNotebook,
					}.View(c, semantic)
					components.Button{
						Key:      "change-notebook",
						Label:    locales.ChooseFolderEllipsis(),
						Style:    components.OutlinedButton,
						Size:     components.MediumButton,
						Disabled: s.ChangeNotebook == nil,
						Animate:  animate,
						Action:   s.ChangeNotebook,
					}.View(c, semantic)
				})
			},
		}.View(c, semantic)

		desc := locales.NotebookBackupsNone()
		if len(s.Backups) > 0 {
			desc = locales.NotebookBackupsCount(len(s.Backups))
		}
		hasBackups := len(s.Backups) > 0 && s.RestoreBackup != nil
		type backupsSlot struct {
			openSt   ui.State[bool]
			revSt    ui.State[uint64]
			wasOpen  bool
			open     bool
			seen     bool
			backups  []BackupOption
			scale    float32
			semantic theme.Theme
		}
		slot := ui.Use[backupsSlot](c)
		wantOpen := s.backupsOpen && hasBackups
		syncPopoverOpen(&slot.openSt, &slot.seen, wantOpen)
		if wantOpen && (!slot.open || slot.scale != scale || slot.semantic != semantic || !slices.Equal(slot.backups, s.Backups)) {
			slot.revSt.Set(slot.revSt.Peek() + 1)
			slot.backups = slices.Clone(s.Backups)
		} else if !wantOpen {
			slot.backups = nil
		}
		slot.open = wantOpen
		slot.scale = scale
		slot.semantic = semantic

		components.SettingRow{
			Label:       locales.NotebookBackups(),
			Description: desc,
			Last:        true,
			Control: func() {
				if !hasBackups {
					components.Button{
						Key:      "restore-backup-empty",
						Label:    locales.RestoreBackupEllipsis(),
						Style:    components.OutlinedButton,
						Size:     components.MediumButton,
						Disabled: true,
						Animate:  animate,
					}.View(c, semantic)
					return
				}
				overlay.Popover(c, &slot.openSt,
					func(c *ui.Ctx, trigH ui.Node, opened bool) {
						if opened != slot.wasOpen {
							s.backupsOpen = opened
							slot.wasOpen = opened
						}
						choicePopoverTrigger(c, trigH, semantic, locales.RestoreBackupEllipsis(), opened, animate)
					},
					func(c *ui.Ctx, p overlay.PopoverContent) {
						_ = slot.revSt.Get(c)
						s.backupsPanel(c, semantic, p)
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
						Label:      locales.RestoreBackupEllipsis(),
						Transition: components.PopoverTransition(scale, animate),
						OnDismiss: func(_ focus.DismissReason) {
							s.backupsOpen = false
							slot.wasOpen = false
						},
					},
				)
			},
		}.View(c, semantic)
	})
}

func (s *State) backupsPanel(c *ui.Ctx, semantic theme.Theme, pop overlay.PopoverContent) {
	scale := s.Theme.UIFontSize
	k := scale / theme.DefaultUIFontSize
	pad := theme.Space08.DIPs(scale)
	controls := theme.DefaultControls.Scaled(scale)
	animate := s.motion(c)

	panel := components.ElevatedSurface(pop.Handle, semantic, scale, components.PopoverElevation).
		W(ui.Px(320 * k)).MaxW(ui.Pct(1)).PadAll(pad).
		Access(ui.Access{Role: input.RoleDialog, Label: locales.NotebookBackups()})
	panel.Bind().Opacity(pop.State.Progress)

	panel.Body(func() {
		autoScrollArea(c, nil, semantic, 260*k, func(c *ui.Ctx) {
			ui.Col(c).W(ui.Pct(1)).MinW(ui.Px(0)).Gap(theme.Space02.DIPs(scale)).Body(func() {
				for i, option := range s.Backups {
					option := option
					activate := func() {
						s.backupsOpen = false
						pop.Close()
						if s.RestoreBackup != nil {
							s.RestoreBackup(option)
						}
						s.Bump()
					}
					var row ui.Node
					ui.Key(c, i, func() {
						row = ui.Row(c).
							Focusable().PreserveFocus().Cursor(input.CursorPointer).
							Access(ui.Access{
								Role:    input.RoleListItem,
								Label:   option.Date,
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
							W(ui.Pct(1)).MinW(ui.Px(0)).MinH(ui.Px(controls.Height)).
							PadXY(theme.Space08.DIPs(scale), theme.Space04.DIPs(scale)).
							Gap(theme.Space08.DIPs(scale)).Align(ui.AlignStart, ui.AlignCenter).
							Radius(controls.Radius).
							Interactive(ui.Interactive{
								Hover:  ui.Visual{}.Bg(semantic.GhostElement.Hover),
								Spring: components.HoverInSpring(animate),
							}).
							OnKeyDown(func(ev *ui.InputEvent) {
								if ev.Mods == 0 && (ev.Key == input.KeyEnter || ev.Key == input.KeySpace) {
									activate()
									ev.StopPropagation()
								}
							}).
							OnClick(func(*ui.InputEvent) { activate() })
						row.Body(func() {
							components.Label(c, option.Date, theme.TextSmall, semantic.Text.Default).
								W(ui.Flex(1)).MinW(ui.Px(0)).MaxLines(1).Truncate(ui.TruncateEnd)
							components.Label(c, option.Size, theme.TextXSmall, semantic.Text.Muted).
								Shrink(0).MaxLines(1)
						})
					})
				}
			})
		})
	})
}
