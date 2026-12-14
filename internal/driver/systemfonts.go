package driver

import (
	"cmp"
	"slices"
	"strings"
)

// SystemFontFamily describes an installed font family reported by the platform.
type SystemFontFamily struct {
	Name      string
	Monospace bool
}

// SystemFontLister is set by a backend that enumerates installed system font families.
var SystemFontLister func() []SystemFontFamily

// NormalizeSystemFonts trims, filters unusable internal/comma-bearing names,
// deduplicates case-insensitively (combining Monospace flags), and sorts
// system font families by name.
func NormalizeSystemFonts(in []SystemFontFamily) []SystemFontFamily {
	if len(in) == 0 {
		return nil
	}
	byKey := make(map[string]int, len(in))
	out := make([]SystemFontFamily, 0, len(in))
	for _, f := range in {
		name := strings.TrimSpace(f.Name)
		if name == "" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "@") || strings.ContainsRune(name, ',') {
			continue
		}
		key := strings.ToLower(name)
		if idx, ok := byKey[key]; ok {
			if f.Monospace {
				out[idx].Monospace = true
			}
			continue
		}
		byKey[key] = len(out)
		out = append(out, SystemFontFamily{Name: name, Monospace: f.Monospace})
	}
	if len(out) == 0 {
		return nil
	}
	slices.SortFunc(out, func(a, b SystemFontFamily) int {
		if c := cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})
	return out
}
