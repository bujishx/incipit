package settings

import (
	"slices"

	"ekesti.dev/etch/kit/overlay"
	"ekesti.dev/etch/ui"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
)

const notebookStorageKey = "storage"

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
						Apply(components.InsetSurface(semantic, scale)).
						Radius(controls.InnerRadius).Body(func() {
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
			open     bool
			backups  []BackupOption
			scale    float32
			semantic theme.Theme
		}
		slot := ui.Use[backupsSlot](c)
		wantOpen := s.backupsOpen && hasBackups
		if slot.openSt.Peek() != wantOpen {
			slot.openSt.Set(wantOpen)
		}
		if wantOpen && (!slot.open || slot.scale != scale || slot.semantic != semantic || !slices.Equal(slot.backups, s.Backups)) {
			slot.revSt.Update(func(v uint64) uint64 { return v + 1 })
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
						components.StyleChoiceTrigger(c, trigH, semantic, locales.RestoreBackupEllipsis(), opened, animate)
					},
					func(c *ui.Ctx, p overlay.PopoverContent) {
						_ = slot.revSt.Get(c)
						s.backupsPanel(c, semantic, p)
					},
					pickerPopoverOpts(scale, locales.RestoreBackupEllipsis(), animate, func(opened bool) {
						s.backupsOpen = opened
					}),
				)
			},
		}.View(c, semantic)
	})
}

func (s *State) backupsPanel(c *ui.Ctx, semantic theme.Theme, pop overlay.PopoverContent) {
	scale := s.Theme.UIFontSize
	k := scale / theme.DefaultUIFontSize
	controls := theme.DefaultControls.Scaled(scale)
	animate := s.motion(c)

	pickerPanel(c, semantic, scale, pop, 320*k, locales.NotebookBackups(), nil, func() {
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
					ui.Key(c, i, func() {
						pickerOptionRow(c, semantic, scale, controls, pickerRowOpts{
							label:       option.Date,
							keyActivate: true,
							animate:     animate,
							activate:    activate,
						}, func() {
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
