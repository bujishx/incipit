package shell

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/text/query"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
	"ekesti.dev/etch/ui/uitest"
)

type testRect struct {
	X, Y, W, H float32
}

func rectFromGeom(b geom.RectF) testRect {
	return testRect{X: float32(b.X), Y: float32(b.Y), W: float32(b.W), H: float32(b.H)}
}

type testAccessNode struct {
	Name   string
	Bounds testRect
	Role   input.AccessRole
}

type shellTester struct {
	tv    *uitest.TestRoot
	rev   *ui.State[uint64]
	now   time.Time
	ts    time.Duration
	lastX float64
	lastY float64
	vpW   float64
	vpH   float64
}

func newShellTester(t testing.TB, build func(*ui.Ctx), w, h int) *shellTester {
	t.Helper()
	rev := ui.NewState[uint64](0)
	st := &shellTester{
		rev: rev,
		vpW: float64(w),
		vpH: float64(h),
	}
	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		_ = rev.Get(c)
		build(c)
		st.now = (*theme.Transition)(nil).FrameNow(c)
	}, uitest.TestRootOpts{
		Width:   w,
		Height:  h,
		Scale:   1,
		Backend: "noop",
	})
	if err != nil {
		t.Fatalf("uitest.NewTestView: %v", err)
	}
	st.tv = tv
	on := true
	tv.OverrideEnv(uitest.EnvOverride{Focused: &on, Active: &on})
	tv.SetAccessibility(true)
	t.Cleanup(func() {
		if st.tv != nil {
			for _, w := range st.tv.DevWarnings() {
				switch w.Kind {
				case "duplicate_key", "duplicate_use_key", "duplicate_motion_key", "duplicate_presence_key", "duplicate_ref", "hook_type_mismatch", "anchor_missing", "l2_anim_heavy_scope":
					t.Errorf("unexpected dev diagnostic %s: %s", w.Kind, w.Message)
				}
			}
		}
		st.Close()
	})
	return st
}

func (st *shellTester) Close() {
	if st != nil && st.tv != nil {
		st.tv.Close()
		st.tv = nil
	}
}

func (st *shellTester) Now() time.Time { return st.now }

func (st *shellTester) Frame() {
	st.rev.Touch()
	st.tv.StepFrame(16 * time.Millisecond)
	st.ts += 16 * time.Millisecond
}

func (st *shellTester) Advance(d time.Duration) {
	if d <= 0 {
		st.tv.StepFrame(0)
		return
	}
	const step = 16 * time.Millisecond
	rem := d
	for rem > 0 {
		chunk := min(step, rem)
		st.tv.StepFrame(chunk)
		st.ts += chunk
		rem -= chunk
	}
	st.tv.StepFrame(0)
}

func (st *shellTester) FramePending() bool {
	return st.tv.FramePending()
}

func (st *shellTester) SetSize(w, h int) {
	st.vpW, st.vpH = float64(w), float64(h)
	st.tv.Resize(w, h, 1)
}

func (st *shellTester) SetFocused(focused bool) {
	st.tv.OverrideEnv(uitest.EnvOverride{Focused: &focused})
}

func (st *shellTester) SetTitleBar(tb ui.TitleBar) {
	st.tv.OverrideEnv(uitest.EnvOverride{TitleBar: &tb})
}

func (st *shellTester) SetPreferences(prefs ui.EnvPreferences) {
	rm := prefs.ReduceMotion
	hc := prefs.HighContrast
	ts := prefs.TextScale
	ov := uitest.EnvOverride{ReduceMotion: &rm, HighContrast: &hc}
	if ts > 0 {
		ov.TextScale = &ts
	}
	st.tv.OverrideEnv(ov)
}

func (st *shellTester) Move(x, y float32) {
	st.lastX, st.lastY = float64(x), float64(y)
	st.tv.MoveTo(float64(x), float64(y))
}

func (st *shellTester) Press(x, y float32) {
	st.lastX, st.lastY = float64(x), float64(y)
	st.tv.SendEvent(uitest.Event{Kind: uitest.PointerMove, X: float64(x), Y: float64(y), Timestamp: st.ts})
	st.tv.SendEvent(uitest.Event{Kind: uitest.PointerDown, X: float64(x), Y: float64(y), Button: 0, Clicks: 1, Timestamp: st.ts})
}

func (st *shellTester) Release(x, y float32) {
	st.lastX, st.lastY = float64(x), float64(y)
	st.tv.SendEvent(uitest.Event{Kind: uitest.PointerMove, X: float64(x), Y: float64(y), Buttons: 1, Timestamp: st.ts})
	st.tv.SendEvent(uitest.Event{Kind: uitest.PointerUp, X: float64(x), Y: float64(y), Button: 0, Clicks: 1, Timestamp: st.ts})
}

func (st *shellTester) ClickAt(x, y float32, mods ...input.Modifiers) {
	var m input.Modifiers
	for _, mod := range mods {
		m |= mod
	}
	st.lastX, st.lastY = float64(x), float64(y)
	st.tv.SendEvent(uitest.Event{Kind: uitest.PointerMove, X: float64(x), Y: float64(y), Mods: m, Timestamp: st.ts})
	st.tv.SendEvent(uitest.Event{Kind: uitest.PointerDown, X: float64(x), Y: float64(y), Button: 0, Clicks: 1, Mods: m, Timestamp: st.ts})
	st.tv.SendEvent(uitest.Event{Kind: uitest.PointerUp, X: float64(x), Y: float64(y), Button: 0, Clicks: 1, Mods: m, Timestamp: st.ts})
}

func (st *shellTester) RightClickAt(x, y float32) {
	st.lastX, st.lastY = float64(x), float64(y)
	st.tv.RightClickAt(float64(x), float64(y))
}

func (st *shellTester) Scroll(x, y, dx, dy float32) {
	st.lastX, st.lastY = float64(x), float64(y)
	phase := input.ScrollPhaseChanged
	if dx == 0 && dy == 0 {
		phase = input.ScrollPhaseEnded
	}
	st.tv.SendEvent(uitest.Event{Kind: uitest.PointerMove, X: float64(x), Y: float64(y), Timestamp: st.ts})
	st.tv.SendEvent(uitest.Event{Kind: uitest.PointerScroll, X: float64(x), Y: float64(y), DX: float64(dx), DY: float64(dy), Precise: true, ScrollPhase: phase, Timestamp: st.ts})
	st.tv.StepFrame(16 * time.Millisecond)
	st.ts += 16 * time.Millisecond
}

func (st *shellTester) Wheel(x, y, dx, dy float32) {
	st.lastX, st.lastY = float64(x), float64(y)
	st.tv.SendEvent(uitest.Event{Kind: uitest.PointerMove, X: float64(x), Y: float64(y), Timestamp: st.ts})
	st.tv.SendEvent(uitest.Event{Kind: uitest.PointerScroll, X: float64(x), Y: float64(y), DX: float64(dx), DY: float64(dy), Precise: false, Timestamp: st.ts})
}

func (st *shellTester) Key(mods input.Modifiers, key input.Key) {
	st.tv.PressKey(key, mods)
}

func (st *shellTester) Type(s string) {
	st.tv.TypeText(s)
}

func (st *shellTester) TypeKey(mods input.Modifiers, key input.Key, s string) {
	st.tv.SendEvent(uitest.Event{Kind: uitest.KeyPressed, Key: key, Mods: mods, Text: s, Timestamp: st.ts})
	if s != "" && mods&(input.ModCtrl|input.ModSuper|input.ModAlt) == 0 {
		st.tv.SendEvent(uitest.Event{Kind: uitest.TextInput, Text: s, Timestamp: st.ts})
	}
	st.tv.SendEvent(uitest.Event{Kind: uitest.KeyReleased, Key: key, Mods: mods, Timestamp: st.ts})
	st.tv.StepFrame(16 * time.Millisecond)
	st.ts += 16 * time.Millisecond
}

func (st *shellTester) clipBounds(b geom.RectF) geom.RectF {
	if st.vpW <= 0 || st.vpH <= 0 {
		return b
	}
	// Intersect partially visible widgets with the clipped window viewport.
	if b.X < st.vpW && b.X+b.W > 0 && b.Y < st.vpH && b.Y+b.H > 0 {
		x0 := max(b.X, 0)
		y0 := max(b.Y, 0)
		x1 := min(b.X+b.W, st.vpW)
		y1 := min(b.Y+b.H, st.vpH)
		if x1 > x0 && y1 > y0 {
			return geom.RectF{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
		}
	}
	return b
}

func (st *shellTester) findExact(label string) (uitest.Node, bool) {
	all := st.tv.FindAllByText(label)
	if len(all) == 0 {
		return uitest.Node{}, false
	}
	pick := all[0]
	found := false
	for _, n := range all {
		if n.Label == label && n.Role != input.RoleText && n.Role != input.RoleGroup {
			pick = n
			found = true
			break
		}
	}
	if !found {
		for _, n := range all {
			if n.Label == label && n.Role != input.RoleText {
				pick = n
				found = true
				break
			}
		}
	}
	if !found {
		for _, n := range all {
			if n.Label == label || n.Text == label {
				pick = n
				break
			}
		}
	}
	pick.Bounds = st.clipBounds(pick.Bounds)
	return pick, true
}

func (st *shellTester) Find(label string) (testRect, bool) {
	st.rev.Touch()
	st.tv.StepFrame(0)
	n, ok := st.findExact(label)
	if !ok {
		return testRect{}, false
	}
	return rectFromGeom(n.Bounds), true
}

func (st *shellTester) Click(label string) error {
	st.rev.Touch()
	st.tv.StepFrame(0)
	if n, ok := st.findExact(label); ok {
		cx, cy := n.Center()
		st.ClickAt(float32(cx), float32(cy))
		return nil
	}
	return fmt.Errorf("shellTester: %q not found in %v", label, st.Texts())
}

func (st *shellTester) RightClick(label string) error {
	st.rev.Touch()
	st.tv.StepFrame(0)
	if n, ok := st.findExact(label); ok {
		st.tv.RightClick(n)
		return nil
	}
	return fmt.Errorf("shellTester: %q not found in %v", label, st.Texts())
}

func (st *shellTester) Texts() []string {
	var out []string
	seen := make(map[string]bool)
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	if tree := st.tv.AccessTree(); tree != nil {
		for _, an := range tree.Nodes {
			add(an.Label)
			add(an.Value)
		}
	}
	for _, n := range st.tv.FindAllByText(" ") {
		add(n.Text)
		add(n.Label)
	}
	for _, info := range st.tv.Root().Dev().TreeSnapshot() {
		add(info.Text)
		add(info.Label)
	}
	return out
}

func (st *shellTester) HasText(sub string) bool {
	if _, ok := st.findExact(sub); ok {
		return true
	}
	for _, txt := range st.Texts() {
		if strings.Contains(txt, sub) {
			return true
		}
	}
	return false
}

func (st *shellTester) Focused(label string) bool {
	n, ok := st.tv.FocusedNode()
	if !ok {
		return false
	}
	return n.Label == label || n.Text == label || strings.Contains(n.Label, label)
}

func (st *shellTester) AccessAll() []testAccessNode {
	tree := st.tv.AccessTree()
	if tree == nil {
		return nil
	}
	out := make([]testAccessNode, 0, len(tree.Nodes))
	for _, an := range tree.Nodes {
		out = append(out, testAccessNode{
			Name:   an.Label,
			Bounds: rectFromGeom(st.clipBounds(an.Bounds)),
			Role:   an.Role,
		})
	}
	return out
}

func (st *shellTester) menuNodes() []uitest.Node {
	var items []uitest.Node
	for _, role := range []input.AccessRole{input.RoleMenuItem, input.RoleMenuItemCheckBox, input.RoleMenuItemRadio} {
		items = append(items, st.tv.FindAllByRole(role)...)
	}
	return items
}

func (st *shellTester) Menu() []string {
	items := st.menuNodes()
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

func (st *shellTester) ChooseMenuItem(path ...string) error {
	settle(st)
	for i, label := range path {
		var matched uitest.Node
		var found bool
		nodes := st.menuNodes()
		if menus := st.tv.FindAllByRole(input.RoleMenu); len(menus) > 0 {
			top := menus[len(menus)-1].Bounds
			for _, it := range nodes {
				if (it.Label == label || it.Text == label) &&
					it.Bounds.X >= top.X-1 && it.Bounds.Y >= top.Y-1 &&
					it.Bounds.X+it.Bounds.W <= top.X+top.W+1 && it.Bounds.Y+it.Bounds.H <= top.Y+top.H+1 {
					matched = it
					found = true
					break
				}
			}
		}
		if !found {
			for j := len(nodes) - 1; j >= 0; j-- {
				it := nodes[j]
				if it.Label == label || it.Text == label {
					matched = it
					found = true
					break
				}
			}
		}
		if !found {
			return fmt.Errorf("shellTester: menu item %q not found in %v", label, st.Menu())
		}
		if i < len(path)-1 {
			st.tv.Hover(matched)
			st.Advance(200 * time.Millisecond)
			st.Frame()
			settle(st)
			continue
		}
		st.tv.Click(matched)
	}
	return nil
}

func (st *shellTester) CloseMenu() {
	st.tv.PressKey(input.KeyEscape)
}

func (st *shellTester) Image() image.Image {
	return st.tv.Screenshot()
}

// openState is the shell with a sheet open, the window on the desk.
func openState() *State {
	state := New()
	state.Open = []Page{{ID: "1", Column: "1", Title: "Untitled"}}
	inFront(state, "1")
	state.ShowDesk()
	return state
}

func settle(tester *shellTester) {
	tester.Frame()
	idle := 0
	timerTicks := 0
	for range 120 {
		tester.tv.StepFrame(16 * time.Millisecond)
		tester.ts += 16 * time.Millisecond
		st := tester.tv.IdleStatus()
		hasShortTimer := st.ActiveTimers > 0 && timerTicks < 35
		if hasShortTimer {
			timerTicks++
		}
		if !tester.FramePending() && st.ActiveChannels == 0 && st.ActiveInteractiveLeases == 0 && st.ActiveTasks == 0 && !hasShortTimer {
			idle++
			if idle >= 2 {
				return
			}
		} else {
			idle = 0
		}
	}
}

// onField is the shell on its field, its library the fake one, the
// window w by h.
func onField(t *testing.T, w, h int) (*State, *fakeLibrary, *shellTester) {
	t.Helper()
	state, library := libraryState()
	library.desk = state
	state.ShowField()
	tester := newShellTester(t, state.View, w, h)
	settle(tester)
	return state, library, tester
}

// shownBlocks are the ids of the blocks the field shows at rest.
func shownBlocks(state *State) []string {
	ids := make([]string, len(state.field.rest))
	for i, fr := range state.field.rest {
		ids[i] = fr.ID
	}
	return ids
}

// fakeLibrary is a small library: an Inbox, a Novel group holding a
// Chapter sheet, and a Draft in the Inbox. It records what it is asked.
type fakeLibrary struct {
	calls       []string
	extraSheets int
	rev         uint64
	groupTree   map[string][]GroupItem
	groupParent map[string]string
	newGroupNo  int
	smart       string
	desk        *State
	// homes are the groups sheets are filed in, by id; any other is in
	// Novel.
	homes map[string]string
	// order is what a search finds, by its text, in place of Chapter then
	// Notes.
	order func(text string) []string
	// pins are the groups and sheets pinned, by id; listed the groups kept
	// shown as a list.
	pins   map[string]bool
	listed map[string]bool
	// moved are the sheets moved, each with the index it was moved to.
	moved []string
	// fail marks mutation keys that fail cleanly and return false.
	fail map[string]bool
	// unwritten holds no word in any sheet, as a new notebook.
	unwritten bool
	// keys are the shortcuts $key offers, as the Keymap names them.
	keys []string
	// info is what is known of the one sheet told of.
	info SheetInfo
}

// call records what the library was asked, and what changes it changes
// its revision, as a search does not.
func (f *fakeLibrary) call(name string) {
	f.calls = append(f.calls, name)
	if !strings.HasPrefix(name, "search ") {
		f.rev++
	}
}

func (f *fakeLibrary) Groups(parent string) []GroupItem {
	groups := f.groupList(parent)
	for i := range groups {
		groups[i].Pinned = f.pins[groups[i].ID]
		groups[i].Listed = f.listed[groups[i].ID]
	}
	return groups
}

func (f *fakeLibrary) groupList(parent string) []GroupItem {
	if f.groupTree != nil {
		return f.groupTree[parent]
	}
	if parent != "" {
		return nil
	}
	groups := []GroupItem{{ID: "1", Name: "Inbox", Count: 1, Inbox: true}, {ID: "2", Name: "Novel", Count: 1}}
	if f.smart != "" {
		groups = append(groups, GroupItem{ID: "5", Name: "Long", Count: 1, Query: f.smart})
	}
	return groups
}

func (f *fakeLibrary) Group(id string) (GroupItem, bool) {
	if f.groupTree != nil {
		for _, groups := range f.groupTree {
			for _, group := range groups {
				if group.ID == id {
					group.Listed = f.listed[id]
					return group, true
				}
			}
		}
		return GroupItem{}, false
	}
	for _, group := range f.Groups("") {
		if group.ID == id {
			return group, true
		}
	}
	return GroupItem{}, false
}

func (f *fakeLibrary) Sheets(place Place) []SheetItem {
	sheets := f.sheetList(place)
	for i := range sheets {
		sheets[i].Pinned = f.pins[sheets[i].ID]
		if f.unwritten {
			sheets[i].Words = 0
		}
	}
	return sheets
}

func (f *fakeLibrary) sheetList(place Place) []SheetItem {
	switch {
	case place.Kind == PlaceGroup && place.Group == "2":
		sheets := []SheetItem{{ID: "7", Title: "Chapter", Excerpt: "It begins", Updated: time.Now(), Words: 1204}}
		for index := range f.extraSheets {
			sheets = append(sheets, SheetItem{
				ID: fmt.Sprintf("extra-%d", index), Title: fmt.Sprintf("Sheet %d", index+1),
				Excerpt: "Another sheet.", Updated: time.Now(), Words: 100,
			})
		}
		return sheets
	case place.Kind == PlaceGroup && place.Group == "5" && f.smart != "":
		return []SheetItem{{ID: "9", Title: "Found", Updated: time.Now(), Words: 2000}}
	case place.Kind == PlaceGroup && place.Group == "1":
		return []SheetItem{{ID: "8", Title: "Draft"}}
	case place.Kind == PlaceAll:
		return append(f.sheetList(Place{Kind: PlaceGroup, Group: "2"}), f.sheetList(Place{Kind: PlaceGroup, Group: "1"})...)
	case place.Kind == PlaceTrash:
		return []SheetItem{{ID: "9", Title: "Scrap"}}
	}
	return nil
}

func (f *fakeLibrary) Revision() uint64 { return f.rev }

func (f *fakeLibrary) Search(text string) Found {
	f.call("search " + text)
	sheets := []FoundSheet{
		{SheetItem: SheetItem{ID: "7", Title: "Chapter"}, TitleMatches: []query.Span{{From: 0, To: 4}}},
		{SheetItem: SheetItem{ID: "8", Title: "Notes"}, Line: "a chapter of notes", LineMatches: []query.Span{{From: 2, To: 9}}},
	}
	if f.order != nil {
		var out []FoundSheet
		for _, id := range f.order(text) {
			for _, sh := range sheets {
				if sh.ID == id {
					out = append(out, sh)
				}
			}
		}
		sheets = out
	}
	return Found{Sheets: sheets, Total: len(sheets)}
}

// CountValues counts each value as many sheets as its name is long, and
// none for one that starts with "no".
func (f *fakeLibrary) CountValues(_, _ string, values []string) map[string]int {
	out := map[string]int{}
	for _, v := range values {
		out[v] = len(v)
		if strings.HasPrefix(v, "no") {
			out[v] = 0
		}
	}
	return out
}

func (f *fakeLibrary) SearchNames(key string) []string {
	switch key {
	case "tag":
		return []string{"work", "weekly"}
	case "key":
		return f.keys
	}
	return nil
}

func (f *fakeLibrary) OpenFound(id, text string, alongside bool) {
	if f.desk != nil {
		openOnDesk(f.desk, sheetPage(id, "Sheet "+id), !alongside)
	}
	f.call("open found " + id + " " + text)
}

func (f *fakeLibrary) TrashedGroups() []GroupItem {
	return []GroupItem{{ID: "3", Name: "Old", Count: 2}}
}
func (f *fakeLibrary) Targets() []MoveTarget {
	if f.groupTree != nil {
		var targets []MoveTarget
		var walk func(parent string, depth int)
		walk = func(parent string, depth int) {
			for _, g := range f.groupTree[parent] {
				targets = append(targets, MoveTarget{ID: g.ID, Group: g, Depth: depth})
				walk(g.ID, depth+1)
			}
		}
		walk("", 0)
		return targets
	}
	return []MoveTarget{{ID: "1", Group: GroupItem{ID: "1", Name: "Inbox", Inbox: true}}, {ID: "2", Group: GroupItem{ID: "2", Name: "Novel"}}}
}
func (f *fakeLibrary) SheetGroup(id string) string {
	if g, ok := f.homes[id]; ok {
		return g
	}
	return "2"
}

func (f *fakeLibrary) NewSheet(group string, index int) {
	f.call(fmt.Sprint("new sheet ", group, " ", index))
}
func (f *fakeLibrary) OpenSheet(id string, alongside bool) {
	if f.desk != nil {
		openOnDesk(f.desk, sheetPage(id, "Sheet "+id), !alongside)
	}
	if alongside {
		f.call("open alongside " + id)
		return
	}
	f.call("open " + id)
}
func (f *fakeLibrary) DuplicateSheet(id string) string {
	f.call("duplicate " + id)
	return id + "-copy"
}
func (f *fakeLibrary) MoveSheet(id, group string, index int) bool {
	if f.fail["move "+id] {
		return false
	}
	f.call("move " + id + " to " + group)
	f.moved = append(f.moved, fmt.Sprint(id, "@", index))
	return true
}
func (f *fakeLibrary) TrashSheet(id string) bool {
	if f.fail["trash "+id] {
		return false
	}
	f.call("trash " + id)
	return true
}
func (f *fakeLibrary) Pin(id string, pinned bool) bool {
	if f.fail["pin "+id] {
		return false
	}
	f.call(fmt.Sprint("pin ", id, " ", pinned))
	if f.pins == nil {
		f.pins = map[string]bool{}
	}
	_, bare, _ := strings.Cut(id, ":")
	f.pins[bare] = pinned
	return true
}
func (f *fakeLibrary) RestoreSheet(id string) bool {
	if f.fail["restore "+id] {
		return false
	}
	f.call("restore " + id)
	return true
}
func (f *fakeLibrary) DeleteSheet(id string) { f.call("delete " + id) }

func (f *fakeLibrary) NewGroup(parent string, index int) string {
	f.call(fmt.Sprint("new group ", parent, " ", index))
	if f.groupTree == nil {
		return "2"
	}
	f.newGroupNo++
	id := fmt.Sprintf("new-group-%d", f.newGroupNo)
	f.groupTree[parent] = append(f.groupTree[parent], GroupItem{ID: id, Name: "Untitled Group"})
	f.groupParent[id] = parent
	for key, groups := range f.groupTree {
		for at := range groups {
			if groups[at].ID == parent {
				groups[at].HasGroups = true
				f.groupTree[key] = groups
				return id
			}
		}
	}
	return "2"
}
func (f *fakeLibrary) RenameGroup(id, name string) bool {
	if f.fail["rename "+id] {
		return false
	}
	f.call("rename " + id + " " + name)
	for key, groups := range f.groupTree {
		for at := range groups {
			if groups[at].ID == id {
				groups[at].Name = name
				f.groupTree[key] = groups
				return true
			}
		}
	}
	return true
}
func (f *fakeLibrary) StyleGroup(id, icon string, color int) bool {
	if f.fail["style "+id] {
		return false
	}
	f.call(fmt.Sprintf("style %s %s %d", id, icon, color))
	for key, groups := range f.groupTree {
		for at := range groups {
			if groups[at].ID == id {
				groups[at].Icon, groups[at].Color = icon, color
				f.groupTree[key] = groups
				return true
			}
		}
	}
	return true
}
func (f *fakeLibrary) KeepAsList(id string, listed bool) bool {
	if f.fail["keep "+id] {
		return false
	}
	f.call(fmt.Sprintf("keep %s as list %v", id, listed))
	if f.listed == nil {
		f.listed = map[string]bool{}
	}
	f.listed[id] = listed
	return true
}

// MoveGroup records the move and, in a tree of groups, makes it: the
// group taken out, then put at index among parent's.
func (f *fakeLibrary) MoveGroup(id, parent string, index int) bool {
	if f.fail["move group "+id] {
		return false
	}
	f.call("move group " + id + " to " + parent)
	if f.groupTree == nil {
		return true
	}
	var moved GroupItem
	for p, groups := range f.groupTree {
		if i := slices.IndexFunc(groups, func(g GroupItem) bool { return g.ID == id }); i >= 0 {
			moved = groups[i]
			f.groupTree[p] = slices.Delete(slices.Clone(groups), i, i+1)
		}
	}
	if moved.ID == "" {
		return false
	}
	siblings := f.groupTree[parent]
	f.groupTree[parent] = slices.Insert(slices.Clone(siblings), max(0, min(index, len(siblings))), moved)
	return true
}
func (f *fakeLibrary) TrashGroup(id string) bool {
	if f.fail["trash group "+id] {
		return false
	}
	f.call("trash group " + id)
	return true
}
func (f *fakeLibrary) NewSmartGroup(name, query string) string {
	f.call("new smart " + name + " " + query)
	f.smart = query
	f.rev++
	return "5"
}
func (f *fakeLibrary) RestoreGroup(id string) bool {
	if f.fail["restore group "+id] {
		return false
	}
	f.call("restore group " + id)
	return true
}
func (f *fakeLibrary) DeleteGroup(id string) { f.call("delete group " + id) }
func (f *fakeLibrary) EmptyTrash()           { f.call("empty trash") }
func (f *fakeLibrary) Export(id string)      { f.call("export " + id) }
func (f *fakeLibrary) SheetInfo(id string) (SheetInfo, bool) {
	f.call("info " + id)
	return f.info, f.info.ID == id
}

func libraryState() (*State, *fakeLibrary) {
	state := openState()
	library := &fakeLibrary{}
	state.Library = library
	return state, library
}

func nestedGroupState() (*State, *fakeLibrary) {
	state, library := libraryState()
	library.groupTree = map[string][]GroupItem{
		"": {
			{ID: "1", Name: "Inbox", Count: 1, Inbox: true},
			{ID: "2", Name: "Novel", HasGroups: true},
		},
		"2": {{ID: "3", Name: "Arc", HasGroups: true}},
		"3": {{ID: "4", Name: "Scene"}},
	}
	library.groupParent = map[string]string{"2": "", "3": "2", "4": "3"}
	return state, library
}

func abs(x float32) float32 { return max(x, -x) }

// fakeSettings is the settings in three categories: Appearance/Theme,
// Editor/Pairs and Editor/Markdown, Keymap/Keys and Keymap/Pages, found by
// their titles; Keys grows as tall as tall says.
type fakeSettings struct {
	tall float32
	// grow is how much taller each section lays itself out each 16 ms
	// from when it is first drawn, as far as tall, as the settings' own
	// measure themselves over the frames after they come in.
	grow        float32
	drawn       map[string]time.Time
	away        int
	pressing    bool
	themeClicks int
	showTheme   bool
}

func (f *fakeSettings) Sections(find SettingsFind) []SettingsSection {
	words := find.Words
	items := []struct{ cat, title string }{
		{"Appearance", "Theme"},
		{"Editor", "Pairs"},
		{"Editor", "Markdown"},
		{"Keymap", "Keys"},
		{"Keymap", "Pages"},
	}
	if f.showTheme {
		items = append(items,
			struct{ cat, title string }{"Appearance", "Fonts"},
			struct{ cat, title string }{"Appearance", "Chrome"},
			struct{ cat, title string }{"Appearance", "Motion"},
		)
	}
	var out []SettingsSection
	for _, item := range items {
		if words == "" || strings.Contains(strings.ToLower(item.title), strings.ToLower(strings.TrimSpace(words))) {
			out = append(out, SettingsSection{ID: item.cat + "/" + item.title, Category: item.cat, Title: item.title,
				Description: "What " + item.title + " does."})
		}
	}
	return out
}

func (f *fakeSettings) SectionView(c *ui.Ctx, _ theme.Theme, id string, _ SettingsFind) {
	ui.Text(c, id+" rows", ui.TextStyle{})
	if f.grow > 0 {
		if f.drawn == nil {
			f.drawn = map[string]time.Time{}
		}
		if _, ok := f.drawn[id]; !ok {
			f.drawn[id] = frameNow(c)
		}
		if h := f.grow * (1 + float32(frameNow(c).Sub(f.drawn[id])/(16*time.Millisecond))); h < f.tall {
			ui.Key(c, "grow", func() {
				ui.Box(c).H(ui.Px(h))
			})
			c.RequestFrame()
		} else {
			ui.Key(c, "grow", func() {
				ui.Box(c).H(ui.Px(f.tall))
			})
		}
		return
	}
	if id == "Appearance/Theme" && f.showTheme {
		btn := ui.Row(c).Size(ui.Px(160), ui.Px(40)).
			Access(ui.Access{Role: input.RoleButton, Label: "Choose Theme", Actions: input.ActionPress}).
			OnClick(func(*ui.InputEvent) { f.themeClicks++ })
		btn.Body(func() { ui.Text(c, "Choose Theme", ui.TextStyle{}) })
		ui.Box(c).H(ui.Px(f.tall))
	}
	if id == "Keymap/Keys" {
		ui.Box(c).H(ui.Px(f.tall))
	}
}

func (f *fakeSettings) Away() { f.away++ }

// KeyName spells a chord by its modifiers' bits and its key's number.
func (f *fakeSettings) KeyName(mods input.Modifiers, key input.Key) (string, bool) {
	return fmt.Sprintf("m%dk%d", mods, key), true
}

func (f *fakeSettings) Pressing(on bool) { f.pressing = on }
