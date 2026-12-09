//go:build linux && !android

package linux

import (
	"context"
	"errors"
	"image"
	"runtime"
	"time"
	"unsafe"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// videoFrameHost decodes core.ExtractVideoFrame's frames with GStreamer, the library the backend's sounds and code scanner use.
type videoFrameHost struct{}

func init() { driver.VideoFrameHost = videoFrameHost{} }

const (
	gstStateChangeSuccess   = 1
	gstStateChangeNoPreroll = 3
	gstSeekKeyUnit          = 1 << 2
	// videoFrameTimeout bounds a decode whose context has no deadline.
	videoFrameTimeout = 30 * time.Second
)

// ExtractVideoFrame prerolls a paused pipeline, after a seek to at when asked, and copies the frame its sink holds. videoflip turns the frame upright by the stream's orientation tag.
func (videoFrameHost) ExtractVideoFrame(ctx context.Context, path string, at time.Duration, _ int) (driver.DecodedVideoFrame, error) {
	var frame driver.DecodedVideoFrame
	pipeline, message := soundPipeline("filesrc name=src ! decodebin ! videoflip video-direction=auto ! videoconvert ! video/x-raw,format=BGRA ! appsink name=sink sync=false max-buffers=1")
	if pipeline == 0 {
		return frame, errors.New("video frame: " + message)
	}
	defer func() {
		gstElementSetState(pipeline, gstStateNull)
		gstObjectUnref(pipeline)
	}()
	src := gstBinGetByName(pipeline, cstr("src"))
	sink := gstBinGetByName(pipeline, cstr("sink"))
	bus := gstElementGetBus(pipeline)
	defer func() {
		for _, o := range []uintptr{src, sink, bus} {
			if o != 0 {
				gstObjectUnref(o)
			}
		}
	}()
	if src == 0 || sink == 0 || bus == 0 {
		return frame, errors.New("video frame: GStreamer did not make the pipeline's elements")
	}
	location := cstr(path)
	gObjectSetPtr(src, cstr("location"), uintptr(unsafe.Pointer(location)), 0)
	runtime.KeepAlive(location)

	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(videoFrameTimeout)
	}
	if gstElementSetState(pipeline, gstStatePaused) == gstStateChangeFail {
		return frame, videoFrameFailure(bus)
	}
	if err := prerollVideoFrame(ctx, pipeline, bus, deadline); err != nil {
		return frame, err
	}
	var length int64
	if gstElementQueryDuration(pipeline, gstFormatTime, &length) != 0 && length > 0 {
		frame.Duration = time.Duration(length)
	}
	if at > 0 {
		target := at.Nanoseconds()
		if length > 0 {
			target = min(target, length-int64(time.Millisecond))
		}
		if gstElementSeekSimple(pipeline, gstFormatTime, gstSeekFlush|gstSeekAccurate, target) == 0 {
			gstElementSeekSimple(pipeline, gstFormatTime, gstSeekFlush|gstSeekKeyUnit, target)
		}
		if err := prerollVideoFrame(ctx, pipeline, bus, deadline); err != nil {
			return frame, err
		}
	}
	sample := gstAppSinkTryPullPreroll(sink, uint64(time.Second))
	if sample == 0 {
		return frame, videoFrameFailure(bus)
	}
	pix, w, h := extractSampleBGRA(sample)
	gstMiniObjectUnref(sample)
	if len(pix) == 0 {
		return frame, driver.ErrNoVideoFrame
	}
	for i := 0; i < len(pix); i += 4 {
		pix[i], pix[i+2], pix[i+3] = pix[i+2], pix[i], 0xff
	}
	frame.Image = &image.RGBA{Pix: pix, Stride: w * 4, Rect: image.Rect(0, 0, w, h)}
	frame.Width, frame.Height = w, h
	return frame, nil
}

// prerollVideoFrame waits until the paused pipeline holds a frame, failing on an error, the end of the stream, ctx or deadline.
func prerollVideoFrame(ctx context.Context, pipeline, bus uintptr, deadline time.Time) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if message := soundBusError(bus); message != "" {
			return errors.New("video frame: " + message)
		}
		if eos := gstBusPopFiltered(bus, gstMessageEOS); eos != 0 {
			gstMiniObjectUnref(eos)
			return driver.ErrNoVideoFrame
		}
		var state, pending int32
		switch gstElementGetState(pipeline, &state, &pending, uint64(50*time.Millisecond)) {
		case gstStateChangeFail:
			return videoFrameFailure(bus)
		case gstStateChangeSuccess, gstStateChangeNoPreroll:
			if state == gstStatePaused {
				return nil
			}
		}
		if time.Now().After(deadline) {
			return context.DeadlineExceeded
		}
	}
}

// videoFrameFailure is GStreamer's error on bus, or ErrNoVideoFrame when it posted none.
func videoFrameFailure(bus uintptr) error {
	if message := soundBusError(bus); message != "" {
		return errors.New("video frame: " + message)
	}
	return driver.ErrNoVideoFrame
}
