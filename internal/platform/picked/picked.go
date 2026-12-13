//go:build !nsgo_noimagedecode

// Package picked prepares the images a user picked as a PickRequest
// asks, in pure Go, for the backends whose pickers hand over files as
// they are: Windows and Linux. It reads each file's type and size,
// applies a JPEG's EXIF orientation, scales what is larger than the
// request's MaxDimension and encodes again what needs it, as NSH's
// pickers do; Apple platforms, Android and the web do the same with their
// own codecs. It also encodes the photos Windows and Linux take from their cameras' frames (Photo).
package picked

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/webp"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// Prepare returns files as r asks for them: at most r.Limit, each with
// its type, its size as it shows and its bytes encoded again when r
// needs it. A file that does not decode when it must be encoded again is
// kept as it is.
func Prepare(r driver.PickRequest, files []driver.PickedFile) []driver.PickedFile {
	files = driver.FinishPick(r, files, nil)
	for i := range files {
		if files[i].TooLarge == 0 {
			prepare(r, &files[i])
		}
	}
	return files
}

// maxPickedFileBytes caps the bytes ReadFiles reads for one picked
// file, as NSH's MAX_PICKED_FILE_BYTES does: a file larger answers
// with its name and size only (TooLarge) instead of its bytes.
const maxPickedFileBytes = driver.MaxPickedFileBytes

// ReadFiles reads the files at paths as picked files, at most r.Limit,
// leaving out those that cannot be read or are not readable files
// (devices, pipes, sockets, directories; Windows reparse placeholders
// report ModeIrregular, are readable, and read under the cap like any
// file). A file over maxPickedFileBytes answers with TooLarge set and
// no Data, counted as a picked file like any other.
func ReadFiles(r driver.PickRequest, paths []string) []driver.PickedFile {
	var files []driver.PickedFile
	for _, p := range paths {
		if len(files) >= max(r.Limit, 1) {
			break
		}
		f, ok := driver.ReadPickedFile(p)
		if !ok {
			continue
		}
		files = append(files, f)
	}
	return Prepare(r, files)
}

// Photo encodes a camera frame of BGRA pixels, stride bytes a row, as the JPEG photo r asks for: scaled to its MaxDimension and at its quality. Windows and Linux take photos as frames of the preview their code scanners show.
func Photo(r driver.PickRequest, pix []byte, width, height, stride int) (driver.PickedFile, error) {
	if width <= 0 || height <= 0 || stride < width*4 || len(pix) < stride*(height-1)+width*4 {
		return driver.PickedFile{}, errors.New("the camera's frame is incomplete")
	}
	frame := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		src, dst := pix[y*stride:y*stride+width*4], frame.Pix[y*frame.Stride:]
		for x := 0; x < width*4; x += 4 {
			dst[x], dst[x+1], dst[x+2], dst[x+3] = src[x+2], src[x+1], src[x], 0xff
		}
	}
	var m image.Image = frame
	size := r.ScaledSize(driver.Size{Width: driver.Points(width), Height: driver.Points(height)})
	if w, h := int(size.Width), int(size.Height); w != width || h != height {
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), frame, frame.Bounds(), xdraw.Src, nil)
		m = dst
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, m, &jpeg.Options{Quality: int(r.JPEGQuality()*100 + 0.5)}); err != nil {
		return driver.PickedFile{}, err
	}
	return driver.PickedFile{Name: "photo.jpg", MIME: "image/jpeg", Data: out.Bytes(),
		Size: driver.Size{Width: driver.Points(m.Bounds().Dx()), Height: driver.Points(m.Bounds().Dy())}}, nil
}

// maxBitmapPixels bounds a picked image decoded for scaling or re-encoding,
// matching imagedecode.MaxBitmapPixels (64 Mi pixels).
const maxBitmapPixels = 1 << 26

func withinPixelBudget(w, h int) bool {
	if w <= 0 || h <= 0 {
		return false
	}
	return int64(w) <= maxBitmapPixels/int64(h)
}

func prepare(r driver.PickRequest, f *driver.PickedFile) {
	if m := driver.SniffImage(f.Data); m != "" {
		f.MIME = m
	}
	turn := 1
	if f.MIME == "image/jpeg" {
		turn = orientation(f.Data)
	}
	cfg, _, cfgErr := decodeConfig(f.Data, f.MIME)
	if cfgErr == nil {
		f.Size = driver.Size{Width: driver.Points(cfg.Width), Height: driver.Points(cfg.Height)}
		if turn >= 5 {
			f.Size.Width, f.Size.Height = f.Size.Height, f.Size.Width
		}
	}
	enc := r.Encoding(f.MIME, f.Size)
	if enc == driver.PickKeep {
		return
	}
	if cfgErr != nil || !withinPixelBudget(cfg.Width, cfg.Height) {
		return
	}
	m, err := decode(f.Data, f.MIME)
	if err != nil {
		return
	}
	if turn > 1 {
		m = Orient(m, turn)
	}
	size := r.ScaledSize(driver.Size{Width: driver.Points(m.Bounds().Dx()), Height: driver.Points(m.Bounds().Dy())})
	if w, h := int(size.Width), int(size.Height); w != m.Bounds().Dx() || h != m.Bounds().Dy() {
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), m, m.Bounds(), xdraw.Src, nil)
		m = dst
	}
	var out bytes.Buffer
	mime := "image/jpeg"
	if enc == driver.PickPNG {
		mime = "image/png"
		err = png.Encode(&out, m)
	} else {
		err = jpeg.Encode(&out, opaque(m), &jpeg.Options{Quality: int(r.JPEGQuality()*100 + 0.5)})
	}
	if err != nil {
		return
	}
	f.Data, f.MIME = out.Bytes(), mime
	f.Size = driver.Size{Width: driver.Points(m.Bounds().Dx()), Height: driver.Points(m.Bounds().Dy())}
	f.Name = driver.PickedName(f.Name, mime)
}

func decodeConfig(data []byte, mime string) (image.Config, string, error) {
	if mime == "image/webp" {
		c, err := webp.DecodeConfig(bytes.NewReader(data))
		return c, "webp", err
	}
	return image.DecodeConfig(bytes.NewReader(data))
}

func decode(data []byte, mime string) (image.Image, error) {
	switch mime {
	case "image/webp":
		return webp.Decode(bytes.NewReader(data))
	case "image/gif":
		return gif.Decode(bytes.NewReader(data))
	}
	m, _, err := image.Decode(bytes.NewReader(data))
	return m, err
}

// opaque returns m over white, since JPEG has no alpha.
func opaque(m image.Image) image.Image {
	if _, ok := m.(*image.YCbCr); ok {
		return m
	}
	dst := image.NewRGBA(m.Bounds())
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), m, m.Bounds().Min, draw.Over)
	return dst
}

func orientation(data []byte) int { return JPEGOrientation(bytes.NewReader(data)) }
