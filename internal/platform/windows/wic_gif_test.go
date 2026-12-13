//go:build windows && !nsgo_noimagedecode

package windows

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/imagedecode"
)

func wicGIFTestFrame(rect image.Rectangle, indices ...byte) *image.Paletted {
	palette := color.Palette{color.RGBA{}, color.RGBA{R: 255, A: 255}, color.RGBA{G: 255, A: 255}, color.RGBA{B: 255, A: 255}}
	frame := image.NewPaletted(rect, palette)
	for i := range frame.Pix {
		frame.Pix[i] = indices[i%len(indices)]
	}
	return frame
}

func wicGIFTestData(t *testing.T, animation *gif.GIF) []byte {
	t.Helper()
	var data bytes.Buffer
	if err := gif.EncodeAll(&data, animation); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func compareWICGIF(t *testing.T, data []byte, still bool) *picture {
	t.Helper()
	pic, err := decodeImage(context.Background(), data, still)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pic.free)
	if pic.native == nil {
		native, err := decodeWIC(context.Background(), data, imageDecodeRequest{still: still})
		if native != nil {
			native.free()
		}
		t.Fatalf("GIF fell back to Go decoding: %v", err)
	}
	want, err := imagedecode.Decode(data, imagedecode.Options{Layout: imagedecode.BGRA, Still: still})
	if err != nil {
		t.Fatal(err)
	}
	if pic.width != want.Width || pic.height != want.Height || pic.size != want.Size || pic.plays != want.Plays || len(pic.frames) != len(want.Frames) {
		t.Fatalf("WIC GIF = %dx%d, size %v, %d plays, %d frames; want %dx%d, size %v, %d plays, %d frames",
			pic.width, pic.height, pic.size, pic.plays, len(pic.frames), want.Width, want.Height, want.Size, want.Plays, len(want.Frames))
	}
	runtime.GC()
	for i, frame := range pic.frames {
		if frame.Delay != want.Frames[i].Delay || !bytes.Equal(frame.Pix, want.Frames[i].Pix) {
			t.Fatalf("WIC GIF frame %d differs from shared decoder (delay %v, want %v)", i, frame.Delay, want.Frames[i].Delay)
		}
	}
	return pic
}

func TestWICGIFDisposalAndTiming(t *testing.T) {
	for _, loops := range []int{-1, 0, 2} {
		t.Run(strconv.Itoa(loops), func(t *testing.T) {
			data := wicGIFTestData(t, &gif.GIF{
				Image: []*image.Paletted{
					wicGIFTestFrame(image.Rect(0, 0, 4, 4), 1),
					wicGIFTestFrame(image.Rect(0, 0, 2, 2), 2),
					wicGIFTestFrame(image.Rect(2, 2, 4, 4), 3),
					wicGIFTestFrame(image.Rect(2, 0, 4, 2), 0, 2),
				},
				Delay: []int{0, 5, 1, 2}, Disposal: []byte{gif.DisposalNone, gif.DisposalBackground, gif.DisposalPrevious, gif.DisposalNone},
				LoopCount: loops, Config: image.Config{Width: 4, Height: 4},
			})
			pic := compareWICGIF(t, data, false)
			if frame, more := pic.frameAt(100 * time.Millisecond); frame != 1 || !more {
				t.Fatalf("playback after first frame = %d, %v", frame, more)
			}
			compareWICGIF(t, data, true)
		})
	}
}

func TestWICGIFWithoutGraphicControl(t *testing.T) {
	frame := image.NewPaletted(image.Rect(1, 1, 3, 2), color.Palette{color.RGBA{R: 255, A: 255}, color.RGBA{B: 255, A: 255}})
	data := wicGIFTestData(t, &gif.GIF{Image: []*image.Paletted{frame}, Delay: []int{0}, LoopCount: -1, Config: image.Config{Width: 4, Height: 3}})
	compareWICGIF(t, data, false)
}

func TestWICGIFLocalPalette(t *testing.T) {
	first := wicGIFTestFrame(image.Rect(0, 0, 4, 3), 1)
	second := image.NewPaletted(image.Rect(2, 1, 4, 3), color.Palette{color.RGBA{}, color.RGBA{R: 255, G: 255, A: 255}})
	for i := range second.Pix {
		second.Pix[i] = 1
	}
	data := wicGIFTestData(t, &gif.GIF{Image: []*image.Paletted{first, second}, Delay: []int{2, 3}, Config: image.Config{Width: 4, Height: 3}})
	compareWICGIF(t, data, false)
}

func TestWICGIFFrameAndMemoryLimits(t *testing.T) {
	t.Run("frames", func(t *testing.T) {
		animation := &gif.GIF{Config: image.Config{Width: 1, Height: 1}}
		for range imagedecode.MaxFrames + 5 {
			animation.Image = append(animation.Image, wicGIFTestFrame(image.Rect(0, 0, 1, 1), 1))
			animation.Delay = append(animation.Delay, 3)
		}
		compareWICGIF(t, wicGIFTestData(t, animation), false)
	})
	t.Run("memory", func(t *testing.T) {
		animation := &gif.GIF{Config: image.Config{Width: 2000, Height: 2000}}
		for i := range 4 {
			animation.Image = append(animation.Image, wicGIFTestFrame(image.Rect(i, 0, i+1, 1), byte(i%3+1)))
			animation.Delay = append(animation.Delay, 3)
		}
		data := wicGIFTestData(t, animation)
		pic := compareWICGIF(t, data, false)
		if len(pic.frames)*pic.width*pic.height*4 > imagedecode.MaxAnimationBytes {
			t.Fatal("GIF exceeded animation pixel budget")
		}
		compareWICGIF(t, data, true)
	})
}

func TestWICGIFRejectsInvalidInput(t *testing.T) {
	data := wicGIFTestData(t, &gif.GIF{Image: []*image.Paletted{wicGIFTestFrame(image.Rect(0, 0, 1, 1), 1)}, Delay: []int{0}})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if pic, err := decodeWIC(ctx, data, imageDecodeRequest{}); pic != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled GIF = %v, %v", pic, err)
	}
	if pic, err := decodeWIC(context.Background(), data[:13], imageDecodeRequest{}); pic != nil || err == nil {
		if pic != nil {
			pic.free()
		}
		t.Fatalf("truncated GIF = %v, %v", pic, err)
	}
}

func TestWICGIFRejectsOversizedCanvas(t *testing.T) {
	data := wicGIFTestData(t, &gif.GIF{Image: []*image.Paletted{wicGIFTestFrame(image.Rect(0, 0, 1, 1), 1)}, Delay: []int{0}, Config: image.Config{Width: 1, Height: 1}})
	binary.LittleEndian.PutUint16(data[6:8], 65535)
	binary.LittleEndian.PutUint16(data[8:10], 65535)
	pic, err := decodeWIC(context.Background(), data, imageDecodeRequest{})
	if pic != nil || !errors.Is(err, imagedecode.ErrTooLarge) {
		t.Fatalf("oversized GIF = %v, %v", pic, err)
	}
}

func TestWICGIFAnimationViewSize(t *testing.T) {
	pal := color.Palette{color.Black, color.White}
	animation := &gif.GIF{LoopCount: 2}
	for i := range 3 {
		frame := image.NewPaletted(image.Rect(0, 0, 32, 32), pal)
		frame.Pix[i] = 1
		animation.Image = append(animation.Image, frame)
		animation.Delay = append(animation.Delay, 5)
	}
	data := wicGIFTestData(t, animation)
	pic, err := decodeRequestedImage(t.Context(), data, imageDecodeRequest{view: driver.Size{Width: 8, Height: 8}, scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer pic.free()
	if pic.native == nil || pic.width != 8 || pic.height != 8 || len(pic.frames) != 3 || pic.size != (driver.Size{Width: 32, Height: 32}) {
		t.Fatalf("GIF = %dx%d, native=%v, frames=%d, size=%+v", pic.width, pic.height, pic.native, len(pic.frames), pic.size)
	}
}
