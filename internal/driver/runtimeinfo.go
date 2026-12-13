package driver

// RuntimeInfo describes the native libraries a backend draws text and decodes images with (core.NativeRuntime).
type RuntimeInfo struct {
	Fonts  FontRuntime
	Images []ImageDecoder
}

// FontRuntime describes the fonts text takes and the libraries that find and shape them. Fields the platform does not report are empty.
type FontRuntime struct {
	// UI is the desktop's UI font family, which text with no family or a system family takes.
	UI string
	// SansSerif, Serif and Monospace are the families the generic families resolve to.
	SansSerif, Serif, Monospace string
	// Fontconfig and HarfBuzz are the loaded libraries' versions.
	Fontconfig, HarfBuzz string
}

// ImageDecoder is one decoder the backend reads images with, in the order it tries them.
type ImageDecoder struct {
	// Name names the decoder, such as "glycin" or "imagedecode".
	Name string
	// MIMETypes are the formats it reads, empty when it is off.
	MIMETypes []string
	// Off says why the decoder is not used, empty when it is.
	Off string
}

// RuntimeReporter is set by a backend that reports its native libraries.
var RuntimeReporter func() RuntimeInfo
