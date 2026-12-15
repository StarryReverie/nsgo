//go:build linux && !android

package linux

import (
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/scrollbar"
)

// Scroll behavior: content insets widen the offsets, NoScroll keeps the
// wheel and the bar out, and snapping views settle on a snap point once
// the wheel rests or the bar is let go, as NSH's desktops do. A mouse
// wheel's turns ease to where they add up (wheelEase). A touchpad
// glides on as its fingers lift (wheelGlide), as a finger's drag does
// (touchscroll.go). Zooming scroll views (MaxZoomScale > MinZoomScale) scale their content around the origin, respond to ItemZoomTo, Ctrl+wheel and two-finger pinches, and pan along both axes.

// zoomAnim is an animated scroll zoom in flight.
type zoomAnim struct {
	ease  scrollbar.ZoomEase
	start time.Time
}

// zoomScale returns v's active scroll zoom scale, 1 when v does not zoom.
func (v *view) zoomScale() float64 {
	if !v.scroll.Zooms() || v.zoom <= 0 {
		return 1
	}
	return v.zoom
}

// zoomValue returns the zoom reported on scroll events: 0 when v does not zoom.
func (v *view) zoomValue() float32 {
	if v.scroll.Zooms() {
		return float32(v.zoomScale())
	}
	return 0
}

// clampOffset clamps offset to v's content limits, accounting for scroll zoom and any active refresh room.
func (v *view) clampOffset(offset driver.Point, refreshing bool) driver.Point {
	if v.scroll.Zooms() {
		return scrollbar.ClampZoomOffset(&v.scroll, v.frame.Size, v.size, offset, v.zoomScale())
	}
	return scrollbar.ClampRefreshing(&v.scroll, v.frame.Size, v.size, offset, refreshing)
}

// contentPoint maps a point p in v's viewport into v's unzoomed content space.
func (v *view) contentPoint(p driver.Point) driver.Point {
	p.X += v.offset.X
	p.Y += v.offset.Y
	if z := v.zoomScale(); z != 1 {
		zp := driver.Points(z)
		p.X /= zp
		p.Y /= zp
	}
	return p
}

// viewportPoint maps a point p in v's content back into its viewport, the
// inverse of contentPoint.
func (v *view) viewportPoint(p driver.Point) driver.Point {
	if z := v.zoomScale(); z != 1 {
		zp := driver.Points(z)
		p.X *= zp
		p.Y *= zp
	}
	p.X -= v.offset.X
	p.Y -= v.offset.Y
	return p
}

// configureScrollZoom updates v's zoom state after v.scroll changed from old.
func (w *window) configureScrollZoom(v *view, old *driver.ScrollConfig) {
	c := &v.scroll
	if !c.Zooms() {
		v.zooming = nil
		if v.zoom != 0 && v.zoom != 1 {
			v.zoom = 1
			w.moved(v)
		}
		return
	}
	if !old.Zooms() {
		v.zoom = float64(c.ClampZoom(c.ZoomScale))
		w.moved(v)
		return
	}
	if c.MinZoomScale != old.MinZoomScale || c.MaxZoomScale != old.MaxZoomScale {
		v.zooming = nil
		z := scrollbar.LimitZoom(c, v.zoomScale(), false)
		if z != v.zoom {
			v.zoom = z
			w.moved(v)
		}
	}
	if c.ZoomScale != old.ZoomScale {
		w.zoomTo(v, &driver.ZoomRequest{Scale: c.ZoomScale}, true)
	}
}

// zoomTo zooms scroll view v to r.Scale, keeping content point r.Center (or the current viewport center) in the middle of the viewport.
func (w *window) zoomTo(v *view, r *driver.ZoomRequest, animated bool) {
	if r == nil || !v.scroll.Zooms() {
		return
	}
	w.stopWheelGlide()
	w.interruptScroll(v)
	target := scrollbar.LimitZoom(&v.scroll, float64(r.Scale), false)
	focus := driver.Point{X: v.frame.Size.Width / 2, Y: v.frame.Size.Height / 2}
	z := v.zoomScale()
	center := scrollbar.ContentAt(v.offset, focus, z)
	if r.Center != nil {
		center = *r.Center
	}
	if !animated || w.motionReduced() {
		at := scrollbar.ClampZoomOffset(&v.scroll, v.frame.Size, v.size, scrollbar.OffsetFor(center, focus, target), target)
		v.zoom = target
		w.moveOffset(v, at)
		w.restScroll(v)
		return
	}
	ease, at, ok := scrollbar.NewZoomEase(&v.scroll, v.frame.Size, v.size, v.offset, z, center, focus, target)
	if !ok {
		v.zoom = target
		w.moveOffset(v, at)
		w.restScroll(v)
		return
	}
	v.zooming = &zoomAnim{ease: ease, start: time.Now()}
	w.animate(v)
}

// wheelZoom handles Ctrl+wheel over a zooming scroll view, zooming around p.
func (w *window) wheelZoom(p driver.Point, delta float64) bool {
	root := w.view(w.root)
	if root == nil {
		return false
	}
	under := scrollsAt(root, p, nil)
	for _, v := range slices.Backward(under) {
		if !v.scroll.Zooms() || v.scroll.NoPinchZoom {
			continue
		}
		w.stopWheelGlide()
		w.interruptScroll(v)
		focus := v.surfacePoint(p)
		z := v.zoomScale()
		center := scrollbar.ContentAt(v.offset, focus, z)
		next := scrollbar.LimitZoom(&v.scroll, scrollbar.WheelZoom(z, delta*48), false)
		at := scrollbar.ClampZoomOffset(&v.scroll, v.frame.Size, v.size, scrollbar.OffsetFor(center, focus, next), next)
		if next != z || at != v.offset {
			v.zoom = next
			w.moveOffset(v, at)
		}
		return true
	}
	return false
}

// scrollEvent reports kind on scroll view v at its offset, if it listens.
// nsgo:allow-duplicate the Linux and Windows views are distinct types; the body only forwards to the engine and the geometry observer.
func (w *window) scrollEvent(v *view, kind driver.EventKind) {
	defer w.reportGeometry()
	if v.events.Has(kind) {
		w.engine.Dispatch(driver.Event{Kind: kind, ID: v.id, Point: v.offset, Value: v.zoomValue(), Count: v.applied})
	}
}

// interruptScroll stops v's wheel ease, pending wheel settle, snap, zoom animation or glide before an app command, touch or scrollbar drag takes over.
func (w *window) interruptScroll(v *view) {
	v.wheeling = nil
	v.wheel = scrollbar.Wheel{}
	w.interruptScrollAnimation(v)
}

// interruptScrollAnimation lets a new wheel turn stop a snap, zoom or glide while retaining the wheel's pending settlement.
func (w *window) interruptScrollAnimation(v *view) {
	host := scrollbar.InterruptHost{
		Momentum:       v.scrolling != nil && v.scrolling.Momentum,
		ClearAnimation: func() { v.scrolling, v.zooming = nil, nil },
		Gliding:        v.glide != nil,
		Event:          func(kind driver.EventKind) { w.scrollEvent(v, kind) },
		ClearGlide: func() {
			if v.glide == w.wheelMotion {
				w.wheelMotion = nil
			}
			v.glide = nil
		},
	}
	host.Interrupt()
}

// stopWheelScrolls stops the wheel's eased movement of views in under at their
// displayed offsets. Each view other than target settles where it stopped.
func (w *window) stopWheelScrolls(under []*view, target *view) {
	for _, v := range under {
		if v.wheeling != nil {
			w.interruptScroll(v)
			if v != target {
				w.settle(v, 0)
			}
		}
	}
}

// wheelEase moves the innermost of under that can move by a mouse wheel's
// (dx, dy) points there over a moment. Turns while it moves add to where
// it is going, so fast turns keep their distance and pass on to an outer
// view once that destination reaches an edge, the views it passed still
// going where they were; a reversed turn moves on from where the view
// shows, and a reversed view the turn does not move stops there and
// settles as the wheel rests.
func (w *window) wheelEase(under []*view, dx, dy float64) {
	var reversed []*view
	var target *view
	var targetBase, targetTo driver.Point
	for _, v := range slices.Backward(under) {
		if v.scroll.Behavior.NoScroll {
			continue
		}
		delta := v.wheelDelta(dx, dy, true)
		base, back := scrollbar.WheelBase(&v.scroll, v.frame.Size, v.size, v.zoomScale(), v.offset, v.wheeling, delta, false)
		if back {
			reversed = append(reversed, v)
		}
		if target != nil {
			continue
		}
		to := base
		switch {
		case v.scroll.Zooms():
			to.X += delta.X
			to.Y += delta.Y
		case v.scroll.Horizontal:
			to.X += delta.X
		default:
			to.Y += delta.Y
		}
		if to = v.clampOffset(to, false); to != base {
			target, targetBase, targetTo = v, base, to
		}
	}
	w.stopWheelScrolls(reversed, target)
	if target == nil {
		return
	}
	w.interruptScrollAnimation(target) // the wheel takes over
	target.wheeling = &scrollbar.OffsetAnimation{From: target.offset, To: targetTo, Start: time.Now()}
	w.wheeled = target
	w.wheelTurned(target, targetTo.X-targetBase.X+targetTo.Y-targetBase.Y)
}

// wheelDelta is how far a wheel turn of dx and dy moves v: notches scale
// by v's viewport along each axis, touchpad points pass through.
func (v *view) wheelDelta(dx, dy float64, notches bool) driver.Point {
	d := driver.Point{X: driver.Points(dx), Y: driver.Points(dy)}
	if notches {
		d.X *= wheelNotchStep(v.frame.Size.Width)
		d.Y *= wheelNotchStep(v.frame.Size.Height)
	}
	return d
}

// wheelTurned follows a wheel turn that moved snapping view v by d; the
// frame clock settles it once the wheel rests and its eased movement ends.
func (w *window) wheelTurned(v *view, d driver.Points) {
	v.wheel.Turn(time.Now(), d)
	w.animate(v)
}

// wheelGlide lets the view the touchpad moved glide on at (vx, vy) points
// per millisecond as the fingers lift, stopping at the edge it reaches:
// touchpads do not bounce here. Snapping views settle once the wheel rests
// instead.
func (w *window) wheelGlide(vx, vy float32) {
	v := w.wheeled
	if v == nil || v.deleted || v.scroll.Behavior.Snaps() || w.motionReduced() {
		return
	}
	velocity := vy
	if v.scroll.Horizontal {
		velocity = vx
	}
	c := v.scroll
	c.Behavior.NoBounces = true
	lo, hi := scrollbar.Limits(&c, v.frame.Size, v.size, v.refreshing)
	m := scrollbar.Release(&c, v.frame.Size, v.size, v.offset, velocity, lo, hi, time.Now())
	if !m.Moves() {
		return
	}
	v.wheel = scrollbar.Wheel{}
	v.glide, w.wheelMotion = &m, &m
	w.scrollEvent(v, driver.EventMomentumStart)
	w.animate(v)
}

// stopWheelGlide stops the touchpad's glide where it is; the view rests
// as it does when the wheel stops.
func (w *window) stopWheelGlide() {
	v := w.wheeled
	if v == nil || v.deleted || v.glide == nil || v.glide != w.wheelMotion {
		return
	}
	v.glide, w.wheelMotion = nil, nil
	w.scrollEvent(v, driver.EventMomentumEnd)
	w.wheelTurned(v, 0)
}

// restScroll follows v coming to rest, after a drag that set nothing in
// motion, a glide, a snap, an animated scroll or the wheel: it reports
// EventScrollEnd, and the snapping diff clamps that follow v settle.
func (w *window) restScroll(v *view) {
	scrollbar.Rest(w.animator, v.id, func() { w.scrollEvent(v, driver.EventScrollEnd) }, w.startClock)
}

// settle moves snapping view v to where it rests after the user let it
// go at velocity (points per millisecond along its axis).
func (w *window) settle(v *view, velocity float32) {
	host := scrollbar.SettleHost{
		Scroll: func(to driver.Point) { w.scrollTo(v, to) },
		Animate: func(to driver.Point) {
			v.scrolling = &scrollbar.OffsetAnimation{From: v.offset, To: to, Start: time.Now(), Momentum: true}
			w.animate(v)
		},
		Event: func(kind driver.EventKind) { w.scrollEvent(v, kind) },
		Rest:  func() { w.restScroll(v) },
	}
	host.Settle(&v.scroll, v.frame.Size, v.size, v.offset, velocity, w.motionReduced())
}

// releaseBar ends dragging the scroll bar: a snapping view settles.
func (w *window) releaseBar() {
	d := w.barDrag
	w.barDrag = nil
	if d == nil || d.v.deleted {
		return
	}
	if d.virtual {
		gtkWidgetQueueDraw(w.surface)
	}
	w.scrollEvent(d.v, driver.EventScrollDragEnd)
	w.settle(d.v, 0)
}

// scrollBy moves v's offset by d unclamped, carrying a finger's drag, a
// glide, a snap, the wheel's eased movement or a bar drag in flight along: the core keeps the visible
// content in place as rows above it change size.
func (w *window) scrollBy(v *view, d driver.Point) {
	var drag *scrollbar.Drag
	if b := w.barDrag; b != nil && b.v == v {
		drag = &b.drag
	}
	if v.wheeling != nil {
		scrollbar.RebaseOffset(&v.scroll, v.offset, d, v.wheeling, nil)
	}
	by := scrollbar.Along(&v.scroll, d)
	w.touching.Shift(v, by)
	if m := v.glide; m != nil {
		m.Shift(by)
		m.Fit(&v.scroll, v.frame.Size, v.size, v.refreshing, time.Now())
	}
	w.moveOffset(v, scrollbar.RebaseOffset(&v.scroll, v.offset, d, v.scrolling, drag))
}

// setSticky replaces scroll view v's sticky cells; cells no longer
// sticky go back to their frames.
func (w *window) setSticky(v *view, cells []driver.StickyCell) {
	w.stickyBound.Replace(v, v.id, &v.sticky, cells, w.placeSticky, w.pinSticky)
}

func (w *window) pinSticky(v *view) {
	v.sticky.Pin(v.offset, v.scroll.Horizontal, w.animator, w.placeSticky)
}

func (w *window) placeSticky(id driver.NodeID, shift driver.Point) {
	if v := w.view(id); v != nil {
		w.stick(v, shift)
	}
}

// stick moves cell v by shift from the frame the core gave it.
func (w *window) stick(v *view, shift driver.Point) {
	if shift == v.shift {
		return
	}
	v.shift = shift
	f := v.laid
	f.Origin.X += shift.X
	f.Origin.Y += shift.Y
	v.frame = f
	w.reposition(v)
}

func (w *window) repinBound() {
	w.stickyBound.Repin(w.view, w.pinSticky)
}
