//go:build linux && !android

package linux

import (
	"errors"
	"fmt"
	"math"
	"os"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/imagedecode"
)

// Glycin, GNOME's image loading library, decodes images where the system
// has it, as GTK's own loaders do on GNOME: each format in a sandboxed
// loader process of its own, the pixels handed back in shared memory.
// The pixels stay outside Go's heap, so many large images neither grow
// it nor make the collector run, as ImageIO's do on macOS. It decodes a
// bitmap at the size its view shows it when the loader can, and formats
// imagedecode lacks, such as AVIF, HEIF, JPEG XL and TIFF.
//
// libglycin-2 is opened by its soname, so the dynamic linker's search,
// LD_LIBRARY_PATH included, finds it wherever GTK's libraries are found.
// Its loaders are found apart from it, through XDG_DATA_DIRS or
// GLYCIN_DATA_DIR, so glycin is used only for the formats its loaders
// say they read. Without the library, without loaders, or for a format
// none reads, imagedecode decodes as before, and it decodes again any
// image glycin fails on. NSGO_GLYCIN=0 turns glycin off.

var (
	glyLoaderNew                    func(file uintptr) uintptr
	glyLoaderNewForBytes            func(bytes uintptr) uintptr
	glyLoaderSetAcceptedFormats     func(loader uintptr, formats uint32)
	glyLoaderLoad                   func(loader uintptr, err *uintptr) uintptr
	glyLoaderGetMimeTypes           func() uintptr
	glyImageGetWidth                func(image uintptr) uint32
	glyImageGetHeight               func(image uintptr) uint32
	glyImageGetSpecificFrame        func(image, request uintptr, err *uintptr) uintptr
	glyFrameRequestNew              func() uintptr
	glyFrameRequestSetScale         func(request uintptr, width, height uint32)
	glyFrameRequestSetLoopAnimation func(request uintptr, loop bool)
	glyFrameGetWidth                func(frame uintptr) uint32
	glyFrameGetHeight               func(frame uintptr) uint32
	glyFrameGetStride               func(frame uintptr) uint32
	glyFrameGetMemoryFormat         func(frame uintptr) int32
	glyFrameGetDelay                func(frame uintptr) int64
	glyFrameGetBufBytes             func(frame uintptr) uintptr
	glyLoaderErrorQuark             func() uint32

	// GLib and GIO, bound here so glycin needs none of the window's bindings.
	glyGBytesNew       func(data unsafe.Pointer, size uintptr) uintptr
	glyGBytesNewTake   func(data, size uintptr) uintptr
	glyGBytesRef       func(bytes uintptr) uintptr
	glyGBytesUnref     func(bytes uintptr)
	glyGBytesGetData   func(bytes uintptr, size *uintptr) uintptr
	glyGMalloc         func(size uintptr) uintptr
	glyGStrfreev       func(strv uintptr)
	glyGErrorFree      func(err uintptr)
	glyGObjectUnref    func(object uintptr)
	glyGFileNewForPath func(path *byte) uintptr
	nativeBytesOnce    sync.Once
	glycinOnce         sync.Once
	glycinMimes        map[string]bool
	glycinOff          string // why glycin is not used, for NativeRuntime
	glycinNoMoreFrame  uint32 // the quark of GlyLoaderError
)

const (
	// GLY_MEMORY_B8G8R8A8_PREMULTIPLIED, as GlyMemoryFormat and as a
	// GlyMemoryFormatSelection bit: Cairo's ARGB32 on little-endian
	// machines, and GDK_MEMORY_B8G8R8A8_PREMULTIPLIED.
	glyBGRAPremultiplied          = 0
	glyBGRAPremultipliedSelection = 1
	// GLY_LOADER_ERROR_NO_MORE_FRAMES.
	glyErrorNoMoreFrames = 2
)

// glycinAvailable loads glycin once and reports whether it has loaders.
func glycinAvailable() bool {
	glycinOnce.Do(func() {
		if os.Getenv("NSGO_GLYCIN") == "0" {
			glycinOff = "NSGO_GLYCIN=0"
			return
		}
		if err := openCanvasLibs(); err != nil {
			glycinOff = err.Error()
			return
		}
		bindNativeBytes()
		lib, err := loadSharedLib("glycin", "libglycin-2.so.0", "libglycin-2.so")
		if err != nil {
			glycinOff = "libglycin-2 not found"
			return
		}
		gio, err := loadSharedLib("GIO", "libgio-2.0.so.0", "libgio-2.0.so")
		if err != nil {
			return
		}
		defer func() {
			// A glycin without one of the functions below is not one
			// this backend reads.
			if recover() != nil {
				glycinMimes = nil
				glycinOff = "libglycin-2 lacks a function this backend calls"
			}
		}()
		reg := purego.RegisterLibFunc
		reg(&glyLoaderNew, lib, "gly_loader_new")
		reg(&glyLoaderNewForBytes, lib, "gly_loader_new_for_bytes")
		reg(&glyLoaderSetAcceptedFormats, lib, "gly_loader_set_accepted_memory_formats")
		reg(&glyLoaderLoad, lib, "gly_loader_load")
		reg(&glyLoaderGetMimeTypes, lib, "gly_loader_get_mime_types")
		reg(&glyImageGetWidth, lib, "gly_image_get_width")
		reg(&glyImageGetHeight, lib, "gly_image_get_height")
		reg(&glyImageGetSpecificFrame, lib, "gly_image_get_specific_frame")
		reg(&glyFrameRequestNew, lib, "gly_frame_request_new")
		reg(&glyFrameRequestSetScale, lib, "gly_frame_request_set_scale")
		reg(&glyFrameRequestSetLoopAnimation, lib, "gly_frame_request_set_loop_animation")
		reg(&glyFrameGetWidth, lib, "gly_frame_get_width")
		reg(&glyFrameGetHeight, lib, "gly_frame_get_height")
		reg(&glyFrameGetStride, lib, "gly_frame_get_stride")
		reg(&glyFrameGetMemoryFormat, lib, "gly_frame_get_memory_format")
		reg(&glyFrameGetDelay, lib, "gly_frame_get_delay")
		reg(&glyFrameGetBufBytes, lib, "gly_frame_get_buf_bytes")
		reg(&glyLoaderErrorQuark, lib, "gly_loader_error_quark")
		reg(&glyGStrfreev, glibLib, "g_strfreev")
		reg(&glyGErrorFree, glibLib, "g_error_free")
		reg(&glyGObjectUnref, gobjectLib, "g_object_unref")
		reg(&glyGFileNewForPath, gio, "g_file_new_for_path")
		glycinNoMoreFrame = glyLoaderErrorQuark()
		mimes := map[string]bool{}
		if strv := glyLoaderGetMimeTypes(); strv != 0 {
			for p := strv; ; p += unsafe.Sizeof(uintptr(0)) {
				s := *(*uintptr)(cPointer(p))
				if s == 0 {
					break
				}
				mimes[goString(s)] = true
			}
			glyGStrfreev(strv)
		}
		if len(mimes) > 0 {
			glycinMimes = mimes
		} else {
			glycinOff = "no glycin loaders found"
		}
	})
	return glycinMimes != nil
}

// glycinReads reports whether glycin decodes images of format, which
// imagedecode sniffed: never an SVG or a KTX2 texture, which imagedecode
// draws and unpacks itself, and a format imagedecode does not know only
// when glycin's loaders read some format it does not.
func glycinReads(format imagedecode.Format) bool {
	if !glycinAvailable() {
		return false
	}
	switch format {
	case imagedecode.BMP:
		return glycinMimes["image/bmp"]
	case imagedecode.PNG:
		return glycinMimes["image/png"]
	case imagedecode.JPEG:
		return glycinMimes["image/jpeg"]
	case imagedecode.GIF:
		return glycinMimes["image/gif"]
	case imagedecode.WebP:
		return glycinMimes["image/webp"]
	case imagedecode.Unknown:
		return true
	}
	return false
}

// glyError returns the GError err as a Go error and frees it; noMore
// reports glycin's error for an animation's end.
func glyError(err uintptr) (e error, noMore bool) {
	if err == 0 {
		return errors.New("glycin: cannot decode the image"), false
	}
	ge := (*struct {
		domain  uint32
		code    int32
		message uintptr
	})(cPointer(err))
	noMore = ge.domain == glycinNoMoreFrame && ge.code == glyErrorNoMoreFrames
	e = fmt.Errorf("glycin: %s", goString(ge.message))
	glyGErrorFree(err)
	return e, noMore
}

// nativePixels holds the GBytes that a picture's frames' pixels live in,
// outside Go's heap. free gives them back once, when the slot showing
// the picture lets it go, or when the collector finds the picture
// unreachable first.
type nativePixels struct {
	bytes []uintptr
	freed atomic.Bool
}

func (n *nativePixels) free() {
	if n == nil || n.freed.Swap(true) {
		return
	}
	for _, b := range n.bytes {
		glyGBytesUnref(b)
	}
}

// own makes p's frames' pixels n's, a decode no view holds yet.
func (p *picture) own(n *nativePixels) {
	p.data = newPictureData(n)
}

// glycinDecode decodes data with glycin into premultiplied BGRA pixels
// outside Go's heap, at the size r asks for when the loader can; a still
// image or still request decodes the first frame only. An animation's
// frames over imagedecode's bounds make it fail, for imagedecode to
// decode it within them.
func glycinDecode(data []byte, r decodeRequest) (*picture, error) {
	if len(data) == 0 {
		return nil, errors.New("glycin: empty image data")
	}
	in := glyGBytesNew(unsafe.Pointer(&data[0]), uintptr(len(data)))
	defer glyGBytesUnref(in)
	loader := glyLoaderNewForBytes(in)
	if loader == 0 {
		return nil, errors.New("glycin: cannot make a loader")
	}
	defer glyGObjectUnref(loader)
	return glycinDecodeLoader(loader, r)
}

// glycinDecodeFile decodes a local image file directly via gly_loader_new and
// a GFile so neither the encoded file bytes nor the decoded pixels enter Go's
// heap.
func glycinDecodeFile(path string, r decodeRequest) (*picture, error) {
	if path == "" || !glycinAvailable() {
		return nil, errors.New("glycin: unavailable")
	}
	file := glyGFileNewForPath(cstr(path))
	if file == 0 {
		return nil, errors.New("glycin: cannot open file")
	}
	defer glyGObjectUnref(file)
	loader := glyLoaderNew(file)
	if loader == 0 {
		return nil, errors.New("glycin: cannot make a loader")
	}
	defer glyGObjectUnref(loader)
	return glycinDecodeLoader(loader, r)
}

func glycinDecodeLoader(loader uintptr, r decodeRequest) (pic *picture, err error) {
	glyLoaderSetAcceptedFormats(loader, glyBGRAPremultipliedSelection)
	var gerr uintptr
	image := glyLoaderLoad(loader, &gerr)
	if image == 0 {
		err, _ := glyError(gerr)
		return nil, err
	}
	defer glyGObjectUnref(image)
	w, h := int(glyImageGetWidth(image)), int(glyImageGetHeight(image))
	if w <= 0 || h <= 0 {
		return nil, errors.New("glycin: image has no pixels")
	}
	if r.maxPixels > 0 && int64(w) > r.maxPixels/int64(h) {
		return nil, driver.ErrImageTooLarge
	}
	tw, th := r.decodeSize(w, h)
	maxOut := int64(imagedecode.MaxBitmapPixels)
	if r.maxPixels > maxOut {
		maxOut = r.maxPixels
	}
	if int64(tw) > maxOut/int64(th) {
		return nil, fmt.Errorf("%w: %d×%d pixels", imagedecode.ErrTooLarge, tw, th)
	}
	req := glyFrameRequestNew()
	defer glyGObjectUnref(req)
	glyFrameRequestSetLoopAnimation(req, false)
	if tw != w || th != h {
		glyFrameRequestSetScale(req, uint32(tw), uint32(th))
	}
	native := &nativePixels{}
	defer func() {
		if err != nil {
			native.free()
		}
	}()
	var frames []imagedecode.Frame
	total := 0
	for len(frames) < imagedecode.MaxFrames {
		gerr = 0
		frame := glyImageGetSpecificFrame(image, req, &gerr)
		if frame == 0 {
			err, noMore := glyError(gerr)
			if noMore && len(frames) > 0 {
				break
			}
			return nil, err
		}
		f, fw, fh, ferr := glycinFrame(frame, native)
		glyGObjectUnref(frame)
		if ferr != nil {
			return nil, ferr
		}
		// Glycin's raster loaders give every frame whole: shrink each as it
		// comes and free it, so an animation keeps only frames its view
		// shows, and its frame budget counts those.
		if fw > tw || fh > th {
			if out, b, ok := shrink(f.Pix, fw, fh, tw, th); ok {
				last := len(native.bytes) - 1
				glyGBytesUnref(native.bytes[last])
				native.bytes[last] = b
				f.Pix, fw, fh = out, tw, th
			}
		}
		if len(frames) == 0 {
			pic = &picture{width: fw, height: fh, srcW: w, srcH: h,
				size: driver.Size{Width: driver.Points(w), Height: driver.Points(h)}}
		} else if fw != pic.width || fh != pic.height {
			return nil, errors.New("glycin: an animation's frames differ in size")
		}
		total += len(f.Pix)
		if len(frames) > 0 && total > imagedecode.MaxAnimationBytes {
			return nil, errors.New("glycin: animation over the frame budget")
		}
		frames = append(frames, f)
		// A still image's one frame has no delay.
		if r.still || f.Delay <= 0 {
			break
		}
	}
	pic.pix = frames[0].Pix
	if len(frames) > 1 {
		// Glycin's loaders play an animation once frame by frame; a loop
		// count is not one it reports, so an animation loops, as most do.
		pic.frames = frames
	}
	pic.own(native)
	return pic, nil
}

// glycinFrame takes frame's pixels, packed into rows without padding,
// into native, and returns them as a Frame over that memory.
func glycinFrame(frame uintptr, native *nativePixels) (imagedecode.Frame, int, int, error) {
	if glyFrameGetMemoryFormat(frame) != glyBGRAPremultiplied {
		return imagedecode.Frame{}, 0, 0, errors.New("glycin: unexpected pixel format")
	}
	w, h, stride := int(glyFrameGetWidth(frame)), int(glyFrameGetHeight(frame)), int(glyFrameGetStride(frame))
	b := glyFrameGetBufBytes(frame)
	if w <= 0 || h <= 0 || stride < 4*w || b == 0 {
		return imagedecode.Frame{}, 0, 0, errors.New("glycin: frame has no pixels")
	}
	var n uintptr
	data := glyGBytesGetData(b, &n)
	if data == 0 || int(n) < stride*(h-1)+4*w {
		return imagedecode.Frame{}, 0, 0, errors.New("glycin: frame is short")
	}
	row := 4 * w
	if stride == row {
		b = glyGBytesRef(b)
	} else {
		// Pictures' rows have no padding: pack them, still outside the heap.
		packed := glyGMalloc(uintptr(row * h))
		dst := unsafe.Slice((*byte)(cPointer(packed)), row*h)
		src := unsafe.Slice((*byte)(cPointer(data)), int(n))
		for y := range h {
			copy(dst[y*row:(y+1)*row], src[y*stride:y*stride+row])
		}
		b = glyGBytesNewTake(packed, uintptr(row*h))
		data = packed
	}
	native.bytes = append(native.bytes, b)
	pix := unsafe.Slice((*byte)(cPointer(data)), row*h)
	var delay time.Duration
	if d := glyFrameGetDelay(frame); d > 0 {
		delay = frameDelay(time.Duration(d) * time.Microsecond)
	}
	return imagedecode.Frame{Pix: pix, Delay: delay}, w, h, nil
}

// frameDelay shows a frame of 10ms or less, which tools write meaning as
// fast as possible, for 100ms, as imagedecode and browsers do.
func frameDelay(d time.Duration) time.Duration {
	if d <= 10*time.Millisecond {
		return 100 * time.Millisecond
	}
	return d
}

// glycinSize returns the size of an image glycin reads and imagedecode
// does not, in pixels.
func glycinSize(data []byte) (driver.Size, error) {
	if len(data) == 0 || !glycinAvailable() {
		return driver.Size{}, imagedecode.ErrFormat
	}
	in := glyGBytesNew(unsafe.Pointer(&data[0]), uintptr(len(data)))
	defer glyGBytesUnref(in)
	loader := glyLoaderNewForBytes(in)
	if loader == 0 {
		return driver.Size{}, imagedecode.ErrFormat
	}
	defer glyGObjectUnref(loader)
	return glycinSizeLoader(loader)
}

// glycinSizeFile returns the pixel dimensions of a local image file via
// gly_loader_new without reading its bytes onto Go's heap.
func glycinSizeFile(path string) (driver.Size, error) {
	if path == "" || !glycinAvailable() {
		return driver.Size{}, imagedecode.ErrFormat
	}
	file := glyGFileNewForPath(cstr(path))
	if file == 0 {
		return driver.Size{}, imagedecode.ErrFormat
	}
	defer glyGObjectUnref(file)
	loader := glyLoaderNew(file)
	if loader == 0 {
		return driver.Size{}, imagedecode.ErrFormat
	}
	defer glyGObjectUnref(loader)
	return glycinSizeLoader(loader)
}

func glycinSizeLoader(loader uintptr) (driver.Size, error) {
	var gerr uintptr
	image := glyLoaderLoad(loader, &gerr)
	if image == 0 {
		err, _ := glyError(gerr)
		return driver.Size{}, err
	}
	defer glyGObjectUnref(image)
	return driver.Size{Width: driver.Points(glyImageGetWidth(image)), Height: driver.Points(glyImageGetHeight(image))}, nil
}

// decodeRequest is what decoding an image view's source needs to know to
// decode it no larger than the view shows it, as Apple's backend asks
// ImageIO for a thumbnail.
type decodeRequest struct {
	mode      driver.ResizeMode
	view      driver.Size // the view's size in points; zero for all pixels
	ratio     float64     // the screen's pixels per point
	natural   driver.Size // the size the source declares, or zero
	density   float64     // the source's pixels per point by its "@2x"
	limit     int         // the longest side to decode at; 0 for none
	still     bool        // decode the first frame only
	maxPixels int64       // source pixel budget, before scaling; 0 for none
}

// decodeSize returns the size to decode a w×h bitmap at so it stays
// sharp in r's view: w×h itself when the view shows it as large or
// larger, or has no size yet.
func (r decodeRequest) decodeSize(w, h int) (int, int) {
	long := float64(max(w, h))
	m := long
	if ppp := r.pointsPerPixel(float64(w), float64(h)); ppp > 0 && r.ratio > 0 {
		m = min(m, math.Ceil(long*ppp*r.ratio))
	}
	if r.limit > 0 {
		m = min(m, float64(r.limit))
	}
	if m >= long {
		return w, h
	}
	k := m / long
	return max(int(math.Round(float64(w)*k)), 1), max(int(math.Round(float64(h)*k)), 1)
}

// pointsPerPixel returns how many points one pixel of a w×h source covers
// in r's view, or 0 before the view has a size.
func (r decodeRequest) pointsPerPixel(w, h float64) float64 {
	if r.view.Width <= 0 || r.view.Height <= 0 || w <= 0 || h <= 0 {
		return 0
	}
	sx, sy := float64(r.view.Width)/w, float64(r.view.Height)/h
	natural := 1 / max(r.density, 1)
	if r.natural.Width > 0 {
		natural = float64(r.natural.Width) / w
	}
	switch r.mode {
	case driver.Contain:
		return min(sx, sy)
	case driver.Center:
		return natural
	case driver.ScaleDown:
		return min(sx, sy, natural)
	}
	return max(sx, sy)
}

// bindNativeBytes binds the GLib functions that hold pixels outside Go's
// heap, once GLib is loaded.
func bindNativeBytes() {
	nativeBytesOnce.Do(func() {
		reg := purego.RegisterLibFunc
		reg(&glyGBytesNew, glibLib, "g_bytes_new")
		reg(&glyGBytesNewTake, glibLib, "g_bytes_new_take")
		reg(&glyGBytesRef, glibLib, "g_bytes_ref")
		reg(&glyGBytesUnref, glibLib, "g_bytes_unref")
		reg(&glyGBytesGetData, glibLib, "g_bytes_get_data")
		reg(&glyGMalloc, glibLib, "g_malloc")
	})
}
