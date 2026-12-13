// Package raster shares the desktop backends' headless image decode policy.
package raster

import (
	"context"
	"errors"
	"image"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/imageload"
	"github.com/nsgo-dev/nsgo/internal/platform/svgdecode"
)

// Host adapts one native reader to driver.ImageByteDecoder. Keeping the reader
// behind an interface lets the linker drop it when the app never calls core.
type Host struct {
	Native interface {
		ReadRaster(context.Context, Request) (driver.DecodedImage, error)
	}
	Fallback func(context.Context, Request, error) (driver.DecodedImage, error)
}

// Request carries either Data or an absolute Path. Header is the leading bytes
// of either source. A probe reads dimensions without requesting any pixels.
type Request struct {
	Data, Header []byte
	Path         string
	Probe        bool
	MaxEdge      int
	MaxPixels    int64
}

func (h Host) DecodeImage(ctx context.Context, data []byte, maxEdge int, maxPixels int64) (driver.DecodedImage, error) {
	return h.read(ctx, Request{Data: data, MaxEdge: maxEdge, MaxPixels: maxPixels})
}

func (h Host) DecodeImageFile(ctx context.Context, path string, maxEdge int, maxPixels int64) (driver.DecodedImage, error) {
	return h.read(ctx, Request{Path: path, MaxEdge: maxEdge, MaxPixels: maxPixels})
}

func (h Host) ProbeImage(ctx context.Context, data []byte) (int, int, error) {
	d, err := h.read(ctx, Request{Data: data, Probe: true})
	return d.Width, d.Height, err
}

func (h Host) ProbeImageFile(ctx context.Context, path string) (int, int, error) {
	d, err := h.read(ctx, Request{Path: path, Probe: true})
	return d.Width, d.Height, err
}

func (h Host) read(ctx context.Context, r Request) (driver.DecodedImage, error) {
	done, err := svgdecode.Wait(ctx)
	if err != nil {
		return driver.DecodedImage{}, err
	}
	defer done()
	r.Header = r.Data
	if r.Path != "" {
		file := imageload.LocalFile{Path: r.Path}
		r.Header, err = file.PeekHeader(make([]byte, 4096))
		if err != nil {
			return driver.DecodedImage{}, err
		}
	}
	if len(r.Header) == 0 || driver.IsKTX2(r.Header) || imageload.MaybeSVGHeader(r.Header) {
		return driver.DecodedImage{}, image.ErrFormat
	}
	d, err := h.Native.ReadRaster(ctx, r)
	if err != nil && h.Fallback != nil && ctx.Err() == nil && !errors.Is(err, driver.ErrImageTooLarge) && !errors.Is(err, svgdecode.ErrTooLarge) {
		d, err = h.Fallback(ctx, r, err)
	}
	if ctx.Err() != nil {
		return driver.DecodedImage{}, ctx.Err()
	}
	if errors.Is(err, svgdecode.ErrTooLarge) {
		return driver.DecodedImage{}, driver.ErrImageTooLarge
	}
	return d, err
}

// CheckSize checks original dimensions before a decoder allocates its first frame.
func (r Request) CheckSize(width, height int) error {
	if width <= 0 || height <= 0 {
		return image.ErrFormat
	}
	if r.MaxPixels > 0 && int64(width) > r.MaxPixels/int64(height) {
		return driver.ErrImageTooLarge
	}
	return nil
}
