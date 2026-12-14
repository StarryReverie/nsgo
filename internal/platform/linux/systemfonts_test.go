//go:build linux && !android

package linux

import (
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/nsgo-dev/nsgo/core"
)

func TestSystemFonts(t *testing.T) {
	if err := RegisterFont(goregular.TTF); err != nil {
		t.Fatalf("RegisterFont(goregular): %v", err)
	}
	if err := RegisterFont(gomono.TTF); err != nil {
		t.Fatalf("RegisterFont(gomono): %v", err)
	}

	fonts := core.SystemFonts()
	if len(fonts) == 0 {
		t.Fatal("core.SystemFonts() returned no fonts")
	}
	byKey := make(map[string]core.SystemFontFamily, len(fonts))
	for i, f := range fonts {
		if f.Name == "" {
			t.Fatalf("fonts[%d] has empty name", i)
		}
		if strings.ContainsRune(f.Name, ',') {
			t.Fatalf("fonts[%d] = %q contains comma", i, f.Name)
		}
		key := strings.ToLower(f.Name)
		if _, dup := byKey[key]; dup {
			t.Fatalf("duplicate family %q", f.Name)
		}
		byKey[key] = f
		if i > 0 && strings.ToLower(fonts[i-1].Name) > key {
			t.Fatalf("fonts not sorted at %d: %q > %q", i, fonts[i-1].Name, f.Name)
		}
	}

	goSans, ok := byKey["go"]
	if !ok {
		t.Fatalf("registered proportional family %q missing from SystemFonts(): %+v", "Go", fonts)
	}
	if goSans.Monospace {
		t.Errorf("Go reported Monospace=true, want false")
	}
	goMono, ok := byKey["go mono"]
	if !ok {
		t.Fatalf("registered monospace family %q missing from SystemFonts(): %+v", "Go Mono", fonts)
	}
	if !goMono.Monospace {
		t.Errorf("Go Mono reported Monospace=false, want true")
	}

	bindFontLibs()
	if sans := fontconfigMatch("sans-serif"); sans != "" && !strings.ContainsRune(sans, ',') {
		if _, ok := byKey[strings.ToLower(sans)]; !ok {
			t.Errorf("sans-serif match %q missing from SystemFonts()", sans)
		}
	}
	if mono := fontconfigMatch("monospace"); mono != "" && !strings.ContainsRune(mono, ',') {
		if _, ok := byKey[strings.ToLower(mono)]; !ok {
			t.Errorf("monospace match %q missing from SystemFonts()", mono)
		}
	}
	t.Logf("enumerated %d font families: %+v", len(fonts), fonts[:min(len(fonts), 8)])
}
