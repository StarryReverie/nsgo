//go:build linux && !android

package linux

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/ebitengine/purego"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// builtinMIMETypes are the formats imagedecode reads, which decodes what glycin does not.
var builtinMIMETypes = []string{"image/bmp", "image/gif", "image/jpeg", "image/png", "image/svg+xml", "image/webp"}

// fontLibs holds the fontconfig and HarfBuzz functions RuntimeInfo calls, bound once; a nil function is one the library lacks.
var fontLibs struct {
	once          sync.Once
	fcGetVersion  func() int32
	fcNameParse   func(name *byte) uintptr
	fcSubstitute  func(config, pattern uintptr, kind int32) int32
	fcDefaultSub  func(pattern uintptr)
	fcFontMatch   func(config, pattern uintptr, result *int32) uintptr
	fcGetString   func(pattern uintptr, object *byte, n int32, s *uintptr) int32
	fcDestroy     func(pattern uintptr)
	hbVersionText func() uintptr
}

// RuntimeInfo reports the fonts and image decoders the backend uses (core.NativeRuntime).
func RuntimeInfo() driver.RuntimeInfo {
	return driver.RuntimeInfo{Fonts: fontRuntime(), Images: imageDecoders()}
}

func imageDecoders() []driver.ImageDecoder {
	glycin := driver.ImageDecoder{Name: "glycin"}
	if glycinAvailable() {
		glycin.MIMETypes = slices.Sorted(maps.Keys(glycinMimes))
	} else {
		glycin.Off = glycinOff
	}
	return []driver.ImageDecoder{glycin, {Name: "imagedecode", MIMETypes: slices.Clone(builtinMIMETypes)}}
}

func fontRuntime() driver.FontRuntime {
	bindFontLibs()
	f := driver.FontRuntime{
		UI:        uiFontFamily(),
		SansSerif: fontconfigMatch("sans-serif"),
		Serif:     fontconfigMatch("serif"),
		Monospace: fontconfigMatch("monospace"),
	}
	if fontLibs.fcGetVersion != nil {
		f.Fontconfig = fontconfigVersion(fontLibs.fcGetVersion())
	}
	if fontLibs.hbVersionText != nil {
		f.HarfBuzz = goString(fontLibs.hbVersionText())
	}
	return f
}

// fontconfigVersion spells FcGetVersion's MAJOR*10000+MINOR*100+REVISION.
func fontconfigVersion(v int32) string {
	return fmt.Sprintf("%d.%d.%d", v/10000, v/100%100, v%100)
}

func bindFontLibs() {
	fontLibs.once.Do(func() {
		if err := loadFontconfig(); err == nil {
			if lib, err := purego.Dlopen("libfontconfig.so.1", purego.RTLD_NOW|purego.RTLD_GLOBAL); err == nil {
				bindOptional(&fontLibs.fcGetVersion, lib, "FcGetVersion")
				bindOptional(&fontLibs.fcNameParse, lib, "FcNameParse")
				bindOptional(&fontLibs.fcSubstitute, lib, "FcConfigSubstitute")
				bindOptional(&fontLibs.fcDefaultSub, lib, "FcDefaultSubstitute")
				bindOptional(&fontLibs.fcFontMatch, lib, "FcFontMatch")
				bindOptional(&fontLibs.fcGetString, lib, "FcPatternGetString")
				bindOptional(&fontLibs.fcDestroy, lib, "FcPatternDestroy")
			}
		}
		// Pango shapes with HarfBuzz, so it is loaded wherever text is.
		if lib, err := loadSharedLib("HarfBuzz", "libharfbuzz.so.0", "libharfbuzz.so"); err == nil {
			bindOptional(&fontLibs.hbVersionText, lib, "hb_version_string")
		}
	})
}

// bindOptional registers fn as lib's sym, leaving it nil where lib lacks sym.
func bindOptional(fn any, lib uintptr, sym string) {
	if _, err := purego.Dlsym(lib, sym); err == nil {
		purego.RegisterLibFunc(fn, lib, sym)
	}
}

// fontconfigMatch returns the family fontconfig picks for the family name, as Pango does for text in it.
func fontconfigMatch(name string) string {
	l := &fontLibs
	if l.fcNameParse == nil || l.fcSubstitute == nil || l.fcDefaultSub == nil || l.fcFontMatch == nil || l.fcGetString == nil || l.fcDestroy == nil {
		return ""
	}
	pattern := l.fcNameParse(cstr(name))
	if pattern == 0 {
		return ""
	}
	defer l.fcDestroy(pattern)
	const fcMatchPattern = 0
	l.fcSubstitute(0, pattern, fcMatchPattern)
	l.fcDefaultSub(pattern)
	var result int32
	match := l.fcFontMatch(0, pattern, &result)
	if match == 0 {
		return ""
	}
	defer l.fcDestroy(match)
	var family uintptr
	if l.fcGetString(match, cstr("family"), 0, &family) != 0 {
		return ""
	}
	return strings.TrimSpace(goString(family))
}
