//go:build linux && !android

package linux

import (
	"math"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// local uses the same placement GTK draws and picks, including native animation values, the current frame and a parent's perspective.
func (v *view) local(p driver.Point) driver.Point {
	local, ok := v.placement(0, 0).Unproject(p)
	if !ok {
		return driver.Point{X: driver.Points(math.Inf(1)), Y: driver.Points(math.Inf(1))}
	}
	return local
}

// surfacePoint maps a point of the window into v's viewport.
func (v *view) surfacePoint(p driver.Point) driver.Point {
	if parent := v.parent; parent != nil {
		p = parent.contentPoint(parent.surfacePoint(p))
	}
	return v.local(p)
}

// reachesThroughAncestors reports whether local, in v's viewport, lies within
// every ancestor's child pointer area, as core hit testing requires.
func (v *view) reachesThroughAncestors(local driver.Point) bool {
	p := local
	for cur := v; cur.parent != nil; cur = cur.parent {
		x, y := cur.placement(0, 0).Apply(float64(p.X), float64(p.Y))
		if math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) {
			return false
		}
		parent := cur.parent
		if parent.deleted {
			return false
		}
		hidden, transparent := parent.PointerVisibility()
		if hidden || transparent {
			return false
		}
		p = parent.viewportPoint(driver.Point{X: driver.Points(x), Y: driver.Points(y)})
		if _, children := driver.ReachView(parent.shownFrame().Size, &parent.props, parent.overflow, parent.transformedKids, p); !children {
			return false
		}
	}
	return true
}
