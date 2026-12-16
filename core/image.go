package core

import (
	"errors"
	"image"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

const (
	// ImageSamplingSmooth keeps the platform's smooth scaling filter.
	ImageSamplingSmooth = driver.ImageSamplingSmooth
	// ImageSamplingNearest scales raster images without blending neighboring pixels.
	ImageSamplingNearest = driver.ImageSamplingNearest
)

const (
	// ImageColorSpaceSRGB is standard sRGB (the zero value).
	ImageColorSpaceSRGB = driver.ImageColorSpaceSRGB
	// ImageColorSpaceDisplayP3 is Display P3 primaries with the sRGB transfer function.
	ImageColorSpaceDisplayP3 = driver.ImageColorSpaceDisplayP3
	// ImageColorSpaceExtendedLinearSRGB is linear-light extended-range sRGB (scRGB).
	ImageColorSpaceExtendedLinearSRGB = driver.ImageColorSpaceExtendedLinearSRGB
)

// Block-compressed texture formats accepted by CompressedImage.
const (
	CompressedUndefined          = driver.CompressedUndefined
	CompressedBC1RGBAUnorm       = driver.CompressedBC1RGBAUnorm
	CompressedBC1RGBAUnormSRGB   = driver.CompressedBC1RGBAUnormSRGB
	CompressedBC3RGBAUnorm       = driver.CompressedBC3RGBAUnorm
	CompressedBC3RGBAUnormSRGB   = driver.CompressedBC3RGBAUnormSRGB
	CompressedBC7RGBAUnorm       = driver.CompressedBC7RGBAUnorm
	CompressedBC7RGBAUnormSRGB   = driver.CompressedBC7RGBAUnormSRGB
	CompressedETC2RGB8Unorm      = driver.CompressedETC2RGB8Unorm
	CompressedETC2RGB8UnormSRGB  = driver.CompressedETC2RGB8UnormSRGB
	CompressedETC2RGBA8Unorm     = driver.CompressedETC2RGBA8Unorm
	CompressedETC2RGBA8UnormSRGB = driver.CompressedETC2RGBA8UnormSRGB
	CompressedASTC4x4Unorm       = driver.CompressedASTC4x4Unorm
	CompressedASTC4x4UnormSRGB   = driver.CompressedASTC4x4UnormSRGB
)

// ImageError classifies an image fetch or decode failure, shared by image loading and gpu.Device.CreateTextureFromSource.
// Detailed errors wrap an ImageError so errors.Is(err, core.ImageNetwork) and errors.Is(err, core.ImageDecode) match.
type ImageError string

const (
	// ImageNetwork reports that an image source could not be fetched or read.
	ImageNetwork ImageError = driver.ImageNetwork
	// ImageDecode reports that encoded image bytes could not be decoded or are in an unsupported format.
	ImageDecode ImageError = driver.ImageDecode
)

func (e ImageError) Error() string { return "nsgo: image: " + string(e) }

type imageNode struct {
	config driver.ImageConfig
	sent   driver.ImageConfig // as resolved for the pixel ratio
	// refused and refusedPlaceholder are the URIs Access refused last.
	refused, refusedPlaceholder string
	// frame is the copy of the source's pixels the platform was sent last.
	frame pixelFrame
}

// pixelFrame is the copy the core made of an app's pixels at a version, which the platform owns once sent: the app may write its buffer again once the commit that copied it ran.
type pixelFrame struct {
	from    *image.RGBA
	version uint64
	copy    *image.RGBA
}

// of returns the copy of src's pixels to send: the one made last while src names the same buffer at the same version, so a platform keeps its frame when only the look changes, else a new one. A frozen, packed buffer is sent itself. A buffer with no pixels sends none, as the view then shows nothing.
func (f *pixelFrame) of(src ImageSource) *image.RGBA {
	if src.Pixels == nil || src.Pixels.Rect.Empty() {
		*f = pixelFrame{}
		return nil
	}
	if src.Frozen && driver.Packed(src.Pixels) {
		*f = pixelFrame{from: src.Pixels, version: src.Version, copy: src.Pixels}
		return src.Pixels
	}
	if f.from != src.Pixels || f.version != src.Version || f.copy == nil {
		*f = pixelFrame{from: src.Pixels, version: src.Version, copy: driver.CopyPixels(src.Pixels)}
	}
	return f.copy
}

func (t *Tree) mountImage(cx *Scope, parent *node, v Image) {
	enableService(t, driver.ImageEnabler.EnableImages)
	n := t.newNode(driver.KindImage, parent, cx)
	t.setClasses(n, v.Class)
	t.bindStyle(cx, n, v.Style, v.StyleFunc)
	t.setRef(n, v.Ref)
	n.setHandlers(handlers{press: v.OnPress, layout: v.OnLayout, loadStart: v.OnLoadStart, loadEnd: v.OnLoadEnd,
		progress: v.OnProgress, load: v.OnLoad, loadError: v.OnError})
	n.setProps(driver.ViewProps{Role: RoleImage, Label: v.Label, TestID: v.TestID, ElementsHidden: v.ElementsHidden})
	if v.LabelFunc != nil {
		t.bindAccessibilityText(cx, n, &n.ownProps().Label, v.LabelFunc)
	}
	if v.TestIDFunc != nil {
		t.bindAccessibilityText(cx, n, &n.ownProps().TestID, v.TestIDFunc)
	}
	n.ownExtra().image = &imageNode{config: driver.ImageConfig{Source: v.Source, Placeholder: v.Placeholder,
		ResizeMode: v.ResizeMode, Sampling: v.Sampling, BlurRadius: v.BlurRadius, FadeDuration: v.FadeDuration,
		MaxPixels: v.MaxPixels, Still: v.Still, HitTestAlpha: alphaThreshold(v.HitTestAlpha)}}
	if v.SourceFunc != nil {
		cx.renderEffect(func() {
			src := v.SourceFunc()
			if !src.Same(n.image.config.Source) {
				if naturalOf(src) != naturalOf(n.image.config.Source) {
					t.markLayout(n)
				}
				n.image.config.Source = src
				t.mark(n)
			}
		})
	}
	if v.StillFunc != nil {
		cx.renderEffect(func() {
			if still := v.StillFunc(); still != n.image.config.Still {
				n.image.config.Still = still
				t.mark(n)
			}
		})
	}
}

func alphaThreshold(value float32) float32 {
	if value > 0 {
		return min(value, 1)
	}
	return 0
}

// naturalSize is what an image measures without a style size.
func (im *imageNode) naturalSize() Size { return naturalOf(im.config.Source) }

// naturalOf is the size src declares, its offscreen size, its compressed size, or its pixels in points.
func naturalOf(src ImageSource) Size {
	if src.Size == (Size{}) && src.Offscreen != nil {
		return src.Offscreen.Size
	}
	if src.Size == (Size{}) && src.Compressed != nil && src.Compressed.Width > 0 && src.Compressed.Height > 0 {
		return Size{Width: Points(src.Compressed.Width), Height: Points(src.Compressed.Height)}
	}
	if src.Size == (Size{}) && src.Pixels != nil {
		b := src.Pixels.Rect
		return Size{Width: Points(b.Dx()), Height: Points(b.Dy())}
	}
	return src.Size
}

// Positions along an axis.
var (
	PositionStart  = PositionAxis{Offset: Pct(0)}
	PositionCenter = PositionAxis{Offset: Pct(50)}
	PositionEnd    = PositionAxis{Offset: Pct(100)}
)

// ImageSize calls done with the size in pixels of the image src names,
// as Image's OnLoad reports it, or the error loading or reading it (NSH's
// Image.getSize). The platform loads it as an Image would, the variant of
// an "asset:" source with Scales included, and keeps its bytes for the
// views that show it next. A source with Pixels loads nothing: done is called at once with the buffer's size.
func (cx *Scope) ImageSize(src ImageSource, done func(pixels Size, err error)) {
	t := cx.tree()
	if t == nil {
		return
	}
	if off := src.Offscreen; off != nil {
		w, h := off.PixelSize()
		done(Size{Width: Points(w), Height: Points(h)}, nil)
		return
	}
	if p := src.Pixels; p != nil {
		done(Size{Width: Points(p.Rect.Dx()), Height: Points(p.Rect.Dy())}, nil)
		return
	}
	if c := src.Compressed; c != nil {
		if !c.Format.Valid() || c.Width == 0 || c.Height == 0 || c.LevelCount() == 0 {
			done(Size{}, errors.New("core: invalid compressed image source"))
			return
		}
		done(Size{Width: Points(c.Width), Height: Points(c.Height)}, nil)
		return
	}
	src, err := PrepareImageSource(cx, src)
	if err != nil {
		done(Size{}, err)
		return
	}
	enableService(t, driver.ImageSizeEnabler.EnableImageSizes)
	t.alertID++
	if t.imageInfos == nil {
		t.imageInfos = map[uint32]imageInfoWait{}
	}
	t.imageInfos[t.alertID] = imageInfoWait{cx.current(), done}
	t.commands = append(t.commands, driver.MountItem{Kind: driver.ItemImageInfo, Count: t.alertID,
		Payload: &driver.ImageConfig{Source: src}})
	t.changed = true
}

// PrefetchImage loads the image src names ahead of showing it, keeping
// its bytes for the views that show it next (NSH's Image.prefetch), and
// calls done, when not nil, with whether it loaded.
func (cx *Scope) PrefetchImage(src ImageSource, done func(ok bool)) {
	cx.ImageSize(src, func(_ Size, err error) {
		if done != nil {
			done(err == nil)
		}
	})
}

// DefaultImageCacheLimit is the default retained image byte budget (32 MiB).
const DefaultImageCacheLimit int64 = driver.DefaultImageCacheLimit

// SetImageCacheLimit bounds the unkept bytes retained by each platform image cache. Negative values become zero, disabling unkept retention. Encoded caches count source bytes; browser sources of unknown length and shader textures count four bytes per pixel, as do Linux's decoded pictures, each frame, of which only those no image view shows count. KeepImage pins, loads under way, shown pictures and the current drawing pass may exceed the limit. This is not a cap on process memory.
func (cx *Scope) SetImageCacheLimit(maxBytes int64) {
	owner := cx.current()
	t := owner.tree()
	if t == nil || owner.Disposed() {
		return
	}
	if maxBytes < 0 {
		maxBytes = 0
	}
	enableService(t, driver.CanvasImageEnabler.EnableCanvasImages)
	t.commands = append(t.commands, driver.MountItem{
		Kind:  driver.ItemImageCacheLimit,
		Bytes: maxBytes,
	})
	t.changed = true
}

// KeepImage pins src in the platform's canvas image cache so it is not evicted
// while kept, until release is called or the current scope is disposed.
// Keeping the same source more than once requires each release before it may
// be evicted again. Releasing more than once is safe. Empty and Pixels sources
// are not cached by key and return a no-op release.
func (cx *Scope) KeepImage(src ImageSource) (release func()) {
	owner := cx.current()
	t := owner.tree()
	if t == nil || owner.Disposed() || src.Pixels != nil || src.Empty() {
		return func() {}
	}
	src = t.pickScale(src)
	if len(src.Data) == 0 && src.Compressed == nil {
		if err := cx.gate(serviceImage, src.URI); err != nil {
			return func() {}
		}
		if a := combinedAccess(cx); a != nil {
			resolved, err := resolveSourceWithAccess(a, cx.current(), AccessNetwork, src.URI)
			if err != nil {
				return func() {}
			}
			src.URI = resolved
		}
	}
	key := src.Key()
	if key == "" {
		return func() {}
	}
	t.enableCanvas()
	enableService(t, driver.CanvasImageEnabler.EnableCanvasImages)
	t.commands = append(t.commands, driver.MountItem{Kind: driver.ItemKeepImage, Value: key})
	t.changed = true
	var done atomic.Bool
	var cl *cleanup
	releaseNow := func() {
		cl.remove()
		cl = nil
		if t := owner.tree(); t != nil {
			t.commands = append(t.commands, driver.MountItem{Kind: driver.ItemReleaseImage, Value: key})
			t.changed = true
		}
	}
	// The posted release marks the pin done only as it runs: Post drops it when the owner is disposed first, and the cleanup then releases the pin instead.
	release = func() {
		owner.Post(func() {
			if done.CompareAndSwap(false, true) {
				releaseNow()
			}
		})
	}
	cl = owner.addCleanup(func() {
		if done.CompareAndSwap(false, true) {
			releaseNow()
		}
	})
	return release
}

type imageInfoWait struct {
	owner *Scope
	done  func(Size, error)
}

func (t *Tree) answerImageInfo(ev driver.Event) {
	w, ok := t.imageInfos[ev.Count]
	if !ok {
		return
	}
	delete(t.imageInfos, ev.Count)
	owner := w.owner
	if owner.Disposed() {
		owner = t.root
	}
	var err error
	if ev.Text != "" {
		err = errors.New(ev.Text)
	}
	if w.done != nil {
		t.within(owner, func() { w.done(ev.Size, err) })
	}
}

// ScalesOf returns the set of scales, leaving out any that is not one of
// ImageScaleValues.
func ScalesOf(scales ...float32) ImageScales {
	var set ImageScales
	for _, s := range scales {
		if i := slices.Index(driver.ImageScaleValues[:], s); i >= 0 {
			set |= 1 << i
		}
	}
	return set
}

// pickScale returns s as the platform loads it at the screen's pixel
// ratio: an "asset:" image with scales names the variant they pick
// (asset:/a.png at 2 is asset:/a@2x.png); without scales, for the 1x pick
// or with a query or fragment, which no file name has, the URI stays.
func (t *Tree) pickScale(s ImageSource) ImageSource {
	return PickImageScale(s, t.root.Env().ratio.GetUntracked())
}

// PrepareImageSource picks the density variant of src for cx's screen pixel
// ratio (untracked) and enforces cx's Access policy for image loads, returning
// the resolved source for image loaders and gpu.Device.CreateTextureFromSource.
func PrepareImageSource(cx *Scope, src ImageSource) (ImageSource, error) {
	if cx == nil || src.Pixels != nil || src.Offscreen != nil {
		return src, nil
	}
	if t := cx.tree(); t != nil {
		src = t.pickScale(src)
	}
	if len(src.Data) == 0 && src.URI != "" {
		if err := cx.gate(serviceImage, src.URI); err != nil {
			return ImageSource{}, err
		}
		if a := combinedAccess(cx); a != nil {
			resolved, err := resolveSourceWithAccess(a, cx.current(), AccessNetwork, src.URI)
			if err != nil {
				return ImageSource{}, err
			}
			src.URI = resolved
			driver.SetImageSourceCheck(&src, imageSourceCheck(a))
		}
	}
	return src, nil
}

// ResolveImage returns src as core mounts it at the screen's current pixel ratio, for a tool that must act on the file an image really shows: the URI is the variant the scales pick, and Scales and Variants are cleared. It reads the pixel ratio tracked, so the caller runs again when the window moves to a screen of another ratio.
func (cx *Scope) ResolveImage(src ImageSource) ImageSource {
	t := cx.tree()
	if t == nil {
		return src
	}
	return PickImageScale(src, t.root.Env().ratio.Get())
}

// PickImageScale returns s as the platform loads it at ratio: an "asset:" image with scales names the variant they pick, a source with Variants names the variant's URI, and a URI with a query or fragment, which no file name has, stays. Scales and Variants are cleared.
func PickImageScale(s ImageSource, ratio float32) ImageSource {
	scales := s.Scales
	s.Scales = 0
	if scales == 0 || s.Variants == nil && (!strings.HasPrefix(s.URI, "asset:") || strings.ContainsAny(s.URI, "?#")) {
		return s
	}
	pick := scales.Pick(ratio)
	if pick == 1 {
		return s
	}
	if uri, ok := s.Variants[pick]; ok {
		s.URI, s.Variants = uri, nil
		return s
	}
	name := strings.LastIndexByte(s.URI, '/') + 1
	if name == 0 {
		name = len("asset:")
	}
	dot := strings.LastIndexByte(s.URI[name:], '.')
	if dot > 0 {
		dot += name
	} else {
		dot = len(s.URI)
	}
	s.URI = s.URI[:dot] + "@" + strconv.FormatFloat(float64(pick), 'g', -1, 32) + "x" + s.URI[dot:]
	return s
}

// resolveMode is m, or def for the zero value.
func resolveMode(m, def ResizeMode) ResizeMode {
	if m == 0 {
		return def
	}
	return m
}
