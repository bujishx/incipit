package onboarding

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/caelyreth/incipit/internal/app/fonts"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/ui/components"
	uisettings "github.com/caelyreth/incipit/internal/ui/settings"
	"github.com/caelyreth/incipit/internal/ui/shell"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/gfx/svg"
	"ekesti.dev/etch/gfx/text"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

// metrics are the walkthrough's sizes at its UI size.
type metrics struct {
	scale, k float32
	// top clears the window's controls, pad is the margin, gap the room
	// between the words and the choices, measure the page's widest.
	top, pad, gap, measure float32
	// words is the column of a page's words; display its headline's size,
	// wordmark the name's on the welcome.
	words, display, wordmark float32
	radius                   float32
}

func newMetrics(c *ui.Ctx) metrics {
	scale := components.UIFontSize(c)
	k := scale / theme.DefaultUIFontSize
	vp := c.Viewport()
	top, pad, gap := 52*k, 56*k, 72*k
	if vp.H > 0 && float32(vp.H) < 720*k {
		top = max(32*k, float32(vp.H)*0.05)
		pad = max(24*k, float32(vp.H)*0.04)
	}
	if vp.W > 0 && float32(vp.W) < 960*k {
		pad = min(pad, max(24*k, float32(vp.W)*0.04))
		gap = max(36*k, float32(vp.W)*0.045)
	}
	return metrics{
		scale: scale, k: k,
		top: top, pad: pad, gap: gap, measure: 1080 * k,
		words: 260 * k, display: 34 * k, wordmark: 56 * k,
		radius: theme.DefaultControls.Scaled(scale).PanelRadius,
	}
}

// The keys the way on answers to, their caps on its buttons.
func escapeKey() components.ButtonKey {
	return escapeKeyFor(runtime.GOOS)
}

func escapeKeyFor(goos string) components.ButtonKey {
	if goos == "darwin" {
		return components.ButtonKey{Key: input.KeyEscape, Cap: "⎋"}
	}
	return components.ButtonKey{Key: input.KeyEscape, Cap: locales.KeyEsc()}
}

func returnKey() components.ButtonKey {
	return returnKeyFor(runtime.GOOS)
}

func returnKeyFor(goos string) components.ButtonKey {
	if goos == "darwin" {
		return components.ButtonKey{Key: input.KeyEnter, Cap: "↩"}
	}
	return components.ButtonKey{Key: input.KeyEnter, Cap: locales.KeyEnter()}
}

// pageView draws the page shown.
func (s *State) pageView(c *ui.Ctx, semantic theme.Theme, m metrics, animate bool, now time.Time) {
	switch s.at {
	case pageLost:
		s.lostView(c, semantic, m, animate)
	case pageWelcome:
		s.welcome(c, semantic, m, animate, now)
	case pageNotebook:
		s.spread(c, semantic, m, animate, locales.OnboardingNotebookHeadline(), locales.OnboardingNotebookBody(),
			func() { s.notebook(c, semantic, m, animate) })
	case pageWriting:
		s.spread(c, semantic, m, animate, locales.OnboardingWritingHeadline(), locales.OnboardingWritingBody(),
			func() { s.writing(c, semantic, m, animate) })
	case pageLook:
		s.spread(c, semantic, m, animate, locales.OnboardingLookHeadline(), "",
			func() { s.look(c, semantic, m, animate) })
	case pageMac:
		s.spread(c, semantic, m, animate, locales.OnboardingMacHeadline(), locales.OnboardingMacBody(),
			func() { s.mac(c, semantic, m, animate, now) })
	case pageDone:
		s.spread(c, semantic, m, animate, locales.OnboardingDoneHeadline(), "",
			func() { s.done(c, semantic, m, animate, now) })
	}
}

// welcome is the cover: the mark spreading onto the page, the name under
// it, a line of the song it is named from with the song's title, and the
// way in.
func (s *State) welcome(c *ui.Ctx, semantic theme.Theme, m metrics, animate bool, now time.Time) {
	ui.Col(c).W(ui.Pct(1)).Align(ui.AlignCenter, ui.AlignCenter).Gap(0).Body(func() {
		drawn := s.inkAfter(now, 120*time.Millisecond, 1100*time.Millisecond, animate)
		if drawn < 1 {
			s.needAnim = true
		}
		height := markHeight * m.k
		mark := ui.Box(c).Size(ui.Px(height*components.BrandAspect()), ui.Px(height)).
			Access(ui.Access{Role: input.RoleImage, Label: locales.OnboardingTitle()})
		mark.Draw(func(p *ui.Canvas, r geom.RectF) {
			s.mark.Paint(p, r, semantic.Text.Heading, drawn)
		})
		s.enter(c, ui.Box(c).Pad(ui.Edge{Top: 28 * m.k}).Body(func() {
			components.Wordmark(c, "wordmark", semantic, m.wordmark).
				Access(ui.Access{Role: input.RoleHeading, Label: "Incipit"})
		}), 1, animate)
		// An opening epigraph beneath the wordmark, echoing Incipit ("here begins").
		s.enter(c, ui.Text(c, locales.OnboardingWelcomeHeadline(), text.Style{
			Family: theme.ProseFontFamily,
			Italic: true,
			Size:   19 * m.k,
		}).Fg(semantic.Text.Muted).Pad(ui.Edge{Top: 6 * m.k}), 2, animate)
		s.enter(c, ui.Row(c).Pad(ui.Edge{Top: 40 * m.k}).Body(func() {
			components.Button{Key: "begin", Label: locales.OnboardingBegin(), Style: components.PrimaryButton,
				Animate: animate, Shortcut: returnKey(), Action: s.next}.View(c, semantic)
		}), 3, animate)
	})
}

// markHeight is how tall the mark stands on the cover, at the default UI
// size.
const markHeight = 190

// inkAfter is how far a mark has drawn itself, starting after wait from
// the page's turn and taking draw.
func (s *State) inkAfter(now time.Time, wait, draw time.Duration, animate bool) float32 {
	if !animate {
		return 1
	}
	return min(1, max(0, float32(now.Sub(s.turned)-wait)/float32(draw)))
}

// spread is a page of a choice: its headline, and a line more where one
// is needed, on the left, and what it chooses between on the right.
func (s *State) spread(c *ui.Ctx, semantic theme.Theme, m metrics, animate bool, headline, body string, choices func()) {
	ui.Row(c).W(ui.Pct(1)).Align(ui.AlignStart, ui.AlignCenter).Gap(m.gap).Body(func() {
		ui.Col(c).W(ui.Px(m.words)).Shrink(0).Gap(12 * m.k).Body(func() {
			s.enter(c, ui.Text(c, headline, text.Style{
				Family:        theme.ProseFontFamily,
				Size:          m.display,
				Weight:        500,
				LineHeight:    1.15,
				LetterSpacing: -0.015 * m.display,
			}).Fg(semantic.Text.Heading).Access(ui.Access{Role: input.RoleHeading}), 0, animate)
			if body != "" {
				s.enter(c, ui.Text(c, body, text.Style{
					Family:     theme.ProseFontFamily,
					Size:       15 * m.k,
					LineHeight: 1.6,
				}).Fg(semantic.Text.Muted), 1, animate)
			}
		})
		ui.Col(c).W(ui.Flex(1)).Shrink(1).MinW(ui.Px(0)).Gap(14 * m.k).Body(choices)
	})
}

// choiceRow lays a choice's answers side by side, as a radio group, its
// question over them.
func (s *State) choiceRow(c *ui.Ctx, m metrics, label string, order int, animate bool, answers func()) {
	s.enter(c, ui.Row(c).W(ui.Pct(1)).Gap(16*m.k).Align(ui.AlignStart, ui.AlignStretch).
		Access(ui.Access{Role: input.RoleRadioGroup, Label: label}).
		Pad(ui.Edge{Bottom: 14 * m.k}).Body(answers), order, animate)
}

// notebook shows the folder chosen: its name, its path, and
// whether a notebook is there already, with the way to choose another.
func (s *State) notebook(c *ui.Ctx, semantic theme.Theme, m metrics, animate bool) {
	holds := s.holdsNotebook()
	folder := ui.Col(c).W(ui.Pct(1)).MinW(ui.Px(0)).PadXY(28*m.k, 24*m.k).Gap(10 * m.k).
		Radius(m.radius).Bg(semantic.Surface.Page).Border(ui.Border{Width: 1, Color: semantic.Border.Variant})
	folder.Body(func() {
		ui.Row(c).W(ui.Pct(1)).MinW(ui.Px(0)).Gap(10*m.k).Align(ui.AlignStart, ui.AlignCenter).Body(func() {
			components.Icon(c, components.IconFolder.SVG(), 20*m.k, semantic.Accent.Foreground).Shrink(0)
			ui.Text(c, filepath.Base(s.root), text.Style{
				Family:     theme.UIFontFamily,
				Size:       theme.TextLarge.Size(m.scale),
				LineHeight: theme.TextLarge.LineHeight(m.scale) / max(theme.TextLarge.Size(m.scale), 1),
				Weight:     600,
			}).Fg(semantic.Text.Heading).MaxLines(1).Truncate(ui.TruncateEnd).W(ui.Flex(1)).MinW(ui.Px(0))
		})
		ui.Text(c, shortPath(s.root), text.Style{
			Family:     theme.MonoFontFamily,
			Size:       13 * m.k,
			LineHeight: 1.5,
		}).Fg(semantic.Text.Default).W(ui.Pct(1)).MinW(ui.Px(0)).Selectable()
		status, color := locales.OnboardingNotebookNew(), semantic.Text.Muted
		if holds {
			status, color = locales.OnboardingNotebookFound(), semantic.Status.Success.Foreground
		}
		components.Label(c, status, theme.TextSmall, color).W(ui.Pct(1)).MinW(ui.Px(0))
		ui.Wrap(c).W(ui.Pct(1)).MinW(ui.Px(0)).Gap(10 * m.k).Pad(ui.Edge{Top: 10 * m.k}).Body(func() {
			components.Button{Key: "choose-folder", Label: locales.ChooseFolderEllipsis(), Style: components.OutlinedButton,
				Animate: animate, Action: s.askFolder}.View(c, semantic)
			if s.root != s.defaultRoot {
				components.Button{Key: "default-folder", Label: locales.OnboardingNotebookDefault(), Style: components.SubtleButton,
					Animate: animate, Action: func() { s.chooseRoot(s.defaultRoot) }}.View(c, semantic)
			}
		})
	})
	s.enter(c, folder, 2, animate)
}

// askFolder asks the host for another folder.
func (s *State) askFolder() {
	if s.Host.ChooseFolder != nil {
		s.Host.ChooseFolder(s.root, s.chooseRoot)
	}
}

// shortPath is path with the home folder as ~ on Unix, and as-is on Windows.
func shortPath(path string) string {
	home, _ := os.UserHomeDir()
	return shortPathFor(path, home, runtime.GOOS)
}

func shortPathFor(path, home, goos string) string {
	if goos == "windows" || home == "" {
		return path
	}
	if path == home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok {
		return "~" + string(filepath.Separator) + rest
	}
	return path
}

// writing chooses how the marks behave: each answer a live page typing
// its line under that answer.
func (s *State) writing(c *ui.Ctx, semantic theme.Theme, m metrics, animate bool) {
	type answer struct {
		key            string
		title, caption string
		value          any
	}
	choices := []struct {
		label, policy, option string
		answers               [2]answer
	}{
		{locales.OnboardingMarks(), "notation", "notation.reveal", [2]answer{
			{"marks-shown", locales.OnboardingMarksShown(), locales.OnboardingMarksShownCaption(), "shown"},
			{"marks-hidden", locales.OnboardingMarksHidden(), locales.OnboardingMarksHiddenCaption(), "hidden"},
		}},
		{locales.OnboardingPairs(), "pairs", "pairs.autoClose", [2]answer{
			{"pairs-closed", locales.OnboardingPairsClosed(), locales.OnboardingPairsClosedCaption(), true},
			{"pairs-open", locales.OnboardingPairsOpen(), locales.OnboardingPairsOpenCaption(), false},
		}},
		{locales.OnboardingSymbols(), "typography", "typography.symbols", [2]answer{
			{"symbols-on", locales.OnboardingSymbolsOn(), locales.OnboardingSymbolsOnCaption(), true},
			{"symbols-off", locales.OnboardingSymbolsOff(), locales.OnboardingSymbolsOffCaption(), false},
		}},
	}
	prose := theme.NewProseStyle(14.5 * m.k).WithSpacing(1.6)
	prose.Family = s.settings().Prose().Family
	for i, choice := range choices {
		script := s.showcase(choice.policy)
		s.enter(c, ui.Text(c, choice.label, text.Style{
			Family:     theme.UIFontFamily,
			Size:       theme.TextDefault.Size(m.scale),
			LineHeight: theme.TextDefault.LineHeight(m.scale) / max(theme.TextDefault.Size(m.scale), 1),
			Weight:     600,
		}).Fg(semantic.Text.Heading), 3+2*i, animate)
		s.choiceRow(c, m, choice.label, 4+2*i, animate, func() {
			for j, a := range choice.answers {
				components.Specimen{
					Key: a.key, Title: a.title, Caption: a.caption, Animate: animate, Seed: float32(i*2 + j),
					Selected: s.option(choice.option) == a.value,
					Action:   func() { s.choose(appsettings.SetOption(choice.option, a.value)) },
				}.View(c, semantic, func() {
					if script == nil {
						return
					}
					uisettings.ShowcaseStage{
						Key: "stage-" + a.key, Script: *script, Policy: choice.policy,
						Values: s.preview(choice.option, a.value), Theme: semantic, Prose: prose,
						Height: 58 * m.k, Padding: 14 * m.k, Radius: 8 * m.k, Animate: animate,
					}.View(c)
				})
			}
		})
	}
}

// look chooses the theme and the typeface, each answer a small page set
// as it would be; choosing turns the window too.
func (s *State) look(c *ui.Ctx, semantic theme.Theme, m metrics, animate bool) {
	s.enter(c, ui.Text(c, locales.Theme(), text.Style{
		Family:     theme.UIFontFamily,
		Size:       theme.TextDefault.Size(m.scale),
		LineHeight: theme.TextDefault.LineHeight(m.scale) / max(theme.TextDefault.Size(m.scale), 1),
		Weight:     600,
	}).Fg(semantic.Text.Heading), 3, animate)
	family := s.settings().Prose().Family
	s.choiceRow(c, m, locales.Theme(), 4, animate, func() {
		themes := []struct {
			key            string
			title, caption string
			choice         appsettings.ThemeChoice
		}{
			{"theme-starfield", locales.ThemeStarfield(), locales.OnboardingStarfieldCaption(), appsettings.Starfield},
			{"theme-daybreak", locales.ThemeDaybreak(), locales.OnboardingDaybreakCaption(), appsettings.Daybreak},
			{"theme-system", locales.ThemeSystem(), locales.OnboardingSystemCaption(), appsettings.System},
		}
		for i, t := range themes {
			components.Specimen{
				Key: t.key, Title: t.title, Caption: t.caption, Animate: animate, Seed: float32(10 + i),
				Selected: s.values.Appearance.Appearance == t.choice,
				Action: func() {
					s.choose(appsettings.NewAppearanceChange(appsettings.AppearanceChange{Kind: appsettings.SetTheme, Theme: uint8(t.choice)}))
				},
			}.View(c, semantic, func() {
				themePreview(c, m, t.choice, family)
			})
		}
	})
	s.enter(c, ui.Text(c, locales.Typeface(), text.Style{
		Family:     theme.UIFontFamily,
		Size:       theme.TextDefault.Size(m.scale),
		LineHeight: theme.TextDefault.LineHeight(m.scale) / max(theme.TextDefault.Size(m.scale), 1),
		Weight:     600,
	}).Fg(semantic.Text.Heading).Pad(ui.Edge{Top: 6 * m.k}), 5, animate)
	s.choiceRow(c, m, locales.Typeface(), 6, animate, func() {
		faces := []struct {
			key            string
			title, caption string
			style          fonts.Style
		}{
			{"face-serif", locales.StyleSerif(), locales.OnboardingSerifCaption(), fonts.Serif},
			{"face-sans", locales.StyleSans(), locales.OnboardingSansCaption(), fonts.Sans},
		}
		for i, f := range faces {
			components.Specimen{
				Key: f.key, Title: f.title, Caption: f.caption, Animate: animate, Seed: float32(20 + i),
				Selected: s.values.Appearance.Typeface == f.style,
				Action: func() {
					s.choose(appsettings.NewAppearanceChange(appsettings.AppearanceChange{Kind: appsettings.SetTypeface, Typeface: f.style}))
				},
			}.View(c, semantic, func() {
				facePreview(c, m, semantic, proseFamily(f.style))
			})
		}
	})
}

// mac chooses the menus: the system's, or the app's own drawn to match.
// Over the choice stands a piece of the field, a group's card of sample
// sheets with the field's own menus on it, to try the menus chosen on.
func (s *State) mac(c *ui.Ctx, semantic theme.Theme, m metrics, animate bool, now time.Time) {
	if s.trial == nil {
		s.trial = shell.NewTrial(now)
	}
	settings := s.settings()
	settings.UIFontSize = m.scale
	s.enter(c, ui.Row(c).W(ui.Pct(1)).PadAll(18*m.k).Justify(ui.AlignCenter).
		Radius(m.radius).Bg(semantic.Surface.Inset).Body(func() {
		s.trial.View(c, semantic, settings, trialWidth*m.k, animate)
	}), 3, animate)
	s.choiceRow(c, m, locales.Menus(), 4, animate, func() {
		kinds := []struct {
			key            string
			title, caption string
			drawn          bool
		}{
			{"menus-native", locales.MenusNative(), locales.OnboardingMenusNativeCaption(), false},
			{"menus-incipit", locales.MenusIncipit(), locales.OnboardingMenusIncipitCaption(), true},
		}
		for i, k := range kinds {
			components.Specimen{
				Key: k.key, Title: k.title, Caption: k.caption, Animate: animate, Seed: float32(30 + i),
				Selected: s.values.Appearance.DrawnMenus == k.drawn,
				Action: func() {
					s.choose(appsettings.NewAppearanceChange(appsettings.AppearanceChange{Kind: appsettings.SetDrawnMenus, Drawn: k.drawn}))
				},
			}.View(c, semantic, func() {
				menuPreview(c, m, semantic, k.drawn)
			})
		}
	})
}

// trialWidth is how wide the trial's card stands, at the default UI size:
// as the field's cards do.
const trialWidth = 300

// summary is what was set, line by line: the notebook and every choice of
// the pages, as chosen or as it stays.
func (s *State) summary() [][2]string {
	pick := func(on bool, yes, no string) string {
		if on {
			return yes
		}
		return no
	}
	themeName := map[appsettings.ThemeChoice]string{appsettings.Starfield: locales.ThemeStarfield(),
		appsettings.Daybreak: locales.ThemeDaybreak(), appsettings.System: locales.ThemeSystem()}
	lines := [][2]string{
		{locales.Notebook(), shortPath(s.root)},
		{locales.OnboardingMarks(), pick(s.option("notation.reveal") == "shown", locales.OnboardingMarksShown(), locales.OnboardingMarksHidden())},
		{locales.OnboardingPairs(), pick(s.option("pairs.autoClose") == true, locales.OnboardingPairsClosed(), locales.OnboardingPairsOpen())},
		{locales.OnboardingSymbols(), pick(s.option("typography.symbols") == true, locales.OnboardingSymbolsOn(), locales.OnboardingSymbolsOff())},
		{locales.Theme(), themeName[s.values.Appearance.Appearance]},
		{locales.Typeface(), pick(s.values.Appearance.Typeface == fonts.Sans, locales.StyleSans(), locales.StyleSerif())},
	}
	if s.Platform.Mac {
		lines = append(lines, [2]string{locales.Menus(), pick(s.values.Appearance.DrawnMenus, locales.MenusIncipit(), locales.MenusNative())})
	}
	return lines
}

// done sums up what was chosen, each line checked, and opens the notebook.
func (s *State) done(c *ui.Ctx, semantic theme.Theme, m metrics, animate bool, now time.Time) {
	if s.failure != "" {
		ui.Col(c).W(ui.Pct(1)).MinW(ui.Px(0)).Gap(4 * m.k).PadAll(12 * m.k).Radius(m.radius).Bg(semantic.Status.Danger.Background).
			Border(ui.Border{Width: 1, Color: semantic.Status.Danger.Border}).Access(ui.Access{Role: input.RoleStatus}).Body(func() {
			ui.Text(c, locales.OnboardingNotebookFailed(), text.Style{
				Family:     theme.UIFontFamily,
				Size:       theme.TextSmall.Size(m.scale),
				LineHeight: theme.TextSmall.LineHeight(m.scale) / max(theme.TextSmall.Size(m.scale), 1),
				Weight:     600,
			}).Fg(semantic.Status.Danger.Foreground).W(ui.Pct(1)).MinW(ui.Px(0))
			components.Label(c, s.failure, theme.TextSmall, semantic.Text.Default).W(ui.Pct(1)).MinW(ui.Px(0))
		})
	}
	lines := s.summary()
	s.enter(c, ui.Col(c).W(ui.Pct(1)).PadXY(28*m.k, 10*m.k).Radius(m.radius).
		Bg(semantic.Surface.Page).Border(ui.Border{Width: 1, Color: semantic.Border.Variant}).Body(func() {
		for i, line := range lines {
			s.summaryLine(c, semantic, m, line, i == len(lines)-1)
		}
	}), 1, animate)
}

// summaryLine is one line of the summary: what was set, and to what.
func (s *State) summaryLine(c *ui.Ctx, semantic theme.Theme, m metrics, line [2]string, last bool) {
	ui.Row(c).W(ui.Pct(1)).Align(ui.AlignStart, ui.AlignCenter).Gap(16*m.k).PadXY(0, 12*m.k).Body(func() {
		components.Label(c, line[0], theme.TextDefault, semantic.Text.Muted).W(ui.Px(170 * m.k)).Shrink(0).MaxLines(1).Truncate(ui.TruncateEnd)
		ui.Text(c, line[1], text.Style{
			Family: theme.ProseFontFamily,
			Size:   15 * m.k,
		}).Fg(semantic.Text.Heading).W(ui.Flex(1)).MinW(ui.Px(0)).MaxLines(2).Truncate(ui.TruncateEnd)
	})
	if !last {
		components.HorizontalDivider(c, semantic, components.FadedDivider)
	}
}

// foot is the way on: the pages as dots along a line, the one shown
// ringed, and Back and Continue, Escape and Return. It stands shown of the
// way up, its buttons growing to their size from a little smaller.
func (s *State) foot(c *ui.Ctx, semantic theme.Theme, m metrics, animate bool, shownCh ui.Channel, shownTarget float32) {
	if s.at == pageWelcome || s.at == pageLost {
		return
	}
	// The cover is not counted, nor what comes before it: the count starts
	// at the first choice.
	pages := s.counted()
	at := slices.Index(pages, s.at)
	count := locales.OnboardingStep(fmt.Sprint(at+1), fmt.Sprint(len(pages)))
	grow := func(key string, el ui.Node) ui.Node {
		if shownTarget < 1 || shownCh.Active(c) {
			el.Bind().Scale(ui.Lerp(c, 0.86, 1, shownCh))
		}
		if animate {
			return el.Animate(ui.Anim{Key: onboardingFLIPKey(key), Props: ui.AnimPos, Spring: footTransition(animate)})
		}
		return el
	}
	row := ui.Row(c).W(ui.Pct(1)).Align(ui.AlignStart, ui.AlignCenter).Gap(16 * m.k).Pad(ui.Edge{Top: 20 * m.k})
	if shownTarget < 1 || shownCh.Active(c) {
		row.Bind().Opacity(shownCh)
	}
	row.Body(func() {
		step := 22 * m.k
		ui.Key(c, "foot-ring-scope", func() {
			ui.Scope(c, func(c *ui.Ctx) {
				track := ui.Box(c).Size(ui.Px(float32(len(pages)-1)*step+16*m.k), ui.Px(24*m.k)).Shrink(0).
					Access(ui.Access{Role: input.RoleImage, Label: count})
				ring := components.SpringChannel(c, "foot-ring", float32(at), components.MotionScene, animate).Observe(c)
				track.Draw(func(p *ui.Canvas, r geom.RectF) {
					cy := float32(r.Y) + float32(r.H)/2
					x0 := float32(r.X) + 8*m.k
					p.FillRect(geom.RectF{X: float64(x0), Y: float64(cy - 0.5), W: float64(step * float32(len(pages)-1)), H: 1}, semantic.Text.Muted.ScaleAlpha(0.3))
					for i := range pages {
						ink, d := semantic.Text.Muted.ScaleAlpha(0.5), 5*m.k
						if i <= at {
							ink, d = semantic.Text.Heading, 6*m.k
						}
						var dot svg.PathBuilder
						dot.Circle(x0+step*float32(i), cy, d/2)
						p.FillPath(svg.WrapPath(dot.Commands()), svg.FillNonZero, ink)
					}
					x := x0 + step*ring
					components.InkRing(p, geom.RectF{X: float64(x - 6*m.k), Y: float64(cy - 6*m.k), W: float64(12 * m.k), H: float64(12 * m.k)},
						semantic.Accent.Foreground, 1.6*m.k, float32(at), 1)
				})
			})
		})
		ui.Text(c, count, text.Style{
			Family:     theme.UIFontFamily,
			Size:       theme.TextSmall.Size(m.scale),
			LineHeight: theme.TextSmall.LineHeight(m.scale) / max(theme.TextSmall.Size(m.scale), 1),
			Features:   "tnum",
		}).Fg(semantic.Text.Muted)
		ui.Box(c).W(ui.Flex(1))
		// The way on comes up with the first page counted, and as its words
		// change, each button grows or shrinks to them.
		grow("back", components.Button{Key: "back", Label: locales.Back(), Style: components.SubtleButton, Disabled: s.finishing, Animate: animate,
			Shortcut: escapeKey(), Action: func() { s.turn(-1) }}.View(c, semantic))
		label := locales.OnboardingContinue()
		if s.at == pageDone {
			if s.finishing {
				label = locales.OnboardingOpening()
			} else {
				label = locales.OnboardingStart()
			}
		}
		grow("continue", components.Button{Key: "continue", Label: label, Style: components.PrimaryButton, Disabled: s.finishing, Animate: animate,
			Shortcut: returnKey(), Action: s.next}.View(c, semantic))
	})
}

// footTransition is how the way on's buttons move as their words change:
// springing to their new width, and to where it puts them.
func footTransition(animate bool) ui.SpringSpec {
	if !animate {
		return ui.SpringSpec{Instant: true}
	}
	return components.Settle(components.MotionPanel)
}

func onboardingFLIPKey(key string) uint64 {
	var h uint64 = 14695981039346656037
	for i := 0; i < len(key); i++ {
		h ^= uint64(key[i])
		h *= 1099511628211
	}
	if h == 0 {
		return 1
	}
	return h
}
