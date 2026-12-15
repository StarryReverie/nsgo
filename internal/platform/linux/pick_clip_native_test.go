//go:build linux && !android

package linux

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

// TestClippedScrollChildDoesNotStealGtkPick checks that a child scrolled
// above its Scroll viewport, and so clipped out of sight, does not win GTK
// picking over a sibling that is visible at that point.
func TestClippedScrollChildDoesNotStealGtkPick(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}
	title := "nsgo-native-" + t.Name()
	app := func(cx *core.Scope) core.Node {
		cx.SetTitle(title)
		return core.View{Style: core.Style{Width: driver.Pt(200), Height: driver.Pt(180), Background: driver.RGB(0xffffff)},
			Children: []core.Node{
				core.Input{TestID: "field", Style: core.Style{Position: core.Absolute, Left: driver.Pt(20), Top: driver.Pt(20),
					Width: driver.Pt(160), Height: driver.Pt(30)}},
				core.Scroll{TestID: "scroll", ContentOffset: core.Point{Y: 60}, HideIndicator: true,
					Style: core.Style{Position: core.Absolute, Left: driver.Pt(20), Top: driver.Pt(60),
						Width: driver.Pt(160), Height: driver.Pt(100)},
					Children: []core.Node{
						core.View{TestID: "clipped", OnPress: func(core.PressEvent) {},
							Style: core.Style{Height: driver.Pt(160), Background: driver.RGB(0xff0000)}},
					}},
			}}
	}
	w := startTestWindow(t, app, Options{Title: title, Width: 200, Height: 180})
	waitForTitle(t, w, title)

	var field, clipped, scroll *view
	deadline := time.Now().Add(10 * time.Second)
	for {
		w.onLoop(t, func() {
			for _, v := range w.views {
				if v == nil {
					continue
				}
				switch v.props.TestID {
				case "field":
					field = v
				case "clipped":
					clipped = v
				case "scroll":
					scroll = v
				}
			}
		})
		if field != nil && field.entry != 0 && field.allocated && clipped != nil && clipped.allocated &&
			scroll != nil && scroll.allocated && scroll.offset.Y == 60 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("views did not settle: field=%v clipped=%v scroll=%v", field != nil, clipped != nil, scroll != nil)
		}
		time.Sleep(10 * time.Millisecond)
	}

	pickedView := func(x, y float64) *view {
		var picked uintptr
		w.onLoop(t, func() { picked = gtkWidgetPick(w.surface, x, y, gtkPickDefault) })
		for pw := picked; pw != 0; pw = gtkWidgetGetParent(pw) {
			if v := w.entries[pw]; v != nil {
				return v
			}
			if r, ok := lookupWidget(pw); ok && r.v != nil {
				return r.v
			}
		}
		return nil
	}

	// The scroll child is allocated above its viewport and overlaps the input.
	if got := pickedView(100, 35); got != field {
		t.Fatalf("click over the input picked view %v, want field", got)
	}
	// Inside the scroll viewport, the same child still takes the pointer.
	if got := pickedView(100, 100); got != clipped {
		t.Fatalf("click inside the scroll picked view %v, want clipped child", got)
	}
}
