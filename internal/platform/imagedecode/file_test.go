//go:build !nsgo_noimagedecode

package imagedecode

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestSizeFileMatchesSize(t *testing.T) {
	dir := t.TempDir()
	img := image.NewNRGBA(image.Rect(0, 0, 17, 13))
	img.SetNRGBA(0, 0, color.NRGBA{200, 100, 50, 255})

	var pngBuf, jpgBuf, gifBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&jpgBuf, img, nil); err != nil {
		t.Fatal(err)
	}
	if err := gif.Encode(&gifBuf, img, nil); err != nil {
		t.Fatal(err)
	}
	webpBytes, err := os.ReadFile("testdata/animated-8x8.webp")
	if err != nil {
		t.Fatal(err)
	}

	for name, data := range map[string][]byte{
		"a.bmp":  bmp32(40, 0),
		"a.png":  pngBuf.Bytes(),
		"a.jpg":  jpgBuf.Bytes(),
		"a.gif":  gifBuf.Bytes(),
		"a.webp": webpBytes,
	} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		want, err := Size(data)
		if err != nil {
			t.Fatalf("Size(%s): %v", name, err)
		}
		got, err := SizeFile(p)
		if err != nil {
			t.Fatalf("SizeFile(%s): %v", name, err)
		}
		if got != want {
			t.Errorf("SizeFile(%s) = %+v, want %+v", name, got, want)
		}
	}

	// SVG and unknown formats return ErrFormat so callers fall back.
	svgPath := filepath.Join(dir, "a.svg")
	if err := os.WriteFile(svgPath, []byte(`<svg width="24" height="24"></svg>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := SizeFile(svgPath); !errors.Is(err, ErrFormat) {
		t.Errorf("SizeFile(svg) err = %v, want ErrFormat", err)
	}
	rawPath := filepath.Join(dir, "raw.bin")
	if err := os.WriteFile(rawPath, []byte("not-an-image"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := SizeFile(rawPath); !errors.Is(err, ErrFormat) {
		t.Errorf("SizeFile(raw) err = %v, want ErrFormat", err)
	}
}

func TestPlaysFileAndIsAnimatedPNGFile(t *testing.T) {
	dir := t.TempDir()

	// GIF loop counts match Plays(data).
	pal := color.Palette{color.Black, color.White}
	for _, loops := range []int{0, -1, 3} {
		g := &gif.GIF{LoopCount: loops}
		for range 2 {
			g.Image = append(g.Image, image.NewPaletted(image.Rect(0, 0, 4, 4), pal))
			g.Delay = append(g.Delay, 10)
		}
		var b bytes.Buffer
		if err := gif.EncodeAll(&b, g); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, "anim.gif")
		if err := os.WriteFile(p, b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		if got, want := PlaysFile(p), Plays(b.Bytes()); got != want {
			t.Errorf("GIF LoopCount=%d: PlaysFile = %d, want %d", loops, got, want)
		}
	}

	// Animated WebP matches Plays(data).
	webpBytes, err := os.ReadFile("testdata/animated-8x8.webp")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := PlaysFile("testdata/animated-8x8.webp"), Plays(webpBytes); got != want {
		t.Errorf("WebP PlaysFile = %d, want %d", got, want)
	}

	// Still PNG is not animated.
	var stillBuf bytes.Buffer
	if err := png.Encode(&stillBuf, image.NewNRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	stillPath := filepath.Join(dir, "still.png")
	if err := os.WriteFile(stillPath, stillBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if IsAnimatedPNGFile(stillPath) {
		t.Error("still PNG reported as animated")
	}

	// Synthetic APNG with acTL (2 frames, 5 plays) is detected without full decode.
	apngBytes := buildFileTestAPNG(t, 2, 5)
	apngPath := filepath.Join(dir, "anim.png")
	if err := os.WriteFile(apngPath, apngBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if !IsAnimatedPNGFile(apngPath) {
		t.Error("APNG not detected by IsAnimatedPNGFile")
	}
	if got := PlaysFile(apngPath); got != 5 {
		t.Errorf("APNG PlaysFile = %d, want 5", got)
	}
	if sz, err := SizeFile(apngPath); err != nil || sz != (driver.Size{Width: 2, Height: 2}) {
		t.Errorf("APNG SizeFile = %+v, %v; want 2x2", sz, err)
	}
}

func buildFileTestAPNG(t *testing.T, frames, plays uint32) []byte {
	t.Helper()
	var base bytes.Buffer
	if err := png.Encode(&base, image.NewNRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	chunks, ok := readPNGChunks(base.Bytes())
	if !ok {
		t.Fatal("readPNGChunks failed")
	}
	var out bytes.Buffer
	out.Write(pngSig)
	actl := []byte{
		byte(frames >> 24), byte(frames >> 16), byte(frames >> 8), byte(frames),
		byte(plays >> 24), byte(plays >> 16), byte(plays >> 8), byte(plays),
	}
	for _, c := range chunks {
		writePNGChunk(&out, c.typ, c.data)
		if c.typ == "IHDR" {
			writePNGChunk(&out, "acTL", actl)
		}
	}
	return out.Bytes()
}
