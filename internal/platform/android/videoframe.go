//go:build android || nsgoandroidhost

package android

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// videoFrameHost asks the runtime's MediaMetadataRetriever for core.ExtractVideoFrame's frames.
type videoFrameHost struct{}

func init() { driver.VideoFrameHost = videoFrameHost{} }

// videoFrameRequests are the process's frame requests: the surface they go through, the last connected, as a request belongs to no view, and the replies they wait for by ID.
type videoFrameRequests struct {
	surface atomic.Pointer[surface]
	mu      sync.Mutex
	next    uint32
	waiting map[uint32]chan videoFrameReply
}

var videoFrames videoFrameRequests

type videoFrameReply struct {
	err           string
	width, height int
	duration      time.Duration
	png           []byte
}

// ExtractVideoFrame sends extVideoFrame to a runtime that reads it and waits for its reply or ctx.
func (videoFrameHost) ExtractVideoFrame(ctx context.Context, path string, at time.Duration, maxEdge int) (driver.DecodedVideoFrame, error) {
	var frame driver.DecodedVideoFrame
	s := videoFrames.surface.Load()
	if s == nil || s.protocolFeatures.Load()&featVideoFrames == 0 {
		return frame, driver.ErrVideoFrameUnsupported
	}
	reply := make(chan videoFrameReply, 1)
	videoFrames.mu.Lock()
	videoFrames.next++
	id := videoFrames.next
	if videoFrames.waiting == nil {
		videoFrames.waiting = map[uint32]chan videoFrameReply{}
	}
	videoFrames.waiting[id] = reply
	videoFrames.mu.Unlock()
	defer func() {
		videoFrames.mu.Lock()
		delete(videoFrames.waiting, id)
		videoFrames.mu.Unlock()
	}()
	if err := s.sendExtended(extVideoFrame, func(w *writer) {
		w.u32(id)
		w.u64(uint64(at.Milliseconds()))
		w.u32(uint32(maxEdge))
		w.str(path)
	}); err != nil {
		return frame, driver.ErrVideoFrameUnsupported
	}
	var r videoFrameReply
	select {
	case r = <-reply:
	case <-ctx.Done():
		return frame, ctx.Err()
	}
	switch r.err {
	case "":
	case "no video":
		return frame, driver.ErrNoVideoFrame
	default:
		return frame, errors.New("video frame: " + r.err)
	}
	decoded, err := png.Decode(bytes.NewReader(r.png))
	if err != nil {
		return frame, errors.New("video frame: the runtime's frame is not a PNG: " + err.Error())
	}
	img, ok := decoded.(*image.RGBA)
	if !ok {
		img = image.NewRGBA(image.Rect(0, 0, decoded.Bounds().Dx(), decoded.Bounds().Dy()))
		draw.Draw(img, img.Rect, decoded, decoded.Bounds().Min, draw.Src)
	}
	frame.Image, frame.Width, frame.Height, frame.Duration = img, r.width, r.height, r.duration
	return frame, nil
}

// deliver hands a msgVideoFrameReply to the request waiting for it, and drops one whose request gave up.
func (v *videoFrameRequests) deliver(payload []byte) {
	rd := reader{buf: payload}
	id := rd.u32()
	r := videoFrameReply{err: rd.str()}
	r.width, r.height = int(rd.u32()), int(rd.u32())
	r.duration = time.Duration(rd.u64()) * time.Millisecond
	r.png = rd.buf
	v.mu.Lock()
	reply := v.waiting[id]
	delete(v.waiting, id)
	v.mu.Unlock()
	if reply != nil {
		reply <- r
	}
}
