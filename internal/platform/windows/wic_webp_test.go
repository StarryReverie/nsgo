//go:build windows && !nsgo_noimagedecode

package windows

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/imagedecode"
)

const wicComponentNotFound = 0x88982f50

func readWebPFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "imagedecode", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestWICWebPDecode(t *testing.T) {
	for _, name := range []string{"red-2x2.webp", "blue-half-2x2.webp", "green-half-lossy-16x16.webp"} {
		t.Run(name, func(t *testing.T) {
			data := readWebPFixture(t, name)
			want, err := imagedecode.Decode(data, imagedecode.Options{Layout: imagedecode.BGRA})
			if err != nil {
				t.Fatal(err)
			}
			probe, wicErr := decodeWIC(t.Context(), data, imageDecodeRequest{})
			probe.free()
			if wicErr != nil {
				if errHR(wicErr) != wicComponentNotFound {
					t.Fatal(wicErr)
				}
				t.Logf("checking Go fallback after WIC error: %v", wicErr)
			}
			for _, still := range []bool{false, true} {
				pic, err := decodeImage(t.Context(), data, still)
				if err != nil {
					t.Fatal(err)
				}
				defer pic.free()
				if (pic.native != nil) != (wicErr == nil) {
					t.Fatalf("native pixels = %v, WIC error = %v", pic.native, wicErr)
				}
				if pic.width != want.Width || pic.height != want.Height || pic.size != want.Size || len(pic.frames) != 1 {
					t.Fatalf("WebP picture = %dx%d, size=%+v, frames=%d", pic.width, pic.height, pic.size, len(pic.frames))
				}
				tolerance := 0
				if name == "green-half-lossy-16x16.webp" {
					tolerance = 2
				}
				for i, got := range pic.frames[0].Pix {
					if difference := int(got) - int(want.Frames[0].Pix[i]); difference < -tolerance || difference > tolerance {
						t.Fatalf("BGRA byte %d = %d, want %d within %d", i, got, want.Frames[0].Pix[i], tolerance)
					}
				}
			}
		})
	}
}

func TestWICWebPResize(t *testing.T) {
	data := readWebPFixture(t, "blue-half-2x2.webp")
	probe, err := decodeWIC(t.Context(), data, imageDecodeRequest{})
	if err != nil {
		if errHR(err) != wicComponentNotFound {
			t.Fatal(err)
		}
		t.Skipf("WIC WebP codec unavailable: %v", err)
	}
	probe.free()
	for _, nearest := range []bool{false, true} {
		pic, err := decodeRequestedImage(t.Context(), data, imageDecodeRequest{
			mode: driver.Contain, view: driver.Size{Width: 1, Height: 1}, scale: 1, nearest: nearest})
		if err != nil {
			t.Fatal(err)
		}
		defer pic.free()
		wantSide := 1
		if nearest {
			wantSide = 2
		}
		if pic.native == nil || pic.width != wantSide || pic.height != wantSide || pic.size != (driver.Size{Width: 2, Height: 2}) {
			t.Fatalf("nearest=%v: picture = %dx%d, native=%v, size=%+v", nearest, pic.width, pic.height, pic.native, pic.size)
		}
		for i := 0; i < len(pic.frames[0].Pix); i += 4 {
			if got := pic.frames[0].Pix[i : i+4]; !bytes.Equal(got, []byte{128, 0, 0, 128}) {
				t.Fatalf("resized premultiplied BGRA = %v", got)
			}
		}
	}
}

func TestWICWebPAnimationCanvas(t *testing.T) {
	data := readWebPFixture(t, "animated-8x8.webp")
	// Enlarge the canvas to 12x12 and move the first 8x8 frame to (4,4).
	data[24], data[27] = 11, 11
	frame := bytes.Index(data, []byte("ANMF")) + 8
	data[frame], data[frame+3] = 2, 2
	for _, still := range []bool{false, true} {
		want, err := imagedecode.Decode(data, imagedecode.Options{Layout: imagedecode.BGRA, Still: still})
		if err != nil {
			t.Fatal(err)
		}
		pic, err := decodeImage(t.Context(), data, still)
		if err != nil {
			t.Fatal(err)
		}
		defer pic.free()
		probe, wicErr := decodeWIC(t.Context(), data, imageDecodeRequest{still: still})
		probe.free()
		if wicErr != nil && errHR(wicErr) != wicComponentNotFound {
			t.Fatal(wicErr)
		}
		if (pic.native != nil) != (wicErr == nil) {
			t.Fatalf("native pixels = %v, WIC error = %v", pic.native, wicErr)
		}
		if pic.width != 12 || pic.height != 12 || pic.size != want.Size || pic.plays != want.Plays || len(pic.frames) != len(want.Frames) {
			t.Fatalf("still=%v: animation = %dx%d, native=%v, plays=%d, frames=%d", still, pic.width, pic.height, pic.native, pic.plays, len(pic.frames))
		}
		for i, frame := range pic.frames {
			if !bytes.Equal(frame.Pix, want.Frames[i].Pix) || frame.Delay != want.Frames[i].Delay {
				t.Fatalf("still=%v: frame %d differs from the composited WebP", still, i)
			}
		}
		if !bytes.Equal(pic.frames[0].Pix[:4], []byte{0, 0, 0, 0}) || !bytes.Equal(pic.frames[0].Pix[(4*12+4)*4:][:4], []byte{0, 0, 255, 255}) {
			t.Fatalf("still=%v: first frame lost its offset or transparent canvas", still)
		}
	}
}

func TestWICWebPInvalidAndCancelled(t *testing.T) {
	data := readWebPFixture(t, "red-2x2.webp")
	for _, bad := range [][]byte{data[:12], data[:20]} {
		if pic, err := decodeImage(t.Context(), bad, false); err == nil {
			pic.free()
			t.Fatal("truncated WebP decoded")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if pic, err := decodeImage(ctx, data, false); err != context.Canceled {
		pic.free()
		t.Fatalf("cancelled WebP decode: %v", err)
	}
}

func TestWICWebPAnimationResizeAndBudget(t *testing.T) {
	data := readWebPFixture(t, "animated-8x8.webp")
	animation, err := imagedecode.ParseWebPAnimation(data, false)
	if err != nil {
		t.Fatal(err)
	}
	frame := animation.Frames[0]
	// A 256x256 canvas with 600 copies of its 8x8 local frame exceeds 48 MiB.
	data = bytes.Clone(data[:44])
	data[24], data[25], data[27], data[28] = 255, 0, 255, 0
	for range imagedecode.MaxFrames + 1 {
		var header [8]byte
		copy(header[:4], "ANMF")
		binary.LittleEndian.PutUint32(header[4:], uint32(len(frame)))
		data = append(data, header[:]...)
		data = append(data, frame...)
		if len(frame)&1 != 0 {
			data = append(data, 0)
		}
	}
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	probe, err := decodeWIC(t.Context(), readWebPFixture(t, "red-2x2.webp"), imageDecodeRequest{})
	if err != nil {
		if errHR(err) != wicComponentNotFound {
			t.Fatal(err)
		}
		t.Skipf("WIC WebP codec unavailable: %v", err)
	}
	probe.free()
	for _, request := range []imageDecodeRequest{
		{},
		{view: driver.Size{Width: 16, Height: 16}, scale: 1},
		{still: true, limit: 8},
	} {
		pic, err := decodeRequestedImage(t.Context(), data, request)
		if err != nil {
			t.Fatal(err)
		}
		defer pic.free()
		count := imagedecode.MaxFrames
		if request.still {
			count = 1
		}
		w, h := request.size(256, 256)
		if count > 1 {
			w, h = imagedecode.AnimationOutputSize(w, h, count)
		}
		if pic.native == nil || len(pic.frames) != count || pic.width != w || pic.height != h || pic.size != (driver.Size{Width: 256, Height: 256}) {
			t.Fatalf("animation = %dx%d, native=%v, frames=%d, size=%+v", pic.width, pic.height, pic.native, len(pic.frames), pic.size)
		}
		if count*pic.width*pic.height*4 > imagedecode.MaxAnimationBytes {
			t.Fatal("retained pixels exceeded the animation budget")
		}
		firstPixel := bytes.Clone(pic.frames[0].Pix[:4])
		runtime.GC()
		if !bytes.Equal(pic.frames[0].Pix[:4], firstPixel) {
			t.Fatal("first frame lost its pixels")
		}
	}
}

func TestImageRefitPreservesAnimationPlayback(t *testing.T) {
	first, err := newWICPicture(2, 2, 3, driver.Size{Width: 8, Height: 8})
	if err != nil {
		t.Fatal(err)
	}
	replacement, err := newWICPicture(4, 4, 3, first.size)
	if err != nil {
		first.free()
		t.Fatal(err)
	}
	for i := range first.frames {
		first.frames[i].Delay = 50 * time.Millisecond
		replacement.frames[i].Delay = 50 * time.Millisecond
	}
	v := &view{source: imageSlot{pic: first}}
	slot := &v.source
	defer slot.reset(driver.ImageSource{})
	w := &window{}
	w.fullRate.Store(true)
	w.play(v, slot)
	start := slot.start
	slot.frame = 2
	slot.refit(replacement)
	if first.native == nil || slot.pic != replacement || slot.frame != 2 || !slot.playing || slot.start != start {
		t.Fatal("refit lost playback state or retained the old native pixels")
	}
	if len(w.frames) != 1 || !w.frames[0](start.Add(110*time.Millisecond)) || slot.frame != 2 {
		t.Fatal("refit stopped the existing frame-clock callback")
	}
	replacement.frames[2].Pix[3] = 255
	runtime.GC()
	if slot.pic.frames[2].Pix[3] != 255 {
		t.Fatal("refitted frame lost its native pixels")
	}
}

func TestWICWebPAnimationBlendingAndDisposal(t *testing.T) {
	var data []byte
	data = append(data, "RIFF\x00\x00\x00\x00WEBP"...)
	chunk := func(name string, payload []byte) {
		var header [8]byte
		copy(header[:4], name)
		binary.LittleEndian.PutUint32(header[4:], uint32(len(payload)))
		data = append(data, header[:]...)
		data = append(data, payload...)
		if len(payload)&1 != 0 {
			data = append(data, 0)
		}
	}
	header := make([]byte, 10)
	header[0], header[4], header[7] = 0x12, 15, 15
	chunk("VP8X", header)
	chunk("ANIM", []byte{0, 0, 0, 0, 3, 0})
	for i, flags := range []byte{1, 0, 0, 2} {
		local := make([]byte, 16)
		local[6], local[9], local[12], local[15] = 1, 1, 40, flags
		name := "red-2x2.webp"
		if i > 0 {
			name = "blue-half-2x2.webp"
			local[0], local[3] = 1, 1
		}
		still := readWebPFixture(t, name)
		chunk("ANMF", append(local, still[12:]...))
	}
	local := make([]byte, 16)
	local[6], local[9], local[12], local[15] = 15, 15, 40, 2
	green := readWebPFixture(t, "green-half-lossy-16x16.webp")
	chunk("ANMF", append(local, green[12:]...))
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	want, err := imagedecode.Decode(data, imagedecode.Options{Layout: imagedecode.BGRA})
	if err != nil {
		t.Fatal(err)
	}
	pic, err := decodeWIC(t.Context(), data, imageDecodeRequest{})
	if err != nil {
		if errHR(err) != wicComponentNotFound {
			t.Fatal(err)
		}
		t.Skipf("WIC WebP codec unavailable: %v", err)
	}
	defer pic.free()
	if pic.native == nil || pic.plays != 3 || len(pic.frames) != 5 {
		t.Fatal("animation lost its native frames or loop count")
	}
	for i, frame := range pic.frames {
		if frame.Delay != want.Frames[i].Delay {
			t.Fatalf("frame %d differs in delay", i)
		}
		tolerance := 0
		if i == 4 {
			tolerance = 2
		}
		for j, got := range frame.Pix {
			if difference := int(got) - int(want.Frames[i].Pix[j]); difference < -tolerance || difference > tolerance {
				t.Fatalf("frame %d byte %d differs in blending, disposal or decoded color", i, j)
			}
		}
	}
}
