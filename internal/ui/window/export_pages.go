package window

import (
	"image"
	"slices"
	"sync"

	"github.com/caelyreth/incipit/internal/app/export"
	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/page"
	"github.com/caelyreth/incipit/internal/ui/pdf"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/ekesti/etch/gfx/geom"
	"github.com/ekesti/etch/gfx/gpu"
	"github.com/ekesti/etch/kit/pane"
	"github.com/ekesti/etch/sys/input"
	"github.com/ekesti/etch/ui"
)

// A sheet's PDF is previewed as its pages, one under another, as they will
// be: the preview lays the sheet out as the PDF was and draws the same
// layout (pdf.Layout.Image). The plan says how many pages there are, so
// their paper stands at once; each is drawn, off the UI thread, as it comes
// into view, at the pixels it shows at.

const (
	// exportPagesKept is how many drawn pages the preview keeps; more would
	// hold a long sheet's every page at the display's pixels.
	exportPagesKept = 12
	// exportPageWidth is the widest a page is shown, in the window's units:
	// about its size on paper.
	exportPageWidth = 640
)

// pageBitmap wraps a rasterized *image.RGBA page for upload into GPU image stores.
type pageBitmap struct {
	w, h int
	pix  []byte

	mu      sync.Mutex
	handles map[page.ImageStore]gpu.ImageHandle
}

func newPageBitmap(img *image.RGBA) *pageBitmap {
	if img == nil {
		return nil
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	var pix []byte
	if img.Stride == w*4 && b.Min == (image.Point{}) {
		pix = img.Pix
	} else {
		pix = make([]byte, w*h*4)
		for y := 0; y < h; y++ {
			off := img.PixOffset(b.Min.X, b.Min.Y+y)
			copy(pix[y*w*4:(y+1)*w*4], img.Pix[off:off+w*4])
		}
	}
	return &pageBitmap{w: w, h: h, pix: pix}
}

func (b *pageBitmap) handleFor(store page.ImageStore) (gpu.ImageHandle, bool) {
	if b == nil || store == nil || b.w <= 0 || b.h <= 0 || len(b.pix) < b.w*b.h*4 {
		return gpu.ImageHandle{}, false
	}
	b.mu.Lock()
	if h, ok := b.handles[store]; ok && h.Valid() {
		b.mu.Unlock()
		return h, true
	}
	b.mu.Unlock()

	h, err := store.UploadImageBytes(b.w, b.h, b.pix, gpu.TexFormatRGBA8Premul)
	if err != nil {
		return gpu.ImageHandle{}, false
	}
	b.mu.Lock()
	if b.handles == nil {
		b.handles = map[page.ImageStore]gpu.ImageHandle{}
	}
	b.handles[store] = h
	b.mu.Unlock()
	return h, true
}

func (b *pageBitmap) release() {
	if b == nil {
		return
	}
	b.mu.Lock()
	handles := b.handles
	b.handles = nil
	b.mu.Unlock()
	for store, h := range handles {
		if store != nil && h.Valid() {
			store.DeleteImage(h)
		}
	}
}

// pagePreview is the preview of one file's pages.
type pagePreview struct {
	// lay lays the file's sheet out; wake asks for a frame.
	lay  func() (*pdf.Layout, error)
	wake func()

	mu     sync.Mutex
	layout *pdf.Layout
	err    error
	// drawn are the pages drawn, wanted the pages and widths asked for and
	// not drawn yet, and asked the pages in the order last asked for.
	drawn  map[int]drawnPage
	wanted map[int]int
	asked  []int
	// working is whether a goroutine draws what is wanted, and closed
	// whether the preview shows no more.
	working, closed bool
}

type drawnPage struct {
	width  int
	bitmap *pageBitmap
}

// page is page i as last drawn, nil until it is; it is drawn again where it
// now shows width pixels wide.
func (v *pagePreview) page(i, width int) *pageBitmap {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.asked = append(slices.DeleteFunc(v.asked, func(j int) bool { return j == i }), i)
	got := v.drawn[i]
	if got.width != width && width > 0 && v.err == nil && !v.closed {
		if v.wanted == nil {
			v.wanted = map[int]int{}
		}
		v.wanted[i] = width
		if !v.working {
			v.working = true
			go v.work()
		}
	}
	return got.bitmap
}

// failed is why the pages cannot be shown, nil while they can.
func (v *pagePreview) failed() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.err
}

// close stops the preview drawing and releases cached GPU page bitmaps.
func (v *pagePreview) close() {
	v.mu.Lock()
	v.closed = true
	drawn := v.drawn
	v.drawn = nil
	v.mu.Unlock()
	for _, dp := range drawn {
		dp.bitmap.release()
	}
}

// work draws the pages wanted, the last asked for first, until none is.
func (v *pagePreview) work() {
	for {
		v.mu.Lock()
		i := -1
		for _, j := range slices.Backward(v.asked) {
			if _, ok := v.wanted[j]; ok {
				i = j
				break
			}
		}
		if i < 0 || v.closed {
			v.working = false
			v.mu.Unlock()
			return
		}
		width, layout := v.wanted[i], v.layout
		v.mu.Unlock()

		var err error
		var bitmap *pageBitmap
		if layout == nil {
			layout, err = v.lay()
		}
		if err == nil {
			bitmap = newPageBitmap(layout.Image(i, width))
		}

		var evicted []*pageBitmap
		v.mu.Lock()
		v.layout, v.err = layout, err
		if err != nil {
			clear(v.wanted)
		} else if v.closed {
			if bitmap != nil {
				evicted = append(evicted, bitmap)
			}
		} else {
			if v.drawn == nil {
				v.drawn = map[int]drawnPage{}
			}
			if prev := v.drawn[i].bitmap; prev != nil && prev != bitmap {
				evicted = append(evicted, prev)
			}
			v.drawn[i] = drawnPage{width, bitmap}
			if v.wanted[i] == width {
				delete(v.wanted, i)
			}
			for len(v.asked) > exportPagesKept {
				old := v.asked[0]
				if dp, ok := v.drawn[old]; ok && dp.bitmap != nil {
					evicted = append(evicted, dp.bitmap)
				}
				delete(v.drawn, old)
				delete(v.wanted, old)
				v.asked = v.asked[1:]
			}
		}
		wake := v.wake
		v.mu.Unlock()
		for _, b := range evicted {
			b.release()
		}
		if wake != nil {
			wake()
		}
	}
}

// sheetFor finds the export.Sheet corresponding to a KindSheet file in job.plan.
func (job *exportJob) sheetFor(f export.File) (export.Sheet, bool) {
	if !job.group {
		return job.sheet, true
	}
	if job.plan == nil {
		return export.Sheet{}, false
	}
	idx := 0
	found := false
	for _, pf := range job.plan.Files {
		if pf.Kind != export.KindSheet {
			continue
		}
		if pf.Path == f.Path {
			found = true
			break
		}
		idx++
	}
	if !found {
		return export.Sheet{}, false
	}
	var all []export.Sheet
	var walk func(export.Folder)
	walk = func(dir export.Folder) {
		all = append(all, dir.Sheets...)
		for _, sub := range dir.Folders {
			walk(sub)
		}
	}
	walk(job.folder)
	if idx >= len(all) {
		return export.Sheet{}, false
	}
	return all[idx], true
}

// exportPages is the preview of the pages of f, of the plan shown.
func (a *AppState) exportPages(job *exportJob, f export.File) *pagePreview {
	if job.pages != nil && job.pagesOf == f.Path {
		return job.pages
	}
	job.dropPages()
	lay := a.exportLayout()
	sheet, ok := job.sheetFor(f)
	job.pagesOf = f.Path
	job.pages = &pagePreview{wake: func() { a.onUI(a.invalidateExport) }, lay: func() (*pdf.Layout, error) {
		if !ok {
			return lay(nil, f.Name())
		}
		var snap *doc.Snapshot
		if sheet.Read != nil {
			var err error
			snap, err = sheet.Read()
			if err != nil {
				return nil, err
			}
		}
		return lay(snap, sheet.Title)
	}}
	return job.pages
}

// dropPages lets go of the pages previewed, as the plan they are of is.
func (job *exportJob) dropPages() {
	if job.pages != nil {
		job.pages.close()
	}
	job.pages, job.pagesOf = nil, ""
}

// previewPages shows a sheet's PDF as its pages, in the colors they are in,
// on the window's ground.
func (a *AppState) previewPages(c *ui.Ctx, semantic theme.Theme, m exportMetrics, job *exportJob, f export.File) {
	pages, paper := a.exportPages(job, f), a.exportPaper()
	if err := pages.failed(); err != nil {
		ui.Col(c).H(ui.Flex(1)).W(ui.Pct(1)).MinW(ui.Px(0)).PadAll(m.inset).Align(ui.AlignStart, ui.AlignCenter).Body(func() {
			exportFailure(c, semantic, m, err)
		})
		return
	}
	gap := theme.Space16.DIPs(m.scale)
	look := a.exportLook()
	ground, dark := look.Surface.Page, look.Dark && semantic.Dark
	radius := 2 * m.k
	ui.Key(c, "pages:"+f.Path, func() {
		scroll := ui.Use(c, func() *ui.ScrollState { return ui.NewScrollState() })
		scrollRev := ui.Use(c, func() *ui.State[uint64] { return ui.NewState[uint64](0) })
		pane.ScrollArea(c, scroll, func(c *ui.Ctx) {
			ui.Boundary(c, func(c *ui.Ctx) {
				_ = scrollRev.Get(c)
				_, scrollY := scroll.Offset()
				_, vpH := scroll.ViewportSize()
				ui.Col(c).W(ui.Pct(1)).PadAll(gap).Gap(gap).Align(ui.AlignStart, ui.AlignCenter).Body(func() {
					for i := range f.Pages {
						i := i
						ui.Key(c, i, func() {
							boxPos := ui.Use(c, func() *[2]float32 { return &[2]float32{} })
							ui.Box(c).W(ui.Pct(1)).MaxW(ui.Px(exportPageWidth * m.k)).Aspect(paper.Width / paper.Height).Shrink(0).
								Bg(ground).Radius(radius).
								Shadow(ui.Shadow{OffsetY: 1 * m.k, Blur: 6 * m.k, Color: ui.RGBA(0, 0, 0, 0.16)}).
								Access(ui.Access{Role: input.RoleImage, Label: locales.ExportPage(components.Thousands(i+1), components.Thousands(f.Pages))}).
								OnLayout(func(_, local geom.RectF) {
									boxPos[0], boxPos[1] = float32(local.Y), float32(local.H)
								}).
								Draw(func(p *ui.Canvas, r geom.RectF) {
									if vpH > 0 && boxPos[1] > 0 && (boxPos[0] > scrollY+vpH || boxPos[0]+boxPos[1] < scrollY) {
										return
									}
									if b := pages.page(i, int(float32(r.W)*p.Scale()+0.5)); b != nil {
										if img, ok := b.handleFor(c); ok {
											p.DrawImage(r, img, geom.RectF{W: 1, H: 1}, ui.RGBA(1, 1, 1, 1), radius)
										}
									}
									if dark {
										// A shadow does not show an edge dark on dark.
										p.Border(r, [4]float32{radius, radius, radius, radius}, 1, semantic.Border.Default)
									}
								})
						})
					}
				})
			})
		}, pane.ScrollAreaOpts{
			Axes:      ui.ScrollVertical,
			Scrollbar: exportScrollbar(semantic),
			ScrollOpts: ui.ScrollOpts{
				Axes: ui.ScrollVertical,
				OnOffset: func(_, _ float32) {
					scrollRev.Touch()
				},
			},
		}).H(ui.Flex(1)).MinH(ui.Px(0)).W(ui.Pct(1)).Bg(semantic.Surface.Background)
	})
}
