package driver

import (
	"context"
	"errors"
	"fmt"
	"image"
	"time"
)

// DecodedVideoFrame is a frame a backend decoded from a video file for core.ExtractVideoFrame: Image as the decoder gave it, Turns the clockwise quarter turns that make it upright, and the video's upright display size and length.
type DecodedVideoFrame struct {
	Image         *image.RGBA
	Turns         int
	Width, Height int
	Duration      time.Duration
}

var (
	// ErrVideoFrameUnsupported is returned where the platform decodes no video frames.
	ErrVideoFrameUnsupported = fmt.Errorf("video frame: %w", errors.ErrUnsupported)
	// ErrNoVideoFrame is returned for a file with no decodable video.
	ErrNoVideoFrame = errors.New("video frame: the file has no decodable video")
)

// VideoFrameHost is set by the backend when the program links it to a value implementing VideoFrameExtractor; it stays nil elsewhere. core.ExtractVideoFrame type-asserts it and calls the method, so, as with GPUHeadlessHost, a program that never extracts a frame links none of the decoding.
var VideoFrameHost any

// VideoFrameExtractor decodes the frame at at of the local video file at the absolute path, from any goroutine. A backend that can scale while decoding keeps the image within maxEdge pixels a side when maxEdge is not 0; core scales what is still larger.
type VideoFrameExtractor interface {
	ExtractVideoFrame(ctx context.Context, path string, at time.Duration, maxEdge int) (DecodedVideoFrame, error)
}
