package page

import (
	"slices"
	"strings"
	"time"

	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/present"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/gfx/text"
	kitctrl "ekesti.dev/etch/kit/control"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

// A tag being written opens a picker under it: the notebook's tags its
// name begins or holds, and, where none is it, one that makes it. The
// arrows choose, Return or Tab picks (profile.PickTag), Escape closes it
// until the tag is written in again. It opens only as the tag is typed or
// deleted in, so moving through text past tags never opens it, and it
// closes as the caret leaves the tag. The tag is what the page presents
// in the tag group, so the picker reads what the policy reads.

// tagRowsShown is how many tags the picker offers at most.
const tagRowsShown = 6

// tagKey is a tag where it stands: its slot and its start.
type tagKey struct {
	slot doc.SlotRef
	from int
}

// tagHere is the tag the caret is in: where it stands and its name.
type tagHere struct {
	key  tagKey
	name string
}

// tagRow is one row the picker offers: a tag of the notebook's, or the
// tag being written, made.
type tagRow struct {
	name   string
	create bool
}

// tagPicker is the picker's state: the tag it is open for, its rows as
// last shown and the one chosen.
type tagPicker struct {
	at     *tagHere
	rows   []tagRow
	chosen int
	// steered is whether the keys or the pointer chose the row: until
	// they do, the choice stays on the best match as the name is written,
	// and once they do, it stays on the row chosen while it is offered.
	steered bool
	// placed is whether the side the picker opened on is settled, above
	// whether that side is over the tag: it stays there while the picker
	// is open, so it never jumps across the tag as rows come and go.
	placed, above bool
	// pointer is where the pointer was over the picker last frame, in
	// the page, pointed whether it was over it: only the pointer's moves
	// choose, so rows passing under a resting pointer leave the choice to
	// the keys.
	pointer components.PtF
	pointed bool
}

func (tp *tagPicker) open() bool { return tp.at != nil && len(tp.rows) > 0 }

// tagAt is the tag holding the caret at c, from the start of its name to
// its end, as the page presents it.
func (pl *pageLayout) tagAt(c doc.Caret) (tagHere, bool) {
	slot, from, text, ok := pl.runAt(c, profile.GroupTag)
	if !ok {
		return tagHere{}, false
	}
	return tagHere{key: tagKey{slot: slot, from: from}, name: strings.TrimPrefix(text, string(profile.TagSpelling))}, true
}

// runAt is the text the page presents in group g holding the caret at c,
// past its start: its slot, where it starts and what it reads.
func (pl *pageLayout) runAt(c doc.Caret, g vocab.Group) (doc.SlotRef, int, string, bool) {
	pc, ok := pl.lookup(c)
	if !ok || pc.surface == nil || pc.surface.index >= len(pc.unit.pres.Surfaces) {
		return doc.SlotRef{}, 0, "", false
	}
	off := c.Pos.Offset
	type run struct {
		from, to int
		text     string
	}
	var runs []run
	for _, it := range pc.unit.pres.Surfaces[pc.surface.index].Flow.Items {
		if it.Kind != present.TextRun || !slices.Contains(it.Groups, g) {
			continue
		}
		if n := len(runs); n > 0 && runs[n-1].to == it.From {
			runs[n-1].to, runs[n-1].text = it.To, runs[n-1].text+it.Text
		} else {
			runs = append(runs, run{it.From, it.To, it.Text})
		}
	}
	for _, r := range runs {
		if r.from < off && off <= r.to {
			return pc.surface.slot, r.from, r.text, true
		}
	}
	return doc.SlotRef{}, 0, "", false
}

// tagRows are what the picker offers for the name being written, from the
// notebook's tags, most written first: the tag it already is, then those
// it begins, then those it is in, and, where none is it, the tag made.
func tagRows(tags []string, name string) []tagRow {
	key := profile.TagKey(name)
	var same []tagRow
	var begun, held []tagRow
	for _, tag := range tags {
		switch k := profile.TagKey(tag); {
		case k == key:
			same = append(same, tagRow{name: tag})
		case strings.HasPrefix(k, key):
			begun = append(begun, tagRow{name: tag})
		case strings.Contains(k, key):
			held = append(held, tagRow{name: tag})
		}
	}
	rows := append(append(same[:min(len(same), 1)], begun...), held...)
	rows = rows[:min(len(rows), tagRowsShown)]
	if len(same) == 0 {
		rows = append(rows, tagRow{name: name, create: true})
	}
	return rows
}

// syncTags opens, keeps or closes the picker for the caret as the page now
// stands: it opens for the tag the last input typed or deleted in, stays
// while the caret is in that tag, and closes as the caret leaves it.
func (el *Element) syncTags() {
	ed := el.Editor
	tp := &el.tags
	typed := ed.typed
	ed.typed = false
	sel := ed.Selection()
	here, ok := tagHere{}, false
	if ed.layout != nil && sel.Kind == doc.SelectText && sel.IsCollapsed() {
		here, ok = ed.layout.tagAt(sel.Head)
	}
	switch {
	case !ok:
		tp.close()
		return
	case typed:
		if tp.at == nil || tp.at.key != here.key {
			*tp = tagPicker{}
		}
	case tp.at == nil || tp.at.key != here.key:
		tp.close()
		return
	}
	tp.at = &here
	var tags []string
	if ed.Tags != nil {
		tags = ed.Tags(here.name)
	}
	rows := tagRows(tags, here.name)
	chosen := 0
	if tp.steered && tp.chosen < len(tp.rows) {
		was := tp.rows[tp.chosen]
		if i := slices.IndexFunc(rows, was.same); i >= 0 {
			chosen = i
		} else {
			tp.steered = false
		}
	}
	tp.rows, tp.chosen = rows, chosen
}

// close closes the picker.
func (tp *tagPicker) close() { *tp = tagPicker{} }

// same reports whether row is r as the name being written changes: the
// same tag, or the tag made.
func (r tagRow) same(row tagRow) bool {
	return r.create == row.create && (r.create || profile.TagKey(r.name) == profile.TagKey(row.name))
}

// tagKeys answers the picker's keys while it is open.
func (el *Element) tagKeys(ev *ui.InputEvent, at time.Time) bool {
	tp := &el.tags
	if !tp.open() || ev.Mods&^input.ModShift != 0 {
		return false
	}
	switch ev.Key {
	case input.KeyDown:
		tp.chosen, tp.steered = (tp.chosen+1)%len(tp.rows), true
	case input.KeyUp:
		tp.chosen, tp.steered = (tp.chosen+len(tp.rows)-1)%len(tp.rows), true
	case input.KeyEnter, input.KeyTab:
		el.pickTag(tp.chosen, at)
	case input.KeyEscape:
		tp.close()
	default:
		return false
	}
	return true
}

// pickTag names the tag being written as row i offers.
func (el *Element) pickTag(i int, at time.Time) {
	tp := &el.tags
	if i < 0 || i >= len(tp.rows) {
		return
	}
	name := tp.rows[i].name
	tp.close()
	el.run(profile.PickTag{Name: name}, at)
}

// tagPickerView draws the picker under the tag it is open for, or over it
// where the page has no room below, its first tag's text beginning where
// the tag's does. It is the page's own: outlined, not cast in shadow, and
// each tag in it is shown as the page and the sheet list show one. It
// comes in from the tag and fades out where it stood; its height springs
// as rows come and go, rows open and fold away in place as the others slide,
// and the chosen row's fill slides to it.
func (el *Element) tagPickerView(c *ui.Ctx, focused bool) {
	tp := &el.tags
	pl := el.Editor.layout
	var start text.Rect
	hasStart := false
	if focused && tp.open() && pl != nil {
		start, hasStart = pl.caretBox(doc.Caret{Pos: doc.At(tp.at.key.slot, tp.at.key.from)}, el.Editor.metrics)
	}
	scale := components.UIFontSize(c)
	animate := el.animate
	open := hasStart
	type tagPickerCache struct {
		start text.Rect
		rows  []tagRow
		valid bool
	}
	cache := ui.Use[tagPickerCache](c)
	if open {
		cache.start = start
		cache.rows = append(cache.rows[:0], tp.rows...)
		cache.valid = true
	}
	if !cache.valid {
		return
	}
	rise := -theme.Space04.DIPs(scale)
	if tp.above {
		rise = -rise
	}
	tr := ui.PresenceSpec{
		Enter: ui.SpringSpec{Instant: true},
		Exit:  ui.SpringSpec{Instant: true},
		From:  ui.PresenceVisual{}.Opacity(0).TranslateY(rise),
	}
	if animate {
		glide := components.Glide(components.MotionNormal)
		tr.Enter, tr.Exit = glide, glide
	}
	ui.Presence(c, open, tr, func(c *ui.Ctx, _ ui.PresenceState) {
		rows := cache.rows
		semantic := el.Theme
		metrics := theme.DefaultControls.Scaled(scale)
		pad := theme.Space04.DIPs(scale)
		inset := theme.Space06.DIPs(scale)
		chipPad := theme.Space04.DIPs(scale)
		gap := theme.Space04.DIPs(scale)
		border := components.Rim
		row := metrics.Height
		width := 240 * scale / theme.DefaultUIFontSize
		height := components.Around(float32(len(rows))*row, pad)
		r := el.fromPage(cache.start)
		if open && !tp.placed {
			// The side is chosen for the most rows the picker can show.
			most := components.Around(float32(tagRowsShown+1)*row, pad)
			tp.above = r.Y+r.H+gap+most > el.viewport.H && r.Y-gap-most >= 0
			tp.placed = true
		}
		sp := components.Settle(components.MotionNormal).ForDIP()
		if !animate {
			sp.Instant = true
		}
		var heightCh, chosenTopCh ui.Channel
		ui.Key(c, "tag-height", func() { heightCh = ui.Spring(c, height, sp) })
		ui.Key(c, "tag-chosen", func() { chosenTopCh = ui.Spring(c, pad+float32(tp.chosen)*row, sp) })
		left := max(0, min(r.X-border-pad-inset-chipPad, el.viewport.W-width))
		panel := ui.Col(c).Absolute().
			W(ui.Px(width)).H(ui.Px(height)).PadAll(pad).Clip(ui.ClipRect).
			Access(ui.Access{Role: input.RoleList, Label: locales.Tags()})
		panel.Bind().Height(heightCh)
		if tp.above {
			panel = panel.InsetLeft(left).InsetBottom(el.viewport.H - (r.Y - gap))
		} else {
			panel = panel.Pos(left, r.Y+r.H+gap)
		}
		panel = components.OutlinedSurface(panel, semantic, scale).
			Input(ui.Input{
				OnPointerMove: func(ev *ui.InputEvent) {
					p := components.PtF{X: ev.LocalX, Y: ev.LocalY}
					if tp.pointed && p != tp.pointer {
						if i := int((ev.LocalY - border - pad) / row); i >= 0 && i < len(tp.rows) {
							tp.chosen, tp.steered = i, true
							el.wake()
						}
					}
					tp.pointer, tp.pointed = p, true
				},
				OnPointerHover: func(entered bool, _ *ui.InputEvent) {
					if !entered {
						tp.pointed = false
					}
				},
			})
		panel.Body(func() {
			// The chosen row's fill, under the rows, sliding on L1 as the choice moves.
			chosenBg := ui.Box(c).Absolute().
				InsetLeft(pad).InsetRight(pad).InsetTop(0).H(ui.Px(row)).
				Radius(metrics.PanelRadius - pad).Bg(semantic.GhostElement.Hover).ZOrder(-1)
			chosenBg.Bind().TranslateY(chosenTopCh)
			slide := components.Settle(components.MotionNormal).ForDIP()
			for i, tr := range rows {
				i, tr := i, tr
				key, label := "tag-"+profile.TagKey(tr.name), "#"+tr.name
				if tr.create {
					key, label = "tag-create", locales.CreateTag(tr.name)
				}
				var states input.AccessStates = input.AccessFocusable
				if i == tp.chosen {
					states |= input.AccessSelected
				}
				ui.Key(c, key, func() {
					btn := kitctrl.Button(c, func() {
						el.pickTag(i, el.eventTime())
						el.Focus()
						el.wake()
					}, kitctrl.ButtonOpts{
						Label:         label,
						PreserveFocus: true,
					}).
						H(ui.Px(row)).W(ui.Pct(1)).Shrink(0).
						PadXY(inset, 0).Align(ui.AlignSpaceBetween, ui.AlignCenter).
						Gap(theme.Space06.DIPs(scale)).
						Bg(ui.Transparent()).
						Access(ui.Access{Role: input.RoleListItem, Label: label, States: states, Actions: input.ActionPress})
					if animate {
						btn = btn.Animate(ui.Anim{Key: tagFLIPKey(key), Props: ui.AnimPos, Spring: slide})
					}
					btn.Body(func() {
						components.TagChip(c, "#"+tr.name, theme.TextSmall, chipPad, width, semantic.Tag.Background, semantic.Tag.Foreground)
						if tr.create {
							ui.Row(c).Gap(theme.Space04.DIPs(scale)).Align(ui.AlignStart, ui.AlignCenter).Shrink(0).Body(func() {
								components.Icon(c, components.IconPlus.SVG(), theme.RowMeta.Size(scale), semantic.Text.Muted)
								components.CenteredLabel(c, locales.Create(), theme.RowMeta, semantic.Text.Muted)
							})
						}
					})
				})
			}
		})
	})
}

func tagFLIPKey(key string) uint64 {
	var h uint64 = 14695981039346656037
	for i := 0; i < len(key); i++ {
		h ^= uint64(key[i])
		h *= 1099511628211
	}
	if h == 0 {
		return 1
	}
	return h
}
