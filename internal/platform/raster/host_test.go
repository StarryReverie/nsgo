package raster_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/raster"
	"github.com/nsgo-dev/nsgo/internal/platform/raster/gofallback"
)

type stubNative struct {
	fn func(context.Context, raster.Request) (driver.DecodedImage, error)
}

func (s stubNative) ReadRaster(ctx context.Context, r raster.Request) (driver.DecodedImage, error) {
	return s.fn(ctx, r)
}

func testPNG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func testBMP32(w, h int, c color.RGBA) []byte {
	pix := w * h * 4
	b := make([]byte, 54+pix)
	b[0], b[1] = 'B', 'M'
	binary.LittleEndian.PutUint32(b[2:6], uint32(len(b)))
	binary.LittleEndian.PutUint32(b[10:14], 54)
	binary.LittleEndian.PutUint32(b[14:18], 40)
	binary.LittleEndian.PutUint32(b[18:22], uint32(w))
	binary.LittleEndian.PutUint32(b[22:26], uint32(h))
	binary.LittleEndian.PutUint16(b[26:28], 1)
	binary.LittleEndian.PutUint16(b[28:30], 32)
	binary.LittleEndian.PutUint32(b[34:38], uint32(pix))
	for off := 54; off < len(b); off += 4 {
		b[off+0] = c.B
		b[off+1] = c.G
		b[off+2] = c.R
		b[off+3] = 0
	}
	return b
}

func TestHostNativeFirstThenGoFallback(t *testing.T) {
	raw := testBMP32(12, 8, color.RGBA{0x10, 0x40, 0x80, 0xff})
	var nativeCalls int
	h := raster.Host{
		Native: stubNative{fn: func(_ context.Context, r raster.Request) (driver.DecodedImage, error) {
			nativeCalls++
			return driver.DecodedImage{}, errors.New("native declined")
		}},
		Fallback: gofallback.Read,
	}

	d, err := h.DecodeImage(context.Background(), raw, 0, 1<<20)
	if err != nil {
		t.Fatalf("DecodeImage fallback failed: %v", err)
	}
	if nativeCalls != 1 {
		t.Fatalf("nativeCalls = %d, want 1", nativeCalls)
	}
	if d.Width != 12 || d.Height != 8 || d.Image.RGBAAt(5, 3) != (color.RGBA{0x10, 0x40, 0x80, 0xff}) {
		t.Fatalf("decoded = %dx%d pixel=%v", d.Width, d.Height, d.Image.RGBAAt(5, 3))
	}

	// File probe + decode through fallback.
	path := filepath.Join(t.TempDir(), "pasted.bmp")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	w, hh, err := h.ProbeImageFile(context.Background(), path)
	if err != nil || w != 12 || hh != 8 {
		t.Fatalf("ProbeImageFile = (%d, %d, %v), want (12, 8, nil)", w, hh, err)
	}
	df, err := h.DecodeImageFile(context.Background(), path, 0, 1<<20)
	if err != nil || df.Image.Rect.Dx() != 12 || df.Image.Rect.Dy() != 8 {
		t.Fatalf("DecodeImageFile = %+v, %v", df, err)
	}
}

func TestHostSkipsFallbackOnTooLargeAndRejectsSVG(t *testing.T) {
	raw := testPNG(t, 16, 16, color.RGBA{0xff, 0, 0, 0xff})
	var fallbackCalls int
	h := raster.Host{
		Native: stubNative{fn: func(_ context.Context, r raster.Request) (driver.DecodedImage, error) {
			return driver.DecodedImage{}, driver.ErrImageTooLarge
		}},
		Fallback: func(ctx context.Context, r raster.Request, nativeErr error) (driver.DecodedImage, error) {
			fallbackCalls++
			return gofallback.Read(ctx, r, nativeErr)
		},
	}
	if _, err := h.DecodeImage(context.Background(), raw, 0, 100); !errors.Is(err, driver.ErrImageTooLarge) {
		t.Fatalf("DecodeImage too-large err = %v, want ErrImageTooLarge", err)
	}
	if fallbackCalls != 0 {
		t.Fatalf("fallbackCalls = %d, want 0", fallbackCalls)
	}
	if _, err := h.DecodeImage(context.Background(), []byte("<svg xmlns='http://www.w3.org/2000/svg'/>"), 0, 1<<20); !errors.Is(err, image.ErrFormat) {
		t.Fatalf("DecodeImage(svg) err = %v, want image.ErrFormat", err)
	}
}
