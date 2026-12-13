//go:build darwin

package apple

import (
	"context"
	"image"
	"math"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/raster"
)

type imageDecodeHost struct{}

func init() { driver.ImageDecodeHost = raster.Host{Native: imageDecodeHost{}} }

func (imageDecodeHost) ReadRaster(ctx context.Context, r raster.Request) (d driver.DecodedImage, err error) {
	WithPool(func() { d, err = readImageIO(ctx, r) })
	return d, err
}

func readImageIO(ctx context.Context, r raster.Request) (driver.DecodedImage, error) {
	var d driver.DecodedImage
	ensureImageIO()
	var src uintptr
	if r.Path != "" {
		url := cfFileURL(r.Path)
		if url == 0 {
			return d, image.ErrFormat
		}
		defer Release(url)
		src = cgImageSourceCreateWithURL(url, 0)
	} else {
		data := cfDataCreate(0, &r.Data[0], len(r.Data))
		defer Release(data)
		src = cgImageSourceCreateWithData(data, 0)
	}
	if src == 0 {
		return d, image.ErrFormat
	}
	defer Release(src)
	w, h, err := imageSourceDimensions(src)
	if err != nil {
		return d, err
	}
	width, height := int(math.Round(w)), int(math.Round(h))
	if err := r.CheckSize(width, height); err != nil {
		return d, err
	}
	d.Width, d.Height = width, height
	if r.Probe || ctx.Err() != nil {
		return d, ctx.Err()
	}
	opts := thumbnailOptions(request{limit: r.MaxEdge}.maxPixels(w, h))
	defer Release(opts)
	img := cgImageSourceCreateThumbnail(src, 0, opts)
	if img == 0 {
		return driver.DecodedImage{}, image.ErrFormat
	}
	defer Release(img)
	bitmap, err := copyStillRGBA(img)
	if err != nil {
		return driver.DecodedImage{}, err
	}
	d.Image = &image.RGBA{Pix: bitmap.Pix, Stride: 4 * bitmap.Width, Rect: image.Rect(0, 0, bitmap.Width, bitmap.Height)}
	return d, nil
}
