package core

import "github.com/nsgo-dev/nsgo/internal/driver"

// SystemFontFamily describes an installed font family on the host system.
type SystemFontFamily = driver.SystemFontFamily

// SystemFonts returns the installed font families available on the host system,
// deduplicated and sorted by name. It returns nil on platforms without system
// font enumeration. Calling it may query system font services, so call it off
// the hot path.
func SystemFonts() []SystemFontFamily {
	if driver.SystemFontLister == nil {
		return nil
	}
	return driver.NormalizeSystemFonts(driver.SystemFontLister())
}
