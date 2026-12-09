//go:build linux && !android

package linux

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
	alphaclips "github.com/nsgo-dev/nsgo/internal/platform/videoalpha/clips"
)

// mostly reports whether channel c (0 red, 1 green, 2 blue) is the brightest of img's average.
func mostly(img *image.RGBA, c int) bool {
	var sum [3]uint64
	for i := 0; i < len(img.Pix); i += 4 {
		for k := range 3 {
			sum[k] += uint64(img.Pix[i+k])
		}
	}
	return sum[c] > sum[(c+1)%3] && sum[c] > sum[(c+2)%3]
}

// TestExtractVideoFrame decodes clips.PiP, H.264 that turns from blue to green at one second, where GStreamer has the elements the pipeline names.
func TestExtractVideoFrame(t *testing.T) {
	for _, name := range []string{"filesrc", "typefind", "decodebin", "videoflip", "videoconvert", "appsink"} {
		if !gstFeature(name) {
			t.Skipf("GStreamer has no %s", name)
		}
	}
	path := filepath.Join(t.TempDir(), "pip.mov")
	if err := os.WriteFile(path, alphaclips.PiP, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	host := driver.VideoFrameHost.(driver.VideoFrameExtractor)

	first, err := host.ExtractVideoFrame(ctx, path, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if b := first.Image.Rect; b.Min != (image.Point{}) || b.Dx() != first.Width || b.Dy() != first.Height || first.Width <= 0 {
		t.Errorf("image %v, size %dx%d", b, first.Width, first.Height)
	}
	if first.Duration <= time.Second || first.Turns != 0 {
		t.Errorf("duration %v, turns %d", first.Duration, first.Turns)
	}
	if !mostly(first.Image, 2) {
		t.Error("the first frame is not blue")
	}
	later, err := host.ExtractVideoFrame(ctx, path, 1500*time.Millisecond, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !mostly(later.Image, 1) {
		t.Error("the frame at 1.5s is not green")
	}

	notVideo := filepath.Join(t.TempDir(), "notes.mp4")
	if err := os.WriteFile(notVideo, []byte("not a video"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := host.ExtractVideoFrame(ctx, notVideo, 0, 0); err == nil || ctx.Err() != nil {
		t.Errorf("a text file gave %v", err)
	}
}
