// Package colorspace holds the color math the module shares: sRGB's
// transfer function and luminance, and conversions to and from OKLab,
// OKLCH and Material's HCT, which gradients, the color picker, plots and
// core's color schemes compute in. It imports only the standard library.
package colorspace

import "math"

// RGB is a color's gamma-encoded sRGB channels, from 0 to 1 inside the
// gamut.
type RGB [3]float64

// Linearize undoes sRGB's transfer function on a channel.
func Linearize(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

// Delinearize applies sRGB's transfer function to a linear channel.
func Delinearize(c float64) float64 {
	if c <= 0.0031308 {
		return c * 12.92
	}
	return 1.055*math.Pow(c, 1/2.4) - 0.055
}

// Luminance returns c's relative luminance from 0 to 1, as WCAG weighs it.
func (c RGB) Luminance() float64 {
	return 0.2126*Linearize(c[0]) + 0.7152*Linearize(c[1]) + 0.0722*Linearize(c[2])
}

// gamutEpsilon absorbs the rounding of a round trip through another space.
const gamutEpsilon = 1e-6

// InGamut reports whether every channel lies within sRGB's range.
func (c RGB) InGamut() bool {
	for _, v := range c {
		if v < -gamutEpsilon || v > 1+gamutEpsilon {
			return false
		}
	}
	return true
}

// Clamped returns c with each channel limited to sRGB's range.
func (c RGB) Clamped() RGB {
	for i, v := range c {
		c[i] = min(max(v, 0), 1)
	}
	return c
}
