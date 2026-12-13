package onboarding

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/app/fonts"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
	"github.com/ekesti/etch/ui/uitest"
)

type onboardingRect struct {
	X, Y, W, H float32
}

type onboardingTester struct {
	tv  *uitest.TestView
	rev *ui.State[uint64]
}

func newOnboardingTester(t *testing.T, build func(*ui.Ctx), still bool) *onboardingTester {
	t.Helper()
	rev := ui.NewState[uint64](0)
	tv, err := uitest.NewTestView(func(c *ui.Ctx) {
		_ = rev.Get(c)
		build(c)
	}, uitest.TestViewOptions{
		Width:   1200,
		Height:  820,
		Scale:   1,
		Backend: "noop",
	})
	if err != nil {
		t.Fatalf("uitest.NewTestView: %v", err)
	}
	tv.SetAccessibility(true)
	on := true
	tv.OverrideEnv(uitest.EnvOverride{
		Focused:      &on,
		Active:       &on,
		ReduceMotion: &still,
	})
	t.Cleanup(tv.Close)
	return &onboardingTester{tv: tv, rev: rev}
}

func (ot *onboardingTester) Frame() {
	ot.rev.Touch()
	ot.tv.StepFrame(16 * time.Millisecond)
}

func (ot *onboardingTester) Advance(d time.Duration) {
	if d <= 0 {
		ot.tv.StepFrame(0)
		return
	}
	const step = 16 * time.Millisecond
	for rem := d; rem > 0; {
		chunk := min(step, rem)
		ot.tv.StepFrame(chunk)
		rem -= chunk
	}
	ot.tv.StepFrame(0)
}

func (ot *onboardingTester) settle() {
	for range 200 {
		if !ot.tv.FramePending() {
			break
		}
		ot.Frame()
	}
}

func (ot *onboardingTester) findExact(label string) (uitest.Node, bool) {
	all := ot.tv.FindAllByText(label)
	if len(all) == 0 {
		return uitest.Node{}, false
	}
	for _, n := range all {
		if n.Label == label && n.Role != input.RoleText && n.Role != input.RoleGroup {
			return n, true
		}
	}
	for _, n := range all {
		if n.Label == label && n.Role != input.RoleText {
			return n, true
		}
	}
	for _, n := range all {
		if n.Label == label || n.Text == label {
			return n, true
		}
	}
	return all[0], true
}

func (ot *onboardingTester) Find(label string) (onboardingRect, bool) {
	ot.rev.Touch()
	ot.tv.StepFrame(0)
	n, ok := ot.findExact(label)
	if !ok {
		return onboardingRect{}, false
	}
	b := n.Bounds
	return onboardingRect{X: float32(b.X), Y: float32(b.Y), W: float32(b.W), H: float32(b.H)}, true
}

func (ot *onboardingTester) HasText(s string) bool {
	ot.rev.Touch()
	ot.tv.StepFrame(0)
	return len(ot.tv.FindAllByText(s)) > 0
}

func (ot *onboardingTester) Click(label string) error {
	ot.rev.Touch()
	ot.tv.StepFrame(0)
	n, ok := ot.findExact(label)
	if !ok {
		return fmt.Errorf("onboardingTester: %q not found", label)
	}
	ot.tv.Click(n)
	return nil
}

func (ot *onboardingTester) RightClick(label string) error {
	ot.rev.Touch()
	ot.tv.StepFrame(0)
	n, ok := ot.findExact(label)
	if !ok {
		return fmt.Errorf("onboardingTester: %q not found", label)
	}
	ot.tv.RightClick(n)
	return nil
}

func (ot *onboardingTester) menuNodes() []uitest.Node {
	var items []uitest.Node
	for _, role := range []input.AccessRole{input.RoleMenuItem, input.RoleMenuItemCheckBox, input.RoleMenuItemRadio} {
		items = append(items, ot.tv.FindAllByRole(role)...)
	}
	return items
}

func (ot *onboardingTester) Menu() []string {
	items := ot.menuNodes()
	out := make([]string, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, it := range items {
		label := it.Label
		if label == "" {
			label = it.Text
		}
		if label != "" && !seen[label] {
			seen[label] = true
			out = append(out, label)
		}
	}
	return out
}

func (ot *onboardingTester) ChooseMenuItem(label string) error {
	ot.settle()
	for _, it := range ot.menuNodes() {
		if it.Label == label || it.Text == label {
			ot.tv.Click(it)
			return nil
		}
	}
	return fmt.Errorf("onboardingTester: menu item %q not found in %v", label, ot.Menu())
}

func (ot *onboardingTester) Key(mods input.Modifiers, key input.Key) {
	ot.tv.PressKey(key, mods)
}

func (ot *onboardingTester) Image() image.Image {
	_ = geom.RectF{}
	return ot.tv.Screenshot()
}

// walkthrough is a walkthrough over a fake host, which records what it is
// asked, in a tester as large as the window opens.
type walkthrough struct {
	*State
	tester   *onboardingTester
	finished []Result
	themes   []appsettings.ThemeChoice
	fail     error
	// holds are the folders that hold a notebook; elsewhere is where the
	// folder picker answers.
	holds     map[string]bool
	elsewhere string
}

func newWalkthrough(t *testing.T, mac bool, still bool) *walkthrough {
	t.Helper()
	root := filepath.Join(t.TempDir(), "Incipit")
	w := &walkthrough{holds: map[string]bool{}, elsewhere: filepath.Join(filepath.Dir(root), "Elsewhere")}
	w.State = New(root, Platform{Mac: mac}, Host{
		Holds:        func(root string) bool { return w.holds[root] },
		ChooseFolder: func(_ string, chosen func(string)) { chosen(w.elsewhere) },
		Appearance:   func(choice appsettings.ThemeChoice) { w.themes = append(w.themes, choice) },
		Finish: func(r Result) error {
			if w.fail != nil {
				return w.fail
			}
			w.finished = append(w.finished, r)
			return nil
		},
	})
	w.tester = newOnboardingTester(t, w.View, still)
	return w
}

func (w *walkthrough) click(t *testing.T, label string) {
	t.Helper()
	if err := w.tester.Click(label); err != nil {
		t.Fatalf("click %q on %s: %v", label, w.at.name(), err)
	}
	w.tester.Advance(3 * time.Second)
}

// shoot keeps the window's picture in INCIPIT_SHOTS, when set, to look at.
func (w *walkthrough) shoot(t *testing.T, name string) {
	dir := os.Getenv("INCIPIT_SHOTS")
	if dir == "" {
		return
	}
	w.tester.Frame()
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, w.tester.Image()); err != nil {
		t.Fatal(err)
	}
}

func (p page) name() string {
	return [...]string{"welcome", "notebook", "writing", "look", "mac", "done", "lost"}[p]
}

// TestWalkthrough goes through every page, choosing on each, and finishes
// with the folder and the choices made, in order, and nothing else.
func TestWalkthrough(t *testing.T) {
	t.Parallel()
	w := newWalkthrough(t, true, true)
	w.tester.Frame()
	w.shoot(t, "0-welcome")
	w.click(t, locales.OnboardingBegin())
	if w.at != pageNotebook {
		t.Fatalf("Begin went to %s", w.at.name())
	}
	w.click(t, locales.ChooseFolderEllipsis())
	elsewhere := filepath.Join(filepath.Dir(w.defaultRoot), "Elsewhere")
	if w.Root() != elsewhere {
		t.Fatalf("root %q after choosing; want %q", w.Root(), elsewhere)
	}
	w.shoot(t, "1-notebook")
	w.click(t, locales.OnboardingContinue())
	w.click(t, locales.OnboardingMarksHidden())
	w.click(t, locales.OnboardingPairsOpen())
	w.shoot(t, "2-writing")
	w.click(t, locales.OnboardingContinue())
	w.click(t, locales.ThemeDaybreak())
	w.click(t, locales.StyleSans())
	w.shoot(t, "3-look")
	w.click(t, locales.OnboardingContinue())
	if w.at != pageMac {
		t.Fatalf("on the Mac, Look went on to %s", w.at.name())
	}
	w.click(t, locales.MenusIncipit())
	w.shoot(t, "4-mac")
	w.click(t, locales.OnboardingContinue())
	w.shoot(t, "5-done")
	w.click(t, locales.OnboardingStart())
	if len(w.finished) != 1 {
		t.Fatalf("finished %d times", len(w.finished))
	}
	got := w.finished[0]
	if got.Root != elsewhere {
		t.Errorf("finished in %q, want %q", got.Root, elsewhere)
	}
	want := []appsettings.Change{
		appsettings.SetOption("notation.reveal", "hidden"),
		appsettings.SetOption("pairs.autoClose", false),
		appsettings.NewAppearanceChange(appsettings.AppearanceChange{Kind: appsettings.SetTheme, Theme: uint8(appsettings.Daybreak)}),
		appsettings.NewAppearanceChange(appsettings.AppearanceChange{Kind: appsettings.SetTypeface, Typeface: fonts.Sans}),
		appsettings.NewAppearanceChange(appsettings.AppearanceChange{Kind: appsettings.SetDrawnMenus, Drawn: true}),
	}
	if len(got.Changes) != len(want) {
		t.Fatalf("changes %+v, want %+v", got.Changes, want)
	}
	for i := range want {
		if got.Changes[i] != want[i] {
			t.Errorf("change %d = %+v, want %+v", i, got.Changes[i], want[i])
		}
	}
	if len(w.themes) != 1 || w.themes[0] != appsettings.Daybreak {
		t.Errorf("the window's chrome was moved to %v, want Daybreak alone", w.themes)
	}
	// The settings record takes every change.
	state := appsettings.DefaultState()
	for _, change := range got.Changes {
		if _, err := state.Apply(change); err != nil {
			t.Errorf("apply %+v: %v", change, err)
		}
	}
}

// TestChoosingAgainKeepsTheLast keeps one change of a thing chosen twice,
// the last, where it was last chosen.
func TestChoosingAgainKeepsTheLast(t *testing.T) {
	t.Parallel()
	w := newWalkthrough(t, false, true)
	w.click(t, locales.OnboardingBegin())
	w.click(t, locales.OnboardingContinue())
	w.click(t, locales.OnboardingSymbolsOff())
	w.click(t, locales.OnboardingMarksHidden())
	w.click(t, locales.OnboardingSymbolsOn())
	got := w.Result().Changes
	if len(got) != 2 || got[0].Option != "notation.reveal" || got[1].Option != "typography.symbols" || got[1].OptionValue != true {
		t.Fatalf("changes %+v; want marks, then symbols on", got)
	}
}

// TestNotMacSkipsMenus leaves the Mac's page out elsewhere.
func TestNotMacSkipsMenus(t *testing.T) {
	t.Parallel()
	w := newWalkthrough(t, false, true)
	for _, p := range w.pages() {
		if p == pageMac {
			t.Fatal("the Mac's page is offered off the Mac")
		}
	}
	w.at = pageLook
	w.tester.Frame()
	w.click(t, locales.OnboardingContinue())
	if w.at != pageDone {
		t.Fatalf("Look went on to %s off the Mac", w.at.name())
	}
}

// TestFailureStays keeps the last page, saying why, when the notebook
// cannot open, and Escape goes back.
func TestFailureStays(t *testing.T) {
	t.Parallel()
	w := newWalkthrough(t, false, true)
	w.fail = errors.New("the folder is read-only")
	w.at = pageDone
	w.tester.Frame()
	w.click(t, locales.OnboardingStart())
	if w.at != pageDone || !w.tester.HasText("the folder is read-only") {
		t.Fatalf("a failure to open left %s, its reason shown: %v", w.at.name(), w.tester.HasText("the folder is read-only"))
	}
	w.shoot(t, "6-failure")
	w.tester.Key(0, input.KeyEscape)
	w.tester.Frame()
	if w.at != pageLook {
		t.Fatalf("Escape from the last page went to %s", w.at.name())
	}
}

// TestMotion plays every page through its entrance, the tide and the
// showcases running.
func TestMotion(t *testing.T) {
	t.Parallel()
	w := newWalkthrough(t, true, false)
	for _, label := range []string{locales.OnboardingBegin(), locales.OnboardingContinue(), locales.OnboardingContinue(),
		locales.OnboardingContinue(), locales.OnboardingContinue()} {
		w.tester.Advance(120 * time.Millisecond)
		w.tester.Frame()
		w.click(t, label)
	}
	if w.at != pageDone {
		t.Fatalf("ended on %s", w.at.name())
	}
}

func TestBackAnimationTriggersAfterIdle(t *testing.T) {
	t.Parallel()
	w := newWalkthrough(t, true, false)
	w.tester.Advance(1500 * time.Millisecond)
	w.tester.Frame()
	if err := w.tester.Click(locales.OnboardingBegin()); err != nil {
		t.Fatal(err)
	}
	w.tester.Advance(1500 * time.Millisecond)
	w.tester.Frame()
	if w.at != pageNotebook {
		t.Fatalf("expected pageNotebook, got %s", w.at.name())
	}
	// Sit idle for 5 seconds without rebuilding, then click Back.
	w.tester.Advance(5 * time.Second)
	if err := w.tester.Click(locales.Back()); err != nil {
		t.Fatal(err)
	}
	if w.at != pageWelcome {
		t.Fatalf("expected pageWelcome after Back, got %s", w.at.name())
	}
	// Click already stepped the first frame of the Back transition, anchoring s.turned.
	frameNow := time.Unix(0, 0).Add(w.tester.tv.View().Now())
	if !w.turned.Equal(frameNow) {
		t.Fatalf("expected s.turned (%v) to anchor to current frame time (%v)", w.turned, frameNow)
	}
	if got := w.inkAfter(frameNow, 120*time.Millisecond, 1100*time.Millisecond, true); got != 0 {
		t.Fatalf("expected inkAfter at start of Back transition to be 0, got %v", got)
	}
	if got := w.entering(frameNow, 1, true); got != 0 {
		t.Fatalf("expected entering(order=1) at start of Back transition to be 0, got %v", got)
	}
	// After a short advance, the animation progresses smoothly rather than finishing immediately.
	w.tester.Advance(200 * time.Millisecond)
	laterNow := time.Unix(0, 0).Add(w.tester.tv.View().Now())
	if got := w.inkAfter(laterNow, 120*time.Millisecond, 1100*time.Millisecond, true); got <= 0 || got >= 1 {
		t.Fatalf("expected inkAfter after 200ms to be mid-transition in (0,1), got %v", got)
	}
}

// TestTrialCardTakesTheFieldsMenus right-clicks the sample group on the
// Mac's page: its menu is the field's, a pin chosen on it shows on the
// card, and nothing of it reaches what the walkthrough sets up.
func TestTrialCardTakesTheFieldsMenus(t *testing.T) {
	t.Parallel()
	w := newWalkthrough(t, true, true)
	w.at = pageMac
	w.tester.Frame()
	w.shoot(t, "4-mac-trial")
	if err := w.tester.RightClick(locales.OnboardingTrialGroup()); err != nil {
		t.Fatal(err)
	}
	if menu := w.tester.Menu(); !slices.Contains(menu, locales.Pin()) || !slices.Contains(menu, locales.RenameEllipsis()) {
		t.Fatalf("the trial group's menu is %q, want the field's", menu)
	}
	if err := w.tester.ChooseMenuItem(locales.Pin()); err != nil {
		t.Fatal(err)
	}
	w.tester.Advance(time.Second)
	if _, ok := w.tester.Find(locales.Pinned()); !ok {
		t.Error("the pin chosen is not on the card")
	}
	if got := w.Result().Changes; len(got) != 0 {
		t.Errorf("trying the menus set up %+v", got)
	}
}

// TestLostNotebook begins with the notebook recorded and not there: it
// says so, makes nothing, opens it as it is once it is found, where it
// was or elsewhere, and begins anew only when asked.
func TestLostNotebook(t *testing.T) {
	t.Parallel()
	gone := filepath.Join(t.TempDir(), "Notes")
	w := newWalkthrough(t, true, true)
	w.Lost(Lost{Root: gone})
	w.tester.Frame()
	w.shoot(t, "lost")
	if w.at != pageLost {
		t.Fatalf("began on %s", w.at.name())
	}
	if _, ok := w.tester.Find(locales.OnboardingContinue()); ok {
		t.Error("the lost page shows the way on")
	}
	w.click(t, locales.OnboardingLostLookAgain())
	if len(w.finished) != 0 || w.lostNote != locales.OnboardingLostStill() {
		t.Fatalf("looking again at nothing: finished %v, note %q", w.finished, w.lostNote)
	}
	w.click(t, locales.ChooseFolderEllipsis())
	if len(w.finished) != 0 || w.lostNote != locales.OnboardingLostNotThere("Elsewhere") {
		t.Fatalf("choosing a folder with no notebook: finished %v, note %q", w.finished, w.lostNote)
	}
	w.shoot(t, "lost-not-there")
	w.holds[w.elsewhere] = true
	w.click(t, locales.ChooseFolderEllipsis())
	if len(w.finished) != 1 || w.finished[0].Root != w.elsewhere || len(w.finished[0].Changes) != 0 {
		t.Fatalf("found elsewhere: finished %+v, want %q as it is", w.finished, w.elsewhere)
	}

	again := newWalkthrough(t, true, true)
	again.Lost(Lost{Root: gone})
	again.tester.Frame()
	again.holds[gone] = true
	again.click(t, locales.OnboardingLostLookAgain())
	if len(again.finished) != 1 || again.finished[0].Root != gone {
		t.Fatalf("found where it was: finished %+v", again.finished)
	}

	anew := newWalkthrough(t, true, true)
	anew.Lost(Lost{Root: gone})
	anew.tester.Frame()
	anew.click(t, locales.OnboardingLostNew())
	if anew.at != pageWelcome || len(anew.finished) != 0 {
		t.Fatalf("beginning anew went to %s, finished %v", anew.at.name(), anew.finished)
	}
	anew.click(t, locales.OnboardingBegin())
	if _, ok := anew.tester.Find(locales.OnboardingStep("1", "5")); !ok || anew.Root() != anew.defaultRoot {
		t.Errorf("after the cover: not counted from 1 of 5, or the folder offered is %q", anew.Root())
	}
}

// TestLostNotebookThatWouldNotOpen says why, and looks again.
func TestLostNotebookThatWouldNotOpen(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "Notes")
	w := newWalkthrough(t, false, true)
	w.Lost(Lost{Root: root, Reason: "database disk image is malformed"})
	w.holds[root] = true
	w.tester.Frame()
	w.shoot(t, "lost-failed")
	if _, ok := w.tester.Find("database disk image is malformed"); !ok {
		t.Error("the reason is not shown")
	}
	w.fail = errors.New("still malformed")
	w.click(t, locales.OnboardingLostLookAgain())
	if w.lost.Reason != "still malformed" || w.at != pageLost {
		t.Errorf("a second failure: reason %q on %s", w.lost.Reason, w.at.name())
	}
}

func TestLostNotebookOffersRestoreBackupAndGuardsFinish(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "Notes")
	w := newWalkthrough(t, false, true)
	var restoreCalls int
	restoreResult := false
	var restoreErr error
	w.Host.Backups = func(r string) []Backup {
		if r != root {
			return nil
		}
		return []Backup{{Path: filepath.Join(root, "Backups", "b1.db"), Date: "Today, 9:00 AM", Size: "12 KB"}}
	}
	w.Host.RestoreBackup = func(r string, b Backup, done func(bool, error)) {
		restoreCalls++
		done(restoreResult, restoreErr)
	}

	w.Lost(Lost{Root: root, Reason: "corrupt"})
	w.tester.Frame()
	if _, ok := w.tester.Find(locales.RestoreBackupButton()); !ok {
		t.Fatalf("missing %q button when backups exist", locales.RestoreBackupButton())
	}

	// Canceling restore keeps user on Lost screen cleanly.
	w.click(t, locales.RestoreBackupButton())
	if restoreCalls != 1 || len(w.finished) != 0 || w.at != pageLost || w.finishing {
		t.Fatalf("after cancel: calls=%d finished=%d at=%s finishing=%v", restoreCalls, len(w.finished), w.at.name(), w.finishing)
	}

	// Confirming restore reopens notebook automatically.
	restoreResult = true
	w.click(t, locales.RestoreBackupButton())
	if restoreCalls != 2 || len(w.finished) != 1 || w.finished[0].Root != root {
		t.Fatalf("after confirm: calls=%d finished=%+v", restoreCalls, w.finished)
	}

	// Guard against duplicate finish while already finishing.
	w.finishing = true
	w.at = pageDone
	w.tester.Frame()
	if _, ok := w.tester.Find(locales.OnboardingOpening()); !ok {
		t.Fatalf("expected busy label %q when finishing", locales.OnboardingOpening())
	}
	w.finish()
	if len(w.finished) != 1 {
		t.Fatalf("duplicate finish fired: %+v", w.finished)
	}

	// FinishAsync holds s.finishing true until completion callback runs.
	asyncDone := make(chan func(error), 1)
	asyncState := New(filepath.Join(t.TempDir(), "Notes"), Platform{Mac: true}, Host{
		Holds:       func(string) bool { return false },
		FinishAsync: func(_ Result, done func(error)) { asyncDone <- done },
	})
	asyncState.at = pageDone
	asyncState.finish()
	if !asyncState.finishing {
		t.Fatal("expected finishing=true while FinishAsync is in flight")
	}
	asyncState.finish()
	select {
	case cb := <-asyncDone:
		cb(errors.New("open failed"))
	default:
		t.Fatal("FinishAsync was not called")
	}
	if asyncState.finishing || asyncState.failure != "open failed" {
		t.Fatalf("after async callback: finishing=%v failure=%q", asyncState.finishing, asyncState.failure)
	}
}

func TestNotebookAndLostFolderBoundsStayWithinCard(t *testing.T) {
	t.Parallel()
	longRoot := filepath.Join(t.TempDir(), "VeryLongUnbrokenNotebookFolderNameForBoundsTesting")
	w := newWalkthrough(t, true, true)
	w.root = longRoot
	w.at = pageNotebook
	w.tester.Frame()

	chooseBtn, ok := w.tester.Find(locales.ChooseFolderEllipsis())
	if !ok {
		t.Fatal("missing Choose Folder button on notebook page")
	}
	pathRect, ok := w.tester.Find(shortPath(longRoot))
	if !ok {
		t.Fatal("missing path text on notebook page")
	}
	if pathRect.W <= 0 || pathRect.X < chooseBtn.X {
		t.Fatalf("notebook path rect %+v misaligned vs button %+v", pathRect, chooseBtn)
	}
	if defBtn, ok := w.tester.Find(locales.OnboardingNotebookDefault()); !ok || defBtn.X+defBtn.W > 1200 {
		t.Fatalf("default folder button rect = %+v (ok=%v)", defBtn, ok)
	}

	lost := newWalkthrough(t, false, true)
	lost.Host.Backups = func(string) []Backup {
		return []Backup{{Path: "/tmp/b.db", Date: "Today", Size: "12 KB"}}
	}
	lost.Host.RestoreBackup = func(string, Backup, func(bool, error)) {}
	lost.Lost(Lost{Root: longRoot, Reason: "database disk image is malformed with a long explanation"})
	lost.tester.Frame()

	beginBtn, ok := lost.tester.Find(locales.OnboardingLostNew())
	if !ok {
		t.Fatal("missing Start a New Notebook button")
	}
	lookBtn, ok := lost.tester.Find(locales.OnboardingLostLookAgain())
	if !ok {
		t.Fatal("missing Look Again button")
	}
	// Lost column is centered with width 560 inside 1200px viewport: [320, 880].
	if beginBtn.X+beginBtn.W > lookBtn.X+lostMeasure+1 {
		t.Fatalf("lost buttons overflow 560px column: look=%+v begin=%+v", lookBtn, beginBtn)
	}
}

func TestWindowsPathAndReturnKeyLabels(t *testing.T) {
	t.Parallel()
	if got := returnKeyFor("darwin").Cap; got != "↩" {
		t.Fatalf("darwin returnKey cap = %q, want ↩", got)
	}
	if got := returnKeyFor("windows").Cap; got != locales.KeyEnter() {
		t.Fatalf("windows returnKey cap = %q, want %q", got, locales.KeyEnter())
	}
	winPath := `C:\Users\admini\Documents\Incipit`
	if got := shortPathFor(winPath, `C:\Users\admini`, "windows"); got != winPath {
		t.Fatalf("windows shortPathFor = %q, want %q", got, winPath)
	}
	if got := shortPathFor("/Users/alice/Documents/Incipit", "/Users/alice", "darwin"); got != "~/Documents/Incipit" {
		t.Fatalf("darwin shortPathFor = %q, want ~/Documents/Incipit", got)
	}
	if got := escapeKeyFor("darwin").Cap; got != "⎋" {
		t.Fatalf("darwin escapeKey cap = %q, want ⎋", got)
	}
	if got := escapeKeyFor("windows").Cap; got != locales.KeyEsc() {
		t.Fatalf("windows escapeKey cap = %q, want %q", got, locales.KeyEsc())
	}
}

func TestHoldsCachedAcrossFrames(t *testing.T) {
	t.Parallel()
	root1 := filepath.Join(t.TempDir(), "N1")
	root2 := filepath.Join(t.TempDir(), "N2")
	calls := map[string]int{}
	s := New(root1, Platform{Mac: false}, Host{
		Holds: func(r string) bool {
			calls[r]++
			return r == root2
		},
	})
	ot := newOnboardingTester(t, s.View, true)
	s.at = pageNotebook
	ot.Frame()
	ot.Frame()
	ot.Frame()
	if calls[root1] != 1 {
		t.Fatalf("Holds(%q) called %d times across 3 frames, want 1", root1, calls[root1])
	}
	s.chooseRoot(root2)
	ot.Frame()
	ot.Frame()
	if calls[root2] != 1 {
		t.Fatalf("Holds(%q) called %d times after root change, want 1", root2, calls[root2])
	}
}

func TestCompactWindowKeepsFooterVisible(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "Incipit")
	s := New(root, Platform{Mac: true}, Host{
		Holds: func(string) bool { return false },
	})
	rev := ui.NewState[uint64](0)
	tv, err := uitest.NewTestView(func(c *ui.Ctx) {
		_ = rev.Get(c)
		s.View(c)
	}, uitest.TestViewOptions{
		Width:   860,
		Height:  620,
		Scale:   1,
		Backend: "noop",
	})
	if err != nil {
		t.Fatalf("uitest.NewTestView: %v", err)
	}
	defer tv.Close()
	tv.SetAccessibility(true)
	still := true
	on := true
	tv.OverrideEnv(uitest.EnvOverride{Focused: &on, Active: &on, ReduceMotion: &still})
	ot := &onboardingTester{tv: tv, rev: rev}

	ot.Frame()
	begin, ok := ot.Find(locales.OnboardingBegin())
	if !ok || begin.Y < 0 || begin.Y+begin.H > 620 {
		t.Fatalf("welcome Begin button clipped at 860x620: %+v (ok=%v)", begin, ok)
	}

	steps := []struct {
		p          page
		nextLabel  string
	}{
		{pageNotebook, locales.OnboardingContinue()},
		{pageWriting, locales.OnboardingContinue()},
		{pageLook, locales.OnboardingContinue()},
		{pageMac, locales.OnboardingContinue()},
		{pageDone, locales.OnboardingStart()},
	}
	for _, st := range steps {
		s.at = st.p
		ot.Frame()
		back, okBack := ot.Find(locales.Back())
		next, okNext := ot.Find(st.nextLabel)
		if !okBack || back.Y < 0 || back.Y+back.H > 620 {
			t.Fatalf("page %s Back button clipped at 860x620: %+v (ok=%v)", st.p.name(), back, okBack)
		}
		if !okNext || next.Y < 0 || next.Y+next.H > 620 {
			t.Fatalf("page %s %q button clipped at 860x620: %+v (ok=%v)", st.p.name(), st.nextLabel, next, okNext)
		}
	}
}
