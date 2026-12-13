//go:build windows && !nsgo_noimagedecode

package windows

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestWICDecoderRegistration(t *testing.T) {
	factory, closeFactory, err := openWICFactory()
	if err != nil {
		t.Fatal(err)
	}
	defer closeFactory()
	for _, test := range []struct {
		mime string
		want bool
	}{
		{"image/png", true},
		{"image/x-nsgo-test-no-decoder", false},
	} {
		if got, err := wicHasDecoder(factory, test.mime); got != test.want || err != nil {
			t.Errorf("WIC decoder registration for %s = %v, %v; want %v, nil", test.mime, got, err, test.want)
		}
	}
}

func TestWICPremultipliedPixelsAndOwnership(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 128})
	img.SetNRGBA(1, 0, color.NRGBA{B: 255, A: 255})
	img.SetNRGBA(2, 0, color.NRGBA{G: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	pic, err := decodeImage(context.Background(), encoded.Bytes(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer pic.free()
	if pic.native == nil || pic.width != 3 || pic.height != 1 {
		t.Fatalf("WIC picture = %dx%d, native=%v", pic.width, pic.height, pic.native)
	}
	want := []byte{0, 0, 128, 128, 255, 0, 0, 255, 0, 0, 0, 0}
	if got := pic.frames[0].Pix; !bytes.Equal(got, want) {
		t.Fatalf("premultiplied BGRA = %v, want %v", got, want)
	}
	runtime.GC()
	if !bytes.Equal(pic.frames[0].Pix, want) {
		t.Fatal("pixels changed while the picture was held")
	}
	first, second := &imageSlot{pic: pic}, &imageSlot{pic: pic}
	first.reset(driver.ImageSource{})
	if pic.native == nil || !bytes.Equal(second.pic.frames[0].Pix, want) {
		t.Fatal("releasing one holder invalidated the other")
	}
	second.reset(driver.ImageSource{})
	if pic.native == nil {
		t.Fatal("last holder kept native pixels")
	}
}

func TestWICJPEG(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 5, 3))
	for y := range 3 {
		for x := range 5 {
			img.SetRGBA(x, y, color.RGBA{R: 255, A: 255})
		}
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, img, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	pic, err := decodeImage(context.Background(), encoded.Bytes(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer pic.free()
	if pic.native == nil || pic.width != 5 || pic.height != 3 {
		t.Fatalf("WIC JPEG = %dx%d, native=%v", pic.width, pic.height, pic.native)
	}
	pixel := pic.frames[0].Pix[:4]
	if pixel[0] > 2 || pixel[1] > 2 || pixel[2] < 253 || pixel[3] != 255 {
		t.Fatalf("JPEG pixel = %v, want opaque red", pixel)
	}
}

func TestWICBuiltInBitmapFormats(t *testing.T) {
	// The second TIFF page and ICO entry differ in both size and color.

	for _, test := range []struct {
		file  string
		size  driver.Size
		pixel []byte
	}{
		{"red-4x2.bmp", driver.Size{Width: 4, Height: 2}, []byte{0, 0, 255, 255}},
		{"red-green.tiff", driver.Size{Width: 4, Height: 2}, []byte{0, 0, 255, 255}},
		{"blue-green.ico", driver.Size{Width: 16, Height: 16}, []byte{128, 0, 0, 128}},
	} {
		t.Run(test.file, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", test.file))
			if err != nil {
				t.Fatal(err)
			}
			if size, err := wicImageSize(data); err != nil || size != test.size {
				t.Fatalf("ImageSize = %+v, %v; want %+v", size, err, test.size)
			}
			for _, request := range []imageDecodeRequest{{}, {limit: 2, still: true}} {
				pic, err := decodeRequestedImage(t.Context(), data, request)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(pic.free)
				width, height := request.size(int(test.size.Width), int(test.size.Height))
				if pic.native == nil || pic.width != width || pic.height != height || pic.size != test.size || len(pic.frames) != 1 {
					t.Fatalf("picture = %dx%d, native=%v, size=%+v, frames=%d", pic.width, pic.height, pic.native, pic.size, len(pic.frames))
				}
				if got := pic.frames[0].Pix[:4]; !bytes.Equal(got, test.pixel) {
					t.Fatalf("first frame premultiplied BGRA = %v; want %v", got, test.pixel)
				}
			}
		})
	}
}

func TestWICRejectsTruncatedBuiltInBitmaps(t *testing.T) {
	for _, header := range []string{"BM000000000000", "II\x2a\x00\x08\x00\x00\x00", "MM\x00\x2a\x00\x00\x00\x08", "\x00\x00\x01\x00\x01\x00"} {
		data := []byte(header)
		if !wicAdditionalBitmap(data) {
			t.Fatalf("header %x skipped WIC", data)
		}
		if _, err := wicImageSize(data); err == nil {
			t.Fatalf("ImageSize accepted incomplete image %x", data)
		}
		if pic, err := decodeImage(t.Context(), data, false); err == nil {
			pic.free()
			t.Fatalf("decode accepted incomplete image %x", data)
		}
	}
}

func TestWICCancelledAndInvalidInput(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if pic, err := decodeWIC(ctx, nil, imageDecodeRequest{}); pic != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled decode = %v, %v", pic, err)
	}
	if pic, err := decodeWIC(context.Background(), []byte("invalid"), imageDecodeRequest{}); pic != nil || err == nil {
		t.Fatalf("invalid decode = %v, %v", pic, err)
	}
}

func TestWICKeepsAPNGOnCompositingDecoder(t *testing.T) {
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	data := encoded.Bytes()
	if !wicStill(data) {
		t.Fatal("static PNG skipped WIC")
	}
	// The animation control precedes IDAT and may follow arbitrary metadata.
	var chunk [20]byte
	binary.BigEndian.PutUint32(chunk[:4], 8)
	copy(chunk[4:8], "acTL")
	binary.BigEndian.PutUint32(chunk[8:12], 2)
	binary.BigEndian.PutUint32(chunk[16:], crc32.ChecksumIEEE(chunk[4:16]))
	animated := append(bytes.Clone(data[:33]), chunk[:]...)
	animated = append(animated, data[33:]...)
	if wicStill(animated) {
		t.Fatal("APNG selected the static WIC path")
	}
	if pic, err := decodeImage(context.Background(), []byte(`<svg width="2" height="1"><rect width="2" height="1" fill="red"/></svg>`), false); err != nil || !pic.svg {
		t.Fatalf("SVG fallback = %v, %v", pic, err)
	}
	for _, bad := range [][]byte{nil, data[:7], data[:16], append(bytes.Clone(data[:8]), 255, 255, 255, 255, 73, 72, 68, 82, 0, 0, 0, 0)} {
		if wicStill(bad) {
			t.Fatal("truncated PNG selected WIC")
		}
	}
}
