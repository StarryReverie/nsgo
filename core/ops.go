package core

import (
	"bytes"
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// Element is an element built one change at a time, as nsh-core's
// operations (ops.rs) build what NSH's renderer runs: for a renderer
// outside core, such as a script runtime's.
// It is made detached, shows where it is inserted into another element or
// mounted as a Node, and is released with the owner it was made under.
type Element struct {
	t        *Tree
	n        *node
	owner    *Scope
	released bool
}

// NewElement returns a detached element whose props are props: a View, a
// Text, a Scroll, an Input or an Image. Its functions are read when it is made and on each Set, never
// bound: the renderer binds what changes itself. With nil props it is
// a region, whose children lay out as its parent's.
//
// The element belongs to the running owner (cx.current()) and its surface tree,
// so a renderer holding one scope creates elements in whichever window or panel
// Window.Mount or Scope.Run is running in.
func NewElement(cx *Scope, props Node) *Element {
	owner := cx.current()
	t := owner.tree()
	var n *node
	switch props.(type) {
	case nil:
		n = t.newRegion(nil, owner)
	case View:
		n = t.newNode(driver.KindView, nil, owner)
	case Text:
		n = t.newNode(driver.KindText, nil, owner)
	case Scroll:
		n = t.newNode(driver.KindScroll, nil, owner)
		n.ownExtra().scroll = &scrollNode{}
	case Input:
		n = t.newNode(driver.KindInput, nil, owner)
	case Image:
		enableService(t, driver.ImageEnabler.EnableImages)
		n = t.newNode(driver.KindImage, nil, owner)
	default:
		panic(fmt.Sprintf("core: no element of %T", props))
	}
	e := &Element{t: t, n: n, owner: owner}
	n.ownExtra().elem = e
	if props != nil {
		e.Set(props)
	}
	owner.addCleanup(e.Release)
	return e
}

// Render implements Node: mounted, the element moves there.
func (e *Element) Render(*Scope) Node { return e }

// Set replaces the element's props with props, of the type it was made
// with.
func (e *Element) Set(props Node) {
	t, n := e.t, e.n
	if n.deleted {
		return
	}
	t.within(e.owner, func() {
		switch v := props.(type) {
		case View:
			t.setView(n, v)
			if v.Tooltip != nil && n.tip == nil {
				t.mountTooltip(e.owner, n, v.Tooltip)
			}
		case Text:
			t.setText(e.owner, n, v)
		case Scroll:
			t.setScroll(n, v)
		case Input:
			t.setInput(n, v)
		case Image:
			t.setImage(n, v)
		default:
			panic(fmt.Sprintf("core: an element's props are a View, a Text, a Scroll, an Input or an Image, not %T", props))
		}
	})
}

// Insert puts child among e's children before before, at the end when
// before is nil or not e's, moving it from where it was.
func (e *Element) Insert(child, before *Element) {
	if e == nil || child == nil {
		return
	}
	if e.t != child.t {
		panic("core: cannot insert an element from another surface")
	}
	var at *node
	if before != nil && before.n.parent == e.n {
		at = before.n
	}
	if !e.n.deleted && !child.n.deleted && child != e {
		e.t.place(child.n, e.n, at)
	}
}

// Mount shows node in region element e, built under e's owner: Go
// components among an element's children.
func (e *Element) Mount(node Node) {
	t := e.t
	if e.n.kind == 0 && !e.n.deleted {
		t.within(e.owner, func() { t.mount(e.owner, e.n, node) })
	}
}

// Remove takes child out of e's children; it stays until released.
func (e *Element) Remove(child *Element) {
	if e == nil || child == nil || e.t != child.t {
		return
	}
	if child.n.parent == e.n {
		e.t.detach(child.n)
	}
}

// Release takes the element out and frees it, with what Go code mounted
// in it; the elements among its children only leave it.
func (e *Element) Release() {
	if e.released {
		return
	}
	e.released = true
	e.t.detach(e.n)
	e.t.discard(e.n)
}

// place moves c into p's children before at, or to the end.
func (t *Tree) place(c, p, at *node) {
	for a := p; a != nil; a = a.parent {
		if a == c {
			panic("core: an element cannot go inside itself")
		}
	}
	t.detach(c)
	i := -1
	if at != nil {
		i = slices.Index(p.children, at)
	}
	if i >= 0 {
		p.children = slices.Insert(p.children, i, c)
	} else {
		addChild(p, c)
	}
	c.parent = p
	dropLayoutStyles(c)
	t.childrenChanged(p)
	// It inherits from its new parent, and brings its marks.
	t.carry(c)
	t.markResolve(c)
	t.markLayout(c)
	t.rehost(c)
	// What follows a group's states may have a group around it now.
	if c.style.GroupStyle != nil {
		if t.restyle(c) {
			t.markLayout(c)
		}
	}
	t.restyleFollowers(c)
}

// detach takes n out of its parent's children.
func (t *Tree) detach(n *node) {
	if p := n.parent; p != nil {
		if kids := p.children; len(kids) > 0 {
			switch {
			case kids[0] == n:
				kids[0] = nil
				kids = kids[1:]
				if len(kids) == 0 {
					kids = nil
				}
				p.children = kids
			case kids[len(kids)-1] == n:
				last := len(kids) - 1
				kids[last] = nil
				kids = kids[:last]
				if len(kids) == 0 {
					kids = nil
				}
				p.children = kids
			default:
				if i := slices.Index(kids, n); i >= 0 {
					p.children = slices.Delete(kids, i, i+1)
				}
			}
		}
		n.parent = nil
		t.childrenChanged(p)
	}
}

// setView sets view n's parts from v, reading its functions once.
func (t *Tree) setView(n *node, v View) {
	base := v.Style
	if v.StyleFunc != nil {
		base = base.Merge(v.StyleFunc())
	}
	n.setBase(t, &base)
	t.setViewParts(n, v)
	t.rebind(n, boundValues{pan: v.PanValues, pinch: v.PinchValue, rotation: v.RotationValue})
	class := v.Class
	if v.ClassFunc != nil {
		class = joinClasses(class, v.ClassFunc())
	}
	t.setClasses(n, class)
	t.bindAccessibility(nil, n, a11y{actions: v.AccessibilityActions, actionsFunc: v.AccessibilityActionsFunc, accessible: v.Accessible,
		important: v.ImportantForAccessibility})
	t.bindSelectionActions(nil, n, v.SelectionActions, v.SelectionActionsFunc)
	p := *n.props
	p.Href = v.Web.href(n.owner)
	p.Label = readText(v.Label, v.LabelFunc)
	p.TestID = readText(v.TestID, v.TestIDFunc)
	p.Hint = readText(v.Hint, v.HintFunc)
	p.Description = readText(v.AccessibilityDescription, v.AccessibilityDescriptionFunc)
	if v.AccessibilityValue != nil {
		p.Value = v.AccessibilityValue()
	}
	if v.Expanded != nil {
		p.Expandable, p.Expanded = true, v.Expanded()
	}
	if v.AccessibilityElementsHidden != nil && !p.ElementsHidden {
		p.ElementsHidden = v.AccessibilityElementsHidden()
	}
	p.Disabled = read(v.Disabled)
	if v.Focusable != nil {
		p.Focusable = v.Focusable()
		p.NoFocus = !p.Focusable
	}
	p.Selected = read(v.Selected)
	p.SelectionItem = read(v.SelectionItem)
	p.Checked = read(v.Checked)
	p.Indeterminate = read(v.Indeterminate)
	p.Pressed = read(v.Pressed)
	p.Busy = read(v.Busy)
	p.Invalid = read(v.Invalid)
	if v.AccessibilityLevel != nil {
		p.Level = v.AccessibilityLevel()
	}
	if v.AccessibilityPosition != nil {
		p.Position = v.AccessibilityPosition()
	}
	p.DragFiles = nil
	if v.Desktop.DragFiles != nil {
		if files := v.Desktop.DragFiles(); len(files) > 0 {
			files = slices.Clone(files)
			p.DragFiles = &files
		}
	}
	p.DragValue = nil
	if v.Desktop.DragValue != nil {
		if val := v.Desktop.DragValue(); val.Type != "" {
			snapshot := driver.DragValue{Type: val.Type, Data: bytes.Clone(val.Data)}
			p.DragValue = &snapshot
		}
	}
	n.setProps(p)
	var part PartStates
	if v.PartStates != nil {
		part = v.PartStates()
	}
	t.partStates(n, part)
	t.restyled(n)
	t.restyleGroup(n)
}

// setText sets text n's parts from v, reading its functions once, and
// mounts its attachments under cx.
func (t *Tree) setText(cx *Scope, n *node, v Text) {
	t.setLabels(n, v.LabelFor, v.LabelledBy)
	base := v.Style
	if v.StyleFunc != nil {
		base = base.Merge(v.StyleFunc())
	}
	n.setBase(t, &base)
	t.setClasses(n, v.Class)
	n.setHandlers(handlers{press: v.OnPress, longPress: v.OnLongPress, layout: v.OnLayout})
	p := driver.ViewProps{Role: v.Role, Label: readText(v.Label, v.LabelFunc), Hint: readText(v.Hint, v.HintFunc), LiveRegion: liveRegion(v.Role, v.LiveRegion), TestID: readText(v.TestID, v.TestIDFunc),
		Selectable: v.Selectable, PointerEvents: v.PointerEvents}
	n.ownPointer = v.PointerEvents
	t.pointersMoved = t.pointerStyled
	if v.AccessibilityLevel != nil {
		p.Level = v.AccessibilityLevel()
	}
	if p.Role == RoleNone {
		p.Role = RoleText
	}
	n.setProps(p)
	setSelectionBlock(n, v.SelectionBlock, v.SelectionBlockFunc)
	t.setRef(n, v.Ref)
	tn := n.text
	if tn == nil {
		tn = &textNode{minWidth: -1}
		n.text = tn
	}
	content := v.Content
	if v.ContentFunc != nil {
		content = v.ContentFunc()
	}
	spans := v.Spans
	if v.SpansFunc != nil {
		spans = v.SpansFunc()
	}
	// Attachments are views of the text's, made again, as is the host of
	// its spans' tooltips.
	for _, c := range n.children {
		t.discard(c)
	}
	clear(n.children)
	n.children = n.children[:0]
	t.childrenChanged(n)
	if tip := tn.spanTip(); tip != nil {
		tip.cx.Dispose()
		tn.mouse.tip = nil
	}
	clear(tn.spans)
	tn.spans, tn.attachments = tn.spans[:0], 0
	for _, sp := range spans {
		style := sp.Style
		if sp.StyleFunc != nil {
			style = style.Merge(sp.StyleFunc())
		}
		if sp.Attachment != nil {
			w := t.newNode(driver.KindView, n, cx)
			w.ownExtra().attach = &attachNode{}
			outOfFlow(w)
			w.setBase(t, &style)
			t.setClasses(w, sp.Class)
			t.restyle(w)
			t.mount(cx, w, sp.Attachment)
			copied := sp.Content
			if sp.ContentFunc != nil {
				copied = sp.ContentFunc()
			}
			tn.spans = append(tn.spans, spanNode{content: copied, copyItem: driver.CloneClipboardItem(sp.CopyItem), attach: w})
			tn.attachments++
			t.hasAttachments = true
			continue
		}
		s := sp.Content
		if sp.ContentFunc != nil {
			s = sp.ContentFunc()
		}
		style, cls := t.spanStyle(n, sp.Class, style)
		tn.spans = append(tn.spans, textSpan(sp, s, style, cls))
		t.listenForSpan(cx, n, &tn.spans[len(tn.spans)-1])
	}
	tn.content, tn.maxLines, tn.ellipsize = content, v.MaxLines, v.EllipsizeMode
	tn.noScale, tn.maxScale = v.NoFontScaling, v.MaxFontSizeMultiplier
	if scale := max(v.MinimumFontScale, 0.1); tn.fit != v.AdjustsFontSizeToFit || tn.minScale != scale {
		tn.fit, tn.minScale = v.AdjustsFontSizeToFit, scale
		tn.dropTextLayout()
		tn.resent = true
	}
	tn.lines = v.OnTextLayout
	tn.selectable = v.Selectable
	tn.stale = true
	t.followSpanClasses(n)
	t.restyled(n)
}

// setScroll sets scroll view n's parts from v, reading its functions
// once.
func (t *Tree) setScroll(n *node, v Scroll) {
	base := v.Style
	if v.NoShrink {
		base = Style{FlexShrink: NoShrink}.Merge(base)
	}
	if v.StyleFunc != nil {
		base = base.Merge(v.StyleFunc())
	}
	n.setBase(t, &base)
	t.setClasses(n, v.Class)
	h := handlers{layout: v.OnLayout}
	if on := v.OnScroll; on != nil {
		h.scroll = func(p Point) { on(n.scrollEvent(p)) }
	}
	n.setHandlers(h)
	n.setProps(driver.ViewProps{Role: v.Role, Label: readText(v.Label, v.LabelFunc), TestID: v.TestID})
	t.setRef(n, v.Ref)
	t.rebind(n, boundValues{scroll: v.OffsetValues, pull: v.PullValue})
	sc := n.scroll
	sc.config.Horizontal = v.Horizontal
	sc.hideIndicator, sc.ownBar = v.HideIndicator, v.Bar
	sc.config.HideIndicator = v.HideIndicator || sc.config.HideIndicator && sc.barHost != nil
	t.refreshBar(n)
	sc.effects = v.EdgeEffects
	behavior := v.Behavior
	if v.BehaviorFunc != nil {
		behavior = v.BehaviorFunc()
	}
	zoom := v.ZoomScale
	if v.ZoomScaleFunc != nil {
		zoom = v.ZoomScaleFunc()
	}
	// ContentOffset is where it starts: props an element receives one at
	// a time before it shows may bring it after the first.
	offset := v.ContentOffset
	if n.created || offset == sc.start {
		offset = Point{}
	} else {
		sc.start = offset
	}
	t.bindScrollSpec(nil, n, scrollSpec{behavior: behavior, offset: offset, onRefresh: v.OnRefresh,
		onScroll: v.OnScroll, throttle: v.ScrollEventThrottle, onDragStart: v.OnScrollDragStart, onDragEnd: v.OnScrollDragEnd,
		onMomentum: v.OnMomentumStart, onMomentumEnd: v.OnMomentumEnd, onScrollEnd: v.OnScrollEnd, minZoom: v.MinZoomScale,
		maxZoom: v.MaxZoomScale, zoom: zoom, noBouncesZoom: v.NoBouncesZoom, noPinch: v.NoPinchZoom,
		centerContent: v.CenterContent})
	sc.config.Refreshing = read(v.Refreshing)
	t.restyled(n)
}

// setInput sets text field n's parts from v, reading its functions once:
// a Value makes it controlled, following the value of the last Set.
func (t *Tree) setInput(n *node, v Input) {
	t.setLabels(n, nil, v.LabelledBy)
	base := v.Style
	if v.StyleFunc != nil {
		base = base.Merge(v.StyleFunc())
	}
	n.setBase(t, &base)
	t.setClasses(n, v.Class)
	focus, blur := t.inputSourced(v)
	n.setHandlers(handlers{change: v.OnChange, submit: v.OnSubmit, layout: v.OnLayout, action: v.OnAccessibilityAction, focus: focus, blur: blur})
	p := driver.ViewProps{Role: cmpOr(v.Role, RoleTextField), Label: v.Label, Description: v.AccessibilityDescription,
		TestID: v.TestID, Invalid: read(v.Invalid)}
	if v.LabelFunc != nil {
		p.Label = v.LabelFunc()
	}
	if v.AccessibilityDescriptionFunc != nil {
		p.Description = v.AccessibilityDescriptionFunc()
	}
	if v.AccessibilityValue != nil {
		p.Value = v.AccessibilityValue()
	}
	if v.Expanded != nil {
		p.Expandable, p.Expanded = true, v.Expanded()
	}
	n.setProps(p)
	t.bindAccessibility(nil, n, a11y{actions: v.AccessibilityActions, actionsFunc: v.AccessibilityActionsFunc})
	t.setRef(n, v.Ref)
	in := n.input
	if in == nil {
		in = &inputNode{}
		n.ownExtra().input = in
		t.bindInputTheme(n.owner, n)
	}
	if !n.created {
		// Props an element receives one at a time before it shows may
		// bring these after the first.
		in.value, in.autoFocus = v.DefaultValue, v.AutoFocus
	}
	in.accessory = v.InputAccessoryViewID
	if was := in.suggest; was != nil && was != v.Suggest {
		was.unbind(n)
	}
	in.suggest = v.Suggest
	if in.suggest != nil {
		in.suggest.bind(t, n)
	}
	in.noScale, in.maxScale = v.NoFontScaling, v.MaxFontSizeMultiplier
	in.selection, in.keyPress, in.composition = v.OnSelectionChange, v.OnKeyPress, v.OnCompositionChange
	in.contentSize, in.caret, in.paste, in.editAction, in.textCommand, in.caretDrag = v.OnContentSizeChange, v.OnCaretMove, v.OnPaste, v.OnEditAction, v.OnTextCommand, v.OnCaretDrag
	if in.suggest != nil {
		if in.selection == nil {
			in.selection = func(TextRange) {}
		}
		if in.caret == nil {
			in.caret = func(CaretEvent) {}
		}
		if in.composition == nil {
			in.composition = func(Composition) {}
		}
	}
	placeholder := v.Placeholder
	if v.PlaceholderFunc != nil {
		placeholder = v.PlaceholderFunc()
	}
	readonly, keyboardType := v.Readonly, v.KeyboardType
	if v.ReadonlyFunc != nil {
		readonly = v.ReadonlyFunc()
	}
	if v.KeyboardTypeFunc != nil {
		keyboardType = v.KeyboardTypeFunc()
	}
	in.ownBar, in.hideIndicator, in.onScroll = v.Bar, v.HideIndicator, v.OnScroll
	hideIndicator := v.Multiline && (v.HideIndicator || in.config.HideIndicator && in.barHost != nil)
	in.config = driver.InputConfig{Placeholder: placeholder, Masked: v.Masked, Readonly: readonly,
		KeyboardType: keyboardType, Multiline: v.Multiline, MaxLength: max(v.MaxLength, 0),
		SubmitBehavior: v.SubmitBehavior, ReturnKey: v.ReturnKeyType, AutoCapitalize: v.AutoCapitalize,
		NoAutoCorrect: v.NoAutoCorrect, AutoComplete: v.AutoComplete, KeyboardAppearance: v.IOS.KeyboardAppearance,
		HideCaret: v.HideCaret, HideIndicator: hideIndicator, PasteBehavior: v.PasteBehavior, Disabled: read(v.Disabled),
		ReportTextCommands: v.OnTextCommand != nil, ReportCaretDrag: v.OnCaretDrag != nil}
	if v.CompositionBox != nil {
		in.config.CompositionBox = v.CompositionBox()
	}
	t.refreshBar(n)
	in.valueFn = nil
	if v.Value != nil {
		value := v.Value()
		in.valueFn = func() string { return value }
		in.value = value
	}
	if in.suggest != nil {
		in.suggest.sync(in.value)
	}
	t.markResolve(n) // a multiline field measures its value
	t.restyled(n)
}

// setImage sets image n's parts from v, reading its functions once.
func (t *Tree) setImage(n *node, v Image) {
	base := v.Style
	if v.StyleFunc != nil {
		base = base.Merge(v.StyleFunc())
	}
	n.setBase(t, &base)
	t.setClasses(n, v.Class)
	t.setRef(n, v.Ref)
	n.setHandlers(handlers{press: v.OnPress, layout: v.OnLayout, loadStart: v.OnLoadStart, loadEnd: v.OnLoadEnd,
		progress: v.OnProgress, load: v.OnLoad, loadError: v.OnError})
	n.setProps(driver.ViewProps{Role: RoleImage, Label: readText(v.Label, v.LabelFunc), TestID: readText(v.TestID, v.TestIDFunc), ElementsHidden: v.ElementsHidden})
	src := v.Source
	if v.SourceFunc != nil {
		src = v.SourceFunc()
	}
	still := v.Still
	if v.StillFunc != nil {
		still = v.StillFunc()
	}
	if n.image == nil {
		n.ownExtra().image = &imageNode{}
	}
	if naturalOf(src) != naturalOf(n.image.config.Source) {
		t.markLayout(n)
	}
	n.image.config = driver.ImageConfig{Source: src, Placeholder: v.Placeholder, ResizeMode: v.ResizeMode,
		Sampling: v.Sampling, BlurRadius: v.BlurRadius, FadeDuration: v.FadeDuration, MaxPixels: v.MaxPixels, Still: still, HitTestAlpha: alphaThreshold(v.HitTestAlpha)}
	t.restyled(n)
}

// restyled merges n's style again after its parts changed and marks
// what follows from it.
func (t *Tree) restyled(n *node) {
	t.queueRelations(n)
	t.followEnvTerms(n)
	if t.restyle(n) {
		t.markLayout(n)
	}
	t.syncPosition(n)
	t.mark(n)
}

// followEnvTerms reads, tracked, the env() terms of element n's style,
// as bindStyle does for a Node's: once one uses them, an effect of its
// owner reads them again as they change.
func (t *Tree) followEnvTerms(n *node) {
	if n.envBound {
		t.readEnv(n.owner, n, n.base)
		return
	}
	if sa, kb := n.base.envUses(); !sa && !kb {
		if n.nodeExtra != &zeroExtra {
			n.nodeExtra.env = nil
		}
		return
	}
	n.envBound = true
	first := true
	t.within(n.owner, func() {
		n.owner.renderEffect(func() {
			t.readEnv(n.owner, n, n.base)
			if first {
				first = false
				return
			}
			if t.restyle(n) {
				t.markLayout(n)
			}
		})
	})
}

func read(fn func() bool) bool { return fn != nil && fn() }

func readText(value string, fn func() string) string {
	if fn != nil {
		return fn()
	}
	return value
}

// RenderEffect runs fn now and again, before the app's effects, whenever
// what it read changes, as element bindings do: an external renderer's
// bindings (NSH's render effects).
func (cx *Scope) RenderEffect(fn func()) { cx.renderEffect(fn) }

// Run runs fn untracked with cx owning what it creates, whichever owner
// runs now, as Solid's runWithOwner: an external renderer's roots and
// rows (NSH's with_root). A panic goes to the nearest Catch above cx.
func (cx *Scope) Run(fn func()) { cx.rt.run(cx, fn) }
