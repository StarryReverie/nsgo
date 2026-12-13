//go:build !nsgo_noimagedecode

package imagedecode

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/draw"
	"image/png"
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

var (
	errAPNG = errors.New("imagedecode: invalid APNG")
	pngSig  = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
)

type pngChunk struct {
	typ  string
	data []byte
}

func readPNGChunks(data []byte) ([]pngChunk, bool) {
	if len(data) < len(pngSig) || !bytes.Equal(data[:8], pngSig) {
		return nil, false
	}
	b := data[8:]
	var chunks []pngChunk
	for len(b) >= 12 {
		n := binary.BigEndian.Uint32(b[:4])
		if uint64(n)+12 > uint64(len(b)) {
			break
		}
		typ := string(b[4:8])
		end := 8 + int(n)
		chunks = append(chunks, pngChunk{typ: typ, data: b[8:end]})
		b = b[end+4:]
		if typ == "IEND" {
			break
		}
	}
	return chunks, len(chunks) > 0
}

func writePNGChunk(buf *bytes.Buffer, typ string, data []byte) {
	var hdr [8]byte
	binary.BigEndian.PutUint32(hdr[:4], uint32(len(data)))
	copy(hdr[4:8], typ)
	buf.Write(hdr[:])
	buf.Write(data)
	h := crc32.NewIEEE()
	_, _ = h.Write(hdr[4:8])
	_, _ = h.Write(data)
	var crc [4]byte
	binary.BigEndian.PutUint32(crc[:], h.Sum32())
	buf.Write(crc[:])
}

type apngFrameSpec struct {
	seq       uint32
	w, h      uint32
	x, y      uint32
	delay     time.Duration
	disposeOp byte
	blendOp   byte
	usesIDAT  bool
	idats     [][]byte
}

func parseFCTL(d []byte) (apngFrameSpec, error) {
	if len(d) < 26 {
		return apngFrameSpec{}, errAPNG
	}
	seq := binary.BigEndian.Uint32(d[0:4])
	w := binary.BigEndian.Uint32(d[4:8])
	h := binary.BigEndian.Uint32(d[8:12])
	x := binary.BigEndian.Uint32(d[12:16])
	y := binary.BigEndian.Uint32(d[16:20])
	disposeOp := d[24]
	blendOp := d[25]
	if w == 0 || h == 0 || disposeOp > 2 || blendOp > 1 {
		return apngFrameSpec{}, errAPNG
	}
	num := int(binary.BigEndian.Uint16(d[20:22]))
	den := int(binary.BigEndian.Uint16(d[22:24]))
	if den == 0 {
		den = 100
	}
	delay := time.Duration(num) * time.Second / time.Duration(den)
	return apngFrameSpec{
		seq:       seq,
		w:         w,
		h:         h,
		x:         x,
		y:         y,
		delay:     delay,
		disposeOp: disposeOp,
		blendOp:   blendOp,
	}, nil
}

// decodePNG decodes a standard still PNG or an animated PNG (APNG) composited
// onto its canvas (or only frame 0 when still is set).
func decodePNG(data []byte, straight, still bool) (*Image, error) {
	chunks, ok := readPNGChunks(data)
	if !ok {
		return decodeStill(data, PNG, straight)
	}
	var ihdr []byte
	var numFrames, numPlays uint32
	hasACTL := false
	for _, c := range chunks {
		switch c.typ {
		case "IHDR":
			if ihdr == nil && len(c.data) >= 13 {
				ihdr = c.data
			}
		case "acTL":
			if len(c.data) >= 8 {
				numFrames = binary.BigEndian.Uint32(c.data[0:4])
				numPlays = binary.BigEndian.Uint32(c.data[4:8])
				hasACTL = true
			}
		case "IDAT":
			// acTL must appear before the first IDAT.
			goto parsedHeader
		}
	}
parsedHeader:
	if !hasACTL || numFrames <= 1 || len(ihdr) < 13 {
		return decodeStill(data, PNG, straight)
	}

	cw32 := binary.BigEndian.Uint32(ihdr[0:4])
	ch32 := binary.BigEndian.Uint32(ihdr[4:8])
	if cw32 == 0 || ch32 == 0 {
		return nil, errAPNG
	}
	maxFramePixels := uint64(MaxPixels)
	if still {
		maxFramePixels = MaxBitmapPixels
	}
	if uint64(cw32)*uint64(ch32) > maxFramePixels {
		return nil, ErrTooLarge
	}
	cw, ch := int(cw32), int(ch32)

	var shared []pngChunk
	var frames []apngFrameSpec
	var cur *apngFrameSpec
	seenIDAT := false
	var expectSeq uint32
scan:
	for _, c := range chunks {
		switch c.typ {
		case "PLTE", "tRNS", "gAMA", "cHRM", "sRGB", "iCCP":
			if !seenIDAT {
				shared = append(shared, c)
			}
		case "fcTL":
			if still && len(frames) >= 1 {
				break scan
			}
			spec, err := parseFCTL(c.data)
			if err != nil {
				return nil, err
			}
			if spec.seq != expectSeq {
				return nil, errAPNG
			}
			expectSeq++
			if uint64(spec.w)*uint64(spec.h) > maxFramePixels {
				return nil, ErrTooLarge
			}
			if uint64(spec.x)+uint64(spec.w) > uint64(cw32) || uint64(spec.y)+uint64(spec.h) > uint64(ch32) {
				return nil, errAPNG
			}
			if !seenIDAT {
				// Frame 0 uses IDAT and must match the full IHDR canvas at (0, 0).
				if len(frames) > 0 || spec.x != 0 || spec.y != 0 || spec.w != cw32 || spec.h != ch32 {
					return nil, errAPNG
				}
				spec.usesIDAT = true
			}
			frames = append(frames, spec)
			cur = &frames[len(frames)-1]
		case "IDAT":
			seenIDAT = true
			if cur != nil && cur.usesIDAT {
				cur.idats = append(cur.idats, c.data)
			}
		case "fdAT":
			if !seenIDAT || cur == nil || cur.usesIDAT || len(c.data) < 4 {
				return nil, errAPNG
			}
			seq := binary.BigEndian.Uint32(c.data[0:4])
			if seq != expectSeq {
				return nil, errAPNG
			}
			expectSeq++
			cur.idats = append(cur.idats, c.data[4:])
		}
	}
	if len(frames) == 0 {
		return decodeStill(data, PNG, straight)
	}

	keep := min(len(frames), MaxFrames)
	if still {
		keep = min(len(frames), 1)
	}
	outW, outH := AnimationOutputSize(cw, ch, keep)

	plays := int(min(uint64(numPlays), uint64(math.MaxInt)))
	if still {
		plays = 0
	}
	img := &Image{
		Width:  outW,
		Height: outH,
		Plays:  plays,
		Size:   driver.Size{Width: driver.Points(cw), Height: driver.Points(ch)},
	}
	canvas := image.NewRGBA(image.Rect(0, 0, cw, ch))
	var saved []byte
	var frameBuf bytes.Buffer
	ihdrCopy := make([]byte, len(ihdr))
	copy(ihdrCopy, ihdr)

	for i, f := range frames[:keep] {
		if len(f.idats) == 0 {
			continue
		}
		binary.BigEndian.PutUint32(ihdrCopy[0:4], f.w)
		binary.BigEndian.PutUint32(ihdrCopy[4:8], f.h)

		frameBuf.Reset()
		frameBuf.Write(pngSig)
		writePNGChunk(&frameBuf, "IHDR", ihdrCopy)
		for _, sc := range shared {
			writePNGChunk(&frameBuf, sc.typ, sc.data)
		}
		for _, idat := range f.idats {
			writePNGChunk(&frameBuf, "IDAT", idat)
		}
		writePNGChunk(&frameBuf, "IEND", nil)

		m, err := png.Decode(bytes.NewReader(frameBuf.Bytes()))
		if err != nil {
			if i == 0 {
				return nil, err
			}
			break
		}

		if f.disposeOp == 2 { // APNG_DISPOSE_OP_PREVIOUS
			saved = append(saved[:0], canvas.Pix...)
		}

		b := m.Bounds()
		fx, fy := int(f.x), int(f.y)
		r := image.Rect(fx, fy, fx+b.Dx(), fy+b.Dy()).Intersect(canvas.Rect)
		op := draw.Over
		if f.blendOp == 0 { // APNG_BLEND_OP_SOURCE
			op = draw.Src
		}
		draw.Draw(canvas, r, m, b.Min.Add(r.Min.Sub(image.Pt(fx, fy))), op)
		img.Frames = append(img.Frames, Frame{Pix: snapshotFrame(canvas, outW, outH), Delay: FrameDelay(f.delay)})

		switch f.disposeOp {
		case 1: // APNG_DISPOSE_OP_BACKGROUND
			draw.Draw(canvas, r, image.Transparent, image.Point{}, draw.Src)
		case 2: // APNG_DISPOSE_OP_PREVIOUS
			copy(canvas.Pix, saved)
		}
	}
	if len(img.Frames) == 0 {
		return nil, fmt.Errorf("%w: an animation without frames", errAPNG)
	}
	if len(img.Frames) == 1 {
		img.Frames[0].Delay = 0
	}
	if straight {
		unpremultiplyFrames(img.Frames)
	}
	return img, nil
}
