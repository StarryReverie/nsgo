package core

import (
	"errors"
	"math"

	"github.com/nsgo-dev/nsgo/internal/colorspace"
)

// ColorMap maps a color from the space an app writes its colors in
// to the scheme's, so one set of colors shows in any scheme the app
// offers: an app written in one palette passes each color through the
// scheme the user chose. Map keeps a color's alpha and the zero Color,
// which means unset. Theme.Mapped maps a whole theme.
type ColorMap interface {
	Map(Color) Color
}

// OKLCHScheme maps colors by moving them in OKLCH. Its zero value maps
// every color to itself.
type OKLCHScheme struct {
	// Lightness is the OKLab lightness black and white map to, between
	// which every lightness maps linearly; {1, 0} turns a dark palette
	// light. The zero value keeps lightness.
	Lightness [2]float32
	// Hue turns the hue, in degrees.
	Hue float32
	// Chroma changes chroma by a fraction: -1 removes it, 0 keeps it, 1
	// doubles it.
	Chroma float32
}

// Map returns c moved in OKLCH; a color past sRGB keeps its lightness
// and hue and takes the most chroma sRGB has there.
func (s OKLCHScheme) Map(c Color) Color {
	return mapRGB(c, func(rgb colorspace.RGB) colorspace.RGB {
		lch := rgb.OKLab().LCh()
		if lo, hi := s.Lightness[0], s.Lightness[1]; lo != 0 || hi != 0 {
			lch.L = float64(lo) + lch.L*float64(hi-lo)
		}
		lch.H += float64(s.Hue)
		lch.C *= max(1+float64(s.Chroma), 0)
		return lch.RGB()
	})
}

// HCTScheme maps colors by moving them in Material's HCT, whose tone is
// CIELAB's L* and whose hue and chroma are CAM16's, as Android's dynamic
// colors do. Its zero value maps every color to itself.
type HCTScheme struct {
	// Tone is the tone, from 0 to 100, black and white map to, between
	// which every tone maps linearly; {100, 0} turns a dark palette light.
	// The zero value keeps tone.
	Tone [2]float32
	// Hue turns the hue, in degrees.
	Hue float32
	// Chroma changes chroma by a fraction: -1 removes it, 0 keeps it, 1
	// doubles it.
	Chroma float32
}

// Map returns c moved in HCT; a color past sRGB keeps its hue and tone
// and takes the most chroma sRGB has there.
func (s HCTScheme) Map(c Color) Color {
	return mapRGB(c, func(rgb colorspace.RGB) colorspace.RGB {
		hct := rgb.HCT()
		if lo, hi := s.Tone[0], s.Tone[1]; lo != 0 || hi != 0 {
			hct.T = float64(lo) + hct.T/100*float64(hi-lo)
		}
		hct.H += float64(s.Hue)
		hct.C *= max(1+float64(s.Chroma), 0)
		return hct.RGB()
	})
}

// AnchorScheme maps colors through pairs of anchors: each anchor of the
// app's space maps to its counterpart exactly, and every other color in
// between, interpolated in OKLab by a polyharmonic spline over an affine
// fit, so a color far from every anchor follows the anchors' overall
// shift. NewAnchorScheme makes one.
type AnchorScheme struct {
	from    []colorspace.Lab
	weights [][3]float64 // one per anchor
	// affine is the polynomial part: a constant and, unless the anchors
	// lie in a plane, a linear term per OKLab axis.
	affine [4][3]float64
}

// NewAnchorScheme returns the scheme that maps from[i] to to[i]. It
// reports an error for no anchors, lengths that differ, an anchor's
// alpha, which the scheme keeps, and two anchors of the same color.
func NewAnchorScheme(from, to []Color) (*AnchorScheme, error) {
	if len(from) == 0 || len(from) != len(to) {
		return nil, errors.New("core: an anchor scheme needs as many anchors to map to as from")
	}
	s := &AnchorScheme{from: make([]colorspace.Lab, len(from))}
	targets := make([]colorspace.Lab, len(to))
	for i := range from {
		if from[i]&0xff != 0xff || to[i]&0xff != 0xff {
			return nil, errors.New("core: an anchor scheme's anchors must be opaque")
		}
		s.from[i] = colorRGB(from[i]).OKLab()
		targets[i] = colorRGB(to[i]).OKLab()
		for j := range i {
			if from[j] == from[i] {
				return nil, errors.New("core: an anchor scheme has two anchors of the same color")
			}
		}
	}
	// Solve the spline with an affine part, or with a constant alone when
	// the anchors lie in a plane and leave the affine part undetermined.
	for _, terms := range []int{4, 1} {
		if len(from) < terms {
			continue
		}
		if s.solve(targets, terms) {
			return s, nil
		}
	}
	return nil, errors.New("core: an anchor scheme's anchors leave the mapping undetermined")
}

// solve fits the spline to the targets with terms polynomial terms, and
// reports false when the system is singular.
func (s *AnchorScheme) solve(targets []colorspace.Lab, terms int) bool {
	n := len(s.from)
	size := n + terms
	a := make([][]float64, size)
	for i := range a {
		a[i] = make([]float64, size+3)
	}
	poly := func(p colorspace.Lab) [4]float64 { return [4]float64{1, p.L, p.A, p.B} }
	for i, p := range s.from {
		for j, q := range s.from {
			a[i][j] = labDistance(p, q)
		}
		pp := poly(p)
		for k := range terms {
			a[i][n+k], a[n+k][i] = pp[k], pp[k]
		}
		a[i][size], a[i][size+1], a[i][size+2] = targets[i].L, targets[i].A, targets[i].B
	}
	x, ok := solveLinear(a, size)
	if !ok {
		return false
	}
	s.weights = x[:n]
	s.affine = [4][3]float64{}
	copy(s.affine[:], x[n:])
	return true
}

// Map returns c mapped through the anchors.
func (s *AnchorScheme) Map(c Color) Color {
	return mapRGB(c, func(rgb colorspace.RGB) colorspace.RGB {
		p := rgb.OKLab()
		poly := [4]float64{1, p.L, p.A, p.B}
		var out [3]float64
		for k, term := range poly {
			for d := range out {
				out[d] += s.affine[k][d] * term
			}
		}
		for i, q := range s.from {
			phi := labDistance(p, q)
			for d := range out {
				out[d] += s.weights[i][d] * phi
			}
		}
		return colorspace.Lab{L: out[0], A: out[1], B: out[2]}.LCh().RGB()
	})
}

func labDistance(p, q colorspace.Lab) float64 {
	dl, da, db := p.L-q.L, p.A-q.A, p.B-q.B
	return math.Sqrt(dl*dl + da*da + db*db)
}

// solveLinear solves the size equations of a, each row holding its
// coefficients and then three right-hand sides, by Gaussian elimination
// with partial pivoting, and reports false when they are singular.
func solveLinear(a [][]float64, size int) ([][3]float64, bool) {
	for col := range size {
		pivot := col
		for r := col + 1; r < size; r++ {
			if math.Abs(a[r][col]) > math.Abs(a[pivot][col]) {
				pivot = r
			}
		}
		if math.Abs(a[pivot][col]) < 1e-12 {
			return nil, false
		}
		a[col], a[pivot] = a[pivot], a[col]
		for r := range size {
			if r == col || a[r][col] == 0 {
				continue
			}
			f := a[r][col] / a[col][col]
			for k := col; k < size+3; k++ {
				a[r][k] -= f * a[col][k]
			}
		}
	}
	x := make([][3]float64, size)
	for i := range x {
		for d := range 3 {
			x[i][d] = a[i][size+d] / a[i][i]
		}
	}
	return x, true
}

// Mapped returns a copy of t whose palettes' colors, roles and Colors
// alike, s has mapped. A Tailwind theme's colors stay as they are.
func (t *Theme) Mapped(s ColorMap) *Theme {
	c := t.Clone()
	for _, p := range []*Palette{&c.Light, &c.Dark} {
		for _, name := range p.ColorNames() {
			if v, _ := p.Color(name); v != 0 {
				p.SetColor(name, s.Map(v))
			}
		}
	}
	return c
}

// mapRGB applies f to c's channels, keeping its alpha and the zero Color.
func mapRGB(c Color, f func(colorspace.RGB) colorspace.RGB) Color {
	if c == 0 {
		return 0
	}
	rgb := f(colorRGB(c))
	channel := func(v float64) Color { return Color(math.Round(min(max(v, 0), 1) * 255)) }
	return channel(rgb[0])<<24 | channel(rgb[1])<<16 | channel(rgb[2])<<8 | c&0xff
}

func colorRGB(c Color) colorspace.RGB {
	r, g, b, _ := c.Components()
	return colorspace.RGB{r, g, b}
}
