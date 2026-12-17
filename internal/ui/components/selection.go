package components

import (
	"time"

	"github.com/caelyreth/incipit/internal/ui/motion"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/ui"
)

const (
	selectionGlide = float32(30)
	selectionFade  = float32(24)
	selectionPress = float32(60)
)

// SelectionStyle is how a list paints its shared selection highlight.
type SelectionStyle struct {
	Fill        ui.Color
	Marker      ui.Color
	Border      ui.Color
	Radius      float32
	Picked      ui.Color
	PickedHover ui.Color
	Ring        ui.Color
	RingOutset  float32
}

// NavigationSelection is the shared highlight style for navigation lists.
func NavigationSelection(c *ui.Ctx, semantic theme.Theme) SelectionStyle {
	return SelectionStyle{
		Fill:        semantic.Surface.Chosen,
		Marker:      semantic.Accent.Foreground,
		Radius:      theme.DefaultControls.Scaled(UIFontSize(c)).Radius,
		Picked:      semantic.Accent.Muted,
		PickedHover: semantic.Accent.Hint,
		Ring:        semantic.Accent.Strong,
	}
}

// SelectionTrack is a list's shared selection highlight: one background
// behind the rows that glides from the old selected row to the new one,
// fades in where a selection appears and fades out where it leaves.
type SelectionTrack struct {
	selectionHighlight
	list      geom.RectF
	animate   bool
	listRef   *ui.Ref
	now       time.Duration
	scale     float32
	rowBounds map[ui.NodeKey]geom.RectF
	observed  map[ui.NodeKey]bool

	marker      selectionHighlight
	markKey     ui.NodeKey
	markerKey   ui.NodeKey
	markerHeld  bool
	markerPress motion.Spring

	picks   []pickedRow
	blocks  []pickBlock
	beneath []beneathRow
	ring    []string

	ringShown  []string
	ringRuns   []geom.RectF
	ringAmount motion.Spring
}

type selectionHighlight struct {
	target  geom.RectF
	marked  bool
	known   bool
	hidden  bool
	axes    [4]motion.Spring
	opacity motion.Spring
	started bool
}

// TrackSelection attaches the shared highlight to list. Call it before the
// list's children; a selected row then marks itself on the returned track.
func TrackSelection(c *ui.Ctx, list ui.Handle, style SelectionStyle, animate bool) *SelectionTrack {
	track := ui.Use(c, func() *SelectionTrack {
		return &SelectionTrack{
			listRef:   ui.NewRef(),
			rowBounds: make(map[ui.NodeKey]geom.RectF),
			observed:  make(map[ui.NodeKey]bool),
		}
	})
	if c != nil {
		track.now = c.Now()
		track.scale = max(1, c.Scale())
	} else {
		track.scale = 1
	}
	track.marked, track.known, track.hidden, track.animate = false, false, false, animate
	track.markKey, track.markerKey = 0, 0
	track.marker.marked, track.marker.known, track.markerHeld = false, false, false
	track.picks, track.beneath, track.ring = track.picks[:0], track.beneath[:0], nil
	clear(track.observed)

	list.Ref(track.listRef)
	list.OnLayout(func(bounds, _ geom.RectF) {
		track.list = bounds
		if len(track.rowBounds) > len(track.observed) {
			for k := range track.rowBounds {
				if !track.observed[k] {
					delete(track.rowBounds, k)
				}
			}
		}
	})
	list.Draw(func(cv *ui.Canvas, rect geom.RectF) {
		if now := cv.Now(); now > 0 {
			track.now = now
		}
		track.paint(cv, rect, style)
		track.paintBeneath(cv, rect, style)
		track.paintPicks(cv, rect, style)
	})
	list.DrawOver(func(cv *ui.Canvas, rect geom.RectF) {
		if now := cv.Now(); now > 0 {
			track.now = now
		}
		track.paintMarker(cv, rect, style)
		track.paintRing(cv, rect, style)
	})
	return track
}

func (t *SelectionTrack) observe(row ui.Handle) {
	k := row.Key()
	if k == 0 || t.observed[k] {
		return
	}
	t.observed[k] = true
	row.OnLayout(func(bounds, _ geom.RectF) {
		t.rowBounds[k] = bounds
	})
}

func (t *SelectionTrack) frameNow() time.Time {
	return time.Unix(0, 0).Add(t.now)
}

func (t *SelectionTrack) requestFrame() {
	if t.listRef != nil {
		t.listRef.RequestDraw()
	}
}

// Mark records row as the selected one.
func (t *SelectionTrack) Mark(row ui.Handle) {
	if t == nil {
		return
	}
	t.observe(row)
	t.marked = true
	t.markKey = row.Key()
	bounds := t.relative(row)
	if bounds.W <= 0 || bounds.H <= 0 || t.list.W <= 0 {
		return
	}
	t.target = bounds
	t.known = true
}

// Hide keeps the highlight from showing this frame while tracking Target.
func (t *SelectionTrack) Hide() {
	if t != nil {
		t.hidden = true
	}
}

// HoldMarker brings the marker to row and lengthens it for this frame's press or drag.
func (t *SelectionTrack) HoldMarker(row ui.Handle) {
	if t != nil {
		t.observe(row)
		t.markerHeld, t.marker.marked = true, true
		t.markerKey = row.Key()
		bounds := t.relative(row)
		if bounds.W > 0 && bounds.H > 0 && t.list.W > 0 {
			t.marker.target, t.marker.known = bounds, true
		}
	}
}

// Opacity is the highlight's current fade.
func (t *SelectionTrack) Opacity() float32 {
	if t == nil || !t.started {
		return 0
	}
	return t.opacity.Value()
}

// Rect is the highlight's current geometry, relative to the list.
func (t *SelectionTrack) Rect() geom.RectF {
	if t == nil {
		return geom.RectF{}
	}
	return t.selectionHighlight.rect()
}

func (t *selectionHighlight) rect() geom.RectF {
	if !t.started {
		return geom.RectF{}
	}
	return geom.RectF{
		X: float64(t.axes[0].Value()), Y: float64(t.axes[1].Value()),
		W: float64(t.axes[2].Value()), H: float64(t.axes[3].Value()),
	}
}

// At reports whether the highlight has reached row.
func (t *SelectionTrack) At(row ui.Handle) bool {
	if t == nil {
		return false
	}
	t.observe(row)
	if !t.started || t.opacity.Value() < 0.99 {
		return false
	}
	want, got := t.relative(row), t.Rect()
	return want.W > 0 &&
		abs32(float32(got.X-want.X)) < 1 && abs32(float32(got.Y-want.Y)) < 1 &&
		abs32(float32(got.W-want.W)) < 1 && abs32(float32(got.H-want.H)) < 1
}

// relative is row's geometry as last laid out, relative to the list.
func (t *SelectionTrack) relative(row ui.Handle) geom.RectF {
	return t.relativeKey(row.Key())
}

func (t *SelectionTrack) relativeKey(key ui.NodeKey) geom.RectF {
	if key == 0 || t.list.W <= 0 {
		return geom.RectF{}
	}
	bounds, ok := t.rowBounds[key]
	if !ok {
		return geom.RectF{}
	}
	bounds.X -= t.list.X
	bounds.Y -= t.list.Y
	return bounds
}

func (t *SelectionTrack) paint(p VectorPainter, rect geom.RectF, style SelectionStyle) {
	if !t.known && t.markKey != 0 {
		if bounds := t.relativeKey(t.markKey); bounds.W > 0 && bounds.H > 0 {
			t.target = bounds
			t.known = true
		}
	}
	box, alpha, moving := t.selectionHighlight.step(t.frameNow(), t.animate)
	if moving {
		t.requestFrame()
	}
	if alpha <= 0.001 {
		return
	}
	box.X += rect.X
	box.Y += rect.Y
	radii := [4]float32{style.Radius, style.Radius, style.Radius, style.Radius}
	p.FillRoundedRect(box, radii, style.Fill.ScaleAlpha(alpha))
	if style.Border.Premul()[3] > 0 {
		p.Border(box, radii, 1, style.Border.ScaleAlpha(alpha))
	}
}

func (t *SelectionTrack) paintMarker(p VectorPainter, rect geom.RectF, style SelectionStyle) {
	if style.Marker.Premul()[3] == 0 {
		return
	}
	now := t.frameNow()
	if !t.markerHeld {
		t.marker.marked, t.marker.known = t.marked, t.known
		if t.known {
			t.marker.target = t.target
		}
	} else if !t.marker.known && t.markerKey != 0 {
		if bounds := t.relativeKey(t.markerKey); bounds.W > 0 && bounds.H > 0 {
			t.marker.target, t.marker.known = bounds, true
		}
	}
	if !t.marker.started {
		t.markerPress = motion.NewUnitSpring(0, now)
	}
	box, alpha, moving := t.marker.step(now, t.animate)
	press := float32(0)
	if t.markerHeld {
		press = 1
	}
	if !t.animate {
		t.markerPress = motion.NewUnitSpring(press, now)
	}
	press = t.markerPress.Step(press, now, selectionPress)
	if moving || (t.animate && t.markerPress.Moving()) {
		t.requestFrame()
	}
	if alpha <= 0.001 {
		return
	}
	box.X += rect.X
	box.Y += rect.Y
	paintSelectionMarker(p, box, style.Marker.ScaleAlpha(alpha), press)
}

func (t *selectionHighlight) step(now time.Time, animate bool) (geom.RectF, float32, bool) {
	visible := t.marked && (t.known || t.started)
	if !t.started {
		if !t.known {
			if t.marked {
				return geom.RectF{}, 0, true
			}
			return geom.RectF{}, 0, false
		}
		t.place(t.target, 0, now)
		t.started = true
	}
	if t.hidden {
		if visible {
			t.place(t.target, 1, now)
		}
		return geom.RectF{}, 0, false
	}
	if visible && t.opacity.Target() < 1 {
		if t.opacity.Value() <= 0.01 {
			t.place(t.target, t.opacity.Value(), now)
		} else {
			t.opacity = motion.NewUnitSpring(t.opacity.Value(), now)
		}
	}
	opacity := float32(0)
	if visible {
		opacity = 1
	}
	values := [4]float32{float32(t.target.X), float32(t.target.Y), float32(t.target.W), float32(t.target.H)}
	if !animate {
		t.place(t.target, opacity, now)
	}
	current := [4]float32{}
	for index := range t.axes {
		current[index] = t.axes[index].Step(values[index], now, selectionGlide)
	}
	alpha := t.opacity.Step(opacity, now, selectionFade)
	moving := t.opacity.Moving()
	for index := range t.axes {
		moving = moving || t.axes[index].Moving()
	}
	return geom.RectF{
		X: float64(current[0]), Y: float64(current[1]),
		W: float64(max(0, current[2])), H: float64(max(0, current[3])),
	}, alpha, animate && moving
}

func paintSelectionMarker(p VectorPainter, row geom.RectF, color ui.Color, press float32) {
	const width = 3
	inset := float32(row.H) * (0.28 - 0.14*max(0, min(press, 1)))
	p.FillRoundedRect(geom.RectF{
		X: row.X,
		Y: row.Y + float64(inset),
		W: width,
		H: float64(max(0, float32(row.H)-2*inset)),
	}, [4]float32{width / 2, width / 2, width / 2, width / 2}, color)
}

func (t *selectionHighlight) place(rect geom.RectF, opacity float32, now time.Time) {
	for index, value := range [4]float32{float32(rect.X), float32(rect.Y), float32(rect.W), float32(rect.H)} {
		t.axes[index] = motion.NewSpring(value, now)
	}
	t.opacity = motion.NewUnitSpring(opacity, now)
}
