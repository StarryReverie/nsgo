//go:build linux && !android

package linux

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func init() { driver.SystemFontLister = SystemFonts }

// fcFontSet mirrors fontconfig's FcFontSet struct layout.
type fcFontSet struct {
	nfont int32
	sfont int32
	fonts *uintptr
}

var sysFontLibs struct {
	once               sync.Once
	fcPatternCreate    func() uintptr
	fcPatternDestroy   func(pattern uintptr)
	fcPatternGetString func(pattern uintptr, object *byte, n int32, s *uintptr) int32
	fcPatternGetInt    func(pattern uintptr, object *byte, n int32, i *int32) int32
	fcObjectSetCreate  func() uintptr
	fcObjectSetAdd     func(os uintptr, object *byte) int32
	fcObjectSetDestroy func(os uintptr)
	fcFontList         func(config, pattern, os uintptr) *fcFontSet
	fcFontSetDestroy   func(fs *fcFontSet)
}

func bindSystemFontLibs() {
	sysFontLibs.once.Do(func() {
		if err := loadFontconfig(); err != nil {
			return
		}
		lib, err := purego.Dlopen("libfontconfig.so.1", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		bindOptional(&sysFontLibs.fcPatternCreate, lib, "FcPatternCreate")
		bindOptional(&sysFontLibs.fcPatternDestroy, lib, "FcPatternDestroy")
		bindOptional(&sysFontLibs.fcPatternGetString, lib, "FcPatternGetString")
		bindOptional(&sysFontLibs.fcPatternGetInt, lib, "FcPatternGetInteger")
		bindOptional(&sysFontLibs.fcObjectSetCreate, lib, "FcObjectSetCreate")
		bindOptional(&sysFontLibs.fcObjectSetAdd, lib, "FcObjectSetAdd")
		bindOptional(&sysFontLibs.fcObjectSetDestroy, lib, "FcObjectSetDestroy")
		bindOptional(&sysFontLibs.fcFontList, lib, "FcFontList")
		bindOptional(&sysFontLibs.fcFontSetDestroy, lib, "FcFontSetDestroy")
	})
}

// SystemFonts enumerates installed font families via fontconfig.
func SystemFonts() []driver.SystemFontFamily {
	bindSystemFontLibs()
	l := &sysFontLibs
	if l.fcPatternCreate == nil || l.fcPatternDestroy == nil || l.fcPatternGetString == nil ||
		l.fcObjectSetCreate == nil || l.fcObjectSetAdd == nil || l.fcObjectSetDestroy == nil ||
		l.fcFontList == nil || l.fcFontSetDestroy == nil {
		return nil
	}

	pat := l.fcPatternCreate()
	if pat == 0 {
		return nil
	}
	defer l.fcPatternDestroy(pat)

	oset := l.fcObjectSetCreate()
	if oset == 0 {
		return nil
	}
	defer l.fcObjectSetDestroy(oset)

	keyFamily := cstr("family")
	keySpacing := cstr("spacing")
	l.fcObjectSetAdd(oset, keyFamily)
	l.fcObjectSetAdd(oset, keySpacing)

	fs := l.fcFontList(0, pat, oset)
	if fs == nil {
		return nil
	}
	defer l.fcFontSetDestroy(fs)

	if fs.nfont <= 0 || fs.fonts == nil {
		return nil
	}

	// Fontconfig spacing constants: FC_DUAL=90, FC_MONO=100, FC_CHARCELL=110.
	const fcSpacingDual = 90
	patterns := unsafe.Slice(fs.fonts, fs.nfont)
	out := make([]driver.SystemFontFamily, 0, len(patterns))
	for _, p := range patterns {
		if p == 0 {
			continue
		}
		var fam uintptr
		if l.fcPatternGetString(p, keyFamily, 0, &fam) != 0 || fam == 0 {
			continue
		}
		var mono bool
		if l.fcPatternGetInt != nil {
			var spacing int32
			if l.fcPatternGetInt(p, keySpacing, 0, &spacing) == 0 && spacing >= fcSpacingDual {
				mono = true
			}
		}
		out = append(out, driver.SystemFontFamily{
			Name:      goString(fam),
			Monospace: mono,
		})
	}
	return driver.NormalizeSystemFonts(out)
}
