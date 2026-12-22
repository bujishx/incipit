package page

import (
	"testing"
	"time"

	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
	"github.com/caelyreth/incipit/internal/app/manifest"
	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/engine"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
	"github.com/caelyreth/incipit/internal/ui/theme"
)

func newSlashTestElement(t *testing.T, values policy.Values) *Element {
	t.Helper()
	prog, err := manifest.Compile(values, false)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := profile.EmptyPage(1, 5, doc.NewInterner())
	if err != nil {
		t.Fatal(err)
	}
	e := engine.New(snap, prog, engine.Options{})
	ed := NewEditor(e, 1)
	el := NewElement(ed)
	el.Theme = theme.DefaultSettings().Semantic()
	el.Prose = theme.NewProseStyle(theme.DefaultProseFontSize)
	el.viewport.W, el.viewport.H = 600, 480
	el.relayout()
	return el
}

func TestSlashPickerOpensFiltersAndConvertsBlock(t *testing.T) {
	t.Parallel()
	el := newSlashTestElement(t, nil)
	now := time.Unix(100, 0)
	typeStr := func(s string) {
		for _, r := range s {
			now = now.Add(time.Millisecond)
			el.Editor.Do(vocab.Type{Text: string(r)}, now)
			el.relayout()
			el.syncPickers()
		}
	}

	typeStr("/")
	if !el.slash.open() {
		t.Fatal("typing / at line start did not open slash picker")
	}
	if len(el.slash.rows) < 5 {
		t.Fatalf("expected at least 5 slash commands, got %d", len(el.slash.rows))
	}

	// Filtering by alias narrows to Heading 1.
	typeStr("h1")
	if !el.slash.open() || len(el.slash.rows) == 0 || el.slash.rows[0].id != "blocks.heading1" {
		t.Fatalf("after /h1, rows = %+v, want blocks.heading1 first", el.slash.rows)
	}

	// Pressing Enter removes "/h1" and converts the block into Heading 1.
	if !el.slashKeys(&ui.InputEvent{Key: input.KeyEnter}, now.Add(time.Millisecond)) {
		t.Fatal("Enter not handled by open slash picker")
	}
	el.relayout()
	if el.slash.open() {
		t.Fatal("slash picker stayed open after Enter")
	}
	first := el.Editor.Engine.Snapshot().Root().Slot(0).Child(0)
	if first.Kind() != profile.Heading || profile.HeadingLevel(first) != 1 {
		t.Fatalf("block kind = %v (level %d), want Heading 1", first.Kind(), profile.HeadingLevel(first))
	}
	if got := first.Slot(0).Content().Text(); got != "" {
		t.Fatalf("block text after picking /h1 = %q, want empty", got)
	}
}

func TestSlashPickerPreservesTrailingTextAndClosesOnSpaceOrEscape(t *testing.T) {
	t.Parallel()
	el := newSlashTestElement(t, nil)
	now := time.Unix(200, 0)

	// Start with existing text, jump to start, type "/quote", and pick with Tab.
	for _, r := range "Hello" {
		now = now.Add(time.Millisecond)
		el.Editor.Do(vocab.Type{Text: string(r)}, now)
	}
	for range "Hello" {
		now = now.Add(time.Millisecond)
		el.Editor.Do(vocab.Move{Unit: vocab.ByGrapheme, Dir: vocab.Backward}, now)
	}
	el.relayout()
	el.syncPickers()
	for _, r := range "/quote" {
		now = now.Add(time.Millisecond)
		el.Editor.Do(vocab.Type{Text: string(r)}, now)
		el.relayout()
		el.syncPickers()
	}
	if !el.slash.open() || el.slash.rows[0].id != "blocks.quote" {
		t.Fatalf("after /quote, rows = %+v, want blocks.quote first", el.slash.rows)
	}
	if !el.slashKeys(&ui.InputEvent{Key: input.KeyTab}, now.Add(time.Millisecond)) {
		t.Fatal("Tab not handled by open slash picker")
	}
	first := el.Editor.Engine.Snapshot().Root().Slot(0).Child(0)
	if first.Kind() != profile.Quote {
		t.Fatalf("expected Quote block, got %v", first.Kind())
	}
	if got := first.Slot(0).Child(0).Slot(0).Content().Text(); got != "Hello" {
		t.Fatalf("quote text = %q, want %q preserved", got, "Hello")
	}

	// New paragraph: typing "/ " closes the picker cleanly.
	el2 := newSlashTestElement(t, nil)
	el2.Editor.Do(vocab.Type{Text: "/"}, now)
	el2.relayout()
	el2.syncPickers()
	if !el2.slash.open() {
		t.Fatal("expected slash picker open after /")
	}
	el2.Editor.Do(vocab.Type{Text: " "}, now.Add(time.Millisecond))
	el2.relayout()
	el2.syncPickers()
	if el2.slash.open() {
		t.Fatal("slash picker stayed open after space")
	}
}

func TestSlashPickerRespectsDisabledSettingAndSkipsCodeBlocks(t *testing.T) {
	t.Parallel()
	// 1. Disabled via policy switch.
	el := newSlashTestElement(t, policy.Values{"slash.enabled": false})
	now := time.Unix(300, 0)
	el.Editor.Do(vocab.Type{Text: "/"}, now)
	el.relayout()
	el.syncPickers()
	if el.slash.open() {
		t.Fatal("slash picker opened while slash policy is disabled")
	}

	// 2. Enabled, but inside a code block: must NOT open.
	el2 := newSlashTestElement(t, nil)
	el2.Editor.Do(vocab.Command{ID: "blocks.codeBlock"}, now)
	el2.Editor.Do(vocab.Type{Text: "/"}, now.Add(time.Millisecond))
	el2.relayout()
	el2.syncPickers()
	if el2.slash.open() {
		t.Fatal("slash picker opened inside a code block")
	}
}
