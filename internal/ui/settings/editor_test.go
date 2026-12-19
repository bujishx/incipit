package settings

import (
	"bytes"
	"testing"
	"time"

	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

// The Editor page is the program's catalog: turning a policy off is a
// policy value, and folds its options away.
func TestEditorPageTurnsAPolicyOff(t *testing.T) {
	t.Parallel()
	product := appsettings.DefaultState()
	state := New()
	state.Data = product.Data()
	state.Apply = func(change appsettings.Change) {
		if _, err := product.Apply(change); err != nil {
			t.Fatal(err)
		}
		state.Data = product.Data()
	}
	tester := newTester(t, state.cards(appsettings.Editor), 600, 1400)
	tester.Frame()
	tester.Advance(2600 * time.Millisecond)
	for _, text := range []string{"Markdown", "Notation", "Asterisks for emphasis", "Mark notation"} {
		if !tester.HasText(text) {
			t.Fatalf("no %q in %#v", text, tester.Texts())
		}
	}
	toggle, ok := tester.AccessByRole(input.RoleSwitch, "Markdown")
	if !ok {
		t.Fatal("no Markdown switch")
	}
	tester.ClickAt(float32(toggle.Bounds.X+toggle.Bounds.W/2), float32(toggle.Bounds.Y+toggle.Bounds.H/2))
	tester.Frame()
	tester.Advance(time.Second)
	if product.Policy["markdown.enabled"] != false {
		t.Fatalf("policy values %v", product.Policy)
	}
	if !tester.HasText("Turn on to adjust 10 options.") {
		t.Fatalf("texts %#v", tester.Texts())
	}
}

func TestEditorPageOffersNearbyContentSelection(test *testing.T) {
	test.Parallel()
	product := appsettings.DefaultState()
	state := New()
	state.Query = "Select nearby content from spaces"
	state.Data = product.Data()
	state.Apply = func(change appsettings.Change) {
		if _, err := product.Apply(change); err != nil {
			test.Fatal(err)
		}
		state.Data = product.Data()
	}
	tester := newTester(test, state.cards(appsettings.Editor), 600, 800)
	tester.Frame()
	tester.Advance(time.Second)
	toggle, ok := tester.AccessByRole(input.RoleSwitch, state.Query)
	if !ok {
		test.Fatal("no nearby-content switch")
	}
	before := product.Program
	tester.ClickAt(float32(toggle.Bounds.X+toggle.Bounds.W/2), float32(toggle.Bounds.Y+toggle.Bounds.H/2))
	tester.Frame()
	if product.Policy["words.nearbyContent"] != true || product.Program == before {
		test.Fatal("the nearby-content switch did not recompile the words policy")
	}
}

func TestShowcaseStageCaretAdvancesWithClock(t *testing.T) {
	t.Parallel()
	product := appsettings.DefaultState()
	st := New()
	st.Data = product.Data()
	var card appsettings.Policy
	for _, c := range st.Data.Policies {
		if c.Showcase != nil {
			card = c
			break
		}
	}
	if card.Showcase == nil {
		t.Fatal("expected at least one policy showcase")
	}

	tester := newTester(t, func(c *ui.Ctx) {
		ShowcaseStage{
			Key:     "test-showcase",
			Script:  *card.Showcase,
			Policy:  card.ID,
			Values:  st.Data.PolicyValues,
			Animate: true,
			Prose:   theme.NewProseStyle(15),
			Theme:   theme.DefaultSettings().Semantic(),
			Height:  120,
			Padding: 16,
			Radius:  8,
		}.View(c)
	}, 420, 160)

	tester.Frame()
	firstImg := tester.tv.Screenshot()
	changed := false
	for range 25 {
		tester.Advance(40 * time.Millisecond)
		tester.Frame()
		curImg := tester.tv.Screenshot()
		if !bytes.Equal(firstImg.Pix, curImg.Pix) {
			changed = true
			break
		}
	}
	if !changed {
		t.Fatal("expected ShowcaseStage still page pixels/caret to advance over time instead of freezing at start")
	}
}
