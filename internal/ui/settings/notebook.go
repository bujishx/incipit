package settings

import (
	"slices"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch/kit/focus"
	"github.com/ekesti/etch/kit/overlay"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

const notebookStorageKey = "storage"

func choicePopoverTrigger(c *ui.Ctx, h ui.Handle, semantic theme.Theme, label string, selected, animate bool) ui.Handle {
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
	focused := ui.Use(c, func() *ui.State[bool] { return ui.NewState(false) })
	pressed := ui.Use(c, func() *ui.State[bool] { return ui.NewState(false) })
	bg := rest
	if pressed.Get(c) {
		bg = press
	}
	bdr := ui.Border{Width: 1, Color: ui.Transparent()}
	if focused.Get(c) {
		bdr = ui.Border{Width: 1.5, Color: semantic.Border.Focused}
	}
	return h.
		PreserveFocus().
		H(ui.Px(metrics.Height)).
		Shrink(0).
		Pad(ui.PadTRBL(0, theme.Space06.DIPs(scale), 0, theme.Space08.DIPs(scale))).
		Gap(theme.Space04.DIPs(scale)).
		Align(ui.AlignStart, ui.AlignCenter).
		Radius(metrics.Radius).
		Border(bdr).
		Bg(bg).
		Interactive(ui.Style{}.Bg(hover), components.HoverInSpring(animate)).
		OnFocus(func(visible bool) { focused.Set(visible) }).
		OnBlur(func() { focused.Set(false) }).
		Input(ui.Input{
			OnPointerDown:   func(_ *ui.InputEvent) { pressed.Set(true) },
			OnPointerUp:     func(_ *ui.InputEvent) { pressed.Set(false) },
			OnPointerCancel: func(_ *ui.InputEvent) { pressed.Set(false) },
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
					Pad(ui.PadTRBL(0, inset, theme.Space12.DIPs(scale), inset)).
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
		openSt := ui.Use(c, func() *ui.State[bool] {
			return ui.NewState(false)
		})
		revSt := ui.Use(c, func() *ui.State[uint64] {
			return ui.NewState[uint64](0)
		})
		wantOpen := s.backupsOpen && hasBackups
		if openSt.Peek() != wantOpen {
			openSt.Set(wantOpen)
		}
		type backupsSnap struct {
			open     bool
			backups  []BackupOption
			scale    float32
			semantic theme.Theme
		}
		prevSnap := ui.Use(c, func() *backupsSnap { return &backupsSnap{} })
		if wantOpen && (!prevSnap.open || prevSnap.scale != scale || prevSnap.semantic != semantic || !slices.Equal(prevSnap.backups, s.Backups)) {
			revSt.Set(revSt.Peek() + 1)
			prevSnap.backups = slices.Clone(s.Backups)
		} else if !wantOpen {
			prevSnap.backups = nil
		}
		prevSnap.open = wantOpen
		prevSnap.scale = scale
		prevSnap.semantic = semantic
		wasOpen := ui.Use(c, func() *bool { return new(bool) })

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
				overlay.Popover(c, openSt,
					func(c *ui.Ctx, trigH ui.Handle, opened bool) {
						if opened != *wasOpen {
							s.backupsOpen = opened
							*wasOpen = opened
						}
						choicePopoverTrigger(c, trigH, semantic, locales.RestoreBackupEllipsis(), opened, animate)
					},
					func(c *ui.Ctx, p overlay.PopoverContent) {
						_ = revSt.Get(c)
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
							*wasOpen = false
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
		BindOpacity(pop.State.Progress).
		Access(ui.Access{Role: input.RoleDialog, Label: locales.NotebookBackups()})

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
					var row ui.Handle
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
							Interactive(ui.Style{}.Bg(semantic.GhostElement.Hover), components.HoverInSpring(animate)).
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
