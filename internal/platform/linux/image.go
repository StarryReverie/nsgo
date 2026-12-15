//go:build linux && !android

package linux

import (
	"context"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/imagedecode"
	"github.com/nsgo-dev/nsgo/internal/platform/imageload"
)

// progressInterval spaces an image's progress reports.
const progressInterval = 100 * time.Millisecond

// picture is a decoded image: premultiplied BGRA rows, top to bottom, of
// the frame it shows, or RGBA ones when rgba is set.
type picture struct {
	width, height int
	pix           []byte
	// rgba marks pix as an ImageSource's own Pixels, read in place: the core
	// hands each commit's pixels over unchanged, so converting them to BGRA
	// up front would only add a copy per mount before the surface's.
	rgba bool
	// An animated GIF or WebP's frames, which take turns in pix, and how
	// many times it plays, 0 for ever; nil for a still image.
	frames []imagedecode.Frame
	plays  int
	// A vector picture is an SVG drawn oversampled; size is its intrinsic
	// size in points.
	vector bool
	size   driver.Size
	// srcW and srcH are the source's pixels when it was decoded smaller
	// than it is, to fit its view; zero when width and height are all of
	// them.
	srcW, srcH int
	// data is what views showing the same decode share: its pixels outside
	// Go's heap, when glycin or fitPicture made them, and its textures.
	data *pictureData
}

// sourceSize returns the pixels of the source p was decoded from.
func (p *picture) sourceSize() (int, int) {
	if p.srcW > 0 && p.srcH > 0 {
		return p.srcW, p.srcH
	}
	return p.width, p.height
}

// reduced reports whether p was decoded smaller than its source.
func (p *picture) reduced() bool {
	w, h := p.sourceSize()
	return p.width < w || p.height < h
}

// imageSlot is an image view's source or placeholder and what the window
// keeps for it.
type imageSlot struct {
	used            uint64 // the last canvas draw that used this slot
	bytes           int64  // encoded image bytes
	src             driver.ImageSource
	load            *imageLoad
	pic             *picture
	surface         uintptr // pic as a Cairo surface, tinted with tint
	tint            driver.Color
	canvasTint      uintptr
	canvasTintColor driver.Color
	// holds marks the slot as one of pic.data's holders (setPicture).
	holds bool
	// redecode is a load of the source at a larger size, for a view that
	// grew past the one it was decoded for, which replaces pic when done.
	redecode *imageLoad
	// asked is the longest side, in pixels, s last decoded its source at
	// or asked a decode for, so a decoder that gives fewer is not asked
	// again for as many.
	asked     int
	validated bool // reported the first frame before layout; the display decode sends no more events
	// An animation's frame showing, since when, and how many times it
	// played through.
	frame   int
	frameAt time.Time
	played  int
	// A source that loaded fades in over fade from fadeAt, over the
	// placeholder.
	fadeAt time.Time
	fade   time.Duration
}

type imageLoad struct{ cancel context.CancelFunc }

// alpha returns the opacity s's fade-in shows it at by now: 1 once over.
func (s *imageSlot) alpha(now time.Time) float64 {
	if s.fade <= 0 {
		return 1
	}
	return min(float64(now.Sub(s.fadeAt))/float64(s.fade), 1)
}

func (s *imageSlot) empty() bool { return s.src.Empty() }

// stopLoads cancels s's loads.
func (s *imageSlot) stopLoads() {
	s.validated = false
	if s.load != nil {
		s.load.cancel()
		s.load = nil
	}
	if s.redecode != nil {
		s.redecode.cancel()
		s.redecode = nil
	}
}

// dropDrawn frees the Cairo surfaces s made of its picture to draw it.
func (s *imageSlot) dropDrawn() {
	if s.surface != 0 {
		cairoSurfaceDestroy(s.surface)
		s.surface = 0
	}
	if s.canvasTint != 0 {
		cairoSurfaceDestroy(s.canvasTint)
		s.canvasTint = 0
	}
}

// setPicture makes pic what s shows and holds its data, letting go of
// what it showed, which is freed once nothing else holds it. Hold the new
// data before releasing the old so releasing cannot evict pic (still unheld)
// or free shared data when both pictures point at it.
func (s *imageSlot) setPicture(pic *picture) {
	s.dropDrawn()
	old, oldHolds := s.pic, s.holds
	s.pic, s.holds = pic, pic != nil
	if pic != nil {
		if pic.data == nil {
			pic.data = newPictureData(nil)
		}
		pic.data.hold()
	}
	if oldHolds && old != nil && old.data != nil {
		old.data.release()
	}
}

// showPixels makes src's pixels the slot's picture, in place of the one it shows: no load, no blank, no fade. The surface is made again when it is drawn.
func (s *imageSlot) showPixels(src driver.ImageSource) {
	s.stopLoads()
	var pic *picture
	if p := src.Pixels; driver.Packed(p) {
		w, h := p.Rect.Dx(), p.Rect.Dy()
		pic = &picture{width: w, height: h, pix: p.Pix[:4*w*h], rgba: true,
			size: driver.Size{Width: driver.Points(w), Height: driver.Points(h)}}
	} else {
		img := imagedecode.FromPixels(p, imagedecode.BGRA)
		pic = &picture{width: img.Width, height: img.Height, pix: img.Frames[0].Pix, size: img.Size}
	}
	s.setPicture(pic)
	s.src = src
	s.frame, s.played, s.frameAt = 0, 0, time.Time{}
	s.fade = 0
}

// reset stops the slot's load and frees its picture, for src.
func (s *imageSlot) reset(src driver.ImageSource) {
	s.stopLoads()
	s.setPicture(nil)
	s.asked = 0
	s.src = src
	s.frame, s.played, s.frameAt = 0, 0, time.Time{}
	s.fade = 0
}

func sameSource(a, b driver.ImageSource) bool {
	return a.URI == b.URI && a.Size == b.Size && len(a.Data) == len(b.Data) &&
		(len(a.Data) == 0 || &a.Data[0] == &b.Data[0]) && a.Compressed.Same(b.Compressed) &&
		a.Pixels == b.Pixels && a.Offscreen.Same(b.Offscreen) && a.Version == b.Version
}

func decodeCompressedPicture(c *driver.CompressedImage) (*picture, error) {
	img, err := imagedecode.FromCompressed(c, imagedecode.BGRA)
	if err != nil {
		return nil, err
	}
	return &picture{width: img.Width, height: img.Height, pix: img.Frames[0].Pix, size: img.Size}, nil
}

// setImage applies an image view's configuration and reports whether a
// source changed, to load once the batch is applied.
func (w *window) setImage(v *view, c *driver.ImageConfig) bool {
	stillChanged := v.image.Still != c.Still
	v.image = *c
	changed := false
	switch {
	case sameSource(v.source.src, c.Source) && (!stillChanged || c.Source.Pixels != nil || c.Source.Offscreen != nil || c.Source.Compressed != nil):
	case c.Source.Pixels != nil:
		v.source.showPixels(c.Source)
	case c.Source.Offscreen != nil:
		if showOff, ok := linuxOffscreenShow.Get(); ok {
			showOff(w, v, &v.source, c.Source)
		}
	default:
		v.source.reset(c.Source)
		changed = true
	}
	if !sameSource(v.placeholder.src, c.Placeholder) || (stillChanged && !v.placeholder.empty() && c.Placeholder.Compressed == nil) {
		v.placeholder.reset(c.Placeholder)
		changed = true
	}
	return changed
}

// An image can mount a batch before its frame. Loading it then decodes
// every frame at source resolution. Load callbacks may supply the layout
// itself, so keep observable loads eager.
func (v *view) waitForImageLayout() bool {
	const callbacks driver.EventMask = 1<<driver.EventLoadStart | 1<<driver.EventProgress |
		1<<driver.EventLoad | 1<<driver.EventError | 1<<driver.EventLoadEnd
	return (v.frame.Size.Width <= 0 || v.frame.Size.Height <= 0) && v.events&callbacks == 0 &&
		v.image.Sampling != driver.ImageSamplingNearest && (!v.source.empty() || !v.placeholder.empty())
}

// load fetches and decodes s's source on a goroutine of its own and hands
// the picture to the window thread. Only the source, not the placeholder,
// reports its loading. A bitmap decodes no larger than v shows it, as
// laid out now. A decode pictureCache keeps shows at once, without a fade.
func (w *window) load(v *view, s *imageSlot, report bool) {
	if s.load != nil || s.pic != nil || s.empty() {
		return
	}
	src := s.src
	r := w.decodeRequest(v, s)
	// An OnLoad handler can supply the layout. Validate a real first frame
	// and report its source size, but never display the one-pixel probe.
	// Only probe resident bytes: a second fetch may return different data.
	probe := src.Compressed == nil && len(src.Data) > 0 && v.image.Sampling != driver.ImageSamplingNearest &&
		(r.view.Width <= 0 || r.view.Height <= 0)
	if s.validated {
		if probe {
			return
		}
		s.validated, report = false, false
	}
	if probe {
		r.still, r.limit = true, 1
	}
	key, cacheable := pictureCacheKey(src, r)
	if cacheable && !probe {
		if pic := pictures.get(key); pic != nil {
			if report {
				w.report(v, driver.Event{Kind: driver.EventLoadStart, ID: v.id})
			}
			w.showLoaded(v, s, pic, report, false)
			return
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	ld := &imageLoad{cancel: cancel}
	s.load = ld
	if report {
		w.report(v, driver.Event{Kind: driver.EventLoadStart, ID: v.id})
	}
	var progress imageload.Progress
	if report && v.events.Has(driver.EventProgress) {
		var last time.Time
		progress = func(loaded, total int64) {
			if now := time.Now(); now.Sub(last) >= progressInterval || loaded == total {
				last = now
				w.post(func() {
					if s.load == ld {
						w.report(v, driver.Event{Kind: driver.EventProgress, ID: v.id, Loaded: loaded, Total: total})
					}
				})
			}
		}
	}
	go func() {
		var pic *picture
		var err error
		var lf imageload.LocalFile
		var isLocal bool
		if src.Compressed != nil {
			pic, err = decodeCompressedPicture(src.Compressed)
		} else if lf, isLocal, err = imageload.ResolveLocalFile(ctx, src); err != nil {
		} else if isLocal {
			pic, err = decodeImageFile(ctx, lf, r, progress)
		} else {
			var data []byte
			data, err = imageload.Load(ctx, src, progress)
			if err == nil {
				pic, err = decodeImage(ctx, data, r)
			}
		}
		if ctx.Err() != nil {
			pic.free()
			return
		}
		if !w.post(func() {
			if s.load != ld {
				pic.free()
				return
			}
			s.load = nil
			cancel()
			if err != nil {
				if report {
					w.report(v, driver.Event{Kind: driver.EventError, ID: v.id, Text: err.Error()})
					w.report(v, driver.Event{Kind: driver.EventLoadEnd, ID: v.id})
				}
				return
			}
			if probe && !pic.vector {
				s.validated = true
				if report {
					w.reportLoaded(v, pic)
				}
				pic.free()
				w.load(v, s, report)
				return
			}
			if cacheable {
				if isLocal {
					pic = pictures.putFile(key, pic, lf)
				} else {
					pic = pictures.put(key, pic)
				}
			}
			w.showLoaded(v, s, pic, report, true)
		}) {
			cancel()
			pic.free()
		}
	}()
}

func (w *window) reportLoaded(v *view, pic *picture) {
	// The source's size: an SVG's in whole points, a bitmap's
	// pixels, however many it decoded.
	pw, ph := pic.sourceSize()
	size := driver.Size{Width: driver.Points(pw), Height: driver.Points(ph)}
	if pic.vector {
		size = driver.Size{Width: driver.Points(math.Round(float64(pic.size.Width))),
			Height: driver.Points(math.Round(float64(pic.size.Height)))}
	}
	w.report(v, driver.Event{Kind: driver.EventLoad, ID: v.id, Size: size})
	w.report(v, driver.Event{Kind: driver.EventLoadEnd, ID: v.id})
}

// showLoaded makes pic, s's source loaded, what s shows, reports it when
// report is set and fades it in when fade is and v asks.
func (w *window) showLoaded(v *view, s *imageSlot, pic *picture, report, fade bool) {
	s.setPicture(pic)
	s.asked = max(pic.width, pic.height)
	if report {
		w.reportLoaded(v, pic)
	}
	if s == &v.source {
		if d := v.image.FadeDuration; fade && d > 0 {
			s.fadeAt, s.fade = time.Now(), d
			w.fading = append(w.fading, v)
			w.startClock()
		}
	}
	w.playImage(v)
	w.changed(v)
}

// decodeRequest returns how to decode s's source for v as v is laid out:
// no larger than it shows, unless it samples nearest, which shows every
// pixel.
func (w *window) decodeRequest(v *view, s *imageSlot) decodeRequest {
	r := decodeRequest{mode: v.image.ResizeMode, ratio: float64(w.displayScale()),
		natural: s.src.Size, density: density(s.src.URI), limit: v.image.MaxPixels, still: v.image.Still}
	if v.image.Sampling != driver.ImageSamplingNearest {
		r.view = v.frame.Size
	}
	return r
}

// refitPicture decodes s's source again when v shows its picture at over
// a quarter more or fewer pixels than it was decoded at, as Apple's
// backend does, so decodeImage shrinks it to the view's pixels again: the
// picture it has stays, scaled on the GPU, until the new one replaces it,
// without events or a fade. A picture decoded whole never decodes again
// larger, nor does one already asked for at about that size.
func (w *window) refitPicture(v *view, s *imageSlot) {
	p := s.pic
	if p == nil || p.vector || p.rgba || s.redecode != nil || s.load != nil ||
		s.src.Compressed != nil || s.src.Pixels != nil || s.src.Offscreen != nil {
		return
	}
	sw, sh := p.sourceSize()
	r := w.decodeRequest(v, s)
	tw, th := r.decodeSize(sw, sh)
	need, have := max(tw, th), max(p.width, p.height)
	near := func(a, b int) bool { return a*4 >= b*3 && a*4 <= b*5 }
	if near(need, have) || (need > have && !p.reduced()) || (s.asked > 0 && near(need, s.asked)) {
		return
	}
	s.asked = need
	src := s.src
	key, cacheable := pictureCacheKey(src, r)
	if cacheable {
		if pic := pictures.get(key); pic != nil {
			s.refit(pic)
			w.changed(v)
			return
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	ld := &imageLoad{cancel: cancel}
	s.redecode = ld
	go func() {
		var pic *picture
		var err error
		var lf imageload.LocalFile
		var isLocal bool
		if lf, isLocal, err = imageload.ResolveLocalFile(ctx, src); err != nil {
		} else if isLocal {
			pic, err = decodeImageFile(ctx, lf, r, nil)
		} else {
			var data []byte
			data, err = imageload.Load(ctx, src, nil)
			if err == nil {
				pic, err = decodeImage(ctx, data, r)
			}
		}
		if ctx.Err() != nil {
			pic.free()
			return
		}
		if !w.post(func() {
			if s.redecode != ld {
				pic.free()
				return
			}
			s.redecode = nil
			cancel()
			if err != nil || s.pic == nil {
				pic.free()
				return
			}
			if cacheable {
				if isLocal {
					pic = pictures.putFile(key, pic, lf)
				} else {
					pic = pictures.put(key, pic)
				}
			}
			s.refit(pic)
			w.changed(v)
		}) {
			cancel()
			pic.free()
		}
	}()
}

// refit makes pic, s's source decoded again for another size, what s
// shows, on the frame it showed.
func (s *imageSlot) refit(pic *picture) {
	frame := s.frame
	s.setPicture(pic)
	s.frame = 0
	if pic.frames != nil && frame < len(pic.frames) {
		s.show(frame)
	}
}

// report dispatches ev when v still exists and its events hold ev's kind.
func (w *window) report(v *view, ev driver.Event) {
	if !v.deleted && v.events.Has(ev.Kind) {
		w.engine.Dispatch(ev)
	}
}

// decode decodes an image whole into premultiplied BGRA, as Cairo's
// ARGB32 has it on little-endian machines, as decodeImage does.
func decode(ctx context.Context, data []byte) (*picture, error) {
	return decodeImage(ctx, data, decodeRequest{})
}

// decodeImage decodes an image into premultiplied BGRA: with glycin,
// outside Go's heap, where glycin reads its format, else, or where glycin
// fails, with imagedecode; a bitmap larger than r asks is then shrunk
// to it (fitPicture). An SVG is
// drawn at 4 pixels a point, at most 2048 a side, as NSH's Linux backend
// draws it, so it stays sharp when scaled up. It decodes in one of
// imagedecode's slots and returns ctx's error if ctx ends first.
func decodeImage(ctx context.Context, data []byte, r decodeRequest) (*picture, error) {
	done, err := imagedecode.Wait(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	return decodeImageData(data, r)
}

func decodeImageData(data []byte, r decodeRequest) (*picture, error) {
	format := imagedecode.Sniff(data)
	if glycinReads(format) {
		pic, err := glycinDecode(data, r)
		if err == nil {
			if pic.frames != nil {
				pic.plays = imagedecode.Plays(data)
			}
			fitPicture(pic, r)
			return pic, nil
		}
		if format == imagedecode.Unknown {
			return nil, err
		}
	}
	return decodeImageGo(data, r)
}

func decodeImageGo(data []byte, r decodeRequest) (*picture, error) {
	img, err := imagedecode.Decode(data, imagedecode.Options{Layout: imagedecode.BGRA, Still: r.still})
	if err != nil {
		return nil, err
	}
	pic := &picture{width: img.Width, height: img.Height, pix: img.Frames[0].Pix,
		vector: img.Format == imagedecode.SVG, size: img.Size}
	if len(img.Frames) > 1 {
		pic.frames, pic.plays = img.Frames, img.Plays
	}
	fitPicture(pic, r)
	return pic, nil
}

// decodeImageFile decodes a verified regular local image file directly with
// glycin via GFile when glycin reads its format, keeping both encoded file
// bytes and decoded pixels off Go's heap. SVG, KTX2, unsupported formats, or
// environments without glycin fall back cleanly to reading the file without
// retaining it in imageload's LRU cache.
func decodeImageFile(ctx context.Context, lf imageload.LocalFile, r decodeRequest, progress imageload.Progress) (*picture, error) {
	if lf.Size == 0 {
		return nil, imagedecode.ErrFormat
	}
	done, err := imagedecode.Wait(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	var hdr [4096]byte
	head, err := lf.PeekHeader(hdr[:])
	if err != nil {
		return nil, err
	}
	if len(head) == 0 {
		return nil, imagedecode.ErrFormat
	}
	format := imagedecode.Sniff(head)
	if glycinReads(format) {
		pic, err := glycinDecodeFile(lf.Path, r)
		if err == nil {
			if pic.frames != nil {
				pic.plays = imagedecode.PlaysFile(lf.Path)
			}
			fitPicture(pic, r)
			if progress != nil && lf.Size > 0 {
				progress(lf.Size, lf.Size)
			}
			return pic, nil
		}
		if format == imagedecode.Unknown && !imageload.MaybeSVGHeader(head) {
			return nil, err
		}
	}
	data, err := lf.Read(ctx, progress)
	if err != nil {
		return nil, err
	}
	return decodeImageGo(data, r)
}

// free gives back p's native pixels now, for a picture nothing shows.
func (p *picture) free() {
	if p != nil && p.data != nil && p.data.refs == 0 && p.data.entry == nil {
		p.data.native.free()
	}
}

// playImage plays v's animated pictures on the frame clock, unless v is
// tinted: a tinted animation shows its first frame, as NSH's does.
func (w *window) playImage(v *view) {
	if v.deleted || w.styleOf(v).TintColor&0xff != 0 {
		return
	}
	for _, s := range []*imageSlot{&v.source, &v.placeholder} {
		if s.pic != nil && s.pic.frames != nil && !s.finished() {
			if s.frameAt.IsZero() {
				s.frameAt = time.Now()
			}
			if !slices.Contains(w.playing, v) {
				w.playing = append(w.playing, v)
			}
			w.startClock()
		}
	}
}

// finished reports whether s's animation played as many times as it
// plays.
func (s *imageSlot) finished() bool {
	return s.pic.plays > 0 && s.played >= s.pic.plays
}

// stepImages shows the frames of the playing animations due by now, and
// reports whether any still plays.
func (w *window) stepImages(now time.Time) bool {
	live := w.playing[:0]
	for _, v := range w.playing {
		if v.deleted {
			continue
		}
		tinted := w.styleOf(v).TintColor&0xff != 0
		playing := false
		for _, s := range []*imageSlot{&v.source, &v.placeholder} {
			if s.pic == nil || s.pic.frames == nil || s.finished() {
				continue
			}
			if tinted {
				if s.frame != 0 {
					s.show(0)
					w.changed(v)
				}
				s.frameAt = time.Time{}
				continue
			}
			if s.step(now) {
				w.changed(v)
			}
			playing = playing || !s.finished()
		}
		if playing {
			live = append(live, v)
		}
	}
	clear(w.playing[len(live):])
	w.playing = live
	// Fading sources draw again each frame until they are opaque.
	fading := w.fading[:0]
	for _, v := range w.fading {
		if v.deleted || v.source.fade <= 0 {
			continue
		}
		w.changed(v)
		if v.source.alpha(now) >= 1 {
			v.source.fade = 0
			continue
		}
		fading = append(fading, v)
	}
	clear(w.fading[len(fading):])
	w.fading = fading
	return len(live) > 0 || len(fading) > 0
}

// step moves s's animation to the frame due at now, and reports whether
// it shows another one.
func (s *imageSlot) step(now time.Time) bool {
	frames := s.pic.frames
	at := s.frame
	// A frame shows for its delay from when the last one was due, so the
	// animation keeps its pace; one far behind starts again from now.
	for range len(frames) + 1 {
		due := s.frameAt.Add(frames[at].Delay)
		if now.Before(due) {
			break
		}
		if at == len(frames)-1 {
			s.played++
			if s.finished() {
				break // it stays on its last frame
			}
			at = 0
		} else {
			at++
		}
		s.frameAt = due
	}
	if now.Sub(s.frameAt) > time.Second {
		s.frameAt = now
	}
	if at == s.frame {
		return false
	}
	s.show(at)
	return true
}

// show makes frame i the one s shows.
func (s *imageSlot) show(i int) {
	s.frame = i
	s.pic.pix = s.pic.frames[i].Pix
	if s.surface != 0 {
		cairoSurfaceDestroy(s.surface)
		s.surface = 0
	}
}

// surfaceOf returns s's picture as a Cairo image surface with tint
// applied, made once per frame and tint; 0 until the picture arrives.
func (s *imageSlot) surfaceOf(tint driver.Color) uintptr {
	if s.pic == nil {
		return 0
	}
	if s.surface != 0 {
		if s.tint == tint {
			return s.surface
		}
		cairoSurfaceDestroy(s.surface)
		s.surface = 0
	}
	s.surface = s.pic.makeSurface(tint, false)
	s.tint = tint
	return s.surface
}

func (p *picture) makeSurface(tint driver.Color, multiply bool) uintptr {
	surf := cairoImageSurfaceCreate(0, int32(p.width), int32(p.height))
	if surf == 0 {
		return 0
	}
	data := cairoImageSurfaceGetData(surf)
	if data == 0 {
		cairoSurfaceDestroy(surf)
		return 0
	}
	stride := int(cairoImageSurfaceGetStride(surf))
	rows := unsafe.Slice((*byte)(cPointer(data)), stride*p.height)
	width := p.width * 4
	for y := range p.height {
		src := p.pix[y*width : (y+1)*width]
		dst := rows[y*stride : y*stride+width]
		switch {
		case multiply:
			p.copyBGRA(dst, src)
			driver.TintImagePixels(dst, dst, tint, true, true)
		case tint&0xff != 0:
			tintInto(dst, src, tint)
		default:
			p.copyBGRA(dst, src)
		}
	}
	cairoSurfaceMarkDirty(surf)
	return surf
}

// tintInto copies premultiplied pixels from src to dst with their colors
// replaced by tint's, keeping their alpha.
// copyBGRA copies src, a row of p, into dst in Cairo's BGRA order.
func (p *picture) copyBGRA(dst, src []byte) {
	if !p.rgba {
		copy(dst, src)
		return
	}
	for i := 0; i+3 < len(src); i += 4 {
		dst[i], dst[i+1], dst[i+2], dst[i+3] = src[i+2], src[i+1], src[i], src[i+3]
	}
}

// rgbaPix returns p's pixels in RGBA order, as GL wants them: pix itself
// when it already is.
func (p *picture) rgbaPix() []byte {
	if p.rgba {
		return p.pix
	}
	rgba := make([]byte, len(p.pix))
	for i := 0; i+3 < len(p.pix); i += 4 {
		rgba[i], rgba[i+1], rgba[i+2], rgba[i+3] = p.pix[i+2], p.pix[i+1], p.pix[i], p.pix[i+3]
	}
	return rgba
}

// tintInto fills dst with tint, keeping only src's alpha, so src's channel
// order does not matter.
func tintInto(dst, src []byte, tint driver.Color) {
	r, g, b := uint32(tint>>24&0xff), uint32(tint>>16&0xff), uint32(tint>>8&0xff)
	for i := 0; i+3 < len(src); i += 4 {
		a := uint32(src[i+3])
		dst[i], dst[i+1], dst[i+2], dst[i+3] = byte(b*a/255), byte(g*a/255), byte(r*a/255), byte(a)
	}
}

// snapshotImage draws image view v in a box of width by height: its
// placeholder until the source arrives or while the source fades in over
// it, then the source, each fitted by the view's resize mode and position
// and blurred by its blur radius, as NSH's Linux backend draws them.
func (w *window) snapshotImage(v *view, tint driver.Color, snap uintptr, width, height float64) {
	box := rect{w: width, h: height}
	now := time.Now()
	alpha := 1.0
	if v.source.pic != nil {
		alpha = v.source.alpha(now)
	}
	if v.source.pic == nil || alpha < 1 {
		w.snapshotPicture(v, &v.placeholder, tint, snap, box)
	}
	if v.source.pic == nil || alpha <= 0 {
		return
	}
	if alpha < 1 {
		gtkSnapshotPushOpacity(snap, alpha)
	}
	w.snapshotPicture(v, &v.source, tint, snap, box)
	if alpha < 1 {
		gtkSnapshotPop(snap)
	}
}

// snapshotPicture draws s's picture fitted in box. A blurred one is drawn
// enlarged under a clip to its own rectangle, so the blur's transparent
// fringe falls outside and its edges stay opaque.
func (w *window) snapshotPicture(v *view, s *imageSlot, tint driver.Color, snap uintptr, box rect) {
	tex := s.textureOf()
	if tex == 0 {
		return
	}
	dst := w.fit(v, s, box)
	if dst.w <= 0 || dst.h <= 0 {
		return
	}
	w.refitPicture(v, s)
	blur := max(float64(v.image.BlurRadius), 0)
	if blur > 0 {
		x0, y0 := max(dst.x, box.x), max(dst.y, box.y)
		x1, y1 := min(dst.x+dst.w, box.x+box.w), min(dst.y+dst.h, box.y+box.h)
		if x1 <= x0 || y1 <= y0 {
			return
		}
		clip := grapheneRect{float32(x0), float32(y0), float32(x1 - x0), float32(y1 - y0)}
		gtkSnapshotPushClip(snap, &clip)
		gtkSnapshotPushBlur(snap, blur)
		grow := 2 * blur
		dst = rect{x: dst.x - grow, y: dst.y - grow, w: dst.w + 2*grow, h: dst.h + 2*grow}
	}
	bounds := grapheneRect{float32(dst.x), float32(dst.y), float32(dst.w), float32(dst.h)}
	if tint&0xff != 0 {
		// A tint is the picture's alpha filled with the tint's color, which
		// GSK masks on the GPU from the same texture.
		gtkSnapshotPushMask(snap, maskAlpha)
		appendPicture(snap, tex, &bounds, v.image.Sampling)
		gtkSnapshotPop(snap)
		color := rgba(tint | 0xff)
		gtkSnapshotAppendColor(snap, &color, &bounds)
		gtkSnapshotPop(snap)
	} else {
		appendPicture(snap, tex, &bounds, v.image.Sampling)
	}
	if blur > 0 {
		gtkSnapshotPop(snap)
		gtkSnapshotPop(snap)
	}
}

// appendPicture draws texture tex into bounds as a texture node, whose
// filter GSK picks as for GTK's own pictures: linear, through mipmaps
// where the texture is over twice the pixels it covers. A picture
// decodeImage shrank to its view's pixels draws about 1:1, sharp. One
// that samples nearest is drawn with that filter.
func appendPicture(snap, tex uintptr, bounds *grapheneRect, sampling driver.ImageSampling) {
	if sampling == driver.ImageSamplingNearest {
		gtkSnapshotAppendScaledTexture(snap, tex, gskScalingFilterNearest, bounds)
		return
	}
	gtkSnapshotAppendTexture(snap, tex, bounds)
}

// The GdkMemoryFormats of pictures' pixels.
const (
	gdkMemoryBGRA8Premultiplied = 0
	gdkMemoryRGBA8Premultiplied = 2
)

// textureOf returns the frame s shows as a GDK texture, made the first
// time the frame shows and kept with the picture's data, which every view
// showing the same decode shares, until none shows it and pictureCache
// lets it go. A texture
// over glycin's pixels shares their memory; one over pixels in Go's heap
// copies them out of it once. GSK uploads a texture to the GPU when it
// first draws it and keeps it there while the texture lives, so the
// picture is not uploaded again as the view moves, scales, fades or
// tints, nor as an animation loops.
func (s *imageSlot) textureOf() uintptr {
	p := s.pic
	if p == nil || p.width <= 0 || p.height <= 0 {
		return 0
	}
	n, i := 1, 0
	if p.frames != nil {
		n, i = len(p.frames), min(s.frame, len(p.frames)-1)
	}
	if p.data == nil {
		// A picture set without setPicture, as an offscreen frame is.
		p.data = newPictureData(nil)
	}
	if !s.holds {
		p.data.hold()
		s.holds = true
	}
	d := p.data
	if len(d.textures) != n {
		for _, t := range d.textures {
			if t != 0 {
				gObjectUnref(t)
			}
		}
		d.textures = make([]uintptr, n)
	}
	if t := d.textures[i]; t != 0 {
		return t
	}
	bindNativeBytes()
	row := 4 * p.width
	var bytes uintptr
	if nat := d.native; nat != nil {
		// The pixels live in nat alone: once freed, p.pix points at memory
		// that is no longer the picture's.
		if i >= len(nat.bytes) || nat.freed.Load() {
			return 0
		}
		bytes = glyGBytesRef(nat.bytes[i])
	} else {
		pix := p.pix
		if p.frames != nil {
			pix = p.frames[i].Pix
		}
		if len(pix) < row*p.height {
			return 0
		}
		bytes = glyGBytesNew(unsafe.Pointer(&pix[0]), uintptr(row*p.height))
	}
	format := int32(gdkMemoryBGRA8Premultiplied)
	if p.rgba {
		format = gdkMemoryRGBA8Premultiplied
	}
	t := gdkMemoryTextureNew(int32(p.width), int32(p.height), format, bytes, uintptr(row))
	glyGBytesUnref(bytes)
	d.textures[i] = t
	return t
}

// drawImage paints v's source, or its placeholder until the source
// arrives, into r as v's resize mode and position fit it, unblurred.
func (p *painter) drawImage(v *view, tint driver.Color, r rect) {
	s := &v.source
	if s.pic == nil {
		s = &v.placeholder
	}
	surf := s.surfaceOf(tint)
	if surf == 0 || r.w <= 0 || r.h <= 0 {
		return
	}
	cairoSave(p.cr)
	cairoRectangle(p.cr, r.x, r.y, r.w, r.h)
	cairoClip(p.cr)
	paintPicture(p.cr, s, surf, p.w.fit(v, s, r), v.image.Sampling)
	cairoRestore(p.cr)
}

// paintPicture paints surf, s's picture, scaled into dst.
func paintPicture(cr uintptr, s *imageSlot, surf uintptr, dst rect, sampling driver.ImageSampling) {
	if dst.w <= 0 || dst.h <= 0 {
		return
	}
	cairoSave(cr)
	cairoTranslate(cr, dst.x, dst.y)
	cairoScale(cr, dst.w/float64(s.pic.width), dst.h/float64(s.pic.height))
	setPictureSource(cr, surf, sampling)
	cairoPaint(cr)
	cairoRestore(cr)
}

// setPictureSource makes surf the source with its sampling filter.
func setPictureSource(cr, surf uintptr, sampling driver.ImageSampling) {
	cairoSetSourceSurface(cr, surf, 0, 0)
	if sampling == driver.ImageSamplingNearest {
		const cairoFilterNearest = 3
		cairoPatternSetFilter(cairoGetSource(cr), cairoFilterNearest)
	}
}

// fit returns where s's picture goes in r: core's fit of its natural
// size, by v's resize mode and position.
func (w *window) fit(v *view, s *imageSlot, r rect) rect {
	b := v.image.ResizeMode.Fit(natural(s), driver.Size{Width: driver.Points(r.w), Height: driver.Points(r.h)}, v.image.Position)
	return rect{x: r.x + float64(b.Origin.X), y: r.y + float64(b.Origin.Y),
		w: float64(b.Size.Width), h: float64(b.Size.Height)}
}

// natural returns the size in points s's picture shows at: the size its
// source declares, an SVG's intrinsic size, or its pixels over the
// density its URI's "@2x" declares.
func natural(s *imageSlot) driver.Size {
	if size := s.src.Size; size.Width > 0 && size.Height > 0 {
		return size
	}
	if s.pic.vector {
		return s.pic.size
	}
	d := density(s.src.URI)
	w, h := s.pic.sourceSize()
	return driver.Size{Width: driver.Points(float64(w) / d), Height: driver.Points(float64(h) / d)}
}

// imageInfo answers an ItemImageInfo off the main thread.
func (w *window) imageInfo(it *driver.MountItem) {
	item := *it
	go func() { w.engine.Dispatch(imageload.InfoWithFile(&item, imageSizeFile, imageSize)) }()
}

// density returns the N of a "name@Nx.png" URI, else 1.
func density(uri string) float64 {
	name := uri[strings.LastIndexAny(uri, `/\:`)+1:]
	at := strings.LastIndexByte(name, '@')
	if at < 0 {
		return 1
	}
	n, _, ok := strings.Cut(name[at+1:], "x")
	f, err := strconv.ParseFloat(n, 64)
	if !ok || err != nil || f <= 0 {
		return 1
	}
	return f
}

// imageSize returns an image's size from its header, as imagedecode reads
// it, or with glycin for a format only glycin reads.
func imageSize(data []byte) (driver.Size, error) {
	size, err := imagedecode.Size(data)
	if errors.Is(err, imagedecode.ErrFormat) {
		return glycinSize(data)
	}
	return size, err
}

// imageSizeFile reads a local file's dimensions without copying the full file
// onto Go's heap: streaming header parsing via imagedecode.SizeFile, glycin's
// GFile loader for formats imagedecode does not know, and ErrFallback for SVG.
func imageSizeFile(lf imageload.LocalFile) (driver.Size, error) {
	if lf.Size == 0 {
		return driver.Size{}, imagedecode.ErrFormat
	}
	size, err := imagedecode.SizeFile(lf.Path)
	if !errors.Is(err, imagedecode.ErrFormat) {
		return size, err
	}
	var hdr [4096]byte
	head, herr := lf.PeekHeader(hdr[:])
	if herr != nil {
		return driver.Size{}, herr
	}
	if imagedecode.Sniff(head) == imagedecode.SVG {
		return driver.Size{}, imageload.ErrFallback
	}
	if glycinAvailable() {
		size, gerr := glycinSizeFile(lf.Path)
		if gerr == nil {
			return size, nil
		}
		if imageload.MaybeSVGHeader(head) {
			return driver.Size{}, imageload.ErrFallback
		}
		return driver.Size{}, gerr
	}
	if imageload.MaybeSVGHeader(head) {
		return driver.Size{}, imageload.ErrFallback
	}
	return driver.Size{}, imagedecode.ErrFormat
}
