//go:build android || nsgoandroidhost

package android

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// TestVideoFrameReplies checks a request's wait for an older runtime, a decoded reply and a failure.
func TestVideoFrameReplies(t *testing.T) {
	old := videoFrames.surface.Load()
	t.Cleanup(func() { videoFrames.surface.Store(old) })
	host := videoFrameHost{}
	s := &surface{}
	videoFrames.surface.Store(s)
	if _, err := host.ExtractVideoFrame(context.Background(), "/v.mp4", 0, 0); !errors.Is(err, driver.ErrVideoFrameUnsupported) {
		t.Fatalf("a runtime without featVideoFrames: %v", err)
	}

	reply := func(id uint32, failure string, w, h int, pic []byte) []byte {
		var wr writer
		wr.u32(id)
		wr.str(failure)
		wr.u32(uint32(w))
		wr.u32(uint32(h))
		wr.u64(2500)
		return append(wr.buf, pic...)
	}
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.SetRGBA(1, 0, color.RGBA{0, 0, 255, 255})
	var pic bytes.Buffer
	if err := png.Encode(&pic, img); err != nil {
		t.Fatal(err)
	}
	ch := make(chan videoFrameReply, 1)
	videoFrames.mu.Lock()
	if videoFrames.waiting == nil {
		videoFrames.waiting = map[uint32]chan videoFrameReply{}
	}
	videoFrames.waiting[77] = ch
	videoFrames.mu.Unlock()
	videoFrames.deliver(reply(77, "", 1920, 1080, pic.Bytes()))
	got := <-ch
	if got.err != "" || got.width != 1920 || got.height != 1080 || got.duration != 2500*time.Millisecond || !bytes.Equal(got.png, pic.Bytes()) {
		t.Errorf("reply %+v", got)
	}
	videoFrames.deliver(reply(78, "no video", 0, 0, nil))
	videoFrames.mu.Lock()
	_, left := videoFrames.waiting[77]
	videoFrames.mu.Unlock()
	if left {
		t.Error("a delivered request still waits")
	}
}
