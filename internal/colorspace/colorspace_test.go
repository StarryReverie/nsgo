package colorspace

import (
	"math"
	"testing"
)

func near(got, want, tol float64) bool { return math.Abs(got-want) <= tol }

// byteGrid calls f with sRGB colors whose 8-bit channels step by step.
func byteGrid(step int, f func(c RGB, r, g, b int)) {
	for r := 0; r < 256; r += step {
		for g := 0; g < 256; g += step {
			for b := 0; b < 256; b += step {
				f(RGB{float64(r) / 255, float64(g) / 255, float64(b) / 255}, r, g, b)
			}
		}
	}
}

func toByte(v float64) int { return int(math.Round(v * 255)) }

// TestOKLab checks Björn Ottosson's reference values for sRGB's primaries.
func TestOKLab(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   RGB
		want Lab
	}{
		{"white", RGB{1, 1, 1}, Lab{1, 0, 0}},
		{"red", RGB{1, 0, 0}, Lab{0.627955, 0.224863, 0.125846}},
		{"green", RGB{0, 1, 0}, Lab{0.866440, -0.233888, 0.179498}},
		{"blue", RGB{0, 0, 1}, Lab{0.452014, -0.032457, -0.311528}},
	} {
		got := tc.in.OKLab()
		if !near(got.L, tc.want.L, 1e-5) || !near(got.A, tc.want.A, 1e-5) || !near(got.B, tc.want.B, 1e-5) {
			t.Errorf("%s: OKLab = %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func TestOKLabRoundTrip(t *testing.T) {
	byteGrid(15, func(c RGB, r, g, b int) {
		back := c.OKLab().LCh().Lab().RGB()
		if toByte(back[0]) != r || toByte(back[1]) != g || toByte(back[2]) != b {
			t.Errorf("%d,%d,%d round trips to %v", r, g, b, back)
		}
	})
}

// TestOKLChGamutMapping checks that a color past the gamut keeps its
// lightness and hue and takes the most chroma the gamut has there.
func TestOKLChGamutMapping(t *testing.T) {
	for _, in := range []LCh{{0.7, 0.4, 150}, {0.3, 0.3, 20}, {0.9, 0.25, 260}} {
		if in.Lab().RGB().InGamut() {
			t.Fatalf("%+v: test color is inside the gamut", in)
		}
		rgb := in.RGB()
		if !rgb.InGamut() {
			t.Fatalf("%+v maps to %v, past the gamut", in, rgb)
		}
		got := rgb.OKLab().LCh()
		if !near(got.L, in.L, 0.005) || !near(got.H, in.H, 1) {
			t.Errorf("%+v maps to %+v: lightness or hue moved", in, got)
		}
		if (LCh{in.L, got.C + 0.005, in.H}).Lab().RGB().InGamut() {
			t.Errorf("%+v maps to chroma %v, below the gamut's edge", in, got.C)
		}
	}
	if got := (LCh{1.2, 0.1, 30}).RGB(); toByte(got[0])&toByte(got[1])&toByte(got[2]) != 255 {
		t.Errorf("lightness past 1 = %v, want white", got)
	}
}

func TestLuminance(t *testing.T) {
	for _, tc := range []struct {
		in   RGB
		want float64
	}{{RGB{0, 0, 0}, 0}, {RGB{1, 1, 1}, 1}, {RGB{1, 0, 0}, 0.2126}, {RGB{0.5, 0.5, 0.5}, 0.21404114}} {
		if got := tc.in.Luminance(); !near(got, tc.want, 1e-8) {
			t.Errorf("%v: Luminance = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestLstar(t *testing.T) {
	if got := YFromLstar(50); !near(got, 18.418651851244416, 1e-9) {
		t.Errorf("YFromLstar(50) = %v", got)
	}
	for _, l := range []float64{0, 1, 8, 8.1, 50, 99, 100} {
		if got := LstarFromY(YFromLstar(l)); !near(got, l, 1e-9) {
			t.Errorf("LstarFromY(YFromLstar(%v)) = %v", l, got)
		}
	}
}

// TestHCT checks Material Color Utilities' reference values.
func TestHCT(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   RGB
		j    float64
		want HCT
	}{
		{"red", RGB{1, 0, 0}, 46.445, HCT{27.408, 113.357, 53.233}},
		{"green", RGB{0, 1, 0}, 79.331, HCT{142.139, 108.410, 87.737}},
		{"blue", RGB{0, 0, 1}, 25.465, HCT{282.788, 87.230, 32.302}},
		{"white", RGB{1, 1, 1}, 100, HCT{209.492, 2.869, 100}},
	} {
		got := tc.in.HCT()
		if !near(got.H, tc.want.H, 0.001) || !near(got.C, tc.want.C, 0.001) || !near(got.T, tc.want.T, 0.001) {
			t.Errorf("%s: HCT = %+v, want %+v", tc.name, got, tc.want)
		}
		lin := [3]float64{Linearize(tc.in[0]) * 100, Linearize(tc.in[1]) * 100, Linearize(tc.in[2]) * 100}
		if j, _, _ := cam16(lin); !near(j, tc.j, 0.001) {
			t.Errorf("%s: J = %v, want %v", tc.name, j, tc.j)
		}
	}
	if got := (RGB{0, 0, 0}).HCT(); got.T != 0 || got.C > 1e-9 {
		t.Errorf("black: HCT = %+v", got)
	}
}

func TestHCTRoundTrip(t *testing.T) {
	byteGrid(15, func(c RGB, r, g, b int) {
		back := c.HCT().RGB()
		if toByte(back[0]) != r || toByte(back[1]) != g || toByte(back[2]) != b {
			t.Errorf("%d,%d,%d round trips to %v", r, g, b, back)
		}
	})
}

// TestHCTSolverLimit checks that a chroma past the gamut gives the most
// chromatic color of the hue and tone inside it.
func TestHCTSolverLimit(t *testing.T) {
	for hue := 0.0; hue < 360; hue += 15 {
		for _, tone := range []float64{20, 50, 80} {
			in := HCT{hue, 200, tone}
			rgb := in.RGB()
			if !rgb.InGamut() {
				t.Fatalf("%+v solves to %v, past the gamut", in, rgb)
			}
			got := rgb.HCT()
			if !near(got.T, tone, 0.5) {
				t.Errorf("%+v solves to tone %v", in, got.T)
			}
			if d := math.Abs(math.Mod(got.H-hue+540, 360) - 180); d > 2 {
				t.Errorf("%+v solves to hue %v", in, got.H)
			}
		}
	}
	if got := (HCT{120, 0, 50}).RGB(); got[0] != got[1] || got[1] != got[2] {
		t.Errorf("chroma 0 = %v, want a gray", got)
	}
}
