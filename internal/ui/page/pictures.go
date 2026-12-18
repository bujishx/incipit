package page

import (
	"bytes"
	"encoding/binary"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/caelyreth/incipit/internal/app/clipboard"
	"github.com/caelyreth/incipit/internal/app/storage"
	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/ekesti/etch/gfx/gpu"
	"github.com/ekesti/etch/sys/transfer"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

// ImageStore is the GPU or print image registry used to upload and release
// decoded figure bitmaps. *ui.Ctx satisfies it directly.
type ImageStore interface {
	UploadImage(img image.Image) (gpu.ImageHandle, error)
	UploadImageBytes(w, h int, data []byte, format gpu.TextureFormat) (gpu.ImageHandle, error)
	DeleteImage(h gpu.ImageHandle) bool
}

// DecodedImage holds premultiplied RGBA8 pixels for a decoded figure image and
// tracks its handles across any ImageStores that draw it.
type DecodedImage struct {
	W, H int
	RGBA []byte

	mu      sync.Mutex
	handles map[ImageStore]gpu.ImageHandle
}

// Size reports the decoded pixel dimensions.
func (d *DecodedImage) Size() (int, int) {
	if d == nil {
		return 0, 0
	}
	return d.W, d.H
}

func (d *DecodedImage) HandleFor(store ImageStore) (gpu.ImageHandle, bool) {
	if d == nil || store == nil || d.W <= 0 || d.H <= 0 || len(d.RGBA) < d.W*d.H*4 {
		return gpu.ImageHandle{}, false
	}
	d.mu.Lock()
	if h, ok := d.handles[store]; ok && h.Valid() {
		d.mu.Unlock()
		return h, true
	}
	d.mu.Unlock()

	h, err := store.UploadImageBytes(d.W, d.H, d.RGBA, gpu.TexFormatRGBA8Premul)
	if err != nil || !h.Valid() {
		return gpu.ImageHandle{}, false
	}
	d.mu.Lock()
	if existing, ok := d.handles[store]; ok && existing.Valid() {
		d.mu.Unlock()
		store.DeleteImage(h)
		return existing, true
	}
	if d.handles == nil {
		d.handles = map[ImageStore]gpu.ImageHandle{}
	}
	d.handles[store] = h
	d.mu.Unlock()
	return h, true
}

func (d *DecodedImage) releaseStore(store ImageStore) {
	if d == nil || store == nil {
		return
	}
	d.mu.Lock()
	h, ok := d.handles[store]
	if ok {
		delete(d.handles, store)
	}
	d.mu.Unlock()
	if ok && h.Valid() {
		store.DeleteImage(h)
	}
}

func (d *DecodedImage) release() {
	if d == nil {
		return
	}
	d.mu.Lock()
	handles := d.handles
	d.handles = nil
	d.mu.Unlock()
	for store, h := range handles {
		if store != nil && h.Valid() {
			store.DeleteImage(h)
		}
	}
}

func decodePicture(data []byte, maxSide int) (*DecodedImage, error) {
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if o := imageOrientation(format, data); o > 1 {
		img = applyOrientation(img, o)
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return &DecodedImage{}, nil
	}
	rgba := toPremulRGBA(img)
	if maxSide > 0 && (w > maxSide || h > maxSide) {
		nw, nh := w, h
		if w >= h {
			nw = maxSide
			nh = max(1, (h*maxSide+w/2)/w)
		} else {
			nh = maxSide
			nw = max(1, (w*maxSide+h/2)/h)
		}
		rgba = downscalePremulRGBA(rgba, w, h, nw, nh)
		w, h = nw, nh
	}
	return &DecodedImage{W: w, H: h, RGBA: rgba}, nil
}

func toPremulRGBA(img image.Image) []byte {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	pix := make([]byte, w*h*4)
	switch src := img.(type) {
	case *image.RGBA:
		for y := range h {
			so := src.PixOffset(b.Min.X, b.Min.Y+y)
			copy(pix[y*w*4:(y+1)*w*4], src.Pix[so:so+w*4])
		}
		return pix
	case *image.NRGBA:
		for y := range h {
			so := src.PixOffset(b.Min.X, b.Min.Y+y)
			row := pix[y*w*4 : (y+1)*w*4]
			srow := src.Pix[so : so+w*4]
			for x := range w {
				a := uint32(srow[x*4+3])
				row[x*4+0] = uint8((uint32(srow[x*4+0])*a + 127) / 255)
				row[x*4+1] = uint8((uint32(srow[x*4+1])*a + 127) / 255)
				row[x*4+2] = uint8((uint32(srow[x*4+2])*a + 127) / 255)
				row[x*4+3] = uint8(a)
			}
		}
		return pix
	}
	for y := range h {
		row := pix[y*w*4 : (y+1)*w*4]
		for x := range w {
			r, g, bl, a := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			row[x*4+0] = uint8(r >> 8)
			row[x*4+1] = uint8(g >> 8)
			row[x*4+2] = uint8(bl >> 8)
			row[x*4+3] = uint8(a >> 8)
		}
	}
	return pix
}

func downscalePremulRGBA(src []byte, sw, sh, dw, dh int) []byte {
	dst := make([]byte, dw*dh*4)
	for dy := range dh {
		sy0 := dy * sh / dh
		sy1 := min(sh, max(sy0+1, (dy+1)*sh/dh))
		for dx := range dw {
			sx0 := dx * sw / dw
			sx1 := min(sw, max(sx0+1, (dx+1)*sw/dw))
			var sr, sg, sb, sa, cnt uint32
			for y := sy0; y < sy1; y++ {
				row := y * sw * 4
				for x := sx0; x < sx1; x++ {
					i := row + x*4
					sr += uint32(src[i])
					sg += uint32(src[i+1])
					sb += uint32(src[i+2])
					sa += uint32(src[i+3])
					cnt++
				}
			}
			o := (dy*dw + dx) * 4
			dst[o] = uint8(sr / cnt)
			dst[o+1] = uint8(sg / cnt)
			dst[o+2] = uint8(sb / cnt)
			dst[o+3] = uint8(sa / cnt)
		}
	}
	return dst
}

func imageOrientation(format string, data []byte) int {
	switch format {
	case "tiff":
		return tiffOrient(data)
	case "jpeg":
		i := 2
		for i+4 <= len(data) {
			if data[i] != 0xFF {
				break
			}
			m := data[i+1]
			if m == 0xDA || m == 0xD9 {
				break
			}
			segLen := int(binary.BigEndian.Uint16(data[i+2 : i+4]))
			if segLen < 2 || i+2+segLen > len(data) {
				break
			}
			seg := data[i+4 : i+2+segLen]
			if m == 0xE1 && len(seg) >= 6 && string(seg[:6]) == "Exif\x00\x00" {
				return tiffOrient(seg[6:])
			}
			i += 2 + segLen
		}
	}
	return 0
}

func tiffOrient(t []byte) int {
	if len(t) < 8 {
		return 0
	}
	var order binary.ByteOrder
	switch string(t[:4]) {
	case "II*\x00":
		order = binary.LittleEndian
	case "MM\x00*":
		order = binary.BigEndian
	default:
		return 0
	}
	off := int(order.Uint32(t[4:8]))
	if off < 8 || off+2 > len(t) {
		return 0
	}
	n := int(order.Uint16(t[off : off+2]))
	off += 2
	for range n {
		if off+12 > len(t) {
			break
		}
		if order.Uint16(t[off:off+2]) == 0x0112 {
			return int(order.Uint16(t[off+8 : off+10]))
		}
		off += 12
	}
	return 0
}

func applyOrientation(img image.Image, o int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return img
	}
	dw, dh := w, h
	if o >= 5 && o <= 8 {
		dw, dh = h, w
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	for y := range h {
		for x := range w {
			var dx, dy int
			switch o {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			default:
				dx, dy = x, y
			}
			dst.Set(dx, dy, img.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

// Pictures reads and decodes the pictures figures show, off the UI thread,
// and keeps each while it shows: a figure asks for its picture as it is
// drawn, shows its place until the picture is ready, and is drawn again
// once it is. A picture no figure has drawn for a while lets its pixels
// go, to be decoded again should it show again.
type Pictures struct {
	// Read gives a picture's bytes by its media id.
	Read func(media string) ([]byte, error)
	// Wake asks for a frame once a picture is decoded.
	Wake func()
	// MaxSide, when set, decodes each picture no longer on either side
	// than it, so small pictures hold the memory of what they show, not
	// of the photos they show.
	MaxSide int
	// Sync reads each picture as it is asked for, so a page drawn once,
	// as one printed, shows them all.
	Sync bool

	mu      sync.Mutex
	entries map[string]*pictureEntry
	gen     uint64
	swept   time.Time
	// asked is when a picture was last asked for: the last frame with
	// pictures, before which the window may have drawn nothing.
	asked time.Time
}

// PictureState is how far a picture is from showing.
type PictureState uint8

const (
	PictureLoading PictureState = iota
	PictureReady
	// PictureMissing is a picture that cannot show: its file gone, or not
	// one that decodes.
	PictureMissing
)

type pictureEntry struct {
	bitmap *DecodedImage
	state  PictureState
	gif    bool
	drawn  time.Time
}

// pictureLinger is how long a picture no figure draws keeps its pixels,
// counted in the time the page went on drawing others.
const pictureLinger = time.Minute

// Picture is the picture media names, as far as it has come; asking for
// one not yet read starts reading it. Without a reader, as on a showcase
// stage, every picture stays on its way.
func (p *Pictures) Picture(media string, now time.Time) (*DecodedImage, PictureState) {
	bitmap, state, _ := p.preview(media, now)
	return bitmap, state
}

func (p *Pictures) preview(media string, now time.Time) (*DecodedImage, PictureState, bool) {
	if p == nil || p.Read == nil {
		return nil, PictureLoading, false
	}
	if media == "" {
		return nil, PictureMissing, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.entries == nil {
		p.entries = map[string]*pictureEntry{}
	}
	p.sweep(now)
	p.asked = now
	entry, ok := p.entries[media]
	if !ok {
		entry = &pictureEntry{state: PictureLoading}
		p.entries[media] = entry
		if p.Sync {
			p.mu.Unlock()
			p.decode(media, entry)
			p.mu.Lock()
		} else {
			go p.decode(media, entry)
		}
	}
	entry.drawn = now
	return entry.bitmap, entry.state, entry.gif
}

// State is how far the picture media names has come, without asking for
// it: one not asked for, or let go, is on its way.
func (p *Pictures) State(media string) PictureState {
	if p == nil || p.Read == nil {
		return PictureLoading
	}
	if media == "" {
		return PictureMissing
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if entry, ok := p.entries[media]; ok {
		return entry.state
	}
	return PictureLoading
}

// Gen reports how many times decoded pictures have become ready.
func (p *Pictures) Gen() uint64 {
	if p == nil {
		return 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.gen
}

// SetWakeIfNil installs fn as the decode-completion wake callback if none is set yet.
func (p *Pictures) SetWakeIfNil(fn func()) {
	if p == nil || fn == nil {
		return
	}
	p.mu.Lock()
	if p.Wake == nil {
		p.Wake = fn
	}
	p.mu.Unlock()
}

// Size reports the decoded upright pixel size of media when ready (or decodes
// synchronously when p.Sync is set).
func (p *Pictures) Size(media string) (w, h int, ok bool) {
	if p == nil || p.Read == nil || media == "" {
		return 0, 0, false
	}
	if p.Sync {
		bmp, state := p.Picture(media, time.Time{})
		if state == PictureReady && bmp != nil {
			bw, bh := bmp.Size()
			return bw, bh, bw > 0 && bh > 0
		}
		return 0, 0, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if entry, found := p.entries[media]; found && entry.state == PictureReady && entry.bitmap != nil {
		bw, bh := entry.bitmap.Size()
		return bw, bh, bw > 0 && bh > 0
	}
	return 0, 0, false
}

func (p *Pictures) decode(media string, entry *pictureEntry) {
	data, err := p.Read(media)
	var bitmap *DecodedImage
	if err == nil {
		bitmap, err = decodePicture(data, p.MaxSide)
	}
	p.mu.Lock()
	entry.bitmap, entry.state = bitmap, PictureReady
	if err != nil {
		entry.bitmap, entry.state = nil, PictureMissing
	} else {
		entry.gif = http.DetectContentType(data) == "image/gif"
		p.gen++
	}
	wake := p.Wake
	p.mu.Unlock()
	if wake != nil {
		wake()
	}
}

// ReleaseStore deletes and drops every GPU handle uploaded to store across
// all cached pictures, unpinning destroyed views/stores.
func (p *Pictures) ReleaseStore(store ImageStore) {
	if p == nil || store == nil {
		return
	}
	p.mu.Lock()
	bitmaps := make([]*DecodedImage, 0, len(p.entries))
	for _, entry := range p.entries {
		if entry != nil && entry.bitmap != nil {
			bitmaps = append(bitmaps, entry.bitmap)
		}
	}
	p.mu.Unlock()
	for _, bmp := range bitmaps {
		bmp.releaseStore(store)
	}
}

// sweep lets go of the pictures not drawn for a while before the last one
// asked for, at most once a second; the caller holds the lock.
func (p *Pictures) sweep(now time.Time) {
	if now.Sub(p.swept) < time.Second {
		return
	}
	p.swept = now
	for media, entry := range p.entries {
		if entry.state != PictureLoading && p.asked.Sub(entry.drawn) > pictureLinger {
			if entry.bitmap != nil {
				entry.bitmap.release()
			}
			delete(p.entries, media)
		}
	}
}

// Incoming is a picture the page is given, as a paste or a drop brings it:
// its bytes, or the file holding them, and the name it came with.
type Incoming struct {
	Data []byte
	Path string
	Name string
}

// Keep keeps the pictures a page is given, as the host does, off the UI
// thread, then gives then them kept, on the UI thread and in order: one it
// could not keep, which it says, has no media.
type Keep func(pictures []Incoming, then func(kept []profile.Picture))

// PlacePictures keeps pictures and places them as figures at at (nil:
// where the selection is then), as a drop, a paste or the host's picker
// gives them.
func (ed *Editor) PlacePictures(pictures []Incoming, at *doc.Caret) {
	ed.Keep(pictures, func(kept []profile.Picture) {
		kept = slices.DeleteFunc(kept, func(p profile.Picture) bool { return p.Media == "" })
		if len(kept) > 0 {
			ed.Do(profile.PlaceFigures{Pictures: kept, At: at}, ed.now())
		}
	})
}

// pasteKept keeps the local pictures a pasted clip's Markdown names, then
// pastes it with each one kept a figure.
func (ed *Editor) pasteKept(clip clipboard.Clip) {
	incoming := make([]Incoming, len(clip.Pictures))
	for i, pic := range clip.Pictures {
		incoming[i] = Incoming{Path: pic.Path, Name: filepath.Base(pic.Path)}
	}
	ed.Keep(incoming, func(kept []profile.Picture) {
		ed.Do(clip.Kept(kept), ed.now())
	})
}

// pictureFormats are the transfers that bring pictures.
var pictureFormats = []transfer.Format{transfer.FileList, transfer.URIList, transfer.PNG}

// picturesOf reads the pictures data holds: its picture files, else its
// picture, unless it holds text too, which reads as the text it copied (a
// document's text often comes with a picture of itself).
func picturesOf(data transfer.Data, formats []transfer.Format, files ...string) []Incoming {
	has := func(f transfer.Format) bool {
		for _, o := range formats {
			if o == f {
				return true
			}
		}
		return false
	}
	var out []Incoming
	if len(files) == 0 && (has(transfer.FileList) || has(transfer.URIList)) {
		files, _ = data.Files()
	}
	if len(files) > 0 {
		for _, path := range files {
			if storage.AcceptsMediaFile(path) {
				out = append(out, Incoming{Path: path, Name: filepath.Base(path)})
			}
		}
		return out
	}
	if has(transfer.PNG) && !has(transfer.Text) {
		if b, err := data.Read(transfer.PNG); err == nil && len(b) > 0 {
			out = append(out, Incoming{Data: b})
		}
	}
	return out
}
