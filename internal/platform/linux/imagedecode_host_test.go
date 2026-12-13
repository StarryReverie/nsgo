//go:build linux && !android

package linux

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

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

func encodeLinuxTestBMP32(w, h int, c color.RGBA) []byte {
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

func TestLinuxImageDecodeHostEndToEnd(t *testing.T) {
	if _, ok := driver.ImageDecodeHost.(driver.ImageByteDecoder); !ok {
		t.Fatal("linux init did not register driver.ImageDecodeHost")
	}

	// PNG decode + scale + probe + file decode.
	src := image.NewRGBA(image.Rect(0, 0, 120, 60))
	for y := range 60 {
		for x := range 120 {
			src.SetRGBA(x, y, color.RGBA{0x22, 0x66, 0xaa, 0xff})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, src); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	w, h, err := core.ProbeImage(ctx, pngBuf.Bytes())
	if err != nil || w != 120 || h != 60 {
		t.Fatalf("ProbeImage(png) = (%d, %d, %v), want (120, 60, nil)", w, h, err)
	}
	d, err := core.DecodeImage(ctx, pngBuf.Bytes(), core.DecodeImageOptions{MaxEdge: 60})
	if err != nil {
		t.Fatalf("DecodeImage(png): %v", err)
	}
	if d.Width != 120 || d.Height != 60 || d.Image.Rect.Dx() != 60 || d.Image.Rect.Dy() != 30 {
		t.Fatalf("DecodeImage(png) = orig %dx%d scaled %v, want 120x60 -> 60x30", d.Width, d.Height, d.Image.Rect)
	}
	if px := d.Image.RGBAAt(30, 15); px != (color.RGBA{0x22, 0x66, 0xaa, 0xff}) {
		t.Fatalf("DecodeImage(png) pixel = %v, want {34 102 170 255}", px)
	}

	// Oversized check rejects before decoding.
	if _, err := core.DecodeImage(ctx, pngBuf.Bytes(), core.DecodeImageOptions{MaxPixels: 100}); !errors.Is(err, core.ErrImageTooLarge) {
		t.Fatalf("DecodeImage(MaxPixels=100) err = %v, want ErrImageTooLarge", err)
	}

	// 32-bit Windows 3.x BMP (bytes and local file).
	bmpRaw := encodeLinuxTestBMP32(200, 100, color.RGBA{0x12, 0x34, 0x56, 0xff})
	bw, bh, err := core.ProbeImage(ctx, bmpRaw)
	if err != nil || bw != 200 || bh != 100 {
		t.Fatalf("ProbeImage(bmp) = (%d, %d, %v), want (200, 100, nil)", bw, bh, err)
	}
	bd, err := core.DecodeImage(ctx, bmpRaw, core.DecodeImageOptions{MaxEdge: 100})
	if err != nil {
		t.Fatalf("DecodeImage(bmp): %v", err)
	}
	if bd.Width != 200 || bd.Height != 100 || bd.Image.Rect.Dx() != 100 || bd.Image.Rect.Dy() != 50 {
		t.Fatalf("DecodeImage(bmp) = orig %dx%d scaled %v, want 200x100 -> 100x50", bd.Width, bd.Height, bd.Image.Rect)
	}
	if px := bd.Image.RGBAAt(50, 25); px != (color.RGBA{0x12, 0x34, 0x56, 0xff}) {
		t.Fatalf("DecodeImage(bmp) pixel = %v, want {18 52 86 255}", px)
	}

	bmpPath := filepath.Join(t.TempDir(), "pasted-image.bmp")
	if err := os.WriteFile(bmpPath, bmpRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	fw, fh, err := core.ProbeImageFile(ctx, bmpPath)
	if err != nil || fw != 200 || fh != 100 {
		t.Fatalf("ProbeImageFile(bmp) = (%d, %d, %v), want (200, 100, nil)", fw, fh, err)
	}
	fd, err := core.DecodeImageFile(ctx, bmpPath, core.DecodeImageOptions{MaxEdge: 100})
	if err != nil || fd.Image.Rect.Dx() != 100 || fd.Image.Rect.Dy() != 50 {
		t.Fatalf("DecodeImageFile(bmp) = %+v, %v", fd, err)
	}

	// Corrupt input returns an error cleanly.
	if _, err := core.DecodeImage(ctx, []byte("not an image"), core.DecodeImageOptions{}); err == nil {
		t.Fatal("DecodeImage(corrupt) succeeded, want error")
	}
}
