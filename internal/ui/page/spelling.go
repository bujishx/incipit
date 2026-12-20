package page

import (
	"strings"

	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
	"github.com/caelyreth/incipit/internal/ui/components"
)

// The page's menu offers corrections over a word the spelling policy
// marks, first, as the system's menus do: the host's guesses for the word
// the page presents in the misspelled group at the caret, a secondary
// click having put the caret there. Choosing one asks the rules to write
// it (profile.CorrectSpelling).

// guessesShown is how many corrections the menu offers at most.
const guessesShown = 5

// guessed is the misspelled range and line context the menu last asked
// guesses for, and its guesses, so a menu standing open asks once.
type guessed struct {
	text    string
	from    int
	to      int
	guesses []string
}

// misspelledSpan is the misspelled word holding the caret and its
// surrounding line context as (text, from, to) bytes, or ok=false.
func (el *Element) misspelledSpan() (text string, from, to int, ok bool) {
	ed := el.Editor
	sel := ed.Selection()
	if ed.layout == nil || sel.Kind != doc.SelectText || !sel.IsCollapsed() {
		return "", 0, 0, false
	}
	slot, start, word, found := ed.layout.runAt(sel.Head, profile.GroupMisspelled)
	if !found || word == "" {
		return "", 0, 0, false
	}
	end := start + len(word)
	if n, exists := ed.Engine.Snapshot().Node(slot.Node); exists && slot.Slot < n.NumSlots() && n.Slot(slot.Slot).IsInline() {
		flat := n.Slot(slot.Slot).Content().Flat()
		if start >= 0 && end <= len(flat) {
			lineFrom, lineTo := vocab.LineAround(flat, start, end)
			lineText := strings.ReplaceAll(flat[lineFrom:lineTo], string(doc.NodeByte), " ")
			return lineText, start - lineFrom, end - lineFrom, true
		}
	}
	return word, 0, len(word), true
}

// guessItems puts the corrections for the misspelled word at the caret
// in the menu, each writing itself over the word; it reports whether it
// put any.
func (el *Element) guessItems(m *components.Menu) bool {
	if el.Editor.Guesses == nil {
		return false
	}
	text, from, to, ok := el.misspelledSpan()
	if !ok {
		return false
	}
	if el.guessed.text != text || el.guessed.from != from || el.guessed.to != to {
		guesses := el.Editor.Guesses(text, from, to)
		el.guessed = guessed{text: text, from: from, to: to, guesses: guesses[:min(len(guesses), guessesShown)]}
	}
	for _, g := range el.guessed.guesses {
		guess := g
		m.Item(guess, func() {
			el.run(profile.CorrectSpelling{Word: guess}, el.Editor.now())
		})
	}
	return len(el.guessed.guesses) > 0
}
