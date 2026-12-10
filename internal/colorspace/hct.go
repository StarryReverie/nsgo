package colorspace

import "math"

// HCT is a color in Material's HCT: CAM16's hue in degrees from 0 to 360
// and chroma, and CIELAB's L* as its tone from 0 to 100.
type HCT struct{ H, C, T float64 }

// yFromLinrgb weighs linear sRGB into relative luminance.
var yFromLinrgb = [3]float64{0.2126, 0.7152, 0.0722}

// HCT returns c in HCT; c is clamped to the gamut first.
func (c RGB) HCT() HCT {
	c = c.Clamped()
	lin := [3]float64{Linearize(c[0]) * 100, Linearize(c[1]) * 100, Linearize(c[2]) * 100}
	_, chroma, hue := cam16(lin)
	y := yFromLinrgb[0]*lin[0] + yFromLinrgb[1]*lin[1] + yFromLinrgb[2]*lin[2]
	return HCT{H: hue, C: chroma, T: LstarFromY(y)}
}

// RGB returns c in sRGB. A color past the gamut becomes the one of its
// hue and tone with the most chroma inside it.
func (c HCT) RGB() RGB {
	if c.C < 0.0001 || c.T < 0.0001 || c.T > 99.9999 {
		v := Delinearize(YFromLstar(c.T) / 100)
		return RGB{v, v, v}.Clamped()
	}
	hue := math.Mod(c.H, 360)
	if hue < 0 {
		hue += 360
	}
	radians := hue * math.Pi / 180
	y := YFromLstar(c.T)
	lin, ok := findByJ(radians, c.C, y)
	if !ok {
		lin = bisectToLimit(y, radians)
	}
	return RGB{Delinearize(lin[0] / 100), Delinearize(lin[1] / 100), Delinearize(lin[2] / 100)}.Clamped()
}

// findByJ finds the linear sRGB, from 0 to 100, of a hue, chroma and
// luminance by Newton's method on CAM16's J, and reports false when the
// color lies past the gamut.
func findByJ(hue, chroma, y float64) ([3]float64, bool) {
	vc := defaultViewing
	j := math.Sqrt(y) * 11
	tInner := 1 / math.Pow(1.64-math.Pow(0.29, vc.n), 0.73)
	eHue := 0.25 * (math.Cos(hue+2) + 3.8)
	p1 := eHue * (50000.0 / 13) * vc.nc * vc.ncb
	hSin, hCos := math.Sincos(hue)
	for round := range 5 {
		jn := j / 100
		var alpha float64
		if chroma != 0 && j != 0 {
			alpha = chroma / math.Sqrt(jn)
		}
		t := math.Pow(alpha*tInner, 1/0.9)
		p2 := vc.aw * math.Pow(jn, 1/vc.c/vc.z) / vc.nbb
		gamma := 23 * (p2 + 0.305) * t / (23*p1 + 11*t*hCos + 108*t*hSin)
		a, b := gamma*hCos, gamma*hSin
		rA := (460*p2 + 451*a + 288*b) / 1403
		gA := (460*p2 - 891*a - 261*b) / 1403
		bA := (460*p2 - 220*a - 6300*b) / 1403
		lin := mul3(linrgbFromScaledDiscount, [3]float64{
			inverseChromaticAdaptation(rA), inverseChromaticAdaptation(gA), inverseChromaticAdaptation(bA),
		})
		if lin[0] < 0 || lin[1] < 0 || lin[2] < 0 {
			return lin, false
		}
		fnj := yFromLinrgb[0]*lin[0] + yFromLinrgb[1]*lin[1] + yFromLinrgb[2]*lin[2]
		if fnj <= 0 {
			return lin, false
		}
		if round == 4 || math.Abs(fnj-y) < 0.002 {
			return lin, lin[0] <= 100.01 && lin[1] <= 100.01 && lin[2] <= 100.01
		}
		// fn(j) grows about as j², so 2·fn(j)/j stands in for fn'(j).
		j -= (fnj - y) * j / (2 * fnj)
	}
	return [3]float64{}, false
}

// criticalPlanes are the linear channel values, from 0 to 100, halfway
// between consecutive 8-bit sRGB values.
var criticalPlanes = func() (p [255]float64) {
	for i := range p {
		p[i] = Linearize((float64(i)+0.5)/255) * 100
	}
	return p
}()

// bisectToLimit finds the most chromatic color in the gamut of a hue and
// luminance, in linear sRGB from 0 to 100: it narrows the edge of the
// gamut's slice at y to the segment that crosses the hue, then bisects
// that segment along each channel's critical planes.
func bisectToLimit(y, target float64) [3]float64 {
	left, right := bisectToSegment(y, target)
	leftHue := hueOf(left)
	for axis := range 3 {
		if left[axis] == right[axis] {
			continue
		}
		var lPlane, rPlane int
		if left[axis] < right[axis] {
			lPlane, rPlane = planeBelow(trueDelinearized(left[axis])), planeAbove(trueDelinearized(right[axis]))
		} else {
			lPlane, rPlane = planeAbove(trueDelinearized(left[axis])), planeBelow(trueDelinearized(right[axis]))
		}
		for range 8 {
			if abs(rPlane-lPlane) <= 1 {
				break
			}
			mPlane := (lPlane + rPlane) / 2
			mid := setCoordinate(left, criticalPlanes[mPlane], right, axis)
			midHue := hueOf(mid)
			if inCyclicOrder(leftHue, target, midHue) {
				right, rPlane = mid, mPlane
			} else {
				left, leftHue, lPlane = mid, midHue, mPlane
			}
		}
	}
	return [3]float64{(left[0] + right[0]) / 2, (left[1] + right[1]) / 2, (left[2] + right[2]) / 2}
}

// bisectToSegment returns the two vertices of the gamut's slice at y
// whose hues enclose target.
func bisectToSegment(y, target float64) (left, right [3]float64) {
	var leftHue, rightHue float64
	initialized, uncut := false, true
	for n := range 12 {
		mid, ok := nthVertex(y, n)
		if !ok {
			continue
		}
		midHue := hueOf(mid)
		if !initialized {
			left, right, leftHue, rightHue = mid, mid, midHue, midHue
			initialized = true
			continue
		}
		if uncut || inCyclicOrder(leftHue, midHue, rightHue) {
			uncut = false
			if inCyclicOrder(leftHue, target, midHue) {
				right, rightHue = mid, midHue
			} else {
				left, leftHue = mid, midHue
			}
		}
	}
	return left, right
}

// nthVertex returns the nth of the 12 points where the plane of
// luminance y may cross an edge of the linear sRGB cube, and whether it
// does.
func nthVertex(y float64, n int) ([3]float64, bool) {
	kR, kG, kB := yFromLinrgb[0], yFromLinrgb[1], yFromLinrgb[2]
	coordA, coordB := 0.0, 0.0
	if n%4 > 1 {
		coordA = 100
	}
	if n%2 != 0 {
		coordB = 100
	}
	var v [3]float64
	var free float64
	switch {
	case n < 4:
		free = (y - coordA*kG - coordB*kB) / kR
		v = [3]float64{free, coordA, coordB}
	case n < 8:
		free = (y - coordB*kR - coordA*kB) / kG
		v = [3]float64{coordB, free, coordA}
	default:
		free = (y - coordA*kR - coordB*kG) / kB
		v = [3]float64{coordA, coordB, free}
	}
	return v, free >= 0 && free <= 100
}

// hueOf returns the CAM16 hue in radians of linear sRGB from 0 to 100.
func hueOf(linrgb [3]float64) float64 {
	sd := mul3(scaledDiscount, linrgb)
	rA, gA, bA := chromaticAdaptation(sd[0]), chromaticAdaptation(sd[1]), chromaticAdaptation(sd[2])
	return math.Atan2((rA+gA-2*bA)/9, (11*rA-12*gA+bA)/11)
}

// inCyclicOrder reports whether a, b and c, in radians, come in that
// order counterclockwise.
func inCyclicOrder(a, b, c float64) bool {
	return sanitizeRadians(b-a) < sanitizeRadians(c-a)
}

func sanitizeRadians(angle float64) float64 {
	return math.Mod(angle+math.Pi*8, math.Pi*2)
}

// setCoordinate returns the point on the segment from source to target
// whose axis channel is coordinate.
func setCoordinate(source [3]float64, coordinate float64, target [3]float64, axis int) [3]float64 {
	t := (coordinate - source[axis]) / (target[axis] - source[axis])
	return [3]float64{
		source[0] + (target[0]-source[0])*t,
		source[1] + (target[1]-source[1])*t,
		source[2] + (target[2]-source[2])*t,
	}
}

// trueDelinearized returns a linear channel from 0 to 100 as an
// unrounded 8-bit sRGB value.
func trueDelinearized(c float64) float64 { return Delinearize(c/100) * 255 }

func planeBelow(x float64) int { return int(math.Floor(x - 0.5)) }
func planeAbove(x float64) int { return int(math.Ceil(x - 0.5)) }

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
