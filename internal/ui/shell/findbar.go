package shell

import (
	"github.com/caelyreth/incipit/internal/app/keymap"
	"github.com/caelyreth/incipit/internal/text/query"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	rtmotion "github.com/ekesti/etch/motion"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

// FindCount is what a sheet's find found: how many matches, and the one
// the selection is on, from 1, or 0 for none.
type FindCount struct{ Current, Total int }

// sheetKey is the key a sheet's find stands under: the search's own
// language, run in the sheet. The find bar holds it fixed, as the bar
// itself says where the query runs, and FindQuery is what is written
// after it.
const sheetKey = "$sheet"

// findBar is a sheet's find as the writing dock shows it in its place.
type findBar struct {
	open      bool
	lastQuery string
	input     queryInput
}

// FindOpen reports whether a sheet's find is open.
func (s *State) FindOpen() bool { return s != nil && s.finder.open }

// StartFind opens a sheet's find with text, which runs in the sheet: its
// words are written after the find's fixed $sheet, the key taken out of
// them where they hold it, and selected, for typing over.
func (s *State) StartFind(text string) {
	text = withoutSheet(text)
	s.FindQuery = text
	s.finder.open = true
	s.finder.lastQuery = text
	s.FindRequested = true
	s.finder.input.selectAll = true
	if s.Find != nil {
		s.Find(s.FindText())
	}
}

// FindText is the query a sheet's find runs: its fixed key, then what is
// written.
func (s *State) FindText() string { return sheetKey + " " + s.FindQuery }

// withoutSheet is text without its $sheet keys.
func withoutSheet(text string) string {
	var cuts []query.Span
	query.Walk(query.Parse(text).Root, func(n query.Node) {
		if f, ok := n.(*query.Filter); ok && f.Key != nil && f.Key.Name == "sheet" {
			cuts = append(cuts, f.Span)
		}
	})
	for i := len(cuts) - 1; i >= 0; i-- {
		text = query.Cut(text, cuts[i])
	}
	return text
}

// endFind closes the find: the page's matches go, and the selection stays
// on the match it was on.
func (s *State) endFind() {
	s.finder = findBar{}
	s.FindQuery = ""
	s.FindRequested = false
	s.FindCount = FindCount{}
	if s.EndFind != nil {
		s.EndFind()
	}
}

// stepFind goes to the next match, or the one before.
func (s *State) stepFind(forward bool) {
	if s.FindStep != nil {
		s.FindStep(forward)
	}
}

func findPresenceSpec(animate bool) ui.PresenceSpec {
	if !animate {
		snap := ui.SpringSpec{Instant: true}
		return ui.PresenceSpec{Enter: snap, Exit: snap}
	}
	return ui.PresenceSpec{
		Enter: components.Settle(components.MotionPanel),
		ExitTransition: &rtmotion.TransitionSpec{
			Duration: components.MotionQuick,
			Curve:    components.GlideEase,
		},
	}
}

// findBarView is the find in the writing dock's place, on its material:
// the query under its fixed $sheet, set as the language reads it, what it
// found, and the steps through it.
func (s *State) findBarView(c *ui.Ctx, semantic theme.Theme, animate bool) {
	scale := s.Settings.UIFontSize
	metrics := theme.DefaultControls.Scaled(scale)
	ui.Presence(c, s.finder.open, findPresenceSpec(animate), func(c *ui.Ctx, st ui.PresenceState) {
		bar := ui.Row(c).
			W(ui.Px(480*scale/theme.DefaultUIFontSize)).MaxW(ui.Pct(1)).
			Align(ui.AlignStart, ui.AlignCenter).Gap(theme.Space06.DIPs(scale)).PadAll(theme.Space04.DIPs(scale)).
			Radius(metrics.DockRadius).Border(ui.Border{Width: 1, Color: semantic.Border.Variant}).
			Bg(semantic.Surface.Panel).
			BindOpacity(st.Progress).
			BindScale(st.Progress.Remap(c, 0, 1, 0.9, 1)).
			Access(ui.Access{Role: input.RoleToolbar, Label: locales.FindInSheet()})
		if !s.finder.open {
			bar.PassThroughSubtree()
		}
		bar.Body(func() {
			ui.Box(c).W(ui.Flex(1)).MinW(ui.Px(0)).Body(func() {
				queryField{
					Key: "sheet-find", Label: locales.FindInSheet(), Placeholder: locales.FindPlaceholder(),
					Value: &s.FindQuery, In: &s.finder.input, Scope: query.InSheet,
					Fixed: sheetKey, FixedLabel: locales.FindsInThisSheet(),
					Focus: s.finder.open && s.FindRequested, Animate: animate, Keys: s.findKey,
				}.View(s, c, semantic)
			})
			if s.finder.open && s.FindQuery != s.finder.lastQuery {
				s.finder.lastQuery = s.FindQuery
				if s.Find != nil {
					s.Find(s.FindText())
				}
			}
			// What the find found is said as it changes, to the eye and to
			// assistive technology; finding nothing is marked.
			note := findNote(s.FindText(), s.FindCount)
			color := semantic.Text.Muted
			if note != "" && s.FindCount.Total == 0 {
				color = semantic.Status.Danger.Foreground
			}
			components.TabularCenteredLabel(c, note, theme.RowMeta, color).
				Access(ui.Access{Role: input.RoleStatus}).Shrink(0)
			components.VerticalDivider(c, semantic)
			step := func(key, label, binding string, icon components.IconName, forward bool) {
				components.IconButton{
					Key: key, Label: label, Binding: binding, Icon: icon.SVG(),
					Style: components.SubtleButton, Size: components.MediumButton,
					Disabled: s.FindCount.Total == 0, Animate: animate,
					IconColor: semantic.Icon.Muted, Action: func() { s.stepFind(forward) },
				}.View(c, semantic)
			}
			step("find-previous", locales.PreviousMatch(), keymap.Spell(keymap.NewChord("enter", keymap.ModifiersShift), keymap.PlatformCurrent), components.IconChevronUp, false)
			step("find-next", locales.NextMatch(), keymap.Spell(keymap.NewChord("enter", keymap.ModifiersNone), keymap.PlatformCurrent), components.IconChevronDown, true)
			components.IconButton{
				Key: "find-close", Label: locales.CloseFind(), Binding: keymap.Spell(keymap.NewChord("escape", keymap.ModifiersNone), keymap.PlatformCurrent),
				Icon: components.IconClose.SVG(), Style: components.SubtleButton, Size: components.MediumButton,
				Animate: animate, IconColor: semantic.Icon.Muted, Action: s.endFind,
			}.View(c, semantic)
		})
		if s.finder.open {
			s.FindRequested = false
		}
	})
}

// findNote says what the find found: the match the selection is on and
// how many, or that there is none. A query of no words says nothing.
func findNote(text string, count FindCount) string {
	q := query.Parse(text)
	if query.NewMatcher(q, false).Empty() {
		return ""
	}
	switch {
	case count.Total == 0:
		return locales.NoMatches()
	case count.Current > 0:
		return locales.MatchOf(thousands(count.Current), thousands(count.Total))
	}
	return locales.Matches(count.Total, thousands(count.Total))
}

// findKey is what the keys do in a sheet's find past its completion:
// Enter and Down go to the next match, Shift+Enter and Up to the one
// before, Cmd+G and Cmd+Shift+G as on the page; Escape ends the find.
func (s *State) findKey(ev *ui.InputEvent, _ string) bool {
	mods := ev.Mods & shortcutModMask
	switch {
	case ev.Key == input.KeyEnter && mods == 0, ev.Key == input.KeyDown && mods == 0,
		ev.Key == input.KeyG && mods == primaryMod():
		s.stepFind(true)
		return true
	case ev.Key == input.KeyEnter && mods == input.ModShift, ev.Key == input.KeyUp && mods == 0,
		ev.Key == input.KeyG && mods == (primaryMod()|input.ModShift):
		s.stepFind(false)
		return true
	case ev.Key == input.KeyEscape:
		s.endFind()
		return true
	}
	return false
}
