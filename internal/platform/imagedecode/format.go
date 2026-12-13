package imagedecode

// Format is an image file format.
type Format uint8

const (
	Unknown Format = iota
	PNG
	JPEG
	GIF
	WebP
	SVG
	KTX2
	BMP
)

func (f Format) String() string {
	switch f {
	case PNG:
		return "PNG"
	case JPEG:
		return "JPEG"
	case GIF:
		return "GIF"
	case WebP:
		return "WebP"
	case BMP:
		return "BMP"
	case SVG:
		return "SVG"
	case KTX2:
		return "KTX2"
	}
	return "unknown"
}
