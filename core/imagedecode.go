package core

import (
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

var (
	// ErrImageDecodeUnsupported means the linked backend provides no image decoder.
	ErrImageDecodeUnsupported = driver.ErrImageDecodeUnsupported
	// ErrImageTooLarge means the source exceeds the pixel budget.
	ErrImageTooLarge = driver.ErrImageTooLarge
)

// DecodeImageOptions bounds a raster decode.
type DecodeImageOptions struct {
	// MaxEdge bounds the longer side in pixels. Zero or less keeps the source size.
	MaxEdge int
	// MaxPixels limits source pixels before scaling. Zero or less uses 1 << 26.
	MaxPixels int64
}

// DecodedImage holds the upright first frame in premultiplied sRGB and its
// original pixel dimensions before scaling.
type DecodedImage struct {
	Image         *image.RGBA
	Width, Height int
}

// DecodeImage reads a raster image with the linked backend's native decoder.
// It needs no view and may be called from any goroutine. Apple uses ImageIO,
// Linux uses glycin and Windows uses WIC. Linux and Windows also try Go codecs.
func DecodeImage(ctx context.Context, data []byte, opts DecodeImageOptions) (DecodedImage, error) {
	host, err := imageDecoder(ctx)
	if err != nil {
		return DecodedImage{}, err
	}
	opts = opts.normalized()
	d, err := host.DecodeImage(ctx, data, opts.MaxEdge, opts.MaxPixels)
	return opts.result(d, err)
}

// DecodeImageFile is DecodeImage for a local file, without reading the whole
// file into Go memory when the native decoder can open it directly.
func DecodeImageFile(ctx context.Context, path string, opts DecodeImageOptions) (DecodedImage, error) {
	host, abs, err := imageFileDecoder(ctx, path)
	if err != nil {
		return DecodedImage{}, err
	}
	opts = opts.normalized()
	d, err := host.DecodeImageFile(ctx, abs, opts.MaxEdge, opts.MaxPixels)
	return opts.result(d, err)
}

// ProbeImage reads the original upright dimensions in pixels without requesting
// a frame. Like DecodeImage it needs no view and may run on any goroutine.
func ProbeImage(ctx context.Context, data []byte) (width, height int, err error) {
	host, err := imageDecoder(ctx)
	if err != nil {
		return 0, 0, err
	}
	return host.ProbeImage(ctx, data)
}

// ProbeImageFile is ProbeImage for a local file.
func ProbeImageFile(ctx context.Context, path string) (width, height int, err error) {
	host, abs, err := imageFileDecoder(ctx, path)
	if err != nil {
		return 0, 0, err
	}
	return host.ProbeImageFile(ctx, abs)
}

func imageDecoder(ctx context.Context) (driver.ImageByteDecoder, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	host, ok := driver.ImageDecodeHost.(driver.ImageByteDecoder)
	if !ok {
		return nil, ErrImageDecodeUnsupported
	}
	return host, nil
}

func imageFileDecoder(ctx context.Context, path string) (driver.ImageByteDecoder, string, error) {
	host, err := imageDecoder(ctx)
	if err != nil {
		return nil, "", err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, "", err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, "", err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, "", errors.New("image decode: expected a non-empty regular file: " + abs)
	}
	return host, abs, nil
}

func (opts DecodeImageOptions) normalized() DecodeImageOptions {
	opts.MaxEdge = max(opts.MaxEdge, 0)
	if opts.MaxPixels <= 0 {
		opts.MaxPixels = 1 << 26
	}
	return opts
}

func (opts DecodeImageOptions) result(d driver.DecodedImage, err error) (DecodedImage, error) {
	if err != nil {
		return DecodedImage{}, err
	}
	if d.Image == nil || d.Image.Rect.Empty() {
		return DecodedImage{}, errors.New("image decode: image has no pixels")
	}
	if d.Width <= 0 || d.Height <= 0 {
		d.Width, d.Height = d.Image.Rect.Dx(), d.Image.Rect.Dy()
	}
	return DecodedImage{Image: fitRGBA(d.Image, opts.MaxEdge), Width: d.Width, Height: d.Height}, nil
}
