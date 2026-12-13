//go:build linux && !android

package linux

import (
	"context"
	"image"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/imagedecode"
	"github.com/nsgo-dev/nsgo/internal/platform/raster"
	"github.com/nsgo-dev/nsgo/internal/platform/raster/gofallback"
)

type imageDecodeHost struct{}

func init() {
	driver.ImageDecodeHost = raster.Host{Native: imageDecodeHost{}, Fallback: gofallback.Read}
}

func (imageDecodeHost) ReadRaster(ctx context.Context, r raster.Request) (driver.DecodedImage, error) {
	var d driver.DecodedImage
	if !glycinReads(imagedecode.Sniff(r.Header)) {
		return d, driver.ErrImageDecodeUnsupported
	}
	if r.Probe {
		var size driver.Size
		var err error
		if r.Path != "" {
			size, err = glycinSizeFile(r.Path)
		} else {
			size, err = glycinSize(r.Data)
		}
		if err != nil {
			return d, err
		}
		d.Width, d.Height = int(size.Width), int(size.Height)
		return d, r.CheckSize(d.Width, d.Height)
	}
	req := decodeRequest{still: true, limit: r.MaxEdge, maxPixels: r.MaxPixels}
	var pic *picture
	var err error
	if r.Path != "" {
		pic, err = glycinDecodeFile(r.Path, req)
	} else {
		pic, err = glycinDecode(r.Data, req)
	}
	if err != nil {
		return d, err
	}
	defer pic.free()
	if err := ctx.Err(); err != nil {
		return d, err
	}
	d.Width, d.Height = pic.sourceSize()
	d.Image = &image.RGBA{Pix: pic.rgbaPix(), Stride: 4 * pic.width, Rect: image.Rect(0, 0, pic.width, pic.height)}
	return d, nil
}
