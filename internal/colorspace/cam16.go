package colorspace

import "math"

// CAM16 under Material's default viewing conditions, the appearance model
// HCT takes its hue and chroma from. This and hct.go port Material Color
// Utilities (https://github.com/material-foundation/material-color-utilities,
// Apache License 2.0); the matrices between linear sRGB and the adapted
// cone space are derived here from the viewing conditions rather than
// copied.

// srgbToXYZ takes linear sRGB from 0 to 100 to CIE XYZ under D65.
var srgbToXYZ = [3][3]float64{
	{0.41233895, 0.35762064, 0.18051042},
	{0.2126, 0.7152, 0.0722},
	{0.01932141, 0.11916382, 0.95034478},
}

// xyzToCAM16 takes CIE XYZ to CAM16's cone responses.
var xyzToCAM16 = [3][3]float64{
	{0.401288, 0.650173, -0.051461},
	{-0.250268, 1.204414, 0.045854},
	{-0.002079, 0.048952, 0.953127},
}

// viewingConditions are CAM16's parameters for where a color is seen.
type viewingConditions struct {
	n, aw, nbb, ncb, c, nc, fl, flRoot, z float64
	rgbD                                  [3]float64
}

// defaultViewing is Material's: D65, a 200/π lux adapting field, a
// background of L* 50 and an average surround.
var defaultViewing = newViewingConditions()

// scaledDiscount takes linear sRGB from 0 to 100 to the discounted cone
// responses scaled by the luminance adaptation, which chromaticAdaptation
// compresses; linrgbFromScaledDiscount inverts it.
var scaledDiscount, linrgbFromScaledDiscount = func() ([3][3]float64, [3][3]float64) {
	vc := defaultViewing
	var m [3][3]float64
	for i := range 3 {
		for j := range 3 {
			var sum float64
			for k := range 3 {
				sum += xyzToCAM16[i][k] * srgbToXYZ[k][j]
			}
			m[i][j] = vc.rgbD[i] * vc.fl / 100 * sum
		}
	}
	return m, invert3(m)
}()

func newViewingConditions() viewingConditions {
	white := [3]float64{95.047, 100, 108.883}
	adapting := 200 / math.Pi * YFromLstar(50) / 100
	const backgroundLstar, surround = 50.0, 2.0
	w := mul3(xyzToCAM16, white)
	f := 0.8 + surround/10
	var c float64
	if f >= 0.9 {
		c = lerp(0.59, 0.69, (f-0.9)*10)
	} else {
		c = lerp(0.525, 0.59, (f-0.8)*10)
	}
	d := min(max(f*(1-1/3.6*math.Exp((-adapting-42)/92)), 0), 1)
	var rgbD [3]float64
	for i := range 3 {
		rgbD[i] = d*(100/w[i]) + 1 - d
	}
	k := 1 / (5*adapting + 1)
	k4 := k * k * k * k
	k4F := 1 - k4
	fl := k4*adapting + 0.1*k4F*k4F*math.Cbrt(5*adapting)
	n := YFromLstar(backgroundLstar) / white[1]
	nbb := 0.725 / math.Pow(n, 0.2)
	var rgbA [3]float64
	for i := range 3 {
		af := math.Pow(fl*rgbD[i]*w[i]/100, 0.42)
		rgbA[i] = 400 * af / (af + 27.13)
	}
	return viewingConditions{
		n: n, aw: (2*rgbA[0] + rgbA[1] + 0.05*rgbA[2]) * nbb,
		nbb: nbb, ncb: nbb, c: c, nc: f, fl: fl, flRoot: math.Pow(fl, 0.25),
		z: 1.48 + math.Sqrt(n), rgbD: rgbD,
	}
}

// cam16 returns the lightness J, chroma and hue in degrees of a color in
// linear sRGB from 0 to 100.
func cam16(linrgb [3]float64) (j, chroma, hue float64) {
	vc := defaultViewing
	sd := mul3(scaledDiscount, linrgb)
	rA, gA, bA := chromaticAdaptation(sd[0]), chromaticAdaptation(sd[1]), chromaticAdaptation(sd[2])
	a := (11*rA - 12*gA + bA) / 11
	b := (rA + gA - 2*bA) / 9
	u := (20*rA + 20*gA + 21*bA) / 20
	p2 := (40*rA + 20*gA + bA) / 20
	hue = degrees(math.Atan2(b, a))
	j = 100 * math.Pow(p2*vc.nbb/vc.aw, vc.c*vc.z)
	huePrime := hue
	if huePrime < 20.14 {
		huePrime += 360
	}
	eHue := 0.25 * (math.Cos(huePrime*math.Pi/180+2) + 3.8)
	p1 := 50000.0 / 13 * eHue * vc.nc * vc.ncb
	t := p1 * math.Hypot(a, b) / (u + 0.305)
	alpha := math.Pow(t, 0.9) * math.Pow(1.64-math.Pow(0.29, vc.n), 0.73)
	return j, alpha * math.Sqrt(j/100), hue
}

// chromaticAdaptation compresses a scaled, discounted cone response.
func chromaticAdaptation(component float64) float64 {
	af := math.Pow(math.Abs(component), 0.42)
	return sign(component) * 400 * af / (af + 27.13)
}

// inverseChromaticAdaptation undoes chromaticAdaptation.
func inverseChromaticAdaptation(adapted float64) float64 {
	abs := math.Abs(adapted)
	base := max(0, 27.13*abs/(400-abs))
	return sign(adapted) * math.Pow(base, 1/0.42)
}

// LstarFromY returns CIELAB's L* of a relative luminance Y from 0 to 100.
func LstarFromY(y float64) float64 {
	const e, kappa = 216.0 / 24389, 24389.0 / 27
	t := y / 100
	if t > e {
		return 116*math.Cbrt(t) - 16
	}
	return kappa * t
}

// YFromLstar returns the relative luminance Y from 0 to 100 of an L*.
func YFromLstar(lstar float64) float64 {
	const e, kappa = 216.0 / 24389, 24389.0 / 27
	ft := (lstar + 16) / 116
	if ft3 := ft * ft * ft; ft3 > e {
		return 100 * ft3
	}
	return 100 * lstar / kappa
}

func mul3(m [3][3]float64, v [3]float64) [3]float64 {
	return [3]float64{
		m[0][0]*v[0] + m[0][1]*v[1] + m[0][2]*v[2],
		m[1][0]*v[0] + m[1][1]*v[1] + m[1][2]*v[2],
		m[2][0]*v[0] + m[2][1]*v[1] + m[2][2]*v[2],
	}
}

func invert3(m [3][3]float64) [3][3]float64 {
	c00 := m[1][1]*m[2][2] - m[1][2]*m[2][1]
	c01 := m[1][2]*m[2][0] - m[1][0]*m[2][2]
	c02 := m[1][0]*m[2][1] - m[1][1]*m[2][0]
	det := m[0][0]*c00 + m[0][1]*c01 + m[0][2]*c02
	return [3][3]float64{
		{c00 / det, (m[0][2]*m[2][1] - m[0][1]*m[2][2]) / det, (m[0][1]*m[1][2] - m[0][2]*m[1][1]) / det},
		{c01 / det, (m[0][0]*m[2][2] - m[0][2]*m[2][0]) / det, (m[0][2]*m[1][0] - m[0][0]*m[1][2]) / det},
		{c02 / det, (m[0][1]*m[2][0] - m[0][0]*m[2][1]) / det, (m[0][0]*m[1][1] - m[0][1]*m[1][0]) / det},
	}
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

func sign(v float64) float64 {
	switch {
	case v < 0:
		return -1
	case v > 0:
		return 1
	}
	return 0
}
