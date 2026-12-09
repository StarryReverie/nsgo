package core

import (
	"context"
	"errors"
	"image"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

var (
	// ErrVideoFrameUnsupported is returned by ExtractVideoFrame where the platform decodes no video frames.
	ErrVideoFrameUnsupported = driver.ErrVideoFrameUnsupported
	// ErrNoVideoFrame is returned by ExtractVideoFrame for a file with no decodable video.
	ErrNoVideoFrame = driver.ErrNoVideoFrame
)

// VideoFrameOptions say which frame ExtractVideoFrame decodes and how large.
type VideoFrameOptions struct {
	// At is the frame's position; zero or less is the first frame, and a position past the end the last.
	At time.Duration
	// MaxEdge bounds the image's longer side in pixels; zero keeps the video's size.
	MaxEdge int
}

// VideoFrame is an upright frame of a video, Image, with the video's display size before MaxEdge scaled it and its length, 0 when unknown.
type VideoFrame struct {
	Image         *image.RGBA
	Width, Height int
	Duration      time.Duration
}

// ExtractVideoFrame decodes a frame of the local video file at path with the platform's own decoders: AVFoundation on Apple platforms, GStreamer on Linux, Media Foundation on Windows and MediaMetadataRetriever on Android. It needs no view and may be called from any goroutine; it returns ErrVideoFrameUnsupported elsewhere.
func ExtractVideoFrame(ctx context.Context, path string, opts VideoFrameOptions) (VideoFrame, error) {
	if err := ctx.Err(); err != nil {
		return VideoFrame{}, err
	}
	host, ok := driver.VideoFrameHost.(driver.VideoFrameExtractor)
	if !ok {
		return VideoFrame{}, ErrVideoFrameUnsupported
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return VideoFrame{}, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return VideoFrame{}, err
	}
	if info.IsDir() {
		return VideoFrame{}, errors.New("video frame: " + abs + " is a directory")
	}
	maxEdge := max(opts.MaxEdge, 0)
	d, err := host.ExtractVideoFrame(ctx, abs, max(opts.At, 0), maxEdge)
	if err != nil {
		return VideoFrame{}, err
	}
	if d.Image == nil || d.Image.Rect.Empty() {
		return VideoFrame{}, ErrNoVideoFrame
	}
	img := fitRGBA(turnRGBA(d.Image, d.Turns), maxEdge)
	w, h := d.Width, d.Height
	if w <= 0 || h <= 0 {
		w, h = img.Rect.Dx(), img.Rect.Dy()
	}
	return VideoFrame{Image: img, Width: w, Height: h, Duration: max(d.Duration, 0)}, nil
}

// turnRGBA returns src turned clockwise by turns quarter turns, src itself for none.
func turnRGBA(src *image.RGBA, turns int) *image.RGBA {
	turns = (turns%4 + 4) % 4
	if turns == 0 {
		return src
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dw, dh := w, h
	if turns != 2 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range h {
		row := src.Pix[src.PixOffset(src.Rect.Min.X, src.Rect.Min.Y+y):]
		for x := range w {
			var dx, dy int
			switch turns {
			case 1:
				dx, dy = h-1-y, x
			case 2:
				dx, dy = w-1-x, h-1-y
			case 3:
				dx, dy = y, w-1-x
			}
			copy(dst.Pix[dy*dst.Stride+dx*4:dy*dst.Stride+dx*4+4], row[x*4:x*4+4])
		}
	}
	return dst
}

// fitRGBA returns src averaged down so its longer side is at most maxEdge pixels, src itself when it fits or maxEdge is 0.
func fitRGBA(src *image.RGBA, maxEdge int) *image.RGBA {
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	if maxEdge <= 0 || max(sw, sh) <= maxEdge {
		return src
	}
	scale := float64(maxEdge) / float64(max(sw, sh))
	dw := max(int(math.Round(float64(sw)*scale)), 1)
	dh := max(int(math.Round(float64(sh)*scale)), 1)
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for dy := range dh {
		y0, y1 := dy*sh/dh, max((dy+1)*sh/dh, dy*sh/dh+1)
		for dx := range dw {
			x0, x1 := dx*sw/dw, max((dx+1)*sw/dw, dx*sw/dw+1)
			var sum [4]int
			for y := y0; y < y1; y++ {
				row := src.Pix[src.PixOffset(src.Rect.Min.X+x0, src.Rect.Min.Y+y):]
				for i := 0; i < (x1-x0)*4; i += 4 {
					sum[0] += int(row[i])
					sum[1] += int(row[i+1])
					sum[2] += int(row[i+2])
					sum[3] += int(row[i+3])
				}
			}
			n := (y1 - y0) * (x1 - x0)
			o := dy*dst.Stride + dx*4
			for c := range 4 {
				dst.Pix[o+c] = uint8((sum[c] + n/2) / n)
			}
		}
	}
	return dst
}
