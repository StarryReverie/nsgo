package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// Services the platform performs for the app, asked for with command
// items and answered with events.

var alertDismissLabelLookup atomic.Pointer[func(lang string) string]

// SetAlertDismissLabelLookup sets how ShowAlert looks up the localized label for the default dismissal button of an alert shown with no actions in lang (a BCP 47 tag, "" for English); nil resets to the built-in labels, 好 in Simplified Chinese and OK in the rest. Package desktop/locales registers its catalog as it initializes; where it is not linked, as in mini programs, the built-in labels say the same in its languages.
func SetAlertDismissLabelLookup(lookup func(lang string) string) {
	if lookup == nil {
		alertDismissLabelLookup.Store(nil)
		return
	}
	alertDismissLabelLookup.Store(&lookup)
}

func alertDismissLabel(lang string) string {
	if fn := alertDismissLabelLookup.Load(); fn != nil {
		if label := (*fn)(lang); label != "" {
			return label
		}
	}
	return driver.AlertDismissLabel(lang)
}

// ShowAlert is the core's part of base.ShowAlertDialog, which apps use: it shows a native alert and calls done with the index of the button chosen, or -1 when it was dismissed without one. When a.Actions is empty, ShowAlert supplies one localized dismissal button in the app's language, sets Cancelable, and calls done with -1 whether that button is pressed or the alert is dismissed. done runs even when the owner that showed the alert is gone, such as a closed menu. A confined owner shows one only as Scope.Confine allows, else done gets -1 at once.
func (cx *Scope) ShowAlert(a AlertConfig, done func(index int)) {
	t := cx.tree()
	if t == nil {
		panic("core: ShowAlert needs a mounted tree")
	}
	if !t.confinedMay(cx.current(), refusedPresent, askedToPresent) {
		if done != nil {
			done(-1)
		}
		return
	}
	synthetic := len(a.Actions) == 0
	if synthetic {
		a.Actions = []AlertAction{{Label: alertDismissLabel(t.shownLanguage()), Role: AlertDefault}}
		a.Cancelable = true
	}
	t.alertID++
	a.ID = t.alertID
	if t.alerts == nil {
		t.alerts = map[uint32]alertWait{}
	}
	t.alerts[a.ID] = alertWait{owner: cx.current(), done: done, synthetic: synthetic}
	enableService(t, driver.AlertEnabler.EnableAlerts)
	t.commands = append(t.commands, driver.MountItem{Kind: driver.ItemAlert, Payload: &a})
	t.changed = true
}

type alertWait struct {
	owner     *Scope
	done      func(int)
	synthetic bool
}

func (t *Tree) answerAlert(id uint32, index int) {
	w, ok := t.alerts[id]
	if !ok {
		return
	}
	delete(t.alerts, id)
	if w.synthetic {
		index = -1
	}
	owner := w.owner
	if owner.Disposed() {
		owner = t.root
	}
	if w.done != nil {
		t.within(owner, func() { w.done(index) })
	}
}

// wait is a request the platform answers with an event.
type wait struct {
	owner       *Scope
	done        func(driver.Event)
	preflight   func(path string, attempt uint32)
	saveAttempt uint32
}

// request numbers item, sends it and calls done with the event that
// answers it, under the current owner, or the root's when that owner is
// gone by then.
func (t *Tree) request(cx *Scope, item driver.MountItem, done func(driver.Event)) uint32 {
	return t.requestFor(cx.current(), item, done)
}

// requestFor is request under owner.
func (t *Tree) requestFor(owner *Scope, item driver.MountItem, done func(driver.Event)) uint32 {
	t.alertID++
	item.Count = t.alertID
	if t.waits == nil {
		t.waits = map[uint32]wait{}
	}
	t.waits[item.Count] = wait{owner: owner, done: done}
	t.commands = append(t.commands, item)
	t.changed = true
	return item.Count
}

// answerSavePreflight checks one chosen destination and keeps the wait for
// the final result. Like answer, it uses the root if the requesting owner closed.
func (t *Tree) answerSavePreflight(ev driver.Event) {
	w := t.waits[ev.Count]
	if w.preflight == nil {
		return
	}
	attempt, _ := ev.Data.(uint32)
	if attempt != 0 && attempt <= w.saveAttempt {
		return
	}
	check := w.preflight
	if attempt == 0 {
		w.preflight = nil
	}
	w.saveAttempt = attempt
	t.waits[ev.Count] = w
	owner := w.owner
	if owner.Disposed() {
		owner = t.root
	}
	t.within(owner, func() { check(ev.Text, attempt) })
}

// answer runs the wait ev answers, once.
func (t *Tree) answer(ev driver.Event) {
	w, ok := t.waits[ev.Count]
	if !ok {
		return
	}
	delete(t.waits, ev.Count)
	owner := w.owner
	if owner.Disposed() {
		owner = t.root
	}
	t.within(owner, func() { w.done(ev) })
}

// DismissKeyboard takes focus away from the focused text field, hiding the software keyboard. Under a confined owner it does only as Scope.Confine allows.
func (cx *Scope) DismissKeyboard() {
	if t := cx.tree(); t != nil && t.mayMoveFocus(cx.current()) {
		t.commands = append(t.commands, driver.MountItem{Kind: driver.ItemDismissKeyboard})
		t.changed = true
	}
}

// ClearTextSelection clears any active selectable-text highlight on the
// window and cancels any in-progress text-selection drag.
func (cx *Scope) ClearTextSelection() {
	if t := cx.tree(); t != nil {
		t.commands = append(t.commands, driver.MountItem{Kind: driver.ItemClearTextSelection})
		t.changed = true
	}
}

// ClipboardOptions say how SetClipboard puts its text on the clipboard.
type ClipboardOptions struct {
	// Sensitive marks the text a secret, such as a password or a token: clipboard history, clipboard managers, other devices and the system's previews of it leave it out where the platform has a way to say so. iOS keeps it on the device (UIPasteboard's local-only option); macOS marks it concealed and transient (nspasteboard.org's types) and keeps it off other devices (Universal Clipboard); Android marks it sensitive (ClipDescription.EXTRA_IS_SENSITIVE, which Android 13 and later honor); Windows keeps it out of the clipboard's history, its cloud sync and clipboard monitors; Linux sets x-kde-passwordManagerHint, which KDE's Klipper and other managers honor. The web, HarmonyOS and mini programs put it on the clipboard unmarked.
	Sensitive bool
	// Expire, when positive, empties the clipboard that long after the write if it still holds the text, so whatever was copied since stays, and the app's next clipboard write, of the same text too, cancels it. The engine does it while the app runs, whichever of its windows copied; on Android, which lets an app check the clipboard only while one of its windows has the input focus, an expiry that falls while the app is in the background empties it once the app returns to the foreground. No platform but iOS expires an item itself; on iOS the item also carries the expiration (UIPasteboard's expiration date), which holds if the app is suspended or ends.
	Expire time.Duration
}

// SetClipboard puts text on the system clipboard, replacing what it
// holds, as opts, at most one, say.
func (cx *Scope) SetClipboard(text string, opts ...ClipboardOptions) {
	t := cx.tree()
	if t == nil || cx.denied(serviceClipboard, "") {
		return
	}
	var o ClipboardOptions
	if len(opts) > 0 {
		o = opts[0]
	}
	expire := max(o.Expire, 0)
	if text == "" {
		expire = 0
	}
	t.commands = append(t.commands, driver.MountItem{Kind: driver.ItemSetClipboard, Value: text, On: o.Sensitive, Time: expire})
	t.changed = true
	t.rt.clipboardWritten()
	if expire > 0 {
		t.rt.expireClipboard(t, text, expire)
	}
}

// clipboardWritten cancels the expiry of the app's last clipboard write, which a write replaces.
func (rt *runtime) clipboardWritten() {
	if stop := rt.clipboardExpiry; stop != nil {
		rt.clipboardExpiry = nil
		stop()
	}
}

// expireClipboard arms the expiry of the text t just put on the clipboard. The graph's root holds the timer, as the clipboard is the app's: it outlives the scope and the window that copied, and when that window has closed, an open one sends the clear.
func (rt *runtime) expireClipboard(t *Tree, text string, expire time.Duration) {
	rt.run(rt.root, func() {
		rt.clipboardExpiry = rt.root.AfterFunc(expire, func() {
			rt.clipboardExpiry = nil
			if to := rt.clipboardTree(t); to != nil {
				to.commands = append(to.commands, driver.MountItem{Kind: driver.ItemClearClipboard, Value: text})
				to.changed = true
			}
		})
	})
}

// clipboardTree is the tree to send an app-wide clipboard command through: prefer while its window is open, else an open window's, else a tree still the app's without one, nil once there is none.
func (rt *runtime) clipboardTree(prefer *Tree) *Tree {
	if !prefer.closed && prefer.window != nil {
		return prefer
	}
	if rt.tree != nil && !rt.tree.closed && rt.tree.window != nil {
		return rt.tree
	}
	for _, o := range rt.surfaces {
		if !o.closed && o.window != nil {
			return o
		}
	}
	if !prefer.closed {
		return prefer
	}
	if rt.tree != nil && !rt.tree.closed {
		return rt.tree
	}
	return nil
}

// SetClipboardImage puts the image data encodes on the system clipboard,
// replacing what it holds: PNG, JPEG, GIF or WebP bytes, as
// ReadClipboardImage gives them or an ImageSource holds them.
func (cx *Scope) SetClipboardImage(data []byte) {
	if t := cx.tree(); t != nil && len(data) > 0 && !cx.denied(serviceClipboard, "") {
		enableService(t, driver.ClipboardImageEnabler.EnableClipboardImages)
		t.commands = append(t.commands, driver.MountItem{Kind: driver.ItemSetClipboardImage, Payload: data})
		t.changed = true
		t.rt.clipboardWritten()
	}
}

func (cx *Scope) readClipboard(what driver.ClipboardRead, done func(driver.Event)) {
	if t := cx.tree(); t != nil && !cx.denied(serviceClipboard, "") {
		t.request(cx, driver.MountItem{Kind: driver.ItemReadClipboard, Clipboard: what}, done)
	}
}

// ReadClipboard calls done with the clipboard's text, "" when it holds
// none. On iOS, reading it may show the system's paste notice.
func (cx *Scope) ReadClipboard(done func(text string)) {
	cx.readClipboard(driver.ClipboardReadText, func(ev driver.Event) { done(ev.Text) })
}

// HasClipboardText calls done with whether the clipboard holds text,
// without reading it, so iOS shows no paste notice.
func (cx *Scope) HasClipboardText(done func(bool)) {
	cx.readClipboard(driver.ClipboardReadHasText, func(ev driver.Event) { done(ev.Finished) })
}

// ReadClipboardImage calls done with the clipboard's image as a PNG, or
// ok false when it holds none. An image it cannot read, or whose PNG is
// over MaxClipboardImage bytes (CodeQuotaExceeded), fails. On iOS,
// reading it may show the system's paste notice.
func (cx *Scope) ReadClipboardImage(done func(img ClipboardImage, ok bool, err error)) {
	if t := cx.tree(); t != nil {
		enableService(t, driver.ClipboardImageEnabler.EnableClipboardImages)
	}
	cx.readClipboard(driver.ClipboardReadImage, func(ev driver.Event) {
		img, _ := ev.Data.(*driver.ClipboardImage)
		switch {
		case img == nil:
			done(ClipboardImage{}, false, nil)
		case img.Err != "":
			done(ClipboardImage{}, false, fmt.Errorf("nsgo: the clipboard's image cannot be read: %s", img.Err))
		case img.TooLarge > 0:
			done(ClipboardImage{}, false, &Error{Code: CodeQuotaExceeded,
				Message: fmt.Sprintf("nsgo: the clipboard's image is %d bytes as a PNG, over %d", img.TooLarge, MaxClipboardImage)})
		case len(img.PNG) == 0:
			done(ClipboardImage{}, false, nil)
		default:
			done(*img, true, nil)
		}
	})
}

// HasClipboardImage calls done with whether the clipboard holds an
// image, without reading it.
func (cx *Scope) HasClipboardImage(done func(bool)) {
	cx.readClipboard(driver.ClipboardReadHasImage, func(ev driver.Event) { done(ev.Finished) })
}

// ReadClipboardFiles calls done with the file: URLs of the local files on the clipboard, such as files copied in a file manager, which FileFromURL opens, none when it holds none.
func (cx *Scope) ReadClipboardFiles(done func(uris []string)) {
	cx.readClipboard(driver.ClipboardReadFiles, func(ev driver.Event) { done(ev.URIs) })
}

// Announce has the screen reader say text. A confined owner's is said only as Scope.Confine allows, else dropped.
func (cx *Scope) Announce(text string) {
	if t := cx.tree(); t != nil && t.confinedMay(cx.current(), refusedAnnounce, "asked the screen reader to speak") {
		t.commands = append(t.commands, driver.MountItem{Kind: driver.ItemAnnounce, Value: text})
		t.changed = true
	}
}

// SelectInputSource selects the enabled keyboard input source of id, as
// Input's InputSource does, remembering the one it replaces. An id is the platform's: a Text Input Sources ID on macOS
// ("com.apple.keylayout.ABC"), a keyboard layout ID on Windows
// ("00000409"), and a Fcitx 5 input method ("keyboard-us") or an IBus
// engine ("xkb:us::eng") on Linux. Phones and the web ignore it.
func (cx *Scope) SelectInputSource(id string) {
	if t := cx.tree(); t != nil {
		t.selectInputSource(id)
	}
}

// selectInputSource is SelectInputSource's on t.
func (t *Tree) selectInputSource(id string) {
	t.commands = append(t.commands, driver.MountItem{Kind: driver.ItemInputSource, Value: id})
	t.changed = true
}

// RestoreInputSource goes back to the source SelectInputSource replaced,
// unless the user chose another since.
func (cx *Scope) RestoreInputSource() { cx.SelectInputSource("") }

// MaxURLLength is the longest URL OpenURL opens, in bytes: a mailto:
// link with a body fits.
const MaxURLLength = driver.MaxURLLength

// CheckURL reports why OpenURL would refuse u: it must be absolute, at
// most MaxURLLength bytes, without spaces or control characters, a web
// address with a host, and of a scheme that opens another app, not
// javascript:, vbscript:, data:, blob:, file:, about:, asset:, search-ms:,
// search:, ms-msdt: or ms-officecmd:.
func CheckURL(u string) error { return driver.CheckURL(u) }

// CheckLinkURL reports why u is refused as a link from untrusted content:
// u must satisfy CheckURL and its scheme (compared case-insensitively) must
// be http, https, mailto, tel, one of the app's nsgo.yaml url_schemes, or
// listed in extra.
func CheckLinkURL(u string, extra ...string) error {
	schemes := appSchemes()
	if len(schemes) == 0 {
		return driver.CheckLinkURL(u, extra...)
	}
	if len(extra) == 0 {
		return driver.CheckLinkURL(u, schemes...)
	}
	all := make([]string, 0, len(schemes)+len(extra))
	all = append(all, schemes...)
	all = append(all, extra...)
	return driver.CheckLinkURL(u, all...)
}

// RegisterFont registers the font file data (TrueType, OpenType or a collection) with the platform, so text finds its families as a Style's FontFamily names them, as nsgo.Fonts' are, and prepares the text shown and records the canvases shown again once the font is available: call it before the text that uses it shows. When the file's family names can be read, only views referencing those families or relying on fallback fonts are invalidated; otherwise every tree falls back to full invalidation. Without a platform that registers fonts as the app runs (a headless test's) it does nothing.
func (cx *Scope) RegisterFont(data []byte) error {
	t := cx.tree()
	if t == nil {
		return nil
	}
	fr, ok := t.text.(driver.FontRegistrar)
	if !ok {
		return nil
	}
	if err := fr.RegisterFont(data); err != nil {
		return err
	}
	families := driver.FontDataFamilies(data)
	invalidateTreesForFonts(cx.rt, t, families)
	return nil
}

func invalidateTreesForFonts(rt *runtime, origin *Tree, families []string) {
	invalidate := func(tr *Tree) {
		if len(families) > 0 {
			tr.fontsChangedFor(families)
		} else {
			tr.FontsChanged()
		}
	}
	if rt == nil {
		if origin != nil {
			invalidate(origin)
		}
		return
	}
	seenOrigin := false
	if rt.tree != nil {
		invalidate(rt.tree)
		seenOrigin = rt.tree == origin
	}
	for _, sub := range rt.surfaces {
		if sub == nil || sub == rt.tree {
			continue
		}
		invalidate(sub)
		if sub == origin {
			seenOrigin = true
		}
	}
	if origin != nil && !seenOrigin {
		invalidate(origin)
	}
}

const fontFallbackKey = ""

// appendFontDepKeys appends the normalized dependency keys for CSS fontFamily
// list familyList to dst without duplicates. A list with no named family (empty
// or generic-only) adds fontFallbackKey so system/fallback views still update.
func appendFontDepKeys(dst []string, familyList string) []string {
	hasNamed := false
	for _, f := range driver.FontFamilies(familyList) {
		if f.Kind != driver.FamilyNamed {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(f.Name))
		if key == "" {
			continue
		}
		hasNamed = true
		if !slices.Contains(dst, key) {
			dst = append(dst, key)
		}
	}
	if !hasNamed && !slices.Contains(dst, fontFallbackKey) {
		dst = append(dst, fontFallbackKey)
	}
	return dst
}

func updateFontKeys(cur []string, rawFamilies []string) []string {
	if len(rawFamilies) == 0 {
		if len(cur) == 0 {
			return cur
		}
		return nil
	}
	var buf [8]string
	keys := buf[:0]
	for _, fam := range rawFamilies {
		keys = appendFontDepKeys(keys, fam)
	}
	if slices.Equal(cur, keys) {
		return cur
	}
	return slices.Clone(keys)
}

func (t *Tree) setNodeFontDeps(n *node, keys []string) {
	cur := t.fontNodeKeys[n]
	if slices.Equal(cur, keys) {
		return
	}
	for _, k := range cur {
		if set := t.fontDeps[k]; set != nil {
			delete(set, n)
			if len(set) == 0 {
				delete(t.fontDeps, k)
			}
		}
	}
	if len(keys) == 0 {
		delete(t.fontNodeKeys, n)
		return
	}
	if t.fontDeps == nil {
		t.fontDeps = map[string]map[*node]struct{}{}
	}
	if t.fontNodeKeys == nil {
		t.fontNodeKeys = map[*node][]string{}
	}
	stored := slices.Clone(keys)
	for _, k := range stored {
		set := t.fontDeps[k]
		if set == nil {
			set = map[*node]struct{}{}
			t.fontDeps[k] = set
		}
		set[n] = struct{}{}
	}
	t.fontNodeKeys[n] = stored
}

func (t *Tree) setTextFontDeps(n *node) {
	tn := n.text
	var buf [8]string
	keys := appendFontDepKeys(buf[:0], tn.text.Style.Font.Family)
	base := tn.text.Style.Font.Family
	for i := range tn.text.Spans {
		if fam := tn.text.Spans[i].Style.Font.Family; fam != base {
			keys = appendFontDepKeys(keys, fam)
		}
	}
	t.setNodeFontDeps(n, keys)
}

func (t *Tree) setInputFontDeps(n *node) {
	in := n.input
	var buf [4]string
	keys := appendFontDepKeys(buf[:0], in.config.Style.Font.Family)
	t.setNodeFontDeps(n, keys)
}

func (t *Tree) setCanvasFontDeps(n *node, d *Drawing) {
	cn := n.canvas
	raw := driver.DrawingFontFamilies(d)
	if slices.Equal(cn.fontRaw, raw) {
		return
	}
	cn.fontRaw = append(cn.fontRaw[:0], raw...)
	if len(raw) == 0 {
		t.setNodeFontDeps(n, nil)
		return
	}
	var buf [8]string
	keys := buf[:0]
	for _, fam := range raw {
		keys = appendFontDepKeys(keys, fam)
	}
	t.setNodeFontDeps(n, keys)
}

func (t *Tree) clearNodeFontDeps(n *node) {
	if len(t.fontNodeKeys[n]) > 0 {
		t.setNodeFontDeps(n, nil)
	}
	if n.canvas != nil {
		n.canvas.fontRaw = nil
	}
}

func fontKeysOverlap(nodeKeys, changedKeys []string) bool {
	for _, k := range nodeKeys {
		if slices.Contains(changedKeys, k) {
			return true
		}
	}
	return false
}

// fontsChangedFor invalidates only nodes depending on any family in families
// (case-insensitive) or relying on system/fallback fonts, leaving unrelated
// font families untouched.
func (t *Tree) fontsChangedFor(families []string) {
	var buf [8]string
	keys := append(buf[:0], fontFallbackKey)
	for _, fam := range families {
		key := strings.ToLower(strings.TrimSpace(fam))
		if key != "" && !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	if len(keys) <= 1 {
		t.FontsChanged()
		return
	}
	for _, key := range keys {
		for n := range t.fontDeps[key] {
			if n == nil || n.deleted {
				continue
			}
			switch {
			case n.text != nil:
				n.text.stale = true
				n.text.fontStale = true
				t.markResolve(n)
				t.markLayout(n)
			case n.input != nil:
				n.input.lineH = 0
				n.input.measured.release()
				n.input.sized.release()
				t.markResolve(n)
				t.markLayout(n)
			case n.canvas != nil && n.canvas.effect != nil:
				if n.icon != nil && !n.icon.currentSVGUntracked().HasText() {
					continue
				}
				n.canvas.effect.mark(dirty)
			}
		}
	}
	for _, off := range t.offscreens {
		if off.snapshot == nil || fontKeysOverlap(off.fontKeys, keys) {
			off.Invalidate()
		}
	}
	t.resetMeasureCache()
	t.canvasMetrics.Reset()
	t.fontsSeq++
	if t.fontsRead != nil {
		t.fontsRead.Set(t.fontsSeq)
	}
	t.rt.maybeFlush()
}

// FontsChanged prepares every text and records every canvas again, with fonts the platform made available since they were prepared.
func (t *Tree) FontsChanged() {
	t.fonts++
	t.fontsSeq++
	for _, n := range t.nodes {
		if n == nil || n.deleted {
			continue
		}
		switch {
		case n.text != nil:
			n.text.stale = true
			n.text.fontStale = false
			t.markLayout(n)
		case n.input != nil:
			n.input.lineH = 0
			n.input.measured.release()
			n.input.sized.release()
			t.markLayout(n)
		case n.canvas != nil && n.canvas.effect != nil:
			if n.icon != nil && !n.icon.currentSVGUntracked().HasText() {
				continue
			}
			// Draw can measure text without recording any text operations, so run it again rather than replay its recording: both its geometry and its glyphs take the new fonts.
			n.canvas.effect.mark(dirty)
		}
	}
	for _, off := range t.offscreens {
		off.Invalidate()
	}
	t.resetMeasureCache()
	t.canvasMetrics.Reset()
	t.markAll()
	if t.fontsRead != nil {
		t.fontsRead.Set(t.fontsSeq)
	}
	t.rt.maybeFlush()
}

// OpenURL opens u outside the app: a web page in the browser, a mailto:
// or tel: link in its app, or any registered scheme CheckURL allows when
// the app itself chooses the URL. Links from untrusted content should be
// filtered with CheckLinkURL first so arbitrary registered protocol
// handlers cannot be invoked. An embedding host's handler
// (Host.HandleOpenURL) takes it first. done, when not nil, learns whether
// it opened: false for a URL CheckURL refuses, or one no app handles.
func (cx *Scope) OpenURL(u string, done func(opened bool)) {
	answer := func(ok bool) {
		if done != nil {
			done(ok)
		}
	}
	if CheckURL(u) != nil || cx.denied(serviceOpenURL, u) {
		answer(false)
		return
	}
	o := cx.current()
	platform := func() {
		t := cx.tree()
		if t == nil || o.Disposed() {
			answer(false)
			return
		}
		t.request(o, driver.MountItem{Kind: driver.ItemOpenURL, Value: u}, func(ev driver.Event) { answer(ev.Finished) })
	}
	asked := cx.hostApp().openURL(u, func(handled bool) {
		if handled {
			cx.rt.run(o, func() { answer(true) })
		} else {
			cx.rt.run(o, platform)
		}
	})
	if !asked {
		platform()
	}
}

// LookUp is the core's part of desktop.LookUp, which apps use: it shows the platform's dictionary panel for text at at, a box in the view in refers to (the surface's without in), as a TextSelection's Bounds is in its view. It reports whether it asked the platform: false for blank text, an in that is not mounted, where Env.CanLookUp is false, and for a confined owner as Scope.Confine allows a PopupMenu.
func (cx *Scope) LookUp(text string, in *Ref, at Bounds) bool {
	t := cx.tree()
	if t == nil || strings.TrimSpace(text) == "" || !Untracked(cx, cx.Env().CanLookUp) {
		return false
	}
	if in != nil {
		b, ok := in.Bounds()
		if !ok {
			return false
		}
		at.Origin.X += b.Origin.X
		at.Origin.Y += b.Origin.Y
	}
	if !t.confinedMay(cx.current(), refusedPresent, askedToPresent) {
		return false
	}
	enableService(t, driver.QuickLookEnabler.EnableQuickLook)
	t.commands = append(t.commands, driver.MountItem{Kind: driver.ItemLookUp, Value: text, Frame: at})
	t.changed = true
	return true
}

// QuickLook is the core's part of desktop.QuickLook, which apps use: it shows the system's file preview panel on paths, starting at index, clamped to the list. It reports whether it asked the platform: false for an empty list, a path that is not a regular file, where Env.CanQuickLook is false, and for a confined owner as Scope.Confine allows a PopupMenu.
func (cx *Scope) QuickLook(paths []string, index int) bool {
	t := cx.tree()
	if t == nil || len(paths) == 0 || !Untracked(cx, cx.Env().CanQuickLook) {
		return false
	}
	resolved := make([]string, len(paths))
	for i, path := range paths {
		f, err := resolvePath(path, false)
		if err != nil {
			return false
		}
		resolved[i] = f.Path
	}
	if !t.confinedMay(cx.current(), refusedPresent, askedToPresent) {
		return false
	}
	enableService(t, driver.QuickLookEnabler.EnableQuickLook)
	t.commands = append(t.commands, driver.MountItem{Kind: driver.ItemQuickLook,
		Payload: &driver.QuickLookRequest{Paths: resolved, Index: min(max(index, 0), len(resolved)-1)}})
	t.changed = true
	return true
}

// RequestReview asks the platform's store for an in-app rating where
// Env.CanRequestReview is true. The store decides when to show the prompt
// and reports no result. Under a confined owner, Scope.Confine applies.
func (cx *Scope) RequestReview() {
	t := cx.tree()
	if t == nil || !Untracked(cx, cx.Env().CanRequestReview) {
		return
	}
	if !t.confinedMay(cx.current(), refusedPresent, askedToPresent) {
		return
	}
	enableService(t, driver.ReviewEnabler.EnableReview)
	t.commands = append(t.commands, driver.MountItem{Kind: driver.ItemRequestReview})
	t.changed = true
}

// PickOptions say how PickImages picks and prepares images.
type PickOptions struct {
	// Multiple lets the user pick several images, at most Limit (0: up
	// to MaxPicked).
	Multiple bool
	Limit    int
	// MaxDimension scales images whose longer side has more pixels down
	// to it, encoding them again; 0 keeps their size.
	MaxDimension int
	// Quality is the quality JPEGs are encoded at, from 0 (smallest) to
	// 1; 0 means 0.9, and keeps JPEGs that need no other change as they
	// are.
	Quality float32
	// Format says which formats images come in: by default JPEG, PNG, GIF
	// and WebP as they are and anything else, such as HEIC, as JPEG.
	Format PickFormat
}

// request is o as the platform carries it out.
func (o PickOptions) request() driver.PickRequest {
	return driver.PickRequest{Limit: pickLimit(o.Multiple, o.Limit), MaxDimension: max(o.MaxDimension, 0),
		Quality: min(max(o.Quality, 0), 1), Format: o.Format}
}

// pickLimit is the most a pick answers with: 1 for a single pick, else
// limit, up to MaxPicked (0: MaxPicked).
func pickLimit(multiple bool, limit int) int {
	switch {
	case !multiple:
		return 1
	case limit > 0:
		return min(limit, driver.MaxPicked)
	}
	return driver.MaxPicked
}

// PickImages shows the system's photo picker and calls done with the
// images the user picked, in the order picked, prepared as o says, or
// none when they cancelled: PHPickerViewController on iOS, Android's
// photo picker, an open panel on the desktops and a file chooser on the
// web. The mobile pickers need no permission.
func (cx *Scope) PickImages(o PickOptions, done func(files []PickedFile)) {
	t := cx.tree()
	if t == nil || cx.denied(servicePicker, "") {
		return
	}
	r := o.request()
	enableService(t, driver.FilePickerEnabler.EnableFilePickers)
	t.request(cx, driver.MountItem{Kind: driver.ItemPickImages, Payload: &r}, func(ev driver.Event) {
		files, _ := ev.Data.([]driver.PickedFile)
		if done != nil {
			done(driver.FinishPick(r, files, nil))
		}
	})
}

// PhotoOptions say how TakePhoto prepares the photo taken.
type PhotoOptions struct {
	// MaxDimension scales a photo whose longer side has more pixels down
	// to it; 0 keeps its size.
	MaxDimension int
	// Quality is the quality the JPEG is encoded at, from 0 (smallest) to
	// 1; 0 means 0.9.
	Quality float32
}

// ErrNoCamera is TakePhoto's failure where Env.CanTakePhoto is false.
var ErrNoCamera = errors.New("core: no camera to take a photo with")

// TakePhoto shows the system's camera for the user to take one photo
// and calls done with it, a JPEG turned upright and prepared as o says,
// or with nil when they cancelled; err says what failed, such as a
// refused permission or ErrNoCamera. iOS shows UIImagePickerController
// and needs NSCameraUsageDescription in the app's Info.plist; Android
// starts the camera app, and the web a file chooser that offers it. The desktops show ScanCode's camera preview with a button that takes the photo: macOS in an AppKit sheet with AVCapturePhotoOutput, needing NSCameraUsageDescription as iOS does, and Windows (MediaCapture) and Linux (the desktop Camera portal with GStreamer pipewiresrc) in a modal over the window, encoding the frame shown as the JPEG.
func (cx *Scope) TakePhoto(o PhotoOptions, done func(photo *PickedFile, err error)) {
	t := cx.tree()
	if t == nil || cx.denied(servicePicker, "") {
		return
	}
	if !Untracked(cx, cx.Env().CanTakePhoto) {
		if done != nil {
			done(nil, ErrNoCamera)
		}
		return
	}
	r := driver.PickRequest{Limit: 1, MaxDimension: max(o.MaxDimension, 0), Quality: min(max(o.Quality, 0), 1)}
	enableService(t, driver.CameraEnabler.EnableCamera)
	t.request(cx, driver.MountItem{Kind: driver.ItemTakePhoto, Payload: &r}, func(ev driver.Event) {
		if done == nil {
			return
		}
		if ev.Text == driver.NoCamera {
			done(nil, ErrNoCamera)
			return
		}
		if ev.Text != "" {
			done(nil, filesError(ev.Text))
			return
		}
		files, _ := ev.Data.([]driver.PickedFile)
		if files = driver.FinishPick(r, files, nil); len(files) == 0 {
			done(nil, nil)
			return
		}
		done(&files[0], nil)
	})
}

// PickFilesOptions say which files PickFiles offers.
type PickFilesOptions struct {
	// Multiple lets the user pick several files, at most Limit (0: up to
	// MaxPicked).
	Multiple bool
	Limit    int
	// Types are the files offered: media types (application/pdf), families (image/*) and extensions (.zip); none offers every file.
	Types []string
	// TypesName names Types in the type menu of the pickers that have one, Windows' and Linux's; "" shows the English "Files", or on Windows "All files" where every file is offered.
	TypesName string
	// Title, Button and Start are hints a platform without the setting ignores, each "" for the system's own: Title says what the picker is for, as its title or, on macOS, whose sheets have none, its message; Button labels the button that picks; Start is the absolute path of the folder it opens in, ignored where no such folder exists. macOS, Windows and Linux take all three, iOS only Start, Android and the web none.
	Title  string
	Button string
	Start  string
}

func normalizeFileTypes(types []string) []string {
	var out []string
	for _, t := range types {
		t = strings.ToLower(strings.TrimSpace(t))
		switch {
		case t == "*" || t == "*/*" || t == ".*":
			return nil
		case t == "":
			continue
		case !strings.HasPrefix(t, ".") && !strings.Contains(t, "/"):
			t = "." + t
		}
		out = append(out, t)
	}
	return out
}

// request is o as the platform carries it out.
func (o PickFilesOptions) request() driver.FilesRequest {
	return driver.FilesRequest{
		Limit:     pickLimit(o.Multiple, o.Limit),
		Title:     o.Title,
		Button:    o.Button,
		TypesName: o.TypesName,
		Start:     o.Start,
		Types:     normalizeFileTypes(o.Types),
	}
}

// PickFiles shows the system's file picker and calls done with the files
// the user picked, as they are, or none when they cancelled; err says
// what failed. Each is a file on disk the app opens and streams: the
// user's own on desktops, a copy in the app's storage on iOS and Android
// (File.Temporary) that is the app's to delete, and none on the web,
// where File.Open reads it. The pickers need no permission.
func (cx *Scope) PickFiles(o PickFilesOptions, done func(files []File, err error)) {
	t := cx.tree()
	if t == nil || cx.denied(servicePicker, "") {
		return
	}
	r := o.request()
	enableService(t, driver.FilePickerEnabler.EnableFilePickers)
	t.request(cx, driver.MountItem{Kind: driver.ItemPickFiles, Payload: &r}, func(ev driver.Event) {
		if done == nil {
			return
		}
		if ev.Text != "" {
			done(nil, filesError(ev.Text))
			return
		}
		files, _ := ev.Data.([]driver.File)
		done(driver.FinishFiles(r, files), nil)
	})
}

// PickScreenColor lets the user pick a color anywhere on the screen and
// calls done with it, or with false when they cancel or the platform has
// no way to (Env.CanPickScreenColor). base.ColorEyeDropper is its button.
func (cx *Scope) PickScreenColor(done func(c Color, ok bool)) {
	t := cx.tree()
	if t == nil || cx.denied(servicePicker, "") || !Untracked(cx, cx.Env().CanPickScreenColor) {
		done(0, false)
		return
	}
	enableService(t, driver.FilePickerEnabler.EnableFilePickers)
	t.request(cx, driver.MountItem{Kind: driver.ItemPickScreenColor}, func(ev driver.Event) {
		c, ok := ev.Data.(Color)
		done(c, ok && ev.Finished)
	})
}

// ErrNoMediaURI is returned by Directory.MediaURI when a directory cannot
// expose a direct read-only playback URI for core.Video (such as on the web).
var ErrNoMediaURI = driver.ErrNoMediaURI

// PickDirectoriesOptions say how PickDirectories picks folders.
type PickDirectoriesOptions struct {
	// Multiple lets the user pick several folders, at most Limit (0: up
	// to MaxPicked).
	Multiple bool
	Limit    int
	// Title, Button and Start are hints as in PickFilesOptions.
	Title  string
	Button string
	Start  string
	// Persist asks the platform to persist access to the picked folder across app restarts where supported, populating Directory.Token. Reopen a saved token with Scope.OpenDirectory and release it with Scope.ReleaseDirectory. Platforms without persistent grants ignore Persist and leave Directory.Token empty.
	Persist bool
	// Write asks for write access too, so Directory.Create, Mkdir, Rename and Remove work, and its Token reopens the folder for writing. On macOS, Windows, Linux and iOS the folder is on disk and writes go through its Path; macOS's persisted bookmark keeps write access only with Write. Android persists its tree grant for reading and writing (FLAG_GRANT_WRITE_URI_PERMISSION) and writes through the Storage Access Framework, so call the write methods off the engine's goroutine, as reads. The web cannot write into a picked folder. Directory.Writable says whether the folder was granted writing; without it, the write methods fail with an error wrapping fs.ErrPermission, or errors.ErrUnsupported where the platform cannot write at all.
	Write bool
}

// PickDirectories shows the system's folder picker and calls done with the folders the user picked, or none when they cancelled; err says what failed. Each is the user's own folder, which the app reads as an fs.FS: NSOpenPanel on macOS, IFileOpenDialog on Windows, GtkFileDialog, through the desktop portal where there is one, on Linux and UIDocumentPickerViewController on iOS give its path; Android's document tree picker and the web's folder picker give none, so the Directory reads through the platform and the app reads it off the engine's goroutine. Android and the web pick one folder. Set Persist to keep access across restarts through Directory.Token, Scope.OpenDirectory and Scope.ReleaseDirectory, and Write to write into the folder with Directory.Create, Mkdir, Rename and Remove. Directory.MediaURI returns a read-only URI for a file inside the folder that core.Video can stream in place. The pickers need no permission.
func (cx *Scope) PickDirectories(o PickDirectoriesOptions, done func(dirs []Directory, err error)) {
	t := cx.tree()
	if t == nil || cx.denied(servicePicker, "") {
		return
	}
	r := driver.DirectoriesRequest{Limit: pickLimit(o.Multiple, o.Limit), Title: o.Title, Button: o.Button, Start: o.Start, Persist: o.Persist, Write: o.Write}
	enableService(t, driver.FilePickerEnabler.EnableFilePickers)
	t.request(cx, driver.MountItem{Kind: driver.ItemPickDirectories, Payload: &r}, func(ev driver.Event) {
		if done == nil {
			return
		}
		if ev.Text != "" {
			done(nil, filesError(ev.Text))
			return
		}
		dirs, _ := ev.Data.([]driver.Directory)
		done(driver.FinishDirectories(r, dirs), nil)
	})
}

// OpenDirectory reopens a folder previously picked with PickDirectoriesOptions.Persist using its saved Directory.Token and calls done with the reopened Directory, or an error if the grant was revoked, the folder is missing or the platform does not support persistent directory grants. The reopened Directory may carry a refreshed Token (for example when an Apple bookmark was stale); apps should save the new Token when it differs from token. A folder picked with PickDirectoriesOptions.Write reopens Writable while its grant still writes.
func (cx *Scope) OpenDirectory(token string, done func(dir Directory, err error)) {
	t := cx.tree()
	if t == nil || cx.denied(servicePicker, "") {
		return
	}
	if token == "" {
		if done != nil {
			done(Directory{}, errors.New("core: a directory token is required"))
		}
		return
	}
	enableService(t, driver.FilePickerEnabler.EnableFilePickers)
	raw, write := driver.ParseDirectoryToken(token)
	t.request(cx, driver.MountItem{Kind: driver.ItemOpenDirectory, Value: raw, On: write}, func(ev driver.Event) {
		if done == nil {
			return
		}
		if ev.Text == driver.NoDirectoryPersistence {
			done(Directory{}, Unavailable(ev.Text))
			return
		}
		if ev.Text != "" {
			done(Directory{}, errors.New(ev.Text))
			return
		}
		dir, ok := ev.Data.(driver.Directory)
		if !ok {
			done(Directory{}, errors.New("core: directory could not be opened"))
			return
		}
		done(driver.FinishDirectory(dir, write), nil)
	})
}

// ReleaseDirectory drops a persisted directory grant previously obtained
// from PickDirectoriesOptions.Persist and calls done with any error (nil
// when released or already absent). Call it when the user removes a folder
// from the app so the platform's persisted grant table and security scopes
// stay clean.
func (cx *Scope) ReleaseDirectory(token string, done func(err error)) {
	t := cx.tree()
	if t == nil || cx.denied(servicePicker, "") {
		return
	}
	if token == "" {
		if done != nil {
			done(nil)
		}
		return
	}
	enableService(t, driver.FilePickerEnabler.EnableFilePickers)
	raw, write := driver.ParseDirectoryToken(token)
	t.request(cx, driver.MountItem{Kind: driver.ItemReleaseDirectory, Value: raw, On: write}, func(ev driver.Event) {
		if done == nil {
			return
		}
		if ev.Text == driver.NoDirectoryPersistence {
			done(Unavailable(ev.Text))
			return
		}
		if ev.Text != "" {
			done(errors.New(ev.Text))
			return
		}
		done(nil)
	})
}

// SaveOptions say what SaveFile saves: the file at Path, or else Data.
type SaveOptions struct {
	// Name is the file name the dialog suggests; Path's when empty.
	Name string
	// MIME is its media type; Name's extension says when empty.
	MIME string
	// Types and TypesName set the save dialog's file-type filter on desktops;
	// empty derives a filter from Name's extension when it has one.
	Types     []string
	TypesName string
	// Start is the absolute path of an existing folder to open in the save
	// dialog on macOS, Windows, Linux and iOS. An empty or unusable path
	// leaves the choice to the system.
	Start string
	Path  string
	Data  []byte
	// Preflight asks the platform to check the chosen destination before saving.
	// Setting Accept also requests this check.
	Preflight bool
	// Accept runs on the engine's goroutine after the user chooses where to
	// save. A nil return approves the destination. If it returns an error,
	// SaveFile leaves the destination untouched. On macOS, Windows and
	// Linux's in-process GTK chooser, the dialog stays open for another choice.
	// Cancelling after a refusal reports the refused destination and error. Elsewhere a refusal
	// completes the save with that destination and error.
	// Android passes the chosen tree URI with the app's file name in its
	// name query parameter. The web has no destination path and skips Accept.
	Accept func(path string) error
}

// SaveFile shows the system's save dialog and copies the file o names to
// where the user chose, streaming it, then calls done with whether it
// was saved, false with no error when they cancelled, and on desktops
// the path it was saved at, which an app saves to directly next time. A
// save that fails leaves nothing where the user chose, or the file that
// was there. The web has no files on disk, so it saves Data: a save
// picker where the browser has one, else a download, which counts as
// saved. An iOS or HarmonyOS save requiring preflight reports an error.
func (cx *Scope) SaveFile(o SaveOptions, done func(saved bool, path string, err error)) {
	cx.saveFile(o, done, false, false)
}

// ChooseSaveDestination shows the system's save dialog as SaveFile does
// but writes nothing, for an app that writes the file itself, such as a
// download that shows its own progress. done gets the path the user chose,
// having confirmed replacing any file there, or "" when they cancelled.
// It ignores o.Path and o.Data. Only macOS, Windows and Linux answer a
// path; elsewhere done gets an Unavailable error.
func (cx *Scope) ChooseSaveDestination(o SaveOptions, done func(path string, err error)) {
	cx.saveFile(o, func(chosen bool, path string, err error) {
		if done == nil {
			return
		}
		if !chosen {
			path = ""
		}
		done(path, err)
	}, false, true)
}

// PhotoSaveOptions implements mobile.PhotoSaveOptions.
// Path supplies a file; otherwise Data supplies its encoded bytes.
type PhotoSaveOptions struct {
	Name, MIME, Path string
	Data             []byte
}

// SavePhoto implements mobile.SavePhoto for Photos on iOS and MediaStore on Android.
// iOS needs NSPhotoLibraryAddUsageDescription. Android 28 needs the
// WRITE_EXTERNAL_STORAGE manifest permission; later Android needs none.
// The callback runs on the engine goroutine after the library finishes.
func (cx *Scope) SavePhoto(o PhotoSaveOptions, done func(saved bool, path string, err error)) {
	cx.saveFile(SaveOptions{Name: o.Name, MIME: o.MIME, Path: o.Path, Data: o.Data}, done, true, false)
}

func (cx *Scope) saveFile(o SaveOptions, done func(saved bool, path string, err error), photo, chooseOnly bool) {
	answer := func(saved bool, path string, err error) {
		if done != nil {
			done(saved, path, err)
		}
	}
	t := cx.tree()
	if t == nil || cx.denied(servicePicker, "") {
		return
	}
	if chooseOnly {
		switch cx.Env().hostUntracked() {
		case OSMacOS, OSWindows, OSLinux:
		default:
			answer(false, "", Unavailable(driver.NoSaveDestination))
			return
		}
		o.Path, o.Data = "", nil
	}
	if photo {
		host := cx.Env().hostUntracked()
		idiom := cx.Env().idiom.GetUntracked()
		if (host != OSIOS && host != OSAndroid) || idiom == IdiomWatch || idiom == IdiomTV {
			answer(false, "", errors.New("photo library saving is available on iOS and Android"))
			return
		}
		if o.Path == "" && len(o.Data) == 0 {
			answer(false, "", errors.New("the photo has no image data"))
			return
		}
	}
	r := driver.SaveRequest{Photo: photo, ChooseOnly: chooseOnly, Name: o.Name, MIME: o.MIME, Path: o.Path, Data: o.Data, Preflight: o.Preflight || o.Accept != nil}
	if !photo {
		r.Types = normalizeFileTypes(o.Types)
		r.TypesName = o.TypesName
	}
	if filepath.IsAbs(o.Start) {
		r.Start = o.Start
	}
	if r.Path != "" {
		if _, err := os.Stat(r.Path); err != nil {
			answer(false, "", err)
			return
		}
	}
	if i := strings.LastIndexAny(r.Name, `/\`); i >= 0 {
		r.Name = r.Name[i+1:]
	}
	if (r.Name == "" || r.Name == "." || r.Name == "..") && r.Path != "" {
		r.Name = filepath.Base(r.Path)
	}
	if r.Name == "" || r.Name == "." || r.Name == ".." {
		r.Name = "file"
	}
	if r.MIME == "" {
		r.MIME = driver.MIMEForFile(r.Name)
	}
	if photo {
		mime, _, _ := strings.Cut(r.MIME, ";")
		r.MIME = strings.ToLower(strings.TrimSpace(mime))
		if !strings.HasPrefix(r.MIME, "image/") {
			answer(false, "", errors.New("the photo must have an image media type"))
			return
		}
	}
	var denied error
	var deniedPath string
	enableService(t, driver.FilePickerEnabler.EnableFilePickers)
	id := t.request(cx, driver.MountItem{Kind: driver.ItemSaveFile, Payload: &r}, func(ev driver.Event) {
		path, _ := ev.Data.(string)
		if denied != nil && !ev.Finished && path == deniedPath && ev.Text == denied.Error() {
			answer(false, path, denied)
			return
		}
		if ev.Text == driver.NoSaveDialog {
			answer(false, path, Unavailable(ev.Text))
			return
		}
		if ev.Text != "" {
			answer(false, path, filesError(ev.Text))
			return
		}
		answer(ev.Finished, path, nil)
	})
	if r.Preflight {
		w := t.waits[id]
		w.preflight = func(path string, attempt uint32) {
			deniedPath = path
			denied = errors.New("the save preflight did not finish")
			defer func() {
				response := driver.MountItem{Kind: driver.ItemSavePreflightAnswer, Count: id, On: denied == nil}
				if attempt != 0 {
					response.Payload = attempt
				}
				if denied != nil {
					response.Value = denied.Error()
				}
				t.commands = append(t.commands, response)
				t.changed = true
			}()
			if o.Accept == nil {
				denied = nil
				return
			}
			denied = o.Accept(path)
		}
		t.waits[id] = w
	}
}

// resolveShared returns f as the platform hands it on, with an absolute
// path or its bytes, a name and a type, or why it cannot be: a file with
// neither path nor data, one that is not there, or not a regular file.
func resolveShared(f SharedFile, allowURI bool) (driver.SharedFile, error) {
	if f.URI != "" {
		if !allowURI {
			return driver.SharedFile{}, errors.New("core: content URIs are supported on Android only")
		}
		if !strings.HasPrefix(f.URI, "content://") || len(f.URI) <= len("content://") {
			return driver.SharedFile{}, errors.New("core: a shared URI must be a content URI")
		}
		r := driver.SharedFile{URI: f.URI, Name: f.Name, MIME: f.MIME}
		if i := strings.LastIndexAny(r.Name, `/\`); i >= 0 {
			r.Name = r.Name[i+1:]
		}
		if r.Name == "" || r.Name == "." || r.Name == ".." {
			r.Name = "file"
		}
		if r.MIME == "" {
			r.MIME = driver.MIMEForFile(r.Name)
		}
		return r, nil
	}
	if f.Path != "" {
		return resolveOpened(f, false, allowURI)
	}
	if f.Data == nil {
		return driver.SharedFile{}, errors.New("core: a shared file has a path or data")
	}
	r := driver.SharedFile{Data: f.Data, Name: f.Name, MIME: f.MIME}
	if i := strings.LastIndexAny(r.Name, `/\`); i >= 0 {
		r.Name = r.Name[i+1:]
	}
	if r.Name == "" || r.Name == "." || r.Name == ".." {
		r.Name = "file"
	}
	if r.MIME == "" {
		r.MIME = driver.MIMEForFile(r.Name)
	}
	return r, nil
}

// resolveOpened is resolveShared, taking a folder too when folders is
// set.
func resolveOpened(f SharedFile, folders, allowURI bool) (driver.SharedFile, error) {
	if f.URI != "" {
		return resolveShared(f, allowURI)
	}
	if f.Path == "" {
		return driver.SharedFile{}, errors.New("core: a shared file has a path")
	}
	path, err := filepath.Abs(f.Path)
	if err != nil {
		return driver.SharedFile{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return driver.SharedFile{}, err
	}
	if info.IsDir() && folders {
		return driver.SharedFile{Path: path, Name: filepath.Base(path), MIME: "inode/directory"}, nil
	}
	if !info.Mode().IsRegular() {
		return driver.SharedFile{}, fmt.Errorf("core: %s is not a file", path)
	}
	r := driver.SharedFile{Path: path, Name: f.Name, MIME: f.MIME}
	if i := strings.LastIndexAny(r.Name, `/\`); i >= 0 {
		r.Name = r.Name[i+1:]
	}
	if r.Name == "" || r.Name == "." || r.Name == ".." {
		r.Name = filepath.Base(path)
	}
	if r.MIME == "" {
		r.MIME = driver.MIMEForFile(r.Name)
	}
	return r, nil
}

// OpenFile opens the file f names in the app the system associates with
// its type, the user choosing where several are: NSWorkspace on macOS,
// the shell on Windows, GtkFileLauncher on Linux, a document
// interaction's options on iOS and Intent.ACTION_VIEW on Android. On
// macOS, Windows and Linux f may name a folder, which opens in the file
// manager; phones have none to open it in, and answer an error. done,
// when not nil, learns whether an app opened it: false with no error
// when none opens its type, and the error when the file is missing or
// the platform failed. On Android the file is in the app's own storage,
// such as DataDir and CacheDir, and the app opening it reads it through
// a content URI the runtime grants it, until its activity finishes; the
// file stays the app's to keep there that long and to delete. The web
// opens no files.
func (cx *Scope) OpenFile(f SharedFile, done func(opened bool, err error)) {
	answer := func(opened bool, err error) {
		if done != nil {
			done(opened, err)
		}
	}
	resource := f.Path
	if resource == "" {
		resource = f.URI
	}
	if err := cx.gate(serviceOpenFile, resource); err != nil {
		answer(false, err)
		return
	}
	t := cx.tree()
	if t == nil {
		return
	}
	os := cx.Env().hostUntracked()
	r, err := resolveOpened(f, os == OSMacOS || os == OSWindows || os == OSLinux, os == OSAndroid)
	if err != nil {
		answer(false, err)
		return
	}
	enableService(t, driver.FilePickerEnabler.EnableFilePickers)
	t.request(cx, driver.MountItem{Kind: driver.ItemOpenFile, Payload: &r}, func(ev driver.Event) {
		if ev.Text != "" {
			answer(false, errors.New(ev.Text))
			return
		}
		answer(ev.Finished, nil)
	})
}

// ErrNoTrash is what TrashFile answers when the item's volume has no Trash or Recycle Bin, or its Recycle Bin would not keep the item, such as a file larger than the bin on Windows, which leaves the item where it was.
var ErrNoTrash = errors.New("core: the volume has no trash")

// RevealFile is the core's part of desktop.RevealFile, which apps use: it opens the file manager with the file or folder at path selected, and answers an error when the path is missing or the platform has no file manager.
func (cx *Scope) RevealFile(path string, done func(error)) {
	answer := func(err error) {
		if done != nil {
			done(err)
		}
	}
	if err := cx.gate(serviceRevealFile, path); err != nil {
		answer(err)
		return
	}
	t := cx.tree()
	if t == nil {
		return
	}
	f, err := resolvePath(path, true)
	if err != nil {
		answer(err)
		return
	}
	enableService(t, driver.FilePickerEnabler.EnableFilePickers)
	t.request(cx, driver.MountItem{Kind: driver.ItemRevealFile, Payload: &f}, func(ev driver.Event) {
		if ev.Text != "" {
			answer(errors.New(ev.Text))
			return
		}
		if !ev.Finished {
			answer(errors.New(driver.NoFileRevealer))
			return
		}
		answer(nil)
	})
}

// TrashFile is the core's part of desktop.TrashFile, which apps use: it moves the file or folder at path to the user's Trash or Recycle Bin, and never deletes it permanently, answering ErrNoTrash where it cannot be recycled. trashedAt is the item's path in the trash where the platform reports it, and "" elsewhere, such as on Linux.
func (cx *Scope) TrashFile(path string, done func(trashedAt string, err error)) {
	answer := func(at string, err error) {
		if done != nil {
			done(at, err)
		}
	}
	if err := cx.gate(serviceTrashFile, path); err != nil {
		answer("", err)
		return
	}
	t := cx.tree()
	if t == nil {
		return
	}
	f, err := resolvePath(path, true)
	if err != nil {
		answer("", err)
		return
	}
	enableService(t, driver.FilePickerEnabler.EnableFilePickers)
	t.request(cx, driver.MountItem{Kind: driver.ItemTrashFile, Payload: &f}, func(ev driver.Event) {
		if ev.Text != "" {
			if ev.Text == driver.NoTrash {
				answer("", ErrNoTrash)
			} else {
				answer("", errors.New(ev.Text))
			}
			return
		}
		at, _ := ev.Data.(string)
		if !ev.Finished {
			answer(at, errors.New("core: file could not be trashed"))
			return
		}
		answer(at, nil)
	})
}

func resolvePath(path string, folders bool) (driver.SharedFile, error) {
	if path == "" {
		return driver.SharedFile{}, errors.New("core: a path is required")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return driver.SharedFile{}, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return driver.SharedFile{}, err
	}
	if !folders && !info.Mode().IsRegular() {
		return driver.SharedFile{}, fmt.Errorf("core: %s is not a file", path)
	}
	return driver.SharedFile{Path: abs, Name: filepath.Base(abs), MIME: driver.MIMEForFile(filepath.Base(abs))}, nil
}

// ShareOptions say what Share shares: files, text, or both.
type ShareOptions struct {
	Files []SharedFile
	// Text goes with the files, or alone: a message or a link.
	Text string
	// Anchor is the element the sheet points at where it shows as a
	// popover, on macOS and iPads; nil points at the root's center.
	Anchor *Ref
}

// Share shows the system's share sheet for what o names, for the user to
// send it to another app: UIActivityViewController on iOS,
// NSSharingServicePicker on macOS, an Intent.ACTION_SEND chooser on
// Android, the Share UI (IDataTransferManagerInterop) on Windows, the
// desktop portal's OpenURI chooser or the file manager on Linux, and
// navigator.share on the web. Disk files go by path or content URI, never
// through the platform's bridge, so large ones cost nothing more; on the
// web, and anywhere else a file is held in memory, SharedFile.Data carries
// its bytes. done, when not nil, learns whether the sheet showed (or on
// the web and Linux portal, completed rather than being cancelled), with
// the error when it did not: a missing file, or a platform or browser
// without a share sheet. That it showed says nothing of what the app the
// user chose did with what it received. On Android the files are in the
// app's own storage, such as DataDir and CacheDir, and the app chosen
// reads them through content URIs the runtime grants it, until its
// activity finishes; the files stay the app's to keep there that long
// and to delete.
func (cx *Scope) Share(o ShareOptions, done func(shown bool, err error)) {
	answer := func(shown bool, err error) {
		if done != nil {
			done(shown, err)
		}
	}
	if err := cx.gate(serviceShare, ""); err != nil {
		answer(false, err)
		return
	}
	t := cx.tree()
	if t == nil {
		return
	}
	r := driver.ShareRequest{Text: o.Text}
	for _, f := range o.Files {
		sf, err := resolveShared(f, cx.Env().hostUntracked() == OSAndroid)
		if err != nil {
			answer(false, err)
			return
		}
		r.Files = append(r.Files, sf)
	}
	if len(r.Files) == 0 && r.Text == "" {
		answer(false, errors.New("core: a share has files or text"))
		return
	}
	if o.Anchor != nil {
		r.From, _ = o.Anchor.Bounds()
	}
	enableService(t, driver.FilePickerEnabler.EnableFilePickers)
	t.request(cx, driver.MountItem{Kind: driver.ItemShare, Payload: &r}, func(ev driver.Event) {
		if ev.Text == driver.NoShareSheet {
			answer(false, Unavailable(ev.Text))
			return
		}
		if ev.Text != "" {
			answer(false, errors.New(ev.Text))
			return
		}
		answer(ev.Finished, nil)
	})
}

// errNoInstaller is what InstallPackage answers off Android.
var errNoInstaller = Unavailable("core: only Android installs packages")

// InstallPackage is the core's part of mobile.InstallPackage, which apps
// use: it hands the APK at path to Android's package installer.
func (cx *Scope) InstallPackage(path string, done func(started bool, err error)) {
	if err := cx.gate(serviceInstallPackage, path); err != nil {
		if done != nil {
			done(false, err)
		}
		return
	}
	if cx.tree() == nil {
		return
	}
	if cx.Env().hostUntracked() != OSAndroid {
		if done != nil {
			done(false, errNoInstaller)
		}
		return
	}
	cx.installPackage(SharedFile{Path: path, MIME: "application/vnd.android.package-archive"}, done)
}

func (cx *Scope) installPackage(f SharedFile, done func(bool, error)) {
	t := cx.tree()
	if t == nil {
		return
	}
	r, err := resolveOpened(f, false, false)
	// A backend without filesystem access can still report that installation is unavailable.
	if err != nil && !errors.Is(err, errors.ErrUnsupported) {
		if done != nil {
			done(false, err)
		}
		return
	}
	t.request(cx, driver.MountItem{Kind: driver.ItemInstallPackage, Payload: &r}, func(ev driver.Event) {
		if done == nil {
			return
		}
		switch ev.Text {
		case "":
			done(ev.Finished, nil)
		case driver.NoInstaller:
			done(false, Unavailable(ev.Text))
		default:
			done(false, errors.New(ev.Text))
		}
	})
}

// CanInstallPackages is the core's part of mobile.CanInstallPackages,
// which apps use: it asks Android whether the user lets the app install
// packages.
func (cx *Scope) CanInstallPackages(done func(allowed bool)) {
	cx.androidAsk(driver.ItemCanInstallPackages, done)
}

// OpenInstallSettings is the core's part of mobile.OpenInstallSettings,
// which apps use: it opens Android's setting that lets the app install
// packages.
func (cx *Scope) OpenInstallSettings(done func(opened bool)) {
	cx.androidAsk(driver.ItemInstallSettings, done)
}

// androidAsk sends Android a request of kind that answers yes or no,
// and answers no elsewhere.
func (cx *Scope) androidAsk(kind driver.ItemKind, done func(bool)) {
	answer := func(ok bool) {
		if done != nil {
			done(ok)
		}
	}
	t := cx.tree()
	if t == nil {
		return
	}
	if cx.Env().hostUntracked() != OSAndroid {
		answer(false)
		return
	}
	t.request(cx, driver.MountItem{Kind: kind}, func(ev driver.Event) { answer(ev.Finished) })
}

// SetAppearance shows the app light or dark whatever the system's
// appearance, or follows it again with AppearanceSystem: Env.Dark
// reports the one shown, and the platform's own chrome, such as title
// bars, alerts, menus, system headers and the views it hosts, follows.
func (cx *Scope) SetAppearance(a Appearance) {
	if t := cx.rt.tree; t != nil {
		t.SetAppearance(a)
	}
}

// SetAppearance forces the appearance the app shows, as
// Scope.SetAppearance does: a host sets the one the app starts in.
func (t *Tree) SetAppearance(a Appearance) {
	e := t.root.Env()
	if e.appearance.GetUntracked() == a {
		return
	}
	t.root.Batch(func() {
		e.appearance.Set(a)
		e.dark.Set(e.shownDark())
		// The windows share the appearance the app forces.
		for _, o := range t.rt.surfaces {
			if o.env != nil {
				o.env.dark.Set(o.env.shownDark())
			}
		}
	})
	t.commands = append(t.commands, driver.MountItem{Kind: driver.ItemAppearance, Appearance: a})
	t.changed = true
}

// Quit ends the app: desktops close the window, the app's last, and
// return from nsgo.Run; Android finishes the app's activity. iOS apps do
// not quit themselves, and the web leaves the page open.
func (cx *Scope) Quit() { cx.rt.quit(false) }

// restarting holds what starts the program again once an app that asked to restart has quit, for nsgo.Run: driver.AppRestarter's method, which only Restart takes, so an app that never restarts links none of it.
var restarting atomic.Pointer[func(args []string) error]

// restartArgs is the function RestartWith gave, which turns the arguments the program started with into those it starts again with; nil keeps them.
var restartArgs atomic.Pointer[func(args []string) []string]

// Restart is the core's part of desktop.Restart, which apps use: the app
// quits as Quit ends it, and nsgo.Run starts it again.
func (cx *Scope) Restart() { cx.restart(nil) }

// RestartWith is the core's part of desktop.RestartWith, which apps use: Restart, starting the program again with the arguments args returns from those it started with.
func (cx *Scope) RestartWith(args func(launched []string) []string) { cx.restart(args) }

func (cx *Scope) restart(args func([]string) []string) {
	start := func([]string) error { return errors.New("core: this platform cannot restart the app") }
	if r, ok := driver.AppRestarter.(driver.Restarter); ok {
		start = r.RestartApp
	}
	if args != nil {
		restartArgs.Store(&args)
	} else {
		restartArgs.Store(nil)
	}
	restarting.Store(&start)
	cx.rt.quit(true)
}

// Restarting reports whether the app asked to restart before it quit, for
// nsgo.Run.
func Restarting() bool { return restarting.Load() != nil }

// StartAgain starts the program again with args, the arguments it started with, or those RestartWith's function makes of them, for nsgo.Run once an app that asked to restart has quit (Restarting).
func StartAgain(args []string) error {
	if start := restarting.Load(); start != nil {
		if edit := restartArgs.Load(); edit != nil {
			args = (*edit)(slices.Clone(args))
		}
		return (*start)(args)
	}
	return errors.New("core: the app did not ask to restart")
}

// ErrNoFileChooser is what PickFiles, PickDirectories, SaveFile and ChooseSaveDestination fail with on a Linux session where GTK's GSettings schemas are not installed, so GTK cannot show its file chooser, and no desktop portal shows one either. Wrapping the app so it finds the schemas, as NixOS's wrapGAppsHook does, or running a portal fixes it.
var ErrNoFileChooser = &Error{Code: CodeUnavailable, Message: driver.NoFileChooser, Err: errors.ErrUnsupported}

// filesError is the error a file picker or save dialog answered with.
func filesError(text string) error {
	if text == driver.NoFileChooser {
		return ErrNoFileChooser
	}
	return errors.New(text)
}
