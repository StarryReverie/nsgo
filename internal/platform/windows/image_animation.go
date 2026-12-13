//go:build windows

package windows

import "github.com/nsgo-dev/nsgo/internal/driver"

// Budgets count source bitmap pixels, without driver overhead.
const (
	animationBitmapLimit       = 16 << 20
	deviceAnimationBitmapLimit = 32 << 20
)

type animationBitmaps struct {
	graphics   *gfx
	frames     []*comObject
	colorSpace driver.ImageColorSpace
	bytes      int
}

func (s *imageSlot) stopPlaying() {
	s.playing = false
	s.releaseAnimationBitmaps()
}

func (s *imageSlot) releaseAnimationBitmaps() {
	cache := s.animation
	if cache == nil {
		return
	}
	for _, frame := range cache.frames {
		frame.release()
	}
	delete(cache.graphics.animatedImages, s)
	cache.graphics.animationBytes -= cache.bytes
	s.animation = nil
}

// animationBitmap reserves room for the whole loop so a looping sequence
// cannot churn through a cache smaller than its frame set.
func (s *imageSlot) animationBitmap(graphics *gfx, context *comObject, tint driver.Color) *comObject {
	if graphics == nil || !s.playing || s.pic.plays == 1 || !s.pic.animated() || visible(tint) {
		s.releaseAnimationBitmaps()
		return nil
	}
	colorSpace := s.src.ColorSpace
	if cache := s.animation; cache != nil && (cache.graphics != graphics || cache.colorSpace != colorSpace) {
		s.releaseAnimationBitmaps()
	}
	if s.animationFailed == graphics {
		return nil
	}
	frame := s.shownFrame(tint)
	pixels := s.pic.frames[frame].Pix
	if s.animation == nil {
		count := len(s.pic.frames)
		if len(pixels) > animationBitmapLimit/count {
			return nil
		}
		bytes := count * len(pixels)
		if bytes > deviceAnimationBitmapLimit-graphics.animationBytes {
			return nil
		}
		if graphics.animatedImages == nil {
			graphics.animatedImages = make(map[*imageSlot]struct{})
		}
		graphics.animatedImages[s] = struct{}{}
		graphics.animationBytes += bytes
		s.animation = &animationBitmaps{graphics: graphics, frames: make([]*comObject, count), colorSpace: colorSpace, bytes: bytes}
	}
	cache := s.animation
	if cache.frames[frame] == nil {
		bitmap := pictureBitmap(context, s.pic, pixels, colorSpace)
		if bitmap == nil {
			s.releaseAnimationBitmaps()
			s.animationFailed = graphics
			return nil
		}
		cache.frames[frame] = bitmap
		releaseAll(&s.bitmap)
	}
	return cache.frames[frame]
}
