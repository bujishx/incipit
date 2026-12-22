package page

import (
	"slices"
	"strings"
	"time"
	"unicode"

	"ekesti.dev/etch/gfx/text"
	kitctrl "ekesti.dev/etch/kit/control"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/policies/slash"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
)

// Typing "/" at the start of a text block opens a command picker to switch
// block format or insert a block. The picker opens only as text is typed or
// deleted (never when navigating onto an existing line), filters live by
// localized label or short command alias, and closes on space, Escape, or
// leaving the prefix.

const slashRowsShown = 10

type slashHere struct {
	slot  doc.SlotRef
	to    int
	query string
}

type slashRow struct {
	id      string
	label   string
	binding string
	hint    string
	on      bool
}

type slashPicker struct {
	at       *slashHere
	rows     []slashRow
	chosen   int
	steered  bool
	placed   bool
	above    bool
	pointer  components.PtF
	pointed  bool
	enabledOf *policy.Program
	enabled   bool
}

func (sp *slashPicker) open() bool { return sp.at != nil && len(sp.rows) > 0 }
func (sp *slashPicker) close() {
	of, en := sp.enabledOf, sp.enabled
	*sp = slashPicker{enabledOf: of, enabled: en}
}

func (el *Element) slashEnabled() bool {
	if el == nil || el.Editor == nil || el.Editor.Engine == nil {
		return false
	}
	prog := el.Editor.Engine.Program()
	if prog == nil {
		return false
	}
	if el.slash.enabledOf == prog {
		return el.slash.enabled
	}
	en := false
	for _, p := range prog.Catalog().Policies {
		if p.ID == slash.ID {
			en = p.Enabled
			break
		}
	}
	el.slash.enabledOf, el.slash.enabled = prog, en
	return en
}

// slashAt reports whether the collapsed caret c stands inside a line-start
// "/query" command prefix on a non-code text block.
func (el *Element) slashAt(pl *pageLayout, c doc.Caret) (slashHere, bool) {
	if pl == nil || el.Editor == nil || el.Editor.Engine == nil {
		return slashHere{}, false
	}
	pc, ok := pl.lookup(c)
	if !ok || pc.surface == nil || pc.surface.index != 0 || pc.unit.pres.Object || pc.unit.pres.Kind == profile.Code {
		return slashHere{}, false
	}
	n, ok := el.Editor.Engine.Snapshot().Node(pc.surface.slot.Node)
	if !ok {
		return slashHere{}, false
	}
	content := n.Slot(pc.surface.slot.Slot).Content()
	off := c.Pos.Offset
	if off < 1 || off > content.Len() || off > 32 {
		return slashHere{}, false
	}
	prefix := content.FlatRange(0, off)
	if len(prefix) == 0 || prefix[0] != '/' {
		return slashHere{}, false
	}
	for _, r := range prefix[1:] {
		if unicode.IsSpace(r) || r == 0 {
			return slashHere{}, false
		}
	}
	return slashHere{slot: pc.surface.slot, to: off, query: prefix[1:]}, true
}

type slashMeta struct {
	hint    string
	aliases []string
}

var slashOrder = []string{
	"blocks.heading1",
	"blocks.heading2",
	"blocks.heading3",
	"lists.bullet",
	"lists.numbered",
	"blocks.quote",
	"blocks.codeBlock",
	"blocks.paragraph",
	"figures.insert",
	"table.insert",
}

var slashAliases = map[string]slashMeta{
	"blocks.heading1":  {hint: "h1", aliases: []string{"h1", "heading1", "#", "标题1"}},
	"blocks.heading2":  {hint: "h2", aliases: []string{"h2", "heading2", "##", "标题2"}},
	"blocks.heading3":  {hint: "h3", aliases: []string{"h3", "heading3", "###", "标题3"}},
	"lists.bullet":     {hint: "ul", aliases: []string{"ul", "bullet", "list", "-", "无序", "列表"}},
	"lists.numbered":   {hint: "ol", aliases: []string{"ol", "numbered", "ordered", "number", "1.", "有序", "列表"}},
	"blocks.quote":     {hint: "quote", aliases: []string{"q", "quote", "blockquote", ">", "引用"}},
	"blocks.codeBlock": {hint: "code", aliases: []string{"code", "codeblock", "pre", "fence", "```", "代码"}},
	"blocks.paragraph": {hint: "p", aliases: []string{"p", "paragraph", "text", "body", "正文", "段落"}},
	"figures.insert":   {hint: "image", aliases: []string{"image", "img", "picture", "photo", "图片"}},
	"table.insert":     {hint: "table", aliases: []string{"table", "tbl", "grid", "表格"}},
}

func slashRank(id string) int {
	if i := slices.Index(slashOrder, id); i >= 0 {
		return i
	}
	return len(slashOrder)
}

func slashRows(groups []components.ToolGroup, query string) []slashRow {
	var all []components.Tool
	for _, g := range groups {
		if g.Key != profile.KindOffers.ID && g.Key != profile.InsertOffers.ID {
			continue
		}
		for _, t := range g.Tools {
			if t.Enabled {
				all = append(all, t)
			}
		}
	}
	slices.SortStableFunc(all, func(a, b components.Tool) int {
		return slashRank(a.ID) - slashRank(b.ID)
	})

	q := strings.ToLower(strings.TrimSpace(query))
	var exact, prefix, contains []slashRow
	for _, t := range all {
		meta := slashAliases[t.ID]
		row := slashRow{
			id:      t.ID,
			label:   t.Label,
			binding: t.Binding,
			hint:    meta.hint,
			on:      t.On,
		}
		if q == "" {
			exact = append(exact, row)
			continue
		}
		lbl := strings.ToLower(t.Label)
		matched := 0
		switch {
		case lbl == q:
			matched = 1
		case strings.HasPrefix(lbl, q):
			matched = 2
		case strings.Contains(lbl, q):
			matched = 3
		}
		for _, a := range meta.aliases {
			al := strings.ToLower(a)
			switch {
			case al == q:
				matched = 1
			case strings.HasPrefix(al, q) && (matched == 0 || matched > 2):
				matched = 2
			case strings.Contains(al, q) && matched == 0:
				matched = 3
			}
		}
		switch matched {
		case 1:
			exact = append(exact, row)
		case 2:
			prefix = append(prefix, row)
		case 3:
			contains = append(contains, row)
		}
	}
	rows := append(append(exact, prefix...), contains...)
	if len(rows) > slashRowsShown {
		rows = rows[:slashRowsShown]
	}
	return rows
}

func (el *Element) syncPickers() {
	ed := el.Editor
	typed := ed.typed
	ed.typed = false
	el.syncTagsWith(typed)
	el.syncSlashWith(typed)
}

func (el *Element) syncSlash() {
	ed := el.Editor
	typed := ed.typed
	ed.typed = false
	el.syncSlashWith(typed)
}

func (el *Element) syncSlashWith(typed bool) {
	ed := el.Editor
	sp := &el.slash
	if !el.slashEnabled() || ed == nil || ed.deco.Composition != nil {
		sp.close()
		return
	}
	sel := ed.Selection()
	here, ok := slashHere{}, false
	if ed.layout != nil && sel.Kind == doc.SelectText && sel.IsCollapsed() {
		here, ok = el.slashAt(ed.layout, sel.Head)
	}
	switch {
	case !ok:
		sp.close()
		return
	case typed:
		if sp.at == nil || sp.at.slot != here.slot {
			sp.close()
		}
	case sp.at == nil || sp.at.slot != here.slot:
		sp.close()
		return
	}
	rows := slashRows(el.Tools(vocab.SurfaceDock), here.query)
	if len(rows) == 0 {
		sp.close()
		return
	}
	sp.at = &here
	chosen := 0
	if sp.steered && sp.chosen < len(sp.rows) {
		was := sp.rows[sp.chosen].id
		if i := slices.IndexFunc(rows, func(r slashRow) bool { return r.id == was }); i >= 0 {
			chosen = i
		} else {
			sp.steered = false
		}
	}
	sp.rows, sp.chosen = rows, chosen
}

func (el *Element) slashKeys(ev *ui.InputEvent, at time.Time) bool {
	sp := &el.slash
	if !sp.open() || ev.Mods&^input.ModShift != 0 {
		return false
	}
	switch ev.Key {
	case input.KeyDown:
		sp.chosen, sp.steered = (sp.chosen+1)%len(sp.rows), true
	case input.KeyUp:
		sp.chosen, sp.steered = (sp.chosen+len(sp.rows)-1)%len(sp.rows), true
	case input.KeyEnter, input.KeyTab:
		el.pickSlash(sp.chosen, at)
	case input.KeyEscape:
		sp.close()
	default:
		return false
	}
	return true
}

func (el *Element) pickSlash(i int, at time.Time) {
	sp := &el.slash
	if sp.at == nil || i < 0 || i >= len(sp.rows) {
		return
	}
	to := sp.at.to
	row := sp.rows[i]
	sp.close()
	el.run(profile.PickSlash{To: to}, at)
	el.run(vocab.Command{ID: vocab.CommandID(row.id)}, at)
}

func (el *Element) slashPickerView(c *ui.Ctx, focused bool) {
	sp := &el.slash
	pl := el.Editor.layout
	var start text.Rect
	hasStart := false
	if focused && sp.open() && pl != nil {
		start, hasStart = pl.caretBox(doc.Caret{Pos: doc.At(sp.at.slot, 0)}, el.Editor.metrics)
	}
	scale := components.UIFontSize(c)
	animate := el.animate
	open := hasStart
	type slashPickerCache struct {
		start text.Rect
		rows  []slashRow
		valid bool
	}
	cache := ui.Use[slashPickerCache](c)
	if open {
		cache.start = start
		cache.rows = append(cache.rows[:0], sp.rows...)
		cache.valid = true
	}
	if !cache.valid {
		return
	}
	rise := -theme.Space04.DIPs(scale)
	if sp.above {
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
		k := scale / theme.DefaultUIFontSize
		metrics := theme.DefaultControls.Scaled(scale)
		pad := theme.Space04.DIPs(scale)
		inset := theme.Space08.DIPs(scale)
		gap := theme.Space04.DIPs(scale)
		border := components.Rim
		rowH := metrics.Height
		width := 240 * k
		height := components.Around(float32(len(rows))*rowH, pad)
		r := el.fromPage(cache.start)
		if open && !sp.placed {
			most := components.Around(float32(min(len(rows), slashRowsShown))*rowH, pad)
			sp.above = r.Y+r.H+gap+most > el.viewport.H && r.Y-gap-most >= 0
			sp.placed = true
		}
		spring := components.Settle(components.MotionNormal).ForDIP()
		if !animate {
			spring.Instant = true
		}
		var heightCh, chosenTopCh ui.Channel
		ui.Key(c, "slash-height", func() { heightCh = ui.Spring(c, height, spring) })
		ui.Key(c, "slash-chosen", func() { chosenTopCh = ui.Spring(c, pad+float32(sp.chosen)*rowH, spring) })
		left := max(0, min(r.X-border-pad, el.viewport.W-width))
		panel := ui.Col(c).Absolute().
			W(ui.Px(width)).H(ui.Px(height)).PadAll(pad).Clip(ui.ClipRect).
			Access(ui.Access{Role: input.RoleMenu, Label: locales.PoliciesSlash()})
		panel.Bind().Height(heightCh)
		if sp.above {
			panel = panel.InsetLeft(left).InsetBottom(el.viewport.H - (r.Y - gap))
		} else {
			panel = panel.Pos(left, r.Y+r.H+gap)
		}
		panel = panel.Apply(components.RaisedSurface(semantic, scale)).
			Input(ui.Input{
				OnPointerMove: func(ev *ui.InputEvent) {
					p := components.PtF{X: ev.LocalX, Y: ev.LocalY}
					if sp.pointed && p != sp.pointer {
						if i := int((ev.LocalY - border - pad) / rowH); i >= 0 && i < len(sp.rows) {
							sp.chosen, sp.steered = i, true
							el.wake()
						}
					}
					sp.pointer, sp.pointed = p, true
				},
				OnPointerHover: func(entered bool, _ *ui.InputEvent) {
					if !entered {
						sp.pointed = false
					}
				},
			})
		panel.Body(func() {
			chosenBg := ui.Box(c).Absolute().
				InsetLeft(pad).InsetRight(pad).InsetTop(0).H(ui.Px(rowH)).
				Radius(metrics.PanelRadius - pad).Bg(semantic.GhostElement.Hover).ZOrder(-1)
			chosenBg.Bind().TranslateY(chosenTopCh)
			slide := components.Settle(components.MotionNormal).ForDIP()
			markSize := 14 * k
			for i, sr := range rows {
				i, sr := i, sr
				var states input.AccessStates = input.AccessFocusable
				if i == sp.chosen {
					states |= input.AccessSelected
				}
				if sr.on {
					states |= input.AccessChecked
				}
				ui.Key(c, "slash-"+sr.id, func() {
					btn := kitctrl.Button(c, func() {
						el.pickSlash(i, el.eventTime())
						el.Focus()
						el.wake()
					}, kitctrl.ButtonOpts{
						Label:         sr.label,
						Role:          input.RoleMenuItem,
						States:        states,
						PreserveFocus: true,
					}).
						H(ui.Px(rowH)).W(ui.Pct(1)).Shrink(0).
						PadXY(inset, 0).Align(ui.AlignStart, ui.AlignCenter).
						Gap(theme.Space08.DIPs(scale)).
						Bg(ui.Transparent())
					if animate {
						btn = btn.Animate(ui.Anim{Key: components.FLIPKey("slash-" + sr.id), Props: ui.AnimPos, Spring: slide})
					}
					btn.Body(func() {
						ui.Box(c).Size(ui.Px(markSize), ui.Px(markSize)).Shrink(0).Body(func() {
							if sr.on {
								components.Icon(c, components.IconCheck.SVG(), markSize, semantic.Accent.Foreground)
							}
						})
						components.CenteredLabel(c, sr.label, theme.TextSmall, semantic.Text.Default).W(ui.Flex(1))
						if sr.binding != "" {
							components.CenteredLabel(c, sr.binding, theme.TextXSmall, semantic.Text.Muted).Shrink(0)
						} else if sr.hint != "" {
							components.CenteredLabel(c, "/"+sr.hint, theme.TextXSmall, semantic.Text.Muted).Shrink(0)
						}
					})
				})
			}
		})
	})
}
