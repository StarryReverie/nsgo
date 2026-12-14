//go:build darwin

package apple

import (
	"strings"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func init() { driver.SystemFontLister = SystemFonts }

const ctFontMonoSpaceTrait uint32 = 1 << 10

var (
	ctFontManagerCopyAvailableFontFamilyNames func() uintptr
	loadSystemFonts                           sync.Once
)

// SystemFonts enumerates installed font families via CoreText.
func SystemFonts() []driver.SystemFontFamily {
	loadSystemFonts.Do(func() {
		ct := load("/System/Library/Frameworks/CoreText.framework/CoreText")
		purego.RegisterLibFunc(&ctFontManagerCopyAvailableFontFamilyNames, ct, "CTFontManagerCopyAvailableFontFamilyNames")
	})
	arr := ctFontManagerCopyAvailableFontFamilyNames()
	if arr == 0 {
		return nil
	}
	defer Release(arr)

	n := cfArrayGetCount(arr)
	out := make([]driver.SystemFontFamily, 0, n)
	for i := range n {
		cfName := cfArrayGetValueAtIndex(arr, i)
		if cfName == 0 {
			continue
		}
		name := strings.TrimSpace(GoString(objc.ID(cfName)))
		if name == "" || strings.HasPrefix(name, ".") || strings.ContainsRune(name, ',') {
			continue
		}
		var mono bool
		attrs := dictionary([]uintptr{attrFamilyName}, []uintptr{cfName})
		desc := ctFontDescriptorCreateWithAttrs(attrs)
		font := ctFontCreateWithDescriptor(desc, 12, 0)
		Release(desc)
		Release(attrs)
		if font != 0 {
			have := ctFontCopyFamilyName(font)
			if have != 0 {
				if GoString(objc.ID(have)) == name {
					mono = ctFontGetSymbolicTraits(font)&ctFontMonoSpaceTrait != 0
				}
				Release(have)
			}
			Release(font)
		}
		out = append(out, driver.SystemFontFamily{
			Name:      name,
			Monospace: mono,
		})
	}
	return driver.NormalizeSystemFonts(out)
}
