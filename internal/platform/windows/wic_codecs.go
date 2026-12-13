//go:build windows

package windows

import (
	"sync"
	"syscall"
	"unsafe"
)

var wicBitmapCodecInfo = parseGUID("e87a44c4-b76e-4c47-8b09-298eb12a2714")

const (
	wicCreateComponentEnumerator = 23
	wicDecoderComponent          = 1
	wicEnumerateDefault          = 0
	wicCodecMatchesMimeType      = 22
	enumUnknownNext              = 3
	wicEnumerationEnd            = 1 // S_FALSE from IEnumUnknown.Next.
)

// Only a completed probe without a matching decoder skips WIC.
var wicMayDecodeWebP = sync.OnceValue(func() bool {
	factory, closeFactory, err := openWICFactory()
	if err != nil {
		return true
	}
	defer closeFactory()
	registered, err := wicHasDecoder(factory, "image/webp")
	return registered || err != nil
})

func wicHasDecoder(factory *comObject, mime string) (bool, error) {
	name, err := syscall.UTF16PtrFromString(mime)
	if err != nil {
		return false, err
	}
	var decoders *comObject
	if hr := factory.call(wicCreateComponentEnumerator, wicDecoderComponent, wicEnumerateDefault,
		uintptr(unsafe.Pointer(&decoders))); failed(hr) {
		return false, hresultError("windows: enumerate image decoders", hr)
	}
	defer decoders.release()
	var probeError error
	for {
		var decoder *comObject
		switch hr := decoders.call(enumUnknownNext, 1, uintptr(unsafe.Pointer(&decoder)), 0); hr {
		case wicEnumerationEnd:
			return false, probeError
		case sOK:
		default:
			return false, hresultError("windows: read image decoder registration", hr)
		}
		var info *comObject
		hr := decoder.call(comQueryInterface, uintptr(unsafe.Pointer(&wicBitmapCodecInfo)), uintptr(unsafe.Pointer(&info)))
		decoder.release()
		if failed(hr) {
			probeError = hresultError("windows: read image codec info", hr)
			continue
		}
		var matches int32
		hr = info.call(wicCodecMatchesMimeType, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&matches)))
		info.release()
		if failed(hr) {
			probeError = hresultError("windows: match image codec MIME type", hr)
		} else if matches != 0 {
			return true, nil
		}
	}
}
