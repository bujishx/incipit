package shell

import (
	"fmt"
	"image"
	"math"
	"testing"
	"time"

	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
	"ekesti.dev/etch/ui/uitest"
)

// liveNodeBounds reads the live L1-evaluated ScreenBounds of the best visible
// matching node for label from Dev().TreeSnapshot() WITHOUT calling rev.Touch(),
// so it never forces an L2 rebuild during L1 flight tests.
func liveNodeBounds(tv *uitest.TestRoot, label string) (geom.RectF, bool) {
	snap := tv.Root().Dev().TreeSnapshot()
	byID := make(map[ui.NodeID]ui.DevNodeInfo, len(snap))
	for _, n := range snap {
		byID[n.ID] = n
	}
	effOpacity := func(n ui.DevNodeInfo) float32 {
		op := n.Opacity
		if op == 0 {
			op = 1
		}
		for pid := n.Parent; pid != 0; {
			p, ok := byID[pid]
			if !ok {
				break
			}
			if p.Opacity > 0 {
				op *= p.Opacity
			}
			pid = p.Parent
		}
		return op
	}
	// Prefer the LAST match (entering cards are emitted after exiting cards)
	// and skip hidden/transparent exiting nodes.
	var best, fallback geom.RectF
	hasBest, hasFallback := false, false
	for _, n := range snap {
		if n.Label != label && n.Text != label {
			continue
		}
		b := n.ScreenBounds
		if b.W <= 0 || b.H <= 0 {
			b = n.Bounds
		}
		if b.W <= 0 || b.H <= 0 {
			continue
		}
		if effOpacity(n) < 0.05 {
			continue
		}
		if n.Label == label && n.Role != input.RoleText && n.Role != input.RoleGroup {
			best, hasBest = b, true
		} else {
			fallback, hasFallback = b, true
		}
	}
	if hasBest {
		return best, true
	}
	return fallback, hasFallback
}

// liveTextBounds finds the visible Text node whose text equals txt (preferring
// the last match so entering cards take precedence over exiting ones).
func liveTextBounds(tv *uitest.TestRoot, txt string) (geom.RectF, bool) {
	snap := tv.Root().Dev().TreeSnapshot()
	var best geom.RectF
	ok := false
	for _, n := range snap {
		if n.Kind != "Text" || n.Text != txt {
			continue
		}
		b := n.ScreenBounds
		if b.W <= 0 || b.H <= 0 {
			b = n.Bounds
		}
		if b.W > 0 && b.H > 0 {
			best, ok = b, true
		}
	}
	return best, ok
}

// hasBackdropBlurNode reports whether pillBackdrop currently has any visible
// blur/tint layer mounted under pill-backdrop.
func hasBackdropBlurNode(tv *uitest.TestRoot) bool {
	for _, n := range tv.Root().Dev().TreeSnapshot() {
		if n.Kind == "Box" && n.PassThrough && n.Bounds.X == 0 && n.Bounds.W > 500 && n.Bounds.Y == 0 && n.Bounds.H > 40 && n.Opacity > 0.01 && n.HasBg {
			return true
		}
	}
	return false
}

// Bug #3 regression: returning from scrolled Settings (pill pinned at top with
// active top backdrop blur) to the Field must immediately initialize
// starts["scroll"] on Frame 0, interpolate shiftOrigin scroll in lockstep with
// shiftPillY on L1, clear the top blur promptly, avoid any settle-frame card
// teleport, and emit zero per-frame L2 rebuild storms or DevWarnings.
func TestScrolledSettingsToFieldShiftMovesCardsPillAndBackdropInLockstep(t *testing.T) {
	t.Parallel()
	for _, trigger := range []string{"Home", "Hide settings", "Remove Settings"} {
		t.Run(trigger, func(t *testing.T) {
			t.Parallel()
			state, library := libraryState()
			state.Appearance.Motion = true
			library.desk = state
			library.groupTree = map[string][]GroupItem{
				"": {
					{ID: "1", Name: "Inbox", Count: 1, Inbox: true},
					{ID: "2", Name: "Novel", Count: 1},
					{ID: "3", Name: "Essays", Count: 1},
					{ID: "4", Name: "Journal", Count: 1},
				},
			}
			library.rev++
			state.AppSettings = &fakeSettings{tall: 1200, showTheme: true}
			state.ShowField()

			builds := 0
			tester := newShellTester(t, func(c *ui.Ctx) {
				builds++
				state.View(c)
			}, 1260, 850)
			settle(tester)

			restPill, ok := liveNodeBounds(tester.tv, "Search")
			if !ok {
				t.Fatal("missing Search pill at rest")
			}
			restInbox, ok := liveNodeBounds(tester.tv, "Inbox")
			if !ok {
				t.Fatal("missing Inbox card at rest")
			}
			restNovel, ok := liveNodeBounds(tester.tv, "Novel")
			if !ok {
				t.Fatal("missing Novel card at rest")
			}

			// Enter Settings -> Appearance and scroll down until pill pins at top.
			if err := tester.Click("Show settings"); err != nil {
				t.Fatal(err)
			}
			settle(tester)
			if err := tester.Click("Appearance"); err != nil {
				t.Fatal(err)
			}
			settle(tester)
			for range 12 {
				tester.Scroll(600, 600, 0, 60)
				tester.Frame()
			}
			tester.Scroll(600, 600, 0, 0)
			settle(tester)

			if state.field.scroll <= 200 || state.field.stuck <= 0.95 || state.field.stuckFoot {
				t.Fatalf("expected scrolled Settings with top-pinned pill: scroll=%v stuck=%v foot=%v",
					state.field.scroll, state.field.stuck, state.field.stuckFoot)
			}
			scrolledScroll := state.field.scroll
			pillScrolled, ok := liveNodeBounds(tester.tv, "Search")
			if !ok || pillScrolled.Y >= restPill.Y-150 {
				t.Fatalf("expected pinned pill near top before returning to Field: scrolled=%+v rest=%+v", pillScrolled, restPill)
			}

			tester.tv.Root().Dev().ClearDiagnostics()
			if err := tester.Click(trigger); err != nil {
				t.Fatalf("click %q: %v", trigger, err)
			}
			// Run Frame 0 right after the click event (no rev.Touch()).
			tester.tv.StepFrame(0)
			buildsAfterStart := builds

			// Frame 0 invariants: shiftActive with starts["scroll"] immediately
			// initialized (no 1-frame defer) and shiftOrigin interpolating scroll.
			if !state.field.shiftActive {
				t.Fatalf("expected shiftActive=true immediately after %q", trigger)
			}
			stScroll, hasScrollStart := state.field.starts["scroll"]
			if !hasScrollStart {
				t.Fatalf("expected starts[\"scroll\"] initialized on Frame 0 after %q", trigger)
			}
			if abs32(stScroll.from-scrolledScroll) > 1 || stScroll.to != 0 {
				t.Fatalf("unexpected starts[\"scroll\"] = %+v, want from≈%v to=0", stScroll, scrolledScroll)
			}
			if originDelta := state.field.shiftOrigin[1].Y - state.field.shiftOrigin[0].Y; originDelta < scrolledScroll-80 {
				t.Fatalf("shiftOrigin.Y must interpolate scroll delta (got %.1f -> %.1f, delta=%.1f for scroll=%.1f)",
					state.field.shiftOrigin[0].Y, state.field.shiftOrigin[1].Y, originDelta, scrolledScroll)
			}
			if pillDelta := state.field.shiftPillY[1] - state.field.shiftPillY[0]; pillDelta < 150 {
				t.Fatalf("shiftPillY must interpolate top -> center (got %.1f -> %.1f)",
					state.field.shiftPillY[0], state.field.shiftPillY[1])
			}

			// Step pure L1 frames without rev.Touch() and sample 16ms, 100ms, 200ms,
			// plus every frame through settle to guard against any final teleport.
			type sample struct {
				ms    int
				pillY float64
				cardY float64
				stuck float32
			}
			var samples []sample
			var prevPillY, prevCardY float64
			var hasPrev bool
			var maxPillStep, maxCardStep float64
			var s16, s32, s100, s200 sample
			var got16, got32, got100, got200 bool

			for step := 1; step <= 65; step++ {
				tester.tv.StepFrame(16 * time.Millisecond)
				ms := step * 16
				pillB, okP := liveNodeBounds(tester.tv, "Search")
				inboxB, okI := liveNodeBounds(tester.tv, "Inbox")
				novelB, okN := liveNodeBounds(tester.tv, "Novel")
				if !okP || !okI || !okN {
					t.Fatalf("t=%dms: missing live bounds (pill=%v inbox=%v novel=%v)", ms, okP, okI, okN)
				}
				cur := sample{ms: ms, pillY: pillB.Y, cardY: inboxB.Y, stuck: state.field.stuck}
				samples = append(samples, cur)

				if hasPrev {
					pStep := math.Abs(pillB.Y - prevPillY)
					cStep := math.Abs(inboxB.Y - prevCardY)
					maxPillStep = max(maxPillStep, pStep)
					maxCardStep = max(maxCardStep, cStep)
					// Late-flight / settle frames must never teleport cards or pill.
					if ms >= 300 && cStep > 25 {
						t.Fatalf("t=%dms: card teleported by %.1fpx (prev=%.1f now=%.1f shiftActive=%v)",
							ms, cStep, prevCardY, inboxB.Y, state.field.shiftActive)
					}
				}
				prevPillY, prevCardY, hasPrev = pillB.Y, inboxB.Y, true

				// Verify cards stay on their proper side of the pill mid-flight once visible.
				if ms >= 100 {
					for name, restCard := range map[string]geom.RectF{"Inbox": restInbox, "Novel": restNovel} {
						curCard := inboxB
						if name == "Novel" {
							curCard = novelB
						}
						if restCard.Y > restPill.Y+restPill.H {
							if curCard.Y < pillB.Y+pillB.H-20 {
								t.Fatalf("t=%dms: below-pill card %s stuck too high overlapping pill (cardY=%.1f pill=[%.1f..%.1f] restCardY=%.1f)",
									ms, name, curCard.Y, pillB.Y, pillB.Y+pillB.H, restCard.Y)
							}
						} else if restCard.Y+restCard.H < restPill.Y {
							if curCard.Y+curCard.H > pillB.Y+20 {
								t.Fatalf("t=%dms: above-pill card %s overlapped pill (cardBottom=%.1f pillY=%.1f)",
									ms, name, curCard.Y+curCard.H, pillB.Y)
							}
						}
					}
				}

				switch step {
				case 1:
					s16, got16 = cur, true
				case 2: // 32ms: first L2 Observe(c) tick of pill-backdrop after 16ms L1 step
					s32, got32 = cur, true
				case 6: // 96ms ≈ 100ms
					s100, got100 = cur, true
				case 13: // 208ms ≈ 200ms
					s200, got200 = cur, true
					if hasBackdropBlurNode(tester.tv) {
						t.Fatalf("t=%dms: top backdrop blur should have cleared by 200ms (stuck=%v)", ms, state.field.stuck)
					}
				}
			}
			midFlightRebuilds := builds - buildsAfterStart
			if !got16 || !got32 || !got100 || !got200 {
				t.Fatalf("missing mid-flight samples")
			}

			// Verify smooth progression at 16ms -> 32ms -> 100ms -> 200ms -> rest.
			if s32.stuck >= 0.85 {
				t.Fatalf("t=32ms: expected stuck to start clearing promptly, got %v", s32.stuck)
			}
			if s100.stuck >= 0.15 {
				t.Fatalf("t=100ms: expected top blur stuck < 0.15, got %v", s100.stuck)
			}
			if s200.stuck >= 0.01 {
				t.Fatalf("t=200ms: expected top blur stuck < 0.01, got %v", s200.stuck)
			}
			if s16.pillY <= pillScrolled.Y+5 {
				t.Fatalf("t=16ms: expected pill to start moving immediately from %.1f, got %.1f", pillScrolled.Y, s16.pillY)
			}
			if !(s16.pillY < s100.pillY-30 && s100.pillY < s200.pillY-30) {
				t.Fatalf("pill did not advance smoothly across 16ms/100ms/200ms: 16ms=%.1f 100ms=%.1f 200ms=%.1f rest=%.1f",
					s16.pillY, s100.pillY, s200.pillY, restPill.Y)
			}
			if !(s16.cardY < s100.cardY-30 && s100.cardY < s200.cardY-30) {
				t.Fatalf("cards did not advance smoothly in lockstep across 16ms/100ms/200ms: 16ms=%.1f 100ms=%.1f 200ms=%.1f rest=%.1f",
					s16.cardY, s100.cardY, s200.cardY, restInbox.Y)
			}
			if midFlightRebuilds > 6 {
				t.Fatalf("expected zero per-frame L2 rebuild storms during flight, got %d root builds across 65 frames", midFlightRebuilds)
			}

			settle(tester)
			if state.field.scroll != 0 || state.field.stuck != 0 || state.field.shiftActive {
				t.Fatalf("expected clean settled state: scroll=%v stuck=%v shiftActive=%v",
					state.field.scroll, state.field.stuck, state.field.shiftActive)
			}
			finalPill, _ := liveNodeBounds(tester.tv, "Search")
			finalInbox, _ := liveNodeBounds(tester.tv, "Inbox")
			if math.Abs(finalPill.Y-restPill.Y) > 0.5 || math.Abs(finalInbox.Y-restInbox.Y) > 0.5 {
				t.Fatalf("settled layout mismatch: pill=%.1f (want %.1f) inbox=%.1f (want %.1f) maxSteps=(%.1f,%.1f) samples=%d",
					finalPill.Y, restPill.Y, finalInbox.Y, restInbox.Y, maxPillStep, maxCardStep, len(samples))
			}
			tester.tv.AssertNoDevWarnings(t)
		})
	}
}

// Mid-flight interruption, active overscroll during shift, and list-mode scroll
// shifts must all snapshot live progress and interpolate shiftOrigin cleanly.
func TestFieldShiftMidFlightInterruptOverscrollAndListScroll(t *testing.T) {
	t.Parallel()

	t.Run("mid-flight-interrupt-snapshots-live-scroll", func(t *testing.T) {
		t.Parallel()
		state, _, tester := onField(t, 1260, 850)
		state.Appearance.Motion = true
		state.AppSettings = &fakeSettings{tall: 1200, showTheme: true}
		settle(tester)

		if err := tester.Click("Show settings"); err != nil {
			t.Fatal(err)
		}
		settle(tester)
		if err := tester.Click("Appearance"); err != nil {
			t.Fatal(err)
		}
		settle(tester)
		for range 12 {
			tester.Scroll(600, 600, 0, 60)
			tester.Frame()
		}
		tester.Scroll(600, 600, 0, 0)
		settle(tester)
		scrolledScroll := state.field.scroll
		if scrolledScroll <= 200 {
			t.Fatalf("expected scroll > 200, got %v", scrolledScroll)
		}

		// Start shift back to Home via Hide settings (remembers Appearance scroll).
		if err := tester.Click("Hide settings"); err != nil {
			t.Fatal(err)
		}
		tester.tv.StepFrame(0)
		// Advance ~112ms purely on L1 without forcing L2 rebuilds.
		for range 7 {
			tester.tv.StepFrame(16 * time.Millisecond)
		}

		// Interrupt mid-flight back to Settings -> Appearance (remembered at scrolledScroll).
		state.FindSettings("")
		state.intoSettings("Appearance", "", stageRect{})
		state.markDirty()
		tester.tv.StepFrame(16 * time.Millisecond)

		st, ok := state.field.starts["scroll"]
		if !ok {
			t.Fatalf("expected starts[\"scroll\"] after mid-flight interruption")
		}
		if !(st.from > 20 && st.from < scrolledScroll-20) {
			t.Fatalf("mid-flight interrupt did not snapshot live scroll progress: from=%v (old=%v, to=%v)",
				st.from, scrolledScroll, st.to)
		}
		if abs32(st.to-scrolledScroll) > 1 {
			t.Fatalf("expected reverse shift target ≈ %v, got %v", scrolledScroll, st.to)
		}
		settle(tester)
		if abs32(state.field.scroll-scrolledScroll) > 1 {
			t.Fatalf("expected settled scroll ≈ %v, got %v", scrolledScroll, state.field.scroll)
		}
		tester.tv.AssertNoDevWarnings(t)
	})

	t.Run("overscroll-absorbed-into-shift-origin", func(t *testing.T) {
		t.Parallel()
		state, _, tester := onField(t, 1260, 850)
		state.Appearance.Motion = true
		state.AppSettings = &fakeSettings{tall: 1200, showTheme: true}
		settle(tester)

		if err := tester.Click("Show settings"); err != nil {
			t.Fatal(err)
		}
		settle(tester)
		if err := tester.Click("Appearance"); err != nil {
			t.Fatal(err)
		}
		settle(tester)
		// Scroll past the bottom edge so active overscroll is non-zero.
		for range 40 {
			tester.Scroll(600, 600, 0, 80)
		}
		overBefore := state.field.axis.Overscroll()
		scrollVisBefore := state.field.scroll - overBefore
		if overBefore == 0 {
			t.Fatalf("expected active overscroll before clicking Home (scroll=%v hi=%v)", state.field.scroll, state.field.hi)
		}

		if err := tester.Click("Home"); err != nil {
			t.Fatal(err)
		}
		tester.tv.StepFrame(0)
		if state.field.axis.Overscroll() != 0 {
			t.Fatalf("expected overscroll absorbed on Frame 0 of shift, got %v", state.field.axis.Overscroll())
		}
		st, ok := state.field.starts["scroll"]
		if !ok || abs32(st.from-scrollVisBefore) > 5 || st.to != 0 {
			t.Fatalf("expected starts[\"scroll\"] from visual scroll ≈ %v to 0, got %+v (ok=%v)", scrollVisBefore, st, ok)
		}
		settle(tester)
		if state.field.scroll != 0 || state.field.axis.Overscroll() != 0 {
			t.Fatalf("expected settled scroll=0 overscroll=0, got scroll=%v over=%v", state.field.scroll, state.field.axis.Overscroll())
		}
		tester.tv.AssertNoDevWarnings(t)
	})

	t.Run("list-mode-shift-interpolates-scroll-origin", func(t *testing.T) {
		t.Parallel()
		state, baseLib, tester := onField(t, 1260, 850)
		state.Appearance.Motion = true
		sl := &sortableFakeLib{fakeLibrary: baseLib}
		for i := range 50 {
			sl.rows = append(sl.rows, SheetItem{
				ID:      fmt.Sprintf("ls%02d", i),
				Title:   fmt.Sprintf("Note %c %02d", 'A'+(i*7)%26, i),
				Words:   ((i * 137) % 900) + 20,
				Updated: time.Date(2026, 12, 18-(i%15), 10, i, 0, 0, time.UTC),
				Created: time.Date(2026, 11, 1+(i%25), 10, i, 0, 0, time.UTC),
			})
		}
		state.Library = sl
		state.toggleList()
		state.SetFieldQuery("$sort:created")
		settle(tester)
		if state.field.scroll < 150 {
			t.Fatalf("expected list $sort:created settled near bottom (scroll >= 150), got %v (lo=%v hi=%v)",
				state.field.scroll, state.field.lo, state.field.hi)
		}
		startScroll := state.field.scroll

		// Switch to $sort:title (homes to top: scroll == 0) during a list shift.
		state.SetFieldQuery("$sort:title")
		state.markDirty()
		tester.tv.StepFrame(16 * time.Millisecond)

		if !state.field.shiftActive {
			t.Fatal("expected list sort change to start an L1 shift")
		}
		st, ok := state.field.starts["scroll"]
		if !ok || abs32(st.from-startScroll) > 1 || st.to != 0 {
			t.Fatalf("expected list shift starts[\"scroll\"] from≈%v to=0, got %+v (ok=%v)", startScroll, st, ok)
		}
		if delta := state.field.shiftOrigin[1].Y - state.field.shiftOrigin[0].Y; abs32(delta-startScroll) > 1 {
			t.Fatalf("listed shiftOrigin.Y must interpolate scroll %.1f -> 0 (got %.1f -> %.1f, delta=%.1f)",
				startScroll, state.field.shiftOrigin[0].Y, state.field.shiftOrigin[1].Y, delta)
		}
		settle(tester)
		if state.field.scroll != 0 {
			t.Fatalf("expected list $sort:title settled at scroll=0, got %v", state.field.scroll)
		}
		tester.tv.AssertNoDevWarnings(t)
	})

	t.Run("standalone-homing-clears-on-place-change-and-hands-off-into-shift", func(t *testing.T) {
		t.Parallel()
		state, _, tester := onField(t, 1260, 850)
		state.Appearance.Motion = true
		state.AppSettings = &fakeSettings{tall: 1200, showTheme: true}
		settle(tester)

		// Enter Appearance and scroll down.
		if err := tester.Click("Show settings"); err != nil {
			t.Fatal(err)
		}
		settle(tester)
		if err := tester.Click("Appearance"); err != nil {
			t.Fatal(err)
		}
		settle(tester)
		for range 12 {
			tester.Scroll(600, 600, 0, 60)
			tester.Frame()
		}
		tester.Scroll(600, 600, 0, 0)
		settle(tester)
		scrolledScroll := state.field.scroll
		if scrolledScroll <= 200 {
			t.Fatalf("expected scroll > 200, got %v", scrolledScroll)
		}

		// Remember Editor at the exact same scroll offset so switching directly to
		// Editor while standalone homing is active sets s.field.home = (to != scroll) = false.
		state.field.places = remember(state.field.places, placeKey(false, "$settings $in:Editor"), scrolledScroll)

		// Start standalone homing (scroll: scrolledScroll -> 0) and let it enter L1 flight.
		state.homeward()
		state.markDirty()
		tester.tv.StepFrame(0)                     // seeds scroll spring, sets homing=true
		tester.tv.StepFrame(16 * time.Millisecond) // starts standalone homingCh
		if !state.field.homing || state.field.shiftActive {
			t.Fatalf("expected standalone homing in flight: homing=%v shiftActive=%v", state.field.homing, state.field.shiftActive)
		}
		for range 4 {
			tester.tv.StepFrame(16 * time.Millisecond)
		}

		// Switch place to Editor (recalled scroll == stale s.field.scroll => home=false).
		state.intoSettings("Editor", "", stageRect{})
		state.markDirty()
		tester.tv.StepFrame(0)
		if state.field.homing || state.field.homingCh != (ui.Channel{}) {
			t.Fatalf("expected homing cleared when home=false on place change, got homing=%v", state.field.homing)
		}
		settle(tester)
		if state.field.homing {
			t.Fatal("standalone homing must not resurrect after shift settles")
		}

		// Now start standalone homing again, advance until homingCh is well along
		// toward 0 (or settled), and transition into Home (shift with home=true).
		state.homeward()
		state.markDirty()
		tester.tv.StepFrame(0)
		tester.tv.StepFrame(16 * time.Millisecond)
		for range 20 {
			tester.tv.StepFrame(16 * time.Millisecond)
		}
		// Trigger a shift to Home while homing is handing off.
		state.SetFieldQuery("")
		state.field.next = change{depth: stageUp}
		state.markDirty()
		tester.tv.StepFrame(0)
		if state.field.homing {
			t.Fatal("expected standalone homing released on handoff into shift")
		}
		if st, ok := state.field.starts["scroll"]; ok && st.from >= scrolledScroll-50 {
			t.Fatalf("expected shift handoff from live/settled homingCh (< %v), got stale from=%v", scrolledScroll-50, st.from)
		}
		settle(tester)
		if state.field.scroll != 0 || state.field.homing {
			t.Fatalf("expected clean rest at scroll=0 homing=false, got scroll=%v homing=%v", state.field.scroll, state.field.homing)
		}
		tester.tv.AssertNoDevWarnings(t)
	})
}

// End-to-end verification in Incipit of Etch 84bbdf01 on Retina 2x:
// entering a Field group (stageDown) and returning home (stageUp, 1.08 -> 1.0
// card scale inside CacheScaled) must keep crisp bitmap glyph rendering with
// uniform stroke weight between late-flight (shiftActive=true) and settled
// (shiftActive=false), with zero DevWarnings.
func TestFieldGroupEnterExitRetinaTextKeepsUniformBitmapWeight(t *testing.T) {
	t.Parallel()
	state, library := libraryState()
	state.Appearance.Motion = true
	library.desk = state
	state.ShowField()

	const (
		w     = 960
		h     = 680
		scale = 2.0
	)
	rev := ui.NewState[uint64](0)
	tv, err := uitest.NewTestRoot(func(c *ui.Ctx) {
		_ = rev.Get(c)
		state.View(c)
	}, uitest.TestRootOpts{
		Width:   w,
		Height:  h,
		Scale:   scale,
		Backend: uitest.BackendSoftware,
	})
	if err != nil {
		t.Fatalf("NewTestRoot: %v", err)
	}
	defer tv.Close()
	on := true
	tv.OverrideEnv(uitest.EnvOverride{Focused: &on, Active: &on})
	tv.SetAccessibility(true)

	stepSettle := func() {
		rev.Touch()
		tv.StepFrame(16 * time.Millisecond)
		for range 80 {
			tv.StepFrame(16 * time.Millisecond)
			st := tv.IdleStatus()
			if !tv.FramePending() && st.ActiveChannels == 0 && st.ActiveInteractiveLeases == 0 {
				break
			}
		}
	}

	// inkMass sums per-pixel contrast against the card background inside rect
	// (in DIPs, converted to physical pixels by scale). Switching from native
	// KindGlyphRun to unhinted KindCurve or mismatched rasterScale shifts this
	// mass sharply when shiftActive turns off.
	inkMass := func(img *image.NRGBA, dip geom.RectF) (mass float64, bgLum float64) {
		x0 := max(0, int(math.Floor(dip.X*scale)))
		y0 := max(0, int(math.Floor(dip.Y*scale)))
		x1 := min(img.Bounds().Dx(), int(math.Ceil((dip.X+dip.W)*scale)))
		y1 := min(img.Bounds().Dy(), int(math.Ceil((dip.Y+dip.H)*scale)))
		if x1 <= x0 || y1 <= y0 {
			return 0, 0
		}
		lumAt := func(x, y int) float64 {
			i := img.PixOffset(x, y)
			r, g, b := float64(img.Pix[i]), float64(img.Pix[i+1]), float64(img.Pix[i+2])
			return (0.2126*r + 0.7152*g + 0.0722*b) / 255.0
		}
		// Sample border pixels of the text box for card ground luminance.
		bgLum = lumAt(x0, y0)
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				diff := math.Abs(lumAt(x, y) - bgLum)
				if diff > 0.04 {
					mass += diff
				}
			}
		}
		return mass, bgLum
	}

	stepSettle()

	// 1. Enter Novel group (stageDown: exiting cards scale 1.0 -> 1.08, Chapter 0.92 -> 1.0).
	novelBtn, ok := tv.FindByText("Novel")
	if !ok {
		t.Fatal("missing Novel group on Field")
	}
	tv.Click(novelBtn)
	tv.StepFrame(0)
	// Step mid-flight during stageDown and verify Chapter renders crisp text.
	for range 12 {
		tv.StepFrame(16 * time.Millisecond)
	}
	if !state.field.shiftActive {
		t.Fatal("expected shiftActive=true mid-flight entering Novel")
	}
	chapMid, ok := liveTextBounds(tv, "Chapter")
	if !ok {
		t.Fatal("missing Chapter text node mid-flight in Novel group")
	}
	midEnterMass, _ := inkMass(tv.Screenshot(), chapMid)
	if midEnterMass < 15 {
		t.Fatalf("expected crisp rendered glyphs for Chapter mid-flight (inkMass=%.1f rect=%+v)", midEnterMass, chapMid)
	}
	stepSettle()

	// 2. Return Home (stageUp: Inbox/Novel cards scale 1.08 -> 1.0 inside CacheScaled).
	tv.Root().Dev().ClearDiagnostics()
	state.goHome()
	rev.Touch()
	tv.StepFrame(0)
	if !state.field.shiftActive {
		t.Fatal("expected shiftActive=true on goHome stageUp")
	}
	// Step to late-flight (~480ms): shiftActive is STILL true (Bind().Scale + CacheScaled
	// active near ~1.005x and opacity ~0.99), just before settle turns off shiftActive.
	for range 30 {
		tv.StepFrame(16 * time.Millisecond)
	}
	if !state.field.shiftActive {
		t.Fatal("expected shiftActive still active at ~480ms so Bind().Scale+CacheScaled can be compared to settled")
	}
	inboxLate, ok := liveTextBounds(tv, "Inbox")
	if !ok {
		t.Fatal("missing Inbox label late-flight during goHome")
	}
	lateMass, _ := inkMass(tv.Screenshot(), inboxLate)
	if lateMass < 15 {
		t.Fatalf("expected crisp rendered glyphs for Inbox late-flight (inkMass=%.1f rect=%+v)", lateMass, inboxLate)
	}

	// Now settle so shiftActive becomes false (static 1.0x KindGlyphRun, no CacheScaled).
	stepSettle()
	if state.field.shiftActive {
		t.Fatal("expected shiftActive=false after settle")
	}
	inboxSettled, ok := liveTextBounds(tv, "Inbox")
	if !ok {
		t.Fatal("missing Inbox label after settle")
	}
	settledMass, _ := inkMass(tv.Screenshot(), inboxSettled)
	if settledMass < 15 {
		t.Fatalf("expected crisp rendered glyphs for Inbox at rest (inkMass=%.1f rect=%+v)", settledMass, inboxSettled)
	}
	relDiff := math.Abs(lateMass-settledMass) / max(settledMass, 1)
	if relDiff > 0.15 {
		t.Fatalf("Inbox glyph ink weight jumped between late-flight 1.08->1.0 (%.1f) and settled 1.0 (%.1f): relDiff=%.2f > 0.15",
			lateMass, settledMass, relDiff)
	}
	tv.AssertNoDevWarnings(t)
}
