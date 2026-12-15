package shell

import (
	"slices"
	"testing"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo/ui"
)

func TestInlineNameSelectsUnicodeAndEndsOnSubmitEscapeOrBlur(t *testing.T) {
	for _, tt := range []struct {
		name   string
		text   string
		finish func(*ui.Tester) error
		want   nameEditAction
	}{
		{"submit", "新", func(tester *ui.Tester) error { tester.Key(0, ui.KeyEnter); return nil }, nameCommit},
		{"escape", "新", func(tester *ui.Tester) error { tester.Key(0, ui.KeyEscape); return nil }, nameCancel},
		{"blur", "新", func(tester *ui.Tester) error { return tester.Click("Elsewhere") }, nameCommit},
		{"empty", "", func(tester *ui.Tester) error { tester.Key(0, ui.KeyEnter); return nil }, nameCommit},
	} {
		t.Run(tt.name, func(t *testing.T) {
			name := "章节 🚀"
			action := nameContinue
			tester := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Children(func() {
					if action == nameContinue {
						input := ui.TextInputBase(c.Key("name"), &name).Label("Name")
						action = inlineName(input)
					}
					components.Button{Key: "elsewhere", Label: "Elsewhere"}.View(c, theme.DefaultSettings().Semantic())
				})
			}, 300, 100)
			tester.Frame()
			tester.Frame()
			if action != nameContinue {
				t.Fatalf("initial action = %v", action)
			}
			if tt.text == "" {
				tester.Key(0, ui.KeyBackspace)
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
	tester := ui.NewTester(state.View, 1260, 850)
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
	tester.Key(0, ui.KeyEnter)
	tester.Frame()

	if state.field.renaming != "" {
		t.Fatalf("renaming = %q after Enter, want empty", state.field.renaming)
	}
	if !slices.Contains(lib.calls, "rename 3 Chapters") {
		t.Fatalf("expected RenameGroup call for subgroup, got calls: %v", lib.calls)
	}
}
