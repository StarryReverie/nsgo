//go:build windows

package windows

import (
	"image/color"
	"runtime"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/canvastest"
	"github.com/nsgo-dev/nsgo/internal/platform/imagedecode"
)

func TestAnimationBitmapDrawsAndReusesFrames(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	graphics, err := newGfx()
	if err != nil {
		t.Fatal(err)
	}
	defer graphics.release()
	win := &window{scale: canvastest.Scale}
	view := &view{image: driver.ImageConfig{ResizeMode: driver.Stretch}}
	slot := &view.source
	defer slot.reset(driver.ImageSource{})
	slot.pic = &picture{width: 1, height: 1, frames: []imagedecode.Frame{
		{Pix: []byte{0, 0, 255, 255}}, {Pix: []byte{255, 0, 0, 255}},
	}}
	slot.playing = true
	for _, step := range []struct {
		frame int
		color color.RGBA
	}{
		{0, color.RGBA{R: 255, A: 255}}, {1, color.RGBA{B: 255, A: 255}}, {0, color.RGBA{R: 255, A: 255}},
	} {
		slot.frame = step.frame
		var first *comObject
		if slot.animation != nil {
			first = slot.animation.frames[0]
		}
		result := drawImage(t, graphics, 4, 4, func(painter *painter) {
			painter.drawImage(view, 0, rectF{right: 4, bottom: 4})
		}, win)
		if got := result.RGBAAt(result.Bounds().Dx()/2, result.Bounds().Dy()/2); got != step.color {
			t.Fatalf("frame %d pixel = %v, want %v", step.frame, got, step.color)
		}
		if slot.animation == nil || slot.animation.frames[step.frame] == nil || slot.bitmap != nil {
			t.Fatalf("frame %d did not use the frame cache", step.frame)
		}
		if first != nil && slot.animation.frames[0] != first {
			t.Fatal("frame zero was recreated")
		}
		if first == nil && slot.animation.frames[1] != nil {
			t.Fatal("unseen frame was uploaded early")
		}
	}
	_ = drawImage(t, graphics, 4, 4, func(painter *painter) {
		painter.drawImage(view, driver.RGBA(0x00ff00, 1), rectF{right: 4, bottom: 4})
	}, win)
	if graphics.animationBytes != 0 || slot.animation != nil || slot.bitmap == nil {
		t.Fatal("tint did not release the cache and use the single bitmap")
	}
}

func TestAnimationBitmapBudgetAndRelease(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	graphics, err := newGfx()
	if err != nil {
		t.Fatal(err)
	}
	defer graphics.release()

	const side = 512
	const frameBytes = side * side * 4
	pixels := make([]byte, frameBytes)
	newSlot := func(frameCount, plays int) *imageSlot {
		frames := make([]imagedecode.Frame, frameCount)
		for index := range frames {
			frames[index].Pix = pixels
		}
		return &imageSlot{pic: &picture{width: side, height: side, plays: plays, frames: frames}, playing: true}
	}
	atLimit := animationBitmapLimit / frameBytes
	for _, slot := range []*imageSlot{newSlot(atLimit+1, 0), newSlot(atLimit, 1)} {
		if slot.animationBitmap(graphics, graphics.dc, 0) != nil {
			t.Fatal("ineligible animation reserved space")
		}
	}
	first, second, waiting := newSlot(atLimit, 0), newSlot(atLimit, 2), newSlot(atLimit, 0)
	for _, slot := range []*imageSlot{first, second} {
		if slot.animationBitmap(graphics, graphics.dc, 0) == nil {
			t.Fatal("animation within budget did not get a bitmap")
		}
	}
	if waiting.animationBitmap(graphics, graphics.dc, 0) != nil || graphics.animationBytes != deviceAnimationBitmapLimit {
		t.Fatal("animation exceeded the device budget")
	}
	if waiting.bitmapOf(graphics.dc, 0) == nil {
		t.Fatal("budget fallback did not get a bitmap")
	}
	defer waiting.reset(driver.ImageSource{})
	first.reset(driver.ImageSource{})
	if first.animation != nil || graphics.animationBytes != animationBitmapLimit {
		t.Fatal("source reset kept its cache reservation")
	}
	if waiting.animationBitmap(graphics, graphics.dc, 0) == nil || waiting.bitmap != nil {
		t.Fatal("freed budget was not reused")
	}
	second.stopPlaying()
	if second.animation != nil || graphics.animationBytes != animationBitmapLimit {
		t.Fatal("stopping playback kept its cache reservation")
	}
	graphics.release()
	if waiting.animation != nil || graphics.animationBytes != 0 || len(graphics.animatedImages) != 0 {
		t.Fatal("released device kept animation bitmaps")
	}
}
