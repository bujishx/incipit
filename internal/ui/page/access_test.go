package page

import (
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/editor/vocab"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

// Assistive technology sees the page's units with their semantic roles,
// names and values, while the text field remains the editing surface.
func TestAccessibilityExposesPageUnits(t *testing.T) {
	t.Parallel()
	el := newElement(t)
	typeText(el, "## Title")
	el.Editor.Do(vocab.Break{}, time.Unix(100, 0))
	typeText(el, "Body 😀")
	tester := newTester(t, func(c *ui.Ctx) { el.View(c) }, 900, 600)
	tester.Frame()
	// Units are described only for assistive technology.
	if _, ok := tester.AccessByRole(input.RoleHeading, "Title"); ok {
		t.Fatal("With no assistive technology, no unit should be described.")
	}
	tester.UseScreenReader()
	tester.Frame()

	field, ok := tester.AccessByRole(input.RoleTextField, "Page")
	if !ok || field.Value != "Body 😀" {
		t.Fatalf("page field = %+v, %v", field, ok)
	}
	heading, ok := tester.AccessByRole(input.RoleHeading, "Title")
	if !ok || heading.Level != 2 || heading.Value != "Title" {
		t.Fatalf("heading = %+v, %v", heading, ok)
	}
	body, ok := tester.AccessByRole(input.RoleText, "Body 😀")
	if !ok || body.Value != "Body 😀" {
		t.Fatalf("body = %+v, %v", body, ok)
	}
}

func TestPageContextMenuWrapperIsNotFocusable(t *testing.T) {
	t.Parallel()
	el := newElement(t)
	typeText(el, "Hello")
	tester := newTester(t, func(c *ui.Ctx) { el.View(c) }, 900, 600)
	tester.Frame()

	tree := tester.AccessTree()
	if tree == nil {
		t.Fatal("AccessTree is nil")
	}
	var textFields, focusableGroups int
	for _, n := range tree.Nodes {
		if n.Role == input.RoleTextField && n.Label == "Page" && n.States&input.AccessFocusable != 0 {
			textFields++
		}
		if n.Role == input.RoleGroup && n.Label == "Page" && n.States&input.AccessFocusable != 0 {
			focusableGroups++
		}
	}
	if textFields != 1 {
		t.Fatalf("focusable RoleTextField count = %d, want 1", textFields)
	}
	if focusableGroups != 0 {
		t.Fatalf("spurious focusable RoleGroup context-menu wrapper count = %d, want 0", focusableGroups)
	}

	// Tabbing into the page must focus the editor RoleTextField directly, not a wrapper.
	tester.Key(0, input.KeyTab)
	tester.Frame()
	if !el.wasFocused {
		t.Fatal("Tab did not focus the editor RoleTextField directly")
	}
}

// A feedback pulse sweeps forward from the starts of its lines or
// backward from their ends; reduced motion shows it whole.
