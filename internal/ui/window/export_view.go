package window

import (
	"math"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/caelyreth/incipit/internal/app/export"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/page"
	"github.com/caelyreth/incipit/internal/ui/pdf"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"ekesti.dev/etch/gfx/geom"
	"ekesti.dev/etch/gfx/svg"
	"ekesti.dev/etch/kit/control"
	"ekesti.dev/etch/kit/pane"
	"ekesti.dev/etch/sys/input"
	"ekesti.dev/etch/ui"
)

// The export window shows what an export will write before it is written,
// as it will be: a header naming it, its format and what it adds up to;
// the files, every folder, sheet and picture by the name it will have in
// the folder chosen, which heads the list and is chosen there; the
// preview of the file chosen in the list, a sheet's text line by line as
// it will be written, front matter included, a picture as it is, a folder
// by what it holds; the options, which change the preview as they change;
// and a foot saying where it goes, how far writing has come, or why it
// stopped, beside Cancel and Export.

// exportPreviewLines is how many lines of a sheet the preview shows.
const exportPreviewLines = 400

// exportMetrics are the export window's sizes at its UI size.
type exportMetrics struct {
	k, scale             float32
	pad, gap, row, inset float32
	radius, inner        float32
	// icon heads a row, inline stands beside small words.
	icon, inline float32
}

func newExportMetrics(c *ui.Ctx) exportMetrics {
	scale := components.UIFontSize(c)
	k := scale / theme.DefaultUIFontSize
	controls := theme.DefaultControls.Scaled(scale)
	return exportMetrics{
		k: k, scale: scale,
		pad: theme.Space24.DIPs(scale), gap: theme.Space12.DIPs(scale),
		row: controls.Height, inset: theme.Space12.DIPs(scale),
		radius: controls.PanelRadius, inner: controls.InnerRadius,
		icon: controls.RowIcon, inline: controls.InlineIcon,
	}
}

// exportView is the export window.
func (a *AppState) exportView(c *ui.Ctx) {
	if a == nil || a.Shell == nil {
		return
	}
	a.exportStateRev().Get(c)
	job := a.exporting
	if job == nil {
		return
	}
	// A window of its own, it takes the app's theme as the main window's
	// view does: its UI size, its face and its colors, through a change.
	semantic, changing := a.colors.At(a.Shell.Settings, a.colors.FrameNow(c))
	if changing {
		c.RequestFrame()
	}
	components.ProvideReducedMotion(c, a.reduceMotion(), func() {
		theme.Provide(c, a.Shell.Settings, semantic, func() {
		components.Menus(c, semantic, a.Shell.Settings.DrawnMenus, func() {
			m := newExportMetrics(c)
			ui.Col(c).
				Fill().
				Bg(semantic.Surface.Background).
				PadAll(m.pad).
				Gap(theme.Space16.DIPs(m.scale)).
				OnKeyDown(func(ev *ui.InputEvent) {
					if a.exportKey(c, job, ev) {
						a.bumpExport()
						ev.StopPropagation()
					}
				}).
				Body(func() {
					animate := components.MotionEnabled(c, a.Shell.Appearance.Motion)
					a.exportHeader(c, semantic, m, job)
					ui.Row(c).W(ui.Pct(1)).H(ui.Flex(1)).MinH(ui.Px(0)).Gap(m.gap).Align(ui.AlignStart, ui.AlignStretch).Body(func() {
						ui.Col(c).W(ui.Px(320 * m.k)).H(ui.Pct(1)).Shrink(0).MinH(ui.Px(0)).Gap(m.gap).Body(func() {
							a.exportFiles(c, semantic, m, job, animate)
							a.exportOptions(c, semantic, m, job, animate)
						})
						a.exportPreview(c, semantic, m, job)
					})
					a.exportFoot(c, semantic, m, job, animate)
				})
			})
		})
	})
}

// exportKey answers the window's keys: Escape cancels, Return exports,
// and the arrows move the preview through the files.
func (a *AppState) exportKey(c *ui.Ctx, job *exportJob, ev *ui.InputEvent) bool {
	if ev == nil || ev.Kind != ui.EventKeyDown {
		return false
	}
	mods := ev.Mods & (input.ModCtrl | input.ModAlt | input.ModShift | input.ModSuper)
	if (ev.Key == input.KeyEscape && mods == 0) || (runtime.GOOS == "darwin" && ev.Key == input.KeyPeriod && mods == input.ModSuper) {
		a.closeExport()
		return true
	}
	if ev.Key == input.KeyEnter && mods == 0 {
		a.runExport()
		return true
	}
	if job.plan == nil || len(job.plan.Files) == 0 {
		return false
	}
	step := 0
	if ev.Key == input.KeyDown && mods == 0 {
		step = 1
	} else if ev.Key == input.KeyUp && mods == 0 {
		step = -1
	}
	if step == 0 {
		return false
	}
	at := 0
	for i, f := range job.plan.Files {
		if f.Path == job.shown {
			at = i
		}
	}
	at = min(max(at+step, 0), len(job.plan.Files)-1)
	job.shown = job.plan.Files[at].Path
	_ = c
	return true
}

// exportHeader names what is exported: its icon, its name, and the format
// and what the export adds up to.
func (a *AppState) exportHeader(c *ui.Ctx, semantic theme.Theme, m exportMetrics, job *exportJob) {
	icon := components.IconFileText
	if job.group {
		icon = components.IconFolder
	}
	tile := 40 * m.k
	ui.Row(c).W(ui.Pct(1)).MinW(ui.Px(0)).Gap(m.gap).Align(ui.AlignStart, ui.AlignCenter).Body(func() {
		ui.Box(c).Size(ui.Px(tile), ui.Px(tile)).Shrink(0).Radius(10*m.k).Bg(semantic.Accent.Hint).
			Border(ui.Border{Width: 1, Color: semantic.Border.Variant}).Align(ui.AlignCenter, ui.AlignCenter).Body(func() {
			components.Icon(c, icon.SVG(), 20*m.k, semantic.Icon.Accent)
		})
		ui.Col(c).W(ui.Flex(1)).MinW(ui.Px(0)).Gap(theme.Space02.DIPs(m.scale)).Body(func() {
			components.Headline(c, locales.ExportTitle(job.name), theme.HeadlineSmall, semantic.Text.Heading).
				MaxLines(1).Access(ui.Access{Role: input.RoleHeading})
			components.TabularLabel(c, a.exportSummary(job), theme.TextSmall, semantic.Text.Muted).
				MaxLines(1)
		})
	})
}

// exportSummary says the export's format and what it adds up to, or that
// it is being read.
func (a *AppState) exportSummary(job *exportJob) string {
	format := locales.ExportMarkdown()
	if a.exportPDF {
		format = locales.Pdf()
	}
	parts := []string{format}
	if job.plan == nil {
		return strings.Join(append(parts, locales.ExportReading(job.sheets)), " · ")
	}
	sheets, pictures, groups, bytes := job.plan.Totals()
	parts = append(parts, locales.SheetsCount(sheets))
	if pictures > 0 {
		parts = append(parts, locales.PicturesCount(pictures))
	}
	// A group's own folder is the export; those within it are its groups.
	if groups > 1 {
		parts = append(parts, locales.GroupsCount(groups-1))
	}
	return strings.Join(append(parts, components.Bytes(bytes)), " · ")
}

// panel is a bordered surface holding a part of the window.
func panel(c *ui.Ctx, semantic theme.Theme, m exportMetrics, key string) ui.Node {
	return ui.Col(c).MinW(ui.Px(0)).MinH(ui.Px(0)).Radius(m.radius).
		Border(ui.Border{Width: 1, Color: semantic.Border.Variant}).Bg(semantic.Surface.Page).Clip(ui.ClipRounded)
}

// panelHead is a panel's heading row, what follows it under a line.
func panelHead(c *ui.Ctx, semantic theme.Theme, m exportMetrics, children func()) {
	ui.Row(c).W(ui.Pct(1)).MinH(ui.Px(40*m.k)).Shrink(0).Gap(theme.Space08.DIPs(m.scale)).
		PadXY(m.inset, 0).Align(ui.AlignStart, ui.AlignCenter).Body(children)
	components.HorizontalDivider(c, semantic, components.VariantDivider)
}

func exportScrollbar(semantic theme.Theme) pane.ScrollbarStyle {
	return pane.ScrollbarStyle{
		Enabled:    true,
		AutoHide:   true,
		ThumbColor: semantic.Border.Default.ScaleAlpha(0.65),
		HoverColor: semantic.Text.Muted.ScaleAlpha(0.8),
	}
}

// exportFiles lists what will be written, under the folder it goes into,
// which is chosen at its head.
func (a *AppState) exportFiles(c *ui.Ctx, semantic theme.Theme, m exportMetrics, job *exportJob, animate bool) {
	panel(c, semantic, m, "export-files").H(ui.Flex(1)).W(ui.Pct(1)).Body(func() {
		panelHead(c, semantic, m, func() {
			components.Label(c, locales.ExportFiles(), theme.TextSmall, semantic.Text.Muted).
				W(ui.Flex(1)).MinW(ui.Px(0)).MaxLines(1)
			ui.Box(c).Shrink(1).MinW(ui.Px(0)).Body(func() {
				a.exportPlace(c, semantic, m, job, animate)
			})
		})
		ui.Key(c, "export-tree", func() {
			pane.ScrollArea(c, nil, func(c *ui.Ctx) {
				ui.Col(c).W(ui.Pct(1)).PadAll(theme.Space06.DIPs(m.scale)).Body(func() {
					a.exportTree(c, semantic, m, job, animate)
				})
			}, pane.ScrollAreaOpts{
				Axes:       ui.ScrollVertical,
				Scrollbar:  exportScrollbar(semantic),
				ScrollOpts: ui.ScrollOpts{WheelOverscroll: true},
			}).W(ui.Pct(1)).H(ui.Flex(1)).MinH(ui.Px(0))
		})
	})
}

// exportPlace is the folder the export goes into, as a button that offers
// the usual places and any other.
func (a *AppState) exportPlace(c *ui.Ctx, semantic theme.Theme, m exportMetrics, job *exportJob, animate bool) {
	controls := theme.DefaultControls.Scaled(m.scale)
	components.AttachMenu(c, semantic, locales.ExportPlace(), func(m *components.Menu) {
		for _, dir := range a.exportPlaces() {
			dir := dir
			m.Item(filepath.Base(dir), func() { a.exportInto(dir) }).
				Checked(containsPath([]string{job.dir}, dir))
		}
		m.Separator()
		m.Item(locales.ChooseFolderEllipsis(), func() { a.chooseExportDir() })
	}, func(c *ui.Ctx, h ui.Node, opened bool, toggle func()) {
		button := h.
			PreserveFocus().
			Disabled(job.writing).
			H(ui.Px(controls.InlineHeight)).
			Pad(ui.EdgeTRBL(0, theme.Space06.DIPs(m.scale), 0, theme.Space08.DIPs(m.scale))).
			Radius(m.inner).
			Align(ui.AlignStart, ui.AlignCenter).
			Shrink(1).
			MinW(ui.Px(0)).
			MaxW(ui.Pct(1))
		if job.writing {
			button = button.Opacity(components.DisabledOpacity)
		} else {
			if opened {
				button = button.Bg(semantic.Surface.Inverse)
			}
			button = button.Border(ui.Border{Width: 1.5, Color: ui.Transparent()}).
				Interactive(ui.Interactive{
					Hover:  ui.Visual{}.Bg(semantic.Element.Hover),
					Focus:  ui.Visual{}.Border(ui.Border{Width: 1.5, Color: semantic.Border.Focused}),
					Spring: components.HoverInSpring(animate),
				}).
				OnClick(func(*ui.InputEvent) { toggle() })
		}
		button = components.Hint(c, semantic, button, shownPath(job.dir), "", components.HintBelow)
		button.Body(func() {
			ui.Row(c).Gap(theme.Space06.DIPs(m.scale)).Align(ui.AlignStart, ui.AlignCenter).MinW(ui.Px(0)).MaxW(ui.Pct(1)).Body(func() {
				components.Icon(c, components.IconFolder.SVG(), m.inline, semantic.Icon.Muted).Shrink(0)
				components.CenteredLabel(c, filepath.Base(job.dir), theme.RowNote, semantic.Text.Default).Truncate(ui.TruncateEnd).MinW(ui.Px(0)).Shrink(1)
				components.Icon(c, components.IconChevronDown.SVG(), 12*m.k, semantic.Icon.Muted).Shrink(0)
			})
		})
	})
}

// exportTree lists the plan's files under the folder they go into, each
// by its kind's icon, the name it will have, whether it was renamed, and
// its size or what it holds; pressed, the preview shows it.
func (a *AppState) exportTree(c *ui.Ctx, semantic theme.Theme, m exportMetrics, job *exportJob, animate bool) {
	indent := theme.Space16.DIPs(m.scale)
	// The folder the files go into heads them, as the root they stand in.
	ui.Row(c).W(ui.Pct(1)).H(ui.Px(m.row)).PadXY(theme.Space08.DIPs(m.scale), 0).Gap(theme.Space08.DIPs(m.scale)).Align(ui.AlignStart, ui.AlignCenter).Body(func() {
		components.Icon(c, components.IconFolder.SVG(), m.icon, semantic.Icon.Muted).Shrink(0)
		components.CenteredLabel(c, shownPath(job.dir), theme.RowNote, semantic.Text.Muted).
			Truncate(ui.TruncateMiddle).MinW(ui.Px(0)).W(ui.Flex(1))
	})
	switch {
	case job.planErr != nil:
		exportFailure(c, semantic, m, job.planErr)
		return
	case job.plan == nil:
		ui.Row(c).PadStart(theme.Space08.DIPs(m.scale)+indent).H(ui.Px(m.row)).Gap(theme.Space08.DIPs(m.scale)).Align(ui.AlignStart, ui.AlignCenter).Body(func() {
			exportSpinner(c, semantic, 14*m.k)
			components.CenteredLabel(c, locales.ExportReading(job.sheets), theme.RowNote, semantic.Text.Muted)
		})
		return
	}
	for _, f := range job.plan.Files {
		a.exportRow(c, semantic, m, job, f, theme.Space08.DIPs(m.scale)+indent*float32(f.Depth+1), animate)
	}
}

// exportRow is one file of the plan in the list.
func (a *AppState) exportRow(c *ui.Ctx, semantic theme.Theme, m exportMetrics, job *exportJob, f export.File, lead float32, animate bool) {
	chosen := f.Path == job.shown
	ui.Key(c, f.Path, func() {
		row := control.Button(c, func() {
			job.shown = f.Path
			a.bumpExport()
		}, control.ButtonOpts{
			Label:         f.Name(),
			PreserveFocus: true,
		}).W(ui.Pct(1)).H(ui.Px(m.row)).
			Pad(ui.EdgeTRBL(0, theme.Space08.DIPs(m.scale), 0, lead)).
			Gap(theme.Space08.DIPs(m.scale)).
			Align(ui.AlignStart, ui.AlignCenter).
			Radius(m.inner)
		if chosen {
			row = row.Bg(semantic.Surface.Chosen)
		} else {
			row = row.Bg(ui.Transparent()).Interactive(ui.Interactive{
				Hover:  ui.Visual{}.Bg(semantic.Element.Hover),
				Spring: components.HoverInSpring(animate),
			})
		}
		row.Body(func() {
			components.Icon(c, fileIcon(f).SVG(), m.icon, fileInk(semantic, f)).Shrink(0)
			components.CenteredLabel(c, f.Name(), theme.RowTitle, semantic.Text.Default).
				Truncate(ui.TruncateMiddle).MinW(ui.Px(0)).W(ui.Flex(1))
			if f.Wanted != "" {
				badge := components.BadgeFrame(ui.Row(c), m.scale).Bg(semantic.Status.Warning.Background).Body(func() {
					components.CenteredLabel(c, locales.ExportRenamed(), theme.TextXSmall, semantic.Status.Warning.Foreground)
				})
				components.Hint(c, semantic, badge, locales.ExportRenamedHint(f.Wanted), "", components.HintAbove)
			}
			components.TabularCenteredLabel(c, fileMeasure(*job.plan, f), theme.RowMeta, semantic.Text.Muted).
				Shrink(0)
		})
	})
}

func fileIcon(f export.File) components.IconName {
	switch f.Kind {
	case export.KindFolder:
		return components.IconFolder
	case export.KindPicture:
		return components.IconImage
	}
	return components.IconFileText
}

func fileInk(semantic theme.Theme, f export.File) ui.Color {
	if f.Kind == export.KindSheet {
		return semantic.Icon.Accent
	}
	return semantic.Icon.Muted
}

// fileMeasure is a file's size, or a folder's count of what it holds.
func fileMeasure(p export.Plan, f export.File) string {
	if f.Kind != export.KindFolder {
		return components.Bytes(p.Size(f))
	}
	n := f.Sheets + f.Pictures + f.Folders
	return components.Thousands(n)
}

// exportPreview shows the file chosen in the list as it will be written.
func (a *AppState) exportPreview(c *ui.Ctx, semantic theme.Theme, m exportMetrics, job *exportJob) {
	panel(c, semantic, m, "export-preview").W(ui.Flex(1)).H(ui.Pct(1)).Body(func() {
		f, ok := shownFile(job)
		if !ok {
			ui.Box(c).H(ui.Flex(1))
			return
		}
		plan := *job.plan
		panelHead(c, semantic, m, func() {
			components.Icon(c, fileIcon(f).SVG(), m.icon, fileInk(semantic, f)).Shrink(0)
			components.CenteredLabel(c, f.Path, theme.RowTitle, semantic.Text.Default).
				Truncate(ui.TruncateStart).MinW(ui.Px(0)).W(ui.Flex(1))
			measure := fileMeasure(plan, f)
			if f.Typeset != nil {
				measure = locales.PagesCount(f.Pages) + " · " + measure
			}
			components.TabularCenteredLabel(c, measure, theme.RowMeta, semantic.Text.Muted).
				Shrink(0)
		})
		switch f.Kind {
		case export.KindSheet:
			if f.Typeset != nil {
				a.previewPages(c, semantic, m, job, f)
				break
			}
			previewText(c, semantic, m, plan, f)
		case export.KindPicture:
			previewPicture(c, semantic, m, job, plan, f)
		default:
			previewFolder(c, semantic, m, f)
		}
	})
}

// shownFile is the file the preview shows.
func shownFile(job *exportJob) (export.File, bool) {
	if job.plan == nil {
		return export.File{}, false
	}
	for _, f := range job.plan.Files {
		if f.Path == job.shown {
			return f, true
		}
	}
	return export.File{}, false
}

// previewText shows a sheet's file line by line as it will be written,
// numbered, its front matter in the accent's ink.
func previewText(c *ui.Ctx, semantic theme.Theme, m exportMetrics, plan export.Plan, f export.File) {
	text := strings.TrimSuffix(plan.Text(f), "\n")
	if text == "" {
		ui.Box(c).H(ui.Flex(1)).W(ui.Pct(1)).MinW(ui.Px(0)).PadXY(m.inset, 0).Align(ui.AlignCenter, ui.AlignCenter).Body(func() {
			components.Label(c, locales.ExportEmptyFile(), theme.TextSmall, semantic.Text.Muted).MinW(ui.Px(0))
		})
		return
	}
	lines := strings.Split(text, "\n")
	front := 0
	if plan.FrontMatter && f.Front != "" {
		front = strings.Count(f.Front, "\n")
	}
	more := max(len(lines)-exportPreviewLines, 0)
	lines = lines[:len(lines)-more]
	size := theme.RowNote.Size(m.scale)
	lineH := size * 1.55
	gutter := float32(len(strconv.Itoa(len(lines))))*size*0.62 + 4*m.k
	ui.Key(c, "preview:"+f.Path, func() {
		pane.ScrollArea(c, nil, func(c *ui.Ctx) {
			ui.Col(c).W(ui.Pct(1)).PadAll(m.inset).Body(func() {
				for i, line := range lines {
					ink := semantic.Text.Default
					if i < front {
						ink = semantic.Accent.Foreground
					}
					ui.Row(c).W(ui.Pct(1)).Gap(m.inset).Align(ui.AlignStart, ui.AlignStart).Body(func() {
						ui.Text(c, strconv.Itoa(i+1), ui.TextStyle{
							Family:     theme.MonoFontFamily,
							Size:       size * 0.9,
							LineHeight: lineH / max(size*0.9, 1),
							Features:   "tnum",
						}).Fg(semantic.Text.Muted).W(ui.Px(gutter)).Shrink(0).
							TextAlign(ui.TextAlignEnd).PassThrough()
						ui.Text(c, line, ui.TextStyle{
							Family:     theme.MonoFontFamily,
							Size:       size,
							LineHeight: lineH / max(size, 1),
						}).Fg(ink).W(ui.Flex(1)).MinW(ui.Px(0))
					})
				}
				if more > 0 {
					ui.Row(c).Pad(ui.EdgeTRBL(4*m.k, 0, 0, gutter+m.inset)).Body(func() {
						components.Label(c, locales.ExportMoreLines(more), theme.RowNote, semantic.Text.Muted)
					})
				}
			})
		}, pane.ScrollAreaOpts{
			Axes:       ui.ScrollVertical,
			Scrollbar:  exportScrollbar(semantic),
			ScrollOpts: ui.ScrollOpts{WheelOverscroll: true},
		}).H(ui.Flex(1)).MinH(ui.Px(0)).W(ui.Pct(1))
	})
}

// previewPicture shows a picture as it will be copied, and its size.
func previewPicture(c *ui.Ctx, semantic theme.Theme, m exportMetrics, job *exportJob, plan export.Plan, f export.File) {
	bitmap, state := job.pictures.Picture(f.Media, time.Unix(0, 0).Add(c.Now()))
	ui.Col(c).H(ui.Flex(1)).MinH(ui.Px(0)).PadAll(m.inset).Gap(m.gap).Body(func() {
		ui.Box(c).H(ui.Flex(1)).MinH(ui.Px(0)).W(ui.Pct(1)).Radius(8*m.k).Bg(semantic.Surface.Inset).
			Align(ui.AlignCenter, ui.AlignCenter).Clip(ui.ClipRounded).Body(func() {
			switch {
			case bitmap != nil:
				if img, ok := bitmap.HandleFor(c.Resources()); ok {
					ui.Image(c, img, ui.ImageOpts{Fit: ui.ImageFitContain}).Size(ui.Pct(1), ui.Pct(1))
					break
				}
				exportSpinner(c, semantic, 16*m.k)
			case state == page.PictureMissing:
				components.Icon(c, components.IconImageOff.SVG(), 28*m.k, semantic.Text.Muted)
			default:
				exportSpinner(c, semantic, 16*m.k)
			}
		})
		note := locales.ExportPictureNote(components.Thousands(f.Picture.Width), components.Thousands(f.Picture.Height),
			components.Bytes(plan.Size(f)))
		components.TabularLabel(c, note, theme.TextSmall, semantic.Text.Muted).Shrink(0)
	})
}

func previewFolder(c *ui.Ctx, semantic theme.Theme, m exportMetrics, f export.File) {
	var parts []string
	if f.Sheets > 0 {
		parts = append(parts, locales.SheetsCount(f.Sheets))
	}
	if f.Pictures > 0 {
		parts = append(parts, locales.PicturesCount(f.Pictures))
	}
	if f.Folders > 0 {
		parts = append(parts, locales.GroupsCount(f.Folders))
	}
	ui.Col(c).H(ui.Flex(1)).W(ui.Pct(1)).MinW(ui.Px(0)).PadXY(m.inset, 0).Align(ui.AlignCenter, ui.AlignCenter).Gap(m.gap).Body(func() {
		components.Icon(c, components.IconFolder.SVG(), 36*m.k, semantic.Icon.Muted).Shrink(0)
		components.Label(c, f.Name(), theme.RowTitle, semantic.Text.Default).MaxW(ui.Pct(1)).MinW(ui.Px(0))
		components.TabularLabel(c, strings.Join(parts, " · "), theme.RowNote, semantic.Text.Muted).
			MaxW(ui.Pct(1)).MinW(ui.Px(0))
	})
}

// exportOptions are the choices of how the files are written, each
// shown in the preview as it is changed.
func (a *AppState) exportOptions(c *ui.Ctx, semantic theme.Theme, m exportMetrics, job *exportJob, animate bool) {
	choice := func(key, label string, options ...components.SegmentOption) func() {
		return func() {
			components.Segmented{Key: key, Label: label, Animate: animate, Options: options}.View(c, semantic)
		}
	}
	components.SettingGroup{Key: "export-options", Label: locales.ExportOptions(), Children: func() {
		exportOption(c, semantic, m, locales.ExportFormat(), locales.ExportFormatNote(), choice("export-format", locales.ExportFormat(),
			components.SegmentOption{Key: "markdown", Label: locales.Markdown(), Selected: !a.exportPDF, Action: func() { a.setExportPDF(false) }},
			components.SegmentOption{Key: "pdf", Label: locales.Pdf(), Selected: a.exportPDF, Action: func() { a.setExportPDF(true) }}))
		components.HorizontalDivider(c, semantic, components.VariantDivider)
		// A PDF is the sheet as it reads, on paper: no front matter to put in
		// it.
		if !a.exportPDF {
			exportOption(c, semantic, m, locales.ExportFrontMatter(), locales.ExportFrontMatterNote(), func() {
				components.Switch{Key: "front-matter", Label: locales.ExportFrontMatter(), Selected: a.exportFrontMatter,
					Disabled: job.writing, Animate: animate, Action: a.setExportFrontMatter}.View(c, semantic)
			})
			return
		}
		colors := func(key, label string, colors exportColors) components.SegmentOption {
			return components.SegmentOption{Key: key, Label: label, Selected: a.exportColors == colors,
				Action: func() { a.setExportColors(colors) }}
		}
		exportOption(c, semantic, m, locales.ExportColors(), locales.ExportColorsNote(), choice("export-colors", locales.ExportColors(),
			colors("print", locales.ExportColorsPrint(), colorsPrint),
			colors("light", locales.ThemeLight(), colorsLight),
			colors("dark", locales.ThemeDark(), colorsDark)))
		components.HorizontalDivider(c, semantic, components.VariantDivider)
		letter := a.exportPaper() == pdf.Letter
		exportOption(c, semantic, m, locales.ExportPaper(), "", choice("export-paper", locales.ExportPaper(),
			components.SegmentOption{Key: "a4", Label: locales.PaperA4(), Selected: !letter, Action: func() { a.setExportPaper(pdf.A4) }},
			components.SegmentOption{Key: "letter", Label: locales.PaperLetter(), Selected: letter, Action: func() { a.setExportPaper(pdf.Letter) }}))
	}}.View(c, semantic).Shrink(0)
}

// exportOption is one option, set for a narrow column: its name beside its
// control, and what it does, where it needs telling, under both.
func exportOption(c *ui.Ctx, semantic theme.Theme, m exportMetrics, label, note string, ctrl func()) {
	ui.Col(c).W(ui.Pct(1)).MinW(ui.Px(0)).Shrink(0).PadAll(m.inset).Gap(theme.Space06.DIPs(m.scale)).Body(func() {
		ui.Row(c).W(ui.Pct(1)).MinW(ui.Px(0)).Gap(m.gap).Align(ui.AlignStart, ui.AlignCenter).Body(func() {
			components.Label(c, label, theme.TextDefault, semantic.Text.Default).W(ui.Flex(1)).MinW(ui.Px(0))
			ui.Box(c).Shrink(0).Body(ctrl)
		})
		if note != "" {
			components.Label(c, note, theme.TextSmall, semantic.Text.Muted).W(ui.Pct(1)).MinW(ui.Px(0))
		}
	})
}

// exportFoot says where the export goes, how far writing has come or why
// it stopped, beside Cancel and Export.
func (a *AppState) exportFoot(c *ui.Ctx, semantic theme.Theme, m exportMetrics, job *exportJob, animate bool) {
	ui.Row(c).W(ui.Pct(1)).Gap(m.gap).Align(ui.AlignStart, ui.AlignCenter).Shrink(0).Body(func() {
		ui.Row(c).W(ui.Flex(1)).MinW(ui.Px(0)).Gap(theme.Space08.DIPs(m.scale)).Align(ui.AlignStart, ui.AlignCenter).Body(func() {
			switch {
			case job.writing && job.plan != nil:
				total := len(job.plan.Files)
				exportProgressBar(c, semantic, float64(job.written)/float64(max(total, 1)), 140*m.k, 6*m.k)
				components.TabularLabel(c, locales.ExportWriting(components.Thousands(job.written), components.Thousands(total)), theme.TextSmall, semantic.Text.Muted).
					MaxLines(1)
			case job.writeErr != nil:
				exportFailure(c, semantic, m, job.writeErr)
			case job.plan != nil && job.planErr == nil:
				components.TabularLabel(c, locales.ExportInto(len(job.plan.Files), shownPath(job.dir)), theme.TextSmall,
					semantic.Text.Muted).MaxLines(1).Truncate(ui.TruncateMiddle).MinW(ui.Px(0))
			}
		})
		components.Button{Key: "cancel", Label: locales.Cancel(), Style: components.SubtleButton,
			Size: components.MediumButton, Animate: animate, Action: a.closeExport, Disabled: job.writing}.View(c, semantic)
		components.Button{Key: "export", Label: locales.Export(), Style: components.PrimaryButton,
			Size: components.MediumButton, Animate: animate, Disabled: job.writing || job.plan == nil || job.planErr != nil,
			Action: a.runExport}.View(c, semantic)
	})
}

// exportFailure says why the export cannot go on, in the danger's ink.
func exportFailure(c *ui.Ctx, semantic theme.Theme, m exportMetrics, err error) {
	ui.Row(c).W(ui.Pct(1)).MinW(ui.Px(0)).Gap(theme.Space06.DIPs(m.scale)).Align(ui.AlignStart, ui.AlignCenter).PadXY(theme.Space08.DIPs(m.scale), 0).Body(func() {
		components.Icon(c, components.IconError.SVG(), m.inline, semantic.Status.Danger.Foreground).Shrink(0)
		components.Label(c, describeNotice(err), theme.TextSmall, semantic.Status.Danger.Foreground).W(ui.Flex(1)).MinW(ui.Px(0)).MaxLines(2)
	})
}

func exportProgressBar(c *ui.Ctx, semantic theme.Theme, frac float64, width, height float32) {
	frac = max(0, min(1, frac))
	control.Progress(c, frac, control.ProgressOpts{Max: 1}).
		Size(ui.Px(width), ui.Px(height)).Shrink(0).
		Radius(height / 2).Bg(semantic.Surface.Inset).Clip(ui.ClipRounded).
		Body(func() {
			if frac > 0 {
				ui.Box(c).H(ui.Pct(1)).W(ui.Pct(float32(frac))).Bg(semantic.Accent.Foreground).Radius(height / 2)
			}
		})
}

func exportSpinner(c *ui.Ctx, semantic theme.Theme, size float32) {
	spinRef := ui.Use[ui.Ref](c)
	ui.Box(c).Ref(spinRef).Size(ui.Px(size), ui.Px(size)).Shrink(0).Draw(func(p *ui.Canvas, r geom.RectF) {
		phase := float32(p.Now().Seconds() * 2 * math.Pi)
		cx := float32(r.X + r.W/2)
		cy := float32(r.Y + r.H/2)
		rad := float32(min(r.W, r.H))*0.5 - 1.5
		if rad <= 0 {
			return
		}
		var track svg.PathBuilder
		addArc(&track, cx, cy, rad, 0, 2*math.Pi)
		p.StrokePath(svg.WrapPath(track.Commands()), svg.StrokeStyle{Width: 1.5}, semantic.Border.Variant)
		var arc svg.PathBuilder
		addArc(&arc, cx, cy, rad, phase, phase+math.Pi*1.1)
		p.StrokePath(svg.WrapPath(arc.Commands()), svg.StrokeStyle{Width: 1.5, Cap: svg.CapRound}, semantic.Text.Muted)
		spinRef.RequestDraw()
	})
}

func addArc(pb *svg.PathBuilder, cx, cy, r, start, end float32) {
	const steps = 20
	for i := 0; i <= steps; i++ {
		a := start + (end-start)*float32(i)/steps
		x := cx + r*float32(math.Cos(float64(a)))
		y := cy + r*float32(math.Sin(float64(a)))
		if i == 0 {
			pb.MoveTo(x, y)
		} else {
			pb.LineTo(x, y)
		}
	}
}
