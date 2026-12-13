//go:build windows

package windows

import (
	"context"
	"image"
	"image/draw"
	"runtime"

	xdraw "golang.org/x/image/draw"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/imagedecode"
)

// decodeWICWebP composes full-resolution frames before shrinking each
// snapshot, keeping both the canvas and retained pixels outside Go's heap.
func decodeWICWebP(ctx context.Context, factory *comObject, animation *imagedecode.WebPAnimation, request imageDecodeRequest) (*picture, error) {
	width, height := animation.Width, animation.Height
	count := len(animation.Frames)
	outWidth, outHeight := request.size(width, height)
	if count > 1 {
		outWidth, outHeight = imagedecode.AnimationOutputSize(outWidth, outHeight, count)
	}
	pic, err := newWICPicture(outWidth, outHeight, count, driver.Size{Width: driver.Points(width), Height: driver.Points(height)})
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
	pic.plays = animation.Plays
	mem, pixels, err := allocateWICPixels(width * height * 4)
	if err != nil {
		return nil, err
	}
	defer freeWICPixels(mem)
	clear(pixels)
	canvas := &image.RGBA{Pix: pixels, Stride: width * 4, Rect: image.Rect(0, 0, width, height)}
	for i, chunk := range animation.Frames {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		frame, err := imagedecode.ParseWebPFrame(chunk)
		if err != nil {
			return nil, err
		}
		if err := compositeWICWebPFrame(ctx, factory, canvas, frame); err != nil {
			return nil, err
		}
		if outWidth == width && outHeight == height {
			copy(pic.frames[i].Pix, canvas.Pix)
		} else {
			dst := &image.RGBA{Pix: pic.frames[i].Pix, Stride: outWidth * 4, Rect: image.Rect(0, 0, outWidth, outHeight)}
			xdraw.BiLinear.Scale(dst, dst.Rect, canvas, canvas.Rect, draw.Src, nil)
		}
		if count > 1 {
			pic.frames[i].Delay = imagedecode.FrameDelay(frame.Delay)
		}
		if frame.Dispose {
			draw.Draw(canvas, frame.Rect.Intersect(canvas.Rect), image.Transparent, image.Point{}, draw.Src)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	success = true
	return pic, nil
}

func compositeWICWebPFrame(ctx context.Context, factory *comObject, canvas *image.RGBA, frame imagedecode.WebPFrame) error {
	decoded, err := decodeWICBitmap(ctx, factory, frame.Data, imageDecodeRequest{})
	if err != nil {
		return err
	}
	defer decoded.free()
	if decoded.width != frame.Rect.Dx() || decoded.height != frame.Rect.Dy() {
		return imagedecode.ErrFormat
	}
	bitmap := &image.RGBA{Pix: decoded.frames[0].Pix, Stride: decoded.width * 4, Rect: frame.Rect}
	op := draw.Over
	if !frame.Blend {
		op = draw.Src
	}
	draw.Draw(canvas, frame.Rect.Intersect(canvas.Rect), bitmap, frame.Rect.Min, op)
	return nil
}
