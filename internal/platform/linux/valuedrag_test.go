//go:build linux && !android

package linux

import (
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestValueDropDestinationModalCoordinates(t *testing.T) {
	visible := driver.ViewStyle{Opacity: 1}
	root := &view{
		id:    1,
		kind:  driver.KindView,
		frame: driver.Bounds{Size: driver.Size{Width: 400, Height: 300}},
		style: visible,
	}
	behind := &view{
		id:     2,
		kind:   driver.KindView,
		parent: root,
		frame:  driver.Bounds{Origin: driver.Point{X: 10, Y: 10}, Size: driver.Size{Width: 380, Height: 280}},
		style:  visible,
		props:  driver.ViewProps{AcceptsValueDrop: true},
	}
	modal := &view{
		id:     3,
		kind:   driver.KindModal,
		parent: root,
		frame:  driver.Bounds{Origin: driver.Point{X: 100, Y: 50}, Size: driver.Size{Width: 200, Height: 160}},
		style:  visible,
	}
	target := &view{
		id:     4,
		kind:   driver.KindView,
		parent: modal,
		frame:  driver.Bounds{Origin: driver.Point{X: 20, Y: 30}, Size: driver.Size{Width: 100, Height: 60}},
		style:  visible,
		props:  driver.ViewProps{AcceptsValueDrop: true},
	}
	modal.children = []*view{target}
	root.children = []*view{behind, modal}

	w := &window{root: 1, views: []*view{nil, root, behind, modal, target}}

	// Point outside the modal is blocked even though behind accepts drops.
	if dest, _, _ := w.valueDropDestination(driver.Point{X: 20, Y: 20}, "term.tab"); dest != nil {
		t.Fatalf("expected modal to block drop outside modal, got view %d", dest.id)
	}

	// Point inside the modal's target reports target-local and modal-local page coordinates.
	dest, local, page := w.valueDropDestination(driver.Point{X: 150, Y: 100}, "term.tab")
	if dest != target {
		t.Fatalf("dest = %v, want target", dest)
	}
	if local != (driver.Point{X: 30, Y: 20}) {
		t.Fatalf("local = %v, want (30, 20)", local)
	}
	if page != (driver.Point{X: 50, Y: 50}) {
		t.Fatalf("page = %v, want (50, 50) in modal coordinates", page)
	}
}

func TestDragValueCleanupOnWindowClose(t *testing.T) {
	const dragA = uintptr(0xdead0001)
	const dragB = uintptr(0xdead0002)
	defer delete(activeValueDrags, dragA)
	defer delete(activeValueDrags, dragB)

	w := &window{}
	w.dragOut.kind = dragOutValue
	w.dragOut.value = driver.DragValue{Type: "term.tab", Data: []byte("tab-1")}
	w.beginFileDrag(dragA)
	if _, ok := activeValueDrags[dragA]; !ok {
		t.Fatal("expected dragA registered in activeValueDrags")
	}
	w.clearDragOut()
	if _, ok := activeValueDrags[dragA]; ok {
		t.Fatal("clearDragOut leaked activeValueDrags entry")
	}

	// Late drag-end after window handle was removed still removes activeValueDrags.
	activeValueDrags[dragB] = driver.DragValue{Type: "term.tab", Data: []byte("tab-2")}
	fileDragEndCallback(0, dragB, 0, 0xfeedface)
	if _, ok := activeValueDrags[dragB]; ok {
		t.Fatal("fileDragEndCallback leaked activeValueDrags entry when window was already unregistered")
	}
}

func TestDragValueBlocksWindowDragAndSelection(t *testing.T) {
	visible := driver.ViewStyle{Opacity: 1}
	val := driver.DragValue{Type: "term.tab", Data: []byte("tab-1")}
	root := &view{
		id:    1,
		kind:  driver.KindView,
		frame: driver.Bounds{Size: driver.Size{Width: 400, Height: 200}},
		style: visible,
		props: driver.ViewProps{WindowDrag: driver.WindowDragOn, SelectionArea: true},
	}
	tab := &view{
		id:     2,
		kind:   driver.KindView,
		parent: root,
		frame:  driver.Bounds{Origin: driver.Point{X: 10, Y: 10}, Size: driver.Size{Width: 100, Height: 40}},
		style:  visible,
		props:  driver.ViewProps{DragValue: &val},
	}
	label := &view{
		id:     3,
		kind:   driver.KindText,
		parent: tab,
		frame:  driver.Bounds{Size: driver.Size{Width: 100, Height: 40}},
		style:  visible,
		props:  driver.ViewProps{Selectable: driver.SelectableOn},
	}
	tab.children = []*view{label}
	root.children = []*view{tab}

	w := &window{root: 1, views: []*view{nil, root, tab, label}}
	at := driver.Point{X: 30, Y: 25}

	if w.beginWindowDrag(1, 0, at) {
		t.Fatal("beginWindowDrag should not take press on DragValue view")
	}
	if area, _ := w.areaAt(at); area != nil {
		t.Fatalf("areaAt = %v, want nil over DragValue view", area)
	}
	if label.selects() {
		t.Fatal("selectable text inside DragValue view should not select")
	}

	tab.props.Disabled = true
	if area, _ := w.areaAt(at); area != root {
		t.Fatalf("areaAt with disabled DragValue = %v, want root", area)
	}
	if !label.selects() {
		t.Fatal("disabled DragValue ancestor should not block text selection")
	}
}
