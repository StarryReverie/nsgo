//go:build windows

package windows

import (
	"context"
	"math"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/imagedecode"
	"github.com/nsgo-dev/nsgo/internal/platform/imageload"
)

type imageDecodeRequest struct {
	mode           driver.ResizeMode
	view           driver.Size
	natural        driver.Size
	density, scale float64
	limit          int
	nearest, still bool
}

func (r imageDecodeRequest) size(width, height int) (int, int) {
	factor := float64(1)
	if !r.nearest && r.view.Width > 0 && r.view.Height > 0 && r.scale > 0 {
		natural := r.natural
		if natural.Width <= 0 || natural.Height <= 0 {
			d := max(r.density, 1)
			natural = driver.Size{Width: driver.Points(float64(width) / d), Height: driver.Points(float64(height) / d)}
		}
		fit := r.mode.Fit(natural, r.view, driver.ObjectPosition{}).Size
		factor = min(factor, max(float64(fit.Width)/float64(width), float64(fit.Height)/float64(height))*r.scale)
	}
	longest := float64(max(width, height))
	if r.limit > 0 {
		factor = min(factor, float64(r.limit)/longest)
	}
	// Round the longest side up to preserve fractional-DPI sharpness.
	factor = min(math.Ceil(longest*factor)/longest, 1)
	return max(int(math.Round(float64(width)*factor)), 1), max(int(math.Round(float64(height)*factor)), 1)
}

func (w *window) imageDecodeRequest(v *view, s *imageSlot) imageDecodeRequest {
	box := w.imageBox(v.shownStyle(), float32(v.frame.Size.Width), float32(v.frame.Size.Height))
	return imageDecodeRequest{mode: v.image.ResizeMode,
		view:    driver.Size{Width: driver.Points(box.right - box.left), Height: driver.Points(box.bottom - box.top)},
		natural: s.src.Size, density: density(s.src.URI), scale: w.scale, limit: v.image.MaxPixels,
		nearest: v.image.Sampling == driver.ImageSamplingNearest, still: v.image.Still}
}

// refitPicture keeps the displayed picture while a size change of over a
// quarter decodes its replacement. Only image views request reduced pixels,
// leaving canvas source rectangles and shader sampling in source pixels.
func (w *window) refitPicture(v *view, s *imageSlot) {
	pic := s.pic
	if pic == nil || pic.native == nil || s.load != nil || s.redecode != nil {
		return
	}
	request := w.imageDecodeRequest(v, s)
	tw, th := request.size(int(pic.size.Width), int(pic.size.Height))
	if pic.animated() {
		tw, th = imagedecode.AnimationOutputSize(tw, th, len(pic.frames))
	}
	need, have := max(tw, th), max(pic.width, pic.height)
	near := func(a, b int) bool {
		return a == b || (!request.nearest && a*4 >= b*3 && a*4 <= b*5)
	}
	if near(need, have) || (s.asked > 0 && near(need, s.asked)) {
		return
	}
	s.asked = need
	src := s.src
	ctx, cancel := context.WithCancel(context.Background())
	load := &imageLoad{cancel: cancel}
	s.redecode = load
	go func() {
		data, err := imageload.Load(ctx, src, nil)
		var replacement *picture
		if err == nil {
			replacement, err = decodeRequestedImage(ctx, data, request)
		}
		if ctx.Err() != nil {
			replacement.free()
			return
		}
		w.post(func() {
			cancel()
			if s.redecode != load {
				replacement.free()
				return
			}
			s.redecode = nil
			if err != nil || s.pic == nil {
				replacement.free()
				return
			}
			if request != w.imageDecodeRequest(v, s) {
				replacement.free()
				s.asked = 0
				w.redrawView(v)
				return
			}
			s.refit(replacement)
			w.redrawView(v)
		})
	}()
}

// refit replaces decoded pixels while keeping the frame clock's playback state.
func (s *imageSlot) refit(replacement *picture) {
	s.releaseAnimationBitmaps()
	s.animationFailed = nil
	releaseAll(&s.bitmap, &s.blur, &s.canvasTint)
	s.releaseShade()
	s.pic.free()
	s.pic = replacement
	s.frame = min(s.frame, len(s.pic.frames)-1)
}
