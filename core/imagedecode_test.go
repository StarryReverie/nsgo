package core

import (
	"context"
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

type fakeImageDecoder struct {
	decode     func(ctx context.Context, data []byte, maxEdge int, maxPixels int64) (driver.DecodedImage, error)
	decodeFile func(ctx context.Context, path string, maxEdge int, maxPixels int64) (driver.DecodedImage, error)
	probe      func(ctx context.Context, data []byte) (int, int, error)
	probeFile  func(ctx context.Context, path string) (int, int, error)
}

func (f *fakeImageDecoder) DecodeImage(ctx context.Context, data []byte, maxEdge int, maxPixels int64) (driver.DecodedImage, error) {
	return f.decode(ctx, data, maxEdge, maxPixels)
}

func (f *fakeImageDecoder) DecodeImageFile(ctx context.Context, path string, maxEdge int, maxPixels int64) (driver.DecodedImage, error) {
	return f.decodeFile(ctx, path, maxEdge, maxPixels)
}

func (f *fakeImageDecoder) ProbeImage(ctx context.Context, data []byte) (int, int, error) {
	return f.probe(ctx, data)
}

func (f *fakeImageDecoder) ProbeImageFile(ctx context.Context, path string) (int, int, error) {
	return f.probeFile(ctx, path)
}

func withImageDecodeHost(t *testing.T, host any) {
	t.Helper()
	prev := driver.ImageDecodeHost
	driver.ImageDecodeHost = host
	t.Cleanup(func() { driver.ImageDecodeHost = prev })
}

func TestDecodeImageUnsupportedAndContext(t *testing.T) {
	withImageDecodeHost(t, nil)
	if _, err := DecodeImage(context.Background(), []byte("abc"), DecodeImageOptions{}); !errors.Is(err, ErrImageDecodeUnsupported) || !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("DecodeImage without host err = %v, want ErrImageDecodeUnsupported", err)
	}
	if _, _, err := ProbeImage(context.Background(), []byte("abc")); !errors.Is(err, ErrImageDecodeUnsupported) {
		t.Fatalf("ProbeImage without host err = %v, want ErrImageDecodeUnsupported", err)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := DecodeImage(canceled, []byte("abc"), DecodeImageOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("DecodeImage canceled err = %v, want context.Canceled", err)
	}
}

func TestDecodeImageScalesAndValidatesFiles(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 8, 4))
	for i := 0; i < len(src.Pix); i += 4 {
		src.Pix[i], src.Pix[i+1], src.Pix[i+2], src.Pix[i+3] = 0x20, 0x60, 0xa0, 0xff
	}
	var gotMaxEdge int
	var gotMaxPixels int64
	var gotPath string
	withImageDecodeHost(t, &fakeImageDecoder{
		decode: func(_ context.Context, _ []byte, maxEdge int, maxPixels int64) (driver.DecodedImage, error) {
			gotMaxEdge, gotMaxPixels = maxEdge, maxPixels
			return driver.DecodedImage{Image: src, Width: 800, Height: 400}, nil
		},
		decodeFile: func(_ context.Context, path string, maxEdge int, maxPixels int64) (driver.DecodedImage, error) {
			gotPath, gotMaxEdge, gotMaxPixels = path, maxEdge, maxPixels
			return driver.DecodedImage{Image: src, Width: 8, Height: 4}, nil
		},
		probe: func(_ context.Context, _ []byte) (int, int, error) {
			return 1900, 1020, nil
		},
		probeFile: func(_ context.Context, path string) (int, int, error) {
			gotPath = path
			return 640, 480, nil
		},
	})

	d, err := DecodeImage(context.Background(), []byte("x"), DecodeImageOptions{MaxEdge: 4})
	if err != nil {
		t.Fatalf("DecodeImage: %v", err)
	}
	if gotMaxEdge != 4 || gotMaxPixels != 1<<26 {
		t.Fatalf("host args = (%d, %d), want (4, %d)", gotMaxEdge, gotMaxPixels, int64(1<<26))
	}
	if d.Width != 800 || d.Height != 400 {
		t.Fatalf("original size = %dx%d, want 800x400", d.Width, d.Height)
	}
	if d.Image.Rect.Dx() != 4 || d.Image.Rect.Dy() != 2 {
		t.Fatalf("scaled image = %v, want 4x2", d.Image.Rect)
	}
	if c := d.Image.RGBAAt(2, 1); c != (color.RGBA{0x20, 0x60, 0xa0, 0xff}) {
		t.Fatalf("pixel = %v, want {32 96 160 255}", c)
	}

	w, h, err := ProbeImage(context.Background(), []byte("x"))
	if err != nil || w != 1900 || h != 1020 {
		t.Fatalf("ProbeImage = (%d, %d, %v), want (1900, 1020, nil)", w, h, err)
	}

	dir := t.TempDir()
	emptyPath := filepath.Join(dir, "empty.bin")
	if err := os.WriteFile(emptyPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeImageFile(context.Background(), emptyPath, DecodeImageOptions{}); err == nil {
		t.Fatal("DecodeImageFile(empty) succeeded, want error")
	}
	if _, err := DecodeImageFile(context.Background(), dir, DecodeImageOptions{}); err == nil {
		t.Fatal("DecodeImageFile(dir) succeeded, want error")
	}
	filePath := filepath.Join(dir, "pic.bin")
	if err := os.WriteFile(filePath, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeImageFile(context.Background(), filePath, DecodeImageOptions{MaxPixels: 12345}); err != nil {
		t.Fatalf("DecodeImageFile: %v", err)
	}
	if gotPath != filePath || gotMaxPixels != 12345 {
		t.Fatalf("DecodeImageFile host got (%q, %d), want (%q, 12345)", gotPath, gotMaxPixels, filePath)
	}
	pw, ph, err := ProbeImageFile(context.Background(), filePath)
	if err != nil || pw != 640 || ph != 480 || gotPath != filePath {
		t.Fatalf("ProbeImageFile = (%d, %d, %v), path=%q", pw, ph, err, gotPath)
	}
}
