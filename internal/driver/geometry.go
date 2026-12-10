package driver

import (
	"math"

	"github.com/nsgo-dev/nsgo/internal/colorspace"
)

// Points is a length in platform-independent points (iOS points, Android dp,
// CSS pixels at a zoom of 1).
type Points float32

// Auto marks a length the layout computes, such as a text engine's
// unbounded width. Styles use [Length] instead.
var Auto = Points(float32(math.NaN()))

// IsAuto reports whether p is Auto.
func (p Points) IsAuto() bool { return p != p }

// Point is a position in points.
type Point struct{ X, Y Points }

// Size is a width and a height in points.
type Size struct{ Width, Height Points }

// Bounds is a rectangle: its origin relative to the parent's and its size.
type Bounds struct {
	Origin Point
	Size   Size
}

// WindowPlacement is the side of an anchor rectangle a panel goes on (core.Window.ShowAt), kept apart from core.Placement so that the platforms do not depend on core.
type WindowPlacement uint8

const (
	// WindowPlaceDefault places the panel at no rectangle.
	WindowPlaceDefault WindowPlacement = iota
	WindowPlaceBottom
	WindowPlaceTop
	WindowPlaceLeft
	WindowPlaceRight
)

// WindowAlign aligns a panel along its anchor's side (core.Window.ShowAt), kept apart from core.Align so that the platforms do not depend on core.
type WindowAlign uint8

const (
	// WindowAlignCenter centers the panel along its anchor's side.
	WindowAlignCenter WindowAlign = iota
	// WindowAlignStart aligns the panel's start edge (left for top/bottom, top for left/right) with the anchor's.
	WindowAlignStart
	// WindowAlignEnd aligns the panel's end edge (right for top/bottom, bottom for left/right) with the anchor's.
	WindowAlignEnd
)

// panelGap is the space between a panel and the rectangle it is placed beside.
const panelGap Points = 6

// PlaceWindow returns the top-left corner of a panel of size placed beside anchor in area, a display's visible frame, and the side it took: side, below for WindowPlaceDefault, unless the panel overflows area there and fits on the opposite side. Along the side it is aligned to anchor by align (centered for WindowAlignCenter), and either way it is kept inside area, at its top-left corner when it is larger.
func PlaceWindow(anchor Bounds, size Size, area Bounds, side WindowPlacement, align WindowAlign) (Point, WindowPlacement) {
	along := func(origin, anchorLen, panelLen Points) Points {
		switch align {
		case WindowAlignStart:
			return origin
		case WindowAlignEnd:
			return origin + anchorLen - panelLen
		default:
			return origin + (anchorLen-panelLen)/2
		}
	}
	at := func(p WindowPlacement) Point {
		switch p {
		case WindowPlaceTop:
			return Point{X: along(anchor.Origin.X, anchor.Size.Width, size.Width), Y: anchor.Origin.Y - size.Height - panelGap}
		case WindowPlaceLeft:
			return Point{X: anchor.Origin.X - size.Width - panelGap, Y: along(anchor.Origin.Y, anchor.Size.Height, size.Height)}
		case WindowPlaceRight:
			return Point{X: anchor.Origin.X + anchor.Size.Width + panelGap, Y: along(anchor.Origin.Y, anchor.Size.Height, size.Height)}
		default:
			return Point{X: along(anchor.Origin.X, anchor.Size.Width, size.Width), Y: anchor.Origin.Y + anchor.Size.Height + panelGap}
		}
	}
	// fits says whether the panel at p stays in area across the side it is on; along the side it is clamped anyway.
	fits := func(p WindowPlacement, at Point) bool {
		if p == WindowPlaceLeft || p == WindowPlaceRight {
			return at.X >= area.Origin.X && at.X+size.Width <= area.Origin.X+area.Size.Width
		}
		return at.Y >= area.Origin.Y && at.Y+size.Height <= area.Origin.Y+area.Size.Height
	}
	if side == WindowPlaceDefault || side > WindowPlaceRight {
		side = WindowPlaceBottom
	}
	opposite := map[WindowPlacement]WindowPlacement{WindowPlaceBottom: WindowPlaceTop, WindowPlaceTop: WindowPlaceBottom,
		WindowPlaceLeft: WindowPlaceRight, WindowPlaceRight: WindowPlaceLeft}[side]
	chosen := at(side)
	if flipped := at(opposite); !fits(side, chosen) && fits(opposite, flipped) {
		side, chosen = opposite, flipped
	}
	chosen.X = max(min(chosen.X, area.Origin.X+area.Size.Width-size.Width), area.Origin.X)
	chosen.Y = max(min(chosen.Y, area.Origin.Y+area.Size.Height-size.Height), area.Origin.Y)
	return chosen, side
}

// DisplayInfo describes a display in the platform's screen coordinate space.
// Frame is its whole area; VisibleFrame is the area available to windows.
// Scale is device pixels per point, and Main marks the primary display.
//
// ID identifies the display for desktop.SetFullScreen and package
// screencapture: on macOS it is the decimal CGDirectDisplayID (falling back to
// screen index); on Windows, the GDI monitor device name such as "\\.\DISPLAY1"
// (falling back to the hex HMONITOR); on Linux, the GDK connector name such as
// "DP-1" (falling back to the hex monitor pointer); on mobile and the web, a
// platform display index or identifier.
type DisplayInfo struct {
	ID           string
	Frame        Bounds
	VisibleFrame Bounds
	Scale        float32
	Main         bool
	// RefreshRate is the active mode's rate in Hz, or the panel rate when
	// the platform reports only that. Zero means the rate is unavailable.
	RefreshRate float64
	// MaxRefreshRate is the panel's maximum when the platform reports it.
	MaxRefreshRate float64
	// RefreshRateEstimated marks a rate measured from browser frame callbacks.
	RefreshRateEstimated bool
	// HDR reports whether the display is currently accepting HDR output
	// (extended dynamic range / HDR mode active).
	HDR bool
	// HDRSupported reports whether the display is capable of HDR output, even
	// when HDR mode is currently off in OS settings.
	HDRSupported bool
	// HDRHeadroom is the display's current peak luminance relative to SDR
	// reference white (1.0 for SDR; > 1.0 when HDR headroom is active, such as
	// Apple EDR headroom or MaxLuminance / SDRWhiteLevel). Zero means
	// unavailable.
	HDRHeadroom float32
	// SDRWhiteLevel is the display's reference SDR white luminance in nits
	// (cd/m²), or zero when unavailable.
	SDRWhiteLevel float32
	// MaxLuminance is the display's peak HDR luminance in nits (cd/m²), or
	// zero when unavailable.
	MaxLuminance float32
}

// Contains reports whether p lies inside b.
func (b Bounds) Contains(p Point) bool {
	return p.X >= b.Origin.X && p.Y >= b.Origin.Y &&
		p.X < b.Origin.X+b.Size.Width && p.Y < b.Origin.Y+b.Size.Height
}

// Edges holds a length per side.
type Edges struct{ Top, Right, Bottom, Left Points }

// All returns edges of the same length on every side.
func All(p Points) Edges { return Edges{p, p, p, p} }

// Symmetric returns edges with vertical and horizontal lengths.
func Symmetric(vertical, horizontal Points) Edges {
	return Edges{vertical, horizontal, vertical, horizontal}
}

// Horizontal returns the left and right edges together.
func (e Edges) Horizontal() Points { return e.Left + e.Right }

// Vertical returns the top and bottom edges together.
func (e Edges) Vertical() Points { return e.Top + e.Bottom }

// Length is a style's length. Its zero value is auto: the layout decides.
type Length struct {
	value float32
	unit  unit
}

type unit uint8

const (
	unitAuto unit = iota
	unitPoints
	unitPercent
	unitMinContent
	unitMaxContent
	unitFitContent
	unitAutoMinimum
)

// The intrinsic sizes, for widths and heights: the narrowest a box gets
// without overflowing (its longest word), the widest its content asks for
// (no wrapping), and the widest it asks for up to the space it has.
var (
	MinContent = Length{unit: unitMinContent}
	MaxContent = Length{unit: unitMaxContent}
	FitContent = Length{unit: unitFitContent}
)

// AutoMinimum is CSS's automatic minimum, for a minimum size: a flex
// item keeps its content's size, where an unset minimum is 0, as in Yoga.
var AutoMinimum = Length{unit: unitAutoMinimum}

// Pt returns a length in points.
func Pt(p Points) Length { return Length{float32(p), unitPoints} }

// Pct returns a length in percent of the containing block's size.
func Pct(percent float32) Length { return Length{percent, unitPercent} }

// IsAuto reports whether l is auto.
func (l Length) IsAuto() bool { return l.unit == unitAuto }

// Points returns l's value in points, and whether l is a length in
// points.
func (l Length) Points() (Points, bool) {
	return Points(l.value), l.unit == unitPoints
}

// Percent returns l's value in percent, and whether l is a percentage.
func (l Length) Percent() (float32, bool) {
	return l.value, l.unit == unitPercent
}

// Resolve returns l in points against base, or Auto. A percentage of an
// unknown base is Auto.
func (l Length) Resolve(base Points) Points {
	switch l.unit {
	case unitPoints:
		return Points(l.value)
	case unitPercent:
		if base.IsAuto() {
			return Auto
		}
		return base * Points(l.value) / 100
	}
	return Auto
}

// Color is an sRGB color packed as 0xRRGGBBAA, the wire form of mount
// items. Its zero value is unset: no background, or text color inherited
// from the parent.
type Color uint32

// RGB returns an opaque color from 0xRRGGBB.
func RGB(hex uint32) Color { return Color(hex<<8 | 0xff) }

// RGBA returns a color from 0xRRGGBB and an alpha from 0 to 1.
func RGBA(hex uint32, alpha float32) Color {
	a := uint32(min(max(alpha, 0), 1)*255 + 0.5)
	return Color(hex<<8 | a)
}

// Faded returns c with its alpha multiplied by f, from 0 to 1.
func (c Color) Faded(f float32) Color {
	a := uint32(float32(c&0xff)*min(max(f, 0), 1) + 0.5)
	return c&^0xff | Color(a)
}

// Over returns c drawn over an opaque under.
func (c Color) Over(under Color) Color {
	a := uint32(c & 0xff)
	mix := func(shift uint) Color {
		top, bottom := uint32(c>>shift&0xff), uint32(under>>shift&0xff)
		return Color((top*a + bottom*(255-a) + 127) / 255 << shift)
	}
	return mix(24) | mix(16) | mix(8) | 0xff
}

// Dark reports whether black text on c would contrast less than white text: its relative luminance, as WCAG computes it, is below the one at which both contrast the same.
func (c Color) Dark() bool {
	r, g, b, _ := c.Components()
	return colorspace.RGB{r, g, b}.Luminance() < 0.179
}

// Components returns the red, green, blue and alpha channels from 0 to 1.
func (c Color) Components() (r, g, b, a float64) {
	return float64(c>>24&0xff) / 255, float64(c>>16&0xff) / 255,
		float64(c>>8&0xff) / 255, float64(c&0xff) / 255
}
