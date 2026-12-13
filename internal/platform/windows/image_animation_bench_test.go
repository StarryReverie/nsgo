//go:build windows

package windows

import (
	"runtime"
	"strconv"
	"testing"
	"unsafe"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/imagedecode"
)

// BenchmarkAnimationFrame measures CPU submission through EndDraw for one
// animation on an offscreen target, without decoding, presenting, or readback.
func BenchmarkAnimationFrame(b *testing.B) {
	const frameCount = 16
	for _, side := range []int{128, 512, 1024} {
		b.Run(strconv.Itoa(side)+"px", func(b *testing.B) {
			pic := &picture{width: side, height: side, frames: make([]imagedecode.Frame, frameCount)}
			for index := range pic.frames {
				pixels := make([]byte, side*side*4)
				for offset := 0; offset < len(pixels); offset += 4 {
					pixels[offset] = byte(offset / 4)
					pixels[offset+1] = byte(offset / (4 * side))
					pixels[offset+2] = byte(index * 16)
					pixels[offset+3] = 255
				}
				pic.frames[index].Pix = pixels
			}
			b.Run("upload", func(b *testing.B) { benchmarkAnimationFrame(b, pic, false) })
			b.Run("cached", func(b *testing.B) { benchmarkAnimationFrame(b, pic, true) })
		})
	}
}

func benchmarkAnimationFrame(b *testing.B, pic *picture, cached bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	graphics, err := newGfx()
	if err != nil {
		b.Fatal(err)
	}
	defer graphics.release()
	context := graphics.dc
	props := bitmapProperties1{format: dxgiFormatBGRA, alphaMode: d2dAlphaPremultiplied, dpiX: 96, dpiY: 96, options: d2dBitmapTarget}
	var target *comObject
	if result := context.callSize(dcCreateBitmap, uint32(pic.width), uint32(pic.height), 0, 0, uintptr(unsafe.Pointer(&props)), uintptr(unsafe.Pointer(&target))); failed(result) {
		b.Fatal(hresultError("create animation benchmark target", result))
	}
	defer target.release()
	context.call(dcSetTarget, target.ptr())
	defer context.call(dcSetTarget, 0)

	slot := &imageSlot{pic: pic}
	defer func() { slot.reset(driver.ImageSource{}) }()
	var bitmaps []*comObject
	if cached {
		bitmaps = make([]*comObject, len(pic.frames))
		defer func() {
			for _, bitmap := range bitmaps {
				bitmap.release()
			}
		}()
		for index, frame := range pic.frames {
			bitmaps[index] = pictureBitmap(context, pic, frame.Pix, driver.ImageColorSpaceSRGB)
			if bitmaps[index] == nil {
				b.Fatalf("create animation bitmap %d", index)
			}
		}
	}
	destination := rectF{right: float32(pic.width), bottom: float32(pic.height)}
	drawFrame := func(index int) {
		var bitmap *comObject
		if cached {
			bitmap = bitmaps[index]
		} else {
			slot.frame = index
			bitmap = slot.bitmapOf(context, 0)
			if bitmap == nil {
				b.Fatalf("upload animation frame %d", index)
			}
		}
		context.call(rtBeginDraw)
		context.callF(rtDrawBitmap, 0b100, bitmap.ptr(), uintptr(unsafe.Pointer(&destination)), f32(1), d2dInterpolationLinear, 0)
		if result := context.call(rtEndDraw, 0, 0); failed(result) {
			b.Fatal(hresultError("submit animation frame", result))
		}
	}
	for index := range pic.frames {
		drawFrame(index)
	}

	b.ReportAllocs()
	index := 0
	for b.Loop() {
		drawFrame(index)
		index++
		if index == len(pic.frames) {
			index = 0
		}
	}
	residentFrames := max(1, len(bitmaps))
	b.ReportMetric(float64(residentFrames*len(pic.frames[0].Pix)), "bitmap-pixel-B")
}
