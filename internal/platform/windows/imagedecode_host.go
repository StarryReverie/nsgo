//go:build windows

package windows

import (
	"bytes"
	"context"
	"image"
	"os"
	"runtime"
	"unsafe"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/imagedecode"
	"github.com/nsgo-dev/nsgo/internal/platform/picked"
	"github.com/nsgo-dev/nsgo/internal/platform/raster"
	"github.com/nsgo-dev/nsgo/internal/platform/raster/gofallback"
)

type imageDecodeHost struct{}

func init() {
	driver.ImageDecodeHost = raster.Host{Native: imageDecodeHost{}, Fallback: gofallback.Read}
}

func (imageDecodeHost) ReadRaster(ctx context.Context, r raster.Request) (driver.DecodedImage, error) {
	var d driver.DecodedImage
	if wicDisabled() {
		return d, driver.ErrImageDecodeUnsupported
	}
	format := imagedecode.Sniff(r.Header)
	if format == imagedecode.WebP && !wicMayDecodeWebP() {
		return d, driver.ErrImageDecodeUnsupported
	}
	factory, closeFactory, err := openWICFactory()
	if err != nil {
		return d, err
	}
	defer closeFactory()

	var decoder *comObject
	var closeDecoder func()
	if r.Path != "" {
		const (
			genericRead                    = 0x80000000
			wicDecodeMetadataCacheOnDemand = 0
		)
		if hr := factory.call(
			wicFactoryCreateDecoderFromFilename,
			uintptr(unsafe.Pointer(wide(r.Path))),
			0,
			genericRead,
			wicDecodeMetadataCacheOnDemand,
			uintptr(unsafe.Pointer(&decoder)),
		); failed(hr) || decoder == nil {
			return d, hresultError("wic: CreateDecoderFromFilename", hr)
		}
		closeDecoder = decoder.release
	} else {
		decoder, closeDecoder, err = openWICDecoder(factory, r.Data)
		if err != nil {
			return d, err
		}
	}
	defer closeDecoder()

	frame, err := wicFirstFrame(decoder)
	if err != nil {
		return d, err
	}
	defer frame.release()

	w, h, err := wicFrameSize(frame)
	if err != nil {
		return d, err
	}
	turn := 1
	if format == imagedecode.JPEG {
		if r.Path != "" {
			if f, oerr := os.Open(r.Path); oerr == nil {
				turn = picked.JPEGOrientation(f)
				_ = f.Close()
			}
		} else {
			turn = picked.JPEGOrientation(bytes.NewReader(r.Data))
		}
	}
	uprightW, uprightH := int(w), int(h)
	if turn >= 5 {
		uprightW, uprightH = uprightH, uprightW
	}
	if err := r.CheckSize(uprightW, uprightH); err != nil {
		return d, err
	}
	d.Width, d.Height = uprightW, uprightH
	if r.Probe || ctx.Err() != nil {
		return d, ctx.Err()
	}

	var source *comObject
	if hr, _, _ := wicConvertBitmapSource.Call(uintptr(unsafe.Pointer(&guidWICPixelFormat32bppPBGRA)), frame.ptr(), uintptr(unsafe.Pointer(&source))); failed(hr) || source == nil {
		return driver.DecodedImage{}, hresultError("windows: convert image pixels", hr)
	}
	defer source.release()

	outW, outH := (imageDecodeRequest{limit: r.MaxEdge, still: true}).size(int(w), int(h))
	if outW != int(w) || outH != int(h) {
		var scaler *comObject
		if hr := factory.call(wicCreateScaler, uintptr(unsafe.Pointer(&scaler))); failed(hr) || scaler == nil {
			return driver.DecodedImage{}, hresultError("windows: create image scaler", hr)
		}
		defer scaler.release()
		const interpolationFant = 3
		if hr := scaler.call(wicScalerInitialize, source.ptr(), uintptr(outW), uintptr(outH), interpolationFant); failed(hr) {
			return driver.DecodedImage{}, hresultError("windows: scale image", hr)
		}
		source = scaler
	}
	if err := ctx.Err(); err != nil {
		return driver.DecodedImage{}, err
	}
	pix := make([]byte, outW*outH*4)
	if hr := source.call(wicSourceCopyPixels, 0, uintptr(outW)*4, uintptr(len(pix)), uintptr(unsafe.Pointer(&pix[0]))); failed(hr) {
		return driver.DecodedImage{}, hresultError("windows: decode image pixels", hr)
	}
	runtime.KeepAlive(pix)
	for i := 0; i+3 < len(pix); i += 4 {
		pix[i], pix[i+2] = pix[i+2], pix[i]
	}
	img := &image.RGBA{Pix: pix, Stride: outW * 4, Rect: image.Rect(0, 0, outW, outH)}
	if turn > 1 {
		img = picked.Orient(img, turn)
	}
	d.Image = img
	return d, nil
}
