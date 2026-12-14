package window

import (
	"fmt"
	"time"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

// toastWidth is how wide a toast is at the default type size, as narrow
// as a sentence or two reads in.
const toastWidth = 340

// toastSpring moves toasts in, out and along as others come and go.
var toastSpring = components.Settle(components.MotionNormal)

// View shows what was posted since the last frame, and the toasts showing,
// at the window's bottom right, bottom clear of the window's foot. Call it
// once a frame, from the window's view.
func (n *NoticeCenter) View(c *ui.Ctx, semantic theme.Theme, animate bool, bottom float32) {
	if n == nil || c == nil {
		return
	}
	scale := components.UIFontSize(c)
	margin := theme.Space16.DIPs(scale)
	ui.Box(c).
		Fill().
		PassThrough().
		Portal(ui.PortalOpts{ZOrder: 150}).
		Align(ui.AlignEnd, ui.AlignEnd).
		Pad(ui.PadTRBL(margin, margin, bottom+margin, margin)).
		Body(func() {
			ui.Scope(c, func(c *ui.Ctx) {
				n.stateRev().Get(c)
				now := time.Unix(0, 0).Add(c.Now())
				nextDelay, nextTimerKey, snapshot := n.stepEntries(now, animate)

				if nextTimerKey != "" {
					ui.Key(c, nextTimerKey, func() {
						ui.After(c, true, nextDelay, func() {
							n.bump()
						})
					})
				}
				if len(snapshot) == 0 {
					return
				}

				ui.Col(c).
					Align(ui.AlignEnd, ui.AlignStart).
					Gap(theme.Space08.DIPs(scale)).
					OnHover(func(entered bool) {
						n.setHovered(entered)
						n.bump()
					}).
					Body(func() {
						for _, entry := range snapshot {
							entry := entry
							ui.Key(c, fmt.Sprintf("notice-%s-%d", entry.id, entry.seq), func() {
								if !animate {
									noticeToastCard(c, n, entry, semantic, scale, animate, false, ui.Float{})
									return
								}
								ui.Presence(c, !entry.exiting, noticeTransition(animate), func(c *ui.Ctx, ps ui.PresenceState) {
									noticeToastCard(c, n, entry, semantic, scale, animate, !ps.Exiting, ps.Progress)
								})
							})
						}
					})
			})
		})
}

func (n *NoticeCenter) stepEntries(now time.Time, animate bool) (time.Duration, string, []noticeEntry) {
	n.mu.Lock()
	defer n.mu.Unlock()

	var dt time.Duration
	if !n.lastNow.IsZero() && now.After(n.lastNow) {
		dt = now.Sub(n.lastNow)
	}
	n.lastNow = now

	pending := n.pending
	n.pending = nil
	for _, ch := range pending {
		if ch.dismiss != "" {
			n.dismissLocked(ch.dismiss, animate, now)
			continue
		}
		id := ch.notice.id()
		n.seq++
		replaced := false
		for i := range n.entries {
			if n.entries[i].id == id {
				n.entries[i] = noticeEntry{id: id, seq: n.seq, notice: ch.notice}
				replaced = true
				break
			}
		}
		if !replaced {
			n.entries = append(n.entries, noticeEntry{id: id, seq: n.seq, notice: ch.notice})
		}
	}

	if dt > 0 && !n.hovered {
		for i := range n.entries {
			e := &n.entries[i]
			if e.exiting || e.notice.Sticky {
				continue
			}
			e.elapsed += dt
			if e.elapsed >= e.notice.Kind.shown() {
				e.exiting = true
				e.exitAt = now
			}
		}
	}

	const exitCleanup = components.MotionNormal + 50*time.Millisecond
	var soonest time.Duration
	var soonestKey string
	kept := n.entries[:0]
	for _, e := range n.entries {
		if e.exiting {
			if !animate || now.Sub(e.exitAt) >= exitCleanup {
				continue
			}
			rem := exitCleanup - now.Sub(e.exitAt)
			if rem < 0 {
				rem = 0
			}
			if soonestKey == "" || rem < soonest {
				soonest = rem
				soonestKey = fmt.Sprintf("notice-exit-%d", e.seq)
			}
		} else if !e.notice.Sticky && !n.hovered {
			rem := e.notice.Kind.shown() - e.elapsed
			if rem < 0 {
				rem = 0
			}
			if soonestKey == "" || rem < soonest {
				soonest = rem
				soonestKey = fmt.Sprintf("notice-expire-%d", e.seq)
			}
		}
		kept = append(kept, e)
	}
	n.entries = kept
	snap := make([]noticeEntry, len(n.entries))
	copy(snap, n.entries)
	return soonest, soonestKey, snap
}

func noticeToastCard(
	c *ui.Ctx,
	n *NoticeCenter,
	entry noticeEntry,
	semantic theme.Theme,
	scale float32,
	animate bool,
	entering bool,
	progress ui.Float,
) {
	k := scale / theme.DefaultUIFontSize
	shown := entry.notice
	rise := 12 * k
	root := components.ElevatedSurface(
		ui.Row(c),
		semantic, scale, components.PanelElevation,
	).
		W(ui.Px(toastWidth*k)).
		MaxW(ui.Pct(1)).
		Align(ui.AlignStart, ui.AlignStart).
		Gap(theme.Space08.DIPs(scale)).
		Pad(ui.PadTRBL(theme.Space12.DIPs(scale), theme.Space08.DIPs(scale), theme.Space12.DIPs(scale), theme.Space12.DIPs(scale))).
		Access(ui.Access{Role: input.RoleAlert, Label: shown.Title})
	if animate {
		root = root.LayoutTransition(ui.LayoutTransitionOpts{Key: windowFLIPKey(fmt.Sprintf("notice-%s-%d", entry.id, entry.seq)), Position: true, Spring: toastSpring})
	}

	if animate {
		scaleVal := ui.Lerp(c, 0.96, 1, progress)
		root = root.BindOpacity(progress).BindScale(scaleVal)
		if entering {
			root = root.BindTranslateY(ui.Lerp(c, rise, 0, progress))
		}
	}

	root.Body(func() {
		line := theme.RowTitle.LineHeight(scale)
		// The icon stands on the title's line.
		ui.Row(c).H(ui.Px(line)).Align(ui.AlignStart, ui.AlignCenter).Body(func() {
			components.Icon(c, shown.Kind.icon().SVG(), 16*k, shown.Kind.color(semantic))
		})
		ui.Col(c).W(ui.Flex(1)).MinW(ui.Px(0)).
			Gap(theme.Space02.DIPs(scale)).Body(func() {
			components.Label(c, shown.Title, theme.RowTitle, semantic.Text.Default).
				Weight(600)
			if shown.Description != "" {
				components.Label(c, shown.Description, theme.RowNote, semantic.Text.Muted)
			}
			if shown.Action == "" {
				return
			}
			ui.Row(c).Pad(ui.PadTRBL(theme.Space06.DIPs(scale), 0, 0, 0)).Body(func() {
				components.Button{
					Key:     "action",
					Label:   shown.Action,
					Style:   components.FilledButton,
					Size:    components.CompactButton,
					Animate: animate,
					Action: func() {
						if shown.OnAction != nil {
							shown.OnAction()
						}
						n.closeNow(entry.id, animate, time.Unix(0, 0).Add(c.Now()))
						n.bump()
					},
				}.View(c, semantic)
			})
		})
		components.IconButton{
			Key:      "close",
			Label:    locales.Close(),
			Icon:     components.IconClose.SVG(),
			Style:    components.SubtleButton,
			Size:     components.CompactButton,
			IconSize: 14 * k,
			Animate:  animate,
			Action: func() {
				n.closeNow(entry.id, animate, time.Unix(0, 0).Add(c.Now()))
				n.bump()
			},
		}.View(c, semantic).Shrink(0)
	})
}

// noticeTransition brings a toast up into its place and lets it fade where it
// stood; without motion they come and go at once.
func noticeTransition(animate bool) ui.PresenceSpec {
	if !animate {
		snap := ui.SpringSpec{Instant: true}
		return ui.PresenceSpec{Enter: snap, Exit: snap}
	}
	return ui.PresenceSpec{Enter: toastSpring, Exit: toastSpring}
}

func windowFLIPKey(key string) uint64 {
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

func (k NoticeKind) icon() components.IconName {
	switch k {
	case NoticeSuccess:
		return components.IconCheckCircle
	case NoticeWarning:
		return components.IconWarning
	case NoticeError:
		return components.IconError
	}
	return components.IconInfo
}

func (k NoticeKind) color(semantic theme.Theme) ui.Color {
	switch k {
	case NoticeSuccess:
		return semantic.Status.Success.Foreground
	case NoticeWarning:
		return semantic.Status.Warning.Foreground
	case NoticeError:
		return semantic.Status.Danger.Foreground
	}
	return semantic.Status.Info.Foreground
}
