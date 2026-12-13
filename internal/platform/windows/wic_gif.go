//go:build windows

package windows

import (
	"context"
	"errors"
	"image"
	"image/draw"
	"runtime"
	"time"
	"unsafe"

	xdraw "golang.org/x/image/draw"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/imagedecode"
)

const (
	wicDecoderMetadata   = 8
	wicDecoderFrameCount = 12
	wicFrameMetadata     = 8
	wicMetadataByName    = 5
)

func wicGIFNumber(reader *comObject, name string, optional bool) (int, error) {
	var value propVariantInt64
	defer propVariantClear.Call(uintptr(unsafe.Pointer(&value)))
	if hr := reader.call(wicMetadataByName, uintptr(unsafe.Pointer(wide(name))), uintptr(unsafe.Pointer(&value))); failed(hr) {
		const propertyNotFound = 0x88982f40
		if optional && uint32(hr) == propertyNotFound {
			return 0, nil
		}
		return 0, hresultError("windows: read GIF metadata "+name, hr)
	}
	switch value.vt {
	case 17: // VT_UI1
		return int(uint8(value.value)), nil
	case 18: // VT_UI2
		return int(uint16(value.value)), nil
	}
	return 0, errors.New("windows: unexpected GIF metadata type for " + name)
}

func decodeWICGIF(ctx context.Context, decoder *comObject, data []byte, request imageDecodeRequest) (*picture, error) {
	var metadata *comObject
	if hr := decoder.call(wicDecoderMetadata, uintptr(unsafe.Pointer(&metadata))); failed(hr) {
		return nil, hresultError("windows: read GIF screen metadata", hr)
	}
	defer metadata.release()
	width, err := wicGIFNumber(metadata, "/logscrdesc/Width", false)
	if err != nil {
		return nil, err
	}
	height, err := wicGIFNumber(metadata, "/logscrdesc/Height", false)
	if err != nil {
		return nil, err
	}
	var frames uint32
	if hr := decoder.call(wicDecoderFrameCount, uintptr(unsafe.Pointer(&frames))); failed(hr) {
		return nil, hresultError("windows: count GIF frames", hr)
	}
	if width <= 0 || height <= 0 || frames == 0 {
		return nil, imagedecode.ErrFormat
	}
	if int64(width)*int64(height) > imagedecode.MaxBitmapPixels {
		return nil, imagedecode.ErrTooLarge
	}
	count := min(int(frames), imagedecode.MaxFrames)
	if request.still {
		count = 1
	}
	if count > 1 && int64(width)*int64(height) > imagedecode.MaxPixels {
		return nil, imagedecode.ErrTooLarge
	}
	outputWidth, outputHeight := request.size(width, height)
	if count > 1 {
		outputWidth, outputHeight = imagedecode.AnimationOutputSize(outputWidth, outputHeight, count)
	}
	// Compose at source resolution so local frame edges and disposal stay exact.
	pic, err := newWICPicture(outputWidth, outputHeight, count, driver.Size{Width: driver.Points(width), Height: driver.Points(height)})
	if err != nil {
		return nil, err
	}
	defer runtime.KeepAlive(pic)
	success := false
	defer func() {
		if !success {
			pic.free()
		}
	}()
	pic.plays = imagedecode.Plays(data)
	if request.still {
		pic.plays = 0
	}
	canvasBytes := width * height * 4
	bufferBytes := canvasBytes
	if count > 1 {
		bufferBytes *= 2
	}
	mem, pixels, err := allocateWICPixels(bufferBytes)
	if err != nil {
		return nil, err
	}
	defer freeWICPixels(mem)
	clear(pixels[:canvasBytes])
	canvas := &image.RGBA{Pix: pixels[:canvasBytes:canvasBytes], Stride: width * 4, Rect: image.Rect(0, 0, width, height)}
	saved := pixels[canvasBytes:]
	for i := range count {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		frame, err := compositeWICGIFFrame(decoder, i, canvas, saved)
		if err != nil {
			return nil, err
		}
		if outputWidth == width && outputHeight == height {
			copy(pic.frames[i].Pix, canvas.Pix)
		} else {
			dst := &image.RGBA{Pix: pic.frames[i].Pix, Stride: outputWidth * 4, Rect: image.Rect(0, 0, outputWidth, outputHeight)}
			xdraw.BiLinear.Scale(dst, dst.Rect, canvas, canvas.Rect, draw.Src, nil)
		}
		if count > 1 {
			pic.frames[i].Delay = imagedecode.FrameDelay(frame.delay)
		}
		switch frame.disposal {
		case 2:
			draw.Draw(canvas, frame.rect.Intersect(canvas.Rect), image.Transparent, image.Point{}, draw.Src)
		case 3:
			copy(canvas.Pix, saved)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	success = true
	return pic, nil
}

type wicGIFFrame struct {
	rect     image.Rectangle
	delay    time.Duration
	disposal int
}

func compositeWICGIFFrame(decoder *comObject, index int, canvas *image.RGBA, saved []byte) (wicGIFFrame, error) {
	var frame *comObject
	if hr := decoder.call(wicDecoderFrame, uintptr(index), uintptr(unsafe.Pointer(&frame))); failed(hr) {
		return wicGIFFrame{}, hresultError("windows: read GIF frame", hr)
	}
	defer frame.release()
	var metadata *comObject
	if hr := frame.call(wicFrameMetadata, uintptr(unsafe.Pointer(&metadata))); failed(hr) {
		return wicGIFFrame{}, hresultError("windows: read GIF frame metadata", hr)
	}
	defer metadata.release()
	left, err := wicGIFNumber(metadata, "/imgdesc/Left", false)
	if err != nil {
		return wicGIFFrame{}, err
	}
	top, err := wicGIFNumber(metadata, "/imgdesc/Top", false)
	if err != nil {
		return wicGIFFrame{}, err
	}
	delay, err := wicGIFNumber(metadata, "/grctlext/Delay", true)
	if err != nil {
		return wicGIFFrame{}, err
	}
	disposal, err := wicGIFNumber(metadata, "/grctlext/Disposal", true)
	if err != nil {
		return wicGIFFrame{}, err
	}
	var width, height uint32
	if hr := frame.call(wicSourceSize, uintptr(unsafe.Pointer(&width)), uintptr(unsafe.Pointer(&height))); failed(hr) {
		return wicGIFFrame{}, hresultError("windows: read GIF frame size", hr)
	}
	if width == 0 || height == 0 || uint64(width)*uint64(height) > imagedecode.MaxBitmapPixels {
		return wicGIFFrame{}, imagedecode.ErrTooLarge
	}
	var source *comObject
	if hr, _, _ := wicConvertBitmapSource.Call(uintptr(unsafe.Pointer(&guidWICPixelFormat32bppPBGRA)), frame.ptr(), uintptr(unsafe.Pointer(&source))); failed(hr) {
		return wicGIFFrame{}, hresultError("windows: convert GIF frame", hr)
	}
	defer source.release()
	mem, pixels, err := allocateWICPixels(int(width) * int(height) * 4)
	if err != nil {
		return wicGIFFrame{}, err
	}
	defer freeWICPixels(mem)
	if hr := source.call(wicSourceCopyPixels, 0, uintptr(width)*4, uintptr(len(pixels)), mem); failed(hr) {
		return wicGIFFrame{}, hresultError("windows: decode GIF frame", hr)
	}
	if disposal == 3 {
		copy(saved, canvas.Pix)
	}
	rect := image.Rect(left, top, left+int(width), top+int(height))
	frameImage := &image.RGBA{Pix: pixels, Stride: int(width) * 4, Rect: rect}
	draw.Draw(canvas, rect.Intersect(canvas.Rect), frameImage, rect.Min, draw.Over)
	return wicGIFFrame{rect: rect, delay: time.Duration(delay) * 10 * time.Millisecond, disposal: disposal}, nil
}
