package core

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/colorspace"
)

// Catppuccin's Mocha and Latte, slot by slot: rosewater to crust.
var (
	mocha = []Color{
		RGB(0xf5e0dc), RGB(0xf2cdcd), RGB(0xf5c2e7), RGB(0xcba6f7), RGB(0xf38ba8), RGB(0xeba0ac), RGB(0xfab387),
		RGB(0xf9e2af), RGB(0xa6e3a1), RGB(0x94e2d5), RGB(0x89dceb), RGB(0x74c7ec), RGB(0x89b4fa), RGB(0xb4befe),
		RGB(0xcdd6f4), RGB(0xbac2de), RGB(0xa6adc8), RGB(0x9399b2), RGB(0x7f849c), RGB(0x6c7086), RGB(0x585b70),
		RGB(0x45475a), RGB(0x313244), RGB(0x1e1e2e), RGB(0x181825), RGB(0x11111b),
	}
	latte = []Color{
		RGB(0xdc8a78), RGB(0xdd7878), RGB(0xea76cb), RGB(0x8839ef), RGB(0xd20f39), RGB(0xe64553), RGB(0xfe640b),
		RGB(0xdf8e1d), RGB(0x40a02b), RGB(0x179299), RGB(0x04a5e5), RGB(0x209fb5), RGB(0x1e66f5), RGB(0x7287fd),
		RGB(0x4c4f69), RGB(0x5c5f77), RGB(0x6c6f85), RGB(0x7c7f93), RGB(0x8c8fa1), RGB(0x9ca0b0), RGB(0xacb0be),
		RGB(0xbcc0cc), RGB(0xccd0da), RGB(0xeff1f5), RGB(0xe6e9ef), RGB(0xdce0e8),
	}
)

// sampleColors are colors on a grid of sRGB, opaque.
func sampleColors() []Color {
	var out []Color
	for r := uint32(0); r < 256; r += 51 {
		for g := uint32(0); g < 256; g += 51 {
			for b := uint32(0); b < 256; b += 51 {
				out = append(out, RGB(r<<16|g<<8|b))
			}
		}
	}
	return out
}

func TestColorSchemeZeroValuesKeepColors(t *testing.T) {
	for _, s := range []ColorMap{OKLCHScheme{}, HCTScheme{}} {
		for _, c := range sampleColors() {
			if got := s.Map(c); got != c {
				t.Errorf("%T{}.Map(%08x) = %08x", s, uint32(c), uint32(got))
			}
		}
	}
}

func TestColorSchemesKeepAlphaAndUnset(t *testing.T) {
	anchors, err := NewAnchorScheme(mocha, latte)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []ColorMap{OKLCHScheme{Lightness: [2]float32{1, 0}}, HCTScheme{Hue: 90}, anchors} {
		if got := s.Map(0); got != 0 {
			t.Errorf("%T maps the unset color to %08x", s, uint32(got))
		}
		if got := s.Map(RGBA(0x89b4fa, 0.5)); got&0xff != RGBA(0x89b4fa, 0.5)&0xff {
			t.Errorf("%T changes alpha: %08x", s, uint32(got))
		}
	}
}

func TestOKLCHScheme(t *testing.T) {
	invert := OKLCHScheme{Lightness: [2]float32{1, 0}}
	if got := invert.Map(RGB(0x000000)); got != RGB(0xffffff) {
		t.Errorf("inverted black = %08x, want white", uint32(got))
	}
	if got := invert.Map(RGB(0xffffff)); got != RGB(0x000000) {
		t.Errorf("inverted white = %08x, want black", uint32(got))
	}
	in := colorRGB(RGB(0x89b4fa)).OKLab().LCh()
	got := colorRGB(OKLCHScheme{Hue: 120, Chroma: -0.5}.Map(RGB(0x89b4fa))).OKLab().LCh()
	if math.Abs(got.L-in.L) > 0.01 || hueDistance(got.H, in.H+120) > 2 || math.Abs(got.C-in.C/2) > 0.01 {
		t.Errorf("OKLCH %+v turned by 120° at half chroma = %+v", in, got)
	}
	if got := (OKLCHScheme{Chroma: -1}).Map(RGB(0xf38ba8)); got>>24 != got>>16&0xff || got>>16&0xff != got>>8&0xff {
		t.Errorf("chroma removed = %08x, want a gray", uint32(got))
	}
}

func TestHCTScheme(t *testing.T) {
	in := colorRGB(RGB(0xf38ba8)).HCT()
	got := colorRGB(HCTScheme{Hue: 180}.Map(RGB(0xf38ba8))).HCT()
	if math.Abs(got.T-in.T) > 0.5 || hueDistance(got.H, in.H+180) > 2 {
		t.Errorf("HCT %+v turned by 180° = %+v", in, got)
	}
	invert := HCTScheme{Tone: [2]float32{100, 0}}
	if got := invert.Map(RGB(0x000000)); got != RGB(0xffffff) {
		t.Errorf("inverted black = %08x, want white", uint32(got))
	}
	tone := colorRGB(invert.Map(RGB(0x1e1e2e))).HCT().T
	if want := 100 - colorRGB(RGB(0x1e1e2e)).HCT().T; math.Abs(tone-want) > 0.5 {
		t.Errorf("inverted tone = %v, want %v", tone, want)
	}
}

// TestAnchorScheme checks Mocha's slots map onto Latte's exactly, and a
// color between two slots lands between their counterparts, give or take
// what nearby slots pull: Mocha's text lies close to its lavender.
func TestAnchorScheme(t *testing.T) {
	s, err := NewAnchorScheme(mocha, latte)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range mocha {
		if got := s.Map(c); got != latte[i] {
			t.Errorf("anchor %08x maps to %08x, want %08x", uint32(c), uint32(got), uint32(latte[i]))
		}
	}
	// The neutral ramp, text to crust.
	for i := 14; i+1 < len(mocha); i++ {
		a, b := colorRGB(mocha[i]).OKLab(), colorRGB(mocha[i+1]).OKLab()
		mid := colorspace.Lab{L: (a.L + b.L) / 2, A: (a.A + b.A) / 2, B: (a.B + b.B) / 2}.LCh().RGB()
		got := colorRGB(s.Map(mapRGB(RGB(0x000000), func(colorspace.RGB) colorspace.RGB { return mid }))).OKLab().L
		lo, hi := colorRGB(latte[i]).OKLab().L, colorRGB(latte[i+1]).OKLab().L
		if lo > hi {
			lo, hi = hi, lo
		}
		if got < lo-0.02 || got > hi+0.02 {
			t.Errorf("between %08x and %08x: lightness %v outside [%v, %v]", uint32(mocha[i]), uint32(mocha[i+1]), got, lo, hi)
		}
	}
	// Far from every anchor, the mapping stays in sRGB and keeps order:
	// Mocha is dark and Latte light, so lightness turns over.
	if dark, light := s.Map(RGB(0x000000)), s.Map(RGB(0xffffff)); colorRGB(dark).OKLab().L <= colorRGB(light).OKLab().L {
		t.Errorf("black maps to %08x, white to %08x: lightness did not turn over", uint32(dark), uint32(light))
	}
}

func TestAnchorSchemeFewAnchors(t *testing.T) {
	s, err := NewAnchorScheme([]Color{RGB(0x89b4fa)}, []Color{RGB(0x1e66f5)})
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Map(RGB(0x89b4fa)); got != RGB(0x1e66f5) {
		t.Errorf("one anchor maps to %08x", uint32(got))
	}
	// Grays lie on a line, which leaves an affine part undetermined.
	grays := []Color{RGB(0x111111), RGB(0x777777), RGB(0xdddddd), RGB(0xffffff)}
	inverted := []Color{RGB(0xeeeeee), RGB(0x888888), RGB(0x222222), RGB(0x000000)}
	s, err = NewAnchorScheme(grays, inverted)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range grays {
		if got := s.Map(c); got != inverted[i] {
			t.Errorf("gray %08x maps to %08x, want %08x", uint32(c), uint32(got), uint32(inverted[i]))
		}
	}
}

func TestAnchorSchemeErrors(t *testing.T) {
	for name, pair := range map[string][2][]Color{
		"none":      {nil, nil},
		"lengths":   {{RGB(0x111111)}, {RGB(0x222222), RGB(0x333333)}},
		"duplicate": {{RGB(0x111111), RGB(0x111111)}, {RGB(0x222222), RGB(0x333333)}},
		"alpha":     {{RGBA(0x111111, 0.5)}, {RGB(0x222222)}},
	} {
		if _, err := NewAnchorScheme(pair[0], pair[1]); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestThemeMapped(t *testing.T) {
	theme := DefaultTheme()
	theme.Dark.Danger = 0
	s := OKLCHScheme{Hue: 180}
	got := theme.Mapped(s)
	if got.Light.Accent != s.Map(theme.Light.Accent) || got.Dark.Text != s.Map(theme.Dark.Text) {
		t.Error("roles not mapped")
	}
	if got.Light.Colors["info"] != s.Map(theme.Light.Colors["info"]) {
		t.Error("named colors not mapped")
	}
	if got.Dark.Danger != 0 {
		t.Errorf("unset role mapped to %08x", uint32(got.Dark.Danger))
	}
	if theme.Light.Colors["info"] != DefaultTheme().Light.Colors["info"] || theme.Light.Accent != DefaultTheme().Light.Accent {
		t.Error("Mapped changed the theme it copied")
	}
}

// hueDistance returns the angle between two hues in degrees.
func hueDistance(a, b float64) float64 {
	return math.Abs(math.Mod(a-b+540, 360) - 180)
}
