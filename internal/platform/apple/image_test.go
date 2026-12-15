//go:build darwin

package apple

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/imageload"
	"github.com/nsgo-dev/nsgo/internal/platform/svgdecode"
)

func TestImageSizeReadsTheHeader(t *testing.T) {
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 7, 3)))
	if got, err := imageSize(b.Bytes()); err != nil || got != (driver.Size{Width: 7, Height: 3}) {
		t.Fatalf("PNG size = %v, %v", got, err)
	}
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="20" height="10"/>`)
	if got, err := imageSize(svg); err != nil || got != (driver.Size{Width: 20, Height: 10}) {
		t.Fatalf("SVG size = %v, %v", got, err)
	}
	if _, err := imageSize([]byte("not an image")); err == nil {
		t.Fatal("no error for bytes that are no image")
	}
}

func TestDecodePointsPerPixel(t *testing.T) {
	view := CGSize{Width: 100, Height: 100}
	for _, c := range []struct {
		mode driver.ResizeMode
		w, h float64
		want float64
	}{
		{driver.Center, 400, 200, 0.5}, // a 2x file at its natural size
		{driver.ScaleDown, 400, 200, 0.25},
		{driver.ScaleDown, 100, 50, 0.5},
		{driver.Contain, 400, 200, 0.25},
		{driver.Cover, 400, 200, 0.5},
	} {
		r := request{mode: c.mode, view: view, scale: 2}
		if got := r.pointsPerPixel(c.w, c.h); got != c.want {
			t.Errorf("%v %gx%g: %g points per pixel, want %g", c.mode, c.w, c.h, got, c.want)
		}
	}
}

// An image view shows pixels at once and swaps a new version in place, reporting no loads.
func TestImageViewShowsPixelsInPlace(t *testing.T) {
	host := objc.ID(objc.GetClass("CALayer")).Send(selNew)
	defer host.Send(selRelease)
	iv := NewImageView(host)
	defer iv.Close()
	var events []driver.EventKind
	iv.Dispatch = func(ev driver.Event) { events = append(events, ev.Kind) }
	contents := func() uintptr { return objc.Send[uintptr](iv.picture, sel("contents")) }
	frame := image.NewRGBA(image.Rect(0, 0, 40, 20))
	iv.Configure(&driver.ImageConfig{Source: driver.ImageSource{Pixels: frame, Version: 1}, ResizeMode: driver.Contain})
	iv.Layout(CGSize{Width: 80, Height: 40})
	iv.Start(2)
	first := contents()
	if first == 0 || cgImageGetWidth(first) != 40 || cgImageGetHeight(first) != 20 {
		t.Fatalf("contents = %#x, want a 40 by 20 image at once", first)
	}
	if fit := iv.fitted(); fit.Size.Width != 80 || fit.Size.Height != 40 {
		t.Fatalf("fitted = %+v, want the view filled by a point a pixel", fit)
	}
	iv.Configure(&driver.ImageConfig{Source: driver.ImageSource{Pixels: frame, Version: 2}, ResizeMode: driver.Contain})
	iv.Start(2)
	if next := contents(); next == 0 || next == first {
		t.Fatalf("version 2 shows %#x, want a new image in place of %#x", next, first)
	}
	if len(events) != 0 {
		t.Fatalf("events = %v, want none for pixels", events)
	}
}

func TestCanvasFramesKeepTheLatest(t *testing.T) {
	frame := image.NewRGBA(image.Rect(0, 0, 6, 3))
	src := driver.ImageSource{Pixels: frame}
	im := canvasImage(src, CanvasHost{})
	if im == nil || im.image == 0 || im.points != (driver.Size{Width: 6, Height: 3}) {
		t.Fatalf("image = %+v, want 6 by 3 points at once", im)
	}
	if again := canvasImage(src, CanvasHost{}); again != im {
		t.Fatal("the same copy made a new image")
	}
	runMain()
	// A stream, a new copy each pass, keeps a few.
	for range maxCanvasFrames + 2 {
		canvasImage(driver.ImageSource{Pixels: image.NewRGBA(image.Rect(0, 0, 1, 1))}, CanvasHost{})
		runMain()
	}
	if len(canvasFrames) != maxCanvasFrames {
		t.Fatalf("kept %d frames, want %d", len(canvasFrames), maxCanvasFrames)
	}
	// Passes that draw more copies than that keep them all, making none anew (#2743).
	frames := make([]*image.RGBA, 3*maxCanvasFrames)
	images := make([]*loadedImage, len(frames))
	for i := range frames {
		frames[i] = image.NewRGBA(image.Rect(0, 0, 2, 2))
	}
	for pass := range 3 {
		for i, p := range frames {
			im := canvasImage(driver.ImageSource{Pixels: p}, CanvasHost{})
			if pass == 0 {
				images[i] = im
			} else if im != images[i] {
				t.Fatalf("pass %d made copy %d anew", pass, i)
			}
		}
		runMain()
	}
	// A pass that draws them no more lets them go, down to the bounds.
	canvasImage(driver.ImageSource{Pixels: image.NewRGBA(image.Rect(0, 0, 1, 1))}, CanvasHost{})
	runMain()
	if len(canvasFrames) != maxCanvasFrames {
		t.Fatalf("kept %d frames after they were drawn no more, want %d", len(canvasFrames), maxCanvasFrames)
	}
	// Frames over half the pixel budget each keep only the latest.
	for range 3 {
		canvasImage(driver.ImageSource{Pixels: image.NewRGBA(image.Rect(0, 0, 2048, 2049))}, CanvasHost{})
		runMain()
	}
	if len(canvasFrames) != 1 || canvasFramePixels != 2048*2049 {
		t.Fatalf("kept %d frames of %d pixels, want the latest alone", len(canvasFrames), canvasFramePixels)
	}
}

func TestCanvasFrameCacheHitZeroAllocs(t *testing.T) {
	runMain()
	savedFrames := canvasFrames
	savedPixels := canvasFramePixels
	savedUse := canvasImageUse
	savedPass := canvasPass
	savedLastPass := canvasLastPass
	savedPosted := canvasPassPosted
	canvasFrames = nil
	canvasFramePixels = 0
	canvasPassPosted = false
	t.Cleanup(func() {
		runMain()
		for _, f := range canvasFrames {
			f.image.release()
		}
		canvasFrames = savedFrames
		canvasFramePixels = savedPixels
		canvasImageUse = savedUse
		canvasPass = savedPass
		canvasLastPass = savedLastPass
		canvasPassPosted = savedPosted
	})

	frames := make([]*image.RGBA, 4)
	srcs := make([]driver.ImageSource, len(frames))
	for i := range frames {
		frames[i] = image.NewRGBA(image.Rect(0, 0, 4, 4))
		frames[i].SetRGBA(0, 0, color.RGBA{R: uint8(40 * (i + 1)), A: 255})
		srcs[i] = driver.ImageSource{Pixels: frames[i]}
	}

	// Draw the pixel images on a canvas over several passes and verify their cached images stay alive.
	ctx, _ := bitmap(4, 4)
	defer Release(ctx)
	d := &driver.Drawing{}
	for _, src := range srcs {
		d.DrawImageIn(src, 0, 0, 4, 4)
	}
	var cached [4]*loadedImage
	for pass := range 3 {
		Play(ctx, d, d.Ops, CanvasHost{Ratio: 1})
		if len(canvasFrames) != len(frames) {
			t.Fatalf("pass %d: len(canvasFrames) = %d, want %d", pass, len(canvasFrames), len(frames))
		}
		for i, f := range canvasFrames {
			if f.pixels != frames[i] {
				t.Fatalf("pass %d: slot %d holds wrong pixels", pass, i)
			}
			if pass == 0 {
				cached[i] = f.image
			} else if f.image != cached[i] {
				t.Fatalf("pass %d: frame %d created a new image", pass, i)
			}
		}
		runMain()
	}

	assertOrder := func(want ...int) {
		t.Helper()
		if len(canvasFrames) != len(want) {
			t.Fatalf("len(canvasFrames) = %d, want %d", len(canvasFrames), len(want))
		}
		for i, idx := range want {
			if canvasFrames[i].pixels != frames[idx] {
				t.Fatalf("slot %d = frame %p, want frames[%d] (%p)", i, canvasFrames[i].pixels, idx, frames[idx])
			}
		}
	}

	// Hits at the front, middle, and end preserve least-recently-drawn order and advance used.
	if im := canvasFrame(srcs[0]); im != cached[0] {
		t.Fatal("front hit returned a new image")
	}
	assertOrder(1, 2, 3, 0)

	if im := canvasFrame(srcs[2]); im != cached[2] {
		t.Fatal("middle hit returned a new image")
	}
	assertOrder(1, 3, 0, 2)

	prevUsed := canvasFrames[3].used
	if im := canvasFrame(srcs[2]); im != cached[2] {
		t.Fatal("tail hit returned a new image")
	}
	assertOrder(1, 3, 0, 2)
	if canvasFrames[3].used <= prevUsed {
		t.Fatalf("tail hit did not advance used: %d <= %d", canvasFrames[3].used, prevUsed)
	}

	// Repeated hits across cached frames rotate in place with zero allocations.
	order := [4]driver.ImageSource{srcs[1], srcs[3], srcs[0], srcs[2]}
	expected := [4]*loadedImage{cached[1], cached[3], cached[0], cached[2]}
	allocs := testing.AllocsPerRun(100, func() {
		for i := range order {
			if canvasFrame(order[i]) != expected[i] {
				t.Fatal("canvasFrame hit returned unexpected image")
			}
		}
	})
	if allocs != 0 {
		t.Fatalf("canvasFrame cache hits allocated %.2f times per pass, want 0", allocs)
	}
	assertOrder(1, 3, 0, 2)
	runMain()

	// Eviction drops the least-recently-drawn frame (frames[1]) first once two passes have elapsed.
	for range maxCanvasFrames - len(frames) {
		canvasFrame(driver.ImageSource{Pixels: image.NewRGBA(image.Rect(0, 0, 2, 2))})
	}
	runMain()
	canvasFrame(driver.ImageSource{Pixels: image.NewRGBA(image.Rect(0, 0, 2, 2))})
	for _, f := range canvasFrames {
		if f.pixels == frames[1] {
			t.Fatal("least-recently-drawn frame was not evicted first")
		}
	}
	if canvasFrames[0].pixels != frames[3] {
		t.Fatal("oldest remaining frame is not frames[3]")
	}
}

// BenchmarkCanvasFramesPerPass draws twice as many pixel copies a pass as maxCanvasFrames, a HUD's icons and a ground, as a game does each frame (#2743).
func BenchmarkCanvasFramesPerPass(b *testing.B) {
	frames := make([]*image.RGBA, 2*maxCanvasFrames)
	for i := range frames {
		frames[i] = image.NewRGBA(image.Rect(0, 0, 256, 256))
	}
	frames[0] = image.NewRGBA(image.Rect(0, 0, 1200, 880))
	for b.Loop() {
		for _, p := range frames {
			canvasImage(driver.ImageSource{Pixels: p}, CanvasHost{})
		}
		runMain()
	}
}

func makeTestCGImage(t testing.TB, w, h int) decoded {
	t.Helper()
	pix := make([]byte, w*h*4)
	for i := 0; i < len(pix); i += 4 {
		pix[i] = 0x40
		pix[i+1] = 0x80
		pix[i+2] = 0xc0
		pix[i+3] = 0xff
	}
	cg := rgbaImage(pix, w, h)
	if cg == 0 {
		t.Fatalf("rgbaImage(%d, %d) returned 0", w, h)
	}
	return decoded{
		image:  cg,
		width:  float64(w),
		height: float64(h),
		scale:  1,
		points: pointsOf(float64(w), float64(h), 1),
	}
}

func TestMakeDecodedKey(t *testing.T) {
	baseReq := request{
		mode:  driver.Contain,
		view:  CGSize{Width: 200, Height: 120},
		ratio: 2,
	}
	src := driver.ImageSource{URI: "asset:/photo.jpg", Version: 1}

	if _, ok := makeDecodedKey(driver.ImageSource{}, baseReq); ok {
		t.Fatal("empty URI should not produce a cache key")
	}
	if _, ok := makeDecodedKey(driver.ImageSource{URI: "a.png", Data: []byte{1}}, baseReq); ok {
		t.Fatal("mixed URI and Data should not produce a cache key")
	}
	if _, ok := makeDecodedKey(driver.ImageSource{URI: "a.png", Pixels: image.NewRGBA(image.Rect(0, 0, 1, 1))}, baseReq); ok {
		t.Fatal("Pixels source should not produce a cache key")
	}
	checked := src
	driver.SetImageSourceCheck(&checked, func(string) error { return nil })
	if _, ok := makeDecodedKey(checked, baseReq); ok {
		t.Fatal("restricted ImageSourceCheck source must not bypass checks via cache")
	}
	blurReq := baseReq
	blurReq.blur = 4
	if _, ok := makeDecodedKey(src, blurReq); ok {
		t.Fatal("blurred requests should not be cached")
	}

	kContain, ok := makeDecodedKey(src, baseReq)
	if !ok {
		t.Fatal("expected valid key for URI source")
	}
	coverReq := baseReq
	coverReq.mode = driver.Cover
	kCover, _ := makeDecodedKey(src, coverReq)
	if kContain == kCover {
		t.Fatal("Contain and Cover must not collide in decoded cache")
	}

	v2 := src
	v2.Version = 2
	kV2, _ := makeDecodedKey(v2, baseReq)
	if kContain == kV2 {
		t.Fatal("different Version values must not collide in decoded cache")
	}

	near1 := request{mode: driver.Contain, view: CGSize{Width: 100, Height: 100}, ratio: 2, sampling: driver.ImageSamplingNearest}
	near2 := request{mode: driver.Cover, view: CGSize{Width: 400, Height: 200}, ratio: 1, sampling: driver.ImageSamplingNearest}
	kn1, _ := makeDecodedKey(src, near1)
	kn2, _ := makeDecodedKey(src, near2)
	if kn1 != kn2 {
		t.Fatalf("nearest sampling should share full-size decode key: %+v vs %+v", kn1, kn2)
	}

	stillReq := baseReq
	stillReq.still = true
	kStill, ok := makeDecodedKey(src, stillReq)
	if !ok {
		t.Fatal("expected valid key for still URI source")
	}
	if kContain == kStill {
		t.Fatal("still and animated requests must not collide in decoded cache")
	}
	nearStill := near1
	nearStill.still = true
	knStill, ok := makeDecodedKey(src, nearStill)
	if !ok {
		t.Fatal("expected valid key for nearest still URI source")
	}
	if kn1 == knStill {
		t.Fatal("nearest still and animated requests must not collide in decoded cache")
	}
}

func TestDecodedImageCacheLRUEvictionAndLimit(t *testing.T) {
	c := newDecodedImageCache(4096)
	defer c.clear()

	k := func(name string) decodedCacheKey { return decodedCacheKey{uri: name} }

	big := makeTestCGImage(t, 32, 32)
	c.put(k("big"), big)
	big.release()
	if _, ok := c.get(k("big")); ok {
		t.Fatal("entry larger than limit/4 should not be cached")
	}

	anim := makeTestCGImage(t, 16, 16)
	anim.frames = []uintptr{anim.image, Retain(anim.image)}
	c.put(k("anim"), anim)
	anim.release()
	if _, ok := c.get(k("anim")); ok {
		t.Fatal("animated image should not be cached")
	}

	for _, name := range []string{"a", "b", "c", "d"} {
		d := makeTestCGImage(t, 16, 16)
		c.put(k(name), d)
		d.release()
	}
	if hit, ok := c.get(k("a")); !ok {
		t.Fatal("expected hit for a")
	} else {
		hit.release()
	}

	e := makeTestCGImage(t, 16, 16)
	c.put(k("e"), e)
	e.release()

	if _, ok := c.get(k("b")); ok {
		t.Fatal("expected b to be evicted as LRU")
	}
	if hit, ok := c.get(k("a")); !ok {
		t.Fatal("expected a to remain cached after touch")
	} else {
		hit.release()
	}

	c.setLimit(0)
	if len(c.entries) != 0 || c.bytes != 0 {
		t.Fatalf("after setLimit(0): entries=%d bytes=%d, want 0/0", len(c.entries), c.bytes)
	}
	f := makeTestCGImage(t, 16, 16)
	c.put(k("f"), f)
	f.release()
	if _, ok := c.get(k("f")); ok {
		t.Fatal("cache with limit 0 must not store entries")
	}
}

func TestImageViewDecodedCacheHitAndEvents(t *testing.T) {
	testDecodedCacheHit(t, driver.ImageSource{URI: "asset:/cached-sample.png"})
	testDecodedCacheHit(t, driver.ImageSource{Data: []byte{1, 2, 3}})
}

func testDecodedCacheHit(t *testing.T, src driver.ImageSource) {
	savedLimit := decodedCache.limit
	SetImageCacheLimit(driver.DefaultImageCacheLimit)
	decodedCache.clear()
	defer func() {
		decodedCache.clear()
		SetImageCacheLimit(savedLimit)
	}()

	req := request{mode: driver.Contain, view: CGSize{Width: 64, Height: 32}, ratio: 2, scale: 1}
	key, ok := makeDecodedKey(src, req)
	if !ok {
		t.Fatal("expected cache key")
	}
	if len(src.Data) > 0 {
		other, ok := makeDecodedKey(driver.ImageSource{Data: []byte{1, 2, 4}}, req)
		if !ok || other == key {
			t.Fatal("different inline images share a key")
		}
		src.Data = append([]byte(nil), src.Data...)
	}
	d := makeTestCGImage(t, 64, 32)
	decodedCache.put(key, d)
	d.release()

	host := objc.ID(objc.GetClass("CALayer")).Send(selNew)
	defer host.Send(selRelease)
	iv := NewImageView(host)
	defer iv.Close()

	var events []driver.EventKind
	iv.Dispatch = func(ev driver.Event) { events = append(events, ev.Kind) }

	iv.Configure(&driver.ImageConfig{Source: src, ResizeMode: driver.Contain})
	iv.Layout(CGSize{Width: 64, Height: 32})
	iv.Start(2)

	contents := objc.Send[uintptr](iv.picture, sel("contents"))
	if contents == 0 {
		t.Fatal("expected synchronous CGImage contents on cache hit")
	}
	if len(events) != 1 || events[0] != driver.EventLoadStart {
		t.Fatalf("sync events = %v, want [EventLoadStart]", events)
	}
	runMain()
	if len(events) != 3 || events[1] != driver.EventLoad || events[2] != driver.EventLoadEnd {
		t.Fatalf("events after runMain = %v, want [LoadStart Load LoadEnd]", events)
	}

	SetImageCacheLimit(0)
	if _, ok := decodedCache.get(key); ok {
		t.Fatal("SetImageCacheLimit(0) should evict decodedCache entries")
	}
}

func makeAnimatedGIF(t *testing.T, w, h, frames int) []byte {
	t.Helper()
	pal := color.Palette{
		color.RGBA{R: 255, G: 0, B: 0, A: 255},
		color.RGBA{R: 0, G: 255, B: 0, A: 255},
	}
	g := &gif.GIF{
		Config: image.Config{ColorModel: pal, Width: w, Height: h},
	}
	base := image.NewPaletted(image.Rect(0, 0, w, h), pal)
	for i := range frames {
		m := base
		if i > 0 {
			m = image.NewPaletted(image.Rect(i%w, 0, i%w+1, 1), pal)
			m.SetColorIndex(i%w, 0, uint8(i%len(pal)))
		}
		g.Image = append(g.Image, m)
		g.Delay = append(g.Delay, 5)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatalf("gif.EncodeAll(%dx%d, %d frames): %v", w, h, frames, err)
	}
	return buf.Bytes()
}

func TestAnimatedFrameLimit(t *testing.T) {
	for _, c := range []struct {
		name         string
		frames, w, h int
		budget       int64
		want         int
	}{
		{"zero frames", 0, 100, 100, maxAnimationBytes, 0},
		{"single frame", 1, 100, 100, maxAnimationBytes, 1},
		{"non-positive budget", 4, 100, 100, 0, 1},
		{"non-positive width", 4, 0, 100, maxAnimationBytes, 1},
		{"non-positive height", 4, 100, 0, maxAnimationBytes, 1},
		{"small animation fits", 10, 100, 100, maxAnimationBytes, 10},
		{"exact 48 MiB boundary fits", 12, 1024, 1024, maxAnimationBytes, 12},
		{"one frame over 48 MiB falls back to still", 13, 1024, 1024, maxAnimationBytes, 1},
		{"2000x2000 3 frames fits", 3, 2000, 2000, maxAnimationBytes, 3},
		{"2000x2000 4 frames falls back to still", 4, 2000, 2000, maxAnimationBytes, 1},
		{"single oversized frame falls back to still", 2, 4000, 4000, maxAnimationBytes, 1},
		{"overflow dimensions fall back to still", 2, 1 << 30, 1 << 30, maxAnimationBytes, 1},
	} {
		if got := animatedFrameLimit(c.frames, c.w, c.h, c.budget); got != c.want {
			t.Errorf("%s: animatedFrameLimit(%d, %d, %d, %d) = %d, want %d",
				c.name, c.frames, c.w, c.h, c.budget, got, c.want)
		}
	}
}

func TestDecodeAnimatedFrameMemoryCap(t *testing.T) {
	ctx := context.Background()
	fullReq := request{scale: 1, ratio: 1}

	t.Run("within budget keeps all frames", func(t *testing.T) {
		data := makeAnimatedGIF(t, 64, 64, 4)
		d, err := decode(ctx, data, fullReq)
		if err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		defer d.release()
		if d.image == 0 {
			t.Fatal("d.image = 0, want decoded first frame")
		}
		if len(d.frames) != 4 {
			t.Fatalf("len(d.frames) = %d, want 4", len(d.frames))
		}
		if len(d.frames) != len(d.delays) {
			t.Fatalf("len(d.frames) = %d != len(d.delays) = %d", len(d.frames), len(d.delays))
		}
		if d.frames[0] != d.image {
			t.Fatal("d.frames[0] != d.image")
		}
		for i, f := range d.frames {
			if f == 0 {
				t.Fatalf("d.frames[%d] = 0", i)
			}
		}
		totalBytes := int64(len(d.frames)) * int64(cgImageGetWidth(d.image)) * int64(cgImageGetHeight(d.image)) * 4
		if totalBytes > maxAnimationBytes {
			t.Fatalf("total decoded bytes %d exceeds maxAnimationBytes %d", totalBytes, maxAnimationBytes)
		}

		// 3 frames of 2000x2000 = 48,000,000 bytes <= 48 MiB (50,331,648 bytes): all 3 frames decode.
		nearCap := makeAnimatedGIF(t, 2000, 2000, 3)
		dNear, err := decode(ctx, nearCap, fullReq)
		if err != nil {
			t.Fatalf("near-cap decode failed: %v", err)
		}
		defer dNear.release()
		if len(dNear.frames) != 3 || len(dNear.delays) != 3 {
			t.Fatalf("near-cap decode got %d frames and %d delays, want 3/3", len(dNear.frames), len(dNear.delays))
		}
	})

	t.Run("exceeding budget degrades cleanly to still frame", func(t *testing.T) {
		// 4 frames of 2000x2000 = 64,000,000 bytes > 48 MiB (50,331,648 bytes).
		data := makeAnimatedGIF(t, 2000, 2000, 4)
		d, err := decode(ctx, data, fullReq)
		if err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		defer d.release()
		if d.image == 0 {
			t.Fatal("d.image = 0, want decoded first still frame")
		}
		if len(d.frames) != 0 || len(d.delays) != 0 {
			t.Fatalf("got %d frames and %d delays, want 0/0 (single still frame fallback)", len(d.frames), len(d.delays))
		}
		if cgImageGetWidth(d.image) != 2000 || cgImageGetHeight(d.image) != 2000 {
			t.Fatalf("decoded size = %dx%d, want 2000x2000", cgImageGetWidth(d.image), cgImageGetHeight(d.image))
		}

		// Downscaled via request.limit so all 4 frames fit within 48 MiB.
		scaled, err := decode(ctx, data, request{scale: 1, ratio: 1, limit: 200})
		if err != nil {
			t.Fatalf("scaled decode failed: %v", err)
		}
		defer scaled.release()
		if len(scaled.frames) != 4 || len(scaled.delays) != 4 {
			t.Fatalf("scaled decode got %d frames and %d delays, want 4/4", len(scaled.frames), len(scaled.delays))
		}
	})

	t.Run("oversized single frame degrades cleanly to still frame", func(t *testing.T) {
		// Single frame of 4000x4000 = 64,000,000 bytes > 48 MiB budget.
		data := makeAnimatedGIF(t, 4000, 4000, 2)
		d, err := decode(ctx, data, fullReq)
		if err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		defer d.release()
		if d.image == 0 {
			t.Fatal("d.image = 0, want decoded first still frame")
		}
		if len(d.frames) != 0 || len(d.delays) != 0 {
			t.Fatalf("got %d frames and %d delays, want 0/0 (single still frame fallback)", len(d.frames), len(d.delays))
		}
		if cgImageGetWidth(d.image) != 4000 || cgImageGetHeight(d.image) != 4000 {
			t.Fatalf("decoded size = %dx%d, want 4000x4000", cgImageGetWidth(d.image), cgImageGetHeight(d.image))
		}
	})
}

func makeValidOversizedPNG(t *testing.T, w, h uint32) []byte {
	t.Helper()
	writeChunk := func(dst *bytes.Buffer, typ string, payload []byte) {
		var hdr [8]byte
		binary.BigEndian.PutUint32(hdr[:4], uint32(len(payload)))
		copy(hdr[4:8], typ)
		dst.Write(hdr[:])
		dst.Write(payload)
		crc := crc32.NewIEEE()
		_, _ = crc.Write(hdr[4:8])
		_, _ = crc.Write(payload)
		var sum [4]byte
		binary.BigEndian.PutUint32(sum[:], crc.Sum32())
		dst.Write(sum[:])
	}
	var ihdr [13]byte
	binary.BigEndian.PutUint32(ihdr[0:4], w)
	binary.BigEndian.PutUint32(ihdr[4:8], h)
	ihdr[8] = 1 // 1-bit grayscale

	var idat bytes.Buffer
	zw, err := zlib.NewWriterLevel(&idat, zlib.BestSpeed)
	if err != nil {
		t.Fatal(err)
	}
	row := make([]byte, 1+(w+7)/8)
	for range h {
		if _, err := zw.Write(row); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	out.Write([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})
	writeChunk(&out, "IHDR", ihdr[:])
	writeChunk(&out, "IDAT", idat.Bytes())
	writeChunk(&out, "IEND", nil)
	return out.Bytes()
}

func makeOversizedGIF(w, h uint16) []byte {
	return []byte{
		'G', 'I', 'F', '8', '9', 'a',
		byte(w), byte(w >> 8),
		byte(h), byte(h >> 8),
		0x80, 0, 0,
		0, 0, 0, 255, 255, 255,
		0x2c, 0, 0, 0, 0,
		byte(w), byte(w >> 8),
		byte(h), byte(h >> 8),
		0, 0x02, 0x02, 0x4c, 0x01, 0x00, 0x3b,
	}
}

func TestCheckBitmapSizeAndAnimatedFramesFit(t *testing.T) {
	if err := checkBitmapSize(8192, 8192); err != nil {
		t.Fatalf("8192x8192 rejected: %v", err)
	}
	for _, tc := range []struct {
		name      string
		w, h      float64
		wantLarge bool
	}{
		{"one row over maxBitmapPixels", 8192, 8193, true},
		{"65535x65535", 65535, 65535, true},
		{"huge float overflow", 1e200, 1e200, true},
		{"zero width", 0, 10, false},
		{"negative height", 10, -1, false},
		{"NaN width", math.NaN(), 10, false},
		{"Inf height", 10, math.Inf(1), false},
	} {
		err := checkBitmapSize(tc.w, tc.h)
		if err == nil {
			t.Errorf("%s: expected error, got nil", tc.name)
			continue
		}
		if tc.wantLarge && !errors.Is(err, svgdecode.ErrTooLarge) {
			t.Errorf("%s: err = %v, want ErrTooLarge", tc.name, err)
		}
	}

	if !animatedFramesFit(4, 64, 64, 0) {
		t.Error("4 frames of 64x64 should fit")
	}
	if animatedFramesFit(2, 65535, 65535, 0) {
		t.Error("65535x65535 animated frame must be rejected when unbounded")
	}
	if animatedFramesFit(4, 2000, 2000, 0) {
		t.Error("4 frames of 2000x2000 exceed 48 MiB budget")
	}
	if !animatedFramesFit(4, 2000, 2000, 200) {
		t.Error("4 frames of 2000x2000 downscaled to 200px should fit")
	}
}

func TestDecodeRejectsOversizedBitmapWhenMaxPixelsZero(t *testing.T) {
	ctx := context.Background()
	hugePNG := makeValidOversizedPNG(t, 9000, 9000)

	requests := []struct {
		name string
		req  request
	}{
		{"still request (LoadStillImage / DecodeStillRGBA)", request{scale: 1, ratio: 1, still: true}},
		{"pre-layout request (0x0 view)", request{scale: 1, ratio: 1}},
		{"nearest sampling (forces maxPixels == 0)", request{scale: 1, ratio: 1, view: CGSize{Width: 100, Height: 100}, sampling: driver.ImageSamplingNearest}},
		{"oversized limit (> maxBitmapPixels)", request{scale: 1, ratio: 1, limit: 8500}},
	}
	for _, rCase := range requests {
		t.Run("9000x9000 PNG/"+rCase.name, func(t *testing.T) {
			d, err := decode(ctx, hugePNG, rCase.req)
			if err == nil {
				d.release()
				t.Fatalf("expected ErrTooLarge, got decoded %gx%g", d.width, d.height)
			}
			if !errors.Is(err, svgdecode.ErrTooLarge) {
				t.Fatalf("err = %v, want ErrTooLarge", err)
			}
		})
	}

	// A malformed 35-byte 65535x65535 GIF must also be rejected before
	// CoreGraphics decodes it (ImageIO either reports 65535x65535 -> ErrTooLarge
	// or omits pixel dimensions -> rejected as having no pixels).
	if d, err := decode(ctx, makeOversizedGIF(65535, 65535), request{scale: 1, ratio: 1, still: true}); err == nil {
		d.release()
		t.Fatal("malformed 65535x65535 GIF decoded without error")
	}

	if cg, _ := LoadStillImage(ctx, driver.ImageSource{Data: hugePNG}); cg != 0 {
		Release(cg)
		t.Fatal("LoadStillImage decoded oversized PNG")
	}
	if _, err := DecodeStillRGBA(hugePNG, 0, 1); !errors.Is(err, svgdecode.ErrTooLarge) {
		t.Fatalf("DecodeStillRGBA(hugePNG) err = %v, want ErrTooLarge", err)
	}

	// Downscaling via request.limit keeps the decoded bitmap within maxBitmapPixels.
	scaled, err := decode(ctx, hugePNG, request{scale: 1, ratio: 1, still: true, limit: 100})
	if err != nil {
		t.Fatalf("bounded decode of 9000x9000 PNG failed: %v", err)
	}
	defer scaled.release()
	if cgImageGetWidth(scaled.image) != 100 || cgImageGetHeight(scaled.image) != 100 {
		t.Fatalf("bounded decode size = %dx%d, want 100x100", cgImageGetWidth(scaled.image), cgImageGetHeight(scaled.image))
	}
}

func BenchmarkDecodedImageCacheHitVsDecode(b *testing.B) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1200, 800))); err != nil {
		b.Fatal(err)
	}
	data := buf.Bytes()
	src := driver.ImageSource{URI: "asset:/bench-photo.png"}
	req := request{mode: driver.Cover, view: CGSize{Width: 300, Height: 200}, ratio: 2, scale: 1}
	key, ok := makeDecodedKey(src, req)
	if !ok {
		b.Fatal("expected cache key")
	}

	b.Run("ImageIODecode", func(b *testing.B) {
		ctx := b.Context()
		b.ResetTimer()
		for b.Loop() {
			d, err := decode(ctx, data, req)
			if err != nil {
				b.Fatal(err)
			}
			d.release()
		}
	})

	b.Run("DecodedCacheHit", func(b *testing.B) {
		c := newDecodedImageCache(driver.DefaultImageCacheLimit)
		defer c.clear()
		d, err := decode(b.Context(), data, req)
		if err != nil {
			b.Fatal(err)
		}
		c.put(key, d)
		d.release()
		b.ResetTimer()
		for b.Loop() {
			hit, ok := c.get(key)
			if !ok {
				b.Fatal("cache miss")
			}
			hit.release()
		}
	})
}

// BenchmarkImageViewRecycleHotReload measures end-to-end ImageView slot recycling
// across 16 distinct 1200x800 JPEGs (300x200@2x Cover) with warm imageload bytes.
func BenchmarkImageViewRecycleHotReload(b *testing.B) {
	savedLimit := decodedCache.limit
	SetImageCacheLimit(driver.DefaultImageCacheLimit)
	decodedCache.clear()
	defer func() {
		decodedCache.clear()
		SetImageCacheLimit(savedLimit)
	}()

	const nImages = 16
	srcs := make([]driver.ImageSource, nImages)
	for i := range nImages {
		img := image.NewRGBA(image.Rect(0, 0, 1200, 800))
		for y := range 800 {
			for x := range 1200 {
				img.SetRGBA(x, y, color.RGBA{
					R: uint8((x + i*17) & 0xff),
					G: uint8((y + i*31) & 0xff),
					B: uint8(((x ^ y) + i*53) & 0xff),
					A: 255,
				})
			}
		}
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
			b.Fatal(err)
		}
		uri := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
		srcs[i] = driver.ImageSource{URI: uri}
		if _, err := imageload.Load(b.Context(), srcs[i], nil); err != nil {
			b.Fatal(err)
		}
	}

	host := objc.ID(objc.GetClass("CALayer")).Send(selNew)
	defer host.Send(selRelease)
	iv := NewImageView(host)
	defer iv.Close()

	loaded := false
	iv.Dispatch = func(ev driver.Event) {
		if ev.Kind == driver.EventLoadEnd {
			loaded = true
		}
	}
	iv.Layout(CGSize{Width: 300, Height: 200})

	for _, src := range srcs {
		loaded = false
		iv.Configure(&driver.ImageConfig{Source: src, ResizeMode: driver.Cover})
		iv.Start(2)
		for !loaded {
			runMain()
			if !loaded {
				time.Sleep(50 * time.Microsecond)
			}
		}
	}

	var blankFlashes int64
	b.ResetTimer()
	for i := 0; b.Loop(); i++ {
		loaded = false
		iv.Configure(&driver.ImageConfig{Source: srcs[i%nImages], ResizeMode: driver.Cover})
		iv.Start(2)
		if objc.Send[uintptr](iv.picture, sel("contents")) == 0 {
			blankFlashes++
		}
		for !loaded {
			runMain()
			if !loaded {
				time.Sleep(50 * time.Microsecond)
			}
		}
	}
	b.StopTimer()
	b.ReportMetric(float64(blankFlashes)/float64(b.N), "blank-flashes/op")
}

func TestFrameAnimStateSync(t *testing.T) {
	const (
		layerA objc.ID = 0x1001
		layerB objc.ID = 0x1002
		layerC objc.ID = 0x1003
	)
	var s frameAnimState

	// Idle with animate=false is a no-op.
	if rem, add := s.sync(layerA, 0, false); rem != 0 || add {
		t.Fatalf("idle sync(false) = (%#x, %v), want (0, false)", rem, add)
	}
	// Zero target with animate=true is a no-op.
	if rem, add := s.sync(0, 1, true); rem != 0 || add {
		t.Fatalf("zero target sync(true) = (%#x, %v), want (0, false)", rem, add)
	}
	// First animated attachment adds without removing.
	if rem, add := s.sync(layerA, 1, true); rem != 0 || !add {
		t.Fatalf("first attach = (%#x, %v), want (0, true)", rem, add)
	}
	// Repeated sync for same layer and generation does nothing (Layout/SetStyle/Configure fast path).
	if rem, add := s.sync(layerA, 1, true); rem != 0 || add {
		t.Fatalf("steady-state sync = (%#x, %v), want (0, false)", rem, add)
	}
	// New generation on same layer removes old and adds new.
	if rem, add := s.sync(layerA, 2, true); rem != layerA || !add {
		t.Fatalf("new generation = (%#x, %v), want (%#x, true)", rem, add, layerA)
	}
	// Target layer switch removes from previous layer and adds to new layer.
	if rem, add := s.sync(layerB, 2, true); rem != layerA || !add {
		t.Fatalf("layer switch = (%#x, %v), want (%#x, true)", rem, add, layerA)
	}
	// Disabling animation (e.g. non-zero tint switching target to mask layerC)
	// removes from previously animated layerB, not layerC.
	if rem, add := s.sync(layerC, 2, false); rem != layerB || add {
		t.Fatalf("disable after layerB = (%#x, %v), want (%#x, false)", rem, add, layerB)
	}
	// Subsequent disabled syncs are no-ops.
	if rem, add := s.sync(layerC, 2, false); rem != 0 || add {
		t.Fatalf("repeated disable = (%#x, %v), want (0, false)", rem, add)
	}
	// Re-enabling attaches again without removing.
	if rem, add := s.sync(layerA, 2, true); rem != 0 || !add {
		t.Fatalf("re-enable = (%#x, %v), want (0, true)", rem, add)
	}
	// Teardown removes from the active layer and resets state.
	if rem, add := s.sync(0, 0, false); rem != layerA || add {
		t.Fatalf("teardown = (%#x, %v), want (%#x, false)", rem, add, layerA)
	}
	if rem, add := s.sync(0, 0, false); rem != 0 || add {
		t.Fatalf("second teardown = (%#x, %v), want (0, false)", rem, add)
	}
}

func TestImageViewFrameAnimationStability(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	host := objc.ID(objc.GetClass("CALayer")).Send(selNew)
	defer host.Send(selRelease)
	iv := NewImageView(host)
	defer iv.Close()

	loaded := false
	iv.Dispatch = func(ev driver.Event) {
		if ev.Kind == driver.EventLoadEnd {
			loaded = true
		}
	}
	waitLoad := func() {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !loaded {
			runMain()
			if !loaded {
				if time.Now().After(deadline) {
					t.Fatal("timed out waiting for animated image load")
				}
				time.Sleep(time.Millisecond)
			}
		}
	}
	animOn := func(layer objc.ID) objc.ID {
		if layer == 0 {
			return 0
		}
		return layer.Send(sel("animationForKey:"), NSString(frameAnimationKey))
	}
	frameCount := func(anim objc.ID) int {
		if anim == 0 {
			return 0
		}
		return objc.Send[int](anim.Send(sel("values")), sel("count"))
	}

	gif4 := makeAnimatedGIF(t, 32, 32, 4)
	src1 := driver.ImageSource{Data: gif4}
	loaded = false
	iv.Configure(&driver.ImageConfig{Source: src1, ResizeMode: driver.Contain})
	iv.Layout(CGSize{Width: 64, Height: 64})
	iv.Start(1)
	waitLoad()

	anim1 := animOn(iv.picture)
	if anim1 == 0 {
		t.Fatal("expected nsgoFrames animation on picture layer after loading animated GIF")
	}
	if got := frameCount(anim1); got != 4 {
		t.Fatalf("initial animation frame count = %d, want 4", got)
	}

	// Layout changes must not remove or re-add nsgoFrames.
	iv.Layout(CGSize{Width: 120, Height: 80})
	iv.Layout(CGSize{Width: 64, Height: 64})
	if after := animOn(iv.picture); after != anim1 {
		t.Fatalf("Layout restarted nsgoFrames animation: got %#x, want %#x", after, anim1)
	}

	// SetStyle without toggling tint across zero/non-zero must not restart nsgoFrames.
	iv.SetStyle(&driver.ViewStyle{CornerRadius: 12, ContinuousCorners: true})
	iv.SetStyle(&driver.ViewStyle{CornerRadius: 0})
	if after := animOn(iv.picture); after != anim1 {
		t.Fatalf("SetStyle (tint == 0) restarted nsgoFrames animation: got %#x, want %#x", after, anim1)
	}

	// Configure with the same source must not remove or re-add nsgoFrames.
	iv.Configure(&driver.ImageConfig{Source: src1, ResizeMode: driver.Cover})
	iv.Configure(&driver.ImageConfig{Source: src1, ResizeMode: driver.Contain, Position: driver.ObjectPosition{X: driver.PositionAxis{FromEnd: true}}})
	iv.Start(1)
	if after := animOn(iv.picture); after != anim1 {
		t.Fatalf("Configure (same source) restarted nsgoFrames animation: got %#x, want %#x", after, anim1)
	}

	// Applying a non-zero tint must remove nsgoFrames from picture and not attach it to mask.
	iv.SetStyle(&driver.ViewStyle{TintColor: driver.RGBA(0xff0000, 1)})
	if got := animOn(iv.picture); got != 0 {
		t.Fatalf("non-zero tint left nsgoFrames attached to picture: %#x", got)
	}
	if iv.mask == 0 {
		t.Fatal("expected mask layer when non-zero tint is active")
	}
	if got := animOn(iv.mask); got != 0 {
		t.Fatalf("non-zero tint attached nsgoFrames to mask: %#x", got)
	}

	// Changing between non-zero tints and laying out keeps nsgoFrames absent.
	iv.SetStyle(&driver.ViewStyle{TintColor: driver.RGBA(0x0000ff, 1)})
	iv.Layout(CGSize{Width: 80, Height: 80})
	if animOn(iv.picture) != 0 || animOn(iv.mask) != 0 {
		t.Fatal("non-zero tint update unexpectedly attached nsgoFrames")
	}

	// Clearing tint back to 0 re-attaches nsgoFrames, and subsequent Layout keeps it stable.
	iv.SetStyle(&driver.ViewStyle{TintColor: 0})
	animRestored := animOn(iv.picture)
	if animRestored == 0 {
		t.Fatal("clearing tint did not restore nsgoFrames animation")
	}
	if got := frameCount(animRestored); got != 4 {
		t.Fatalf("restored animation frame count = %d, want 4", got)
	}
	iv.Layout(CGSize{Width: 96, Height: 96})
	if after := animOn(iv.picture); after != animRestored {
		t.Fatalf("Layout after restoring tint restarted nsgoFrames: got %#x, want %#x", after, animRestored)
	}

	// Replacing with a new animated source replaces nsgoFrames with the new animation.
	gif6 := makeAnimatedGIF(t, 32, 32, 6)
	src2 := driver.ImageSource{Data: gif6}
	loaded = false
	iv.Configure(&driver.ImageConfig{Source: src2, ResizeMode: driver.Contain})
	iv.Start(1)
	waitLoad()
	anim2 := animOn(iv.picture)
	if anim2 == 0 || anim2 == animRestored {
		t.Fatalf("new animated source did not replace nsgoFrames: got %#x (prev %#x)", anim2, animRestored)
	}
	if got := frameCount(anim2); got != 6 {
		t.Fatalf("new animated source frame count = %d, want 6", got)
	}

	// Direct swap between two decoded animated images (e.g. quiet redecode) replaces nsgoFrames.
	gif3 := makeAnimatedGIF(t, 32, 32, 3)
	d3, err := decode(context.Background(), gif3, request{scale: 1, ratio: 1})
	if err != nil {
		t.Fatalf("decode(gif3): %v", err)
	}
	iv.show(d3, true, 0)
	anim3 := animOn(iv.picture)
	if anim3 == 0 || anim3 == anim2 {
		t.Fatalf("direct animated swap did not replace nsgoFrames: got %#x (prev %#x)", anim3, anim2)
	}
	if got := frameCount(anim3); got != 3 {
		t.Fatalf("direct swap frame count = %d, want 3", got)
	}

	// Replacing with a still image removes nsgoFrames.
	still := image.NewRGBA(image.Rect(0, 0, 16, 16))
	iv.Configure(&driver.ImageConfig{Source: driver.ImageSource{Pixels: still}, ResizeMode: driver.Contain})
	iv.Start(1)
	if got := animOn(iv.picture); got != 0 {
		t.Fatalf("still image left nsgoFrames attached: %#x", got)
	}

	// Clearing the image removes nsgoFrames.
	d4, err := decode(context.Background(), gif4, request{scale: 1, ratio: 1})
	if err != nil {
		t.Fatalf("decode(gif4): %v", err)
	}
	iv.show(d4, true, 0)
	if animOn(iv.picture) == 0 {
		t.Fatal("expected nsgoFrames before clear")
	}
	iv.Configure(&driver.ImageConfig{})
	iv.Start(1)
	if got := animOn(iv.picture); got != 0 {
		t.Fatalf("clearing image left nsgoFrames attached: %#x", got)
	}

	// Close removes nsgoFrames on teardown.
	host2 := objc.ID(objc.GetClass("CALayer")).Send(selNew)
	defer host2.Send(selRelease)
	iv2 := NewImageView(host2)
	dClose, err := decode(context.Background(), gif4, request{scale: 1, ratio: 1})
	if err != nil {
		t.Fatalf("decode(gif4) for Close: %v", err)
	}
	iv2.show(dClose, true, 0)
	if animOn(iv2.picture) == 0 {
		t.Fatal("expected nsgoFrames before Close")
	}
	iv2.Close()
	if got := animOn(iv2.picture); got != 0 {
		t.Fatalf("Close left nsgoFrames attached: %#x", got)
	}
}

func TestImageViewStillOptionAndCacheIsolation(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	savedLimit := decodedCache.limit
	decodedCache.clear()
	t.Cleanup(func() {
		decodedCache.setLimit(savedLimit)
		decodedCache.clear()
	})

	animOn := func(layer objc.ID) objc.ID {
		if layer == 0 {
			return 0
		}
		return layer.Send(sel("animationForKey:"), NSString(frameAnimationKey))
	}
	frameCount := func(anim objc.ID) int {
		if anim == 0 {
			return 0
		}
		return objc.Send[int](anim.Send(sel("values")), sel("count"))
	}

	gif4 := makeAnimatedGIF(t, 32, 32, 4)

	host := objc.ID(objc.GetClass("CALayer")).Send(selNew)
	defer host.Send(selRelease)
	iv := NewImageView(host)
	defer iv.Close()

	var loaded bool
	var changed int
	iv.Dispatch = func(ev driver.Event) {
		if ev.Kind == driver.EventLoadEnd {
			loaded = true
		}
	}
	iv.Changed = func() { changed++ }
	waitUntil := func(cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !cond() {
			runMain()
			if !cond() {
				if time.Now().After(deadline) {
					t.Fatal("timed out waiting for image view update")
				}
				time.Sleep(time.Millisecond)
			}
		}
	}

	// Still: true decodes only frame 0 and attaches no nsgoFrames animation.
	src := driver.ImageSource{Data: gif4}
	loaded = false
	iv.Configure(&driver.ImageConfig{Source: src, ResizeMode: driver.Contain, Still: true})
	iv.Layout(CGSize{Width: 64, Height: 64})
	iv.Start(1)
	waitUntil(func() bool { return loaded })
	if iv.image == 0 {
		t.Fatal("expected decoded frame 0 image with Still: true")
	}
	if len(iv.shown.frames) != 0 {
		t.Fatalf("Still: true decoded %d animated frames, want 0", len(iv.shown.frames))
	}
	if got := animOn(iv.picture); got != 0 {
		t.Fatalf("Still: true attached nsgoFrames animation: %#x", got)
	}

	// Toggling Still to false on the same ImageView decodes all 4 frames and animates.
	prevShown := iv.shownID
	iv.Configure(&driver.ImageConfig{Source: src, ResizeMode: driver.Contain, Still: false})
	iv.Start(1)
	waitUntil(func() bool { return iv.shownID != prevShown })
	anim := animOn(iv.picture)
	if anim == 0 {
		t.Fatal("toggling Still to false did not attach nsgoFrames animation")
	}
	if got := frameCount(anim); got != 4 {
		t.Fatalf("animated frame count = %d, want 4", got)
	}

	// Toggling Still back to true removes nsgoFrames and decodes only frame 0.
	prevShown = iv.shownID
	iv.Configure(&driver.ImageConfig{Source: src, ResizeMode: driver.Contain, Still: true})
	iv.Start(1)
	waitUntil(func() bool { return iv.shownID != prevShown })
	if got := animOn(iv.picture); got != 0 {
		t.Fatalf("toggling Still back to true left nsgoFrames attached: %#x", got)
	}
	if len(iv.shown.frames) != 0 {
		t.Fatalf("toggling Still back to true kept %d animated frames, want 0", len(iv.shown.frames))
	}

	// Cache isolation: a Still: true view caching a file URI must not prevent a
	// Still: false view of the exact same URI and size from animating.
	path := filepath.Join(t.TempDir(), "anim.gif")
	if err := os.WriteFile(path, gif4, 0o600); err != nil {
		t.Fatal(err)
	}
	fileSrc := driver.ImageSource{URI: "file://" + path}

	hostStill := objc.ID(objc.GetClass("CALayer")).Send(selNew)
	defer hostStill.Send(selRelease)
	ivStill := NewImageView(hostStill)
	defer ivStill.Close()
	stillDone := false
	ivStill.Dispatch = func(ev driver.Event) {
		if ev.Kind == driver.EventLoadEnd {
			stillDone = true
		}
	}
	ivStill.Configure(&driver.ImageConfig{Source: fileSrc, ResizeMode: driver.Contain, Still: true})
	ivStill.Layout(CGSize{Width: 64, Height: 64})
	ivStill.Start(1)
	waitUntil(func() bool { return stillDone })
	if animOn(ivStill.picture) != 0 {
		t.Fatal("still file view unexpectedly attached nsgoFrames")
	}

	hostAnim := objc.ID(objc.GetClass("CALayer")).Send(selNew)
	defer hostAnim.Send(selRelease)
	ivAnim := NewImageView(hostAnim)
	defer ivAnim.Close()
	animDone := false
	ivAnim.Dispatch = func(ev driver.Event) {
		if ev.Kind == driver.EventLoadEnd {
			animDone = true
		}
	}
	ivAnim.Configure(&driver.ImageConfig{Source: fileSrc, ResizeMode: driver.Contain, Still: false})
	ivAnim.Layout(CGSize{Width: 64, Height: 64})
	ivAnim.Start(1)
	waitUntil(func() bool { return animDone })
	anim2 := animOn(ivAnim.picture)
	if anim2 == 0 {
		t.Fatal("animated view collided with still cache entry and did not animate")
	}
	if got := frameCount(anim2); got != 4 {
		t.Fatalf("animated view frame count = %d, want 4", got)
	}
}

// A view that grows while its larger decode runs, as one zooming does each
// frame, decodes one size at a time, then the size it has once that lands.
func TestImageViewDecodesOneSizeAtATime(t *testing.T) {
	pic := image.NewRGBA(image.Rect(0, 0, 800, 600))
	for i := range pic.Pix {
		pic.Pix[i] = byte(i * 7)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, pic, nil); err != nil {
		t.Fatal(err)
	}
	host := objc.ID(objc.GetClass("CALayer")).Send(selNew)
	defer host.Send(selRelease)
	iv := NewImageView(host)
	defer iv.Close()
	iv.Dispatch = func(driver.Event) {}
	width := func() int {
		if iv.image == 0 {
			return 0
		}
		return cgImageGetWidth(iv.image)
	}
	waitFor := func(want int) {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); width() != want; {
			if time.Now().After(deadline) {
				t.Fatalf("shows %d pixels across, want %d", width(), want)
			}
			runMain()
			time.Sleep(time.Millisecond)
		}
	}

	iv.Configure(&driver.ImageConfig{Source: driver.ImageSource{Data: buf.Bytes()}, ResizeMode: driver.Contain})
	iv.Layout(CGSize{Width: 80, Height: 60})
	iv.Start(1)
	waitFor(80)

	loads := iv.load
	for _, w := range []float64{120, 160, 200, 240} {
		iv.Layout(CGSize{Width: w, Height: w * 3 / 4})
		iv.Start(1)
	}
	if n := iv.load - loads; n != 1 {
		t.Fatalf("%d decodes started as the view grew, want 1", n)
	}
	waitFor(240)
	if n := iv.load - loads; n != 2 {
		t.Fatalf("%d decodes reached the view's size, want 2", n)
	}

	// A source whose decoded pixels stay larger than request.maxPixels (such as
	// an SVG rasterized by cover) must not redecode in a loop once its decode
	// lands at the same view size.
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="200" height="100"><rect width="200" height="100" fill="red"/></svg>`)
	ivSVG := NewImageView(host)
	defer ivSVG.Close()
	ivSVG.Dispatch = func(driver.Event) {}
	ivSVG.Configure(&driver.ImageConfig{Source: driver.ImageSource{Data: svg}, ResizeMode: driver.Contain})
	ivSVG.Layout(CGSize{Width: 100, Height: 50})
	ivSVG.Start(1)
	for deadline := time.Now().Add(10 * time.Second); ivSVG.image == 0; {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for initial SVG decode")
		}
		runMain()
		time.Sleep(time.Millisecond)
	}
	svgLoads := ivSVG.load
	svgShown := ivSVG.shownID
	ivSVG.Layout(CGSize{Width: 102, Height: 51})
	ivSVG.Start(1)
	for deadline := time.Now().Add(10 * time.Second); ivSVG.shownID == svgShown; {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for SVG redecode")
		}
		runMain()
		time.Sleep(time.Millisecond)
	}
	if n := ivSVG.load - svgLoads; n != 1 {
		t.Fatalf("SVG redecode started %d loads at an unchanged size, want 1", n)
	}
	if ivSVG.redecoding {
		t.Fatal("SVG view stayed redecoding after its decode landed at the same size")
	}
}

// A view that knows its screen's space shows decodes converted to it, and
// one that does not shows them in their own.
func TestImageViewDecodesInTheScreensSpace(t *testing.T) {
	ensureHDRColorSpaces()
	ensureAtlas()
	if cgDisplayP3 == 0 {
		t.Skip("no Display P3 color space")
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 64, 48)), nil); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		space uintptr
	}{{"in P3", cgDisplayP3}, {"as decoded", 0}} {
		host := objc.ID(objc.GetClass("CALayer")).Send(selNew)
		iv := NewImageView(host)
		loaded := false
		iv.Dispatch = func(ev driver.Event) { loaded = loaded || ev.Kind == driver.EventLoadEnd }
		iv.Configure(&driver.ImageConfig{Source: driver.ImageSource{Data: buf.Bytes()}, ResizeMode: driver.Contain})
		iv.Layout(CGSize{Width: 64, Height: 48})
		iv.SetScreenSpace(c.space)
		iv.Start(1)
		for deadline := time.Now().Add(10 * time.Second); !loaded; {
			if time.Now().After(deadline) {
				t.Fatalf("%s: never loaded", c.name)
			}
			runMain()
			time.Sleep(time.Millisecond)
		}
		inP3 := cfEqual(cgImageGetColorSpace(iv.image), cgDisplayP3)
		if inP3 != (c.space != 0) {
			t.Errorf("%s: shown in Display P3 = %v", c.name, inP3)
		}
		iv.Close()
		host.Send(selRelease)
	}
}

func TestInSpaceGuardsAndScreenSpaceLifecycle(t *testing.T) {
	ensureHDRColorSpaces()
	ensureAtlas()
	if cgDisplayP3 == 0 {
		t.Skip("no Display P3 color space")
	}
	// Alpha image converts to premultiplied Display P3.
	rgba := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	rgba.SetNRGBA(0, 0, color.NRGBA{R: 200, G: 100, B: 50, A: 128})
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, rgba); err != nil {
		t.Fatal(err)
	}
	d, err := decode(context.Background(), pngBuf.Bytes(), request{ratio: 1, still: true})
	if err != nil {
		t.Fatal(err)
	}
	converted := inSpace(d.image, cgDisplayP3)
	if !cfEqual(cgImageGetColorSpace(converted), cgDisplayP3) {
		Release(converted)
		t.Fatal("alpha PNG was not converted to Display P3")
	}
	if alphaInfo := cgImageGetAlphaInfo(converted) & 0x1f; alphaInfo != 2 {
		Release(converted)
		t.Fatalf("converted alpha info = %d, want 2 (premultipliedFirst)", alphaInfo)
	}
	// Non-RGB target space leaves the image untouched.
	gray := cgColorSpaceCreateWithName(constant(cgLib, "kCGColorSpaceGenericGrayGamma2_2"))
	defer Release(gray)
	if kept := inSpace(converted, gray); kept != converted {
		Release(kept)
		t.Fatal("non-RGB target space should leave image unchanged")
	}
	Release(converted)

	// SetScreenSpace retains until replaced or closed, and ignores calls after Close.
	host := objc.ID(objc.GetClass("CALayer")).Send(selNew)
	defer host.Send(selRelease)
	iv := NewImageView(host)
	iv.SetScreenSpace(cgDisplayP3)
	if iv.space != cgDisplayP3 {
		t.Fatalf("iv.space = %x, want %x", iv.space, cgDisplayP3)
	}
	iv.SetScreenSpace(0)
	if iv.space != 0 {
		t.Fatalf("iv.space after reset = %x, want 0", iv.space)
	}
	iv.SetScreenSpace(cgDisplayP3)
	iv.Close()
	if iv.space != 0 {
		t.Fatalf("iv.space after Close = %x, want 0", iv.space)
	}
	iv.SetScreenSpace(cgDisplayP3)
	if iv.space != 0 {
		t.Fatalf("iv.space after Close + SetScreenSpace = %x, want 0", iv.space)
	}
}
