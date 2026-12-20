package shell

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/text/query"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

// The settings are a source of the field (field-and-desk.md §4.4.1). At
// $settings alone, each category stands as a block listing its sections,
// each with what it is for, as a group lists its sheets. A section pressed
// opens its category ($in:<Category>): every section of it live, the one
// pressed first and those after it following, the field's columns
// widening so live controls stand beside their labels. Words written with $settings narrow straight to
// matching live section cards. There is no settings window.

// AppSettings is the app's settings as the field shows them.
type AppSettings interface {
	// Sections are the sections find finds, in order.
	Sections(find SettingsFind) []SettingsSection
	// SectionView draws the section id as find finds it, as wide as the
	// card it is drawn in.
	SectionView(c *ui.Ctx, semantic theme.Theme, id string, find SettingsFind)
	// Away is told the field shows no settings, so that nothing in them,
	// as a shortcut being recorded, goes on unseen.
	Away()
	// KeyName is the $key value a key pressed names, spelled as the Keymap
	// spells the actions' keys; false for a key that names none.
	KeyName(mods input.Modifiers, key input.Key) (string, bool)
	// Pressing is told whether the pill takes the keys pressed as $key's
	// value, for the menu to stand its keys down meanwhile, so a chord it
	// holds, as ⌘N, reaches the pill.
	Pressing(on bool)
}

// SettingsFind is what the query asks of the settings: the words written,
// and the shortcut a $key condition names, spelled as the Keymap spells
// it.
type SettingsFind struct {
	Words, Key string
}

// SettingsSection is a section of the settings, as the field finds it:
// Category names its category in the query ($in:Keymap) in every
// language, and CategoryTitle in the one the app shows.
type SettingsSection struct {
	ID, Category, CategoryTitle, Title, Description string
}

// sectionCategoryTitle is the title of sec's category, its name where it
// has none.
func sectionCategoryTitle(sec SettingsSection) string {
	if sec.CategoryTitle != "" {
		return sec.CategoryTitle
	}
	return sectionCategory(sec)
}

// settingsCategoryTitle is the title of the category the query names
// category, its name where no section is of it.
func (s *State) settingsCategoryTitle(category string) string {
	if s.AppSettings == nil {
		return category
	}
	for _, sec := range s.AppSettings.Sections(SettingsFind{}) {
		if strings.EqualFold(sectionCategory(sec), category) {
			return sectionCategoryTitle(sec)
		}
	}
	return category
}

func sectionCategory(sec SettingsSection) string {
	if sec.Category != "" {
		return sec.Category
	}
	cat, _, _ := strings.Cut(sec.ID, "/")
	return cat
}

func settingsCategoryIcon(category string) components.IconName {
	switch strings.ToLower(category) {
	case "appearance":
		return components.IconName("palette")
	case "editor":
		return components.IconName("pen-line")
	case "notebook":
		return components.IconFolder
	case "updates":
		return components.IconRefresh
	case "keymap":
		return components.IconKeyboard
	default:
		return components.IconSettings
	}
}

// inSettings reports whether the query hands the field to the settings.
func inSettings(text string) bool {
	return slices.ContainsFunc(query.Conditions(query.Parse(text)), func(c query.Condition) bool {
		return c.Key.Name == "settings"
	})
}

// InSettings reports whether the field shows the settings.
func (s *State) InSettings() bool {
	return slices.ContainsFunc(s.field.conditions, func(text string) bool { return conditionKey(text) == "settings" })
}

// InUpdates reports whether the field currently shows a live Updates settings
// section card (not the desk, the top-level Settings overview, or another
// section).
func (s *State) InUpdates() bool {
	if s.OnDesk() || s.modeFor(s.wholeQuery()) != modeSettings {
		return false
	}
	scope, find := s.settingsScope(s.wholeQuery())
	if scope == "" && find == (SettingsFind{}) {
		return false
	}
	if scope != "" && !strings.EqualFold(scope, appsettings.Updates.Key()) {
		return false
	}
	if s.AppSettings == nil {
		return false
	}
	for _, sec := range s.AppSettings.Sections(find) {
		if strings.EqualFold(sectionCategory(sec), appsettings.Updates.Key()) {
			return true
		}
	}
	return false
}

// settingsScope returns the settings category ($in) text narrows to, and
// what it asks of them: its words, and the shortcut its $key names.
func (s *State) settingsScope(text string) (scope string, find SettingsFind) {
	conds, rest := splitQuery(text)
	for _, c := range conds {
		cond, ok := condition(c)
		if !ok || cond.Not {
			continue
		}
		switch cond.Key.Name {
		case "in":
			scope = cond.Value
		case "key":
			find.Key = cond.Value
		}
	}
	find.Words = strings.TrimSpace(rest)
	return scope, find
}

// settingsLive reports whether the field currently shows live settings
// section cards rather than top-level category blocks.
func (s *State) settingsLive() bool {
	if s.modeFor(s.wholeQuery()) != modeSettings {
		return false
	}
	scope, find := s.settingsScope(s.wholeQuery())
	return scope != "" || find != (SettingsFind{})
}

// intoSettings narrows the settings query to a category, the section lead
// brought into view in it.
func (s *State) intoSettings(category, lead string, from stageRect) {
	// The sections keep their order: the one pressed is brought into view
	// and marked as it arrives, as anything brought to the field is.
	if lead != "" {
		s.arrive("settings:" + lead)
	}
	s.narrow((&query.Condition{Key: mustKey("in"), Value: category}).String(), from)
}

// ShowSettings brings the field up on the settings, its pill taking the
// keys to find one; shown already, the field goes back to what it showed
// before them.
func (s *State) ShowSettings() {
	if s.InSettings() && !s.OnDesk() && s.leave("settings") {
		return
	}
	if s.InSettings() && !s.OnDesk() {
		s.field.conditions = slices.DeleteFunc(slices.Clone(s.field.conditions), func(c string) bool {
			k := conditionKey(c)
			return k == "settings" || k == "in"
		})
		s.setWords("")
		s.field.next = change{depth: stageUp}
		return
	}
	s.FindSettings("")
}

// FindSettings brings the field up on the settings the words find, its
// pill taking the keys.
func (s *State) FindSettings(words string) {
	s.ShowField()
	s.field.conditions = []string{(&query.Condition{Key: mustKey("settings")}).String()}
	s.setWords(words)
	s.field.next = change{depth: stageDown}
	s.field.focus = true
}

func (s *State) leaveSettings() {
	if s.AppSettings == nil {
		return
	}
	if s.field.pressing {
		s.field.pressing = false
		s.AppSettings.Pressing(false)
	}
	s.AppSettings.Away()
}

type settingsSource struct{}

func (settingsSource) answer(s *State, text string, f *found) {
	if s.AppSettings == nil {
		return
	}
	if s.modeFor(text) != modeSettings {
		s.AppSettings.Away()
		return
	}
	scope, find := s.settingsScope(text)
	if scope == "" && find == (SettingsFind{}) {
		// The top: each category listing its sections, as groups do.
		var order []string
		byCat := map[string][]SettingsSection{}
		for _, sec := range s.AppSettings.Sections(SettingsFind{}) {
			cat := sectionCategory(sec)
			if _, ok := byCat[cat]; !ok {
				order = append(order, cat)
			}
			byCat[cat] = append(byCat[cat], sec)
		}
		for _, cat := range order {
			f.add("settings-cat:"+cat, tierResult, settingsCategoryCard{category: cat, title: sectionCategoryTitle(byCat[cat][0]), sections: byCat[cat]})
		}
		return
	}
	var found []SettingsSection
	for _, sec := range s.AppSettings.Sections(find) {
		if scope == "" || strings.EqualFold(sectionCategory(sec), scope) {
			found = append(found, sec)
		}
	}
	for _, sec := range found {
		f.add("settings:"+sec.ID, tierResult, settingsCard{id: sec.ID, find: find})
	}
}

// settingsCategoryCard is a category block listing its settings sections as
// rows, like a group block lists its sheets.
type settingsCategoryCard struct {
	category, title string
	sections        []SettingsSection
}

// categorySectionsShown is how many sections a category's block lists
// before the row that opens the rest: enough to say what it holds, few
// enough that a long category does not stand over the field.
const categorySectionsShown = 6

func (sc settingsCategoryCard) shape(_ *State, _ *ui.Ctx, m blockMetrics) shape {
	rows := make([]row, len(sc.sections))
	for i, sec := range sc.sections {
		rows[i] = row{setting: &sc.sections[i], h: sectionRowHeight(sec, m)}
	}
	return stackUpTo(rows, categorySectionsShown, m)
}

// sectionRowHeight is how tall a section's row stands: its title, and its
// description under it on a line where it has one.
func sectionRowHeight(sec SettingsSection, m blockMetrics) float32 {
	if sec.Description == "" {
		return m.groupRow
	}
	return 2*rowPad(m.scale) + theme.TextSmall.LineHeight(m.scale) + rowGap(m.scale) + theme.TextXSmall.LineHeight(m.scale)
}

func (sc settingsCategoryCard) rows() []string {
	ids := make([]string, len(sc.sections))
	for i, sec := range sc.sections {
		ids[i] = "settings-sec:" + sec.ID
	}
	return ids
}

func (settingsCategoryCard) ground() bool { return true }

func (settingsCategoryCard) drawsLive(*State) bool { return false }

func (sc settingsCategoryCard) view(s *State, c *ui.Ctx, semantic theme.Theme, box ui.Handle, fr stageFrame, sh shape, _ bool, m blockMetrics, animate bool) {
	box.Gap(m.headGap).Body(func() {
		s.settingsCategoryHead(c, semantic, sc, fr, m, animate)
		cardRows(c, sh, m, func(r row) {
			if r.setting != nil {
				s.settingsSectionRow(c, semantic, *r.setting, r.h, fr, m, animate)
				return
			}
			s.settingsMoreRow(c, semantic, sc.category, sh.more, fr, m, animate)
		})
	})
}

func (s *State) settingsCategoryHead(c *ui.Ctx, semantic theme.Theme, sc settingsCategoryCard, fr stageFrame, m blockMetrics, animate bool) {
	ui.Row(c).H(ui.Px(m.head)).W(ui.Pct(1)).Align(ui.AlignStart, ui.AlignCenter).Gap(4 * m.k).Shrink(0).Body(func() {
		head := ui.Row(c).W(ui.Flex(1)).MinW(ui.Px(0)).H(ui.Pct(1)).PadXY(8*m.k, 0).Gap(8*m.k).
			Align(ui.AlignStart, ui.AlignCenter).Radius(8*m.k).PreserveFocus().Cursor(input.CursorPointer).
			Access(ui.Access{Role: input.RoleButton, Label: sc.title, Actions: input.ActionPress}).
			OnClick(func(*ui.InputEvent) { s.intoSettings(sc.category, "", fr.Rect) }).
			Bg(semantic.GhostElement.Background).
			Interactive(ui.Interactive{
				Hover:  ui.Style{}.Bg(semantic.GhostElement.Hover),
				Spring: components.HoverInSpring(animate),
			})
		head.Body(func() {
			components.Icon(c, settingsCategoryIcon(sc.category).SVG(), 15*m.k, semantic.Icon.Muted).Shrink(0)
			components.BaselineRow(c).W(ui.Flex(1)).MinW(ui.Px(0)).Gap(8 * m.k).Body(func() {
				components.Label(c, sc.title, theme.TextDefault, semantic.Text.Heading).W(ui.Flex(1)).MinW(ui.Px(0)).MaxLines(1)
				components.TabularLabel(c, thousands(len(sc.sections)), theme.TextXSmall, semantic.Text.Muted).
					MaxLines(1).Shrink(0)
			})
		})
	})
}

func (s *State) settingsSectionRow(c *ui.Ctx, semantic theme.Theme, sec SettingsSection, h float32, fr stageFrame, m blockMetrics, animate bool) {
	id := "settings-sec:" + sec.ID
	ui.Key(c, id, func() {
		btn := ui.Row(c).W(ui.Pct(1)).H(ui.Px(h)).PadXY(rowPad(m.scale), 0).
			Gap(8*m.k).Align(ui.AlignStart, ui.AlignCenter).Radius(theme.DefaultControls.Scaled(m.scale).Radius).
			PreserveFocus().Cursor(input.CursorPointer).
			Access(ui.Access{Role: input.RoleButton, Label: sec.Title, Actions: input.ActionPress}).
			OnClick(func(*ui.InputEvent) { s.intoSettings(sectionCategory(sec), sec.ID, fr.Rect) })
		s.rowFill(c, semantic, btn, id, animate)
		btn.Body(func() {
			ui.Col(c).W(ui.Flex(1)).MinW(ui.Px(0)).Gap(rowGap(m.scale)).Body(func() {
				components.Label(c, sec.Title, theme.TextSmall, semantic.Text.Default).MaxLines(1)
				if sec.Description != "" {
					components.Label(c, sectionLine(sec.Description), theme.TextXSmall, semantic.Text.Muted).MaxLines(1)
				}
			})
			components.Icon(c, components.IconChevronRight.SVG(), 12*m.k, semantic.Icon.Muted).Shrink(0)
		})
	})
}

func (s *State) settingsMoreRow(c *ui.Ctx, semantic theme.Theme, category string, more int, fr stageFrame, m blockMetrics, animate bool) {
	label := locales.More(thousands(more))
	btn := ui.Row(c).W(ui.Pct(1)).H(ui.Px(m.groupRow)).PadXY(rowPad(m.scale), 0).
		Align(ui.AlignStart, ui.AlignCenter).Radius(theme.DefaultControls.Scaled(m.scale).Radius).
		PreserveFocus().Cursor(input.CursorPointer).
		Access(ui.Access{Role: input.RoleButton, Label: label, Actions: input.ActionPress}).
		OnClick(func(*ui.InputEvent) { s.intoSettings(category, "", fr.Rect) })
	s.rowFill(c, semantic, btn, "", animate)
	btn.Body(func() {
		components.TabularCenteredLabel(c, label, theme.TextXSmall, semantic.Text.Muted)
	})
}

// settingsCard is a section of the settings: drawn live, as its controls
// take the pointer and the keys, and as tall as it was last laid out.
type settingsCard struct {
	id   string
	find SettingsFind
}

func (sc settingsCard) shape(s *State, c *ui.Ctx, m blockMetrics) shape {
	h, ok := s.field.measured[sc.id]
	if !ok {
		h = 240 * m.k
	}
	return shape{size: stageSize{W: m.col + 2*m.pad, H: h + 2*m.pad}}
}

func (settingsCard) rows() []string { return nil }

// ground: a section draws its own, as a title over a card of its rows.
func (settingsCard) ground() bool { return false }

func (settingsCard) drawsLive(*State) bool { return true }

func (sc settingsCard) view(s *State, c *ui.Ctx, semantic theme.Theme, box ui.Handle, fr stageFrame, sh shape, current bool, m blockMetrics, animate bool) {
	// Pressed in its category's card, it is marked a moment as it arrives
	// where it always stands.
	if a := s.arrivalAt(fr.ID, s.frameNow(c)); a > 0 {
		box = box.Bg(semantic.Accent.Tint.ScaleAlpha(a))
	}
	box.Body(func() {
		content := ui.Col(c).W(ui.Pct(1)).Shrink(0)
		// It is as tall as it lays itself out; a change, as a fold
		// opening, lays the field out again around it.
		content.OnLayout(func(b, _ geom.RectF) {
			h := float32(b.H)
			if h > 0 && current && abs32(h-s.field.measured[sc.id]) > 0.5 {
				if s.field.measured == nil {
					s.field.measured = map[string]float32{}
				}
				s.field.measured[sc.id] = h
				s.field.measures++
				if !s.field.holding {
					s.field.settled = true
				}
				s.markRelayout()
			}
		})
		content.Body(func() { s.AppSettings.SectionView(c, semantic, sc.id, sc.find) })
	})
}

// settingsButton puts the settings in the field, or takes them away, a
// round button size wide, filled while they are shown.
func (s *State) settingsButton(c *ui.Ctx, semantic theme.Theme, size float32, animate bool) ui.Handle {
	shown := s.InSettings()
	label := map[bool]string{true: locales.HideSettings(), false: locales.ShowSettings()}[shown]
	wrap := ui.Box(c).Size(ui.Px(size), ui.Px(size))
	wrap.Body(func() {
		components.AttachContextMenu(c, semantic, label, func(m *components.Menu) {
			s.verbItem(m, "app.settings", locales.Settings(), components.IconSettings, true, s.ShowSettings)
			s.verbItem(m, "app.shortcuts", locales.KeyboardShortcuts(), components.IconKeyboard, true, s.ShowShortcuts)
		}, func(c *ui.Ctx, h ui.Handle) {
			btn := laneCircleButton(c, semantic, "settings", components.IconSettings, label, locales.Settings(), s.binding("app.settings"), shown, size, animate, s.ShowSettings)
			h.Fill().Body(func() {
				btn.Fill()
			})
		}, passiveContextMenuOpts())
	})
	return wrap
}

func abs32(x float32) float32 { return max(x, -x) }

// ShowShortcuts brings the field up on the keymap's settings: every
// command and its key, where each is changed.
func (s *State) ShowShortcuts() {
	s.FindSettings("")
	s.intoSettings(appsettings.Keymap.Key(), "", stageRect{})
}

// ShowUpdates brings the field up directly on the updates settings section.
func (s *State) ShowUpdates() {
	s.FindSettings("")
	s.intoSettings(appsettings.Updates.Key(), "", stageRect{})
}

// sectionLine is what a section's row says of it under its title: its
// description's first clause, which reads whole on a line where the rest
// would be cut off, begun as a sentence is.
func sectionLine(desc string) string {
	line := desc
	for _, stop := range []string{". ", ": ", "; ", " — ", "。", "：", "；"} {
		if i := strings.Index(line, stop); i > 0 {
			line = line[:i]
		}
	}
	line = strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(line), "."), "。")
	if r, size := utf8.DecodeRuneInString(line); size > 0 {
		line = string(unicode.ToUpper(r)) + line[size:]
	}
	return line
}
