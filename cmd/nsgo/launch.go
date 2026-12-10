package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/nsgo/cmd/nsgo/apk"
	"github.com/nsgo-dev/nsgo/internal/colorspace"
)

const launchImageSize = 128 // points or dp

func (p *project) androidLaunchScreen() (*apk.LaunchScreen, error) {
	s := p.LaunchScreen
	if s == nil {
		return nil, nil
	}
	light, err := androidLaunchAppearance(s.LaunchAppearance)
	if err != nil {
		return nil, err
	}
	dark, err := androidLaunchAppearance(s.Dark)
	if err != nil {
		return nil, err
	}
	return &apk.LaunchScreen{Light: light, Dark: dark}, nil
}

func androidLaunchAppearance(a launchAppearance) (apk.LaunchAppearance, error) {
	v := apk.LaunchAppearance{Background: a.Color()}
	if a.Image == "" {
		return v, nil
	}
	img, err := readLaunchImage(a.Image)
	if err != nil {
		return v, err
	}
	// The 288dp splash icon has a circular safe area 192dp wide.
	v.Image = launchPNG(img, 288*4, launchImageSize*4)
	return v, nil
}

func readLaunchImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("launch screen image: %w", err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("launch screen image %s: %w", rel(path), err)
	}
	return img, nil
}

// launchPNG fits the image inside a centered square while preserving its proportions. On Android, the extra transparent border sits under the mask.
func launchPNG(img image.Image, canvas, limit int) []byte {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	side := max(w, h)
	w, h = max(1, w*limit/side), max(1, h*limit/side)
	at := image.Pt((canvas-w)/2, (canvas-h)/2)
	dst := image.NewNRGBA(image.Rect(0, 0, canvas, canvas))
	draw.Draw(dst, image.Rectangle{Min: at, Max: at.Add(image.Pt(w, h))}, scaledTo(img, w, h), image.Point{}, draw.Src)
	var out bytes.Buffer
	bestPNGEncoder.Encode(&out, dst)
	return out.Bytes()
}

type launchAssetAppearance struct {
	Appearance string `json:"appearance"`
	Value      string `json:"value"`
}

type launchImageAsset struct {
	Idiom       string                  `json:"idiom"`
	Filename    string                  `json:"filename"`
	Scale       string                  `json:"scale"`
	Appearances []launchAssetAppearance `json:"appearances,omitempty"`
}

type launchColorAsset struct {
	Idiom       string                  `json:"idiom"`
	Color       launchAssetColor        `json:"color"`
	Appearances []launchAssetAppearance `json:"appearances,omitempty"`
}

type launchAssetColor struct {
	ColorSpace string            `json:"color-space"`
	Components map[string]string `json:"components"`
}

func writeIOSLaunchCatalog(s *launchScreen, catalog string) error {
	var colors []launchColorAsset
	var images []launchImageAsset
	files := map[string][]byte{}
	for i, a := range []launchAppearance{s.LaunchAppearance, s.Dark} {
		label := "Light"
		var appearance []launchAssetAppearance
		if i == 1 {
			label = "Dark"
			appearance = []launchAssetAppearance{{Appearance: "luminosity", Value: "dark"}}
		}
		if a.Background != "" {
			c := a.Color()
			color := launchAssetColor{ColorSpace: "srgb", Components: map[string]string{
				"red":   fmt.Sprintf("0x%02X", byte(c>>16)),
				"green": fmt.Sprintf("0x%02X", byte(c>>8)),
				"blue":  fmt.Sprintf("0x%02X", byte(c)),
				"alpha": "1.000",
			}}
			colors = append(colors, launchColorAsset{Idiom: "universal", Color: color, Appearances: appearance})
		}
		if a.Image == "" {
			continue
		}
		img, err := readLaunchImage(a.Image)
		if err != nil {
			return err
		}
		for scale := 1; scale <= 3; scale++ {
			ratio := fmt.Sprintf("%dx", scale)
			name := label + "@" + ratio + ".png"
			size := launchImageSize * scale
			files[name] = launchPNG(img, size, size)
			images = append(images, launchImageAsset{Idiom: "universal", Filename: name, Scale: ratio, Appearances: appearance})
		}
	}
	if len(colors) > 0 {
		if err := writeLaunchAsset(filepath.Join(catalog, "NSGoLaunchBackground.colorset"), "colors", colors, map[string][]byte{}); err != nil {
			return err
		}
	}
	if len(images) > 0 {
		if err := writeLaunchAsset(filepath.Join(catalog, "NSGoLaunchImage.imageset"), "images", images, files); err != nil {
			return err
		}
	}
	return nil
}

func writeLaunchAsset(dir, key string, entries any, files map[string][]byte) error {
	data, err := json.Marshal(map[string]any{key: entries, "info": map[string]any{"author": "nsgo", "version": 1}})
	if err != nil {
		return err
	}
	files["Contents.json"] = data
	return writeDir(dir, files)
}

// webLaunch is the web page's launch screen: index.html shows it from the first paint until the app draws its first frame, and nsgo.js fills its bar and fades it out.
type webLaunch struct {
	// Style is the screen's CSS, included in the page's render-blocking stylesheet for the first paint.
	Style string
	// Image is the launch image's file, and DarkImage the dark appearance's when the system picks the appearance.
	Image, DarkImage string
	// Name is the app's name, HTML-escaped, which shows under its icon without an image.
	Name string
}

// webLaunchImageScale is the pixels per CSS pixel the web's launch image keeps, enough for a phone's dense screen.
const webLaunchImageScale = 3

// webLaunchScreen makes p's launch screen for the web, writing its images with write, which names them by their content in a release.
func (p *project) webLaunchScreen(write func(name string, data []byte) (string, error)) (webLaunch, error) {
	l := webLaunch{Name: html.EscapeString(p.Name)}
	var light, dark launchAppearance
	if s := p.LaunchScreen; s != nil {
		light, dark = s.LaunchAppearance, s.Dark
		if dark.Background == "" {
			dark.Background = light.Background
		}
		if dark.Progress == "" {
			dark.Progress = light.Progress
		}
	}
	// An appearance nsgo.yaml pins is the screen's whatever the system's.
	switch p.Appearance {
	case "dark":
		if dark.Image == "" {
			dark.Image = light.Image
		}
		light = dark
		dark.Image = ""
	case "light":
		dark = light
		dark.Image = ""
	}
	var err error
	if l.Image, err = webLaunchImage(light.Image, "launch.png", write); err != nil {
		return l, err
	}
	if l.DarkImage, err = webLaunchImage(dark.Image, "launch-dark.png", write); err != nil {
		return l, err
	}
	var style string
	lightVars := webLaunchVars(light)
	if lightVars != "" {
		style += ":root {" + lightVars + " }\n"
	}
	if darkVars := webLaunchVars(dark); darkVars != lightVars {
		style += "@media (prefers-color-scheme: dark) { :root {" + darkVars + " } }\n"
	}
	if light.Background != "" {
		style += "html { background: var(--nsgo-launch-background); }\n"
	}
	if p.Appearance == "" {
		style += ".nsgo-launch { color-scheme: light dark; }\n"
	}
	l.Style = style + webLaunchCSS
	return l, nil
}

// webLaunchImage writes the launch image at path, fitted within the 128 points it shows at, and returns its name, or "" without one.
func webLaunchImage(path, name string, write func(string, []byte) (string, error)) (string, error) {
	if path == "" {
		return "", nil
	}
	img, err := readLaunchImage(path)
	if err != nil {
		return "", err
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if limit := launchImageSize * webLaunchImageScale; max(w, h) > limit {
		side := max(w, h)
		w, h = max(1, w*limit/side), max(1, h*limit/side)
		img = scaledTo(img, w, h)
	}
	var out bytes.Buffer
	if err := bestPNGEncoder.Encode(&out, img); err != nil {
		return "", err
	}
	return write(name, out.Bytes())
}

// webLaunchVars is a's colors as the launch screen's custom properties: its background, the ink of the name on it, and its bar's.
func webLaunchVars(a launchAppearance) string {
	var vars string
	if a.Background != "" {
		vars += " --nsgo-launch-background: " + a.Background + "; --nsgo-launch-ink: " + launchInk(a.Color()) + ";"
	}
	if a.Progress != "" {
		vars += " --nsgo-launch-progress: " + a.Progress + ";"
	}
	return vars
}

// launchInk is black or white, whichever is more legible on the opaque color c (0xFFRRGGBB): white where c's relative luminance is below 0.179, at which both contrast the same.
func launchInk(c uint32) string {
	channel := func(v uint32) float64 { return float64(v&0xff) / 255 }
	if (colorspace.RGB{channel(c >> 16), channel(c >> 8), channel(c)}).Luminance() < 0.179 {
		return "#ffffff"
	}
	return "#000000"
}

// webLaunchCSS lays the launch screen out over the page: the image, or the icon above the name, over a bar in the launch progress color, or in the ink without one. It fades out in nsgo.js's nsgo-launched, at once where the reader asks for reduced motion.
const webLaunchCSS = `.nsgo-launch { position: fixed; inset: 0; z-index: 2147483646; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 16px; background: var(--nsgo-launch-background, Canvas); color: var(--nsgo-launch-ink, CanvasText); font: 500 17px/1.3 system-ui, -apple-system, sans-serif; text-align: center; transition: opacity 0.3s ease-out; }
.nsgo-launch.nsgo-launched { opacity: 0; pointer-events: none; }
.nsgo-launch-image { display: block; width: 128px; height: 128px; object-fit: contain; }
.nsgo-launch-icon { display: block; width: 96px; height: 96px; }
.nsgo-launch-name { max-width: 80%; opacity: 0.85; }
.nsgo-launch > .nsgo-load-progress { appearance: none; -webkit-appearance: none; display: block; box-sizing: border-box; width: min(12rem, 60%); height: 4px; margin-top: 16px; border: 0; border-radius: 2px; overflow: hidden; color: var(--nsgo-launch-progress, currentColor); background: rgba(128, 128, 128, 0.25); background: color-mix(in srgb, var(--nsgo-launch-progress, currentColor) 22%, transparent); }
.nsgo-launch > .nsgo-load-progress::-webkit-progress-bar { background: transparent; }
.nsgo-launch > .nsgo-load-progress::-webkit-progress-value { background: currentColor; border-radius: 2px; transition: width 0.2s; }
.nsgo-launch > .nsgo-load-progress::-moz-progress-bar { background: currentColor; border-radius: 2px; }
.nsgo-launch > .nsgo-load-progress:indeterminate { background-image: linear-gradient(90deg, transparent, currentColor, transparent); background-size: 40% 100%; background-repeat: no-repeat; animation: nsgo-launch-wait 1.4s ease-in-out infinite; }
.nsgo-launch > .nsgo-load-progress:indeterminate::-moz-progress-bar { background: transparent; }
@keyframes nsgo-launch-wait { from { background-position: -100% 0; } to { background-position: 200% 0; } }
@media (prefers-reduced-motion: reduce) {
  .nsgo-launch, .nsgo-launch > .nsgo-load-progress::-webkit-progress-value { transition: none; }
  .nsgo-launch > .nsgo-load-progress:indeterminate { animation: none; background-position: 50% 0; }
}
`
