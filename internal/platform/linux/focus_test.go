//go:build linux && !android

package linux

import (
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestKeepsFocusOnPressNoFocus(t *testing.T) {
	root := &view{id: 1, kind: driver.KindView, style: driver.ViewStyle{Opacity: 1}, frame: driver.Bounds{Size: driver.Size{Width: 300, Height: 200}}}
	noFocusRow := &view{
		id:     2,
		kind:   driver.KindView,
		parent: root,
		frame:  driver.Bounds{Origin: driver.Point{X: 10, Y: 10}, Size: driver.Size{Width: 120, Height: 30}},
		style:  driver.ViewStyle{Opacity: 1},
		props:  driver.ViewProps{NoFocus: true},
		events: 1 << driver.EventPressDown,
	}
	normalBtn := &view{
		id:     3,
		kind:   driver.KindView,
		parent: root,
		frame:  driver.Bounds{Origin: driver.Point{X: 10, Y: 50}, Size: driver.Size{Width: 120, Height: 30}},
		style:  driver.ViewStyle{Opacity: 1},
		events: 1 << driver.EventPress,
	}
	root.children = []*view{noFocusRow, normalBtn}
	w := &window{
		root:  root.id,
		views: []*view{nil, root, noFocusRow, normalBtn},
	}

	if !w.keepsFocusOnPress(driver.Point{X: 30, Y: 20}) {
		t.Error("press on NoFocus pressable row should keep field focus")
	}
	if w.keepsFocusOnPress(driver.Point{X: 30, Y: 60}) {
		t.Error("press on normal button should not keep field focus")
	}
	if w.keepsFocusOnPress(driver.Point{X: 250, Y: 150}) {
		t.Error("press on plain background should not keep field focus")
	}
}
