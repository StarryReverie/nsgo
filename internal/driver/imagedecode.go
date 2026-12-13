package driver

import (
	"context"
	"errors"
	"fmt"
	"image"
)

// DecodedImage holds the upright first frame and the source dimensions before scaling.
type DecodedImage struct {
	Image         *image.RGBA
	Width, Height int
}

var (
	ErrImageDecodeUnsupported = fmt.Errorf("image decode: %w", errors.ErrUnsupported)
	ErrImageTooLarge          = errors.New("image decode: image exceeds pixel limit")
)

// ImageDecodeHost is an ImageByteDecoder where a backend registers one. As with
// VideoFrameHost, the type assertion in core keeps unused methods unlinked.
var ImageDecodeHost any

// ImageByteDecoder reads raster images from any goroutine. File paths are absolute.
type ImageByteDecoder interface {
	DecodeImage(ctx context.Context, data []byte, maxEdge int, maxPixels int64) (DecodedImage, error)
	DecodeImageFile(ctx context.Context, path string, maxEdge int, maxPixels int64) (DecodedImage, error)
	ProbeImage(ctx context.Context, data []byte) (width, height int, err error)
	ProbeImageFile(ctx context.Context, path string) (width, height int, err error)
}
