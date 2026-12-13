//go:build linux && !android

package linux

import (
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync/atomic"
	"unicode/utf8"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// Text inputs are GTK's own: a GtkEntry for one line, or a GtkTextView in
// a GtkScrolledWindow when multiline, hosted in the input's widget at its
// content box; the view draws the box. A text view has no placeholder, so
// a label under it shows one while the text is empty. The editors' signals
// answer maxLength (insert-text, cut and inserted again) and Return
// natively, and field.State turns them into NSH's events, holding a value
// the app sets while an input method preedits until the preedit ends.
// GTK counts characters, which the backend converts to UTF-16 units.
//
// Each editor's CSS is a display provider scoped to the editor's name,
// since a widget's own provider never reaches the nodes inside it: the
// selection, the placeholder, the caret.

// GtkTextIter, opaque and on the stack in C; generously sized.
type textIter [32]uintptr

var (
	gtkTextViewNew                  func() uintptr
	gtkTextViewGetBuffer            func(uintptr) uintptr
	gtkTextViewSetWrapMode          func(uintptr, int32)
	gtkTextViewSetEditable          func(uintptr, int32)
	gtkTextViewSetCursorVisible     func(uintptr, int32)
	gtkTextViewSetJustification     func(uintptr, int32)
	gtkTextViewSetAcceptsTab        func(uintptr, int32)
	gtkTextViewSetInputPurpose      func(uintptr, int32)
	gtkTextViewSetInputHints        func(uintptr, int32)
	gtkTextViewSetTopMargin         func(uintptr, int32)
	gtkTextViewSetBottomMargin      func(uintptr, int32)
	gtkTextViewSetLeftMargin        func(uintptr, int32)
	gtkTextViewSetRightMargin       func(uintptr, int32)
	gtkTextViewResetImContext       func(uintptr)
	gtkTextBufferSetText            func(uintptr, *byte, int32)
	gtkTextBufferGetText            func(uintptr, *textIter, *textIter, int32) uintptr
	gtkTextBufferGetBounds          func(uintptr, *textIter, *textIter)
	gtkTextBufferGetSelectionBound  func(uintptr, *textIter, *textIter) int32
	gtkTextBufferGetIterAtOffset    func(uintptr, *textIter, int32)
	gtkTextBufferSelectRange        func(uintptr, *textIter, *textIter)
	gtkTextBufferInsert             func(uintptr, uintptr, *byte, int32)
	gtkTextBufferInsertAtCursor     func(uintptr, *byte, int32)
	gtkTextBufferDeleteSelection    func(uintptr, int32, int32) int32
	gtkTextBufferGetTagTable        func(uintptr) uintptr
	gtkTextBufferApplyTag           func(uintptr, uintptr, *textIter, *textIter)
	gtkTextBufferRemoveTag          func(uintptr, uintptr, *textIter, *textIter)
	gtkTextTagNew                   func(*byte) uintptr
	gtkTextTagTableAdd              func(uintptr, uintptr) int32
	gtkTextIterGetOffset            func(uintptr) int32
	gtkScrolledWindowNew            func() uintptr
	gtkScrolledWindowSetChild       func(uintptr, uintptr)
	gtkScrolledWindowSetPolicy      func(uintptr, int32, int32)
	gtkScrolledWindowGetVadjustment func(uintptr) uintptr
	gtkAdjustmentGetValue           func(uintptr) float64
	gtkAdjustmentSetValue           func(uintptr, float64)
	gtkAdjustmentGetLower           func(uintptr) float64
	gtkAdjustmentGetUpper           func(uintptr) float64
	gtkAdjustmentGetPageSize        func(uintptr) float64
	gtkEditableGetSelectionBounds   func(uintptr, *int32, *int32) int32
	gtkEditableInsertText           func(uintptr, *byte, int32, uintptr)
	gtkEditableSetPosition          func(uintptr, int32)
	gtkEditableGetDelegate          func(uintptr) uintptr
	gtkEntrySetInputPurpose         func(uintptr, int32)
	gtkEntrySetInputHints           func(uintptr, int32)
	gtkEntrySetAttributes           func(uintptr, uintptr)
	gtkWidgetSetName                func(uintptr, *byte)
	gtkLabelSetText                 func(uintptr, *byte)
	gtkLabelSetAttributes           func(uintptr, uintptr)
	gtkLabelSetXalign               func(uintptr, float32)
	gtkLabelSetYalign               func(uintptr, float32)
	gSignalStopEmissionByName       func(uintptr, *byte)
	gObjectSetStr                   func(uintptr, *byte, *byte, uintptr)
	gtkStyleContextAddForDisplay    func(uintptr, uintptr, uint32)
	gtkStyleContextRemoveDisplay    func(uintptr, uintptr)

	cbEntryInsert, cbEntryDelete, cbEntrySelection, cbPreedit                               uintptr
	cbBufferChanged, cbBufferInsert, cbBufferDelete, cbBufferMark, cbAreaKey, cbInputScroll uintptr
	editorProviders                                                                         atomic.Int64
)

func bindEditing() {
	bindEditorFont()
	for _, f := range []struct {
		fn   any
		name string
	}{
		{&gtkTextViewNew, "gtk_text_view_new"},
		{&gtkTextViewGetBuffer, "gtk_text_view_get_buffer"},
		{&gtkTextViewSetWrapMode, "gtk_text_view_set_wrap_mode"},
		{&gtkTextViewSetEditable, "gtk_text_view_set_editable"},
		{&gtkTextViewSetCursorVisible, "gtk_text_view_set_cursor_visible"},
		{&gtkTextViewSetJustification, "gtk_text_view_set_justification"},
		{&gtkTextViewSetAcceptsTab, "gtk_text_view_set_accepts_tab"},
		{&gtkTextViewSetInputPurpose, "gtk_text_view_set_input_purpose"},
		{&gtkTextViewSetInputHints, "gtk_text_view_set_input_hints"},
		{&gtkTextViewSetTopMargin, "gtk_text_view_set_top_margin"},
		{&gtkTextViewSetBottomMargin, "gtk_text_view_set_bottom_margin"},
		{&gtkTextViewSetLeftMargin, "gtk_text_view_set_left_margin"},
		{&gtkTextViewSetRightMargin, "gtk_text_view_set_right_margin"},
		{&gtkTextViewResetImContext, "gtk_text_view_reset_im_context"},
		{&gtkTextBufferSetText, "gtk_text_buffer_set_text"},
		{&gtkTextBufferGetText, "gtk_text_buffer_get_text"},
		{&gtkTextBufferGetBounds, "gtk_text_buffer_get_bounds"},
		{&gtkTextBufferGetSelectionBound, "gtk_text_buffer_get_selection_bounds"},
		{&gtkTextBufferGetIterAtOffset, "gtk_text_buffer_get_iter_at_offset"},
		{&gtkTextBufferSelectRange, "gtk_text_buffer_select_range"},
		{&gtkTextBufferInsert, "gtk_text_buffer_insert"},
		{&gtkTextBufferInsertAtCursor, "gtk_text_buffer_insert_at_cursor"},
		{&gtkTextBufferDeleteSelection, "gtk_text_buffer_delete_selection"},
		{&gtkTextBufferGetTagTable, "gtk_text_buffer_get_tag_table"},
		{&gtkTextBufferApplyTag, "gtk_text_buffer_apply_tag"},
		{&gtkTextBufferRemoveTag, "gtk_text_buffer_remove_tag"},
		{&gtkTextTagNew, "gtk_text_tag_new"},
		{&gtkTextTagTableAdd, "gtk_text_tag_table_add"},
		{&gtkTextIterGetOffset, "gtk_text_iter_get_offset"},
		{&gtkScrolledWindowNew, "gtk_scrolled_window_new"},
		{&gtkScrolledWindowSetChild, "gtk_scrolled_window_set_child"},
		{&gtkScrolledWindowSetPolicy, "gtk_scrolled_window_set_policy"},
		{&gtkScrolledWindowGetVadjustment, "gtk_scrolled_window_get_vadjustment"},
		{&gtkAdjustmentGetValue, "gtk_adjustment_get_value"},
		{&gtkAdjustmentSetValue, "gtk_adjustment_set_value"},
		{&gtkAdjustmentGetLower, "gtk_adjustment_get_lower"},
		{&gtkAdjustmentGetUpper, "gtk_adjustment_get_upper"},
		{&gtkAdjustmentGetPageSize, "gtk_adjustment_get_page_size"},
		{&gtkEditableGetSelectionBounds, "gtk_editable_get_selection_bounds"},
		{&gtkEditableInsertText, "gtk_editable_insert_text"},
		{&gtkEditableSetPosition, "gtk_editable_set_position"},
		{&gtkEditableGetDelegate, "gtk_editable_get_delegate"},
		{&gtkEntrySetInputPurpose, "gtk_entry_set_input_purpose"},
		{&gtkEntrySetInputHints, "gtk_entry_set_input_hints"},
		{&gtkEntrySetAttributes, "gtk_entry_set_attributes"},
		{&gtkWidgetSetName, "gtk_widget_set_name"},
		{&gtkLabelSetText, "gtk_label_set_text"},
		{&gtkLabelSetAttributes, "gtk_label_set_attributes"},
		{&gtkLabelSetXalign, "gtk_label_set_xalign"},
		{&gtkLabelSetYalign, "gtk_label_set_yalign"},
		{&gtkStyleContextAddForDisplay, "gtk_style_context_add_provider_for_display"},
		{&gtkStyleContextRemoveDisplay, "gtk_style_context_remove_provider_for_display"},
	} {
		purego.RegisterLibFunc(f.fn, gtkLib, f.name)
	}
	purego.RegisterLibFunc(&gSignalStopEmissionByName, gobjectLib, "g_signal_stop_emission_by_name")
	purego.RegisterLibFunc(&gObjectSetStr, gobjectLib, "g_object_set")
}

func init() {
	cbEntryInsert = newCallback(entryInsertCallback)
	cbEntryDelete = newCallback(entryDeleteCallback)
	cbEntrySelection = newCallback(entrySelectionCallback)
	cbPreedit = newCallback(preeditCallback)
	cbBufferChanged = newCallback(bufferChangedCallback)
	cbBufferInsert = newCallback(bufferInsertCallback)
	cbBufferDelete = newCallback(bufferDeleteCallback)
	cbBufferMark = newCallback(bufferMarkCallback)
	cbAreaKey = newCallback(areaKeyCallback)
	cbInputScroll = newCallback(inputScrollCallback)
}

// cssColor is c in CSS.
func cssColor(c driver.Color) string {
	r, g, b, a := c.Components()
	return fmt.Sprintf("rgba(%d,%d,%d,%.3f)", int(r*255), int(g*255), int(b*255), a)
}

// editorNames numbers editors across the process. Each editor's CSS is the display's, so it reaches every window, and node ids start again in each window: named by its id, an editor took the CSS of another window's editor with the same id, one still open or one closed with its provider left, such as a family its own CSS leaves to GTK's default.
var editorNames atomic.Uint64

// editorName is the widget name v's CSS selects.
func editorName(v *view) string { return fmt.Sprintf("nsgo-input-%d", v.editorNum) }

// entryStyle is the CSS an editor takes: no look of GTK's own, the view
// draws its box, and the input's text style, caret, selection and
// placeholder colors. A text view's placeholder label takes the text style too.
func entryStyle(v *view) string {
	in := &v.input
	f := in.Style.Font
	name := "#" + editorName(v)
	all := name + ", " + name + " *, " + name + "-hint"
	var b strings.Builder
	fmt.Fprintf(&b, "%s { padding: 0; margin: 0; min-width: 0; min-height: 0; border: none; border-radius: 0; box-shadow: none; background: none; background-color: transparent; outline: none; }\n", all)
	caret := in.Style.Color
	if in.Caret() != 0 {
		caret = in.Caret()
	}
	caretCSS := cssColor(caret)
	if in.HideCaret {
		caretCSS = "transparent"
	}
	fmt.Fprintf(&b, "%s { color: %s; caret-color: %s; }\n", all, cssColor(in.Style.Color), caretCSS)
	if f.Family != "" {
		fmt.Fprintf(&b, "%s { font-family: %s; }\n", all, gtkFamilies(f.Family))
	}
	// GTK scales CSS points by gtk-xft-dpi over 72, where pixels stay as they are; the size is already in logical pixels and carries the user's text size.
	if f.Size > 0 {
		fmt.Fprintf(&b, "%s { font-size: %.3fpx; }\n", all, float64(f.Size))
	}
	if f.Weight > 0 {
		fmt.Fprintf(&b, "%s { font-weight: %d; }\n", all, int(f.Weight))
	}
	if f.Italic {
		fmt.Fprintf(&b, "%s { font-style: italic; }\n", all)
	}
	if s := in.Style.LetterSpacing; s != 0 {
		fmt.Fprintf(&b, "%s { letter-spacing: %.3fpx; }\n", all, float64(s))
	}
	// A text view's lines, as a text's (text.go): Pango centers the font in each. A field's one line stays centered in its box.
	if in.Multiline && in.Style.LineHeight > 0 {
		fmt.Fprintf(&b, "%s { line-height: %.3fpx; }\n", all, float64(in.Style.LineHeight))
	}
	if features := driver.FontCSSFeatureSettings(f); features != "" {
		fmt.Fprintf(&b, "%s { font-feature-settings: %s; }\n", all, features)
	}
	if variations := driver.FontCSSVariationSettings(f); variations != "" {
		fmt.Fprintf(&b, "%s { font-variation-settings: %s; }\n", all, variations)
	}
	if c := in.Highlight(); c != 0 {
		fmt.Fprintf(&b, "%s selection { background-color: %s; color: %s; }\n", name, cssColor(c), cssColor(in.Style.Color))
	}
	placeholder := in.Style.Color.Faded(0.5)
	if in.PlaceholderColor != 0 {
		placeholder = in.PlaceholderColor
	}
	fmt.Fprintf(&b, "%s placeholder, #%s-hint { color: %s; opacity: 1; }\n", name, editorName(v), cssColor(placeholder))
	return b.String()
}

// editorBounds returns the box v's editor fills: the padding box for a
// multiline text view so its scroll bar runs along the edges and its text
// scrolls under the padding, or the content box for a single-line entry.
func editorBounds(in *driver.InputConfig) driver.Bounds {
	b := in.Content
	if !in.Multiline {
		return b
	}
	p := in.Padding
	return driver.Bounds{
		Origin: driver.Point{X: b.Origin.X - p.Left, Y: b.Origin.Y - p.Top},
		Size:   driver.Size{Width: b.Size.Width + p.Left + p.Right, Height: b.Size.Height + p.Top + p.Bottom},
	}
}

// configure applies an input's look and behavior to its editor, making
// it on the first configuration and again when it becomes or stops being
// multiline.
func (w *window) configure(v *view, in *driver.InputConfig) {
	if v.kind == driver.KindInput && v.entry != 0 && w.focus == v && !v.input.Readonly && !v.input.Disabled &&
		(in.Disabled || in.Readonly || in.Multiline != (v.textView != 0)) {
		// Commit any active preedit while the old config still allows edits,
		// before turning disabled/read-only or rebuilding the editor.
		if v.textView != 0 && v.preedit.Active() {
			v.preedit.BeginForceFinish()
			gtkTextViewResetImContext(v.textView)
		}
		w.finishPreedit(v)
	}
	v.input = *in
	v.fs.Config = *in
	if v.kind != driver.KindInput {
		return
	}
	if v.entry != 0 && in.Multiline != (v.textView != 0) {
		text := w.editorText(v)
		focused := w.focus == v
		w.dropEditor(v)
		w.makeEditor(v, in.Multiline)
		w.setText(v, text)
		if focused {
			w.focusEntry(v)
		}
	} else if v.entry == 0 {
		w.makeEditor(v, in.Multiline)
	}
	w.queueAllocate(v.widget)
	editable := boolInt(!in.Readonly && !in.Disabled)
	purpose, hints := inputPurpose(in)
	dir := gtkTextDir(in.Style.RTL)
	if v.textView != 0 {
		// GTK_POLICY_AUTOMATIC = 1, GTK_POLICY_NEVER = 2, GTK_POLICY_EXTERNAL = 3. EXTERNAL hides GTK's scrollbar while keeping scrolling enabled.
		vpolicy := int32(1)
		if in.HideIndicator {
			vpolicy = 3
		}
		gtkScrolledWindowSetPolicy(v.entry, 2, vpolicy)
		tv := v.textView
		directTree(v.entry, dir)
		gtkWidgetSetDirection(v.hint, dir)
		gtkTextViewSetEditable(tv, editable)
		gtkTextViewSetCursorVisible(tv, boolInt(!in.HideCaret && !in.Readonly))
		gtkTextViewSetInputPurpose(tv, purpose)
		gtkTextViewSetInputHints(tv, hints)
		p := in.Padding
		gtkTextViewSetTopMargin(tv, int32(math.Round(float64(p.Top))))
		gtkTextViewSetBottomMargin(tv, int32(math.Round(float64(p.Bottom))))
		gtkTextViewSetLeftMargin(tv, int32(math.Round(float64(p.Left))))
		gtkTextViewSetRightMargin(tv, int32(math.Round(float64(p.Right))))
		justify, x := int32(0), float32(0)
		if in.Style.RTL {
			justify, x = 1, 1
		}
		switch in.Style.Align {
		case driver.TextAlignCenter:
			justify, x = 2, 0.5
		case driver.TextAlignEnd:
			if in.Style.RTL {
				justify, x = 0, 0
			} else {
				justify, x = 1, 1
			}
		}
		gtkTextViewSetJustification(tv, justify)
		gtkLabelSetText(v.hint, cstr(in.Placeholder))
		gtkLabelSetXalign(v.hint, x)
		setWidgetLanguage(v.hint, in.Style.Font.Language, in.Placeholder, true)
		text := w.editorText(v)
		w.applyBufferStyle(v, text)
		w.updateEditorPlaceholder(v)
		v.showHint(text)
	} else {
		directTree(v.entry, dir)
		gtkEntrySetPlaceholderText(v.entry, cstr(in.Placeholder))
		gtkEntrySetVisibility(v.entry, boolInt(!in.Masked))
		gtkEditableSetEditable(v.entry, editable)
		gtkEntrySetInputPurpose(v.entry, purpose)
		gtkEntrySetInputHints(v.entry, hints)
		setWidgetLanguage(v.entry, in.Style.Font.Language, "", false)
		switch in.Style.Align {
		case driver.TextAlignCenter:
			gtkEntrySetAlignment(v.entry, 0.5)
		case driver.TextAlignEnd:
			gtkEntrySetAlignment(v.entry, 1)
		default:
			gtkEntrySetAlignment(v.entry, 0)
		}
	}
	gtkWidgetSetSensitive(v.entry, boolInt(!in.Disabled))
	// GTK takes the focus from an editor it makes insensitive without its focus controller's leave, so the blur is reported here, after the composition finished above.
	if in.Disabled && w.focus == v {
		w.focus = nil
		w.keyMatcher.Reset()
		if v.events.Has(driver.EventBlur) {
			w.engine.Dispatch(driver.Event{Kind: driver.EventBlur, ID: v.id})
		}
	}
	w.styleEntry(v)
}

// GTK's input purposes and hints.
const (
	purposeFreeForm, purposeDigits, purposeNumber, purposePhone = 0, 2, 3, 4
	purposeURL, purposeEmail, purposeName, purposePassword      = 5, 6, 7, 8
	purposePIN                                                  = 9

	hintSpellcheck, hintNoSpellcheck           = 1 << 0, 1 << 1
	hintUppercaseChars, hintUppercaseWords     = 1 << 4, 1 << 5
	hintUppercaseSentences, hintWordCompletion = 1 << 6, 1 << 2
)

// inputPurpose is what an input holds and how it is typed, for GTK's
// input methods and on-screen keyboards.
func inputPurpose(in *driver.InputConfig) (purpose, hints int32) {
	switch in.AutoComplete {
	case driver.AutoCompleteEmail:
		purpose = purposeEmail
	case driver.AutoCompleteTel:
		purpose = purposePhone
	case driver.AutoCompleteURL:
		purpose = purposeURL
	case driver.AutoCompleteName, driver.AutoCompleteGivenName, driver.AutoCompleteFamilyName, driver.AutoCompleteMiddleName:
		purpose = purposeName
	case driver.AutoCompletePassword, driver.AutoCompleteNewPassword:
		purpose = purposePassword
	case driver.AutoCompleteOneTimeCode:
		purpose = purposePIN
	default:
		purpose = map[driver.KeyboardType]int32{driver.KeyboardEmail: purposeEmail, driver.KeyboardNumber: purposeDigits,
			driver.KeyboardDecimal: purposeNumber, driver.KeyboardPhone: purposePhone, driver.KeyboardURL: purposeURL}[in.KeyboardType]
	}
	if in.Masked && !in.Multiline {
		purpose = purposePassword
	}
	hints = hintSpellcheck | hintWordCompletion
	if in.NoAutoCorrect {
		hints = hintNoSpellcheck
	}
	switch in.AutoCapitalize {
	case driver.AutoCapitalizeSentences:
		hints |= hintUppercaseSentences
	case driver.AutoCapitalizeWords:
		hints |= hintUppercaseWords
	case driver.AutoCapitalizeCharacters:
		hints |= hintUppercaseChars
	}
	return purpose, hints
}

// makeEditor makes v's editor and connects its signals.
func (w *window) makeEditor(v *view, multiline bool) {
	if v.editorNum == 0 {
		v.editorNum = editorNames.Add(1)
	}
	v.fs.ID, v.fs.Dispatch = v.id, func(ev driver.Event) {
		if !w.closing.Load() && !v.deleted {
			w.engine.Dispatch(ev)
		}
	}
	v.inputScrollApplied = 0
	v.lastInputScroll = driver.Point{}
	v.lastInputScrollMax = 0
	v.lastInputApplied = 0
	v.inputScrollReported = false
	firstView := firstChildView(v.widget)
	if multiline {
		// The placeholder is exposed on the text view itself (GTK_ACCESSIBLE_PROPERTY_PLACEHOLDER), so its drawn label stays out of AT-SPI.
		v.hint = newAccessibleWidget(gtkLabelGetType(), enumValue("role", placeholderLabelRole))
		gObjectRefSink(v.hint)
		gtkWidgetSetFocusable(v.hint, 0)
		gtkWidgetSetCanTarget(v.hint, 0)
		gtkLabelSetWrap(v.hint, 1)
		// At the top of the content box, where the text view's first line is: a label centers its lines in its box.
		gtkLabelSetYalign(v.hint, 0)
		gtkWidgetSetName(v.hint, cstr(editorName(v)+"-hint"))
		gtkWidgetInsertBefore(v.hint, v.widget, firstView)
		v.entry = gtkScrolledWindowNew()
		gObjectRefSink(v.entry)
		gtkScrolledWindowSetPolicy(v.entry, 2, 1) // never across, as needed down
		v.textView = gtkTextViewNew()
		gtkTextViewSetWrapMode(v.textView, 3) // words, then characters
		gtkTextViewSetAcceptsTab(v.textView, 0)
		gtkScrolledWindowSetChild(v.entry, v.textView)
		v.buffer = gtkTextViewGetBuffer(v.textView)
		w.entries[v.textView] = v
		w.entries[v.buffer] = v
		gSignalConnect(v.buffer, "changed", cbBufferChanged, w.handle)
		gSignalConnect(v.buffer, "insert-text", cbBufferInsert, w.handle)
		gSignalConnect(v.buffer, "delete-range", cbBufferDelete, w.handle)
		gSignalConnect(v.buffer, "mark-set", cbBufferMark, w.handle)
		gSignalConnect(v.textView, "preedit-changed", cbPreedit, w.handle)
		gSignalConnect(v.textView, "paste-clipboard", cbPasteClipboard, w.handle)
		// Added after GtkTextView's own focus controller so GTK's focus-out
		// tells the GtkIMContext to leave before our leave callback runs.
		focus := gtkEventControllerFocusNew()
		gSignalConnect(focus, "enter", cbEntryFocusEnter, w.handle)
		gSignalConnect(focus, "leave", cbEntryFocusLeave, w.handle)
		gtkWidgetAddController(v.textView, focus)
		w.entries[focus] = v
		v.vadj = gtkScrolledWindowGetVadjustment(v.entry)
		if v.vadj != 0 {
			w.entries[v.vadj] = v
			gSignalConnect(v.vadj, "value-changed", cbInputScroll, w.handle)
			gSignalConnect(v.vadj, "changed", cbInputScroll, w.handle)
		}
		keys := gtkEventControllerKeyNew()
		gtkEventControllerSetPropagationPhase(keys, propagationPhaseCapture)
		gSignalConnect(keys, "key-pressed", cbAreaKey, w.handle)
		gtkWidgetAddController(v.textView, keys)
		w.entries[keys] = v
		gtkWidgetSetName(v.textView, cstr(editorName(v)))
	} else {
		v.entry = gtkEntryNew()
		gObjectRefSink(v.entry)
		gSignalConnect(v.entry, "changed", cbEntryChanged, w.handle)
		gSignalConnect(v.entry, "activate", cbEntryActivate, w.handle)
		gSignalConnect(v.entry, "insert-text", cbEntryInsert, w.handle)
		gSignalConnect(v.entry, "delete-text", cbEntryDelete, w.handle)
		gSignalConnect(v.entry, "notify::cursor-position", cbEntrySelection, w.handle)
		gSignalConnect(v.entry, "notify::selection-bound", cbEntrySelection, w.handle)
		// The entry's text widget, not the entry, takes the focus. Adding our
		// focus controller after GtkText's own ensures GTK's focus-out runs
		// gtk_im_context_focus_out before our leave callback commits or blurs.
		if text := gtkEditableGetDelegate(v.entry); text != 0 {
			focus := gtkEventControllerFocusNew()
			gSignalConnect(focus, "enter", cbEntryFocusEnter, w.handle)
			gSignalConnect(focus, "leave", cbEntryFocusLeave, w.handle)
			gtkWidgetAddController(text, focus)
			w.entries[focus] = v
			gSignalConnect(text, "preedit-changed", cbPreedit, w.handle)
			gSignalConnect(text, "paste-clipboard", cbPasteClipboard, w.handle)
			w.entries[text] = v
		}
		gtkWidgetSetName(v.entry, cstr(editorName(v)))
	}
	// Hosted in the input's widget underneath any overlay children such as a Scrollbar host.
	gtkWidgetInsertBefore(v.entry, v.widget, firstView)
	w.entries[v.entry] = v
	v.editorFocusable = w.inputFocusWidget(v) != 0
	if v.provider == 0 {
		v.provider = gtkCssProviderNew()
		gtkStyleContextAddForDisplay(gdkDisplayGetDefault(), v.provider, 800)
		editorProviders.Add(1)
	}
}

// dropEditor unparents and releases v's editor.
func (w *window) dropEditor(v *view) {
	if w.focus == v {
		w.focus = nil
	}
	v.preedit.Reset()
	for k, e := range w.entries {
		if e == v {
			delete(w.entries, k)
		}
	}
	for _, p := range []*uintptr{&v.entry, &v.hint} {
		if *p != 0 {
			w.unparentWidget(*p)
			gObjectUnref(*p)
			*p = 0
		}
	}
	v.textView, v.buffer, v.vadj = 0, 0, 0
	v.editorFocusable = false
	v.langTag, v.keepAllTag = 0, 0
	v.riseTags = nil
	v.editorPlaceholder.reset()
}

// setWidgetLanguage sets or clears a PangoAttrList carrying language (and, for Korean multiline placeholder labels, keep-all word breaks) on a GtkLabel or GtkEntry.
func setWidgetLanguage(widget uintptr, language, text string, label bool) {
	if language == "" {
		if label {
			gtkLabelSetAttributes(widget, 0)
		} else {
			gtkEntrySetAttributes(widget, 0)
		}
		return
	}
	list := pangoAttrListNew()
	if attr := pangoAttrLanguageNew(pangoLanguageFromString(cstr(language))); attr != 0 {
		setAttributeRange(attr, 0, ^uint32(0))
		pangoAttrListInsert(list, attr)
	}
	if label && driver.KeepAllWords(language) && text != "" {
		for _, r := range driver.KeepAllWordRanges(text) {
			if attr := pangoAttrAllowBreaksNew(0); attr != 0 {
				setAttributeRange(attr, uint32(r[0]), uint32(r[1]))
				pangoAttrListInsert(list, attr)
			}
		}
	}
	if label {
		gtkLabelSetAttributes(widget, list)
	} else {
		gtkEntrySetAttributes(widget, list)
	}
	pangoAttrListUnref(list)
}

// applyBufferStyle updates language, word breaks and baselines after edits and reflow.
func (w *window) applyBufferStyle(v *view, text string) {
	lang := v.input.Style.Font.Language
	var start, end textIter
	gtkTextBufferGetBounds(v.buffer, &start, &end)
	w.alignBuffer(v, text, &start, &end)
	if lang != "" {
		if v.langTag == 0 {
			tag := gtkTextTagNew(nil)
			gtkTextTagTableAdd(gtkTextBufferGetTagTable(v.buffer), tag)
			gObjectUnref(tag)
			v.langTag = tag
		}
		gObjectSetStr(v.langTag, cstr("language"), cstr(lang), 0)
		gtkTextBufferApplyTag(v.buffer, v.langTag, &start, &end)
	} else if v.langTag != 0 {
		gObjectSetBool(v.langTag, cstr("language-set"), 0, 0)
		gtkTextBufferRemoveTag(v.buffer, v.langTag, &start, &end)
	}
	if v.keepAllTag != 0 {
		gtkTextBufferRemoveTag(v.buffer, v.keepAllTag, &start, &end)
	}
	if driver.KeepAllWords(lang) {
		ranges := keepAllRuneRanges(text)
		if len(ranges) > 0 {
			if v.keepAllTag == 0 {
				tag := gtkTextTagNew(nil)
				gObjectSetBool(tag, cstr("allow-breaks"), 0, 0)
				gtkTextTagTableAdd(gtkTextBufferGetTagTable(v.buffer), tag)
				gObjectUnref(tag)
				v.keepAllTag = tag
			}
			var a, b textIter
			for _, r := range ranges {
				gtkTextBufferGetIterAtOffset(v.buffer, &a, int32(r[0]))
				gtkTextBufferGetIterAtOffset(v.buffer, &b, int32(r[1]))
				gtkTextBufferApplyTag(v.buffer, v.keepAllTag, &a, &b)
			}
		}
	}
}

// releaseEditor lets a deleted input's editor and CSS go.
func (w *window) releaseEditor(v *view) {
	if v.provider != 0 {
		gtkStyleContextRemoveDisplay(gdkDisplayGetDefault(), v.provider)
		gObjectUnref(v.provider)
		editorProviders.Add(-1)
		v.provider = 0
	}
	if v.entry != 0 {
		w.dropEditor(v)
	}
}

// styleEntry reloads the editor's CSS from its input configuration.
func (w *window) styleEntry(v *view) {
	if v.provider != 0 {
		gtkCssProviderLoadFromString(v.provider, cstr(entryStyle(v)))
	}
}

// editorText is the text v's editor holds.
func (w *window) editorText(v *view) string {
	if v.buffer != 0 {
		var start, end textIter
		gtkTextBufferGetBounds(v.buffer, &start, &end)
		p := gtkTextBufferGetText(v.buffer, &start, &end, 0)
		s := goString(p)
		gFree(p)
		return s
	}
	if v.entry != 0 {
		return goString(gtkEditableGetText(v.entry))
	}
	return ""
}

// setText sets the editor's text, reporting nothing, keeping the caret
// where it was, or at the end if it was there.
func (w *window) setText(v *view, text string) {
	old := w.editorText(v)
	if old == text {
		return
	}
	oldLen := utf8.RuneCountInString(old)
	_, oldEnd := w.selection(v)
	v.setting = true
	if v.buffer != 0 {
		gtkTextBufferSetText(v.buffer, cstr(text), -1)
	} else {
		gtkEditableSetText(v.entry, cstr(text))
	}
	newLen := utf8.RuneCountInString(text)
	at := min(oldEnd, newLen)
	if oldEnd >= oldLen {
		at = newLen
	}
	if v.buffer != 0 {
		var it textIter
		gtkTextBufferGetIterAtOffset(v.buffer, &it, int32(at))
		gtkTextBufferSelectRange(v.buffer, &it, &it)
		runtime.KeepAlive(&it)
	} else {
		gtkEditableSelectRegion(v.entry, int32(at), int32(at))
	}
	v.setting = false
	u := unitsOf(text, at)
	v.fs.SetSelection(driver.TextRange{Start: u, End: u})
	w.updateHint(v)
}

// updateHint shows a text view's placeholder while its text and IME preedit are empty.
func (w *window) updateHint(v *view) {
	if v.hint != 0 {
		v.showHint(w.editorText(v))
	}
}

func (v *view) showHint(text string) {
	gtkWidgetSetVisible(v.hint, boolInt(shouldShowHint(v.input.Placeholder, text, v.preedit.Active())))
}

// setValue sets an input's text unless the user edited it after edit
// number count; during a preedit it waits for its end.
func (w *window) setValue(v *view, value string, count uint32) {
	if v.entry != 0 && v.fs.Value(value, count) {
		w.setText(v, value)
	}
}

// selection is the editor's selection in characters.
func (w *window) selection(v *view) (start, end int) {
	if v.buffer != 0 {
		var s, e textIter
		gtkTextBufferGetSelectionBound(v.buffer, &s, &e)
		so, eo := int(gtkTextIterGetOffset(uintptr(unsafe.Pointer(&s)))), int(gtkTextIterGetOffset(uintptr(unsafe.Pointer(&e))))
		runtime.KeepAlive(&s)
		runtime.KeepAlive(&e)
		return so, eo
	}
	var s, e int32
	gtkEditableGetSelectionBounds(v.entry, &s, &e)
	return int(min(s, e)), int(max(s, e))
}

// unitsOf converts n characters of text to UTF-16 units, and charsOf
// back.
func unitsOf(text string, n int) int {
	i := 0
	for b := range text {
		if i == n {
			return driver.UTF16Units(text, b)
		}
		i++
	}
	return driver.UTF16Len(text)
}

func charsOf(text string, units int) int {
	return utf8.RuneCountInString(text[:driver.UTF16Offset(text, units)])
}

// selectRange is ItemSelection.
func (w *window) selectRange(v *view, r driver.TextRange) {
	if v.entry == 0 {
		return
	}
	text := w.editorText(v)
	start, end := charsOf(text, max(r.Start, 0)), charsOf(text, max(r.End, r.Start))
	v.setting = true
	if v.buffer != 0 {
		var s, e textIter
		gtkTextBufferGetIterAtOffset(v.buffer, &s, int32(end))
		gtkTextBufferGetIterAtOffset(v.buffer, &e, int32(start))
		gtkTextBufferSelectRange(v.buffer, &s, &e)
	} else {
		gtkEditableSelectRegion(v.entry, int32(start), int32(end))
	}
	v.setting = false
	v.fs.SetSelection(driver.TextRange{Start: unitsOf(text, start), End: unitsOf(text, end)})
}

// reportSelection reports the user's selection in UTF-16 units.
func (w *window) reportSelection(v *view) {
	if !v.setting {
		w.caretMoved(v)
	}
	if v.setting || v.entry == 0 || !v.fs.Events.Has(driver.EventSelectionChange) {
		return
	}
	text := w.editorText(v)
	s, e := w.selection(v)
	v.fs.Selected(driver.TextRange{Start: unitsOf(text, s), End: unitsOf(text, e)})
}

// edited reports the user's edit.
func (w *window) edited(v *view) {
	text := w.editorText(v)
	if v.buffer != 0 {
		w.applyBufferStyle(v, text)
		v.showHint(text)
	}
	if v.setting {
		return
	}
	if v.fs.Edited(text) {
		v.preedit.Edited()
	}
	w.reportSelection(v)
}

// focusedEntry returns the input with keyboard focus, or nil.
func (w *window) focusedEntry() *view { return w.focus }

// focusEntry moves keyboard focus to v's editor without selecting a
// single-line field's text, or away from the focused one when v is nil.
func (w *window) focusEntry(v *view) {
	w.setControlFocus(nil)
	if v != nil && v.entry != 0 {
		w.setEditorFocusable(v, true)
		if v.textView != 0 {
			gtkWidgetGrabFocus(v.textView)
		} else {
			gtkEntryGrabFocusWithoutSelecting(v.entry)
		}
		return
	}
	if top := w.toplevel(); top != 0 {
		gtkWindowSetFocus(top, 0)
	}
}

// editorOf returns the live input an editor's signal came from.
func editorOf(widget, data uintptr) (*window, *view) {
	w := windowOf(data)
	if w == nil || w.closing.Load() {
		return nil, nil
	}
	v := w.entries[widget]
	if v == nil || v.deleted {
		return nil, nil
	}
	return w, v
}

// entryChangedCallback reports a user's edit of a field.
func entryChangedCallback(entry uintptr, data uintptr) {
	if w, v := editorOf(entry, data); v != nil {
		w.edited(v)
	}
}

// entryActivateCallback is Return in a field.
func entryActivateCallback(entry uintptr, data uintptr) {
	if w, v := editorOf(entry, data); v != nil {
		if _, blur := v.fs.Return(w.editorText(v), false); blur {
			w.focusEntry(nil)
		}
	}
}

// insertion answers whether the user may insert text, reporting its key:
// a cut insertion is made here instead.
func (w *window) insertion(v *view, text string, insert func(kept string)) bool {
	if v.setting || v.clipping {
		return true
	}
	kept, ok, whole := v.fs.Insert(w.editorText(v), 0, text)
	if whole {
		return true
	}
	if ok && kept != "" {
		v.clipping = true
		insert(kept)
		v.clipping = false
	}
	return false
}

func entryInsertCallback(entry uintptr, text uintptr, length int32, position uintptr, data uintptr) {
	w, v := editorOf(entry, data)
	if v == nil {
		return
	}
	s := goString(text)
	if length >= 0 && int(length) < len(s) {
		s = s[:length]
	}
	if !w.insertion(v, s, func(kept string) { gtkEditableInsertText(entry, cstr(kept), -1, position) }) {
		gSignalStopEmissionByName(entry, cstr("insert-text"))
	}
}

func entryDeleteCallback(entry uintptr, start, end int32, data uintptr) {
	if _, v := editorOf(entry, data); v != nil && !v.setting && end != start {
		v.fs.Key("Backspace")
	}
}

func entrySelectionCallback(entry uintptr, pspec uintptr, data uintptr) {
	if w, v := editorOf(entry, data); v != nil {
		w.reportSelection(v)
	}
}

// editorHasFocus reports whether editor still owns keyboard focus. During
// focus-out GTK updates the window's focus widget and clears has-focus
// before or as GtkText/GtkTextView notifies its GtkIMContext, so a
// preedit-changed("") from focus-out sees false while a user cancelling
// preedit while focused sees true.
func (w *window) editorHasFocus(v *view, editor uintptr) bool {
	if w.focus != v || editor == 0 || gtkWidgetHasFocus(editor) == 0 {
		return false
	}
	if top := w.toplevel(); top != 0 {
		if f := gtkWindowGetFocus(top); f != editor && f != v.entry {
			return false
		}
	}
	return true
}

// commitEditorText inserts text over any selection or at the caret through
// GTK's editing APIs so MaxLength, SingleLine and EventChangeText run normally.
func (w *window) commitEditorText(v *view, text string) {
	if text == "" || v.entry == 0 || v.input.Readonly || v.input.Disabled {
		return
	}
	if v.textView != 0 {
		gtkTextBufferDeleteSelection(v.buffer, 1, 1)
		gtkTextBufferInsertAtCursor(v.buffer, cstr(text), -1)
		return
	}
	gtkEditableDeleteSelection(v.entry)
	at := gtkEditableGetPosition(v.entry)
	gtkEditableInsertText(v.entry, cstr(text), int32(len(text)), uintptr(unsafe.Pointer(&at)))
	gtkEditableSetPosition(v.entry, at)
}

// finishPreedit commits any uncommitted preedit text and ends the active
// composition before the editor blurs or stops taking text.
func (w *window) finishPreedit(v *view) {
	if commit, _ := v.preedit.Finish(); commit != "" {
		w.commitEditorText(v, commit)
	}
	if value, apply := v.fs.Compose(false, "", nil, w.editorText(v)); apply {
		w.setText(v, value)
	}
	w.updateHint(v)
}

// preeditCallback follows an input method's preedit: its end applies a
// value the app set while it lasted, or defers to leave when focus is going.
func preeditCallback(widget uintptr, preedit uintptr, data uintptr) {
	w, v := editorOf(widget, data)
	if v == nil {
		return
	}
	text := goString(preedit)
	// Only defer to leave when v is the currently focused editor; otherwise
	// no leave callback will follow to finish a deferred preedit.
	focused := w.focus != v || w.editorHasFocus(v, widget)
	switch v.preedit.Changed(text, focused) {
	case preeditUpdate:
		if value, apply := v.fs.Compose(true, text, nil, w.editorText(v)); apply {
			w.setText(v, value)
		}
		w.updateHint(v)
	case preeditEnd:
		if value, apply := v.fs.Compose(false, "", nil, w.editorText(v)); apply {
			w.setText(v, value)
		}
		w.updateHint(v)
	}
}

func bufferChangedCallback(buffer uintptr, data uintptr) {
	if w, v := editorOf(buffer, data); v != nil {
		w.edited(v)
	}
}

func bufferInsertCallback(buffer uintptr, iter uintptr, text uintptr, length int32, data uintptr) {
	w, v := editorOf(buffer, data)
	if v == nil {
		return
	}
	s := goString(text)
	if length >= 0 && int(length) < len(s) {
		s = s[:length]
	}
	if !w.insertion(v, s, func(kept string) { gtkTextBufferInsert(buffer, iter, cstr(kept), -1) }) {
		gSignalStopEmissionByName(buffer, cstr("insert-text"))
	}
}

func bufferDeleteCallback(buffer uintptr, start, end uintptr, data uintptr) {
	if _, v := editorOf(buffer, data); v != nil && !v.setting && gtkTextIterGetOffset(start) != gtkTextIterGetOffset(end) {
		v.fs.Key("Backspace")
	}
}

func bufferMarkCallback(buffer uintptr, iter uintptr, mark uintptr, data uintptr) {
	if w, v := editorOf(buffer, data); v != nil {
		w.reportSelection(v)
	}
}

// areaKeyCallback answers Return in a text view: it breaks the line
// unless SubmitBehavior submits, and Shift or Alt with it always break.
func areaKeyCallback(controller uintptr, keyval, keycode, state uint32, data uintptr) int32 {
	w, v := editorOf(controller, data)
	if w != nil && w.ignoreTestInput() {
		return 1
	}
	if v == nil || keyval != gdkReturn && keyval != gdkKPEnter || v.fs.Composing() {
		return 0
	}
	insert, blur := v.fs.Return(w.editorText(v), state&(gdkShift|gdkAlt) != 0)
	if insert {
		return 0
	}
	if blur {
		w.focusEntry(nil)
	}
	return 1
}

// entryFocusEnterCallback reports an editor taking keyboard focus.
func entryFocusEnterCallback(controller, data uintptr) {
	w, v := editorOf(controller, data)
	if v == nil || w.focus == v {
		return
	}
	w.setControlFocus(nil)
	w.focus = v
	w.keyMatcher.Reset()
	if v.events.Has(driver.EventFocus) {
		w.engine.Dispatch(driver.Event{Kind: driver.EventFocus, ID: v.id})
	}
	w.caretMoved(v)
}

// entryFocusLeaveCallback reports an editor losing keyboard focus, after
// GTK's own focus controller has notified the editor's GtkIMContext. Any
// uncommitted preedit is committed and the composition ended before EventBlur.
func entryFocusLeaveCallback(controller, data uintptr) {
	w, v := editorOf(controller, data)
	if v == nil || w.focus != v {
		return
	}
	w.focus = nil
	w.keyMatcher.Reset()
	w.finishPreedit(v)
	if v.events.Has(driver.EventBlur) {
		w.engine.Dispatch(driver.Event{Kind: driver.EventBlur, ID: v.id})
	}
}

func (w *window) inputScrollMetrics(v *view) (offset driver.Point, maxY driver.Points) {
	if v.vadj == 0 {
		return driver.Point{}, 0
	}
	lower := gtkAdjustmentGetLower(v.vadj)
	upper := gtkAdjustmentGetUpper(v.vadj)
	page := gtkAdjustmentGetPageSize(v.vadj)
	val := gtkAdjustmentGetValue(v.vadj)
	offset = driver.Point{Y: driver.Points(max(val-lower, 0))}
	if w.editorText(v) == "" {
		return offset, 0
	}
	maxY = driver.Points(max(upper-lower-page, 0))
	return offset, maxY
}

func (w *window) reportInputScroll(v *view, force bool) {
	if v.textView == 0 || v.vadj == 0 || v.deleted || w.closing.Load() || w.engine == nil {
		return
	}
	offset, maxY := w.inputScrollMetrics(v)
	if !force && v.inputScrollReported && offset == v.lastInputScroll && maxY == v.lastInputScrollMax && v.inputScrollApplied == v.lastInputApplied {
		return
	}
	v.inputScrollReported = true
	v.lastInputScroll = offset
	v.lastInputScrollMax = maxY
	v.lastInputApplied = v.inputScrollApplied
	frame := v.frame.Size
	w.engine.Dispatch(driver.Event{
		Kind:  driver.EventScroll,
		ID:    v.id,
		Point: offset,
		Size:  driver.Size{Width: frame.Width, Height: frame.Height + maxY},
		Count: v.inputScrollApplied,
	})
}

func (w *window) scrollInputTo(v *view, p driver.Point) {
	if v.textView == 0 || v.vadj == 0 {
		return
	}
	v.inputScrollApplied++
	lower := gtkAdjustmentGetLower(v.vadj)
	upper := gtkAdjustmentGetUpper(v.vadj)
	page := gtkAdjustmentGetPageSize(v.vadj)
	maxY := max(upper-lower-page, 0)
	target := lower + min(max(float64(p.Y), 0), maxY)
	gtkAdjustmentSetValue(v.vadj, target)
	if v.lastInputApplied != v.inputScrollApplied {
		w.reportInputScroll(v, true)
	}
}

func (w *window) wheelInput(v *view, dy float64, eased bool) bool {
	if v.textView == 0 || v.vadj == 0 || dy == 0 {
		return false
	}
	lower := gtkAdjustmentGetLower(v.vadj)
	upper := gtkAdjustmentGetUpper(v.vadj)
	page := gtkAdjustmentGetPageSize(v.vadj)
	cur := gtkAdjustmentGetValue(v.vadj)
	if eased {
		dy *= float64(wheelNotchStep(driver.Points(page)))
	}
	maxY := max(upper-lower-page, 0)
	next := lower + min(max(cur-lower+dy, 0), maxY)
	if next == cur {
		return false
	}
	gtkAdjustmentSetValue(v.vadj, next)
	return true
}

func inputScrollCallback(adj uintptr, data uintptr) {
	if w, v := editorOf(adj, data); v != nil {
		w.reportInputScroll(v, false)
	}
}

// settleInputScroll lets multiline editor v's text view take its new
// height b. GTK's text view leaves its vertical adjustment alone as it is
// allocated while a scroll to the caret animates, and nothing updates
// the adjustment after the animation: a field that grows a line as the
// caret moves to it keeps its old page size and goes on scrolling toward
// the caret in it, its first line out of view. Ending the animation and
// allocating the text view again sizes the page and clamps the scroll.
func (w *window) settleInputScroll(v *view, b driver.Bounds) {
	if v.vadj == 0 || v.textView == 0 {
		return
	}
	height := gtkWidgetGetHeight(v.textView)
	if height <= 0 || gtkAdjustmentGetPageSize(v.vadj) == float64(height) {
		return
	}
	gtkAdjustmentSetValue(v.vadj, gtkAdjustmentGetValue(v.vadj))
	gtkWidgetQueueAllocate(v.textView)
	allocateNative(v.entry, b)
}
