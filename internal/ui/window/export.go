package window

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/ekesti/etch"
	"github.com/ekesti/etch/sys/dialog"
	"github.com/ekesti/etch/sys/locale"
	"github.com/ekesti/etch/sys/paths"
	sysshell "github.com/ekesti/etch/sys/shell"
	"github.com/ekesti/etch/ui"

	"github.com/caelyreth/incipit/internal/app/export"
	"github.com/caelyreth/incipit/internal/app/library"
	"github.com/caelyreth/incipit/internal/app/themes"
	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/engine"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/ui/page"
	"github.com/caelyreth/incipit/internal/ui/pdf"
	"github.com/caelyreth/incipit/internal/ui/shell"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
)

// Export writes a sheet or a group out of the notebook as files (package
// export). The window only gathers what to write: each sheet's title,
// times and tags and a way to read its document, from its engine when it
// is open and else from the notebook, and each picture's file. The export
// window, modal to the main one, shows the plan of it, every file by the
// name it will have and what it holds, and writes exactly that, off the UI
// thread (export_view.go).

// exportJob is one export as its window shows it.
type exportJob struct {
	// name is what is exported, as the app names it; group tells a group
	// from a sheet.
	name  string
	group bool
	// sheet or folder is what to write: a group's when group is set.
	sheet  export.Sheet
	folder export.Folder
	sheets int
	// dir is the folder written into.
	dir string
	// plan is what will be written into dir, nil while it is read;
	// planned counts the plans asked for, so one made for an earlier dir
	// is dropped.
	plan    *export.Plan
	planErr error
	planned int
	// shown is the planned file the preview shows, by its path.
	shown string
	// written counts the files written while writing; writeErr is why
	// writing last stopped.
	writing  bool
	written  int
	writeErr error
	// pictures are the previews of pictures, read as they are shown.
	pictures *page.Pictures
	// pages previews the pages of the PDF at the path pagesOf.
	pages   *pagePreview
	pagesOf string
}

// exportPreviewSide is the longest side a picture's preview is read at.
const exportPreviewSide = 720

// Export is part of shell.Library: it opens the export window for an
// object, "sheet:" or "group:" and its ID.
func (a *AppState) Export(id string) {
	if a.exporting != nil {
		if a.exportWindow != nil {
			a.exportWindow.Focus()
		}
		return
	}
	job, ok := a.exportJob(id)
	if !ok {
		return
	}
	job.dir = a.exportDir
	if job.dir == "" || !isDir(job.dir) {
		job.dir = defaultExportDir()
	}
	if a.exportPage.Width <= 0 && a.running {
		// The region is the system's, known once the app runs.
		a.exportPage = pdf.PaperFor(locale.CurrentRegion().Locale)
	}
	a.exporting = job
	a.openExportWindow()
	a.planExport()
}

func defaultExportDir() string {
	for _, kind := range []paths.Name{paths.Desktop, paths.Documents} {
		if dir, err := paths.Get(kind); err == nil && isDir(dir) {
			return dir
		}
	}
	if home, err := os.UserHomeDir(); err == nil && isDir(home) {
		return home
	}
	return ""
}

// exportJob is what exporting the object id writes.
func (a *AppState) exportJob(id string) (*exportJob, bool) {
	if name, ok := strings.CutPrefix(id, "sheet:"); ok {
		session, ok := a.sessionOf(name)
		if !ok {
			return nil, false
		}
		sheet := a.exportSheet(session)
		return &exportJob{name: sheet.Title, sheet: sheet, sheets: 1}, true
	}
	if name, ok := strings.CutPrefix(id, "group:"); ok {
		group, ok := a.Group(name)
		if !ok {
			return nil, false
		}
		folder, count := a.exportFolder(group)
		return &exportJob{name: folder.Name, group: true, folder: folder, sheets: count}, true
	}
	return nil, false
}

// exportFolder is a group to write, its groups within, and how many sheets
// it holds in all. A smart folder holds what its query finds.
func (a *AppState) exportFolder(group shell.GroupItem) (export.Folder, int) {
	folder := export.Folder{Name: group.Title()}
	count := 0
	for _, item := range a.Sheets(shell.Place{Kind: shell.PlaceGroup, Group: group.ID}) {
		if session, ok := a.sessionOf(item.ID); ok {
			folder.Sheets = append(folder.Sheets, a.exportSheet(session))
			count++
		}
	}
	if !group.Smart() {
		for _, sub := range a.library.Groups(groupOf(group.ID)) {
			inner, n := a.exportFolder(a.groupItem(sub))
			folder.Folders = append(folder.Folders, inner)
			count += n
		}
	}
	return folder, count
}

// exportSheet is a sheet to write: its title, times and tags, and its
// document read from the snapshot it has now if it is open, which the
// notebook may not hold yet, and else from the notebook.
func (a *AppState) exportSheet(session *sheetSession) export.Sheet {
	title := strings.TrimSpace(session.Title())
	if title == "" {
		title = locales.Untitled()
	}
	sheet := export.Sheet{Title: title, Tags: tagNames(session.summary.Tags)}
	if s, ok := a.library.Sheet(library.SheetID(session.key)); ok {
		sheet.Created, sheet.Updated = s.Created, s.Updated
	}
	switch {
	case session.engine != nil:
		snap := session.engine.Snapshot()
		sheet.Read = func() (*doc.Snapshot, error) { return snap, nil }
	case a.notebook != nil:
		store, key := a.notebook.store, session.key
		sheet.Read = func() (*doc.Snapshot, error) {
			return store.LoadPage(key, profile.Schema(), doc.NewInterner())
		}
	}
	return sheet
}

// exportPictures finds a picture's file in the notebook, saved under the
// name it came with.
func (a *AppState) exportPictures() export.Pictures {
	if a.notebook == nil {
		return nil
	}
	store := a.notebook.store
	return func(media string) (export.Picture, bool) {
		m, ok := store.Media(media)
		if !ok {
			return export.Picture{}, false
		}
		return export.Picture{Path: store.MediaFile(m), Name: m.FileName(), Type: m.Type, Width: m.Width, Height: m.Height}, true
	}
}

// planExport plans the export into its folder off the UI thread: the
// sheets are read and written out in memory, and the folder looked at for
// names taken. A plan for a folder since left is dropped.
func (a *AppState) planExport() {
	job := a.exporting
	if job == nil {
		return
	}
	job.planned++
	planned, dir := job.planned, job.dir
	job.plan, job.planErr = nil, nil
	job.dropPages()
	pictures, typeset := a.exportPictures(), a.exportTypeset()
	go func() {
		var plan export.Plan
		var err error
		if job.group {
			plan, err = export.PlanFolder(dir, job.folder, pictures, typeset)
		} else {
			plan, err = export.PlanSheet(dir, job.sheet, pictures, typeset)
		}
		a.onUI(func() {
			if a.exporting != job || job.planned != planned {
				return
			}
			plan.FrontMatter = a.exportFrontMatter
			job.plan, job.planErr = &plan, err
			if !planHas(plan, job.shown) {
				job.shown = firstSheet(plan)
			}
			a.invalidateExport()
		})
	}()
}

// planHas reports whether a plan makes the file at rel.
func planHas(p export.Plan, rel string) bool {
	for _, f := range p.Files {
		if f.Path == rel {
			return true
		}
	}
	return false
}

// firstSheet is the first sheet's file a plan makes, which the preview
// shows first.
func firstSheet(p export.Plan) string {
	for _, f := range p.Files {
		if f.Kind == export.KindSheet {
			return f.Path
		}
	}
	return ""
}

// printBody is the size, in points, body text prints at.
const printBody = 11

// exportTypeset is how an export makes a sheet a PDF, nil for Markdown.
func (a *AppState) exportTypeset() export.Typeset {
	if !a.exportPDF {
		return nil
	}
	lay := a.exportLayout()
	return func(snap *doc.Snapshot, title string) ([]byte, int, error) {
		l, err := lay(snap, title)
		if err != nil {
			return nil, 0, err
		}
		var out bytes.Buffer
		err = l.Write(&out)
		return out.Bytes(), l.Pages(), err
	}
}

// sheetLayout lays a sheet out on pages: what a PDF is written from, and
// its preview drawn from.
type sheetLayout func(snap *doc.Snapshot, title string) (*pdf.Layout, error)

// exportColors are the colors a PDF is in.
type exportColors uint8

const (
	// colorsPrint is dark ink on white paper, whatever the theme.
	colorsPrint exportColors = iota
	// colorsLight and colorsDark are the light and the dark theme chosen in
	// the settings, on their own page, to be read on a screen.
	colorsLight
	colorsDark
)

// exportLook is the theme a PDF's pages are drawn in, its page their ground.
func (a *AppState) exportLook() theme.Theme {
	if a.exportColors == colorsPrint {
		return page.Inked(a.Shell.Settings.WithPalette(themes.DefaultLight()).Semantic())
	}
	values, dark := a.Product.Appearance, a.exportColors == colorsDark
	id := values.ResolvedLightTheme()
	if dark {
		id = values.ResolvedDarkTheme()
	}
	return a.Shell.Settings.WithPalette(themes.Resolve(a.themes.entries, id, dark).Palette).Semantic()
}

// exportLayout is how a sheet is laid out on pages: as it reads
// (page.Print), in the colors and on the paper chosen, its body text at
// printBody. It may be run off the UI thread.
func (a *AppState) exportLayout() sheetLayout {
	prog, err := a.Product.PrintProgram()
	if err != nil {
		return func(*doc.Snapshot, string) (*pdf.Layout, error) { return nil, err }
	}
	colors, prose := a.exportLook(), a.Shell.Settings.Prose()
	paper := a.exportPaper()
	width, tall := paper.Text()
	width, tall = width*prose.FontSize/printBody, tall*prose.FontSize/printBody
	read := a.readPicture
	return func(snap *doc.Snapshot, title string) (*pdf.Layout, error) {
		if snap == nil {
			var err error
			if snap, err = profile.EmptyPage(1, 1, doc.NewInterner()); err != nil {
				return nil, err
			}
		}
		d, flow := page.Print(engine.New(snap, prog, engine.Options{}), colors, prose, &page.Pictures{Read: read}, width, tall)
		return pdf.Lay(d, pdf.Options{
			Page:   paper,
			Title:  title,
			Ground: colors.Surface.Page,
			Made:   time.Now(),
			Flow:   flow,
			Foot:   func(pages int) *pdf.Drawing { return page.Folios(pages, colors, prose, width) },
		})
	}
}

// exportPaper is the paper a PDF is laid out on: the one last chosen this
// session, which an export starts as the reader's region's.
func (a *AppState) exportPaper() pdf.Page {
	if a.exportPage.Width > 0 {
		return a.exportPage
	}
	return pdf.A4
}

// setExportPaper lays PDFs out on paper, for this export and those after
// it this session.
func (a *AppState) setExportPaper(paper pdf.Page) {
	if a.exportPaper() == paper || a.exporting != nil && a.exporting.writing {
		return
	}
	a.exportPage = paper
	a.planExport()
	a.invalidateExport()
}

// setExportColors has PDFs in colors, for this export and those after it
// this session.
func (a *AppState) setExportColors(colors exportColors) {
	if a.exportColors == colors || a.exporting != nil && a.exporting.writing {
		return
	}
	a.exportColors = colors
	a.planExport()
	a.invalidateExport()
}

// setExportPDF writes the export as PDF or as Markdown, planned anew.
func (a *AppState) setExportPDF(on bool) {
	if a.exportPDF == on || a.exporting != nil && a.exporting.writing {
		return
	}
	a.exportPDF = on
	a.planExport()
	a.invalidateExport()
}

// setExportFrontMatter turns front matter on or off for this export and
// those after it this session.
func (a *AppState) setExportFrontMatter(on bool) {
	a.exportFrontMatter = on
	if job := a.exporting; job != nil && job.plan != nil {
		job.plan.FrontMatter = on
	}
	a.invalidateExport()
}

// exportInto has the export written into dir, planned there anew.
func (a *AppState) exportInto(dir string) {
	job := a.exporting
	if job == nil || job.writing || dir == "" {
		return
	}
	job.dir, job.writeErr = dir, nil
	a.exportDir = dir
	a.planExport()
	a.invalidateExport()
}

// exportPlaces are the folders offered to export into: the Desktop,
// Documents and Downloads, and the last chosen this session where it is
// another.
func (a *AppState) exportPlaces() []string {
	var places []string
	for _, name := range []paths.Name{paths.Desktop, paths.Documents, paths.Downloads} {
		if dir, err := paths.Get(name); err == nil && isDir(dir) {
			places = append(places, dir)
		}
	}
	if dir := a.exportDir; dir != "" && isDir(dir) && !containsPath(places, dir) {
		places = append(places, dir)
	}
	return places
}

func containsPath(paths []string, p string) bool {
	for _, q := range paths {
		if filepath.Clean(q) == filepath.Clean(p) {
			return true
		}
	}
	return false
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func (a *AppState) newExportPictures() *page.Pictures {
	return &page.Pictures{
		Read:    a.readPicture,
		MaxSide: exportPreviewSide,
		Wake:    func() { a.onUI(a.invalidateExport) },
	}
}

// openExportWindow shows the export window, modal to the main window, as
// a sheet of it on macOS.
func (a *AppState) openExportWindow() {
	scale := a.Shell.Settings.UIFontSize / theme.DefaultUIFontSize
	a.exporting.pictures = a.newExportPictures()
	view := ui.New(a.exportView)
	window, err := etch.NewWindow(etch.WindowOptions{
		Title:           locales.ExportTitle(a.exporting.name),
		Width:           int(880 * scale),
		Height:          int(720 * scale),
		MinWidth:        int(720 * scale),
		MinHeight:       int(600 * scale),
		Parent:          a.mainWindow,
		Modal:           true,
		Content:         view.Content(),
		BackgroundColor: colorHex(a.Shell.Settings.Semantic().Surface.Background),
	})
	if err != nil {
		a.exporting = nil
		a.fail(locales.CouldntRunCommand(), err)
		return
	}
	window.OnClose(func(e *etch.CloseEvent) {
		if a.exportingBusy() {
			e.PreventDefault()
			a.warnExportBusy(window)
		}
	})
	window.OnClosed(func() {
		if a.exporting != nil {
			a.exporting.dropPages()
		}
		a.exporting, a.exportWindow, a.exportUI = nil, nil, nil
		a.syncMenu()
	})
	a.exportUI = view
	a.exportWindow = window
	a.syncMenu()
}

func (a *AppState) exportingBusy() bool {
	return a != nil && a.exporting != nil && a.exporting.writing
}

func (a *AppState) warnExportBusy(parent *etch.Window) {
	if a == nil {
		return
	}
	if parent == nil {
		if a.exportWindow != nil && !a.exportWindow.IsDestroyed() {
			parent = a.exportWindow
		} else {
			parent = a.mainWindow
		}
	}
	if a.exportWindow != nil && !a.exportWindow.IsDestroyed() {
		a.exportWindow.Restore()
		a.exportWindow.Focus()
	}
	go func() {
		_, _ = dialog.Message(dialog.MessageOptions{
			Parent:  parent,
			Type:    dialog.MessageInfo,
			Title:   locales.ExportInProgressTitle(),
			Message: locales.ExportInProgressMessage(),
		})
	}()
}

// invalidateExport redraws the export window.
func (a *AppState) invalidateExport() {
	a.bumpExport()
	if w := a.exportWindow; w != nil && !w.IsDestroyed() {
		w.Invalidate()
	}
}

// closeExport closes the export window, unless it is writing.
func (a *AppState) closeExport() {
	if a.exportingBusy() {
		a.warnExportBusy(a.exportWindow)
		return
	}
	if a.exportWindow != nil {
		a.exportWindow.Close()
	}
}

// chooseExportDir asks for another folder to export into.
func (a *AppState) chooseExportDir() {
	job, window := a.exporting, a.exportWindow
	if job == nil || job.writing {
		return
	}
	go func() {
		paths, err := dialog.Open(dialog.OpenOptions{
			Parent: window, Title: locales.ChooseExportFolder(), DefaultPath: job.dir,
			Directory: true, CreateDirectories: true, ButtonLabel: locales.ChooseFolder(),
		})
		if err != nil {
			if window != nil && !window.IsDestroyed() {
				_, _ = dialog.Message(dialog.MessageOptions{
					Parent:  window,
					Type:    dialog.MessageError,
					Title:   locales.CouldntOpenDialog(),
					Message: describeNotice(err),
				})
				return
			}
			a.onUI(func() { a.fail(locales.CouldntOpenDialog(), err) })
			return
		}
		if len(paths) == 0 {
			return
		}
		a.onUI(func() { a.exportInto(paths[0]) })
	}()
}

// runExport writes the plan off the UI thread, counting the files as they
// are written. Done, the window closes and a notice tells where the files
// are; failed, it stays open saying why, planned anew to try again.
func (a *AppState) runExport() {
	job := a.exporting
	if job == nil || job.writing || job.plan == nil || job.planErr != nil {
		return
	}
	plan := *job.plan
	job.writing, job.written, job.writeErr = true, 0, nil
	go func() {
		top, err := plan.Write(func(n int) {
			a.onUI(func() {
				job.written = n
				a.invalidateExport()
			})
		})
		a.onUI(func() {
			job.writing = false
			if err != nil {
				job.writeErr = err
				a.planExport()
				return
			}
			a.closeExport()
			a.Notices.Post(Notice{Kind: NoticeSuccess, Title: locales.Exported(job.name), Description: shownPath(top),
				Action: locales.RevealInFileManager(), OnAction: func() {
					if err := sysshell.ShowItemInFolder(top); err != nil {
						a.fail(locales.RevealInFileManager(), err)
					}
				}})
		})
	}()
}

// shownPath is a path as people read it: the home folder as ~ on Unix, and
// the full native path on Windows.
func shownPath(path string) string {
	home, _ := os.UserHomeDir()
	return shownPathFor(path, home, runtime.GOOS)
}

func shownPathFor(path, home, goos string) string {
	if goos == "windows" || home == "" {
		return path
	}
	if rest, ok := strings.CutPrefix(path, home); ok && (rest == "" || rest[0] == os.PathSeparator) {
		return "~" + rest
	}
	return path
}
