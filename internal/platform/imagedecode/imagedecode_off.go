//go:build nsgo_noimagedecode

package imagedecode

import (
	"context"
	"errors"
	"image"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

const (
	MaxBytes           = 4 << 20
	MaxSide            = 4096
	MaxPixels          = 16 << 20
	MaxBitmapPixels    = 1 << 26
	Oversample         = 2
	MaxOversampledSide = 1600
	MaxFrames          = 600
	MaxAnimationBytes  = 48 << 20
)

var (
	ErrFormat     = errors.New("imagedecode: unknown image format")
	ErrTooLarge   = errors.New("imagedecode: image too large")
	ErrTooComplex = errors.New("imagedecode: image too complex")
)

type Format uint8

const (
	Unknown Format = iota
	PNG
	JPEG
	GIF
	WebP
	SVG
	KTX2
)

type Layout uint8

const (
	BGRA Layout = iota
	RGBA
)

type Options struct {
	Layout   Layout
	Straight bool
	Cover    int
	Scale    float32
	Still    bool
}

type Image struct {
	Format        Format
	Width, Height int
	Size          driver.Size
	Frames        []Frame
	Plays         int
}

type Frame struct {
	Pix   []byte
	Delay time.Duration
}

type WebPAnimation struct {
	Width, Height int
	Plays         int
	Frames        [][]byte
}

type WebPFrame struct {
	Data           []byte
	Rect           image.Rectangle
	Delay          time.Duration
	Blend, Dispose bool
}

func ParseWebPAnimation([]byte, bool) (*WebPAnimation, error) { return nil, ErrFormat }
func ParseWebPFrame([]byte) (WebPFrame, error)                { return WebPFrame{}, ErrFormat }
func LimitGIF([]byte, bool) ([]byte, error)                   { return nil, ErrFormat }
func FrameDelay(d time.Duration) time.Duration                { return d }
func AnimationOutputSize(w, h, keep int) (int, int)           { return w, h }

func Sniff([]byte) Format                                            { return Unknown }
func Plays([]byte) int                                               { return 0 }
func PlaysFile(string) int                                           { return 0 }
func IsAnimatedPNGFile(string) bool                                  { return false }
func Decode([]byte, Options) (*Image, error)                         { return nil, ErrFormat }
func Size([]byte) (driver.Size, error)                               { return driver.Size{}, ErrFormat }
func SizeFile(string) (driver.Size, error)                           { return driver.Size{}, ErrFormat }
func SVGSize([]byte) (driver.Size, error)                            { return driver.Size{}, ErrFormat }
func Wait(context.Context) (func(), error)                           { return func() {}, nil }
func FromPixels(*image.RGBA, Layout) *Image                          { return nil }
func FromCompressed(*driver.CompressedImage, Layout) (*Image, error) { return nil, ErrFormat }
func AsPNG(src driver.ImageSource) driver.ImageSource                { return src }
func RasterizeSVG(*driver.SVG, int, int, driver.Color, Layout) (*Image, error) {
	return nil, ErrFormat
}

type GPUTextureData struct {
	Width     uint32
	Height    uint32
	MipLevels uint32
	Levels    [][]byte
}

func SplitTextureSourceOps(frame driver.GPUFrame) (driver.GPUFrame, []driver.GPUResourceOp) {
	return frame, nil
}
func RunTextureSource(context.Context, *sync.WaitGroup, uint32, driver.NodeID, uint32, driver.GPUResourceOp, uint32, func(context.Context, driver.ImageSource) ([]byte, error), func(driver.GPUFrame), func(*driver.GPUEvent)) {
}
func DecodeGPUTexture([]byte, driver.GPUTextureFormat, driver.GPUAlphaMode, uint32, bool, uint32) (GPUTextureData, driver.GPUErrorCode, string, error) {
	return GPUTextureData{}, driver.GPUErrorFailed, driver.ImageDecode, ErrFormat
}
func BuildGPUTextureUploadOps(driver.GPUID, driver.GPUTextureSourceDesc, GPUTextureData) []driver.GPUResourceOp {
	return nil
}
func FitPremultiplied([]byte, int, int, int, int) []byte { return nil }
func TintPremultiplied([]byte, Layout, driver.Color)     {}
func EncodePNG([]byte, int, int, Layout) ([]byte, error) { return nil, ErrFormat }
func NotificationRGBA(driver.ImageSource, func(driver.ImageSource) ([]byte, error), int) (int, int, []byte) {
	return 0, 0, nil
}
func NotificationEncoded(driver.ImageSource, func(driver.ImageSource) ([]byte, error), bool) ([]byte, string) {
	return nil, ""
}
