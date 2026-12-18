package settings

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/caelyreth/incipit/internal/app/markdown"
	appupdater "github.com/caelyreth/incipit/internal/app/updater"
	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch"
	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/i18n"
	"github.com/ekesti/etch/kit/control"
	"github.com/ekesti/etch/sys/input"
	sysupdater "github.com/ekesti/etch/sys/updater"
	"github.com/ekesti/etch/ui"
)

const (
	updatesVersionKey     = "updates-version"
	updatesPreferencesKey = "updates-preferences"
)

type updatesNotesState struct {
	open    *ui.State[bool]
	version string
}

func (s *State) updatesSections(add func(key, title, description string, match func() bool), only, query string) {
	categoryWords := locales.CategoryUpdates() + " " + locales.CategoryUpdatesDescription()
	for _, item := range []struct {
		key, title, desc, extra string
	}{
		{
			key:   updatesVersionKey,
			title: locales.UpdatesVersionSection(),
			desc:  locales.UpdatesVersionDescription(),
			extra: categoryWords + " " + locales.UpdatesButtonCheck() + " " + locales.UpdatesReleaseNotes() + " " + locales.UpdatesButtonDownload() + " " + locales.UpdatesButtonRestart(),
		},
		{
			key:   updatesPreferencesKey,
			title: locales.UpdatesPreferencesSection(),
			desc:  locales.UpdatesPreferencesDescription(),
			extra: categoryWords + " " + locales.UpdatesAutomaticChecks() + " " + locales.UpdatesAutomaticDownloads() + " " + locales.UpdatesChannel() + " " + locales.UpdatesChannelRelease() + " " + locales.UpdatesChannelPrerelease() + " " + locales.UpdatesKeywords(),
		},
	} {
		if only != "" && item.key != only {
			continue
		}
		item := item
		add(item.key, item.title, item.desc, func() bool {
			return query == "" || containsFold(item.title+" "+item.desc+" "+item.extra, query)
		})
	}
}

func (s *State) updatesSection(c *ui.Ctx, semantic theme.Theme, sec Section) {
	switch sec.Key {
	case updatesPreferencesKey:
		s.updatesPreferencesCard(c, semantic, sec)
	default:
		s.updatesVersionCard(c, semantic, sec)
	}
}

func (s *State) updatesVersionCard(c *ui.Ctx, semantic theme.Theme, sec Section) {
	scale := s.Theme.UIFontSize
	animate := s.motion(c)
	snap := s.Updates
	if snap.CurrentVersion == "" {
		snap.CurrentVersion = etch.App.Version()
	}

	s.section(c, semantic, sec, func() {
		hasNotes := snap.Available != nil && strings.TrimSpace(snap.Available.LocalizedNotes(i18n.Locale())) != ""
		s.updateStatusRow(c, semantic, snap, !hasNotes, animate, scale)
		if hasNotes {
			s.updateNotesRow(c, semantic, snap.Available, animate, scale)
		}
	})
}

func (s *State) updateStatusRow(
	c *ui.Ctx,
	semantic theme.Theme,
	snap appupdater.Snapshot,
	lastRow, animate bool,
	scale float32,
) {
	k := scale / theme.DefaultUIFontSize
	metrics := theme.DefaultControls.Scaled(scale)
	inset := theme.Space16.DIPs(scale)
	ui.Key(c, "updates-status-row", func() {
		ui.Col(c).Shrink(0).W(ui.Pct(1)).MinW(ui.Px(0)).Body(func() {
			ui.Wrap(c).W(ui.Pct(1)).MinW(ui.Px(0)).
				MinH(ui.Px(metrics.Row+theme.Space12.DIPs(scale))).
				Align(ui.AlignSpaceBetween, ui.AlignCenter).
				Gap(theme.Space16.DIPs(scale)).
				Pad(ui.PadTRBL(theme.Space12.DIPs(scale), inset, theme.Space12.DIPs(scale), inset)).
				Body(func() {
					ui.Row(c).W(ui.Flex(1)).MinW(ui.Px(180*k)).MaxW(ui.Pct(1)).
						Align(ui.AlignStart, ui.AlignCenter).Gap(theme.Space12.DIPs(scale)).Body(func() {
						s.updateStatusBadge(c, semantic, snap, animate, scale)
						ui.Col(c).W(ui.Flex(1)).MinW(ui.Px(0)).Gap(theme.Space02.DIPs(scale)).Body(func() {
							s.updateHeadline(c, semantic, snap, scale)
							s.updateSubline(c, semantic, snap, scale)
						})
					})
					s.updateActions(c, semantic, snap, animate, scale)
				})

			// Fold the download/install progress bar cleanly beneath the status row.
			showProgress := snap.Status == appupdater.StatusDownloading || snap.Status == appupdater.StatusInstalling
			components.Fold{
				Key:     "updates-progress-fold",
				Open:    showProgress,
				Animate: animate,
				Appear:  true,
			}.View(c, func() {
				s.updateProgressFooter(c, semantic, snap, animate, inset, scale)
			})

			if !lastRow {
				ui.Row(c).W(ui.Pct(1)).PadStart(inset).Body(func() {
					components.HorizontalDivider(c, semantic, components.VariantDivider)
				})
			}
		})
	})
}

func (s *State) updateStatusBadge(
	c *ui.Ctx,
	semantic theme.Theme,
	snap appupdater.Snapshot,
	animate bool,
	scale float32,
) {
	metrics := theme.DefaultControls.Scaled(scale)
	badgeSize := metrics.Height + theme.Space06.DIPs(scale)
	iconSize := metrics.InlineIcon
	radius := metrics.Radius

	var icon components.IconName
	var fg, bg ui.Color
	switch snap.Status {
	case appupdater.StatusUpToDate, appupdater.StatusReady:
		icon = components.IconCheckCircle
		fg = semantic.Status.Success.Foreground
		bg = semantic.Status.Success.Background
	case appupdater.StatusAvailable, appupdater.StatusDownloading:
		icon = components.IconDownload
		fg = semantic.Accent.Foreground
		bg = semantic.Accent.Tint
	case appupdater.StatusError:
		icon = components.IconError
		fg = semantic.Status.Danger.Foreground
		bg = semantic.Status.Danger.Background
	case appupdater.StatusUnavailable:
		icon = components.IconInfo
		fg = semantic.Text.Muted
		bg = semantic.Surface.Inset
	default:
		icon = components.IconRefresh
		fg = semantic.Accent.Foreground
		bg = semantic.Accent.Tint
	}

	ui.Key(c, "update-status-badge", func() {
		box := ui.Box(c).
			Size(ui.Px(badgeSize), ui.Px(badgeSize)).Shrink(0).
			Bg(bg).Radius(radius).
			Align(ui.AlignCenter, ui.AlignCenter)

		if snap.Status == appupdater.StatusDownloading {
			k := scale / theme.DefaultUIFontSize
			box.Body(func() {
				done := float32(0)
				if snap.Progress > 0 {
					done = components.Follow(c, "ring", float32(snap.Progress), components.MotionNormal, animate)
				}
				components.ProgressRing(c, "update-ring", iconSize+4*k, 2*k, done, semantic.Border.Default, fg, s.updateStatusText(snap))
			})
			return
		}

		box.Body(func() {
			ui.Key(c, "update-badge-icon", func() {
				glyph := components.Icon(c, icon.SVG(), iconSize, fg)
				if animate && (snap.Status == appupdater.StatusChecking || snap.Status == appupdater.StatusInstalling) {
					const period = 0.9 // seconds per full revolution
					angle := float32(math.Mod(c.Now().Seconds()/period, 1.0) * 2 * math.Pi)
					glyph.Rotate(angle)
					c.RequestFrame()
				}
			})
		})
	})
}

func (s *State) updateHeadline(c *ui.Ctx, semantic theme.Theme, snap appupdater.Snapshot, scale float32) {
	var title string
	switch {
	case snap.Status == appupdater.StatusAvailable && snap.Available != nil:
		title = locales.UpdatesAvailableTitle(snap.Available.Version)
	case snap.Status == appupdater.StatusReady && snap.Available != nil:
		title = locales.UpdatesReadyTitle(snap.Available.Version)
	case snap.Status == appupdater.StatusUpToDate:
		title = locales.UpdatesUpToDate()
	case snap.Status == appupdater.StatusChecking:
		title = locales.UpdatesChecking()
	case snap.Status == appupdater.StatusError:
		title = locales.UpdatesErrorTitle()
	case snap.CurrentVersion != "":
		title = locales.UpdatesAppVersion(snap.CurrentVersion)
	default:
		title = locales.UpdatesVersionSection()
	}
	pt := theme.TextDefault.Size(scale)
	ui.Text(c, title, ui.TextStyle{
		Family:     theme.UIFontFamily,
		Size:       pt,
		LineHeight: theme.TextDefault.LineHeight(scale) / max(pt, 1),
		Weight:     600,
	}).Fg(semantic.Text.Heading).W(ui.Pct(1)).MinW(ui.Px(0))
}

func (s *State) updateSubline(c *ui.Ctx, semantic theme.Theme, snap appupdater.Snapshot, scale float32) {
	var line string
	ink := semantic.Text.Muted

	switch snap.Status {
	case appupdater.StatusAvailable:
		if snap.ManualOnly() {
			line = locales.UpdatesManualRequired()
			ink = semantic.Status.Warning.Foreground
		} else {
			line = locales.UpdatesAvailablePrompt()
		}
	case appupdater.StatusDownloading:
		pct := 0
		if snap.Progress > 0 {
			pct = int(math.Round(snap.Progress * 100))
		}
		ver := ""
		if snap.Available != nil {
			ver = snap.Available.Version
		}
		line = locales.UpdatesDownloading(ver, strconv.Itoa(pct))
	case appupdater.StatusInstalling:
		line = locales.UpdatesInstalling()
	case appupdater.StatusReady:
		line = locales.UpdatesReadyDescription()
	case appupdater.StatusError:
		if snap.Err != nil {
			line = describeUpdateError(snap.Err)
		} else {
			line = locales.UpdatesCheckErrorTitle()
		}
		ink = semantic.Status.Danger.Foreground
	case appupdater.StatusUnavailable:
		line = unavailableReason(snap.Availability)
	default:
		versionPart := ""
		if snap.CurrentVersion != "" {
			versionPart = locales.UpdatesCurrentVersion(snap.CurrentVersion)
		}
		checkedPart := lastCheckedLabel(snap.LastCheck)
		if versionPart != "" && checkedPart != "" {
			line = versionPart + " · " + checkedPart
		} else {
			line = versionPart + checkedPart
		}
	}

	ui.Wrap(c).W(ui.Pct(1)).MinW(ui.Px(0)).Align(ui.AlignStart, ui.AlignCenter).Gap(theme.Space08.DIPs(scale)).Body(func() {
		components.Label(c, line, theme.TextSmall, ink).MinW(ui.Px(0)).Shrink(1)
		if snap.Channel == appupdater.ChannelPrerelease {
			components.BadgeFrame(ui.Row(c), scale).Bg(semantic.Accent.Tint).Body(func() {
				components.CenteredLabel(c, locales.UpdatesChannelPrerelease(), theme.TextXSmall, semantic.Accent.Foreground)
			})
		}
	})
}

func (s *State) updateActions(
	c *ui.Ctx,
	semantic theme.Theme,
	snap appupdater.Snapshot,
	animate bool,
	scale float32,
) {
	ui.Wrap(c).MinW(ui.Px(0)).MaxW(ui.Pct(1)).Align(ui.AlignStart, ui.AlignCenter).Gap(theme.Space08.DIPs(scale)).Body(func() {
		switch snap.Status {
		case appupdater.StatusChecking:
			components.Button{
				Key:     "update-cancel-check",
				Label:   locales.UpdatesButtonCancel(),
				Style:   components.SubtleButton,
				Size:    components.MediumButton,
				Animate: animate,
				Action:  callAction(s.UpdateCancel),
			}.View(c, semantic)

		case appupdater.StatusAvailable:
			components.Button{
				Key:     "update-skip",
				Label:   locales.UpdatesButtonSkip(),
				Style:   components.SubtleButton,
				Size:    components.MediumButton,
				Animate: animate,
				Action:  callAction(s.UpdateSkip),
			}.View(c, semantic)
			if snap.ManualOnly() {
				if snap.Available != nil && len(snap.Available.Sources) > 0 {
					url := snap.Available.Sources[0]
					components.Button{
						Key:     "update-manual",
						Label:   locales.UpdatesButtonDownloadManually(),
						Style:   components.PrimaryButton,
						Size:    components.MediumButton,
						Animate: animate,
						Action: func() {
							if s.UpdateOpenURL != nil {
								s.UpdateOpenURL(url)
							}
						},
					}.View(c, semantic)
				}
			} else {
				components.Button{
					Key:     "update-download",
					Label:   locales.UpdatesButtonDownload(),
					Style:   components.PrimaryButton,
					Size:    components.MediumButton,
					Animate: animate,
					Action:  callAction(s.UpdateDownload),
				}.View(c, semantic)
			}

		case appupdater.StatusDownloading:
			components.Button{
				Key:     "update-cancel-download",
				Label:   locales.UpdatesButtonCancel(),
				Style:   components.SubtleButton,
				Size:    components.MediumButton,
				Animate: animate,
				Action:  callAction(s.UpdateCancel),
			}.View(c, semantic)

		case appupdater.StatusInstalling:
			// Signature check & delta patch apply are atomic once download completes.

		case appupdater.StatusReady:
			components.Button{
				Key:     "update-restart",
				Label:   locales.UpdatesButtonRestart(),
				Style:   components.PrimaryButton,
				Size:    components.MediumButton,
				Animate: animate,
				Action:  callAction(s.UpdateRestart),
			}.View(c, semantic)

		case appupdater.StatusError:
			if snap.Available != nil {
				components.Button{
					Key:     "update-skip-err",
					Label:   locales.UpdatesButtonSkip(),
					Style:   components.SubtleButton,
					Size:    components.MediumButton,
					Animate: animate,
					Action:  callAction(s.UpdateSkip),
				}.View(c, semantic)
				if snap.ManualOnly() {
					if len(snap.Available.Sources) > 0 {
						url := snap.Available.Sources[0]
						components.Button{
							Key:     "update-manual-err",
							Label:   locales.UpdatesButtonDownloadManually(),
							Style:   components.PrimaryButton,
							Size:    components.MediumButton,
							Animate: animate,
							Action: func() {
								if s.UpdateOpenURL != nil {
									s.UpdateOpenURL(url)
								}
							},
						}.View(c, semantic)
					} else {
						components.Button{
							Key:      "update-check-retry",
							Label:    locales.UpdatesButtonCheck(),
							Style:    components.OutlinedButton,
							Size:     components.MediumButton,
							Disabled: !snap.CanCheck,
							Animate:  animate,
							Action:   callAction(s.UpdateCheck),
						}.View(c, semantic)
					}
				} else {
					components.Button{
						Key:     "update-retry",
						Label:   locales.UpdatesButtonRetry(),
						Style:   components.PrimaryButton,
						Size:    components.MediumButton,
						Animate: animate,
						Action:  callAction(s.UpdateDownload),
					}.View(c, semantic)
				}
			} else {
				components.Button{
					Key:      "update-check-retry",
					Label:    locales.UpdatesButtonCheck(),
					Style:    components.OutlinedButton,
					Size:     components.MediumButton,
					Disabled: !snap.CanCheck,
					Animate:  animate,
					Action:   callAction(s.UpdateCheck),
				}.View(c, semantic)
			}

		default:
			components.Button{
				Key:      "update-check",
				Label:    locales.UpdatesButtonCheck(),
				Style:    components.OutlinedButton,
				Size:     components.MediumButton,
				Disabled: !snap.CanCheck,
				Animate:  animate,
				Action:   callAction(s.UpdateCheck),
			}.View(c, semantic)
		}
	})
}

func (s *State) updateProgressFooter(
	c *ui.Ctx,
	semantic theme.Theme,
	snap appupdater.Snapshot,
	animate bool,
	inset, scale float32,
) {
	ui.Key(c, "updates-progress-footer", func() {
		ui.Col(c).
			W(ui.Pct(1)).MinW(ui.Px(0)).
			Pad(ui.PadTRBL(0, inset, theme.Space12.DIPs(scale), inset)).
			Gap(theme.Space06.DIPs(scale)).
			Body(func() {
				indeterminate := snap.Status == appupdater.StatusInstalling
				val := snap.Progress
				if !indeterminate && val >= 0 {
					val = float64(components.Follow(c, "bar", float32(val), components.MotionNormal, animate))
				}
				barH := 4 * scale / theme.DefaultUIFontSize
				ui.Key(c, "update-progress-bar", func() {
					bar := control.Progress(c, max(0, min(1, val)), control.ProgressOpts{
						Max:           1,
						Indeterminate: indeterminate,
						Label:         s.updateStatusText(snap),
					}).
						W(ui.Pct(1)).H(ui.Px(barH)).
						Radius(barH / 2).
						Bg(semantic.Border.Default).
						Clip(ui.ClipRounded)
					if indeterminate {
						bar.Draw(func(cv *ui.Canvas, r geom.RectF) {
							w := float32(r.W)
							h := float32(r.H)
							if w <= 0 || h <= 0 {
								return
							}
							segW := w * 0.35
							x := float32(r.X)
							if animate {
								phase := float32(math.Mod(cv.Now().Seconds()/1.2, 1.0))
								x += -segW + phase*(w+segW)
								c.RequestFrame()
							} else {
								segW = w
							}
							rad := h / 2
							cv.FillRoundedRect(geom.RectF{X: float64(x), Y: r.Y, W: float64(segW), H: r.H}, [4]float32{rad, rad, rad, rad}, semantic.Accent.Foreground)
						})
					} else {
						bar.Body(func() {
							if val > 0 {
								ui.Box(c).H(ui.Pct(1)).W(ui.Pct(float32(min(1, val)))).
									Bg(semantic.Accent.Foreground).Radius(barH / 2)
							}
						})
					}
				})

				if snap.Total > 0 {
					ui.Row(c).W(ui.Pct(1)).MinW(ui.Px(0)).Align(ui.AlignSpaceBetween, ui.AlignCenter).Body(func() {
						components.Label(
							c,
							locales.UpdatesDownloadProgress(components.Bytes(snap.Downloaded), components.Bytes(snap.Total)),
							theme.TextXSmall,
							semantic.Text.Muted,
						).MinW(ui.Px(0)).Shrink(1)
						if snap.Status == appupdater.StatusDownloading {
							ui.Row(c).Align(ui.AlignStart, ui.AlignCenter).Gap(theme.Space02.DIPs(scale)).Shrink(0).Body(func() {
								st := ui.Use(c, func() *components.RollingNumber { return &components.RollingNumber{} })
								pct := int(math.Round(max(0, min(1, snap.Progress)) * 100))
								st.View(c, "update-pct-num", pct, theme.TextXSmall.Size(scale), theme.TextXSmall.LineHeight(scale), semantic.Text.Muted, animate)
								components.Label(c, "%", theme.TextXSmall, semantic.Text.Muted)
							})
						}
					})
				}
			})
	})
}

func (s *State) updateNotesRow(
	c *ui.Ctx,
	semantic theme.Theme,
	rel *appupdater.Release,
	animate bool,
	scale float32,
) {
	if rel == nil {
		return
	}
	metrics := theme.DefaultControls.Scaled(scale)
	inset := theme.Space16.DIPs(scale)
	ui.Key(c, "updates-notes-row", func() {
		notesState := ui.Use(c, func() *updatesNotesState {
			return &updatesNotesState{open: ui.NewState(true), version: rel.Version}
		})
		if notesState.version != rel.Version {
			notesState.version = rel.Version
			notesState.open.Set(true)
		}
		open := notesState.open.Get(c)

		ui.Col(c).Shrink(0).W(ui.Pct(1)).MinW(ui.Px(0)).Body(func() {
			ui.Key(c, "updates-notes-toggle", func() {
				var states input.AccessStates
				if open {
					states |= input.AccessExpanded
				}
				focused := ui.Use(c, func() *ui.State[bool] { return ui.NewState(false) })
				bdr := ui.Border{Width: 1, Color: ui.Transparent()}
				if focused.Get(c) {
					bdr = ui.Border{Width: 1.5, Color: semantic.Border.Focused}
				}
				control.Button(c, func() {
					notesState.open.Set(!notesState.open.Peek())
				}, control.ButtonOpts{
					Label:         locales.UpdatesReleaseNotes(),
					States:        states,
					PreserveFocus: true,
				}).
					W(ui.Pct(1)).MinW(ui.Px(0)).
					MinH(ui.Px(metrics.Row+theme.Space08.DIPs(scale))).
					Align(ui.AlignSpaceBetween, ui.AlignCenter).
					Pad(ui.PadTRBL(theme.Space12.DIPs(scale), inset, theme.Space12.DIPs(scale), inset)).
					Border(bdr).
					Bg(semantic.GhostElement.Background).
					Interactive(ui.Style{}.Bg(semantic.GhostElement.Hover), components.HoverInSpring(animate)).
					OnFocus(func(visible bool) { focused.Set(visible) }).
					OnBlur(func() { focused.Set(false) }).
					Body(func() {
						components.Label(c, locales.UpdatesReleaseNotes(), theme.TextDefault, semantic.Text.Default).MinW(ui.Px(0))
						rot := float32(0)
						if !open {
							rot = -math.Pi / 2
						}
						rot = components.Follow(c, "notes-chevron-rot", rot, components.MotionNormal, animate)
						ui.Key(c, "notes-chevron", func() {
							components.Icon(c, components.IconChevronDown.SVG(), metrics.InlineIcon, semantic.Icon.Muted).
								Shrink(0).Rotate(rot)
						})
					})
			})

			components.Fold{
				Key:     "updates-notes-fold",
				Open:    open,
				Animate: animate,
				Appear:  true,
			}.View(c, func() {
				ui.Key(c, "updates-notes-body", func() {
					ui.Col(c).
						W(ui.Pct(1)).MinW(ui.Px(0)).
						Pad(ui.PadTRBL(0, inset, theme.Space12.DIPs(scale), inset)).
						Body(func() {
							ui.Col(c).W(ui.Pct(1)).MinW(ui.Px(0)).
								Bg(semantic.Surface.Inset).
								Radius(metrics.InnerRadius).
								Pad(ui.PadTRBL(theme.Space12.DIPs(scale), inset, theme.Space12.DIPs(scale), inset)).
								Gap(theme.Space06.DIPs(scale)).
								Body(func() {
									renderReleaseNotes(c, semantic, rel.LocalizedNotes(i18n.Locale()), scale)
								})
						})
				})
			})
		})
	})
}

// renderReleaseNotes sets a release's notes, Markdown, as read by the
// notebook's own parser: its headings, lists and paragraphs each a line of
// rich text, their strong, emphasized, struck and code runs styled as the
// notes spell them; a block of another kind as the text it holds.
func renderReleaseNotes(c *ui.Ctx, semantic theme.Theme, raw string, scale float32) {
	slice, _ := markdown.Parse(raw)
	for _, n := range slice.Nodes {
		releaseNotesBlock(c, semantic, n, scale)
	}
}

func releaseNotesBlock(c *ui.Ctx, semantic theme.Theme, n *doc.Node, scale float32) {
	switch n.Kind() {
	case profile.Heading:
		size := theme.TextSmall
		if profile.HeadingLevel(n) <= 1 {
			size = theme.TextDefault
		}
		releaseNotesLine(c, semantic, n.Slot(0), size, semantic.Text.Heading, 600).W(ui.Pct(1)).MinW(ui.Px(0))
	case profile.List:
		for i, item := range n.Slot(0).Children() {
			marker := "•"
			if profile.ListStyleOf(n) == profile.Ordered {
				marker = strconv.Itoa(profile.ListStart(n)+i) + "."
			}
			ui.Row(c).W(ui.Pct(1)).MinW(ui.Px(0)).Gap(theme.Space06.DIPs(scale)).Align(ui.AlignStart, ui.AlignStart).Body(func() {
				components.Label(c, marker, theme.TextSmall, semantic.Text.Muted).Shrink(0)
				ui.Col(c).W(ui.Flex(1)).MinW(ui.Px(0)).Gap(theme.Space06.DIPs(scale)).Body(func() {
					releaseNotesLine(c, semantic, item.Slot(0), theme.TextSmall, semantic.Text.Default, 0).W(ui.Pct(1)).MinW(ui.Px(0))
					if item.NumSlots() > 1 {
						for _, child := range item.Slot(1).Children() {
							releaseNotesBlock(c, semantic, child, scale)
						}
					}
				})
			})
		}
	default:
		if slots := n.Slots(); len(slots) > 0 && slots[0].IsInline() {
			releaseNotesLine(c, semantic, slots[0], theme.TextSmall, semantic.Text.Default, 0).W(ui.Pct(1)).MinW(ui.Px(0))
			return
		}
		for _, slot := range n.Slots() {
			for _, child := range slot.Children() {
				releaseNotesBlock(c, semantic, child, scale)
			}
		}
	}
}

// releaseNotesLine sets an inline slot of the notes as rich text at size
// in ink, at weight where its runs are not strong (0 is the face's own).
func releaseNotesLine(c *ui.Ctx, semantic theme.Theme, slot doc.Slot, size theme.TextSize, ink ui.Color, weight int) ui.Handle {
	scale := components.UIFontSize(c)
	pt := size.Size(scale)
	var spans []ui.TextSpan
	slot.Content().Each(func(_ int, it doc.Item) bool {
		span := ui.TextSpan{Text: it.Text, Font: theme.UIFontFamily, FontSize: pt, Weight: weight, Color: ink}
		if it.Node != nil {
			span.Text = it.Node.Text()
		}
		if m := it.Marks; m != nil {
			if m.Has(profile.Strong) {
				span.Weight = 600
			}
			span.Italic = m.Has(profile.Emphasis)
			span.Strikethrough = m.Has(profile.Strike)
			if m.Has(profile.CodeMark) {
				span.Font = theme.MonoFontFamily
				span.Bg = semantic.Tag.Background
			}
		}
		if span.Text != "" {
			spans = append(spans, span)
		}
		return true
	})
	return ui.RichText(c, spans...).TextStyle(ui.TextStyle{
		Family:     theme.UIFontFamily,
		Size:       pt,
		LineHeight: size.LineHeight(scale) / max(pt, 1),
	})
}

func (s *State) updatesPreferencesCard(c *ui.Ctx, semantic theme.Theme, sec Section) {
	animate := s.motion(c)
	snap := s.Updates
	ch := snap.Channel
	if ch != appupdater.ChannelPrerelease {
		ch = appupdater.ChannelRelease
	}

	s.section(c, semantic, sec, func() {
		components.SettingRow{
			Label:       locales.UpdatesAutomaticChecks(),
			Description: locales.UpdatesAutomaticChecksDescription(),
			Control: func() {
				components.Switch{
					Key:      "updates-auto-checks",
					Label:    locales.UpdatesAutomaticChecks(),
					Selected: snap.AutomaticChecks,
					Animate:  animate,
					Action: func(on bool) {
						if s.UpdateSetAutoChecks != nil {
							s.UpdateSetAutoChecks(on)
						}
					},
				}.View(c, semantic)
			},
		}.View(c, semantic)

		components.SettingRow{
			Label:       locales.UpdatesAutomaticDownloads(),
			Description: locales.UpdatesAutomaticDownloadsDescription(),
			Control: func() {
				components.Switch{
					Key:      "updates-auto-downloads",
					Label:    locales.UpdatesAutomaticDownloads(),
					Selected: snap.AutomaticDownloads,
					Animate:  animate,
					Action: func(on bool) {
						if s.UpdateSetAutoDownloads != nil {
							s.UpdateSetAutoDownloads(on)
						}
					},
				}.View(c, semantic)
			},
		}.View(c, semantic)

		components.SettingRow{
			Label:       locales.UpdatesChannel(),
			Description: locales.UpdatesChannelDescription(),
			Last:        true,
			Control: func() {
				components.Segmented{
					Key:     "updates-channel",
					Label:   locales.UpdatesChannel(),
					Animate: animate,
					Options: []components.SegmentOption{
						{
							Key:      appupdater.ChannelRelease,
							Label:    locales.UpdatesChannelRelease(),
							Selected: ch == appupdater.ChannelRelease,
							Action: func() {
								if s.UpdateSetChannel != nil {
									s.UpdateSetChannel(appupdater.ChannelRelease)
								}
							},
						},
						{
							Key:      appupdater.ChannelPrerelease,
							Label:    locales.UpdatesChannelPrerelease(),
							Selected: ch == appupdater.ChannelPrerelease,
							Action: func() {
								if s.UpdateSetChannel != nil {
									s.UpdateSetChannel(appupdater.ChannelPrerelease)
								}
							},
						},
					},
				}.View(c, semantic)
			},
		}.View(c, semantic)
	})
}

func (s *State) updateStatusText(snap appupdater.Snapshot) string {
	switch snap.Status {
	case appupdater.StatusChecking:
		return locales.UpdatesChecking()
	case appupdater.StatusInstalling:
		return locales.UpdatesInstalling()
	case appupdater.StatusDownloading:
		ver := ""
		if snap.Available != nil {
			ver = snap.Available.Version
		}
		pct := 0
		if snap.Progress > 0 {
			pct = int(math.Round(snap.Progress * 100))
		}
		return locales.UpdatesDownloading(ver, strconv.Itoa(pct))
	default:
		return locales.UpdatesVersionSection()
	}
}

func lastCheckedLabel(t time.Time) string {
	if t.IsZero() {
		return locales.UpdatesNeverChecked()
	}
	ago := time.Since(t)
	switch {
	case ago < time.Minute:
		return locales.UpdatesLastCheckedJustNow()
	case ago < time.Hour:
		return locales.UpdatesLastCheckedMinutes(max(1, int(ago.Minutes())))
	case ago < 24*time.Hour:
		return locales.UpdatesLastCheckedHours(max(1, int(ago.Hours())))
	default:
		return locales.UpdatesLastCheckedDays(max(1, int(ago.Hours()/24)))
	}
}

func unavailableReason(av sysupdater.Availability) string {
	switch av {
	case sysupdater.UnavailableDev:
		return locales.UpdatesUnavailableDev()
	case sysupdater.UnavailableTranslocated:
		return locales.UpdatesUnavailableTranslocated()
	case sysupdater.UnavailableReadOnly:
		return locales.UpdatesUnavailableReadOnly()
	case sysupdater.UnavailableUnconfigured:
		return locales.UpdatesUnavailableUnconfigured()
	default:
		return locales.UpdatesUnavailablePackage()
	}
}

func callAction(fn func()) func() {
	if fn == nil {
		return func() {}
	}
	return fn
}

func describeUpdateError(err error) string {
	if err == nil {
		return ""
	}
	text := []rune(err.Error())
	if len(text) > 0 && text[0] >= 'a' && text[0] <= 'z' {
		text[0] -= 'a' - 'A'
	}
	return string(text)
}
