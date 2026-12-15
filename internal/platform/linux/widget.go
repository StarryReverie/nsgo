//go:build linux && !android

package linux

import (
	"fmt"
	"math"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// NsgoView is the GTK widget of one node, as NSH's NshView is: a
// GtkWidget subclass registered from Go. The core lays everything out,
// so a view never measures itself: its parent places it at the frame
// the core gave it (size_allocate, with the frame's origin, the scroll
// offset and the view's transform in one GskTransform), and it draws
// itself in snapshot: shadow and background, its content, its children
// (clipped to the rounded bounds when it clips), then its border. Native
// widgets a view hosts (a GtkEntry, a page, a video) are children of its
// widget placed after the app's children, so they stack, clip, fade and
// transform with the rest.
//
// One more NsgoView without a node is the surface: it fills the window
// below the menu bar, paints the root's background, holds the root view
// and takes the pointer.

// The class struct offsets the backend writes vfuncs at, from GTK 4's
// gtkwidget.h on 64-bit targets: GObjectClass is 136 bytes, then
// GtkWidgetClass adds 25 vfuncs, a private pointer and 8 padding slots.
// registerViewType checks the sizes against GLib's own before writing.
const (
	objectClassSize   = 136
	widgetClassSize   = objectClassSize + 34*8
	offDispose        = 40 // GObjectClass.dispose
	offSizeAllocate   = objectClassSize + 8*8
	offFocus          = objectClassSize + 15*8
	offSnapshot       = objectClassSize + 23*8
	offContains       = objectClassSize + 24*8
	gtkPickDefault    = 0
	gtkOrientationH   = 0
	gtkOrientationV   = 1
	textOverhang      = 2 // points glyphs may paint outside their view
	indicatorAlpha    = 0.35
	indicatorThick    = 4.0
	indicatorInset    = 2.0
	indicatorMinimum  = 24.0
	shadowBlurPerUnit = 2 // GSK blurs by twice a shadow radius, as NSH does
)

// gTypeQuery is GLib's GTypeQuery.
type gTypeQuery struct {
	typ          uintptr
	name         uintptr
	classSize    uint32
	instanceSize uint32
}

// GDK and graphene values, laid out as C has them.
type (
	gdkRGBA        struct{ r, g, b, a float32 }
	grapheneRect   struct{ x, y, w, h float32 }
	graphenePoint  struct{ x, y float32 }
	grapheneSize   struct{ w, h float32 }
	gskRoundedRect struct {
		bounds grapheneRect
		corner [4]grapheneSize
	}
	gskShadow struct {
		color          gdkRGBA
		dx, dy, radius float32
	}
)

var (
	viewType      uintptr
	viewTypeOnce  sync.Once
	viewTypeErr   error
	parentDispose uintptr // GtkWidget's dispose, chained up to
)

// widgetRef is what a widget's vfuncs find: its window and its view, nil
// for the surface.
type widgetRef struct {
	w *window
	v *view
	// popup is the overlay's popup a popup's painter draws (overlaypopup.go).
	popup *overlayPopup
}

// widgets maps NsgoView instances to their views. GTK calls the vfuncs on
// the main thread; the lock only keeps tests' windows apart.
var widgets = struct {
	sync.Mutex
	m map[uintptr]widgetRef
}{m: map[uintptr]widgetRef{}}

func lookupWidget(widget uintptr) (widgetRef, bool) {
	widgets.Lock()
	r, ok := widgets.m[widget]
	widgets.Unlock()
	return r, ok
}

func setWidget(widget uintptr, r widgetRef) {
	widgets.Lock()
	widgets.m[widget] = r
	widgets.Unlock()
}

func forgetWidget(widget uintptr) {
	widgets.Lock()
	delete(widgets.m, widget)
	widgets.Unlock()
}

// registerViewType registers NsgoView once per process.
func registerViewType() error {
	viewTypeOnce.Do(func() {
		var widget, unowned gTypeQuery
		gTypeQueryFn(gtkWidgetGetType(), &widget)
		gTypeQueryFn(gInitiallyUnownedGetType(), &unowned)
		if unowned.classSize != objectClassSize || widget.classSize != widgetClassSize {
			viewTypeErr = fmt.Errorf("unexpected GtkWidgetClass layout: %d bytes over %d", widget.classSize, unowned.classSize)
			return
		}
		viewType = gTypeRegisterStaticSimple(gtkWidgetGetType(), cstr("NsgoView"), widget.classSize,
			cbViewClassInit, widget.instanceSize, 0, 0)
		if viewType == 0 {
			viewTypeErr = fmt.Errorf("GLib did not register NsgoView")
			return
		}
		// Range roles expose their value to AT-SPI only on widgets that
		// are GtkAccessibleRange; set_current_value routes Orca / AT-SPI
		// Value.setCurrentValue calls to increment/decrement actions.
		info := gInterfaceInfo{init: cbRangeIfaceInit}
		gTypeAddInterfaceStatic(viewType, gtkAccessibleRangeGetType(), &info)
	})
	return viewTypeErr
}

// setSlot writes the function pointer fn at offset in a class struct.
func setSlot(class uintptr, offset uintptr, fn uintptr) {
	*(*uintptr)(cPointer(class + offset)) = fn
}

func viewClassInitCallback(class, data uintptr) {
	parent := gTypeClassPeekParent(class)
	parentDispose = *(*uintptr)(cPointer(parent + offDispose))
	setSlot(class, offDispose, cbViewDispose)
	setSlot(class, offSizeAllocate, cbViewSizeAllocate)
	setSlot(class, offFocus, cbViewFocus)
	setSlot(class, offSnapshot, cbViewSnapshot)
	setSlot(class, offContains, cbViewContains)
}

// viewDisposeCallback unparents the children, as GTK asks of widgets
// that parent their own, and chains up.
func viewDisposeCallback(object uintptr) {
	for c := gtkWidgetGetFirstChild(object); c != 0; c = gtkWidgetGetFirstChild(object) {
		gtkWidgetUnparent(c)
	}
	forgetWidget(object)
	if parentDispose != 0 {
		purego.SyscallN(parentDispose, object)
	}
}

func viewSizeAllocateCallback(widget uintptr, width, height, baseline int32) {
	r, ok := lookupWidget(widget)
	if !ok || r.w.closing.Load() {
		return
	}
	if r.v == nil {
		r.w.allocateSurface(width, height)
	} else {
		r.w.allocateView(r.v)
	}
	if len(r.w.hiddenCanvases) > 0 {
		r.w.revealDue = true
	}
}

// viewFocusCallback declines GTK's directional focus traversal (such as
// GtkWindow's initial focus on mapping and arrow-key keynav) so NSGo owns
// focus placement and Tab order while every active Tab stop stays focusable
// for GTK and AT-SPI.
func viewFocusCallback(widget uintptr, direction int32) int32 {
	return 0
}

func viewSnapshotCallback(widget, snapshot uintptr) {
	r, ok := lookupWidget(widget)
	if !ok || r.w.closing.Load() {
		return
	}
	if r.v == nil {
		r.w.snapshotSurface(snapshot)
		return
	}
	r.w.snapshotView(r.v, snapshot)
}

// viewContainsCallback picks a view inside its frame, unless it is
// hidden or clipped out by an ancestor.
func viewContainsCallback(widget uintptr, x, y float64) int32 {
	r, ok := lookupWidget(widget)
	if !ok {
		return 0
	}
	if r.v == nil {
		return boolInt(x >= 0 && y >= 0 && x < float64(gtkWidgetGetWidth(widget)) && y < float64(gtkWidgetGetHeight(widget)))
	}
	v := r.v
	if v.style.Hidden || v.deleted || v.props.PointerEvents == driver.PointerEventsNone || v.props.PointerEvents == driver.PointerEventsBoxNone {
		return 0
	}
	f := v.shownFrame()
	if x < 0 || y < 0 || x >= float64(f.Size.Width) || y >= float64(f.Size.Height) {
		return 0
	}
	return boolInt(v.reachesThroughAncestors(driver.Point{X: driver.Points(x), Y: driver.Points(y)}))
}

// newViewWidget makes an NsgoView for v (nil: the surface) and keeps a
// reference to it, which dropWidget releases.
func (w *window) newViewWidget(v *view) uintptr {
	role := int32(-1)
	if v != nil {
		if r, ok := w.roles[v.id]; ok {
			role = r
		}
	}
	widget := newAccessibleWidget(viewType, role)
	gObjectRefSink(widget)
	setWidget(widget, widgetRef{w: w, v: v})
	if v != nil {
		gSignalConnectData(widget, cstrNotifyHasFocus, cbControlFocus, w.handle, 0, 0)
	}
	return widget
}

// dropWidget takes v's widget out of the tree and releases it.
func (w *window) dropWidget(v *view) {
	if v.widget == 0 {
		return
	}
	w.unparentWidget(v.widget)
	forgetWidget(v.widget)
	gObjectUnref(v.widget)
	v.widget = 0
	v.allocated = false
}

// unparentWidget takes widget from its parent, which places its
// children again.
func (w *window) unparentWidget(widget uintptr) {
	if parent := gtkWidgetGetParent(widget); parent != 0 {
		gtkWidgetUnparent(widget)
		w.queueAllocate(parent)
		gtkWidgetQueueDraw(parent)
	}
}

// insertWidget puts v's widget into p's before the widget of before, or
// after p's other children but before the native widgets p hosts.
func (w *window) insertWidget(p, v, before *view) {
	if v.widget == 0 || p.widget == 0 {
		return
	}
	if gtkWidgetGetParent(v.widget) != 0 {
		gtkWidgetUnparent(v.widget)
	}
	next := uintptr(0)
	if before != nil && before.widget != 0 && gtkWidgetGetParent(before.widget) == p.widget {
		next = before.widget
	} else if p.kind != driver.KindInput {
		next = firstNative(p)
	}
	gtkWidgetInsertBefore(v.widget, p.widget, next)
	w.queueAllocate(p.widget)
	gtkWidgetQueueDraw(p.widget)
}

// firstChildView returns the first child of parent that is an NsgoView, or 0.
func firstChildView(parent uintptr) uintptr {
	for c := gtkWidgetGetFirstChild(parent); c != 0; c = gtkWidgetGetNextSibling(c) {
		if _, ok := lookupWidget(c); ok {
			return c
		}
	}
	return 0
}

// firstNative returns the first child of p that is no NsgoView: the first native widget it hosts above its children, or 0. A GPU view's GtkGLArea sits beneath p's children so HUD overlays paint over it.
func firstNative(p *view) uintptr {
	for c := gtkWidgetGetFirstChild(p.widget); c != 0; c = gtkWidgetGetNextSibling(c) {
		if p.gpu != nil && c == p.gpu.area {
			continue
		}
		if _, ok := lookupWidget(c); !ok {
			return c
		}
	}
	return 0
}

// queueAllocate schedules widget for layout. Outside a synchronous resize
// drain it calls gtk_widget_queue_allocate. Inside allocateSurface's resize
// drain it avoids calling gtk_widget_queue_allocate during GTK's size_allocate
// pass (which leaves alloc_needed_on_child set on ancestors and re-queues
// layout on the frame clock), instead marking the Go view tree for immediate
// synchronous allocation in the current pass and queuing a redraw.
func (w *window) queueAllocate(widget uintptr) {
	if widget == 0 {
		return
	}
	if w.deferAllocate == 0 {
		gtkWidgetQueueAllocate(widget)
		return
	}
	if r, ok := lookupWidget(widget); ok && r.w == w {
		gtkWidgetQueueDraw(widget)
		if r.v != nil {
			w.markAllocNeeded(r.v)
		}
		return
	}
	gtkWidgetQueueAllocate(widget)
}

func (w *window) markAllocNeeded(v *view) {
	v.allocNeeded = true
	for cur := v; cur != nil; {
		p := cur.parent
		if p == nil && cur.widget != 0 && gtkWidgetGetParent != nil {
			if pw := gtkWidgetGetParent(cur.widget); pw != 0 {
				if r, ok := lookupWidget(pw); ok && r.w == w {
					p = r.v
				}
			}
		}
		if p == nil || p.childAllocNeeded {
			break
		}
		p.childAllocNeeded = true
		cur = p
	}
}

// moved tells GTK that v's frame, transform or visibility AND its own drawing changed: its parent places it again and v re-snapshots. A tray icon's tree draws its icon again instead (queueTrayDraw), as do reposition and changed.
func (w *window) moved(v *view) {
	if v.widget == 0 {
		return
	}
	w.queueTrayDraw()
	if parent := gtkWidgetGetParent(v.widget); parent != 0 {
		w.queueAllocate(parent)
	}
	gtkWidgetQueueDraw(v.widget)
}

// reposition tells GTK that only v's placement or transform in its parent changed: its parent re-allocates it with the new transform while GTK keeps v's cached GskRenderNode intact. Views whose own snapshot depends on their transform (BackfaceHidden or shader effects) still queue a draw.
func (w *window) reposition(v *view) {
	if v.widget == 0 {
		return
	}
	w.queueTrayDraw()
	if parent := gtkWidgetGetParent(v.widget); parent != 0 {
		w.queueAllocate(parent)
	}
	if v.style.BackfaceHidden || v.fx != nil {
		gtkWidgetQueueDraw(v.widget)
	}
}

// changed tells GTK that something v draws changed.
func (w *window) changed(v *view) {
	if v.widget != 0 {
		w.queueTrayDraw()
		gtkWidgetQueueDraw(v.widget)
	}
}

// invalidate applies a classified invalidation to v.
func (w *window) invalidate(v *view, inv viewInvalidation) {
	switch inv {
	case invalidateDraw:
		w.changed(v)
	case invalidateReposition:
		w.reposition(v)
	case invalidateBoth:
		w.moved(v)
	}
}

// showWidget hides v's widget, and with it what it hosts, while v is
// hidden.
func (w *window) showWidget(v *view) {
	if v.widget != 0 {
		gtkWidgetSetChildVisible(v.widget, boolInt(!v.style.Hidden))
	}
}

// allocateSurface reports the size GTK gave the surface and places the
// root view in it.
func (w *window) allocateSurface(width, height int32) {
	// What the resize drains must not destroy the surface GTK is allocating (requestDestroy).
	w.allocating++
	defer func() { w.allocating-- }()
	if w.limits.watched {
		w.applyMaximumHints()
	}
	w.finishFrameResize()
	size := driver.Size{Width: driver.Points(width), Height: driver.Points(height)}
	if !w.started {
		// The surface exists now, so its scale and direction are known.
		w.started = true
		w.updateEnvironment()
		if w.embedded && w.engine == nil {
			w.lastWidth, w.lastHeight = size.Width, size.Height
			w.startEngine(w.app, w.opts, size)
		}
		// On non-composited X11 (window.solid-csd) or themes with window border/padding,
		// GTK's client-side frame comes out of default_size and shrinks the content
		// below opts.Width x opts.Height. Expand default_size once by that chrome so
		// the content matches the requested size while keeping the resize frame.
		if w.win != 0 && !w.embedded && w.chrome.titleBar == driver.TitleBarHidden && !w.transparent && !w.opts.Maximized && w.opts.Width > 0 && w.opts.Height > 0 {
			bindWindowLimits()
			if surface := gtkNativeGetSurface(w.win); surface != 0 {
				shortW := int32(w.opts.Width) - width
				shortH := int32(w.opts.Height) - height
				if (shortW > 0 || shortH > 0) && shortW >= 0 && shortH >= 0 && shortW <= 32 && shortH <= 32 &&
					gdkSurfaceGetWidth(surface) >= int32(w.opts.Width) && gdkSurfaceGetHeight(surface) >= int32(w.opts.Height) {
					wantW := int32(w.opts.Width) + shortW
					wantH := int32(w.opts.Height) + shortH
					w.post(func() {
						if !w.closing.Load() && w.win != 0 && w.chrome.titleBar == driver.TitleBarHidden && !w.transparent && gtkWindowIsMaximized(w.win) == 0 {
							gtkWindowSetDefaultSize(w.win, wantW, wantH)
						}
					})
				}
			}
		}
	}
	// GTK may have set the surface's input region as it allocated the window.
	w.input.stale = true
	var surfAt graphenePoint
	if w.surface != 0 && gtkWidgetGetNative != nil && gtkWidgetComputePoint != nil {
		if native := gtkWidgetGetNative(w.surface); native != 0 {
			gtkWidgetComputePoint(w.surface, native, &graphenePoint{}, &surfAt)
		}
	}
	surfaceMoved := w.popupSurfaceSet && (size != w.popupSurfaceSize || surfAt != w.popupSurfaceAt)
	w.popupSurfaceSize, w.popupSurfaceAt, w.popupSurfaceSet = size, surfAt, true
	if size.Width != w.lastWidth || size.Height != w.lastHeight {
		w.lastWidth, w.lastHeight = size.Width, size.Height
		if w.engine != nil {
			w.resizeDuringAllocate(size)
		}
	}
	if root := w.view(w.root); root != nil && root.widget != 0 && gtkWidgetGetParent(root.widget) == w.surface {
		w.place(root, 0, 0)
	}
	if surfaceMoved {
		w.presentPopups()
	}
}

func (w *window) resizeDuringAllocate(size driver.Size) {
	w.deferAllocate++
	defer func() { w.deferAllocate-- }()
	w.resize(size)
}

// resizeWait bounds how long GTK's allocation waits for the engine, as the macOS and Windows resize paths do. It is a variable so tests on loaded runners can lengthen it on the main thread.
var resizeWait = 16 * time.Millisecond

// resize reports the new size and applies its layout before GTK snapshots the surface, when the engine commits within resizeWait. Mount queues batches without waiting for the GTK thread; the completion channel means the batch is ready to drain here. After a timeout, further allocations report their sizes without waiting again until that commit arrives.
func (w *window) resize(size driver.Size) {
	if w.resized != nil {
		select {
		case <-w.resized:
			w.resized = nil
		default:
		}
	}
	if w.isTextClosed() {
		return
	}
	done := w.engine.ResizeAndWait(size, driver.Geometry{})
	if w.resized != nil || w.applying {
		return
	}
	switch pangoDispatcher.waitForEngine(engineWaitResize, &w.textGate, done, resizeWait) {
	case waitCompleted:
		w.applyBatches()
	case waitTimedOut:
		w.resized = done
	}
}

// allocateView places v's children at their frames less v's scroll
// offset, and the native widgets it hosts.
func (w *window) allocateView(v *view) {
	v.placed = true
	v.allocNeeded = false
	v.childAllocNeeded = false
	ox, oy := float32(math.Round(float64(v.offset.X))), float32(math.Round(float64(v.offset.Y)))
	if v.plainChildren() {
		for _, child := range v.children {
			if child.widget != 0 {
				w.place(child, ox, oy)
			}
		}
		return
	}
	for c := gtkWidgetGetFirstChild(v.widget); c != 0; c = gtkWidgetGetNextSibling(c) {
		if r, ok := lookupWidget(c); ok {
			if r.v != nil {
				w.place(r.v, ox, oy)
			}
			continue
		}
		if part := v.part(c); part != nil {
			allocateNative(c, part.bounds)
			continue
		}
		switch {
		case c == v.fxArea && c != 0:
			if sh := shaders.Load(); sh != nil {
				allocateNative(c, sh.effectArea(w, v))
			}
		case c == v.entry && v.textView != 0:
			b := editorBounds(&v.input)
			allocateNative(c, b)
			w.settleInputScroll(v, b)
		case c == v.entry, c == v.hint:
			allocateNative(c, v.input.Content)
		case v.hosted() != nil && c == v.hosted().child:
			b := driver.Bounds{Size: v.shownFrame().Size}
			if v.web != nil {
				// WebKit sizes a page's surface from its widget: mapped at
				// 0 × 0 it may never present a frame, so a page maps once
				// its view has a size.
				gtkWidgetSetChildVisible(c, boolInt(b.Size.Width >= 1 && b.Size.Height >= 1))
			}
			allocateNative(c, b)
		}
	}
}

// place allocates v's widget at the frame it shows, less its parent's
// scroll offset ox, oy (and scaled by its parent's scroll zoom when set), with its transform around its center and the scale of a layout animation after it.
func (w *window) place(v *view, ox, oy float32) {
	if v.style.Hidden {
		return
	}
	f := v.shownFrame()
	var t uintptr
	if !v.hasTransform() {
		tx, ty := float32(f.Origin.X)-ox, float32(f.Origin.Y)-oy
		if tx != 0 || ty != 0 {
			pt := graphenePoint{tx, ty}
			t = gskTransformTranslate(0, &pt)
		}
	} else {
		var m driver.Matrix3D
		if p := v.parent; p != nil && p.kind == driver.KindScroll && p.zoomScale() != 1 {
			z := p.zoomScale()
			m = driver.Translate3D(-float64(ox), -float64(oy), 0).
				Mul(driver.Matrix3D{z, 0, 0, 0, 0, z, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}).
				Mul(v.placement(0, 0))
		} else {
			m = v.placement(ox, oy)
		}
		t = gskMatrixTransform(0, m)
	}
	width := int32(math.Ceil(max(float64(f.Size.Width), 0)))
	height := int32(math.Ceil(max(float64(f.Size.Height), 0)))
	v.placed = false
	// Inserting, removing or refocusing a child queues a GTK resize up its
	// ancestors, and GTK expects a measure to settle it before allocating
	// the widget. The core already sized v, so the measure only does that.
	gtkWidgetGetPreferredSize(v.widget, nil, nil)
	gtkWidgetAllocate(v.widget, width, height, -1, t)
	v.allocated = width > 0 || height > 0
	v.allocOrigin = f.Origin
	if !v.placed {
		if v.allocNeeded {
			w.allocateView(v)
		} else if v.childAllocNeeded {
			w.allocateDirtyChildren(v)
		}
	}
}

// allocateDirtyChildren descends through a view whose own allocation did not
// change, synchronously placing descendants marked during a resize drain in
// allocateSurface.
func (w *window) allocateDirtyChildren(v *view) {
	v.childAllocNeeded = false
	ox, oy := float32(math.Round(float64(v.offset.X))), float32(math.Round(float64(v.offset.Y)))
	for c := gtkWidgetGetFirstChild(v.widget); c != 0; c = gtkWidgetGetNextSibling(c) {
		if r, ok := lookupWidget(c); ok && r.v != nil && (r.v.allocNeeded || r.v.childAllocNeeded) {
			w.place(r.v, ox, oy)
		}
	}
}

// allocateNative gives a hosted widget b, or its minimum size where that
// is larger: the view clips what overflows.
func allocateNative(widget uintptr, b driver.Bounds) {
	var minW, natW, minH, natH int32
	gtkWidgetMeasure(widget, gtkOrientationH, -1, &minW, &natW, nil, nil)
	gtkWidgetMeasure(widget, gtkOrientationV, -1, &minH, &natH, nil, nil)
	width := max(int32(math.Ceil(float64(b.Size.Width))), minW, 0)
	height := max(int32(math.Ceil(float64(b.Size.Height))), minH, 0)
	t := gskTransformTranslate(0, &graphenePoint{float32(b.Origin.X), float32(b.Origin.Y)})
	gtkWidgetAllocate(widget, width, height, -1, t)
}

// snapshotSurface paints an opaque surface's background, then the root view.
func (w *window) snapshotSurface(snap uintptr) {
	// The frame's layout is done: the canvases it showed draw in it.
	// Looking after each view's allocation, every hidden canvas's way up
	// its ancestors, took a twentieth of a fast scroll's frame.
	if w.revealDue {
		w.revealDue = false
		w.revealCanvases()
	}
	w.updateInputRegion()
	root := w.view(w.root)
	rect := grapheneRect{0, 0, float32(gtkWidgetGetWidth(w.surface)), float32(gtkWidgetGetHeight(w.surface))}
	if (!w.transparent && w.material == driver.WindowMaterialNone) || !displayComposites() {
		bg := driver.RGB(0xffffff)
		if root != nil {
			bg = background(root)
		}
		c := rgba(bg)
		gtkSnapshotAppendColor(snap, &c, &rect)
	}
	if root != nil && root.widget != 0 && gtkWidgetGetParent(root.widget) == w.surface {
		gtkWidgetSnapshotChild(w.surface, root.widget, snap)
	}
	w.snapshotCaption(snap, rect.w)
	w.snapshotPerf(snap, rect.w)
}

// rgba is c as GDK's color.
func rgba(c driver.Color) gdkRGBA {
	r, g, b, a := c.Components()
	return gdkRGBA{float32(r), float32(g), float32(b), float32(a)}
}

// roundedRect is a rectangle with radius r on every corner, clamped to
// half its sides.
func roundedRect(x, y, width, height, r float32) gskRoundedRect {
	r = max(min(r, width/2, height/2), 0)
	c := grapheneSize{r, r}
	return gskRoundedRect{bounds: grapheneRect{x, y, width, height}, corner: [4]grapheneSize{c, c, c, c}}
}

// The bindings of NsgoView and its drawing.
var (
	gTypeQueryFn                    func(uintptr, *gTypeQuery)
	gTypeRegisterStaticSimple       func(uintptr, *byte, uint32, uintptr, uint32, uintptr, uint32) uintptr
	gTypeClassPeekParent            func(uintptr) uintptr
	gInitiallyUnownedGetType        func() uintptr
	gtkWidgetGetType                func() uintptr
	gtkWidgetSetParent              func(uintptr, uintptr)
	gtkWidgetUnparent               func(uintptr)
	gtkWidgetInsertBefore           func(uintptr, uintptr, uintptr)
	gtkWidgetGetFirstChild          func(uintptr) uintptr
	gtkWidgetGetNextSibling         func(uintptr) uintptr
	gtkWidgetAllocate               func(uintptr, int32, int32, int32, uintptr)
	gtkWidgetMeasure                func(uintptr, int32, int32, *int32, *int32, *int32, *int32)
	gtkWidgetGetPreferredSize       func(uintptr, unsafe.Pointer, unsafe.Pointer)
	gtkWidgetSnapshotChild          func(uintptr, uintptr, uintptr)
	gtkWidgetSetChildVisible        func(uintptr, int32)
	gtkWidgetGetChildVisible        func(uintptr) int32
	gtkWidgetPick                   func(uintptr, float64, float64, int32) uintptr
	gtkWidgetComputePoint           func(uintptr, uintptr, *graphenePoint, *graphenePoint) int32
	gtkWidgetComputeBounds          func(uintptr, uintptr, *grapheneRect) int32
	gtkWidgetPaintableNew           func(uintptr) uintptr
	gtkNativeGetSurfaceTransform    func(uintptr, *float64, *float64)
	gdkPaintableSnapshot            func(uintptr, uintptr, float64, float64)
	gtkSnapshotNew                  func() uintptr
	gtkSnapshotFreeToNode           func(uintptr) uintptr
	gtkSnapshotAppendColor          func(uintptr, *gdkRGBA, *grapheneRect)
	gtkSnapshotAppendCairo          func(uintptr, *grapheneRect) uintptr
	gtkSnapshotAppendBorder         func(uintptr, *gskRoundedRect, *[4]float32, *[4]gdkRGBA)
	gtkSnapshotAppendOutset         func(uintptr, *gskRoundedRect, *gdkRGBA, float32, float32, float32, float32)
	gtkSnapshotPushRoundedClip      func(uintptr, *gskRoundedRect)
	gtkSnapshotPushOpacity          func(uintptr, float64)
	gtkSnapshotPushClip             func(uintptr, *grapheneRect)
	gtkSnapshotPushBlur             func(uintptr, float64)
	gtkSnapshotPushShadow           func(uintptr, *gskShadow, uintptr)
	gtkSnapshotPop                  func(uintptr)
	gtkSnapshotPushBlend            func(uintptr, int32)
	gtkSnapshotAppendNode           func(uintptr, uintptr)
	gtkSnapshotAppendLayout         func(uintptr, uintptr, *gdkRGBA)
	gtkSnapshotSave                 func(uintptr)
	gtkSnapshotTranslate            func(uintptr, *graphenePoint)
	gtkSnapshotRestore              func(uintptr)
	gskTextNodeNew                  func(uintptr, uintptr, *gdkRGBA, *graphenePoint) uintptr
	gskRenderNodeDraw               func(uintptr, uintptr)
	gskRenderNodeUnref              func(uintptr)
	gskRenderNodeRef                func(uintptr) uintptr
	gskTransformTranslate           func(uintptr, *graphenePoint) uintptr
	gtkEventControllerLegacyNew     func() uintptr
	gdkEventGetEventType            func(uintptr) int32
	gdkEventGetPosition             func(uintptr, *float64, *float64) int32
	gdkEventGetModifierState        func(uintptr) uint32
	gdkEventGetDevice               func(uintptr) uintptr
	gdkEventGetTime                 func(uintptr) uint32
	gdkButtonEventGetButton         func(uintptr) uint32
	gdkScrollEventGetDirection      func(uintptr) int32
	gdkScrollEventGetDeltas         func(uintptr, *float64, *float64)
	gdkScrollEventIsStop            func(uintptr) int32
	gdkScrollEventGetUnit           func(uintptr) int32 // from GTK 4.8
	gdkTouchpadEventGetGesturePhase func(uintptr) int32
)

// bindWidget registers the bindings of NsgoView; bind calls it.
func bindWidget() {
	gobject := func(fn any, name string) { purego.RegisterLibFunc(fn, gobjectLib, name) }
	gobject(&gTypeQueryFn, "g_type_query")
	gobject(&gTypeRegisterStaticSimple, "g_type_register_static_simple")
	gobject(&gTypeClassPeekParent, "g_type_class_peek_parent")
	gobject(&gInitiallyUnownedGetType, "g_initially_unowned_get_type")
	gtk := func(fn any, name string) { purego.RegisterLibFunc(fn, gtkLib, name) }
	gtk(&gtkWidgetGetType, "gtk_widget_get_type")
	bindSyscall(&gtkWidgetSetParent, gtkLib, "gtk_widget_set_parent")
	bindSyscall(&gtkWidgetUnparent, gtkLib, "gtk_widget_unparent")
	bindSyscall(&gtkWidgetInsertBefore, gtkLib, "gtk_widget_insert_before")
	bindSyscall(&gtkWidgetGetFirstChild, gtkLib, "gtk_widget_get_first_child")
	bindSyscall(&gtkWidgetGetNextSibling, gtkLib, "gtk_widget_get_next_sibling")
	bindSyscall(&gtkWidgetAllocate, gtkLib, "gtk_widget_allocate")
	gtk(&gtkWidgetMeasure, "gtk_widget_measure")
	bindSyscall(&gtkWidgetGetPreferredSize, gtkLib, "gtk_widget_get_preferred_size")
	bindSyscall(&gtkWidgetSnapshotChild, gtkLib, "gtk_widget_snapshot_child")
	bindSyscall(&gtkWidgetSetChildVisible, gtkLib, "gtk_widget_set_child_visible")
	bindSyscall(&gtkWidgetGetChildVisible, gtkLib, "gtk_widget_get_child_visible")
	gtk(&gtkWidgetPick, "gtk_widget_pick")
	gtk(&gtkWidgetComputePoint, "gtk_widget_compute_point")
	gtk(&gtkWidgetComputeBounds, "gtk_widget_compute_bounds")
	gtk(&gtkWidgetPaintableNew, "gtk_widget_paintable_new")
	gtk(&gtkNativeGetSurfaceTransform, "gtk_native_get_surface_transform")
	gtk(&gdkPaintableSnapshot, "gdk_paintable_snapshot")
	bindSyscall(&gtkSnapshotNew, gtkLib, "gtk_snapshot_new")
	bindSyscall(&gtkSnapshotFreeToNode, gtkLib, "gtk_snapshot_free_to_node")
	bindSyscall(&gtkSnapshotAppendColor, gtkLib, "gtk_snapshot_append_color")
	bindSyscall(&gtkSnapshotAppendCairo, gtkLib, "gtk_snapshot_append_cairo")
	bindSyscall(&gtkSnapshotAppendBorder, gtkLib, "gtk_snapshot_append_border")
	gtk(&gtkSnapshotAppendOutset, "gtk_snapshot_append_outset_shadow")
	bindSyscall(&gtkSnapshotPushRoundedClip, gtkLib, "gtk_snapshot_push_rounded_clip")
	gtk(&gtkSnapshotPushOpacity, "gtk_snapshot_push_opacity")
	bindSyscall(&gtkSnapshotPushClip, gtkLib, "gtk_snapshot_push_clip")
	gtk(&gtkSnapshotPushBlur, "gtk_snapshot_push_blur")
	gtk(&gtkSnapshotPushShadow, "gtk_snapshot_push_shadow")
	bindSyscall(&gtkSnapshotPop, gtkLib, "gtk_snapshot_pop")
	bindSyscall(&gtkSnapshotPushBlend, gtkLib, "gtk_snapshot_push_blend")
	bindSyscall(&gtkSnapshotAppendNode, gtkLib, "gtk_snapshot_append_node")
	bindSyscall(&gtkSnapshotAppendLayout, gtkLib, "gtk_snapshot_append_layout")
	bindSyscall(&gtkSnapshotSave, gtkLib, "gtk_snapshot_save")
	bindSyscall(&gtkSnapshotTranslate, gtkLib, "gtk_snapshot_translate")
	bindSyscall(&gtkSnapshotRestore, gtkLib, "gtk_snapshot_restore")
	bindSyscall(&gskTextNodeNew, gtkLib, "gsk_text_node_new")
	bindSyscall(&gskRenderNodeDraw, gtkLib, "gsk_render_node_draw")
	bindSyscall(&gskRenderNodeUnref, gtkLib, "gsk_render_node_unref")
	bindSyscall(&gskRenderNodeRef, gtkLib, "gsk_render_node_ref")
	bindSyscall(&gskTransformTranslate, gtkLib, "gsk_transform_translate")
	gtk(&gtkEventControllerLegacyNew, "gtk_event_controller_legacy_new")
	gtk(&gdkEventGetEventType, "gdk_event_get_event_type")
	gtk(&gdkEventGetPosition, "gdk_event_get_position")
	gtk(&gdkEventGetModifierState, "gdk_event_get_modifier_state")
	gtk(&gdkEventGetDevice, "gdk_event_get_device")
	gtk(&gdkEventGetTime, "gdk_event_get_time")
	gtk(&gdkButtonEventGetButton, "gdk_button_event_get_button")
	gtk(&gdkScrollEventGetDirection, "gdk_scroll_event_get_direction")
	gtk(&gdkScrollEventGetDeltas, "gdk_scroll_event_get_deltas")
	gtk(&gdkScrollEventIsStop, "gdk_scroll_event_is_stop")
	if _, err := purego.Dlsym(gtkLib, "gdk_scroll_event_get_unit"); err == nil {
		gtk(&gdkScrollEventGetUnit, "gdk_scroll_event_get_unit")
	}
	gtk(&gdkTouchpadEventGetGesturePhase, "gdk_touchpad_event_get_gesture_phase")
}
