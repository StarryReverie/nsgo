package picked

import (
	"encoding/binary"
	"image"
	"io"
)

// JPEGOrientation reads a JPEG's EXIF orientation, 1 when absent. Skip other
// segments without reading a whole local file just to probe it.
func JPEGOrientation(src io.ReaderAt) int {
	var header [4]byte
	if _, err := src.ReadAt(header[:2], 0); err != nil || header[0] != 0xff || header[1] != 0xd8 {
		return 1
	}
	for offset := int64(2); ; {
		if _, err := src.ReadAt(header[:], offset); err != nil || header[0] != 0xff || header[1] == 0xda {
			return 1
		}
		n := int(binary.BigEndian.Uint16(header[2:]))
		if n < 2 {
			return 1
		}
		if header[1] == 0xe1 && n > 16 {
			seg := make([]byte, n-2)
			if _, err := src.ReadAt(seg, offset+4); err != nil {
				return 1
			}
			if string(seg[:6]) == "Exif\x00\x00" {
				return exifOrientation(seg[6:])
			}
		}
		offset += 2 + int64(n)
	}
}

func exifOrientation(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	ifdOff := uint64(order.Uint32(t[4:]))
	if ifdOff+2 > uint64(len(t)) {
		return 1
	}
	ifd := int(ifdOff)
	count := int(order.Uint16(t[ifd:]))
	for k := range count {
		eOff := ifdOff + 2 + uint64(k)*12
		if eOff+12 > uint64(len(t)) {
			return 1
		}
		e := int(eOff)
		if order.Uint16(t[e:]) == 0x0112 {
			if v := int(order.Uint16(t[e+8:])); v >= 1 && v <= 8 {
				return v
			}
			return 1
		}
	}
	return 1
}

// Orient turns and flips m for EXIF orientations 2 through 8.
func Orient(m image.Image, turn int) *image.RGBA {
	b := m.Bounds()
	w, h := b.Dx(), b.Dy()
	dw, dh := w, h
	if turn >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range h {
		for x := range w {
			var dx, dy int
			switch turn {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			dst.Set(dx, dy, m.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}
