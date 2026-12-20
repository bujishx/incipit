package shell

import (
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

// Ambient cards are a few quiet cards the field shows when nothing is
// asked (field-and-desk.md §4.4.1), as A New Notebook. They answer only
// an empty query, stand after everything else, are never more than
// ambientMost, and each says itself whether it shows, turned off or with
// nothing to say.

// ambient is one kind of ambient card.
type ambient interface {
	// id names the card among the field's.
	id() string
	// shows reports whether the card stands in the field now.
	shows(s *State) bool
	// card is the card, as it stands now.
	card(s *State) cardKind
}

// ambients are the ambient cards, in the order they are offered.
var ambients = []ambient{firstRun{}}

// ambientMost is how many ambient cards stand at once.
const ambientMost = 2

type ambientSource struct{}

func (ambientSource) answer(s *State, text string, f *found) {
	if text != "" || s.field.words != "" {
		return
	}
	shown := 0
	for _, a := range ambients {
		if shown == ambientMost {
			return
		}
		if a.shows(s) {
			f.add("ambient:"+a.id(), tierAmbient, a.card(s))
			shown++
		}
	}
}

// note is an ambient card's face: a head saying what it is, then a few
// lines, none of which is pressed.
type note struct {
	icon  components.IconName
	title string
	lines []noteLine
}

// noteLine is one line of a note, and the key it tells of, if any. A
// line with run is a button that runs it.
type noteLine struct {
	text string
	keys []string
	run  func()
}

func (n note) shape(_ *State, _ *ui.Ctx, m blockMetrics) shape {
	rows := make([]row, len(n.lines))
	for i := range n.lines {
		rows[i] = row{line: &n.lines[i], h: m.groupRow}
	}
	return stack(rows, m)
}

func (note) rows() []string { return nil }

func (note) ground() bool { return true }

// A note with a button is drawn anew each frame, for its hover.
func (n note) drawsLive(*State) bool {
	for _, l := range n.lines {
		if l.run != nil {
			return true
		}
	}
	return false
}

func (n note) view(_ *State, c *ui.Ctx, semantic theme.Theme, box ui.Handle, _ stageFrame, sh shape, _ bool, m blockMetrics, animate bool) {
	box.Gap(m.headGap).Body(func() {
		cardHead(c, semantic, n.icon, n.title, m)
		cardRows(c, sh, m, func(r row) {
			if r.line == nil {
				moreLabel(c, semantic, sh.more, r.h, m)
				return
			}
			drawLine := func(ink ui.Color, line ui.Handle) {
				line.H(ui.Px(r.h)).W(ui.Pct(1)).PadXY(rowPad(m.scale), 0).Gap(8*m.k).
					Align(ui.AlignStart, ui.AlignCenter).Body(func() {
					components.CenteredLabel(c, r.line.text, theme.TextSmall, ink).W(ui.Flex(1)).MinW(ui.Px(0))
					if len(r.line.keys) > 0 {
						components.Keycaps(c, components.KeycapStyle(semantic, m.scale, true), r.line.keys, "").Shrink(0)
					}
				})
			}
			if run := r.line.run; run != nil {
				ui.Key(c, r.line.text, func() {
					btn := ui.Row(c).
						Cursor(input.CursorDefault).
						Access(ui.Access{Role: input.RoleButton, Label: r.line.text, Actions: input.ActionPress}).
						OnClick(func(*ui.InputEvent) { run() }).
						Radius(6 * m.k).
						Interactive(ui.Interactive{
							Hover:  ui.Style{}.Bg(semantic.GhostElement.Hover),
							Spring: components.HoverInSpring(animate),
						})
					drawLine(semantic.Text.Default, btn)
				})
				return
			}
			drawLine(semantic.Text.Muted, ui.Row(c))
		})
	})
}

// firstRun says how to begin, while nothing in the notebook is written:
// gone with its first word, back only were every word let go.
type firstRun struct{}

func (firstRun) id() string { return "first-run" }

func (firstRun) shows(s *State) bool {
	for _, place := range []Place{{Kind: PlaceAll}, {Kind: PlaceTrash}} {
		for _, sh := range s.Library.Sheets(place) {
			if sh.Words > 0 {
				return false
			}
		}
	}
	return true
}

func (firstRun) card(s *State) cardKind {
	return note{icon: components.IconPencilSpark, title: locales.ANewNotebook(), lines: []noteLine{
		{text: locales.TypeToFind()},
		{text: locales.WriteANewSheet(), keys: s.commandKeys("page.new")},
		{text: locales.DragToFile()},
	}}
}

// commandKeys are the caps of the key command id runs on, if it has one.
func (s *State) commandKeys(id string) []string {
	if s.Commands == nil {
		return nil
	}
	for _, cmd := range s.Commands() {
		if cmd.ID == id {
			return cmd.Keys
		}
	}
	return nil
}

// nothingFound answers a search that finds nothing: a quiet card under
// the pill saying so and what was asked, with Clear Search to press
// (field-and-desk.md §4.7.7). It stands after every source, alone.
type nothingFound struct{}

func (nothingFound) answer(s *State, _ string, f *found) {
	if s.field.words == "" || len(f.cards) > 0 {
		return
	}
	f.add("nothing-found", tierAmbient, note{icon: components.IconSearch, title: locales.NothingFound(), lines: []noteLine{
		{text: locales.NothingHolds(s.field.words)},
		{text: locales.ClearSearch(), keys: s.commandKeys(VerbHome), run: s.goHome},
	}})
}
