package shell

import (
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

func TestConfirmButtonKeyboardFocusAndEscapeDisarm(t *testing.T) {
	t.Parallel()
	state := New()
	state.Appearance.Motion = false
	semantic := state.Settings.Semantic()

	const key = "confirm-delete"
	const label = "Delete"
	const armedLabel = "Confirm delete"

	fired := 0
	tester := newShellTester(t, func(c *ui.Ctx) {
		_ = state.revState().Get(c)
		now := state.Colors.FrameNow(c)
		state.syncClock(c, now)
		ui.Row(c).Fill().Gap(8).Body(func() {
			ui.Box(c).Focusable().Size(ui.Px(80), ui.Px(28)).
				Access(ui.Access{Role: input.RoleButton, Label: "Before", States: input.AccessFocusable})
			state.confirmButton(c, semantic, key, label, armedLabel, false, func() {
				fired++
			})
			ui.Box(c).Focusable().Size(ui.Px(80), ui.Px(28)).
				Access(ui.Access{Role: input.RoleButton, Label: "After", States: input.AccessFocusable})
		})
	}, 400, 120)
	tester.Frame()

	// Tab to "Before", then Tab onto confirmButton.
	tester.Key(0, input.KeyTab)
	tester.Frame()
	tester.Key(0, input.KeyTab)
	tester.Frame()

	// Pressing Enter while focused arms confirmButton without firing the destructive action.
	tester.Key(0, input.KeyEnter)
	tester.Frame()
	if state.armedKey != key {
		t.Fatalf("Enter on focused confirmButton should arm %q, got armedKey=%q", key, state.armedKey)
	}
	if fired != 0 {
		t.Fatalf("first Enter should only arm, not fire action (fired=%d)", fired)
	}
	if _, ok := tester.Find(armedLabel); !ok {
		t.Fatalf("expected armed label %q to be exposed after arming, texts=%v", armedLabel, tester.Texts())
	}

	// Pressing Escape while focused disarms confirmButton without firing.
	tester.Key(0, input.KeyEscape)
	tester.Frame()
	if state.armedKey != "" {
		t.Fatalf("Escape on focused confirmButton should disarm, got armedKey=%q", state.armedKey)
	}
	if fired != 0 {
		t.Fatalf("Escape should not fire destructive action (fired=%d)", fired)
	}
	if _, ok := tester.Find(label); !ok {
		t.Fatalf("expected label %q to be restored after Escape disarm, texts=%v", label, tester.Texts())
	}

	// Arm with Space, then Tab away to verify blur disarms confirmButton.
	tester.Key(0, input.KeySpace)
	tester.Frame()
	if state.armedKey != key {
		t.Fatalf("Space on focused confirmButton should arm %q, got armedKey=%q", key, state.armedKey)
	}
	tester.Key(0, input.KeyTab)
	tester.Frame()
	if state.armedKey != "" {
		t.Fatalf("Tab blur off confirmButton should disarm, got armedKey=%q", state.armedKey)
	}
	if fired != 0 {
		t.Fatalf("blur should not fire destructive action (fired=%d)", fired)
	}

	// Shift+Tab back onto confirmButton, then arm and confirm with two Enters.
	tester.Key(input.ModShift, input.KeyTab)
	tester.Frame()
	tester.Key(0, input.KeyEnter)
	tester.Frame()
	if state.armedKey != key || fired != 0 {
		t.Fatalf("first Enter after refocus should arm only: armedKey=%q fired=%d", state.armedKey, fired)
	}
	tester.Key(0, input.KeyEnter)
	tester.Frame()
	if state.armedKey != "" || fired != 1 {
		t.Fatalf("second Enter should disarm and invoke action once: armedKey=%q fired=%d", state.armedKey, fired)
	}
}

func TestConfirmButtonOutsidePressAndGlobalEscapeDisarm(t *testing.T) {
	t.Parallel()
	state := New()
	state.Appearance.Motion = false
	semantic := state.Settings.Semantic()

	const key = "confirm-trash"
	const label = "Empty Trash"
	const armedLabel = "Confirm empty"

	fired := 0
	tester := newShellTester(t, func(c *ui.Ctx) {
		_ = state.revState().Get(c)
		now := state.Colors.FrameNow(c)
		state.syncClock(c, now)
		ui.Row(c).Fill().Gap(8).Body(func() {
			state.confirmButton(c, semantic, key, label, armedLabel, false, func() {
				fired++
			})
			ui.Box(c).Focusable().PreserveFocus().Size(ui.Px(100), ui.Px(28)).
				Access(ui.Access{Role: input.RoleButton, Label: "Preserve Sibling", States: input.AccessFocusable})
			ui.Box(c).Focusable().Size(ui.Px(100), ui.Px(28)).
				Access(ui.Access{Role: input.RoleButton, Label: "Other Focusable", States: input.AccessFocusable})
		})
	}, 400, 120)
	tester.Frame()

	// 1. Click to arm, then click a PreserveFocus sibling (which doesn't blur confirmButton).
	if err := tester.Click(label); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if state.armedKey != key {
		t.Fatalf("click should arm %q, got %q", key, state.armedKey)
	}
	if err := tester.Click("Preserve Sibling"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if state.armedKey != "" || fired != 0 {
		t.Fatalf("outside press on PreserveFocus sibling should disarm without firing: armedKey=%q fired=%d", state.armedKey, fired)
	}

	// 2. Arm via state while another widget has focus, then press Escape globally.
	if err := tester.Click("Other Focusable"); err != nil {
		t.Fatal(err)
	}
	state.arm(key)
	state.markDirty()
	tester.Frame()
	if state.armedKey != key {
		t.Fatalf("expected armedKey=%q, got %q", key, state.armedKey)
	}
	tester.Key(0, input.KeyEscape)
	tester.Frame()
	if state.armedKey != "" || fired != 0 {
		t.Fatalf("global Escape should disarm confirmButton without firing: armedKey=%q fired=%d", state.armedKey, fired)
	}
}

func TestShellViewCompletesThemeTransitionAfterViewReopen(t *testing.T) {
	t.Parallel()
	var colors theme.Transition
	starfield := theme.DefaultSettings()
	daybreak := theme.DefaultSettings()
	daybreak.Appearance = theme.Daybreak
	colors.Jump(starfield.Semantic())

	state := New()
	state.Settings = starfield
	state.Colors = &colors

	// First window runs for 5 seconds of uptime, then closes.
	t1 := newShellTester(t, state.View, 900, 600)
	t1.Advance(5 * time.Second)
	t1.Close()

	// Reopened window starts with a fresh ui.View (c.Now() == 0).
	t2 := newShellTester(t, state.View, 900, 600)
	t2.Frame()

	// Retarget theme via unified clock (as showAppearance does), then advance.
	state.Settings = daybreak
	colors.Retarget(daybreak.Semantic(), colors.Now())
	state.markDirty()
	t2.Advance(theme.ThemeTransition / 3)
	if _, moving := colors.At(daybreak, colors.Now()); !moving {
		t.Fatal("expected theme transition to still be animating partway through on reopened shell view")
	}

	t2.Advance(3 * theme.ThemeTransition)
	settle(t2)
	got, moving := colors.At(daybreak, colors.Now())
	if moving || got.Surface.Background != daybreak.Semantic().Surface.Background {
		t.Fatalf("expected reopened shell view to settle on daybreak: moving=%v bg=%v want=%v",
			moving, got.Surface.Background, daybreak.Semantic().Surface.Background)
	}
	if st := t2.tv.IdleStatus(); !st.Idle {
		t.Fatalf("reopened shell view did not settle to idle after theme transition: %+v", st)
	}
}
