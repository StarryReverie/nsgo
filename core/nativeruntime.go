package core

import "github.com/nsgo-dev/nsgo/internal/driver"

// NativeRuntimeInfo describes the native libraries the platform draws text and decodes images with.
type NativeRuntimeInfo = driver.RuntimeInfo

// FontRuntime describes the fonts text takes and the libraries that find and shape them.
type FontRuntime = driver.FontRuntime

// ImageDecoder is one image decoder, in the order the platform tries them.
type ImageDecoder = driver.ImageDecoder

// NativeRuntime reports the native libraries the platform draws text and decodes images with, for an app's diagnostics. It is empty on platforms that report none, so far all but Linux. It may load libraries, so call it off the hot path.
func NativeRuntime() NativeRuntimeInfo {
	if driver.RuntimeReporter == nil {
		return NativeRuntimeInfo{}
	}
	return driver.RuntimeReporter()
}
