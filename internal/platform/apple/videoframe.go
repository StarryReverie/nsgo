//go:build darwin

package apple

import (
	"context"
	"errors"
	"image"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// videoFrameHost decodes core.ExtractVideoFrame's frames with AVFoundation's image generator.
type videoFrameHost struct{}

func init() { driver.VideoFrameHost = videoFrameHost{} }

// videoFrameAV loads AVFoundation for frames off the main thread; loadAVFoundation also registers a view class, which only the main thread does.
var videoFrameAV struct {
	once sync.Once
	ok   bool
}

// ExtractVideoFrame decodes on a goroutine of its own, in an autorelease pool, and waits for it or ctx.
func (videoFrameHost) ExtractVideoFrame(ctx context.Context, path string, at time.Duration, maxEdge int) (driver.DecodedVideoFrame, error) {
	videoFrameAV.once.Do(func() {
		_, err := purego.Dlopen("/System/Library/Frameworks/AVFoundation.framework/AVFoundation", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		videoFrameAV.ok = err == nil
	})
	if !videoFrameAV.ok {
		return driver.DecodedVideoFrame{}, driver.ErrVideoFrameUnsupported
	}
	type result struct {
		frame driver.DecodedVideoFrame
		err   error
	}
	done := make(chan result, 1)
	go WithPool(func() {
		frame, err := generateVideoFrame(path, at, maxEdge)
		done <- result{frame, err}
	})
	select {
	case r := <-done:
		return r.frame, r.err
	case <-ctx.Done():
		return driver.DecodedVideoFrame{}, ctx.Err()
	}
}

// generateVideoFrame asks an AVAssetImageGenerator, which applies the track's transform and scales within maxEdge, for the frame at at, exactly when at is not 0. copyCGImageAtTime is deprecated from macOS 15 and iOS 18 but still works; its asynchronous replacement's completion block takes a CMTime by value, which no block in this backend passes yet.
func generateVideoFrame(path string, at time.Duration, maxEdge int) (driver.DecodedVideoFrame, error) {
	var frame driver.DecodedVideoFrame
	location := objc.ID(Class("NSURL")).Send(sel("fileURLWithPath:"), NSString(path))
	options := objc.ID(Class("NSDictionary")).Send(sel("dictionaryWithObject:forKey:"),
		objc.ID(Class("NSNumber")).Send(sel("numberWithBool:"), true), NSString("AVURLAssetPreferPreciseDurationAndTimingKey"))
	asset := objc.ID(Class("AVURLAsset")).Send(sel("URLAssetWithURL:options:"), location, options)
	if asset == 0 {
		return frame, driver.ErrNoVideoFrame
	}
	tracks := asset.Send(sel("tracksWithMediaType:"), avName("AVMediaTypeVideo"))
	if tracks == 0 || objc.Send[uint](tracks, sel("count")) == 0 {
		return frame, driver.ErrNoVideoFrame
	}
	natural := objc.Send[CGSize](tracks.Send(sel("objectAtIndex:"), uint(0)), sel("naturalSize"))
	frame.Duration = objc.Send[cmTime](asset, sel("duration")).duration()

	generator := objc.ID(Class("AVAssetImageGenerator")).Send(sel("assetImageGeneratorWithAsset:"), asset)
	if generator == 0 {
		return frame, driver.ErrVideoFrameUnsupported
	}
	generator.Send(sel("setAppliesPreferredTrackTransform:"), true)
	if maxEdge > 0 {
		generator.Send(sel("setMaximumSize:"), CGSize{Width: float64(maxEdge), Height: float64(maxEdge)})
	}
	if at > 0 {
		zero := cmTimeOf(0)
		generator.Send(sel("setRequestedTimeToleranceBefore:"), zero)
		generator.Send(sel("setRequestedTimeToleranceAfter:"), zero)
		if frame.Duration > 0 {
			at = min(at, frame.Duration-time.Millisecond)
		}
	}
	var failure objc.ID
	picture := objc.Send[uintptr](generator, sel("copyCGImageAtTime:actualTime:error:"), cmTimeOf(at), uintptr(0), unsafe.Pointer(&failure))
	if picture == 0 {
		if failure != 0 {
			return frame, errors.New("video frame: " + GoString(failure.Send(sel("localizedDescription"))))
		}
		return frame, driver.ErrNoVideoFrame
	}
	defer Release(picture)
	w, h := ImageSize(picture)
	if w <= 0 || h <= 0 {
		return frame, driver.ErrNoVideoFrame
	}
	bitmapsLoaded.Do(loadBitmaps)
	const premultipliedLast = 1
	ctx := cgBitmapContextCreate(0, uintptr(w), uintptr(h), 8, uintptr(w*4), srgb, premultipliedLast)
	if ctx == 0 {
		return frame, errors.New("video frame: cannot make an sRGB bitmap")
	}
	defer Release(ctx)
	cgContextDrawImage(ctx, Rect(0, 0, float64(w), float64(h)), picture)
	data := cgBitmapContextGetData(ctx)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	copy(img.Pix, unsafe.Slice((*byte)(*(*unsafe.Pointer)(unsafe.Pointer(&data))), w*h*4))
	frame.Image = img
	// The generator turned the picture upright; the track's natural size is the coded one, turned too when the picture's shape differs.
	frame.Width, frame.Height = int(natural.Width+0.5), int(natural.Height+0.5)
	if (w > h) != (frame.Width > frame.Height) && frame.Width != frame.Height {
		frame.Width, frame.Height = frame.Height, frame.Width
	}
	return frame, nil
}
