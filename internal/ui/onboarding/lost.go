package onboarding

import (
	"path/filepath"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch/gfx/text"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

// Lost is a notebook recorded on an earlier launch that is not there now,
// moved, renamed, deleted or on a drive not connected, or that would not
// open: its folder, and why it would not open, where it would not.
type Lost struct {
	Root   string
	Reason string
}

// Lost has the walkthrough begin with the notebook lost: nothing is made
// in its place until the person says what to do. They can look again,
// find it elsewhere, restore a verified backup, any of which opens it as it is,
// or begin anew, which goes on to the cover and the pages after it.
func (s *State) Lost(lost Lost) {
	s.lost = &lost
	s.at, s.from = pageLost, pageLost
	s.refreshLostBackups()
	s.bump()
}

func (s *State) refreshLostBackups() {
	if s.lost == nil || s.Host.Backups == nil {
		s.lostBackups = nil
		return
	}
	s.lostBackups = s.Host.Backups(s.lost.Root)
}

// lookAgain opens the lost notebook if it is there now, as a drive
// connected again would have it.
func (s *State) lookAgain() {
	if s.finishing {
		return
	}
	s.lostNote = ""
	if s.Host.Holds == nil || !s.Host.Holds(s.lost.Root) {
		s.lostNote = locales.OnboardingLostStill()
		s.refreshLostBackups()
		s.bump()
		return
	}
	s.reopen(s.lost.Root)
}

func (s *State) restoreLatestBackup() {
	if s.finishing || s.lost == nil || s.Host.RestoreBackup == nil || len(s.lostBackups) == 0 {
		return
	}
	s.finishing = true
	s.lostNote = ""
	s.bump()
	root := s.lost.Root
	backup := s.lostBackups[0]
	s.Host.RestoreBackup(root, backup, func(restored bool, err error) {
		s.finishing = false
		if err != nil {
			s.lost.Reason = err.Error()
			s.bump()
			return
		}
		if restored {
			s.reopen(root)
			return
		}
		s.bump()
	})
}

// findElsewhere asks for the folder the notebook went to, and opens it
// there if it holds one.
func (s *State) findElsewhere() {
	if s.Host.ChooseFolder == nil {
		return
	}
	s.Host.ChooseFolder(s.lost.Root, func(root string) {
		s.lostNote = ""
		if s.Host.Holds == nil || !s.Host.Holds(root) {
			s.lostNote = locales.OnboardingLostNotThere(filepath.Base(root))
			s.bump()
			return
		}
		s.reopen(filepath.Clean(root))
	})
}

// reopen opens the notebook found in root as it is: its own settings
// stand, so nothing chosen goes with it.
func (s *State) reopen(root string) {
	s.runFinish(Result{Root: root}, func(err error) {
		s.lostNote = ""
		s.lost.Reason = err.Error()
	})
}

// lostView says the notebook is not where it was, where that was, and
// what can be done, before anything is.
func (s *State) lostView(c *ui.Ctx, semantic theme.Theme, m metrics, animate bool) {
	lost := s.lost
	ui.Col(c).W(ui.Pct(1)).H(ui.Flex(1)).Align(ui.AlignCenter, ui.AlignCenter).Body(func() {
		ui.Col(c).W(ui.Px(lostMeasure*m.k)).MaxW(ui.Pct(1)).Gap(14 * m.k).Body(func() {
			s.enter(c, components.Icon(c, components.IconFolderSearch.SVG(), 30*m.k, semantic.Accent.Foreground).
				Pad(ui.Edge{Bottom: 6 * m.k}), 0, animate)
			s.enter(c, ui.Text(c, locales.OnboardingLostHeadline(), text.Style{
				Family:        theme.ProseFontFamily,
				Size:          m.display,
				Weight:        500,
				LineHeight:    1.15,
				LetterSpacing: -0.015 * m.display,
			}).Fg(semantic.Text.Heading).Access(ui.Access{Role: input.RoleHeading}), 1, animate)
			s.enter(c, ui.Text(c, locales.OnboardingLostBody(), text.Style{
				Family:     theme.ProseFontFamily,
				Size:       15 * m.k,
				LineHeight: 1.6,
			}).Fg(semantic.Text.Muted), 2, animate)
			s.enter(c, s.lostFolder(c, semantic, m, lost), 3, animate)
			s.enter(c, ui.Wrap(c).W(ui.Pct(1)).MinW(ui.Px(0)).Gap(10*m.k).Pad(ui.Edge{Top: 12 * m.k}).Align(ui.AlignStart, ui.AlignCenter).Body(func() {
				components.Button{Key: "look-again", Label: locales.OnboardingLostLookAgain(), Style: components.PrimaryButton,
					Disabled: s.finishing, Animate: animate, Shortcut: returnKey(), Action: s.lookAgain}.View(c, semantic)
				components.Button{Key: "find-elsewhere", Label: locales.ChooseFolderEllipsis(), Style: components.OutlinedButton,
					Disabled: s.finishing, Animate: animate, Action: s.findElsewhere}.View(c, semantic)
				if len(s.lostBackups) > 0 && s.Host.RestoreBackup != nil {
					components.Button{Key: "restore-backup", Label: locales.RestoreBackupButton(), Style: components.OutlinedButton,
						Disabled: s.finishing, Animate: animate, Action: s.restoreLatestBackup}.View(c, semantic)
				}
				ui.Box(c).W(ui.Flex(1))
				components.Button{Key: "begin-anew", Label: locales.OnboardingLostNew(), Style: components.SubtleButton,
					Disabled: s.finishing, Animate: animate, Action: func() { s.turn(1) }}.View(c, semantic)
			}), 4, animate)
		})
	})
}

// lostFolder is the folder the notebook was in, and what is wrong there:
// no notebook, or one that would not open, and why; under it what the
// last look found.
func (s *State) lostFolder(c *ui.Ctx, semantic theme.Theme, m metrics, lost *Lost) ui.Handle {
	return ui.Col(c).W(ui.Pct(1)).MinW(ui.Px(0)).PadXY(22*m.k, 18*m.k).Gap(8*m.k).
		Radius(m.radius).Bg(semantic.Surface.Page).Border(ui.Border{Width: 1, Color: semantic.Border.Variant}).Body(func() {
		ui.Row(c).W(ui.Pct(1)).MinW(ui.Px(0)).Gap(10*m.k).Align(ui.AlignStart, ui.AlignCenter).Body(func() {
			components.Icon(c, components.IconFolder.SVG(), 18*m.k, semantic.Text.Muted).Shrink(0)
			ui.Text(c, filepath.Base(lost.Root), text.Style{
				Family:     theme.UIFontFamily,
				Size:       theme.TextLarge.Size(m.scale),
				LineHeight: theme.TextLarge.LineHeight(m.scale) / max(theme.TextLarge.Size(m.scale), 1),
				Weight:     600,
			}).Fg(semantic.Text.Heading).MaxLines(1).Truncate(ui.TruncateEnd).W(ui.Flex(1)).MinW(ui.Px(0))
		})
		ui.Text(c, shortPath(lost.Root), text.Style{
			Family:     theme.MonoFontFamily,
			Size:       13 * m.k,
			LineHeight: 1.5,
		}).Fg(semantic.Text.Default).W(ui.Pct(1)).MinW(ui.Px(0)).Selectable()
		status := ui.Row(c).W(ui.Pct(1)).MinW(ui.Px(0)).Gap(6*m.k).Align(ui.AlignStart, ui.AlignCenter).
			Access(ui.Access{Role: input.RoleStatus})
		status.Body(func() {
			ink := semantic.Status.Warning.Foreground
			components.Icon(c, components.IconWarning.SVG(), 14*m.k, ink).Shrink(0)
			if lost.Reason == "" {
				components.Label(c, locales.OnboardingLostMissing(), theme.TextSmall, ink).W(ui.Flex(1)).MinW(ui.Px(0))
				return
			}
			ui.Text(c, locales.OnboardingNotebookFailed(), text.Style{
				Family:     theme.UIFontFamily,
				Size:       theme.TextSmall.Size(m.scale),
				LineHeight: theme.TextSmall.LineHeight(m.scale) / max(theme.TextSmall.Size(m.scale), 1),
				Weight:     600,
			}).Fg(ink).W(ui.Flex(1)).MinW(ui.Px(0))
		})
		if lost.Reason != "" {
			components.Label(c, lost.Reason, theme.TextSmall, semantic.Text.Default).W(ui.Pct(1)).MinW(ui.Px(0))
		}
		if s.lostNote != "" {
			components.Label(c, s.lostNote, theme.TextSmall, semantic.Text.Muted).W(ui.Pct(1)).MinW(ui.Px(0)).
				Access(ui.Access{Role: input.RoleStatus})
		}
	})
}

// lostMeasure is how wide the lost page's column stands, at the default
// UI size.
const lostMeasure = 560
