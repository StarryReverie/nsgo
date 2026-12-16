//go:build linux && !android

package linux

import (
	"math"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/caption"
	"github.com/nsgo-dev/nsgo/internal/platform/field"
	"github.com/nsgo-dev/nsgo/internal/platform/finger"
	"github.com/nsgo-dev/nsgo/internal/platform/hover"
	"github.com/nsgo-dev/nsgo/internal/platform/scrollbar"
	"github.com/nsgo-dev/nsgo/internal/platform/viewtree"
)

// view is the main thread's copy of one mounted view, drawn by its
// widget.
type view struct {
	win              *window
	widget           uintptr // NsgoView
	id               driver.NodeID
	kind             driver.ViewKind
	parent           *view
	children         []*view
	frame            driver.Bounds
	allocNeeded      bool
	childAllocNeeded bool
	placed           bool
	style            driver.ViewStyle
	cursor           driver.Cursor // the cursor set on widget
	cursorKey        string
	cursorSet        bool
	events           driver.EventMask
	props            driver.ViewProps
	overflow         driver.Bounds // where its children reach outside it (ItemOverflow)
	deleted          bool
	allocated        bool         // true once place allocated v.widget with a non-empty size
	allocOrigin      driver.Point // shownFrame().Origin when place last allocated v.widget
	// transformedKids is ItemOverflow's Transformed: a child may be drawn transformed, outside overflow.
	transformedKids bool

	// A text view's layout and where it goes in the view, its content
	// and the UTF-16 range of it a selection highlights.
	text             driver.TextLayout
	content          driver.Bounds
	plain            string
	spans            []driver.TextSpan
	selStart, selEnd int

	// glide is how a scroll view a finger let go comes to rest, and
	// refreshing whether it keeps the refresh room (touchscroll.go).
	glide      *scrollbar.Motion
	refreshing bool

	// modal is a modal's way in, and presented whether it came in yet.
	modal     driver.ModalAnimation
	presented bool

	// access is what GTK was last told of the view, and parts a canvas's
	// named parts (access.go). focusable and editorFocusable cache what
	// gtk_widget_set_focusable last set on widget and its hosted input editor.
	access          accessState
	parts           []canvasPart
	focusable       bool
	editorFocusable bool

	// A scroll view's configuration, content size, offset and zoom scale.
	scroll  driver.ScrollConfig
	size    driver.Size
	offset  driver.Point
	zoom    float64
	zooming *zoomAnim
	wheel   scrollbar.Wheel // a snapping view's wheel turns
	// applied counts the core's ItemScrollTo and ItemScrollBy items,
	// reported with each offset; sticky are a scroll view's sticky cells,
	// and laid and shift a sticky cell's frame from the core and how far
	// it is moved from it.
	applied uint32
	sticky  scrollbar.StickyCells
	laid    driver.Bounds
	shift   driver.Point

	// An input's editor: entry is what is placed at the content, a
	// GtkEntry, or a GtkScrolledWindow holding the GtkTextView textView
	// of buffer; hint is a text view's placeholder label.
	entry, textView, buffer, hint, vadj uintptr
	langTag, keepAllTag                 uintptr
	riseTags                            map[int32]uintptr
	editorPlaceholder                   editorPlaceholderState
	provider                            uintptr // the editor's CSS, for the display
	editorNum                           uint64  // names the editor's widgets for its CSS (editorName)
	input                               driver.InputConfig
	fs                                  field.State
	preedit                             preeditState
	// setting is the window setting the text, not the user; clipping an
	// insertion cut to maxLength.
	setting, clipping   bool
	inputScrollApplied  uint32
	lastInputScroll     driver.Point
	lastInputScrollMax  driver.Points
	lastInputApplied    uint32
	inputScrollReported bool

	// An image view's configuration, source and placeholder.
	image               driver.ImageConfig
	source, placeholder imageSlot
	imagePending        bool

	// A canvas's drawing, and what of it must be drawn again.
	drawing *driver.Drawing
	canvas  canvasDraw

	// A web view's page, a video's player, a native component, a shader's GL area and a 3D GPU view's GL area.
	web    *web
	video  *video
	native *component
	shader *glShaderView
	gpu    *glGPUView
	// fx is its effect, transition or navigation shader, fxArea the area
	// of the effect drawn over its children, its own or a screen
	// shader's (effect.go).
	fx     *effect
	fxArea uintptr

	// What animates: the style after the first, and the scroll offset.
	styled     bool
	born       uint64 // the batch that created it
	transition *transition
	// keyframeStart is when the keyframe animation of style began.
	keyframeStart time.Time
	scrolling     *scrollbar.OffsetAnimation
	// wheeling is a mouse wheel's eased movement of a scroll view (wheelEase).
	wheeling *scrollbar.OffsetAnimation
	// animated holds the values the animator binds over the style, nil
	// while none are bound.
	animated *driver.AnimatedValues
	// layout is a running layout animation: the frame moving, the view
	// appearing or leaving.
	layout *layoutAnim
	// dying views are deleted but still drawn while they leave; their
	// IDs may belong to new views already. dyingChildren counts leaving
	// child widgets still parented to v.widget while detached from v.children.
	dying         bool
	dyingChildren int
	dyingParent   *view
}

// plainChildren reports whether v.widget's GTK child list consists solely of
// v.children's widgets in order, with no hosted native widgets, effect area,
// canvas accessibility parts or dying children attached.
func (v *view) plainChildren() bool {
	return v.entry == 0 && v.hint == 0 && v.fxArea == 0 && len(v.parts) == 0 &&
		v.dyingChildren == 0 && v.web == nil && v.video == nil && v.native == nil &&
		v.shader == nil && v.gpu == nil
}

// hasTransform reports whether placing v requires a general matrix transform
// rather than a plain translation by (frame.Origin - scrollOffset).
func (v *view) hasTransform() bool {
	if v.transition != nil || styleHasTransform(&v.style) {
		return true
	}
	if v.animated != nil && v.animated.Set&driver.AnimatedTransformMask != 0 {
		return true
	}
	if l := v.layout; l != nil && l.fade != nil && l.fade.Property == driver.LayoutScale {
		return true
	}
	if p := v.parent; p != nil {
		if p.style.ChildPerspective > 0 || (p.transition != nil && p.transition.shown.ChildPerspective > 0) {
			return true
		}
		if p.kind == driver.KindScroll && p.zoomScale() != 1 {
			return true
		}
	}
	return false
}

// detach takes v out of its parent's children.
func (v *view) detach() {
	if p := v.parent; p != nil {
		if i := slices.Index(p.children, v); i >= 0 {
			p.children = slices.Delete(p.children, i, i+1)
		}
		v.parent = nil
	}
}

// chrome is the desktop window's title bar and application menu.
type chrome struct {
	titleBar driver.TitleBarStyle
	height   driver.Points // the app's title bar height
	// background is the opaque color along the top of the content, which the default title bar blends with, or 0 when the core knows none (WindowSetBackground); titleProvider is the style that paints the bar in it, under the window's titleName.
	background        driver.Color
	titleProvider     uintptr
	titleName         string
	fullScreen        bool
	fullScreenRequest *fullScreenRequest
	// constraints are the app's limits on the window.
	constraints driver.WindowConstraints
	menu        []driver.MenuEntry
	keys        map[string]menuRef
	// menuBar says when the bar shows; with MenuBarAutoHide, revealed is
	// set while a key showed it, and altAlone while Alt is down alone.
	menuBar            driver.MenuBarMode
	revealed, altAlone bool
}

// menuRef is a menu item's ID and role.
type menuRef struct {
	id        uint32
	role      driver.MenuRole
	notInText bool
}

// hidden reports whether the system title bar is hidden now.
func (w *window) hidden() bool {
	return w.chrome.titleBar == driver.TitleBarHidden && !w.chrome.fullScreen
}

// titleBarArea is what a hidden title bar still covers: the bar and the
// caption buttons the surface draws (caption.go), or the app's own bar
// height where it draws none.
func (w *window) titleBarArea() driver.Edges {
	if !w.hidden() {
		return driver.Edges{}
	}
	if !w.captionButtons() {
		return driver.Edges{Top: w.chrome.height}
	}
	left, right := caption.Insets(w.caption.controls, w.captionPlacement())
	return driver.Edges{Top: caption.Height(w.chrome.height), Left: left, Right: right}
}

// shortcutOf returns e's shortcut, its role's when it has none.
func shortcutOf(e *driver.MenuEntry) string {
	return driver.MenuShortcutKey(*e, false)
}

// menuKeys gathers the shortcuts of entries' items, skipping editing roles
// without OnSelect (ID == 0), whose keys the focused GtkEntry handles itself.
func (w *window) menuKeys(entries []driver.MenuEntry) {
	for i := range entries {
		e := &entries[i]
		switch {
		case e.Separator, e.Disabled, driver.MenuRoleUnsupported(e.Role, driver.OSLinux, speakAvailable()):
		case len(e.Items) > 0:
			w.menuKeys(e.Items)
		default:
			if k := shortcutOf(e); k != "" && (!e.Role.EditsText() || e.ID != 0) {
				if _, taken := w.chrome.keys[k]; !taken {
					w.chrome.keys[k] = menuRef{e.ID, e.Role, e.NotInText}
				}
			}
		}
	}
}

func hit(v *view, p driver.Point, match func(*view) bool) *view {
	return viewtree.Hit(v, p, match)
}

func (v *view) PointerVisibility() (hidden, transparent bool) {
	return v.style.Hidden, v.style.Opacity <= 0
}

func (v *view) PointerChildren(local driver.Point) (driver.Point, []*view) {
	return v.contentPoint(local), v.children
}

func (v *view) ScrollbarContains(local driver.Point) bool {
	return v.kind == driver.KindScroll && !v.scroll.HideIndicator && !v.scroll.Behavior.NoScroll && v.bar().Contains(local)
}

func (v *view) PointerModal() bool {
	return v.kind == driver.KindModal
}

func (v *view) PointerReach(p driver.Point) (local driver.Point, self, children bool) {
	local = v.local(p)
	if math.IsInf(float64(local.X), 0) || math.IsInf(float64(local.Y), 0) {
		return local, false, false
	}
	self, children = driver.ReachView(v.shownFrame().Size, &v.props, v.overflow, v.transformedKids, local)
	return local, self, children
}

// scrollsAt appends the scroll views under p, outermost first; p is in
// the coordinates of v's parent's content. A view with ScrollTarget redirects
// the ancestor walk to its target scroll view, keeping inner scroll views ahead
// of the redirected target.
func scrollsAt(v *view, p driver.Point, out []*view) []*view {
	return viewtree.ScrollsAt(v, p,
		func(n *view) bool { return n.kind == driver.KindScroll },
		func(n *view) (*view, bool) {
			tid := n.props.ScrollTarget
			if tid == 0 {
				return nil, false
			}
			if n.win != nil {
				t := n.win.view(tid)
				return t, t != nil
			}
			return viewtree.Find(v, func(c *view) bool { return c.id == tid })
		},
		func(n *view) (*view, bool) { return n.parent, n.parent != nil },
		out,
	)
}

func viewsAt(v *view, p driver.Point, match func(*view) bool, out []*view) ([]*view, bool) {
	return viewtree.ViewsAt(v, p, match, out)
}

func viewAt(v *view, p driver.Point, match func(*view) bool) *view {
	return viewtree.ViewAt(v, p, match)
}

// movePointer follows the pointer to surface point at, with modifiers
// state.
func (w *window) movePointer(at driver.Point, state uint32) {
	w.lastPointer, w.pointerIn, w.pointerState = at, true, state
	if w.barDrag != nil {
		return
	}
	w.captionMotion(at)
	w.hoverViews()
	w.updatePointerCursor()
	w.mouseMoved(state)
	if state&gdkButton1 != 0 {
		w.touch(w.fingers.Move(at))
	}
}

// updatePointerCursor shows the resize-edge cursor, view cursor, text-span
// cursor, or selectable-text I-beam under the pointer, restoring a widget's own
// cursor as the pointer leaves an edge, span, or glyph: GTK shows the cursor of
// the deepest picked widget.
func (w *window) updatePointerCursor() {
	if !w.pointerIn && w.cursorText == nil && w.cursorEdge == nil {
		return
	}
	root := w.view(w.root)
	if w.pointerIn {
		if _, edgeCursor, ok := w.resizeEdge(w.lastPointer); ok {
			key := "edge:" + edgeCursor
			if !w.surfaceCursorSet || w.surfaceCursorKey != key {
				gtkWidgetSetCursorFromName(w.surface, cstr(edgeCursor))
				w.surfaceCursor, w.surfaceCursorKey, w.surfaceCursorSet = driver.CursorAuto, key, true
			}
			var target *view
			if root != nil {
				if v := hit(root, w.lastPointer, func(*view) bool { return true }); v != nil && v.widget != 0 {
					target = v
				}
			}
			if old := w.cursorText; old != nil {
				w.cursorText = nil
				if old != target {
					w.setCursor(old)
				}
			}
			if old := w.cursorEdge; old != nil && old != target {
				w.cursorEdge = nil
				w.setCursor(old)
			}
			if target != nil {
				if !target.cursorSet || target.cursorKey != key {
					gtkWidgetSetCursorFromName(target.widget, cstr(edgeCursor))
					target.cursor, target.cursorKey, target.cursorSet = driver.CursorAuto, key, true
				}
				w.cursorEdge = target
			}
			return
		}
	}
	if old := w.cursorEdge; old != nil {
		w.cursorEdge = nil
		w.setCursor(old)
	}
	var text *view
	if w.pointerIn {
		cursor := driver.CursorAuto
		var custom *driver.CustomCursor
		if root != nil {
			top := hit(root, w.lastPointer, func(*view) bool { return true })
			if top != nil && top.kind == driver.KindText {
				text = top
			}
			for v := top; v != nil; v = v.parent {
				st := v.shownStyle()
				if st.CursorImage != nil {
					cursor, custom = st.Cursor, st.CursorImage
					break
				}
				if c := st.Cursor; c != driver.CursorAuto {
					cursor = c
					break
				}
			}
		}
		if w.surface != 0 {
			var customCur uintptr
			var customKey string
			if custom != nil {
				if getCur, ok := linuxCustomCursor.Get(); ok {
					customCur, customKey = getCur(w, custom, cursor)
				}
				if customCur == 0 {
					cursor = custom.EffectiveFallback(cursor)
				}
			}
			switch {
			case w.surfaceCursorSet && customKey != "" && customKey == w.surfaceCursorKey:
				// Already showing this custom cursor.
			case customCur != 0:
				gtkWidgetSetCursor(w.surface, customCur)
				w.surfaceCursor, w.surfaceCursorKey, w.surfaceCursorSet = cursor, customKey, true
			case w.surfaceCursorSet && w.surfaceCursorKey == "" && cursor == w.surfaceCursor:
				// GTK makes a new cursor for every name it is given.
			case cursor == driver.CursorAuto:
				gtkWidgetSetCursorFromName(w.surface, nil)
				w.surfaceCursor, w.surfaceCursorKey, w.surfaceCursorSet = cursor, "", true
			default:
				gtkWidgetSetCursorFromName(w.surface, cstr(cursor.Name()))
				w.surfaceCursor, w.surfaceCursorKey, w.surfaceCursorSet = cursor, "", true
			}
		}
	}
	c, ok := driver.CursorAuto, false
	// A text whose spans name no cursor and that does not select keeps its layout untouched: glyphAt would make one it has not drawn.
	if text != nil {
		hasSpanCursor := driver.HasSpanCursor(text.spans)
		st := text.shownStyle()
		canSelect := st.CursorImage == nil && st.Cursor == driver.CursorAuto && text.selects()
		if hasSpanCursor || canSelect {
			if l, isText := text.text.(*textLayout); isText {
				if _, shown := w.surfaceBounds(text); shown {
					local := text.surfacePoint(w.lastPointer)
					idx := l.glyphAt(local.X-text.content.Origin.X, local.Y-text.content.Origin.Y)
					if hasSpanCursor {
						c, ok = driver.SpanCursor(text.spans, idx)
					}
					presses := text.events.Has(driver.EventPress) || text.events.Has(driver.EventLongPress) || text.events.Has(driver.EventPressDown)
					if !ok && canSelect && idx >= 0 && !(presses && driver.PressesAt(text.spans, idx)) {
						c, ok = driver.CursorText, true
					}
				}
			}
		}
	}
	if old := w.cursorText; old != nil && (old != text || !ok) {
		w.cursorText = nil
		w.setCursor(old)
	}
	if ok && text.widget != 0 && (text.cursor != c || text.cursorKey != "" || !text.cursorSet) {
		text.cursor, text.cursorKey, text.cursorSet = c, "", true
		gtkWidgetSetCursorFromName(text.widget, cstr(c.Name()))
	}
	if ok {
		w.cursorText = text
	}
}

// touch reports the views' fingers, when ok.
func (w *window) touch(ev driver.Event, ok bool) {
	if ok {
		w.captureTouches(&ev)
		w.engine.Dispatch(ev)
	}
}

// listensTouches reports whether a view listens to touches.
func (w *window) listensTouches() bool {
	for _, v := range w.views {
		if v != nil && finger.Listens(v.events) {
			return true
		}
	}
	return false
}

// mouseButtons are a pointer state's button bits: GDK's second button is
// the middle one, and it has none for back and forward.
var mouseButtons = [5]uint32{gdkButton1, gdkButton3, gdkButton2}

// mouseMoved reports the pointer's move to the views under it that
// follow moves, innermost first.
func (w *window) mouseMoved(state uint32) {
	root := w.view(w.root)
	if root == nil {
		return
	}
	under, _ := viewsAt(root, w.lastPointer, func(v *view) bool { return v.events.Has(driver.EventMouseMove) }, nil)
	for _, v := range slices.Backward(under) {
		local := v.surfacePoint(w.lastPointer)
		w.engine.Dispatch(driver.Event{Kind: driver.EventMouseMove, ID: v.id, Point: local, Page: w.lastPointer,
			Modifiers: modifiers(state), Button: hover.Pressed(state, mouseButtons)})
	}
}

// hoverViews reports the pointer entering and leaving the views that
// follow hovers, as NSH's views hear it from the system.
func (w *window) hoverViews() {
	var under []driver.NodeID
	if root := w.view(w.root); root != nil && w.pointerIn {
		views, _ := viewsAt(root, w.lastPointer, func(v *view) bool { return hover.Follows(v.events) }, nil)
		for _, v := range views {
			under = append(under, v.id)
		}
	}
	for _, e := range w.hovered.Move(under) {
		if v := w.view(e.ID); v != nil {
			e.Point = v.surfacePoint(w.lastPointer)
			e.Page, e.Modifiers, e.Button = w.lastPointer, modifiers(w.pointerState), hover.Pressed(w.pointerState, mouseButtons)
		}
		w.engine.Dispatch(e)
	}
}

// barDrag is the pointer dragging a scroll bar: from is where it pressed
// and origin the scroll view's, in the surface.
type barDrag struct {
	v            *view
	from, origin driver.Point
	drag         scrollbar.Drag
	virtual      bool
	virtualAt    float64
}

// bar returns a scroll view's scroll bar.
func (v *view) bar() scrollbar.Bar {
	b := scrollbar.Bar{Horizontal: v.scroll.Horizontal, RTL: v.win != nil && v.win.dir == gtkTextDirRTL, Frame: v.frame.Size, Content: v.size, Offset: v.offset,
		Inset: v.scroll.Behavior.ContentInset, VirtualTotal: v.scroll.VirtualTotal, VirtualOrigin: v.scroll.VirtualOrigin}
	if v.win != nil && v.win.barDrag != nil && v.win.barDrag.v == v && v.win.barDrag.virtual {
		b.VirtualAt, b.HasVirtualAt = v.win.barDrag.virtualAt, true
	}
	return b
}

// hoverBars shows the bars of the scroll views under at, the pointer.
func (w *window) hoverBars(at driver.Point) {
	var under []*view
	if root := w.view(w.root); root != nil {
		under = scrollsAt(root, at, nil)
	}
	if !slices.Equal(under, w.bars) {
		w.bars = under
		gtkWidgetQueueDraw(w.surface)
	}
}

// showsBar reports whether v's scroll bar shows: while the pointer is
// over v or drags the bar.
func (w *window) showsBar(v *view) bool {
	return !v.scroll.HideIndicator && (w.barDrag != nil && w.barDrag.v == v || slices.Contains(w.bars, v))
}

// pressBar starts dragging the scroll bar under at, if there is one.
func (w *window) pressBar(at driver.Point) bool {
	root := w.view(w.root)
	if root == nil {
		return false
	}
	v, local := barAt(root, at)
	if v == nil {
		return false
	}
	w.barDrag = &barDrag{v: v, from: at, origin: driver.Point{X: at.X - local.X, Y: at.Y - local.Y}, drag: v.bar().Press(local)}
	w.interruptScroll(v)
	w.scrollEvent(v, driver.EventScrollDragStart)
	w.dragBar(at)
	return true
}

// dragBar scrolls the dragged bar's view to follow the pointer at at.
func (w *window) dragBar(at driver.Point) {
	d := w.barDrag
	if d.v.deleted {
		w.barDrag = nil
		return
	}
	w.interruptScroll(d.v) // the bar takes over
	local := driver.Point{X: at.X - d.origin.X, Y: at.Y - d.origin.Y}
	if target, ok := d.drag.VirtualOffset(local); ok {
		d.virtual, d.virtualAt = true, target
		gtkWidgetQueueDraw(w.surface)
		w.engine.Dispatch(driver.Event{Kind: driver.EventVirtualScroll, ID: d.v.id, VirtualOffset: target, Count: d.v.applied})
		return
	}
	w.scrollTo(d.v, d.drag.Offset(local))
	gtkWidgetQueueDraw(w.surface)
}

func barAt(v *view, p driver.Point) (*view, driver.Point) {
	return viewtree.BarAt(v, p)
}

// pressTarget is the view a click at at in the surface goes to.
func (w *window) pressTarget(at driver.Point) *view {
	root := w.view(w.root)
	if root == nil {
		return nil
	}
	return viewAt(root, at, func(v *view) bool {
		return v.events.Has(driver.EventPress) || v.kind == driver.KindInput || v.kind == driver.KindWeb
	})
}

// press reports a click at p in the surface, with the modifiers and
// count of its press: on text with links, with the offset of the
// character under it; elsewhere the engine finds the view.
func (w *window) press(at driver.Point) {
	w.pressOn(w.pressTarget(at), at)
}

// pressOn reports a click at at in the surface on v, its press target.
func (w *window) pressOn(v *view, at driver.Point) {
	if v == nil {
		return
	}
	if v.kind == driver.KindWeb {
		return
	}
	ev := w.down
	ev.Kind, ev.ID, ev.Point, ev.Page = driver.EventPress, v.id, v.surfacePoint(at), at
	if v.kind == driver.KindText {
		if l, ok := v.text.(*textLayout); ok {
			ev.Index = l.indexAt(ev.Point.X-v.content.Origin.X, ev.Point.Y-v.content.Origin.Y)
		}
	}
	w.engine.Dispatch(ev)
}

// pressOutsideHit reports whether a press at at falls outside overlay v (so v
// should hear EventPressOutside) and whether v absorbs that press (it does not
// absorb presses on its own anchor, which handles its own toggle click).
func (w *window) pressOutsideHit(v *view, at driver.Point) (notify, consume bool) {
	if v == nil || v.deleted || !v.events.Has(driver.EventPressOutside) {
		return false, false
	}
	for p := v; p != nil; p = p.parent {
		if p.style.Hidden {
			return false, false
		}
	}
	if _, shown := w.surfaceBounds(v); !shown {
		return false, false
	}
	if (driver.Bounds{Size: v.frame.Size}).Contains(v.surfacePoint(at)) {
		return false, false
	}
	anchor := v.props.OverlayAnchor
	onAnchor := anchor.Size.Width > 0 && anchor.Size.Height > 0 && anchor.Contains(at)
	return true, !onAnchor
}

// pressOutsideConsumes reports whether an open overlay will absorb a primary
// press at at via EventPressOutside. A press on an overlay above it, such as
// a submenu of an open menu, reaches that overlay instead.
func (w *window) pressOutsideConsumes(at driver.Point) bool {
	return w.pressOutsideAt(at, false)
}

// pressOutside reports a press at at to each view that asks for presses
// outside it and does not contain the point, returning whether an overlay
// absorbed the press.
func (w *window) pressOutside(at driver.Point) bool {
	return w.pressOutsideAt(at, true)
}

// pressOutsideAt reports the outside-press events for at when dispatch is
// true, and whether an overlay absorbed the press either way.
func (w *window) pressOutsideAt(at driver.Point, dispatch bool) bool {
	root := w.view(w.root)
	var top *view
	if root != nil {
		top = viewAt(root, at, func(*view) bool { return true })
	}
	consumed := false
	for _, v := range w.views {
		notify, consume := w.pressOutsideHit(v, at)
		if !notify {
			continue
		}
		if consume && !aboveInTree(v, top) {
			consumed = true
		}
		if dispatch {
			w.engine.Dispatch(driver.Event{Kind: driver.EventPressOutside, ID: v.id, Point: at})
		}
	}
	return consumed
}

// aboveInTree reports whether b is drawn above a: it is in a sibling that
// comes after a's among their common ancestor's children.
func aboveInTree(a, b *view) bool {
	if a == nil || b == nil || a == b {
		return false
	}
	var ap, bp []*view
	for n := a; n != nil; n = n.parent {
		ap = append(ap, n)
	}
	for n := b; n != nil; n = n.parent {
		bp = append(bp, n)
	}
	i, j := len(ap)-1, len(bp)-1
	for i >= 0 && j >= 0 && ap[i] == bp[j] {
		i--
		j--
	}
	if i < 0 || j < 0 {
		return false
	}
	p := ap[i].parent
	if p == nil || p != bp[j].parent {
		return false
	}
	ia, ib := slices.Index(p.children, ap[i]), slices.Index(p.children, bp[j])
	return ia >= 0 && ib > ia
}

// contextMenu reports a secondary click at p to the view under it that
// asks for it, at p in the view's coordinates.
func (w *window) contextMenu(at driver.Point) {
	root := w.view(w.root)
	if root == nil {
		return
	}
	if v := viewAt(root, at, func(v *view) bool { return v.events.Has(driver.EventContextMenu) }); v != nil {
		w.engine.Dispatch(driver.Event{Kind: driver.EventContextMenu, ID: v.id,
			Point: v.surfacePoint(at), Page: at, Modifiers: w.down.Modifiers})
	}
}

// setCursor shows the cursor v's style names, or lets its parent's show.
func (w *window) setCursor(v *view) {
	if v.widget == 0 || w.cursorEdge == v {
		return
	}
	cursor := v.style.Cursor
	var customCur uintptr
	var customKey string
	if v.style.CursorImage != nil {
		if getCur, ok := linuxCustomCursor.Get(); ok {
			customCur, customKey = getCur(w, v.style.CursorImage, cursor)
		}
		if customCur == 0 {
			cursor = v.style.CursorImage.EffectiveFallback(cursor)
		}
	}
	if v.cursorSet && v.cursorKey == customKey && (customKey != "" || v.cursor == cursor) {
		return
	}
	v.cursor, v.cursorKey, v.cursorSet = cursor, customKey, true
	if customCur != 0 {
		gtkWidgetSetCursor(v.widget, customCur)
		return
	}
	if cursor != driver.CursorAuto {
		gtkWidgetSetCursorFromName(v.widget, cstr(cursor.Name()))
		return
	}
	gtkWidgetSetCursorFromName(v.widget, nil)
}
