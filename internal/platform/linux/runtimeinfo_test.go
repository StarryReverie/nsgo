//go:build linux && !android

package linux

import (
	"slices"
	"testing"
)

func TestFontconfigVersion(t *testing.T) {
	if got := fontconfigVersion(21501); got != "2.15.1" {
		t.Fatalf("fontconfigVersion(21501) = %q, want 2.15.1", got)
	}
}

func TestRuntimeInfoReportsGlycinAndItsFallback(t *testing.T) {
	needGlycin(t)
	got := RuntimeInfo()
	if len(got.Images) != 2 || got.Images[0].Name != "glycin" || got.Images[1].Name != "imagedecode" {
		t.Fatalf("Images = %+v, want glycin then imagedecode", got.Images)
	}
	if !slices.Contains(got.Images[0].MIMETypes, "image/png") || got.Images[0].Off != "" {
		t.Fatalf("glycin = %+v, want it on and reading PNG", got.Images[0])
	}
	if got.Fonts.Fontconfig == "" || got.Fonts.HarfBuzz == "" || got.Fonts.SansSerif == "" {
		t.Fatalf("Fonts = %+v, want fontconfig and HarfBuzz versions and a sans-serif family", got.Fonts)
	}
}
