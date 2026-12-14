//go:build windows

package windows

import (
	"syscall"
	"unsafe"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func init() { driver.SystemFontLister = SystemFonts }

const (
	// IDWriteFontCollection
	collectionGetFontFamilyCount = 3

	// IDWriteFontFamily (after IDWriteFontList's 3..5)
	familyGetFamilyNames = 6

	// IDWriteLocalizedStrings
	localizedStringsGetCount        = 3
	localizedStringsFindLocaleName  = 4
	localizedStringsGetStringLength = 7
	localizedStringsGetString       = 8

	// IDWriteFont1 (after IDWriteFont's 3..13 and IDWriteFont1's 14..16)
	font1IsMonospacedFont = 17
)

var iidDWriteFont1 = parseGUID("acd16696-8c14-4f5d-877e-fe3fc1d32737")

// SystemFonts enumerates installed font families via DirectWrite.
func SystemFonts() []driver.SystemFontFamily {
	c := theSystemFonts()
	if c == nil {
		return nil
	}
	c.addRef()
	defer c.release()

	count := uint32(c.call(collectionGetFontFamilyCount))
	if count == 0 {
		return nil
	}
	enUS := wide("en-us")
	out := make([]driver.SystemFontFamily, 0, count)
	for i := range count {
		var family *comObject
		if failed(c.call(collectionGetFontFamily, uintptr(i), uintptr(unsafe.Pointer(&family)))) || family == nil {
			continue
		}
		var names *comObject
		var name string
		if !failed(family.call(familyGetFamilyNames, uintptr(unsafe.Pointer(&names)))) && names != nil {
			name = readLocalizedFontName(names, enUS)
			names.release()
		}
		if name == "" {
			family.release()
			continue
		}
		var mono bool
		var font *comObject
		if !failed(family.call(familyGetFirstMatchingFont, fontWeight(driver.FontWeightNormal), dwStretchNormal, dwStyleNormal, uintptr(unsafe.Pointer(&font)))) && font != nil {
			if f1 := font.query(&iidDWriteFont1); f1 != nil {
				mono = f1.call(font1IsMonospacedFont) != 0
				f1.release()
			}
			font.release()
		}
		family.release()
		out = append(out, driver.SystemFontFamily{
			Name:      name,
			Monospace: mono,
		})
	}
	return driver.NormalizeSystemFonts(out)
}

func readLocalizedFontName(names *comObject, enUS *uint16) string {
	var idx uint32
	var exists int32
	if failed(names.call(localizedStringsFindLocaleName, uintptr(unsafe.Pointer(enUS)), uintptr(unsafe.Pointer(&idx)), uintptr(unsafe.Pointer(&exists)))) || exists == 0 {
		if uint32(names.call(localizedStringsGetCount)) == 0 {
			return ""
		}
		idx = 0
	}
	var length uint32
	if failed(names.call(localizedStringsGetStringLength, uintptr(idx), uintptr(unsafe.Pointer(&length)))) || length == 0 {
		return ""
	}
	buf := make([]uint16, length+1)
	if failed(names.call(localizedStringsGetString, uintptr(idx), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))) {
		return ""
	}
	return syscall.UTF16ToString(buf)
}
