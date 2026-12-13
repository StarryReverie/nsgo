//go:build windows && !nsgo_noimagedecode

package windows

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestImageDecodeSize(t *testing.T) {
	for _, tt := range []struct {
		name         string
		request      imageDecodeRequest
		wantW, wantH int
	}{
		{"source", imageDecodeRequest{}, 400, 200},
		{"contain", imageDecodeRequest{mode: driver.Contain, view: driver.Size{Width: 100, Height: 100}, scale: 1}, 100, 50},
		{"cover", imageDecodeRequest{mode: driver.Cover, view: driver.Size{Width: 100, Height: 100}, scale: 1}, 200, 100},
		{"stretch", imageDecodeRequest{mode: driver.Stretch, view: driver.Size{Width: 100, Height: 100}, scale: 1}, 200, 100},
		{"center", imageDecodeRequest{mode: driver.Center, view: driver.Size{Width: 100, Height: 100}, scale: 1}, 400, 200},
		{"density", imageDecodeRequest{mode: driver.Center, view: driver.Size{Width: 100, Height: 100}, density: 2, scale: 1}, 200, 100},
		{"declared", imageDecodeRequest{mode: driver.Center, view: driver.Size{Width: 100, Height: 100}, natural: driver.Size{Width: 60, Height: 30}, scale: 2}, 120, 60},
		{"scale-down", imageDecodeRequest{mode: driver.ScaleDown, view: driver.Size{Width: 1000, Height: 1000}, density: 2, scale: 1}, 200, 100},
		{"fractional-dpi", imageDecodeRequest{mode: driver.Contain, view: driver.Size{Width: 101, Height: 101}, scale: 1.25}, 127, 64},
		{"nearest", imageDecodeRequest{mode: driver.Contain, view: driver.Size{Width: 100, Height: 100}, scale: 1, nearest: true}, 400, 200},
		{"limit", imageDecodeRequest{limit: 80}, 80, 40},
		{"nearest-limit", imageDecodeRequest{nearest: true, limit: 80}, 80, 40},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w, h := tt.request.size(400, 200)
			if w != tt.wantW || h != tt.wantH {
				t.Fatalf("decode size = %dx%d, want %dx%d", w, h, tt.wantW, tt.wantH)
			}
		})
	}
}

func TestWICReducesPixelsAndPreservesNaturalSize(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 40, 20))
	for y := range 20 {
		for x := range 40 {
			img.SetNRGBA(x, y, color.NRGBA{R: 255, A: 128})
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	pic, err := decodeRequestedImage(context.Background(), encoded.Bytes(), imageDecodeRequest{
		mode: driver.Contain, view: driver.Size{Width: 10, Height: 10}, scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer pic.free()
	if pic.native == nil || pic.width != 10 || pic.height != 5 || len(pic.frames[0].Pix) != 200 {
		t.Fatalf("reduced WIC image = %dx%d, native=%v", pic.width, pic.height, pic.native)
	}
	slot := &imageSlot{src: driver.ImageSource{URI: "image@2x.png"}, pic: pic}
	defer slot.reset(driver.ImageSource{})
	if got := natural(slot); got != (driver.Size{Width: 20, Height: 10}) {
		t.Fatalf("natural size = %+v", got)
	}
	if pic.size != (driver.Size{Width: 40, Height: 20}) {
		t.Fatalf("load size = %+v", pic.size)
	}
	v := &view{source: *slot, image: driver.ImageConfig{ResizeMode: driver.Contain, HitTestAlpha: 0.5}}
	w := &window{scale: 1}
	box := driver.Size{Width: 20, Height: 20}
	if !w.imageHit(v, box, driver.Point{X: 10, Y: 10}) || w.imageHit(v, box, driver.Point{X: 10, Y: 1}) {
		t.Fatal("reduced alpha hit test lost the fitted rectangle")
	}
	for i := 0; i < len(pic.frames[0].Pix); i += 4 {
		px := pic.frames[0].Pix[i : i+4]
		if !bytes.Equal(px, []byte{0, 0, 128, 128}) {
			t.Fatalf("reduced pixel = %v", px)
		}
	}
}

func TestWICResizePreservesTransparentEdges(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	img.SetNRGBA(1, 0, color.NRGBA{B: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	pic, err := decodeRequestedImage(context.Background(), encoded.Bytes(), imageDecodeRequest{limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer pic.free()
	if pic.native == nil || pic.width != 1 || pic.height != 1 {
		t.Fatalf("reduced WIC image = %dx%d, native=%v", pic.width, pic.height, pic.native)
	}
	pixel := pic.frames[0].Pix
	if pixel[0] != 0 || pixel[1] != 0 || pixel[2] < 127 || pixel[2] > 128 || pixel[3] < 127 || pixel[3] > 128 {
		t.Fatalf("transparent edge = %v, want premultiplied red at half alpha", pixel)
	}
}

func TestImageReplacementCancelsRefit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	slot := &imageSlot{redecode: &imageLoad{cancel: cancel}, asked: 100}
	slot.reset(driver.ImageSource{})
	if ctx.Err() == nil || slot.redecode != nil || slot.asked != 0 {
		t.Fatal("source replacement kept the pending refit")
	}
}
