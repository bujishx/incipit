package page

import (
	"math"
	"runtime"
	"time"

	"github.com/caelyreth/incipit/internal/app/keymap"
	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/internal/editor/present"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/motion"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/gfx/text"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/sys/menu"
	"github.com/ekesti/etch/sys/transfer"
	"github.com/ekesti/etch/ui"
)

// CaretMotion controls how the page's text caret moves between positions.
type CaretMotion uint8

const (
	// CaretSmooth glides the caret smoothly (default).
	CaretSmooth CaretMotion = iota
	// CaretFast glides the caret faster so it stays ahead of rapid typing.
	CaretFast
	// CaretInstant places the caret immediately without glide animation.
	CaretInstant
)

// Element draws an editor and takes its input. It keeps what one page's
// view needs between frames: the scroll and a press in progress.
type Element struct {
	Editor *Editor
	// tags is the picker a tag being written opens (tags.go).
	tags tagPicker
	// guessed holds the menu's corrections for the word it was opened on.
	guessed guessed
	// tools are the selection's (selection_tools.go).
	tools toolsState
	// Theme and Prose are the colors and text measures the page shows in.
	Theme theme.Theme
	Prose theme.ProseStyle
	// Top and Bottom are the room above and below the text, and Dock how
	// far up from the view's foot a dock floating over the page reaches:
	// the view fades out there and at its top (edges.go), and a revealed
	// caret's line stays clear of both.
	Top, Bottom, Dock float32
	// LayoutWidth fixes the wrapping viewport independently of animated
	// bounds; Inset places its text within them. Zero follows the actual
	// viewport, as a standalone editor does.
	LayoutWidth, Inset float32
	// Typewriter keeps the caret's line at the viewport's center.
	Typewriter bool
	// CaretMotion controls how the caret glides when moving.
	CaretMotion CaretMotion
	// Keys are the keymap the page's keys resolve through, and its guides
	// show; nil is the defaults (keys).
	Keys *keymap.Keymap
	// defaults are the default keys of the program they were made for,
	// which a page without Keys reads at every key and paint.
	defaults struct {
		program *policy.Program
		keys    *keymap.Keymap
	}
	// UIFontSize sizes the guides' keycaps as the app's controls.
	UIFontSize float32
	// Pictures gives figures their pictures; nil shows each one's place.
	Pictures *Pictures
	// OnScroll, when set, is called when a paint frame advances the scroll
	// offset; returning true requests a view rebuild.
	OnScroll func() bool
	// Inactive disables focusing and caret breathing while the page is offscreen.
	Inactive bool
	// ReduceMotion, when set, augments the OS reduced-motion preference so
	// in-app motion controls disable page animations and caret breathing.
	ReduceMotion func() bool

	cachedTheme   theme.Theme
	cachedPresent present.Theme
	hasTheme      bool

	client *client
	// scroll is the page's offset, which glide moves and a scroll by hand
	// sets; overscroll is its elastic pull past an edge, and wheel the
	// notches of a mouse wheel on their way to the page.
	scroll        float32
	restoreScroll *float32
	glide         motion.Glide
	wheel         motion.Wheel
	overscroll    motion.Elastic

	// revealing is whether the glide under way reveals the caret, which a
	// layout of the page near the view places again (relayout); assistive
	// whether assistive technology reads the page, which then lays out
	// every unit to describe it (accessUnits).
	revealing, assistive bool
	// scrollUnit is a unit targeted by ScrollToUnit while gliding across sketches.
	scrollUnit doc.ID
	// flowIns is the room the rooms' flow is told in, kept between frames.
	flowIns []flowIn

	// ranged is the scroll range the last paint found, and astray whether
	// it shrank past the page, which then glides back in (stepViewport).
	ranged   [2]float32
	astray   bool
	edges    components.EdgeFade
	viewport text.Rect
	windowW  float32
	windowH  float32 // fallback size from c.Size() before first Draw
	column   float32 // the column's left, in the element
	// drag is the press the page holds until it lets go: a control's or
	// the text's (controls.go). menuChosen is whether a secondary click
	// readied the menu since the last press or key, menuOffers whether it
	// was on a control calling up offers; hotKey
	// the control the pointer worked at the last paint, springs the
	// values its objects and controls move, and memos what each unit's
	// kind keeps besides, while the unit is on the page.
	drag         drag
	menuOffers   bool
	menuChosen   bool
	hotKey       controlKey
	springs      springs
	memos        map[memoKey]any
	focusPending bool
	wasFocused   bool
	sugg         suggMotion
	// accept holds the caps of the key that takes a suggestion, for the
	// keymap they were read from (acceptKeys).
	accept struct {
		keys *keymap.Keymap
		caps []string
	}
	// held is until when a scroll by hand holds the page; typewriter and
	// viewH are the mode and the height last followed.
	held       time.Time
	typewriter bool
	viewH      float32

	// still is a page drawn by PaintStill, and print one drawn to print
	// (print.go).
	still bool
	print *printing
	// builds counts the views built of the element (View): a paint of an
	// earlier one, as of a container fading out after the page was built
	// elsewhere, is not the page's to draw.
	builds uint64

	// caret glides between the places the caret is drawn at, in page
	// coordinates. It, the scroll's glide and the caret's breathing move
	// in paint, on frames that paint again without building the view.
	caret motion.Rect
	// selection glides the selection's rows with the caret, in page
	// coordinates.
	selection motion.Selection
	// decos are the decorations the page draws, as last drawn, by
	// identity, so each fades in and out.
	decos      map[decoKey]*shownDeco
	decoInView map[doc.ID]bool
	decoCounts map[decoKey]int
	// decoLayout is the layout decorations were last painted in.
	decoLayout *pageLayout
	// scratch paint slices reused across frames to avoid per-unit slice allocs.
	shownUnits       []shownUnit
	shownSurfacesBuf []shownSurface
	spanColors       []ui.Color
	colorSpans       []ui.TextColorSpan
	dialectPills     [2]dialectPillCache
	// rooms spring each unit's height as a surface in it opens and
	// closes, stepped as the page is painted at paintNow; roomsMoving asks
	// for the next paint. animate is whether motion is wanted, as the
	// last paint found.
	rooms map[doc.ID]*room
	// flow is the page's units on their way (flows.go), and left the units
	// that left it, drawn as they go.
	flow flow
	left []left
	// sizing are the text units whose size moves (sizes.go).
	sizing map[doc.ID]bool
	// roomsOf and forgotOf are the layouts whose units the rooms and the
	// memos were last pruned to: they change only with the layout.
	roomsOf, forgotOf *pageLayout
	paintNow          time.Time
	// frameNow is the time of the frame building or painting the page,
	// which the display's refresh may set earlier than the clock reads:
	// what moves with the scroll is aimed and stepped at it alone, so a
	// glide never starts after the time it is next stepped at.
	frameNow time.Time
	// viewMoving is whether the page's offset still moves (stepViewport),
	// which the caret drawn over the page moves with; acrossMoving and
	// acrossDirty track sideways motion in overflowing units.
	viewMoving   bool
	acrossMoving bool
	acrossDirty  bool
	animate      bool
	roomsMoving  bool
	// roomsSettled is whether every room of roomsOf stood still after the
	// last frame, stepped with motion roomsAnimate.
	roomsSettled bool
	roomsAnimate bool
	// pointer is where the pointer last was, in the element, pointerIn
	// whether it is over the page, and near the unit it is by (controls.go);
	// focused is whether the page had the keys when last painted.
	pointer   components.PtF
	pointerIn bool
	near      doc.ID
	cursor    input.Cursor
	focused   bool
	// drop is the line showing where pictures dragged over the page go,
	// and dropAt the place they would.
	drop   dropLine
	dropAt *doc.Caret

	textSystem   *text.System
	images       ImageStore
	scale        float32
	rev          *ui.State[uint64]
	nowFn        func() time.Time
	contentRef   *ui.Ref
	worldBounds  text.Rect
	canLookUp    bool
	reduceMotion bool
	animating    bool
	caretMoving  bool
}

// NewElement is an element over ed.
func NewElement(ed *Editor) *Element {
	el := &Element{Editor: ed, focusPending: true, rev: ui.NewState[uint64](0)}
	el.client = &client{el: el}
	return el
}

func (el *Element) wake() {
	if el != nil && el.rev != nil {
		el.rev.Touch()
	}
}

func (el *Element) reduceMotionActive() bool {
	return el.reduceMotion || (el.ReduceMotion != nil && el.ReduceMotion())
}

// Focus gives the page the keyboard focus in the next frame.
func (el *Element) Focus() {
	if el == nil {
		return
	}
	el.focusPending = true
	el.wake()
}

// SetTextSystem binds sys to the element and its editor so off-tree elements
// (such as ShowcaseStage) share the host runtime font atlas.
func (el *Element) SetTextSystem(sys *text.System) {
	if el == nil {
		return
	}
	el.textSystem = sys
	if el.Editor != nil {
		el.Editor.SetTextSystem(sys)
	}
}

func (el *Element) metrics(width float32) Metrics {
	col := el.Prose.Measure(width)
	return Metrics{
		Body:    el.Prose.FontSize,
		Spacing: el.Prose.Spacing,
		Width:   col,
		Indent:  el.Prose.FontSize * 1.6,
		// A list's first level steps in less than a quote, its marker
		// near the text's edge.
		ListIndent: el.Prose.FontSize * 0.75,
		Gap:        el.Prose.Leading() * 0.9,
		// The margins less the gutters objects' controls stand in.
		Reach:  max((width-col)/2-el.controlGutter(), 0),
		Window: el.viewHeight(),
		Family: el.Prose.Family,
	}
}

// settle sets each unit's layout as its kind remembers it, stepping it on
// to the paint's time on a frame; it reports whether any still moves.
func (el *Element) settle(pl *pageLayout, frame bool) bool {
	moving := false
	for _, u := range pl.units {
		if u.kind != nil && u.kind.settle(el, u, frame) || u.kind == nil && el.settleAcross(u, frame) {
			moving = true
		}
	}
	return moving
}

// wheelAcross gives the wheel's sideways scroll at a page point to the
// topmost unit whose kind takes it.
func (el *Element) relayout() *pageLayout {
	ed := el.Editor
	w := el.viewWidth()
	m := el.metrics(w)
	if el.still {
		m.Width, m.Reach, m.Window = w, 0, 0
	}
	if el.print != nil {
		m = el.print.metrics(m)
	}
	if !el.hasTheme || el.cachedTheme != el.Theme {
		el.cachedTheme = el.Theme
		el.cachedPresent = Theme(el.Theme)
		if el.print != nil {
			el.cachedPresent = printTheme(el.Theme)
		}
		el.hasTheme = true
	}
	ed.SetStyle(el.cachedTheme, el.cachedPresent, m)
	el.column = max((w-m.Width)/2, 0)
	if el.LayoutWidth > 0 {
		el.column = el.Inset
	}
	el.setWindow()
	ed.cache.pictures, ed.cache.print = el.Pictures, el.print
	was := ed.layout
	pl := ed.Relayout()
	if d := ed.TakeShift(); d != 0 {
		// The page above the view grew as what was sketched there was laid
		// out: the view keeps what it shows.
		el.scroll += d
		el.glide.Shift(d)
	}
	if pl != was && el.glide.Moving() {
		switch {
		case el.revealing:
			// A caret revealed past sketches is placed again as they are laid
			// out: the glide goes on to where it now stands.
			el.revealCaret(pl, el.frameTime())
		case el.scrollUnit != 0:
			el.scrollToUnit(pl, el.scrollUnit, el.frameTime())
		}
	}
	el.settleRooms(pl, el.paintNow, false, el.animate)
	el.settle(pl, false)
	el.applyRestoredScroll(pl)
	return pl
}

// ScrollY is the page's parked scroll offset, without the elastic pull
// of an overscroll in progress.
func (el *Element) Still(width float32) (float32, float32) {
	el.still = true
	el.LayoutWidth = 0
	el.viewport.W = width
	el.Top, el.Bottom, el.Dock = 0, 0, 0
	el.relayout()
	return el.textSize()
}

// PaintStill draws the page Still laid out into r, the caret shown and
// moving as on a page being written.
func (el *Element) PaintStill(p components.VectorPainter, r text.Rect) {
	var now time.Time
	if tp, ok := p.(interface{ Now() time.Duration }); ok && tp.Now() > 0 {
		now = time.Unix(0, 0).Add(tp.Now())
	}
	el.PaintStillAt(p, r, now)
}

// PaintStillAt draws the page Still laid out into r at frame clock now.
func (el *Element) PaintStillAt(p components.VectorPainter, r text.Rect, now time.Time) {
	el.viewport = r
	if !now.IsZero() {
		el.frameNow = now
	}
	el.paint(p, r, true)
	el.paintCaretInView(p, r, true)
}

// Animating reports whether the element's last paint had active motion (caret glide, rooms, scroll, or transitions).
func (el *Element) Animating() bool {
	return el != nil && (el.animating || el.caretMoving)
}

// followPointer has the objects follow the pointer, c timing what waits
// for it to rest.
func (el *Element) followPointer(c components.Clock) {
	for _, u := range el.Editor.layout.units {
		if u.kind != nil {
			u.kind.follow(el, c, u)
		}
	}
}

func (el *Element) textSize() (float32, float32) {
	pl := el.Editor.layout
	if pl == nil {
		return 0, 0
	}
	var w float32
	for _, u := range pl.units {
		for _, s := range u.surfaces {
			w = max(w, u.x+s.x+s.reach)
		}
	}
	return w, pl.height
}

type ctxClock struct {
	c     *ui.Ctx
	delay time.Duration
}

func (cl *ctxClock) Now() time.Time { return time.Unix(0, 0).Add(cl.c.Now()) }

func (cl *ctxClock) After(d time.Duration) {
	if d > 0 && (cl.delay == 0 || d < cl.delay) {
		cl.delay = d
	}
}

func (el *Element) now() time.Time {
	if el.nowFn != nil && !el.still {
		return el.nowFn()
	}
	if !el.frameNow.IsZero() {
		return el.frameNow
	}
	if el.Editor != nil {
		return el.Editor.now()
	}
	return time.Now()
}

func (el *Element) viewFrameNow() time.Time {
	return el.now()
}

// View builds the element.
func (el *Element) View(c *ui.Ctx) {
	ed := el.Editor
	if ed == nil {
		return
	}
	if el.rev == nil {
		el.rev = ui.Use(c, func() *ui.State[uint64] { return ui.NewState[uint64](0) })
	}
	_ = el.rev.Get(c)
	ed.inView++
	defer func() { ed.inView-- }()
	if sys := c.TextSystem(); sys != nil {
		el.textSystem = sys
		ed.SetTextSystem(sys)
	}
	el.images = c.Resources()
	el.scale = c.Scale()
	nowFn := func() time.Time { return time.Unix(0, 0).Add(c.Now()) }
	el.nowFn = nowFn
	el.reduceMotion = c.Env().Preferences.ReduceMotion
	el.animate = !el.reduceMotionActive()
	el.canLookUp = c.CanShowDefinition()
	ed.setWake(el.wake)
	ed.clock = nowFn
	now := nowFn()
	if el.builds == 0 && !ed.active.IsZero() && ed.active.After(now) {
		ed.active = now
	}
	el.assistive = c.Env().AccessibilityOn
	vp := c.Viewport()
	el.windowW, el.windowH = float32(vp.W), float32(vp.H)
	ed.Due(now)
	el.frameNow = now
	pl := el.relayout()
	el.follow(pl, now)
	el.builds++
	build := el.builds
	clk := &ctxClock{c: c}
	focused := false
	contentRef := ui.UseRef(c)
	caretRef := ui.UseRef(c)
	el.contentRef = contentRef
	ui.ZStack(c).Fill().Body(func() {
		el.Pictures.SetWakeIfNil(el.wake)
		reqFrame := el.wake
		reqScrollDraw := func() {
			if el.tools.shown || el.tags.open() {
				el.wake()
				return
			}
			contentRef.RequestDraw()
			caretRef.RequestDraw()
		}
		nonFocusable := false
		components.AttachContextMenu(c, el.Theme, locales.Page(), func(m *components.Menu) {
			el.contextMenu(m, el.canLookUp)
		}, func(innerC *ui.Ctx, target ui.Handle) {
			target.Fill().Body(func() {
				editorRef := ui.UseRef(innerC)
				box := ui.Box(innerC).Ref(editorRef).Fill().
					Access(ui.Access{Role: input.RoleTextField, Label: locales.Page(), Value: el.fieldValue()}).
					Bg(el.Theme.Surface.Page)
				if el.Inactive {
					el.focusPending = false
					focused = false
				} else {
					box = box.Focusable()
					focused = editorRef.IsFocused()
					if !focused && el.focusPending {
						editorRef.Focus(ui.FocusOpts{PreventScroll: true})
						el.focusPending = false
						focused = true
					} else if el.focusPending {
						el.focusPending = false
					}
				}
				if !focused && el.wasFocused {
					ed.cancelPredict()
					if ed.deco.Suggestion != nil {
						ed.Glance(vocab.Input{Intent: profile.SetSuggestion{}, At: time.Unix(0, 0).Add(innerC.Now())})
						pl = el.relayout()
					}
				}
				el.wasFocused = focused
				if !el.Inactive {
					// While the tools read the keys, the page takes their text itself,
					// with no input method composing it (toolKey, toolText).
					if el.tools.keyed() {
						box = box.TextInput(ui.TextInputOpts{
							Purpose:       input.TextPurposeMultiline,
							NoInputMethod: true,
						})
					} else {
						box = box.TextInput(ui.TextInputOpts{
							Client:  el.client,
							Purpose: input.TextPurposeMultiline,
						})
					}
					box = box.OnFocus(func(bool) {
						reqFrame()
					}).OnBlur(func() {
						reqFrame()
					})
				}
				el.takeDrops(box)
				// The objects' controls follow the pointer; what they open moves
				// at the paint's time (step).
				el.near = el.nearAt(el.toPage(el.pointer.X, el.pointer.Y))
				el.followPointer(clk)
				var cur input.Cursor
				if !el.Inactive {
					cur = input.CursorText
				}
				if c, ok := el.cursorAt(el.toPage(el.pointer.X, el.pointer.Y)); ok {
					cur = c
					box = box.Cursor(cur)
				}
				el.cursor = cur
				el.showLookUp(innerC, el.worldBounds)
				box.OnLayout(func(bounds, _ geom.RectF) {
					el.worldBounds = text.Rect{
						X: float32(bounds.X),
						Y: float32(bounds.Y),
						W: float32(bounds.W),
						H: float32(bounds.H),
					}
				}).Input(ui.Input{
					OnPointerHover: func(entered bool, _ *ui.InputEvent) {
						el.pointerIn = entered
						reqFrame()
					},
					OnPointerDown: func(ev *ui.InputEvent) {
						at := el.eventTimeFor(ev)
						el.menuOffers, el.menuChosen = false, false
						el.pointer = components.PtF{X: ev.LocalX, Y: ev.LocalY}
						x, y := el.toPage(ev.LocalX, ev.LocalY)
						secondary := ev.Button == input.ButtonSecondary || (runtime.GOOS == "darwin" && ev.Button == input.ButtonPrimary && ev.Mods&input.ModCtrl != 0)
						if secondary {
							// A secondary click readies the menu for where it is;
							// let it bubble to ContextMenu's target wrapper.
							el.readyMenu(x, y, at)
							reqFrame()
							return
						}
						if ev.Button != input.ButtonPrimary {
							return
						}
						if !el.press(x, y, ev.Clicks, ev.Mods&input.ModShift != 0, at) {
							return
						}
						ev.SetCapture()
						if !el.Inactive {
							editorRef.Focus(ui.FocusOpts{PreventScroll: true})
						}
						reqFrame()
						ev.StopPropagation()
					},
					OnPointerMove: func(ev *ui.InputEvent) {
						at := el.eventTimeFor(ev)
						el.pointer = components.PtF{X: ev.LocalX, Y: ev.LocalY}
						x, y := el.toPage(ev.LocalX, ev.LocalY)
						if el.drag != nil {
							el.drag.move(x, y, at)
							reqFrame()
							ev.StopPropagation()
							return
						}
						was := el.near
						el.near = el.nearAt(x, y)
						var nextCur input.Cursor
						if !el.Inactive {
							nextCur = input.CursorText
						}
						if c, ok := el.cursorAt(x, y); ok {
							nextCur = c
						}
						if was != 0 || el.near != 0 || nextCur != el.cursor {
							reqFrame()
						}
					},
					OnPointerUp: func(ev *ui.InputEvent) {
						ev.ReleaseCapture()
						if el.letGo(false, el.eventTimeFor(ev)) {
							reqFrame()
							ev.StopPropagation()
						}
					},
					OnPointerCancel: func(ev *ui.InputEvent) {
						ev.ReleaseCapture()
						if el.letGo(true, el.eventTimeFor(ev)) {
							reqFrame()
						}
					},
					OnScroll: func(ev *ui.InputEvent) {
						at := el.eventTimeFor(ev)
						sev := *ev
						sev.Kind = ui.EventPointerScroll
						dx := ev.DX
						if ev.Mods&input.ModShift != 0 && dx == 0 {
							dx = ev.DY
						}
						if ev.Precise && !ev.Momentum && ev.DX == 0 && ev.DY == 0 {
							x, y := el.toPage(el.pointer.X, el.pointer.Y)
							el.wheelAcross(x, y, sev, 0, at)
							el.scrollBy(sev, at)
							reqScrollDraw()
							ev.StopPropagation()
							return
						}
						if x, y := el.toPage(el.pointer.X, el.pointer.Y); dx != ev.DX || math.Abs(float64(dx)) > math.Abs(float64(ev.DY)) {
							if el.wheelAcross(x, y, sev, dx, at) {
								reqScrollDraw()
								ev.StopPropagation()
							}
							return
						}
						el.scrollBy(sev, at)
						reqScrollDraw()
						ev.StopPropagation()
					},
					OnPointerLookUp: func(ev *ui.InputEvent) {
						if el.lookUpAt(ev.LocalX, ev.LocalY) {
							reqFrame()
							ev.StopPropagation()
						}
					},
					OnTextInput: func(ev *ui.InputEvent) {
						if el.toolText(ev.Text) {
							ev.PreventDefault()
							ev.StopPropagation()
							reqFrame()
						}
					},
					OnKeyDown: func(ev *ui.InputEvent) {
						at := el.eventTimeFor(ev)
						el.menuOffers, el.menuChosen = false, false
						el.tools.took = false
						if ev.Key == input.KeyEscape && el.letGo(true, at) {
							reqFrame()
							ev.StopPropagation()
							return
						}
						if el.toolKey(ev) {
							reqFrame()
							ev.StopPropagation()
							return
						}
						if ev.Key == input.KeyEscape && el.tools.shown {
							// Escape puts the selection's tools away before it does
							// anything to the selection.
							el.tools.summoned, el.tools.dismissed = false, true
							reqFrame()
							ev.StopPropagation()
							return
						}
						if ed.deco.Composition != nil {
							return
						}
						if el.tagKeys(ev, at) {
							reqFrame()
							ev.StopPropagation()
							return
						}
						if in, ok := el.keyIntent(ev); ok && el.run(in, at) {
							reqFrame()
							ev.StopPropagation()
							return
						}
						if !menu.AppMenuSupported() {
							if cmd, ok := systemKeyCommand(ev, keymap.PlatformCurrent); ok && el.command(cmd, at) {
								reqFrame()
								ev.StopPropagation()
							}
						}
					},
					OnCommand: func(ev *ui.InputEvent) {
						if el.command(ev.Text, el.eventTimeFor(ev)) {
							reqFrame()
							ev.StopPropagation()
						}
					},
					OnCommandEnabled: func(ev *ui.InputEvent) {
						if el.commandEnabled(ev.Text) {
							ev.StopPropagation()
						}
					},
				}).Body(func() {
					ui.Scope(innerC, func(cc *ui.Ctx) {
						ui.Box(cc).Ref(contentRef).Fill().
							Draw(func(p *ui.Canvas, bounds geom.RectF) {
								if build != el.builds || ed.closed {
									return
								}
								r := text.Rect{
									X: float32(bounds.X),
									Y: float32(bounds.Y),
									W: float32(bounds.W),
									H: float32(bounds.H),
								}
								if r.W != el.viewport.W || r.H != el.viewport.H {
									el.viewport = r
									el.relayout()
									el.wake()
								}
								el.viewport = r
								prevScroll := el.scroll
								el.paintAt(p, r, focused, time.Unix(0, 0).Add(p.Now()), !el.reduceMotionActive())
								if (el.tools.shown || el.tags.open()) && (el.viewMoving || el.acrossMoving || el.scroll != prevScroll) {
									el.wake()
								}
								if el.OnScroll != nil && el.scroll != prevScroll && el.OnScroll() {
									el.wake()
								} else if el.animating {
									contentRef.RequestDraw()
									if el.viewMoving || el.acrossMoving || el.roomsMoving {
										caretRef.RequestDraw()
									}
								}
							})
					})
					ui.Box(innerC).Float().Fill().ZOrder(1).PassThrough().Body(func() {
						ui.Box(innerC).Ref(caretRef).Fill().
							DrawOver(func(p *ui.Canvas, bounds geom.RectF) {
								if build != el.builds || ed.closed {
									return
								}
								r := text.Rect{
									X: float32(bounds.X),
									Y: float32(bounds.Y),
									W: float32(bounds.W),
									H: float32(bounds.H),
								}
								paintNow := time.Unix(0, 0).Add(p.Now())
								el.frameNow = paintNow
								el.paintCaretInViewAt(p, r, focused, paintNow)
								el.paintEdges(p, r)
								if el.caretMoving || el.viewMoving || el.acrossMoving {
									caretRef.RequestDraw()
								}
							})
					})
					caretBreathActive := focused && !el.reduceMotionActive() && ed.deco.Composition == nil && el.textGesture() == nil
					if caretBreathActive {
						sel := el.shownSelection()
						caretBreathActive = sel.Kind == doc.SelectText && sel.IsCollapsed()
					}
					ui.Key(innerC, "caret-breath", func() {
						ui.Every(innerC, caretBreathActive, motion.CaretInterval, func() {
							caretRef.RequestDraw()
						})
					})
				})
			})
		}, components.ContextMenuOpts{Focusable: &nonFocusable})
		ui.Key(c, "page-clock", func() {
			ui.After(c, clk.delay > 0, clk.delay, el.wake)
		})
		el.accessUnits(c)
		el.syncTags()
		el.tagPickerView(c, focused)
		el.springs.begin(now, el.animate)
		el.settle(pl, el.tools.shown)
		el.selectionToolsView(c, pl, focused)
	})
}

// fromPage is a page rectangle in element coordinates.
func (el *Element) toPage(x, y float32) (float32, float32) {
	return x - el.column, y - el.Top + el.offset()
}

// fromPage is a page rectangle in element coordinates.
func (el *Element) fromPage(r text.Rect) text.Rect {
	r.X += el.column
	r.Y += el.Top - el.offset()
	return r
}

func (el *Element) caretInElement() text.Rect {
	pl := el.Editor.layout
	if pl == nil {
		return text.Rect{}
	}
	r, ok := pl.caretBox(el.shownSelection().Head, el.Editor.metrics)
	if !ok {
		return text.Rect{}
	}
	return el.fromPage(r)
}

func (el *Element) eventTimeFor(ev *ui.InputEvent) time.Time {
	if ev != nil && ev.Timestamp > 0 {
		return time.Unix(0, 0).Add(ev.Timestamp)
	}
	return el.eventTime()
}

func (el *Element) eventTime() time.Time {
	return el.now()
}

// frameTime is the time of the frame at work on the page (frameNow), or
// the clock's outside one.
func (el *Element) frameTime() time.Time {
	if el.frameNow.IsZero() {
		return el.Editor.now()
	}
	return el.frameNow
}

// --- scrolling ------------------------------------------------------------

// manualHold is how long a scroll by hand holds the page against the
// caret's line.
const manualHold = 650 * time.Millisecond

// scrollMotionPending reports whether any viewport, horizontal, or unit-room
// animation is active or armed before contentBox.Draw advances stepViewport.
func (el *Element) scrollMotionPending() bool {
	return el.viewMoving || el.acrossMoving || el.roomsMoving ||
		el.glide.Moving() || el.wheel.Moving() || el.overscroll.Offset() != 0 || el.astray
}

// offset is where the page is drawn from: its scroll, less its pull past
// an edge.
func (el *Element) stepCaret(pl *pageLayout, now time.Time, animate bool) bool {
	cm, ok := pl.caretMetrics(el.shownSelection().Head)
	if !ok {
		el.caret.Hide()
		return false
	}
	if !el.caret.Shown() {
		// A caret appearing is activity: solid a moment, then breathing,
		// as on a page just opened before any input.
		el.Editor.active = now
	}
	if pc, ok := pl.lookup(el.shownSelection().Head); ok && pc.unit.kind != nil && pc.surface != nil {
		if x, ok := pc.unit.kind.caretX(el, pc.unit, pc.surface); ok {
			cm.rect.X = x
		}
	}
	freq := caretFollow
	switch el.CaretMotion {
	case CaretFast:
		freq = caretFastFollow
	case CaretInstant:
		animate = false
	}
	el.caret.Step(rectF(el.caretShape(cm)), now, freq, animate)
	return el.caret.Moving()
}

// caretAscentShare is the portion of the caret's height reaching above the
// line's baseline; anchoring here keeps mixed-script fallbacks and headings
// optically centered on the baseline rather than dragged by taller descenders.
const caretAscentShare = float32(0.78)

// caretShape is the caret drawn in a text row: two DIPs wide, anchored to
// the line's baseline and scaled to the surface's font size; a gap's bar
// keeps its shape.
func (el *Element) caretShape(cm caretMetric) text.Rect {
	row := cm.rect
	if cm.kind != spotText || row.W > 2 {
		return row
	}
	scale := cm.scale(el.Prose.FontSize)
	height := el.Prose.CaretHeight() * scale
	if cm.hasBaseline {
		return text.Rect{X: row.X, Y: cm.baseline - height*caretAscentShare, W: 2, H: height}
	}
	h := row.H
	if h <= 0 {
		h = el.Prose.LineHeight() * scale
	}
	return text.Rect{X: row.X, Y: row.Y + (h-height)/2 + el.Prose.CaretOffsetY()*scale, W: 2, H: height}
}

// --- input ----------------------------------------------------------------

func (el *Element) handle(ev *ui.InputEvent) bool {
	ed := el.Editor
	at := el.eventTimeFor(ev)
	if ev.Kind == ui.EventPointerDown || ev.Kind == ui.EventKeyDown {
		el.menuOffers, el.menuChosen = false, false
	}
	switch ev.Kind {
	case ui.EventPointerLookUp:
		return el.lookUpAt(ev.LocalX, ev.LocalY)
	case ui.EventPointerDown:
		el.pointer = components.PtF{X: ev.LocalX, Y: ev.LocalY}
		x, y := el.toPage(ev.LocalX, ev.LocalY)
		if ev.Button == input.ButtonSecondary {
			el.readyMenu(x, y, at)
			return false
		}
		if ev.Button != input.ButtonPrimary {
			return false
		}
		if !el.press(x, y, ev.Clicks, ev.Mods&input.ModShift != 0, at) {
			return false
		}
		el.Focus()
		return true
	case ui.EventPointerMove:
		el.pointer = components.PtF{X: ev.LocalX, Y: ev.LocalY}
		x, y := el.toPage(ev.LocalX, ev.LocalY)
		if el.drag != nil {
			el.drag.move(x, y, at)
			return true
		}
		was := el.near
		el.near = el.nearAt(x, y)
		return was != 0 || el.near != 0
	case ui.EventPointerUp:
		return el.letGo(false, at)
	case ui.EventPointerCancel:
		return el.letGo(true, at)
	case ui.EventPointerScroll:
		sev := *ev
		sev.Kind = ui.EventPointerScroll
		dx := ev.DX
		if ev.Mods&input.ModShift != 0 && dx == 0 {
			dx = ev.DY
		}
		if ev.Precise && !ev.Momentum && ev.DX == 0 && ev.DY == 0 {
			x, y := el.toPage(el.pointer.X, el.pointer.Y)
			el.wheelAcross(x, y, sev, 0, at)
			el.scrollBy(sev, at)
			return true
		}
		if x, y := el.toPage(el.pointer.X, el.pointer.Y); dx != ev.DX || math.Abs(float64(dx)) > math.Abs(float64(ev.DY)) {
			return el.wheelAcross(x, y, sev, dx, at)
		}
		el.scrollBy(sev, at)
		return true
	case ui.EventTextInput:
		return el.toolText(ev.Text)
	case ui.EventKeyDown:
		el.tools.took = false
		if ev.Key == input.KeyEscape && el.letGo(true, at) {
			return true
		}
		if el.toolKey(ev) {
			return true
		}
		if ev.Key == input.KeyEscape && el.tools.shown {
			el.tools.summoned, el.tools.dismissed = false, true
			return true
		}
		if ed.deco.Composition != nil {
			return false
		}
		if el.tagKeys(ev, at) {
			return true
		}
		if in, ok := el.keyIntent(ev); ok && el.run(in, at) {
			return true
		}
		if !menu.AppMenuSupported() {
			if cmd, ok := systemKeyCommand(ev, keymap.PlatformCurrent); ok {
				return el.command(cmd, at)
			}
		}
		return false
	case ui.EventCommand:
		return el.command(ev.Text, at)
	}
	return false
}

// command answers an edit-menu command.
func (el *Element) command(name string, at time.Time) bool {
	switch name {
	case "copy":
		return el.Editor.writeClipboard()
	case "pasteAndMatchStyle":
		data := el.Editor.readClipboardData(transfer.Text)
		raw, err := data.Read(transfer.Text)
		if err != nil || len(raw) == 0 {
			return false
		}
		return el.run(vocab.Paste{Text: string(raw)}, at)
	}
	in, ok := menuIntents[name]
	return ok && el.run(in, at)
}

func (el *Element) commandEnabled(name string) bool {
	ed := el.Editor
	if ed == nil || ed.closed {
		return false
	}
	switch name {
	case "copy", "cut":
		sel := ed.Selection()
		if sel.Kind == doc.SelectText && !sel.IsCollapsed() || sel.Kind == doc.SelectCells {
			return true
		}
		slice, txt := ed.copy()
		return !slice.Empty() || txt != ""
	case "paste", "pasteAndMatchStyle":
		return len(ed.clipboardFormats()) > 0
	case "selectAll", "undo", "redo":
		return true
	}
	_, ok := menuIntents[name]
	return ok
}

// --- painting -------------------------------------------------------------

// keys are the keymap the page's keys resolve through: Keys, or the
// defaults of what its program declares, made once for that program.
func (el *Element) keys() *keymap.Keymap {
	if el.Keys != nil {
		return el.Keys
	}
	prog := el.Editor.Engine.Program()
	if el.defaults.program != prog || el.defaults.keys == nil {
		el.defaults.program = prog
		el.defaults.keys = keymap.Default(keymap.Declared(prog.Catalog()))
	}
	return el.defaults.keys
}
