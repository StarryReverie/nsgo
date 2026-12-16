package core

import (
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// Node is what a tree is made of: a host element (View, Text, Input,
// Scroll), a region (Group, Dynamic, Show, Each, Catch) or a component.
//
// A component is any type whose Render returns its nodes; its fields are
// its props. Render runs once, under a scope of the component's own, and
// signals keep what it returned up to date. Host elements and regions
// return themselves.
type Node interface {
	Render(cx *Scope) Node
}

// Func is a component written as a function.
type Func func(cx *Scope) Node

// Render implements Node.
func (f Func) Render(cx *Scope) Node { return f(cx) }

// Group is several nodes in a row, laid out as children of the parent.
type Group []Node

// Render implements Node.
func (g Group) Render(*Scope) Node { return g }

// View is a container. Its look is its style; it has none of its own.
type View struct {
	// Class is Tailwind CSS classes ("flex-row gap-4 p-4 bg-white
	// dark:bg-zinc-900"), meaning what they mean in Tailwind CSS 4, under
	// Style; an unknown class is logged once.
	Class     string
	ClassFunc func() string
	Style     Style
	StyleFunc func() Style
	Children  []Node

	// OnPress runs on a completed press: tap, click or accessibility
	// action. Pressable views capture presses on their descendants.
	OnPress     func(PressEvent)
	OnLongPress func(PressEvent)
	OnPressDown func(PressEvent)
	OnPressUp   func(PressEvent)
	// OnMouseEnter and OnMouseLeave follow the mouse over the view or a
	// view inside it, as the DOM's events do, OnMouseLeave saying where it
	// was last. OnMouseMove hears it move there, with or without a button
	// down (PressedButton), and a modifier key change while it rests
	// there with none down. Touches never hover.
	OnMouseEnter func(MouseEvent)
	OnMouseLeave func(MouseEvent)
	OnMouseMove  func(MouseEvent)
	// OnMouseDown hears any mouse button (left, right, middle, back or
	// forward) going down over the view on desktops and the web. Unlike
	// OnPress, it does not turn the view into a keyboard focus stop.
	OnMouseDown func(MouseButtonEvent)
	// OnMouseUp hears a mouse button coming up after going down on the
	// view (or released over it), including when a held button is cleared
	// because the window lost focus (Clicks is 0 then). It reports where
	// OnMouseDown does.
	OnMouseUp func(MouseButtonEvent)
	// OnPointerDelta hears relative movement to the right and down while
	// the view holds a pointer lock (Ref.LockPointer).
	OnPointerDelta func(dx, dy float64)
	// OnPointerUnlock runs when the pointer lock this view holds ends without
	// the app calling the function returned by Ref.LockPointer: Escape, focus
	// loss, a refused request, or the view becoming hidden or detached.
	OnPointerUnlock func()
	// OnContextMenu receives a secondary click in the view.
	OnContextMenu func(ContextMenuEvent)
	// OnTouch hears the fingers on the surface while one that went down
	// on the view or inside it is down, from the innermost view out, after
	// OnTouchCapture from the outermost in, as the DOM's events capture
	// and bubble; TouchEvent.StopPropagation ends the round. Responder
	// makes the view take part in the touch responder.
	OnTouch        func(TouchEvent)
	OnTouchCapture func(TouchEvent)
	Responder      *Responder
	// NoFocus keeps a view that takes presses out of the keyboard focus's Tab stops on desktops and the web: a backdrop that closes a popover, rows a list moves through with the arrow keys.
	NoFocus bool
	// NoScrollAnchor opts a view (and its subtree) out of being chosen as
	// the anchor by an ancestor Scroll with AnchorContent, mirroring CSS
	// overflow-anchor: none: a top loading header or virtual-list spacer.
	NoScrollAnchor bool
	// Focusable, when set, says whether the view is a Tab stop on desktops and the web, over NoFocus and whether it takes presses, following what it reads: a chart in a pressable card takes keys while focused without taking presses of its own, and a group of radios keeps one of them a stop. Return and Space press a stop only when it takes presses.
	Focusable func() bool
	// Follow names the view whose frame this absolutely positioned view
	// follows, nil for none: along its parent's main axis it spans that
	// view's frame, a view inside its parent, inside its own margins on
	// that axis, and across it its own layout stands, as a tab list's
	// indicator does. The core places it, so a layout that moves the
	// other view moves it in the same batch, and FollowTransition runs
	// when it moves to another view.
	Follow           func() *Ref
	FollowTransition *LayoutTransition
	// ScrollTarget, when set, names the scroll view that scrolls over this
	// view go to: a desktop's wheel and touchpad over the view go to it, and a
	// drag on Android that starts on the view and goes along the target's
	// axis drags it. On iOS, vertical drags move vertical targets with bounce
	// and glide. Views inside that take the drag keep it. The function is
	// reactive, so it may name the scroll view shown now.
	ScrollTarget func() *Ref
	// MatchID makes the view one with a view of the same ID that the
	// commit inserting it removes, as SwiftUI's matchedGeometryEffect and
	// Motion's layoutId: under Scope.AnimateLayout's Update, it moves and
	// resizes from the frame the removed view showed, which leaves at
	// once, rather than appearing with Create. A thumbnail and the page
	// it opens into share one, so the picture travels between them.
	MatchID string
	// OnFocus and OnBlur follow the keyboard focus to and from a view that takes presses or is Focusable, on desktops and the web; a click presses without focusing. A focused view that leaves the tree hears OnBlur once, after the commit that removed it, or before the next view's OnFocus when the platform reports that first.
	OnFocus func()
	OnBlur  func()
	// OnKeyDown hears each hardware key going down while the view itself has
	// the keyboard focus, a modifier pressed alone included. Returning true
	// consumes the key before bindings and the view's own Return and Space.
	// Answer promptly: desktops and iOS/tvOS wait at most two seconds before
	// continuing without the answer. Global shortcuts (desktop.RegisterHotKey)
	// and keys the browser keeps never reach the app. On iPhone, iPad and
	// Android, use Ref.Focus to give the view the keyboard focus.
	OnKeyDown func(KeyEvent) bool
	// OnKeyUp hears a key coming up that went down while the view itself had the keyboard focus, as OnKeyDown hears it, whether or not OnKeyDown consumed the down and wherever the focus has gone since; a key still held as the window loses the focus comes up then. Its Modifiers are the keys still held, a modifier released alone not among them, and Repeat is false. It reports where OnKeyDown does.
	OnKeyUp func(KeyEvent)
	// OnFocusIn and OnFocusOut hear the keyboard focus come to the view or a view inside it from elsewhere, and leave them: a move inside the view is neither, as CSS's :focus-within sees it. A view that stays hears OnFocusOut as the focused view inside it leaves the tree.
	OnFocusIn, OnFocusOut func()
	// PointerEvents says which of the view and its children take
	// touches and the pointer.
	PointerEvents PointerEvents
	// HitSlop extends where the view takes touches beyond its bounds.
	HitSlop Edges
	// HitSlopFunc is HitSlop following what it reads.
	HitSlopFunc func() Edges
	// DelayLongPress is how long a press is held to be a long press; 0
	// is 500 ms.
	DelayLongPress time.Duration
	// OnLayout receives the view's frame after each layout that moves or
	// sizes it.
	OnLayout func(Bounds)
	// OnTransitionEnd runs once a change to the view's style or classes
	// has had its transition's time: its new style's Transition.Delay and
	// Duration after the commit that sends it, at once without a duration
	// or while the user asks for reduced motion. A later change starts it
	// over. The core times it, so it runs whether or not anything moved.
	OnTransitionEnd func()

	// OnPan follows a drag on the view, once PanActivation activates it;
	// an active pan takes the touch from presses and scroll views.
	OnPan         func(PanEvent)
	PanActivation PanActivation
	// PanScrollHandoff lets a vertical pan share a drag with the scroll
	// view inside the view where it starts, on iOS and Android, as a bottom
	// sheet's does: the drag scrolls it back to its top first, and only what
	// goes on past that moves the pan. Other platforms leave the drag to the
	// scroll view.
	PanScrollHandoff bool
	// OnPinch follows a two-finger pinch (a trackpad's on desktops);
	// OnRotation a two-finger rotation.
	OnPinch    func(GestureEvent)
	OnRotation func(GestureEvent)
	// OnWheel takes the mouse wheel's turns and touchpads' scrolls over
	// the view, before the scroll views around it, for what pans and
	// zooms itself, such as a canvas; content that scrolls takes a
	// Scroll. A scroll view inside the view takes its own first. Turns
	// with Control held stay pinches where the platform makes them one.
	OnWheel func(WheelEvent)
	// PanValues are animated values a drag on the view moves on the
	// platform's main thread, by its translation from where they were as
	// it began, with no engine work per move. They need no OnPan.
	PanValues AnimatedXY
	// PinchValue is scaled by pinches on the view, and RotationValue turned
	// by rotations, in radians, on the main thread as PanValues are: from
	// where they were as the gesture began. They need no OnPinch or
	// OnRotation.
	PinchValue    *AnimatedValue
	RotationValue *AnimatedValue
	// OnFileDrop receives the URLs of files dropped on the view from another app, on desktops and the web: file: URLs on desktops, and on the web, which hides paths, blob: URLs with each file's name as the fragment; FileFromURL opens either. OnFileDragEnter and OnFileDragLeave follow them while they are dragged over it. The innermost view with OnFileDrop under the pointer takes them, unless it is Disabled.
	OnFileDrop      func(uris []string)
	OnFileDragEnter func()
	OnFileDragLeave func()
	// IOS, Android and Desktop hold the props only iOS, Android or the
	// desktops have; other platforms ignore them.
	IOS     IOSViewProps
	Android AndroidViewProps
	Desktop DesktopViewProps
	// Web holds the document semantics only the web backend has.
	Web WebViewProps
	// EdgeBar, when its Scroll is set, makes the view a bar over that
	// scroll view's side, which the scroll view's edge effect sets apart
	// from the content scrolling under it (Scroll.EdgeEffects).
	EdgeBar EdgeBar
	// Selectable makes the texts inside select together, as a web page's
	// do: one selection runs from a place in one text to a place in
	// another, across views. On desktops it is made by dragging, a double
	// click (a word) or a triple click (a whole text), and extended by
	// Shift-clicks; on touch screens by a long press. Cmd or Ctrl+A
	// selects the view's texts, Cmd or Ctrl+C copies and Escape clears.
	// Texts with SelectableOff stay out, and a selectable view inside
	// another is part of the outer one. The highlight is each text's
	// SelectionColor.
	Selectable bool
	// OnTextSelection, with Selectable, receives the selection as the user moves it: its plain text, Markdown, HTML and the box of the texts it touches, in the view; empty strings and no Size when it clears. Its Ranges, where the platform reports them, hold what each text has selected: a text's Ref and the UTF-16 offsets of its content, for telling texts of the same content apart.
	OnTextSelection func(TextSelection)
	// SelectionActions and SelectionActionsFunc, with Selectable, add custom actions to the native selection menu, on iOS, iPadOS and macOS only: after Copy and Select All in the edit menu, and at the end of the secondary-click menu. OnSelectionAction receives the chosen action's Name, while OnTextSelection's last report holds what is selected.
	SelectionActions     []SelectionAction
	SelectionActionsFunc func() []SelectionAction
	OnSelectionAction    func(name string)
	// SelectionBlock and SelectionBlockFunc describe this view's semantic block role for serializing a TextSelection to Markdown and HTML; base/textview sets them on container blocks.
	SelectionBlock     *SelectionBlock
	SelectionBlockFunc func() *SelectionBlock

	Ref *Ref
	// Disabled stops presses and is reported to assistive technology.
	Disabled func() bool
	Selected func() bool
	// MultiSelectable tells assistive technology that this grid, listbox or tree permits more than one selected item.
	MultiSelectable bool
	// SelectionItem says this view is an item in a selectable collection, independently of whether Selected is true.
	SelectionItem func() bool
	Checked       func() bool
	// Indeterminate is neither checked nor unchecked, as a "select all"
	// over a partial selection.
	Indeterminate func() bool
	// PartStates styles the view in the states it returns without
	// reporting them, as a part of a control in them: a checkbox's
	// indicator follows the checkbox. Assistive technology hears the
	// states from the control alone.
	PartStates func() PartStates
	// Pressed is a toggle that is on, for screen readers and pressed
	// styles; Busy an element still loading.
	Pressed, Busy func() bool
	// ShowsExpanded shows the view's Expanded state to the views it holds
	// directly, for their styles, as a popup's trigger does to the app's
	// content; screen readers hear this view alone.
	ShowsExpanded bool
	// Expanded makes the element expandable, as a disclosure or a menu
	// button, and expanded while it returns true.
	Expanded func() bool
	// Expandable, with Expanded, says whether the element expands at all,
	// as a tree's row that may be a folder or a leaf.
	Expandable func() bool
	Role       Role
	// AccessibilityLevel is the element's level for assistive technology,
	// from 1: a heading's among the page's, a tree item's depth.
	AccessibilityLevel func() int
	// AccessibilityPosition is where the element is among the rows or
	// items around it, as a virtualized list's rows say what is not
	// rendered: a row's index and its table's row count, an item's place
	// among its siblings and their number.
	AccessibilityPosition func() AccessibilityPosition
	// Label is what assistive technology reads.
	Label     string
	LabelFunc func() string
	// LabelFor makes this view a visible label for the referenced control: pressing it focuses the control and runs its press action. The label follows the control's Disabled and Invalid states. References must be mounted in the same tree and confinement scope.
	LabelFor *Ref
	// LabelledBy names the view from these visible elements, in order, ahead of Label. Without it or Label, LabelFor labels name a control in tree order. Missing, hidden, repeated and cyclic references are ignored. LabelledBy alone does not forward presses.
	LabelledBy []*Ref
	// DescribedBy describes the view by the text of these visible elements, in order, over AccessibilityDescription, as LabelledBy names it.
	DescribedBy []*Ref
	// Hint says what activating the element does, read after its label.
	Hint     string
	HintFunc func() string
	// AccessibilityDescription says more about the element, read after
	// its label and before Hint, as ARIA's aria-description: a dialog's
	// message, what a field expects.
	AccessibilityDescription     string
	AccessibilityDescriptionFunc func() string
	// Invalid marks a field or control whose content or value the app rejected, for screen readers and the aria-invalid: styles (ARIA's aria-invalid).
	Invalid func() bool
	// AccessibilityValue is a range's or a textual element's value, as
	// a slider's or a progress bar's.
	AccessibilityValue func() AccessibilityValue
	// AccessibilityActions are the actions assistive technology offers
	// on the element: the standard ones (ActionActivate, ActionIncrement,
	// ...) through the screen reader's own gestures, others in its
	// actions menu. OnAccessibilityAction receives their names.
	AccessibilityActions     []AccessibilityAction
	AccessibilityActionsFunc func() []AccessibilityAction
	OnAccessibilityAction    func(name string)
	// Accessible makes the view one element: its descendants are not
	// exposed separately, and without a label it reads their text.
	Accessible                bool
	ImportantForAccessibility Importance
	// AccessibilityElementsHidden hides the view and its subtree from
	// assistive technology while it returns true, as content behind a
	// drawer.
	AccessibilityElementsHidden func() bool
	// LiveRegion has screen readers announce changes of the label and text inside the view; a RoleStatus view is a polite one when 0, and reads its whole text.
	LiveRegion LiveRegion
	// Tooltip shows above the view, 4 points away, once the pointer has
	// rested on it for half a second on desktops, until the pointer leaves
	// or presses; it never takes the pointer. The keyboard moving the
	// focus onto the view or into it shows it at once, in every idiom,
	// until the focus leaves or Escape is pressed; a press that focuses
	// it leaves it to the pointer. Touch screens show none otherwise. A
	// HintTooltip (base.Tooltip) decides itself when and where it shows.
	Tooltip    Node
	TestID     string
	TestIDFunc func() string
}

// A HintTooltip is a View's Tooltip that decides itself when it shows,
// as base.Tooltip does: Hint mounts it against the view anchor names,
// and change tells it what the pointer and the keyboard's focus did.
type HintTooltip interface {
	Node
	Hint(cx *Scope, anchor *Ref) (tip Node, change func(HintChange))
}

// HintChange is what happened to a tooltip's view.
type HintChange uint8

const (
	// HintHover is the pointer coming onto the view.
	HintHover HintChange = iota + 1
	// HintLeave is the pointer leaving it or pressing it.
	HintLeave
	// HintFocus is the keyboard moving the focus onto it or into it.
	HintFocus
	// HintBlur is that focus leaving it.
	HintBlur
)

// Render implements Node.
func (v View) Render(*Scope) Node { return v }

func (v View) mountIn(t *Tree, cx *Scope, parent *node) { t.mountView(cx, parent, v) }

// PartStates are the states a part of a control is styled in: its Style's Checked, Indeterminate, Selected, Disabled and Invalid merge in while they hold.
type PartStates struct {
	Checked, Indeterminate, Selected, Disabled bool
	// Invalid applies aria-invalid styles without reporting a separate accessible state.
	Invalid bool
	// Focused styles the part as focused while the keyboard is on the
	// control around it: a tree's row, a code input's cell.
	Focused bool
	// Data are the data-* attributes the part shows, without their
	// prefix, as a calendar's day shows range-start: its data-*: classes
	// and data styles read them, and those of views inside it when it is
	// a group.
	Data []string
}

// Text is a run of text the engine lays out and the platform draws.
type Text struct {
	// Class is Tailwind CSS classes, as View's.
	Class       string
	ClassFunc   func() string
	Content     string
	ContentFunc func() string
	Style       Style
	StyleFunc   func() Style
	// MaxLines limits the lines shown, cutting the rest as EllipsizeMode
	// says: an ellipsis at the last line's end by default.
	MaxLines      int
	EllipsizeMode EllipsizeMode
	// NoFontScaling keeps the text's sizes whatever the user's text size
	// setting; MaxFontSizeMultiplier, when 1 or more, caps the setting's
	// multiplier for it.
	NoFontScaling         bool
	MaxFontSizeMultiplier float32
	// AdjustsFontSizeToFit shrinks the text's fonts, line heights and letter spacing, and font-relative attachments such as Canvas.Em, down to MinimumFontScale of them (at least 0.1), until it fits its box and MaxLines.
	AdjustsFontSizeToFit bool
	MinimumFontScale     float32
	// Spans, when set, are the text: runs in order, each styled over the
	// Text's style. A span with OnPress is a link; a press on another
	// span is the Text's OnPress.
	Spans []Span
	// SpansFunc's spans are the text again whenever what it reads changes, as a code editor's rows recolor as their highlighting comes: runs of text with their classes, styles and presses, and attachments.
	SpansFunc func() []Span
	// Selectable lets the user select and copy the text; the highlight is
	// the style's SelectionColor.
	Selectable Selectable
	// SelectionBlock and SelectionBlockFunc describe this text's semantic block and inline structure for serializing a TextSelection to Markdown and HTML; base/textview sets them on its texts.
	SelectionBlock     *SelectionBlock
	SelectionBlockFunc func() *SelectionBlock
	// PointerEvents says whether the text takes the pointer, as View's.
	PointerEvents PointerEvents

	OnPress func(PressEvent)
	// OnLongPress runs when the text is held, after DelayLongPress's
	// 500 ms.
	OnLongPress func(PressEvent)
	OnLayout    func(Bounds)
	// OnTextLayout receives the text's lines each time it is laid out
	// anew, after the commit.
	OnTextLayout func(lines []TextLine)
	Ref          *Ref
	Role         Role
	// AccessibilityLevel is a heading's level, from 1, as a View's.
	AccessibilityLevel func() int
	// Label replaces the text for assistive technology.
	Label     string
	LabelFunc func() string
	// LabelFor and LabelledBy are a View's label associations.
	LabelFor   *Ref
	LabelledBy []*Ref
	Hint       string
	HintFunc   func() string
	// LiveRegion has screen readers announce the text as it changes; a RoleStatus text is a polite one when 0.
	LiveRegion LiveRegion
	TestID     string
	TestIDFunc func() string
}

// Render implements Node.
func (t Text) Render(*Scope) Node { return t }

func (x Text) mountIn(t *Tree, cx *Scope, parent *node) { t.mountText(cx, parent, x) }

// Span is a run of a Text with a style of its own.
type Span struct {
	// Class is Tailwind CSS classes under Style, as View's, except that a span has no siblings: peer-* variants are logged and ignored.
	Class       string
	Content     string
	ContentFunc func() string
	// Style's text fields merge over the Text's. Background and CornerRadius draw a box behind the span's characters on each line, and BackgroundInsetTop and BackgroundInsetBottom inset that box vertically. Cursor overrides the containing Text's cursor over these characters when it is not Auto. Opacity fades the span's characters, their decorations and background, as a reply's new words fade in, without laying the text out again. Hover merges over the rest while the mouse is on the span's characters, on whichever of its lines.
	Style     Style
	StyleFunc func() Style
	// OnPress and OnLongPress take the presses on the span's characters,
	// over the Text's.
	OnPress     func(PressEvent)
	OnLongPress func(PressEvent)
	// OnMouseEnter and OnMouseLeave follow the mouse onto the span's
	// characters and off them, as one run across its lines.
	OnMouseEnter, OnMouseLeave func(MouseEvent)
	// Tooltip shows above the line of the span under the mouse, as a
	// View's Tooltip does for the pointer: once it has rested on the
	// span's characters for half a second on desktops, until it leaves
	// them or presses.
	Tooltip Node
	// Attachment, when set, is a view in the text's lines in place of Content: laid out at its content size, it wraps with the words around it and takes its own presses. Style is then its view's style, and Style.VerticalAlign places it in its line, else the VerticalAlign of the one view Attachment makes; aligned to the baseline, the first text line inside the view supplies its baseline, and an Em canvas puts its own baseline on the line's (Canvas.Em). Content is then what copying text takes in its place, as a formula copies as its TeX, and without it a copy leaves the attachment out; screen readers read the attachment's labels instead. When a Text's SpansFunc runs again, each attachment the new spans hold again, with the same Class and Style, keeps its view, whatever text lies around it and wherever it moves among the others; only the new ones are made, and those the spans no longer hold go. An attachment is the same as the same pointer, or as an equal value of a type that compares; a Func, or a struct holding a func or a slice, as View does, is never the same, so a SpansFunc that should keep such an attachment's view gives a pointer to it, made once.
	Attachment Node
	// CopyItem supplies extra clipboard representations (such as application/mathml+xml and text/x-tex) when a selection copies this single attachment; Content still supplies its plain text.
	CopyItem *ClipboardItem
}

// Input is the platform's text field, a single line unless Multiline:
// the core's part of base.Input, which apps use. With Value it is
// controlled: the app updates the value in OnChange.
// Its style's PlaceholderColor colors the placeholder and SelectionColor
// the caret and the selection.
type Input struct {
	// Class is Tailwind CSS classes, as View's.
	Class        string
	Value        func() string
	DefaultValue string
	Placeholder  string
	// PlaceholderFunc replaces Placeholder and may change.
	PlaceholderFunc func() string
	// Masked hides the characters, for passwords.
	Masked       bool
	Readonly     bool
	Disabled     func() bool
	KeyboardType KeyboardType
	// AutoFocus focuses the field as it mounts; under a confined owner, only as Scope.Confine allows.
	AutoFocus bool
	// Multiline wraps the text in lines and grows with them unless its
	// style sizes it; Return inserts a line break unless SubmitBehavior
	// says else.
	Multiline bool
	// HideIndicator hides a multiline field's native scroll bar.
	HideIndicator bool
	// Bar draws a multiline field's scroll bar in place of the platform's indicator, over the app's (Scope.SetScrollbars).
	Bar ScrollbarMaker
	// MaxLength caps the text the user enters, in UTF-16 units; 0 sets
	// no cap.
	MaxLength int
	// ReturnKeyType labels the software keyboard's return key.
	ReturnKeyType  ReturnKeyType
	SubmitBehavior SubmitBehavior
	AutoCapitalize AutoCapitalize
	// NoAutoCorrect turns the system's autocorrection off.
	NoAutoCorrect bool
	// AutoComplete says what the field holds, for the system's autofill.
	AutoComplete AutoComplete
	// InputSource is the keyboard input source to select each time the
	// field takes the focus, as Scope.SelectInputSource names it
	// ("com.apple.keylayout.ABC" for Latin text on macOS), restored as it
	// loses the focus unless the user chose another meanwhile or
	// KeepInputSource. A source that is not enabled changes nothing.
	InputSource     string
	KeepInputSource bool
	// IOS holds the props only iOS has.
	IOS IOSInputProps
	// HideCaret draws no caret.
	HideCaret bool
	// CompositionBox, when set, is where the app shows what an input method
	// composes in the field, in the field's points, as a field the app draws
	// over itself shows it at its own caret (base/terminal's at the
	// terminal's cursor). The input method's composition and candidate
	// windows go by it rather than by where the field lays the composition
	// out, so they stay put as the composition changes, as Windows Terminal
	// answers the input method with its cursor. Windows places them by it;
	// other platforms by the field's layout. A zero box is none.
	CompositionBox func() Bounds
	// SelectedRange, when set, selects its range whenever it changes.
	SelectedRange func() TextRange
	// InputAccessoryViewID names the InputAccessoryView shown above the
	// software keyboard while the field has focus.
	InputAccessoryViewID string
	// Suggest follows a trigger query in the field, such as a mention after "@", for a list beside it, base.SuggestList. What it accepts sets the field's text, through OnChange when Value controls it, and puts the caret after it; it needs no Ref.
	Suggest *Suggest
	// NoFontScaling and MaxFontSizeMultiplier limit the user's text size
	// setting for the field's text, as Text's do.
	NoFontScaling         bool
	MaxFontSizeMultiplier float32
	Style                 Style
	StyleFunc             func() Style

	OnChange func(text string)
	// OnSubmit runs on Return, as SubmitBehavior says.
	OnSubmit func(text string)
	// OnFocus and OnBlur follow the focus to and from the field; a focused field that leaves the tree hears OnBlur once, after the commit that removed it, or before the next view's OnFocus when the platform reports that first.
	OnFocus func()
	OnBlur  func()
	// OnSelectionChange receives the selection, or the caret, as the user
	// moves it.
	OnSelectionChange func(TextRange)
	// OnKeyPress receives each key the user types: the text it enters,
	// "Backspace" or "Enter".
	OnKeyPress func(key string)
	// OnCompositionChange follows an input method composing text: as the
	// composition starts and changes, and as it ends, after the OnChange
	// of the text it commits. While one lasts, the field holds a Value the
	// app sets and shows it when the composition ends, unless the user
	// edited the text since.
	OnCompositionChange func(Composition)
	// OnContentSizeChange receives the size of the value's text, wrapped
	// at the content width when Multiline, after a layout that changed
	// it. An empty field's is one empty line's.
	OnContentSizeChange func(Size)
	// OnCaretMove receives where the caret is while the input has the
	// focus, whenever it moves: with the selection, and when the text
	// scrolls or wraps again. Something that opens at the caret, such as
	// an @-mention's suggestions, anchors to its Page.
	OnCaretMove func(CaretEvent)
	// OnPaste receives what the user pastes, before the text it inserts
	// is reported; PasteBehavior PasteReport keeps the text out. Images
	// and files are never inserted, nor the text naming pasted files.
	OnPaste func(PasteEvent)
	// OnEditAction receives Cut, Copy or Select All chosen from the edit menu Ref.OpenEditMenu opened on the input; Paste runs OnPaste.
	OnEditAction func(EditAction)
	// OnTextCommand, set, takes the editing commands the platform's key bindings give the input, so the field no longer runs them on its own text: an editor that draws its own text, behind a hidden sink, runs them on its document instead. macOS and iOS report them, named by Cocoa's NSResponder selectors ("moveToBeginningOfParagraph:", "deleteToEndOfParagraph:", "yank:"): macOS from Control and Emacs keys and ~/Library/KeyBindings alike, iOS from a hardware keyboard's standard Control and Emacs keys; neither while an input method composes.
	OnTextCommand func(command string)
	// OnCaretDrag, set, takes a keyboard's caret control, as iOS's
	// trackpad on a held space bar, so the field no longer moves its own
	// selection: an editor that draws its own text, behind a hidden sink,
	// moves its caret through its own lines instead. It hears the drag
	// begin, move and end, with its offset from where it began; iOS
	// reports it, never while an input method composes.
	OnCaretDrag   func(CaretDrag)
	PasteBehavior PasteBehavior
	// OnScroll receives a multiline field's scroll offset as its text scrolls.
	OnScroll  func(ScrollEvent)
	OnLayout  func(Bounds)
	Ref       *Ref
	Label     string
	LabelFunc func() string
	// LabelledBy names the input from visible elements, as a View's.
	LabelledBy []*Ref
	// AccessibilityDescription and Invalid are a View's: what the field
	// expects, and that the app rejected its content.
	AccessibilityDescription     string
	AccessibilityDescriptionFunc func() string
	Invalid                      func() bool
	// Role is what it is for assistive technology, a text field when 0; RoleSearchField keeps it a text field that reads as a search field.
	Role Role
	// ReadonlyFunc and KeyboardTypeFunc are Readonly and KeyboardType
	// following what they read.
	ReadonlyFunc     func() bool
	KeyboardTypeFunc func() KeyboardType
	// AccessibilityValue, AccessibilityActions and OnAccessibilityAction
	// are as a View's, for a field that is a spin button.
	AccessibilityValue       func() AccessibilityValue
	AccessibilityActions     []AccessibilityAction
	AccessibilityActionsFunc func() []AccessibilityAction
	OnAccessibilityAction    func(name string)
	// Expanded is a View's, for a field that opens a list.
	Expanded func() bool
	TestID   string
}

// Render implements Node.
func (i Input) Render(*Scope) Node { return i }

func (i Input) mountIn(t *Tree, cx *Scope, parent *node) { t.mountInput(cx, parent, i) }

// Scroll scrolls its children, laid out as a column (or a row when Horizontal) as long as they need. Along its scroll axis, it and auto-sized wrappers around it shrink to fit their container unless their style sets FlexShrink: NoShrink; NoShrink is a shorthand for that on Scroll.
type Scroll struct {
	// Class is Tailwind CSS classes, as View's.
	Class      string
	Horizontal bool
	// NoShrink keeps the scroll view from shrinking below its requested size.
	NoShrink      bool
	HideIndicator bool
	// Bar draws its scroll bar in place of the platform's indicator, over
	// the app's (Scope.SetScrollbars).
	Bar ScrollbarMaker
	// Behavior is how it scrolls: paging, snapping, deceleration,
	// bounces, insets and the keyboard.
	Behavior     ScrollBehavior
	BehaviorFunc func() ScrollBehavior
	// ContentOffset is where it starts.
	ContentOffset Point
	// AnchorContent keeps what shows at the start of the viewport in place as content before it is added, removed or resized, as browsers' scroll anchoring does: after each layout it scrolls by as much as the first view showing moved, unless the app scrolled it to an offset or revealed a view in it (Ref.Reveal) in the same commit. It does not look inside a List or another scroll view, nor zoom.
	AnchorContent bool
	// EdgeEffects set the bars over its sides (View.EdgeBar) apart from
	// the content scrolling under them (EdgeEffect).
	EdgeEffects EdgeEffects
	Style       Style
	StyleFunc   func() Style
	Children    []Node
	// OnScroll receives where it is as it scrolls, at most once a turn,
	// and at most once per ScrollEventThrottle when that is set: then the
	// latest offset waits for the interval to pass.
	OnScroll            func(ScrollEvent)
	ScrollEventThrottle time.Duration
	// OnScrollDragStart and OnScrollDragEnd bracket the user dragging it
	// (its content or its scroll bar); OnMomentumStart and
	// OnMomentumEnd the glide or snap after. A glide a new drag catches
	// ends with OnMomentumEnd.
	OnScrollDragStart func(ScrollEvent)
	OnScrollDragEnd   func(ScrollEvent)
	OnMomentumStart   func(ScrollEvent)
	OnMomentumEnd     func(ScrollEvent)
	// OnScrollEnd hears it come to rest: a drag that set nothing in
	// motion ended, or a glide, a snap, an animated scroll or the wheel's
	// turns did.
	OnScrollEnd func(ScrollEvent)
	// OnRefresh makes it refreshable: pulling the content down past its
	// top calls it and shows the platform's spinner while Refreshing
	// returns true. Set Refreshing in OnRefresh, clear it when done.
	// Behavior.RefreshIndicator replaces the spinner with the app's own
	// indicator, which PullValue animates.
	OnRefresh  func()
	Refreshing func() bool
	// PullValue follows how far the content is pulled past its top on
	// the platform's main thread: 0 at rest, the indicator's room while
	// it refreshes. Draw an indicator of the app's own over the top of
	// the scroll view with styles bound to it.
	PullValue *AnimatedValue
	// MaxZoomScale above MinZoomScale (both 1 when 0) lets pinches zoom
	// the content, which then scrolls both ways. ZoomScale is the scale
	// it starts at, and ZoomScaleFunc zooms to its value when it
	// changes; the user's zoom stays otherwise. NoBouncesZoom stops
	// pinches at the limits, NoPinchZoom ignores them, and CenterContent
	// centers content smaller than the viewport.
	MinZoomScale  float32
	MaxZoomScale  float32
	ZoomScale     float32
	ZoomScaleFunc func() float32
	NoBouncesZoom bool
	NoPinchZoom   bool
	CenterContent bool
	// OffsetValues follow the offset on the platform's main thread, in
	// the same frame as it scrolls.
	OffsetValues AnimatedXY
	// VirtualRange, when Total exceeds the scroll view's content size,
	// places and sizes the scroll bar within [0, Total] at Origin + Offset
	// while the scroll view itself scrolls 1:1 over its own content.
	// Dragging the scroll bar reports the requested logical offset to
	// OnVirtualScroll.
	VirtualRange    func() ScrollRange
	OnVirtualScroll func(float64)
	OnLayout        func(Bounds)
	Ref             *Ref
	// Role and Label are what it is for assistive technology, as a list
	// box's, and Busy says it is still loading.
	Role      Role
	Label     string
	LabelFunc func() string
	Busy      func() bool
	TestID    string
}

// Render implements Node.
func (s Scroll) Render(*Scope) Node { return s }

func (s Scroll) mountIn(t *Tree, cx *Scope, parent *node) { t.mountScroll(cx, parent, s) }

// Ref refers to a mounted element: an overlay's anchor, focus, its bounds. Its zero value is ready to use; pass its address in an element's Ref field.
//
// Its focus, blur, scroll, zoom and reveal requests do nothing while the element is in a Holder's content that no place shows, and those still queued when it leaves the tree are dropped; placing the content again does not replay them.
type Ref struct {
	t *Tree
	n *node
	// virtualBar marks the ref passed to a Scroll's own ScrollbarMaker so
	// WatchScroll and ScrollTo map through VirtualRange while the app's
	// own Ref keeps the scroll view's 1:1 window coordinates.
	virtualBar bool
}

// placed reports whether a live element carries the ref in the tree.
func (r *Ref) placed() bool {
	return r != nil && r.n != nil && !r.n.deleted && !r.t.detached(r.n)
}

// PointerLocked reports whether this view currently holds the pointer lock.
// It is tracked when read inside a computation.
func (r *Ref) PointerLocked() bool {
	if r == nil || r.n == nil || r.n.deleted {
		return false
	}
	if r.n.pointerLocked == nil {
		r.n.ownExtra().pointerLocked = NewSignal(r.n.owner, r.t.pointerLock != nil && r.t.pointerLock.node == r.n)
	}
	return r.n.pointerLocked.Get()
}

// Bounds returns the element's frame in surface points after the last
// commit, and false while it is not mounted.
func (r *Ref) Bounds() (Bounds, bool) {
	if r.n == nil || r.n.deleted {
		return Bounds{}, false
	}
	return r.t.surfaceBounds(r.n), true
}

// Measure calls done with the element's frame in its parent and in the
// surface once the changes made so far are laid out, after the next
// commit; ok is false while it is not mounted.
func (r *Ref) Measure(done func(frame, page Bounds, ok bool)) {
	if r.n == nil || r.n.deleted {
		done(Bounds{}, Bounds{}, false)
		return
	}
	r.t.after(r.n, func() {
		frame, ok := r.Frame()
		page, _ := r.Bounds()
		done(frame, page, ok)
	})
	r.t.changed = true
}

// ContentBounds is the box around what the view holds, in the surface,
// its own frame while it holds nothing, and false while it is not mounted.
func (r *Ref) ContentBounds() (Bounds, bool) {
	if r == nil || r.n == nil || r.n.deleted {
		return Bounds{}, false
	}
	return r.t.contentBounds(r.n), true
}

// ContentBox returns the layout content box in the view's own coordinates, excluding padding and borders, and false while unmounted. It is tracked: a layout or padding change reruns a function that reads it. base/textview uses it to constrain display attachments to their scroll viewport.
func (r *Ref) ContentBox() (Bounds, bool) {
	if r == nil || r.n == nil || r.n.deleted {
		return Bounds{}, false
	}
	n := r.n
	if n.contentBox == nil {
		n.ownExtra().contentBox = NewSignal(n.owner, n.layoutContentBox())
	}
	return n.contentBox.Get(), true
}

func (n *node) layoutContentBox() Bounds {
	if n.hidden {
		return Bounds{}
	}
	l := n.roundedLayout()
	s := l.ContentBoxSize()
	return Bounds{
		Origin: Point{X: Points(l.Border.Left + l.Padding.Left), Y: Points(l.Border.Top + l.Padding.Top)},
		Size:   Size{Width: Points(max(s.Width, 0)), Height: Points(max(s.Height, 0))},
	}
}

// Frame returns the element's frame in its parent after the last commit,
// as OnLayout receives it, and false while it is not mounted.
func (r *Ref) Frame() (Bounds, bool) {
	if r.n == nil || r.n.deleted {
		return Bounds{}, false
	}
	return r.n.frame, true
}

// Focus moves keyboard focus to a text field or, on desktops, the web, Android and iOS/tvOS, an enabled pressable or Focusable view. Plain, hidden and NoFocus views and views below a modal do not take focus. Under a confined owner it does only as Scope.Confine allows. It does nothing in unplaced Holder content, with no focus deferred until it is placed again.
func (r *Ref) Focus() {
	if r.placed() && r.t.mayMoveFocus(r.n.owner) {
		r.t.command(driver.ItemFocus, r.n)
	}
}

// effectiveFocus returns the element that holds focus now, accounting for
// pending ItemFocus or ItemBlur commands queued in the current turn before
// they commit to the platform.
func (t *Tree) effectiveFocus() *node {
	for _, it := range slices.Backward(t.commands) {
		switch it.Kind {
		case driver.ItemFocus:
			if n := t.nodes[it.ID]; n != nil && !n.deleted {
				return n
			}
			return nil
		case driver.ItemBlur:
			if t.focus != nil && it.ID == t.focus.id {
				return nil
			}
		}
	}
	return t.focus
}

// HoldsFocus reports whether the keyboard focus is on the element or
// inside it, as the platform last reported it or as pending focus commands
// in this turn have moved it; it is not tracked.
func (r *Ref) HoldsFocus() bool {
	if r == nil || r.n == nil || r.n.deleted {
		return false
	}
	for n := r.t.effectiveFocus(); n != nil; n = n.parent {
		if n == r.n {
			return true
		}
	}
	return false
}

// FocusedRef returns a reference to the element with the keyboard focus in cx's tree, as the platform last reported it, or nil when none has it; it is not tracked. The reference works while that element stays mounted, so what takes the focus without a trigger, such as a find bar a key opens, can give it back as it closes.
func FocusedRef(cx *Scope) *Ref {
	if cx == nil {
		return nil
	}
	t := cx.tree()
	if t == nil || t.focus == nil {
		return nil
	}
	return &Ref{t: t, n: t.focus}
}

// Before reports whether r's view comes before other's in tree order,
// the order Tab goes through them; views not mounted come last.
func (r *Ref) Before(other *Ref) bool {
	a, b := r.path(), other.path()
	for i := range min(len(a), len(b)) {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return len(a) < len(b) && a != nil
}

// path is the view's index under each of its ancestors, from the root.
func (r *Ref) path() []int {
	if r.n == nil || r.n.deleted {
		return nil
	}
	var path []int
	for n := r.n; n.parent != nil; n = n.parent {
		path = append(path, slices.Index(n.parent.children, n))
	}
	slices.Reverse(path)
	return path
}

// ScrollTo scrolls the element, a Scroll, List or multiline Input, so its content's offset is at.
func (r *Ref) ScrollTo(at Point, animated bool) {
	if !r.placed() {
		return
	}
	r.dropScrollBy()
	if ln := r.n.list; ln != nil {
		r.t.listCommand(ln, listCommand{to: at, animated: animated})
		return
	}
	if r.n.scroll != nil {
		if r.virtualBar && r.n.scroll.config.VirtualTotal > 0 {
			r.t.virtualBarScrollTo(r.n, at)
			return
		}
		r.t.scrollTo(r.n, at, animated)
		return
	}
	if in := r.n.input; in != nil && in.config.Multiline {
		r.t.scrollInputTo(r.n, at, animated)
	}
}

// ScrollBy moves the offset of the element, a Scroll or List, by delta
// without clamping it or animating, carrying a drag, glide or snap in
// flight along rather than stopping it, so an app can make up for
// content that changed size above what it shows. Calls in one turn add
// up, and a ScrollTo after them replaces them. A List scrolled by the
// view around it moves that view.
func (r *Ref) ScrollBy(delta Point) {
	if !r.placed() || delta == (Point{}) {
		return
	}
	n := r.scroller()
	if n == nil {
		return
	}
	n.scroll.by.X += delta.X
	n.scroll.by.Y += delta.Y
	r.t.mark(n)
	if ln := n.list; ln != nil {
		// Its window follows now, as it does the anchoring scroll.
		ln.st.offset += n.scroll.main(delta)
		r.t.relayout(n)
	}
}

// scroller is the scroll view r's element scrolls with: its own, or the
// view around a List scrolled by its parent's viewport.
func (r *Ref) scroller() *node {
	n := r.n
	if ln := n.list; ln != nil && ln.st.parent {
		n, _ = ln.findOuter()
	}
	if n == nil || n.scroll == nil {
		return nil
	}
	return n
}

// dropScrollBy drops the ScrollBy deltas not sent yet, which a scroll to
// an offset replaces.
func (r *Ref) dropScrollBy() {
	if n := r.scroller(); n != nil {
		n.scroll.by = Point{}
	}
}

// BeginScrollDrag reports that the user took hold of the element, a
// Scroll or List, through a control drawn over it, such as
// base.Scrollbar's thumb: its OnScrollDragStart runs, as for a finger or
// the platform's scroll bar.
func (r *Ref) BeginScrollDrag() { r.reportScrollDrag(driver.EventScrollDragStart) }

// EndScrollDrag reports that the user let go of what BeginScrollDrag
// took: OnScrollDragEnd runs, then OnScrollEnd, as for the platform's
// scroll bar let go where nothing moves on.
func (r *Ref) EndScrollDrag() {
	r.reportScrollDrag(driver.EventScrollDragEnd)
	r.reportScrollDrag(driver.EventScrollEnd)
}

func (r *Ref) reportScrollDrag(kind driver.EventKind) {
	if !r.placed() {
		return
	}
	if n := r.scroller(); n != nil {
		r.t.dispatchScroll(n, driver.Event{Kind: kind, ID: n.id, Point: n.scroll.Offset})
	}
}

// ScrollToEnd scrolls the element, a Scroll, List or multiline Input, to the end of its content. A list keeps following the end as the rows there are
// measured, until the user scrolls away.
func (r *Ref) ScrollToEnd(animated bool) {
	if !r.placed() {
		return
	}
	r.dropScrollBy()
	if ln := r.n.list; ln != nil {
		r.t.listCommand(ln, listCommand{pin: &listPin{end: true}, animated: animated})
		return
	}
	if sc := r.n.scroll; sc != nil {
		d := sc.config.Behavior.ContentInset
		end := Point{X: max(sc.content.Width-r.n.frame.Size.Width+d.Right, -d.Left)}
		if !sc.config.Horizontal {
			end = Point{Y: max(sc.content.Height-r.n.frame.Size.Height+d.Bottom, -d.Top)}
		}
		r.t.scrollTo(r.n, end, animated)
		return
	}
	if in := r.n.input; in != nil && in.config.Multiline {
		content := r.t.inputScrollEvent(r.n, in.scroll.Offset).ContentSize
		end := Point{Y: max(content.Height-r.n.frame.Size.Height, 0)}
		r.t.scrollInputTo(r.n, end, animated)
	}
}

// ZoomTo zooms the element, a Scroll that zooms, to scale (clamped to
// its limits), with content point center (unzoomed) in the middle of the
// viewport, or keeping the middle when center is nil.
func (r *Ref) ZoomTo(scale float32, center *Point, animated bool) {
	if !r.placed() || r.n.scroll == nil {
		return
	}
	z := &driver.ZoomRequest{Scale: r.n.scroll.config.ClampZoom(zoomOr(scale, 1))}
	if center != nil {
		c := *center
		z.Center = &c
	}
	r.t.commands = append(r.t.commands, driver.MountItem{Kind: driver.ItemZoomTo, ID: r.n.id, Payload: z, Animated: animated})
	r.t.changed = true
}

// ScrollToIndex scrolls the element, a List, so row index is at the
// start of its viewport.
func (r *Ref) ScrollToIndex(index int, animated bool) {
	r.ScrollToIndexAt(index, 0, 0, animated)
}

// ScrollToIndexAt scrolls the element, a List, so row index is at
// viewPosition of its viewport (0 its start, 0.5 its middle, 1 its end),
// viewOffset before it. Sizes of rows never shown are estimates, so the
// list keeps following the row as the rows around it are measured, until
// the user scrolls away or the rows change.
func (r *Ref) ScrollToIndexAt(index int, viewPosition float32, viewOffset Points, animated bool) {
	if !r.placed() || r.n.list == nil {
		return
	}
	r.dropScrollBy()
	r.t.listCommand(r.n.list, listCommand{pin: &listPin{index: max(index, 0), viewPosition: viewPosition, viewOffset: viewOffset},
		animated: animated})
}

// Blur takes keyboard focus away from the element.
func (r *Ref) Blur() {
	if r.placed() {
		r.t.command(driver.ItemBlur, r.n)
	}
}

// Image shows a picture the platform loads, decodes and caches. Layout
// knows only the size Source declares: one dimension derives the other,
// and an image without one is 0 by 0 until its style sizes it.
type Image struct {
	// Class is Tailwind CSS classes, as View's.
	Class        string
	Source       ImageSource
	SourceFunc   func() ImageSource
	Placeholder  ImageSource
	ResizeMode   ResizeMode
	Sampling     ImageSampling
	BlurRadius   Points
	FadeDuration time.Duration // 0 is the platform's
	// MaxPixels caps the longer side an image decodes at, in pixels; 0
	// leaves it to the view's size. Only Apple targets apply it so far,
	// and not to nearest sampling, Pixels or SVG sources.
	MaxPixels int
	// Still decodes only the first frame of animated images (GIF, WebP,
	// APNG) and attaches no frame animation.
	Still bool
	// StillFunc, when set, is read instead of Still and followed as it
	// changes, so an image reused for another picture switches in place.
	StillFunc func() bool
	// HitTestAlpha is the minimum picture opacity, from 0 to 1, at which
	// a painted window takes the pointer on macOS and Windows. Zero
	// counts the whole image view.
	HitTestAlpha float32
	Style        Style
	StyleFunc    func() Style

	OnLoadStart func()
	// OnProgress receives bytes loaded and the total, 0 when unknown.
	OnProgress func(loaded, total int64)
	// OnLoad receives the source's size in pixels.
	OnLoad    func(pixels Size)
	OnError   func(err error)
	OnLoadEnd func()
	OnPress   func(PressEvent)
	OnLayout  func(Bounds)
	Ref       *Ref
	Label     string
	LabelFunc func() string
	// ElementsHidden hides it from assistive technology, as a part of a
	// control that says it for it.
	ElementsHidden bool
	TestID         string
	TestIDFunc     func() string
}

// Render implements Node.
func (i Image) Render(*Scope) Node { return i }

func (i Image) mountIn(t *Tree, cx *Scope, parent *node) { t.mountImage(cx, parent, i) }

// Src returns a source for uri.
func Src(uri string) ImageSource { return ImageSource{URI: uri} }

// Overlay floats its children above everything in the nearest Modal or the surface, or a confined owner's in its frame when that is nearer (Scope.Confine), outside the flow: placed beside Anchor on Placement, or by its style's Top, Right, Bottom and Left without one. It never closes itself; the app removes it.
type Overlay struct {
	// Anchor's animated translations (Style.Animated.TranslateX and TranslateY,
	// not static Transform translations or scales) and those of its ancestors
	// are sampled when the overlay opens and on later relayouts. It does not
	// subscribe to animation frames.
	Anchor *Ref
	// AnchorFunc, when set, is the anchor, again when what it returns
	// changes: one popup shared by several triggers.
	AnchorFunc func() *Ref
	// AnchorContent places it against the box around what Anchor holds
	// rather than Anchor's own: a popup's trigger, a view its column
	// stretches around the app's element.
	AnchorContent bool
	// AnchorBounds, when set and Anchor is not, places the overlay beside
	// the bounds it returns in the surface, again when they change: an
	// input's caret (CaretEvent.Page), or a point.
	AnchorBounds func() Bounds
	// Centered centers an overlay with no anchor in its host along each
	// axis its insets leave open, as a dialog that leaves the page usable.
	Centered  bool
	Placement Placement
	// Align places the overlay along the anchor's side; centered when 0.
	Align Align
	// Offset is the gap to the anchor; Margin keeps the overlay off the
	// edges of its host. AlignOffset moves it along the anchor's side
	// from where Align puts it, toward the end.
	Offset, Margin, AlignOffset Points
	// Cover, while CoverShown holds, names a view inside the overlay to
	// lay over the anchor, a select's selected row over its trigger: the
	// overlay starts where the anchor does, the view centered on it, then
	// moves to stay in its host. Its frame in the overlay is kept while
	// the overlay keeps its size and the view its place in its parent, so
	// the overlay stays put while its rows scroll. Without the view it
	// goes on its side as usual.
	Cover      *Ref
	CoverShown func() bool
	// Class is Tailwind CSS classes, as View's.
	Class     string
	ClassFunc func() string
	Style     Style
	StyleFunc func() Style
	Children  []Node
	// PointerEvents says which of the overlay and its children take
	// touches and the pointer: None for a tooltip, BoxNone for a layer
	// that passes presses through around its content.
	PointerEvents PointerEvents

	// OnPressOutside receives presses outside the overlay and its anchor.
	OnPressOutside func(at Point)
	// OnCancel receives Escape or back while it is the topmost overlay
	// that listens.
	OnCancel func()
	// OnMouseEnter and OnMouseLeave are View's.
	OnMouseEnter, OnMouseLeave func(MouseEvent)
	// Focusable, OnFocus, OnBlur, OnFocusIn, OnFocusOut and OnKeyDown are View's, for a popup that takes the focus itself.
	Focusable             func() bool
	OnFocus, OnBlur       func()
	OnFocusIn, OnFocusOut func()
	OnKeyDown             func(KeyEvent) bool
	// OnPosition reports where an anchored overlay went, again when it
	// moves or its room changes.
	OnPosition func(OverlayPosition)
	// HoldToRoom keeps an anchored overlay no taller than the room on the
	// side it goes, which the core picks at the overlay's natural height:
	// the side where it fits whole, else the one with more room. What it
	// holds scrolls past that, as a menu's items do.
	HoldToRoom bool
	// Topmost keeps the overlay above the other overlays and modals its host holds, those shown after it too: a developer's layer over the app, as DevTools' overlay (UpdateHighlights). Topmost overlays stay in the order they came in, and the root view's that listen for cancel hear Escape and back before its modals do.
	Topmost bool
	// OnTransitionEnd is View's.
	OnTransitionEnd func()
	// Ref names the overlay's view: its bounds.
	Ref       *Ref
	Role      Role
	Label     string
	LabelFunc func() string
	// DescribedBy, AccessibilityDescription and AccessibilityElementsHidden are View's.
	DescribedBy                  []*Ref
	AccessibilityDescription     string
	AccessibilityDescriptionFunc func() string
	AccessibilityElementsHidden  func() bool
	TestID                       string
}

// Render implements Node.
func (o Overlay) Render(*Scope) Node { return o }

func (o Overlay) mountIn(t *Tree, cx *Scope, parent *node) { t.mountOverlay(cx, parent, o) }

// OverlayPosition is where an anchored overlay went: the side of its
// anchor, its frame in its host and the room on that side inside the
// safe area less its margin, what a menu may grow to.
type OverlayPosition struct {
	Placement Placement
	Bounds    Bounds
	Available Size
	// Anchor is the anchor's box in the host, and AnchorHidden reports an
	// anchor gone, out of its host or scrolled out of sight.
	Anchor       Bounds
	AnchorHidden bool
}

// Placement is the side of its anchor an overlay goes on.
type Placement uint8

const (
	// PlaceDefault is the component's own default: below for overlays.
	PlaceDefault Placement = iota
	PlaceBottom
	PlaceTop
	PlaceLeft
	PlaceRight
)

// Modal covers its host, the surface or an outer modal, with a layer of its own laid out at the host's size: the core's part of base.Dialog, which apps use. Mounting it presents it, and removing it dismisses it. A confined owner's mounts only as Scope.Confine allows, else nothing shows.
type Modal struct {
	Animation ModalAnimation
	// TransitionShader, when set, is how it comes and goes instead,
	// where the platform draws it.
	TransitionShader *TransitionShader
	// Presentation is how it covers the screen on iOS; other platforms
	// ignore it and cover the host.
	Presentation ModalPresentation
	// NoCloseOnSwipe keeps an iOS sheet from being swiped away; the swipe
	// still asks to close it ("swipe"). NoCloseOnEscape and
	// NoCloseOnBackdropPress say a dialog over it stays on those, which
	// its component decides (base.Dialog).
	NoCloseOnSwipe                          bool
	NoCloseOnEscape, NoCloseOnBackdropPress bool
	// IOS and Android hold the props only iOS, or only Android, has.
	IOS     IOSModalProps
	Android AndroidModalProps
	// StatusBar is set over the app's status bar while the modal is in
	// the tree.
	StatusBar     StatusBarSetting
	StatusBarFunc func() StatusBarSetting
	// Class is Tailwind CSS classes, as View's.
	Class     string
	Style     Style
	StyleFunc func() Style
	Children  []Node
	// OnRequestClose receives Escape or back ("cancel") while the modal is the topmost, and an iOS sheet's swipe ("swipe"); the app decides whether to remove it, except that back takes a confined owner's away regardless (Scope.Confine). A sheet swiped away has left the screen already and stays hidden until the app removes it.
	OnRequestClose func(reason string)
	// OnShown and OnDismissed receive the platform's reports that it finished presenting the modal and taking it away (EventModalShown, EventModalDismissed). A removed modal whose platform has not reported it gone a second after its animation gets OnDismissed from the core instead, once.
	OnShown, OnDismissed func()
	Role                 Role
	Label                string
	LabelFunc            func() string
	TestID               string
}

// Render implements Node.
func (m Modal) Render(*Scope) Node { return m }

func (m Modal) mountIn(t *Tree, cx *Scope, parent *node) { t.mountModal(cx, parent, m) }

// Stack shows the last of its screens: the core's part of base.Nav's
// Stack, which apps use. Pushing is adding a screen, popping is removing
// it. Back pops the top screen, which reports OnDismiss and stays hidden
// until the app removes it.
type Stack struct {
	Style    Style
	Children []Node
	TestID   string
}

// Render implements Node.
func (s Stack) Render(*Scope) Node { return s }

func (s Stack) mountIn(t *Tree, cx *Scope, parent *node) { t.mountStack(cx, parent, s) }

// HeaderSearch configures a search field hosted in a Screen's navigation
// header: a UISearchController on iOS, an NSSearchToolbarItem in the window
// toolbar on macOS, an expandable search bar in Android's top app bar, and an
// inline search input in ui.NavHeader elsewhere.
type HeaderSearch struct {
	Text              string
	TextFunc          func() string
	Placeholder       string
	PlaceholderFunc   func() string
	OnChange          func(string)
	OnSubmit          func(string)
	OnCancel          func()
	HideWhenScrolling bool
	Scopes            []string
	ScopesFunc        func() []string
	SelectedScope     int
	SelectedScopeFunc func() int
	OnScopeChange     func(int)
	TestID            string
}

// Screen is one page of a Stack, filling it: the core's part of
// base.NavPage, which apps use.
//
// On iOS and Android the platform draws the system header, a navigation
// bar or a toolbar: Title, the header views, a back button to the screen
// below, and HeaderStyle's Background, Color (the title's) and TintColor
// (the buttons'). The content is laid out below it. Elsewhere Header, when
// set, is drawn at the top and the header options are ignored.
type Screen struct {
	Title     string
	TitleFunc func() string
	Header    Node
	// Search puts a native search field in the page header: a
	// UISearchController on iOS, an NSSearchToolbarItem in the window's
	// toolbar on macOS, an expandable search field in Android's top app bar,
	// and an inline search input in ui.NavHeader elsewhere.
	Search *HeaderSearch
	// HeaderLeft, HeaderRight and HeaderTitle are views the system header shows at its start, at its end and in place of the title. HeaderLeft and HeaderRight take their content's size; HeaderTitle fills the room the bar leaves between its ends when its views grow or take a percentage width, and otherwise takes its content's size bounded by that room.
	HeaderLeft, HeaderRight, HeaderTitle Node
	// IOS and Android hold what only their platform's header has.
	IOS     IOSScreenProps
	Android AndroidScreenProps
	// HeaderHidden hides the system header.
	HeaderHidden bool
	// HeaderTransparent lays the content out under a header without a
	// background.
	HeaderTransparent bool
	// HeaderLargeTitle shows a collapsing large title on iOS and Android.
	HeaderLargeTitle bool
	// HeaderBackHidden hides the back button.
	HeaderBackHidden bool
	// HeaderBackTitle labels the system back button leading back to this
	// screen; an empty label uses the screen's title. HeaderBackTitleFunc
	// replaces the static label and follows the state it reads.
	HeaderBackTitle     string
	HeaderBackTitleFunc func() string
	HeaderStyle         Style
	HeaderStyleFunc     func() Style
	// HeaderTitleStyle and HeaderLargeTitleStyle set the system header's compact and expanded title fonts: FontFamily, FontSize, FontWeight and FontStyle. Unset fields keep the platform's defaults. The Func forms merge over their static styles as the graph changes.
	HeaderTitleStyle, HeaderLargeTitleStyle         Style
	HeaderTitleStyleFunc, HeaderLargeTitleStyleFunc func() Style
	// HeaderClass gives the system header its colors as classes: bg-*, text-* for the title, tint-* for the buttons. HeaderStyle wins over them. The header has no siblings: peer-* variants are logged and ignored.
	HeaderClass string
	// Animation is how the screen enters and leaves (iOS slides it by
	// default).
	Animation ScreenAnimation
	// TransitionShader, when set, is how it enters and leaves instead,
	// where the platform draws it.
	TransitionShader *TransitionShader
	// StatusBar is set over the app's status bar while the screen is in
	// the tree and not popped.
	StatusBar     StatusBarSetting
	StatusBarFunc func() StatusBarSetting
	// Class is Tailwind CSS classes, as View's.
	Class     string
	Style     Style
	StyleFunc func() Style
	Children  []Node
	// NoPopOnBack keeps the screen when back is pressed;
	// NoPopOnBackFunc, when set, says so as the graph changes.
	NoPopOnBack     bool
	NoPopOnBackFunc func() bool
	// NoPopOnSwipe turns off iOS's swipe from the leading edge back to
	// the screen below; NoPopOnSwipeFunc, when set, as the graph changes.
	NoPopOnSwipe     bool
	NoPopOnSwipeFunc func() bool
	// OnBackPress receives every back press while the screen is on top.
	OnBackPress func()
	// OnDismiss reports that the user popped the screen; remove it.
	OnDismiss func()
	TestID    string
}

// Render implements Node.
func (s Screen) Render(*Scope) Node { return s }

func (s Screen) mountIn(t *Tree, cx *Scope, parent *node) { t.mountScreen(cx, parent, s) }
