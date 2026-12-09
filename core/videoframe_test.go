package core

import (
	"context"
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

type fakeVideoFrames struct {
	frame          driver.DecodedVideoFrame
	err            error
	path           string
	at             time.Duration
	maxEdge, calls int
}

func (f *fakeVideoFrames) ExtractVideoFrame(_ context.Context, path string, at time.Duration, maxEdge int) (driver.DecodedVideoFrame, error) {
	f.calls++
	f.path, f.at, f.maxEdge = path, at, maxEdge
	return f.frame, f.err
}

func withVideoFrameHost(t *testing.T, host any) {
	t.Helper()
	old := driver.VideoFrameHost
	driver.VideoFrameHost = host
	t.Cleanup(func() { driver.VideoFrameHost = old })
}

func videoFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "clip.mp4")
	if err := os.WriteFile(path, []byte("video"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// redBlue is 2 by 1 pixels: red, then blue.
func redBlue() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.SetRGBA(0, 0, color.RGBA{255, 0, 0, 255})
	img.SetRGBA(1, 0, color.RGBA{0, 0, 255, 255})
	return img
}

func TestExtractVideoFrameUnsupported(t *testing.T) {
	withVideoFrameHost(t, nil)
	if _, err := ExtractVideoFrame(context.Background(), videoFile(t), VideoFrameOptions{}); !errors.Is(err, ErrVideoFrameUnsupported) || !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("no host: %v", err)
	}
}

func TestExtractVideoFrameChecksThePath(t *testing.T) {
	fake := &fakeVideoFrames{frame: driver.DecodedVideoFrame{Image: redBlue()}}
	withVideoFrameHost(t, fake)
	ctx := context.Background()
	if _, err := ExtractVideoFrame(ctx, filepath.Join(t.TempDir(), "missing.mp4"), VideoFrameOptions{}); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file: %v", err)
	}
	if _, err := ExtractVideoFrame(ctx, t.TempDir(), VideoFrameOptions{}); err == nil {
		t.Error("a directory gave no error")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := ExtractVideoFrame(canceled, videoFile(t), VideoFrameOptions{}); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled context: %v", err)
	}
	if fake.calls != 0 {
		t.Errorf("the backend ran %d times for bad requests", fake.calls)
	}
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.WriteFile("rel.mp4", []byte("video"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ExtractVideoFrame(ctx, "rel.mp4", VideoFrameOptions{At: -time.Second, MaxEdge: -1}); err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(fake.path) || fake.at != 0 || fake.maxEdge != 0 {
		t.Errorf("the backend got %q at %v max %d, want an absolute path at 0 max 0", fake.path, fake.at, fake.maxEdge)
	}
}

func TestExtractVideoFrameTurnsAndFits(t *testing.T) {
	red, blue := color.RGBA{255, 0, 0, 255}, color.RGBA{0, 0, 255, 255}
	for _, c := range []struct {
		turns       int
		w, h        int
		first, last color.RGBA
	}{
		{0, 2, 1, red, blue},
		{1, 1, 2, red, blue},
		{2, 2, 1, blue, red},
		{3, 1, 2, blue, red},
		{-1, 1, 2, blue, red},
		{5, 1, 2, red, blue},
	} {
		withVideoFrameHost(t, &fakeVideoFrames{frame: driver.DecodedVideoFrame{Image: redBlue(), Turns: c.turns, Duration: time.Second}})
		f, err := ExtractVideoFrame(context.Background(), videoFile(t), VideoFrameOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if b := f.Image.Rect; b.Dx() != c.w || b.Dy() != c.h || f.Width != c.w || f.Height != c.h {
			t.Errorf("turns %d: image %v, size %dx%d, want %dx%d", c.turns, b, f.Width, f.Height, c.w, c.h)
			continue
		}
		if got := f.Image.RGBAAt(0, 0); got != c.first {
			t.Errorf("turns %d: first pixel %v, want %v", c.turns, got, c.first)
		}
		if got := f.Image.RGBAAt(c.w-1, c.h-1); got != c.last {
			t.Errorf("turns %d: last pixel %v, want %v", c.turns, got, c.last)
		}
	}

	big := image.NewRGBA(image.Rect(0, 0, 4, 2))
	for x := range 4 {
		v := uint8(0)
		if x >= 2 {
			v = 200
		}
		big.SetRGBA(x, 0, color.RGBA{v, v, v, 255})
		big.SetRGBA(x, 1, color.RGBA{v, v, v, 255})
	}
	withVideoFrameHost(t, &fakeVideoFrames{frame: driver.DecodedVideoFrame{Image: big, Width: 1920, Height: 960}})
	f, err := ExtractVideoFrame(context.Background(), videoFile(t), VideoFrameOptions{MaxEdge: 2})
	if err != nil {
		t.Fatal(err)
	}
	if b := f.Image.Rect; b.Dx() != 2 || b.Dy() != 1 {
		t.Fatalf("MaxEdge 2 gave %v", b)
	}
	if f.Width != 1920 || f.Height != 960 {
		t.Errorf("display size %dx%d, want the backend's 1920x960", f.Width, f.Height)
	}
	if l, r := f.Image.RGBAAt(0, 0), f.Image.RGBAAt(1, 0); l != (color.RGBA{0, 0, 0, 255}) || r != (color.RGBA{200, 200, 200, 255}) {
		t.Errorf("averaged pixels %v %v", l, r)
	}
}

func TestExtractVideoFrameEmptyImage(t *testing.T) {
	withVideoFrameHost(t, &fakeVideoFrames{})
	if _, err := ExtractVideoFrame(context.Background(), videoFile(t), VideoFrameOptions{}); !errors.Is(err, ErrNoVideoFrame) {
		t.Fatalf("no image: %v", err)
	}
}
