//go:build !nsgo_noimagedecode

package imagedecode

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/draw"
	"image/gif"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// decodeGIF decodes a GIF's frames composited as browsers show them: on a
// transparent canvas, each frame drawn over what the ones before left, then
// disposed of as it asks.
func decodeGIF(data []byte, still bool) (*Image, error) {
	data, err := LimitGIF(data, still)
	if err != nil {
		return nil, err
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	w, h := g.Config.Width, g.Config.Height
	if err := checkBitmap(w, h); err != nil {
		return nil, err
	}
	outW, outH := AnimationOutputSize(w, h, len(g.Image))
	canvas := image.NewRGBA(image.Rect(0, 0, w, h))
	plays := gifPlays(g.LoopCount)
	if still {
		plays = 0
	}
	img := &Image{
		Width:  outW,
		Height: outH,
		Size:   driver.Size{Width: driver.Points(w), Height: driver.Points(h)},
		Plays:  plays,
	}
	var saved []byte
	for i, m := range g.Image {
		var disposal byte
		if i < len(g.Disposal) {
			disposal = g.Disposal[i]
		}
		if disposal == gif.DisposalPrevious {
			saved = append(saved[:0], canvas.Pix...)
		}
		r := m.Bounds().Intersect(canvas.Rect)
		draw.Draw(canvas, r, m, r.Min, draw.Over)
		var delay time.Duration
		if i < len(g.Delay) {
			delay = time.Duration(g.Delay[i]) * 10 * time.Millisecond
		}
		img.Frames = append(img.Frames, Frame{Pix: snapshotFrame(canvas, outW, outH), Delay: FrameDelay(delay)})
		switch disposal {
		case gif.DisposalBackground:
			// Browsers clear to transparent, not to the background color.
			draw.Draw(canvas, r, image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			copy(canvas.Pix, saved)
		}
	}
	if len(img.Frames) == 1 {
		img.Frames[0].Delay = 0
	}
	return img, nil
}

// gifPlays converts image/gif's LoopCount, which counts repetitions after
// the first play, into plays.
func gifPlays(loops int) int {
	switch {
	case loops == 0:
		return 0
	case loops < 0:
		return 1
	}
	return loops + 1
}

// LimitGIF validates a GIF's screen and frame dimensions before image/gif
// allocates pixel buffers and cuts it after the frames decodeGIF keeps, since
// image/gif decodes all frames at once: 1 when still is set, else MaxFrames or
// fewer when the full-size canvases would exceed MaxAnimationBytes between them;
// decodeGIF downscales what it keeps to fit that budget. It refuses a canvas or
// frame over MaxBitmapPixels, an animation's canvas over MaxPixels, and leaves
// bytes it cannot follow to image/gif to report.
func LimitGIF(data []byte, still bool) ([]byte, error) {
	if len(data) < 13 {
		return data, nil
	}
	w := int(binary.LittleEndian.Uint16(data[6:]))
	h := int(binary.LittleEndian.Uint16(data[8:]))
	if err := checkBitmap(w, h); err != nil {
		return nil, err
	}
	pos := 13
	if data[10]&0x80 != 0 {
		pos += 3 << (data[10]&7 + 1)
	}
	var ends []int // where each complete frame ends
	frames := 0    // image descriptors seen, including a truncated trailing one
	var maxFramePixels int64
scan:
	for pos < len(data) {
		switch data[pos] {
		case 0x21: // an extension: a label and sub-blocks
			pos = skipSubBlocks(data, pos+2)
		case 0x2c: // an image: a descriptor, a color table and sub-blocks
			if pos+10 > len(data) {
				break scan
			}
			fw := int(binary.LittleEndian.Uint16(data[pos+5:]))
			fh := int(binary.LittleEndian.Uint16(data[pos+7:]))
			fp := int64(fw) * int64(fh)
			if fp > MaxBitmapPixels {
				return nil, fmt.Errorf("%w: %d×%d pixels", ErrTooLarge, fw, fh)
			}
			if fp > maxFramePixels {
				maxFramePixels = fp
			}
			frames++
			if pos+11 > len(data) {
				break scan
			}
			packed := data[pos+9]
			pos += 10
			if packed&0x80 != 0 {
				pos += 3 << (packed&7 + 1)
			}
			pos = skipSubBlocks(data, pos+1) // after the LZW code size
			if pos > 0 {
				ends = append(ends, pos)
				if still {
					break scan
				}
			}
		default: // the trailer, or bytes that are no block
			break scan
		}
		if pos < 0 {
			break
		}
	}
	if still && len(ends) >= 1 {
		end := ends[0]
		if end >= len(data) {
			return data, nil
		}
		if data[end] == 0x3b {
			return data[:end+1], nil
		}
		return append(data[:end:end], 0x3b), nil
	}
	pixels := int64(w) * int64(h)
	if !still && frames > 1 && pixels > MaxPixels {
		return nil, fmt.Errorf("%w: a %d×%d animation", ErrTooLarge, w, h)
	}
	keep := min(frames, MaxFrames)
	framePixels := max(pixels, maxFramePixels)
	if framePixels > 0 && int64(keep)*framePixels > MaxAnimationBytes {
		keep = max(1, int(MaxAnimationBytes/framePixels))
	}
	if keep == 0 || keep >= frames || keep > len(ends) {
		return data, nil
	}
	end := ends[keep-1]
	return append(data[:end:end], 0x3b), nil
}

// skipSubBlocks returns where the sub-blocks at pos end, or -1 when the
// data ends first.
func skipSubBlocks(data []byte, pos int) int {
	for pos >= 0 && pos < len(data) {
		n := int(data[pos])
		pos++
		if n == 0 {
			return pos
		}
		pos += n
	}
	return -1
}
