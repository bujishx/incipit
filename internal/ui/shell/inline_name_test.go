package shell

import (
	"slices"
	"testing"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch/gfx/text"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

func TestInlineNameSelectsUnicodeAndEndsOnSubmitEscapeOrBlur(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		text   string
		finish func(*shellTester) error
		want   nameEditAction
	}{
		{"submit", "新", func(tester *shellTester) error { tester.Key(0, input.KeyEnter); return nil }, nameCommit},
		{"escape", "新", func(tester *shellTester) error { tester.Key(0, input.KeyEscape); return nil }, nameCancel},
		{"blur", "新", func(tester *shellTester) error { return tester.Click("Elsewhere") }, nameCommit},
		{"empty", "", func(tester *shellTester) error { tester.Key(0, input.KeyEnter); return nil }, nameCommit},
		{"outside-preserve-focus", "新", func(tester *shellTester) error { return tester.Click("Preserve") }, nameCommit},
	} {
		t.Run(tt.name, func(t *testing.T) {
			name := "章节 🚀"
			action := nameContinue
			semantic := theme.DefaultSettings().Semantic()
			tester := newShellTester(t, func(c *ui.Ctx) {
				ui.Col(c).Body(func() {
					if action == nameContinue {
						_, action = inlineNameInput(c, semantic, "name", &name, text.Style{Size: 14}, semantic.Text.Default, "Name", true)
					}
					components.Button{Key: "elsewhere", Label: "Elsewhere"}.View(c, semantic)
					ui.Box(c).Size(ui.Px(80), ui.Px(24)).PreserveFocus().
						Access(ui.Access{Role: input.RoleButton, Label: "Preserve", Actions: input.ActionPress})
				})
			}, 300, 100)
			tester.Frame()
			tester.Frame()
			if action != nameContinue {
				t.Fatalf("initial action = %v", action)
			}
			if tt.text == "" {
				tester.Key(0, input.KeyBackspace)
			} else {
				tester.Type(tt.text)
			}
			tester.Frame()
			if name != tt.text {
				t.Fatalf("initial Unicode name was not fully selected: %q", name)
			}
			if err := tt.finish(tester); err != nil {
				t.Fatal(err)
			}
			tester.Frame()
			if action != tt.want {
				t.Fatalf("action = %v, want %v", action, tt.want)
			}
		})
	}
}

func TestSubgroupRowEntersInlineRenameAndCommits(t *testing.T) {
	state, lib := nestedGroupState()
	lib.desk = state
	state.ShowField()
	tester := newShellTester(t, state.View, 1260, 850)
	settle(tester)

	if _, ok := tester.Find("Arc"); !ok {
		t.Fatal("subgroup row 'Arc' not rendered inside parent block")
	}
	state.startRename("3")
	tester.Frame()
	tester.Frame()

	if _, ok := tester.Find(locales.GroupName()); !ok {
		t.Fatal("subgroup row did not enter inline rename edit mode")
	}
	tester.Type("Chapters")
	tester.Frame()
	tester.Key(0, input.KeyEnter)
	tester.Frame()

	if state.field.renaming != "" {
		t.Fatalf("renaming = %q after Enter, want empty", state.field.renaming)
	}
	if !slices.Contains(lib.calls, "rename 3 Chapters") {
		t.Fatalf("expected RenameGroup call for subgroup, got calls: %v", lib.calls)
	}
}
