package colorspace

import "math"

// Lab is a color in OKLab: lightness from 0 to 1 and the green–red and
// blue–yellow axes.
type Lab struct{ L, A, B float64 }

// LCh is a color in OKLCH: OKLab's lightness, its chroma and its hue in
// degrees from 0 to 360.
type LCh struct{ L, C, H float64 }

// achromatic is the chroma below which a color has no hue.
const achromatic = 1e-6

// OKLab returns c in OKLab.
func (c RGB) OKLab() Lab {
	r, g, b := Linearize(c[0]), Linearize(c[1]), Linearize(c[2])
	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	return Lab{
		L: 0.2104542553*l + 0.7936177850*m - 0.0040720468*s,
		A: 1.9779984951*l - 2.4285922050*m + 0.4505937099*s,
		B: 0.0259040371*l + 0.7827717662*m - 0.8086757660*s,
	}
}

// RGB returns c in sRGB, unclamped: a color past the gamut has channels
// outside 0 to 1.
func (c Lab) RGB() RGB {
	l := c.L + 0.3963377774*c.A + 0.2158037573*c.B
	m := c.L - 0.1055613458*c.A - 0.0638541728*c.B
	s := c.L - 0.0894841775*c.A - 1.2914855480*c.B
	l, m, s = l*l*l, m*m*m, s*s*s
	return RGB{
		Delinearize(4.0767416621*l - 3.3077115913*m + 0.2309699292*s),
		Delinearize(-1.2684380046*l + 2.6097574011*m - 0.3413193965*s),
		Delinearize(-0.0041960863*l - 0.7034186147*m + 1.7076147010*s),
	}
}

// LCh returns c in OKLCH; an achromatic color's hue is 0.
func (c Lab) LCh() LCh {
	chroma := math.Hypot(c.A, c.B)
	if chroma < achromatic {
		return LCh{L: c.L}
	}
	return LCh{L: c.L, C: chroma, H: degrees(math.Atan2(c.B, c.A))}
}

// Lab returns c in OKLab.
func (c LCh) Lab() Lab {
	s, co := math.Sincos(c.H * math.Pi / 180)
	return Lab{L: c.L, A: c.C * co, B: c.C * s}
}

// RGB returns c in sRGB. A color past the gamut becomes the one of its
// lightness and hue with the most chroma inside it, as CSS Color 4 maps
// gamuts, without its tolerance for a nearby color; lightness is limited
// to 0 to 1 first.
func (c LCh) RGB() RGB {
	c.L = min(max(c.L, 0), 1)
	c.C = max(c.C, 0)
	if rgb := c.Lab().RGB(); rgb.InGamut() {
		return rgb.Clamped()
	}
	low, high := 0.0, c.C
	for range 24 {
		mid := (low + high) / 2
		if (LCh{c.L, mid, c.H}).Lab().RGB().InGamut() {
			low = mid
		} else {
			high = mid
		}
	}
	return LCh{c.L, low, c.H}.Lab().RGB().Clamped()
}

// degrees converts radians to degrees from 0 to 360.
func degrees(radians float64) float64 {
	d := math.Mod(radians*180/math.Pi, 360)
	if d < 0 {
		d += 360
	}
	return d
}
