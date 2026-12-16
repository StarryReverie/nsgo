//go:build linux && !android

package linux

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/gif"
	"math"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/engine"
	"github.com/nsgo-dev/nsgo/internal/platform/scrollbar"
)

func closeTo(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestKeyNamesMatchOnKeys(t *testing.T) {
	for _, c := range []struct {
		keyval uint32
		shift  bool
		want   string
	}{
		{'a', false, "a"}, {'A', false, "a"}, {'Z', false, "z"}, {'0', false, "0"}, {'9', false, "9"},
		{gdkF1, false, "f1"}, {gdkF1 + 23, false, "f24"},
		{gdkEscape, false, "escape"}, {gdkReturn, false, "enter"}, {gdkSpace, false, "space"},
		{gdkPageUp, false, "pageup"}, {gdkDown, false, "down"},
		{'?', true, "/"}, {'+', true, "="}, {'_', true, "-"},
		{0, false, ""},
		// Modifiers, Caps Lock, Print and Menu: keyvals that are no characters.
		{0xffe1, false, ""}, {0xffe5, false, ""}, {0xff61, false, ""}, {0xff67, false, ""},
	} {
		if got := keyName(c.keyval, c.shift); got != c.want {
			t.Errorf("keyName(0x%X, %v) = %q, want %q", c.keyval, c.shift, got, c.want)
		}
	}
}

func TestPortalTriggersUseXDGNames(t *testing.T) {
	for _, test := range []struct {
		key, want string
		ok        bool
	}{
		{"mod+shift+s", "CTRL+SHIFT+s", true},
		{"meta+alt+space", "LOGO+ALT+space", true},
		{"ctrl+f12", "CTRL+F12", true},
		{"ctrl+plus", "CTRL+plus", true},
		{"ctrl++", "CTRL+plus", true},
		{"shift++", "SHIFT+plus", true},
		{"ctrl+", "", false},
		{"pageup", "Page_Up", true},
		{"unknown+a", "", false},
		{"shift", "", false},
	} {
		got, ok := portalTrigger(test.key)
		if got != test.want || ok != test.ok {
			t.Errorf("portalTrigger(%q) = (%q, %v), want (%q, %v)", test.key, got, ok, test.want, test.ok)
		}
	}
}

func TestX11HotKeyUsesTheKeypadForLiteralPlus(t *testing.T) {
	if got, ok := hotKeyTrigger("mod++", "KP_Add"); !ok || got != "CTRL+KP_Add" {
		t.Fatalf("X11 trigger for mod++ = (%q, %v), want CTRL+KP_Add", got, ok)
	}
}

func TestPortalQuoteEscapesGVariantStrings(t *testing.T) {
	if got := portalQuote("a'b\\c"); got != "'a\\'b\\\\c'" {
		t.Fatalf("portalQuote = %q", got)
	}
}

func TestX11TriggerModifiers(t *testing.T) {
	mods, ok := x11TriggerModifiers([]string{"CTRL", "ALT", "SHIFT", "LOGO"})
	if !ok || mods != x11ControlMask|x11Mod1Mask|x11ShiftMask|x11Mod4Mask {
		t.Fatalf("x11TriggerModifiers = (%#x, %v)", mods, ok)
	}
	if _, ok := x11TriggerModifiers([]string{"NOPE"}); ok {
		t.Fatal("unknown X11 modifier was accepted")
	}
}

// TestX11ShortcutsIgnoreLocksGroupsAndButtons: a grabbed press matches its combination whatever locks, pointer buttons and XKB layout group its state also carries.
func TestX11ShortcutsIgnoreLocksGroupsAndButtons(t *testing.T) {
	x := &x11HotKeys{bindings: map[x11HotKey]uint32{{keycode: 45, modifiers: x11ControlMask | x11Mod1Mask}: 7}}
	press := func(kind int32, state, keycode uint32) (uint32, bool) {
		var ev [24]uint64 // sizeof(XEvent) on LP64
		p := unsafe.Pointer(&ev[0])
		*(*int32)(p) = kind
		*(*uint32)(unsafe.Add(p, 80)) = state
		*(*uint32)(unsafe.Add(p, 84)) = keycode
		return x.match(p)
	}
	const button1, group2 = 1 << 8, 1 << 13
	if id, ok := press(x11KeyPress, x11ControlMask|x11Mod1Mask|x11LockMask|x11Mod2Mask|button1|group2, 45); !ok || id != 7 {
		t.Errorf("a press with locks, a button and the second group = (%d, %v), want (7, true)", id, ok)
	}
	if _, ok := press(x11KeyPress, x11ControlMask|x11Mod1Mask|x11ShiftMask, 45); ok {
		t.Error("a press with Shift added matched Ctrl+Alt")
	}
	if _, ok := press(x11KeyPress+1, x11ControlMask|x11Mod1Mask, 45); ok {
		t.Error("a key release matched")
	}
}

func TestUnshiftedFindsTheTypingKey(t *testing.T) {
	if got := unshifted('?'); got != '/' {
		t.Fatalf("? types / on a US layout, got %q", got)
	}
	if got := unshifted('A'); got != 'A' {
		t.Fatalf("a letter stayed %q", got)
	}
}

func TestSessionLocaleIsABCP47Tag(t *testing.T) {
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "de_DE.UTF-8@euro")
	t.Setenv("LANG", "fr_FR.UTF-8")
	if got := sessionLocale(); got != "de-DE" {
		t.Fatalf("locale = %q, want de-DE", got)
	}
}

func TestRightToLeftFollowsTheLanguage(t *testing.T) {
	for _, c := range []struct {
		locale string
		want   bool
	}{{"ar-SA", true}, {"he-IL", true}, {"fa", true}, {"en-US", false}, {"zh-CN", false}, {"", false}} {
		if got := rightToLeft(c.locale); got != c.want {
			t.Errorf("rightToLeft(%q) = %v, want %v", c.locale, got, c.want)
		}
	}
}

func TestPanActivation(t *testing.T) {
	if activates(driver.PanActivation{}, driver.Point{X: 5, Y: 5}) {
		t.Fatal("a short drag activated a pan")
	}
	if !activates(driver.PanActivation{}, driver.Point{X: 8, Y: 8}) {
		t.Fatal("a drag past the slop did not activate")
	}
	a := driver.PanActivation{ActiveOffsetX: 20, ActiveOffsetY: 40}
	if !activates(a, driver.Point{X: 25}) || activates(a, driver.Point{X: 10, Y: 10}) {
		t.Fatal("active offsets")
	}
	a.FailOffsetY = 30
	if !fails(a, driver.Point{Y: 50}) || fails(a, driver.Point{Y: 20}) {
		t.Fatal("fail offsets")
	}
	if rest(driver.EventPinch) != 1 || rest(driver.EventRotation) != 0 {
		t.Fatal("gesture rest values")
	}
}

func TestMixMovesOnlyThePropertiesAsked(t *testing.T) {
	from := driver.ViewStyle{Opacity: 0, Background: driver.RGB(0xff0000), BorderWidth: 0,
		Transform: driver.Transform{TranslateX: 0}, ShadowRadius: 0}
	to := driver.ViewStyle{Opacity: 1, Background: driver.RGB(0x0000ff), BorderWidth: 10,
		Transform: driver.Transform{TranslateX: 20}, ShadowRadius: 4}
	mixed := driver.MixStyles(from, to, 0.5, driver.TransitionOpacity|driver.TransitionBackground)
	if mixed.Opacity != 0.5 {
		t.Fatalf("opacity = %v", mixed.Opacity)
	}
	if mixed.Background != driver.RGBA(0x800080, 1) {
		t.Fatalf("background = %08x", mixed.Background)
	}
	if mixed.BorderWidth != 10 || mixed.Transform.TranslateX != 20 {
		t.Fatalf("untouched fields = %+v", mixed)
	}
	full := driver.MixStyles(from, to, 0.5, allProperties)
	if full.Transform.TranslateX != 10 || full.ShadowRadius != 2 {
		t.Fatalf("full mix = %+v", full)
	}
	same := driver.MixStyles(to, to, 0.5, allProperties)
	if same.Opacity != to.Opacity || same.Background != to.Background || same.BorderWidth != to.BorderWidth ||
		same.Transform.TranslateX != to.Transform.TranslateX {
		t.Fatalf("unchanged = %+v, want %+v", same, to)
	}
}

func TestImageDensityFromTheURI(t *testing.T) {
	for _, c := range []struct {
		uri  string
		want float64
	}{
		{"logo.png", 1}, {"logo@2x.png", 2}, {"/images/logo@1.5x.png", 1.5},
		{"logo@3X.png", 1}, {"logo@2.png", 1}, {"logo@x.png", 1}, {"logo@-2x.png", 1}, {"a/b@2x", 2},
	} {
		if got := density(c.uri); got != c.want {
			t.Errorf("density(%q) = %g, want %g", c.uri, got, c.want)
		}
	}
}

func TestImageFitModes(t *testing.T) {
	w := &window{}
	s := &imageSlot{src: driver.ImageSource{}, pic: &picture{width: 400, height: 200}}
	r := rect{x: 5, w: 100, h: 100}
	fit := func(mode driver.ResizeMode, pos driver.ObjectPosition, s *imageSlot) rect {
		return w.fit(&view{image: driver.ImageConfig{ResizeMode: mode, Position: pos}}, s, r)
	}
	if dst := fit(driver.Stretch, driver.ObjectPosition{}, s); dst != r {
		t.Fatalf("stretch = %+v", dst)
	}
	if dst := fit(driver.Contain, driver.ObjectPosition{}, s); dst != (rect{x: 5, y: 25, w: 100, h: 50}) {
		t.Fatalf("contain = %+v", dst)
	}
	if dst := fit(driver.Cover, driver.ObjectPosition{}, s); dst != (rect{x: -45, w: 200, h: 100}) {
		t.Fatalf("cover = %+v", dst)
	}
	if dst := fit(driver.Cover, driver.ObjectPosition{X: core.PositionEnd}, s); dst != (rect{x: -95, w: 200, h: 100}) {
		t.Fatalf("cover at the right = %+v", dst)
	}
	if dst := fit(driver.Center, driver.ObjectPosition{}, s); dst != (rect{x: -145, y: -50, w: 400, h: 200}) {
		t.Fatalf("center of a large picture = %+v", dst)
	}
	if dst := fit(driver.ScaleDown, driver.ObjectPosition{}, s); dst != (rect{x: 5, y: 25, w: 100, h: 50}) {
		t.Fatalf("scale-down of a large picture = %+v", dst)
	}
	small := &imageSlot{src: driver.ImageSource{}, pic: &picture{width: 40, height: 20}}
	if dst := fit(driver.ScaleDown, driver.ObjectPosition{}, small); dst != (rect{x: 35, y: 40, w: 40, h: 20}) {
		t.Fatalf("scale-down = %+v", dst)
	}
	small.src.URI = "logo@2x.png"
	if dst := fit(driver.Center, driver.ObjectPosition{}, small); dst != (rect{x: 45, y: 45, w: 20, h: 10}) {
		t.Fatalf("center @2x = %+v", dst)
	}
	small.src.Size = driver.Size{Width: 80, Height: 40}
	if dst := fit(driver.Center, driver.ObjectPosition{Y: core.PositionStart}, small); dst != (rect{x: 15, w: 80, h: 40}) {
		t.Fatalf("center with size at the top = %+v", dst)
	}
}

func TestImageFadesIn(t *testing.T) {
	s := &imageSlot{}
	now := time.Now()
	if got := s.alpha(now); got != 1 {
		t.Fatalf("alpha without a fade = %v", got)
	}
	s.fadeAt, s.fade = now, 200*time.Millisecond
	if got := s.alpha(now.Add(50 * time.Millisecond)); got != 0.25 {
		t.Fatalf("alpha a quarter in = %v", got)
	}
	if got := s.alpha(now.Add(time.Second)); got != 1 {
		t.Fatalf("alpha after = %v", got)
	}
}

func TestHitFindsTheTopmostMatchAndSkipsHiddenViews(t *testing.T) {
	below := &view{id: 2, kind: driver.KindView, frame: driver.Bounds{Size: driver.Size{Width: 50, Height: 50}}}
	above := &view{id: 3, kind: driver.KindView, frame: driver.Bounds{Origin: driver.Point{X: 20}, Size: driver.Size{Width: 50, Height: 50}}}
	root := &view{id: 1, kind: driver.KindView, frame: driver.Bounds{Size: driver.Size{Width: 100, Height: 100}}, children: []*view{below, above}}
	all := func(*view) bool { return true }
	if got := hit(root, driver.Point{X: 30, Y: 30}, all); got != above {
		t.Fatalf("hit = %p, want the later child %p", got, above)
	}
	above.style.Hidden = true
	if got := hit(root, driver.Point{X: 30, Y: 30}, all); got != below {
		t.Fatalf("hidden child = %p, want %p", got, below)
	}
	if got := hit(root, driver.Point{X: 300, Y: 300}, all); got != nil {
		t.Fatalf("outside = %+v", got)
	}
	scroll := &view{id: 4, kind: driver.KindScroll, frame: driver.Bounds{Size: driver.Size{Width: 100, Height: 100}},
		offset: driver.Point{Y: 40}, children: []*view{{
			id: 5, kind: driver.KindView, frame: driver.Bounds{Origin: driver.Point{Y: 60}, Size: driver.Size{Width: 20, Height: 20}},
		}}}
	if got := hit(scroll, driver.Point{X: 10, Y: 30}, all); got == nil || got.id != 5 {
		t.Fatalf("scrolled hit = %+v", got)
	}
}

func TestScrollsAtReturnsTheScrollViewsAroundAPoint(t *testing.T) {
	visible := driver.ViewStyle{Opacity: 1}
	inner := &view{id: 3, kind: driver.KindScroll, style: visible, frame: driver.Bounds{Origin: driver.Point{X: 10, Y: 10}, Size: driver.Size{Width: 50, Height: 50}}}
	outer := &view{id: 2, kind: driver.KindScroll, style: visible, frame: driver.Bounds{Size: driver.Size{Width: 100, Height: 100}}, children: []*view{inner}}
	root := &view{id: 1, kind: driver.KindView, style: visible, frame: driver.Bounds{Size: driver.Size{Width: 100, Height: 100}}, children: []*view{outer}}
	got := scrollsAt(root, driver.Point{X: 30, Y: 30}, nil)
	if len(got) != 2 || got[0] != outer || got[1] != inner {
		t.Fatalf("scrollsAt = %v", got)
	}
	if got := scrollsAt(root, driver.Point{X: 300}, nil); len(got) != 0 {
		t.Fatalf("outside = %v", got)
	}
}

// TestScrollsAtPassesThroughViewsThatTakeNoPointer turns the wheel over
// views that let the pointer through, as a DataTable's body and overlays
// do: the scroll view they cover is still the one under it.
func TestScrollsAtPassesThroughViewsThatTakeNoPointer(t *testing.T) {
	visible := driver.ViewStyle{Opacity: 1}
	area := driver.Bounds{Size: driver.Size{Width: 100, Height: 100}}
	at := driver.Point{X: 30, Y: 30}
	scroll := &view{id: 2, kind: driver.KindScroll, style: visible, frame: area}
	body := &view{id: 3, kind: driver.KindView, style: visible, frame: area,
		props: driver.ViewProps{PointerEvents: driver.PointerEventsNone}}
	overlay := &view{id: 4, kind: driver.KindView, style: visible, frame: area,
		props: driver.ViewProps{PointerEvents: driver.PointerEventsBoxNone}}
	root := &view{id: 1, kind: driver.KindView, style: visible, frame: area, children: []*view{scroll, body, overlay}}
	if got := scrollsAt(root, at, nil); len(got) != 1 || got[0] != scroll {
		t.Fatalf("scrollsAt through views that take no pointer = %v, want the scroll view", got)
	}
	// A view that takes the pointer keeps the wheel from what it covers.
	overlay.props.PointerEvents = driver.PointerEventsAuto
	if got := scrollsAt(root, at, nil); len(got) != 0 {
		t.Fatalf("scrollsAt under a view that takes the pointer = %v", got)
	}
	// Naming the scroll view as ScrollTarget hands scrolls over the overlay to it.
	overlay.props.ScrollTarget = scroll.id
	if got := scrollsAt(root, at, nil); len(got) != 1 || got[0] != scroll {
		t.Fatalf("scrollsAt with ScrollTarget = %v, want [%v]", got, scroll)
	}
}

// TestBarAtPassesThroughViewsThatTakeNoPointer grabs the bar of a scroll
// view under the views that let the pointer through.
func TestBarAtPassesThroughViewsThatTakeNoPointer(t *testing.T) {
	visible := driver.ViewStyle{Opacity: 1}
	area := driver.Bounds{Size: driver.Size{Width: 100, Height: 100}}
	scroll := &view{id: 2, kind: driver.KindScroll, style: visible, frame: area,
		size: driver.Size{Width: 100, Height: 300}}
	body := &view{id: 3, kind: driver.KindView, style: visible, frame: area,
		props: driver.ViewProps{PointerEvents: driver.PointerEventsNone}}
	overlay := &view{id: 4, kind: driver.KindView, style: visible, frame: area,
		props: driver.ViewProps{PointerEvents: driver.PointerEventsBoxNone}}
	root := &view{id: 1, kind: driver.KindView, style: visible, frame: area, children: []*view{scroll, body, overlay}}
	at := driver.Point{X: 95, Y: 40}
	if got, local := barAt(root, at); got != scroll || local != at {
		t.Fatalf("barAt = %v at %v, want the scroll view at %v", got, local, at)
	}
	overlay.props.PointerEvents = driver.PointerEventsAuto
	if got, _ := barAt(root, at); got != nil {
		t.Fatalf("barAt under a view that takes the pointer = %v", got)
	}
}

func TestBackgroundIsTheNearestOpaqueAncestor(t *testing.T) {
	root := &view{id: 1, style: driver.ViewStyle{Background: driver.RGB(0x112233)}}
	clear := &view{id: 2, parent: root}
	colored := &view{id: 3, parent: clear, style: driver.ViewStyle{Background: driver.RGB(0x445566)}}
	if got := background(colored); got != driver.RGB(0x445566) {
		t.Fatalf("background = %08x", got)
	}
	if got := background(clear); got != driver.RGB(0x112233) {
		t.Fatalf("inherited background = %08x", got)
	}
	if got := background(nil); got != driver.RGB(0xffffff) {
		t.Fatalf("default background = %08x", got)
	}
}

func TestSurfaceBoundsAddsAncestorsAndScrollOffsets(t *testing.T) {
	root := &view{id: 1, kind: driver.KindView, frame: driver.Bounds{Origin: driver.Point{X: 10, Y: 20},
		Size: driver.Size{Width: 200, Height: 200}}, offset: driver.Point{X: 3, Y: 4}}
	child := &view{id: 2, kind: driver.KindView, parent: root, frame: driver.Bounds{Origin: driver.Point{X: 5, Y: 6},
		Size: driver.Size{Width: 30, Height: 40}}}
	w := &window{root: 1, views: []*view{nil, root, child}}
	b, ok := w.surfaceBounds(child)
	if !ok || b != (driver.Bounds{Origin: driver.Point{X: 12, Y: 22}, Size: driver.Size{Width: 30, Height: 40}}) {
		t.Fatalf("surfaceBounds = %+v, %v", b, ok)
	}
	if _, ok := w.surfaceBounds(&view{id: 9}); ok {
		t.Fatal("a detached view reported bounds")
	}
}

func TestMenuKeysSkipEditingRolesAndKeepTheFirst(t *testing.T) {
	w := &window{chrome: chrome{keys: map[string]menuRef{}}}
	w.menuKeys([]driver.MenuEntry{
		{Role: driver.MenuCopy},
		{Label: "Save", Shortcut: "mod+s"},
		{Label: "Save again", Shortcut: "mod+s"},
		{Label: "Disabled", Shortcut: "mod+d", Disabled: true},
		{Label: "Quit", Role: driver.MenuQuit},
	})
	if len(w.chrome.keys) != 2 {
		t.Fatalf("keys = %v", w.chrome.keys)
	}
	if ref := w.chrome.keys["mod+s"]; ref.id != 0 {
		t.Fatalf("mod+s = %+v", ref)
	}
	if ref, ok := w.chrome.keys["alt+f4"]; !ok || ref.role != driver.MenuQuit {
		t.Fatalf("the role's shortcut = %+v, %v", ref, ok)
	}
	if _, ok := w.chrome.keys["mod+c"]; ok {
		t.Fatal("an editing role bound its shortcut")
	}
}

func TestMenuShortcutsLeaveFieldsTheirKeys(t *testing.T) {
	w := &window{chrome: chrome{keys: map[string]menuRef{}}}
	w.menuKeys([]driver.MenuEntry{
		{Label: "Run", Shortcut: "mod+r", NotInText: true},
		{Role: driver.MenuUndo, ID: 7},
	})
	if ref := w.chrome.keys["mod+r"]; !ref.notInText {
		t.Fatalf("mod+r = %+v", ref)
	}
	if ref, ok := w.chrome.keys["mod+z"]; !ok || ref.id != 7 || ref.role != driver.MenuUndo {
		t.Fatalf("mod+z = %+v, %v", ref, ok)
	}
	w.focus = &view{}
	if w.menuShortcut("mod+r") {
		t.Fatal("the menu took a focused field's key")
	}
	if w.menuShortcut("mod+z") {
		t.Fatal("the menu took an editing role shortcut while a field had focus")
	}
}

// TestMenuKeysOfTheNewEditingRoles checks that Paste and Match Style, which no field handles the key of, takes its shortcut from the menu, Delete leaves its own to the field, and neither has a shortcut of its own off macOS.
func TestMenuKeysOfTheNewEditingRoles(t *testing.T) {
	w := &window{chrome: chrome{keys: map[string]menuRef{}}}
	w.menuKeys([]driver.MenuEntry{{Role: driver.MenuPasteAndMatchStyle}, {Role: driver.MenuDelete},
		{Role: driver.MenuPasteAndMatchStyle, Shortcut: "ctrl+shift+v"}, {Role: driver.MenuDelete, Shortcut: "delete"}})
	if ref, ok := w.chrome.keys["ctrl+shift+v"]; !ok || ref.role != driver.MenuPasteAndMatchStyle {
		t.Errorf("ctrl+shift+v = %+v, %v; want Paste and Match Style", ref, ok)
	}
	if len(w.chrome.keys) != 1 {
		t.Errorf("keys = %+v, want ctrl+shift+v alone", w.chrome.keys)
	}
}

func TestMenuHelpers(t *testing.T) {
	for _, r := range []driver.MenuRole{driver.MenuAbout, driver.MenuHide, driver.MenuHideOthers, driver.MenuShowAll,
		driver.MenuServices, driver.MenuBringAllToFront} {
		if !driver.MenuRoleUnsupported(r, driver.OSLinux, false) {
			t.Errorf("%v is supported", r)
		}
	}
	if driver.MenuRoleUnsupported(driver.MenuQuit, driver.OSLinux, false) || driver.MenuRoleUnsupported(driver.MenuCopy, driver.OSLinux, false) {
		t.Fatal("a supported role is unsupported")
	}
	for _, speaks := range []bool{false, true} {
		speechAs(t, speaks)
		if driver.MenuRoleUnsupported(driver.MenuStartSpeaking, driver.OSLinux, speaks) == speaks || driver.MenuRoleUnsupported(driver.MenuStopSpeaking, driver.OSLinux, speaks) == speaks {
			t.Errorf("with speech %v, the Speech items are unsupported: %v", speaks, !speaks)
		}
	}
	if got := shortcutOf(&driver.MenuEntry{Role: driver.MenuQuit}); got != "alt+f4" {
		t.Fatalf("quit shortcut = %q", got)
	}
	if got := shortcutOf(&driver.MenuEntry{Role: driver.MenuQuit, Shortcut: "mod+q"}); got != "mod+q" {
		t.Fatalf("given shortcut = %q", got)
	}
}

func TestEntryStyleCarriesTheTextStyle(t *testing.T) {
	v := &view{id: 4, editorNum: 4, input: driver.InputConfig{Style: driver.TextStyle{
		Font:  driver.Font{Family: "Noto Sans", Size: 15, Weight: driver.FontWeightBold, Italic: true},
		Color: driver.RGB(0x123456), Align: driver.TextAlignEnd, LetterSpacing: 2.5,
	}, PlaceholderColor: driver.RGB(0xff0000), SelectionColor: driver.RGB(0x00ff00)}}
	css := entryStyle(v)
	for _, want := range []string{"transparent", "#nsgo-input-4 *", "placeholder", "rgba(255,0,0,1.000)", "selection { background-color: rgba(0,255,0,0.302)", "caret-color: rgba(0,255,0", `font-family: "Noto Sans"`, "font-size: 15.000px", "font-weight: 700",
		"font-style: italic", "#nsgo-input-4-hint { letter-spacing: 2.500px", "rgba(18,52,86"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS lacks %q:\n%s", want, css)
		}
	}
}

// TestEntryStyleCarriesTheLineHeight checks that a text view and its placeholder take the line height and the font, and that a field's one line does not (#310).
func TestEntryStyleCarriesTheLineHeight(t *testing.T) {
	v := &view{id: 4, editorNum: 4, input: driver.InputConfig{Multiline: true, Style: driver.TextStyle{Font: driver.Font{Size: 15}, LineHeight: 25.5}}}
	css := entryStyle(v)
	for _, want := range []string{"#nsgo-input-4-hint { padding", "#nsgo-input-4-hint { font-size: 15.000px", "#nsgo-input-4-hint { line-height: 25.500px; }"} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS lacks %q:\n%s", want, css)
		}
	}
	v.input.Multiline = false
	if css := entryStyle(v); strings.Contains(css, "line-height") {
		t.Errorf("a field's CSS sets a line height:\n%s", css)
	}
}

// TestMultilineEditorBounds checks that a multiline input's scrolled window
// fills the padding box while a single-line entry stays at the content box (#1598).
func TestMultilineEditorBounds(t *testing.T) {
	pad := driver.Edges{Top: 18, Right: 20, Bottom: 20, Left: 12}
	content := driver.Bounds{Origin: driver.Point{X: 13, Y: 19}, Size: driver.Size{Width: 266, Height: 160}}
	in := driver.InputConfig{Multiline: true, Padding: pad, Content: content}
	want := driver.Bounds{Origin: driver.Point{X: 1, Y: 1}, Size: driver.Size{Width: 298, Height: 198}}
	if got := editorBounds(&in); got != want {
		t.Errorf("multiline editorBounds = %+v, want padding box %+v", got, want)
	}
	in.Multiline = false
	if got := editorBounds(&in); got != content {
		t.Errorf("single-line editorBounds = %+v, want content box %+v", got, content)
	}
}

func TestHistoryKeysStepThroughAPage(t *testing.T) {
	for _, c := range []struct {
		keyval, state uint32
		want          int
	}{
		{gdkLeft, gdkAlt, -1}, {gdkKPRight, gdkAlt, 1}, {gdkBack, 0, -1}, {gdkForward, 0, 1},
		{gdkLeft, 0, 0}, {gdkLeft, gdkAlt | gdkShift, 0}, {gdkBack, gdkControl, 0},
		// Lock keys do not count.
		{gdkLeft, gdkAlt | 1<<1, -1},
	} {
		if got := historyKey(c.keyval, c.state); got != c.want {
			t.Errorf("historyKey(0x%X, 0x%X) = %d, want %d", c.keyval, c.state, got, c.want)
		}
	}
}

func TestMediaErrorsKeepTheFirstLine(t *testing.T) {
	gst := "Error from element /GstPlayBin3:playbin3/GstDecodebin3:decodebin3-0: " +
		"Your GStreamer installation is missing a plug-in.\n" +
		"Your GStreamer installation is missing a plug-in.\n" +
		"../gstdecodebin3.c(3258): mq_slot_check_reconfiguration (): /GstPlayBin3\n" +
		"No suitable plugins found"
	if got := mediaError(gst); !strings.HasPrefix(got, "Your GStreamer installation is missing a plug-in. No") ||
		strings.Contains(got, "\n") {
		t.Errorf("mediaError = %q", got)
	}
	if got := mediaError("Resource not found."); got != "Resource not found." {
		t.Errorf("mediaError = %q", got)
	}
}

func TestVideoFitModes(t *testing.T) {
	for mode, want := range map[driver.ResizeMode]int32{
		driver.Cover: gtkContentFitCover, driver.Contain: gtkContentFitContain,
		driver.Stretch: gtkContentFitFill, driver.Center: gtkContentFitScaleDown,
	} {
		if got := contentFit(mode); got != want {
			t.Errorf("contentFit(%d) = %d, want %d", mode, got, want)
		}
	}
}

func TestAStatusReadsItsWholeText(t *testing.T) {
	text := func(s string) *view { return &view{kind: driver.KindText, plain: s} }
	changed := text("3")
	hidden := text("hidden")
	hidden.style.Hidden = true
	status := &view{kind: driver.KindView, props: driver.ViewProps{Role: driver.RoleStatus}, children: []*view{
		text("Saved"), {kind: driver.KindView, children: []*view{changed, text("files")}},
		{kind: driver.KindImage, props: driver.ViewProps{Label: "done"}}, hidden,
	}}
	if got := statusText(status); got != "Saved 3 files done" {
		t.Errorf("a status reads %q", got)
	}
	status.props.Label = "Saving"
	if got := statusText(status); got != "Saving" {
		t.Errorf("a labelled status reads %q", got)
	}
	if got := statusText(text("1 item")); got != "1 item" {
		t.Errorf("a status text reads %q", got)
	}
}

// TestMenuShowsNoMacRolesNorEmptySubmenus checks which entries the GTK menu shows: neither macOS's roles, nor the Speech items where nothing speaks, nor a Help holder with no items, nor a submenu none of whose items it shows.
func TestMenuShowsNoMacRolesNorEmptySubmenus(t *testing.T) {
	for _, speech := range []bool{false, true} {
		speechAs(t, speech)
		for _, c := range []struct {
			e    driver.MenuEntry
			want bool
		}{
			{driver.MenuEntry{Label: "Copy", Role: driver.MenuCopy}, true},
			{driver.MenuEntry{Role: driver.MenuStartSpeaking}, speech},
			{driver.MenuEntry{Role: driver.MenuServices, Items: []driver.MenuEntry{{Label: "Mine", ID: 1}}}, false},
			{driver.MenuEntry{Label: "Help", Role: driver.MenuHelpMenu}, false},
			{driver.MenuEntry{Label: "Help", Role: driver.MenuHelpMenu, Items: []driver.MenuEntry{{Label: "Docs", ID: 1}}}, true},
			{driver.MenuEntry{Label: "Speech", Items: []driver.MenuEntry{{Role: driver.MenuStartSpeaking}, {Separator: true}, {Role: driver.MenuStopSpeaking}}}, speech},
			{driver.MenuEntry{Label: "Empty"}, true},
		} {
			if got := shown(&c.e); got != c.want {
				t.Errorf("with speech %v, shown(%+v) = %v, want %v", speech, c.e, got, c.want)
			}
		}
	}
}

// speechAs has the backend say speech is available, or not, for the rest of the test.
func speechAs(t *testing.T, ok bool) {
	t.Helper()
	was := speakAvailable
	speakAvailable = func() bool { return ok }
	t.Cleanup(func() { speakAvailable = was })
}

// TestStartSpeakingReadsTheSelection checks what Start Speaking reads of a field: the characters GTK's offsets select, in either order, which are not bytes, or the whole text without a selection.
func TestStartSpeakingReadsTheSelection(t *testing.T) {
	for _, c := range []struct {
		text       string
		start, end int
		want       string
	}{
		{"hello world", 6, 11, "world"},
		{"hello world", 3, 3, "hello world"},
		{"日本語のテキスト", 4, 8, "テキスト"},
		{"日本語のテキスト", 3, 0, "日本語"},
		{"a😀b", 1, 2, "😀"},
		{"abc", 1, 9, "bc"},
	} {
		if got := speechText(c.text, c.start, c.end); got != c.want {
			t.Errorf("speechText(%q, %d, %d) = %q, want %q", c.text, c.start, c.end, got, c.want)
		}
	}
}

// TestTitleBarDoubleClickFollowsGTK maps gtk-titlebar-double-click's values to what GTK 4's header bars do with them.
func TestTitleBarDoubleClickFollowsGTK(t *testing.T) {
	for setting, want := range map[string]titleBarAction{
		"": titleBarToggleMaximize, "toggle-maximize": titleBarToggleMaximize,
		"toggle-maximize-horizontally": titleBarToggleMaximize, "toggle-maximize-vertically": titleBarToggleMaximize,
		"minimize": titleBarMinimize, "lower": titleBarLower, "none": titleBarNone, "menu": titleBarShowMenu,
	} {
		if got := titleBarDoubleClickAction(setting); got != want {
			t.Errorf("titleBarDoubleClickAction(%q) = %d, want %d", setting, got, want)
		}
	}
}

func TestWindowResizeEdge(t *testing.T) {
	size := driver.Size{Width: 800, Height: 600}
	cases := []struct {
		name       string
		at         driver.Point
		wantEdge   int32
		wantCursor string
		wantOK     bool
	}{
		{"center", driver.Point{X: 400, Y: 300}, 0, "", false},
		{"just inside left", driver.Point{X: 10, Y: 300}, 0, "", false},
		{"top-left corner", driver.Point{X: 2, Y: 10}, gdkSurfaceEdgeNorthWest, "nw-resize", true},
		{"top-right corner", driver.Point{X: 790, Y: 2}, gdkSurfaceEdgeNorthEast, "ne-resize", true},
		{"bottom-left corner", driver.Point{X: 10, Y: 598}, gdkSurfaceEdgeSouthWest, "sw-resize", true},
		{"bottom-right corner", driver.Point{X: 798, Y: 592}, gdkSurfaceEdgeSouthEast, "se-resize", true},
		{"north edge", driver.Point{X: 400, Y: 2}, gdkSurfaceEdgeNorth, "n-resize", true},
		{"south edge", driver.Point{X: 400, Y: 598}, gdkSurfaceEdgeSouth, "s-resize", true},
		{"west edge", driver.Point{X: 2, Y: 300}, gdkSurfaceEdgeWest, "w-resize", true},
		{"east edge", driver.Point{X: 798, Y: 300}, gdkSurfaceEdgeEast, "e-resize", true},
		{"outside", driver.Point{X: -1, Y: 300}, 0, "", false},
	}
	for _, tc := range cases {
		edge, cur, ok := windowResizeEdge(tc.at, size)
		if ok != tc.wantOK || edge != tc.wantEdge || cur != tc.wantCursor {
			t.Errorf("%s (%+v): got (%d, %q, %v), want (%d, %q, %v)", tc.name, tc.at, edge, cur, ok, tc.wantEdge, tc.wantCursor, tc.wantOK)
		}
	}
	if _, _, ok := windowResizeEdge(driver.Point{X: 1, Y: 1}, driver.Size{}); ok {
		t.Error("zero-size window reported a resize edge")
	}
}

func TestResizeEdgeGating(t *testing.T) {
	prevMax := gtkWindowIsMaximized
	prevFull := gtkWindowIsFullscreen
	prevW := gtkWidgetGetWidth
	prevH := gtkWidgetGetHeight
	t.Cleanup(func() {
		gtkWindowIsMaximized = prevMax
		gtkWindowIsFullscreen = prevFull
		gtkWidgetGetWidth = prevW
		gtkWidgetGetHeight = prevH
	})

	var maximized, fullscreen int32
	gtkWindowIsMaximized = func(uintptr) int32 { return maximized }
	gtkWindowIsFullscreen = func(uintptr) int32 { return fullscreen }
	gtkWidgetGetWidth = func(uintptr) int32 { return 800 }
	gtkWidgetGetHeight = func(uintptr) int32 { return 600 }

	newWin := func() *window {
		return &window{
			win:     1,
			surface: 2,
			kind:    driver.SurfaceWindow,
			chrome:  chrome{titleBar: driver.TitleBarHidden},
		}
	}
	east := driver.Point{X: 798, Y: 300}

	w := newWin()
	if edge, cur, ok := w.resizeEdge(east); !ok || edge != gdkSurfaceEdgeEast || cur != "e-resize" {
		t.Fatalf("resizable TitleBarHidden: got (%d, %q, %v), want (%d, %q, true)", edge, cur, ok, gdkSurfaceEdgeEast, "e-resize")
	}

	w = newWin()
	w.chrome.titleBar = driver.TitleBarDefault
	if _, _, ok := w.resizeEdge(east); ok {
		t.Error("TitleBarDefault reported a resize edge")
	}

	w = newWin()
	w.chrome.constraints.NoResize = true
	if _, _, ok := w.resizeEdge(east); ok {
		t.Error("NoResize window reported a resize edge")
	}

	w = newWin()
	w.chrome.constraints = driver.WindowConstraints{MinWidth: 800, MaxWidth: 800, MinHeight: 600, MaxHeight: 600}
	if _, _, ok := w.resizeEdge(east); ok {
		t.Error("fixed min==max window reported a resize edge")
	}

	w = newWin()
	w.chrome.constraints = driver.WindowConstraints{MinWidth: 800, MaxWidth: 800}
	if _, _, ok := w.resizeEdge(east); !ok {
		t.Error("single-axis constrained window should still allow resize handles")
	}

	w = newWin()
	maximized = 1
	if _, _, ok := w.resizeEdge(east); ok {
		t.Error("maximized window reported a resize edge")
	}
	maximized = 0

	w = newWin()
	w.chrome.fullScreen = true
	if _, _, ok := w.resizeEdge(east); ok {
		t.Error("chrome.fullScreen window reported a resize edge")
	}

	w = newWin()
	fullscreen = 1
	if _, _, ok := w.resizeEdge(east); ok {
		t.Error("gtkWindowIsFullscreen window reported a resize edge")
	}
	fullscreen = 0

	w = newWin()
	w.transparent = true
	if _, _, ok := w.resizeEdge(east); ok {
		t.Error("transparent window reported a resize edge")
	}

	w = newWin()
	w.embedded = true
	if _, _, ok := w.resizeEdge(east); ok {
		t.Error("embedded window reported a resize edge")
	}

	w = newWin()
	w.kind = driver.SurfacePanel
	if _, _, ok := w.resizeEdge(east); ok {
		t.Error("panel surface reported a resize edge")
	}
}

func TestWindowResizeInputPrecedence(t *testing.T) {
	prevMax := gtkWindowIsMaximized
	prevFull := gtkWindowIsFullscreen
	prevW := gtkWidgetGetWidth
	prevH := gtkWidgetGetHeight
	prevNative := gtkWidgetGetNative
	prevSurf := gtkNativeGetSurface
	prevBeginResize := gdkToplevelBeginResize
	prevDevSrc := gdkDeviceGetSource
	prevEvType := gdkEventGetEventType
	prevEvPos := gdkEventGetPosition
	prevSurfXform := gtkNativeGetSurfaceTransform
	prevComputePt := gtkWidgetComputePoint
	prevBtn := gdkButtonEventGetButton
	prevEvDev := gdkEventGetDevice
	prevEvState := gdkEventGetModifierState
	prevPick := gtkWidgetPick
	prevQueueDraw := gtkWidgetQueueDraw
	t.Cleanup(func() {
		gtkWindowIsMaximized = prevMax
		gtkWindowIsFullscreen = prevFull
		gtkWidgetGetWidth = prevW
		gtkWidgetGetHeight = prevH
		gtkWidgetGetNative = prevNative
		gtkNativeGetSurface = prevSurf
		gdkToplevelBeginResize = prevBeginResize
		gdkDeviceGetSource = prevDevSrc
		gdkEventGetEventType = prevEvType
		gdkEventGetPosition = prevEvPos
		gtkNativeGetSurfaceTransform = prevSurfXform
		gtkWidgetComputePoint = prevComputePt
		gdkButtonEventGetButton = prevBtn
		gdkEventGetDevice = prevEvDev
		gdkEventGetModifierState = prevEvState
		gtkWidgetPick = prevPick
		gtkWidgetQueueDraw = prevQueueDraw
	})

	const (
		mouseDev uintptr = 10
		touchDev uintptr = 11
		gdkSurf  uintptr = 99
	)
	gtkWindowIsMaximized = func(uintptr) int32 { return 0 }
	gtkWindowIsFullscreen = func(uintptr) int32 { return 0 }
	gtkWidgetGetWidth = func(uintptr) int32 { return 800 }
	gtkWidgetGetHeight = func(uintptr) int32 { return 600 }
	gtkWidgetGetNative = func(uintptr) uintptr { return 55 }
	gtkNativeGetSurface = func(uintptr) uintptr { return gdkSurf }
	gtkNativeGetSurfaceTransform = func(_ uintptr, sx, sy *float64) { *sx, *sy = 0, 0 }
	gtkWidgetComputePoint = func(_, _ uintptr, in, out *graphenePoint) int32 { *out = *in; return 1 }
	gtkWidgetPick = func(uintptr, float64, float64, int32) uintptr { return 2 }
	gtkWidgetQueueDraw = func(uintptr) {}
	gdkDeviceGetSource = func(dev uintptr) int32 {
		if dev == touchDev {
			return gdkSourceTouchscreen
		}
		return 0
	}

	type resizeCall struct {
		surface uintptr
		edge    int32
		device  uintptr
		button  int32
		x, y    float64
	}
	var resizes []resizeCall
	gdkToplevelBeginResize = func(surface uintptr, edge int32, device uintptr, button int32, x, y float64, _ uint32) {
		resizes = append(resizes, resizeCall{surface, edge, device, button, x, y})
	}

	var events []driver.Event
	eng := engine.Start(noopPlatform{}, func(*core.Scope) core.Node { return core.View{} }, engine.Options{
		Event: func(_ uint32, ev driver.Event) { events = append(events, ev) },
	})
	t.Cleanup(eng.Close)

	visible := driver.ViewStyle{Opacity: 1}
	scroll := &view{
		id:    1,
		kind:  driver.KindScroll,
		style: visible,
		frame: driver.Bounds{Size: driver.Size{Width: 800, Height: 600}},
		size:  driver.Size{Width: 800, Height: 2000},
	}
	focused := &view{
		id:     2,
		kind:   driver.KindInput,
		parent: scroll,
		style:  visible,
		frame:  driver.Bounds{Origin: driver.Point{X: 20, Y: 20}, Size: driver.Size{Width: 200, Height: 40}},
	}
	popover := &view{
		id:     3,
		kind:   driver.KindView,
		parent: scroll,
		style:  visible,
		frame:  driver.Bounds{Origin: driver.Point{X: 20, Y: 100}, Size: driver.Size{Width: 200, Height: 100}},
		events: 1<<driver.EventPressOutside | 1<<driver.EventTouch | 1<<driver.EventMouseDown,
	}
	scroll.children = []*view{focused, popover}

	w := &window{
		win:       1,
		surface:   2,
		kind:      driver.SurfaceWindow,
		chrome:    chrome{titleBar: driver.TitleBarHidden},
		engine:    eng,
		root:      scroll.id,
		views:     []*view{nil, scroll, focused, popover},
		focus:     focused,
		heldMouse: true,
		animator:  driver.NewAnimator(func(driver.Event) {}),
		ticking:   true,
	}

	// Verify the east edge overlaps the scrollbar grab strip so this exercises precedence.
	east := driver.Point{X: 798, Y: 300}
	if !scroll.bar().Contains(east) {
		t.Fatalf("expected scroll bar to contain east edge %+v", east)
	}

	// 1. Mouse button 1 on the east edge starts WM resize before scrollbar, focus, pressOutside, or fingers.
	w.pointerDown(east, 1, mouseDev, 0, 1)
	if len(resizes) != 1 || resizes[0].edge != gdkSurfaceEdgeEast || resizes[0].button != 1 || resizes[0].device != mouseDev {
		t.Fatalf("resizes = %+v, want 1 east mouse resize", resizes)
	}
	if w.barDrag != nil {
		t.Fatal("scrollbar drag started on resize edge")
	}
	if w.focus != focused {
		t.Fatal("resize press blurred focused entry")
	}
	if !w.pressConsumed || w.pressedDown {
		t.Fatalf("pressConsumed=%v pressedDown=%v, want true/false", w.pressConsumed, w.pressedDown)
	}
	if len(events) != 0 {
		t.Fatalf("dispatched events on resize press = %+v, want none", events)
	}
	if _, ok := w.fingers.Up(east); ok {
		t.Fatal("resize press leaked an active finger in w.fingers")
	}

	// 2. Touch device and X11 touch events do not call gdk_toplevel_begin_resize with button=1.
	resizes = nil
	gdkEventGetEventType = func(uintptr) int32 { return gdkButtonPress }
	if w.beginWindowResize(1, touchDev, east) {
		t.Fatal("beginWindowResize accepted a touch device")
	}
	gdkEventGetEventType = func(uintptr) int32 { return gdkTouchBegin }
	w.currentEvent = 1
	if w.beginWindowResize(1, mouseDev, east) {
		t.Fatal("beginWindowResize accepted a gdkTouchBegin event")
	}
	w.currentEvent = 0
	if w.beginWindowResize(3, mouseDev, east) {
		t.Fatal("beginWindowResize accepted button 3")
	}
	if len(resizes) != 0 {
		t.Fatalf("unexpected resizes for touch/button3: %+v", resizes)
	}

	// 3. shield intercepts button-1 mouse presses on the resize edge before mouseButtonDown.
	var evType int32 = gdkButtonPress
	var evPos = east
	var evBtn uint32 = 1
	var evDev = mouseDev
	gdkEventGetEventType = func(uintptr) int32 { return evType }
	gdkEventGetPosition = func(_ uintptr, x, y *float64) int32 { *x, *y = float64(evPos.X), float64(evPos.Y); return 1 }
	gdkButtonEventGetButton = func(uintptr) uint32 { return evBtn }
	gdkEventGetDevice = func(uintptr) uintptr { return evDev }
	gdkEventGetModifierState = func(uintptr) uint32 { return 0 }

	events = nil
	resizes = nil
	if !w.shield(1) {
		t.Fatal("shield did not intercept resize-edge press")
	}
	if len(resizes) != 1 || resizes[0].edge != gdkSurfaceEdgeEast {
		t.Fatalf("shield resizes = %+v, want 1 east resize", resizes)
	}
	if len(w.mouseHeld) != 0 || len(events) != 0 {
		t.Fatalf("shield resize leaked mouseHeld=%v events=%+v", w.mouseHeld, events)
	}

	// 4. shield lets interior button-1 presses reach mouseButtonDown normally.
	evPos = driver.Point{X: 100, Y: 150}
	resizes = nil
	if w.shield(1) {
		t.Fatal("shield unexpectedly consumed interior press")
	}
	if len(resizes) != 0 {
		t.Fatalf("interior press triggered resize: %+v", resizes)
	}
	if _, held := w.mouseHeld[driver.MouseButtonLeft]; !held {
		t.Fatal("interior press did not record held left mouse button")
	}
	if len(events) == 0 || events[0].Kind != driver.EventInputModality || events[0].Count != driver.ModalityPointer {
		t.Fatalf("interior press events = %+v, want leading pointer EventInputModality", events)
	}
}

func TestResizeEdgeCursorPrecedence(t *testing.T) {
	prevMax := gtkWindowIsMaximized
	prevFull := gtkWindowIsFullscreen
	prevW := gtkWidgetGetWidth
	prevH := gtkWidgetGetHeight
	prevSetName := gtkWidgetSetCursorFromName
	prevSetCur := gtkWidgetSetCursor
	prevXY := pangoLayoutXyToIndex
	t.Cleanup(func() {
		gtkWindowIsMaximized = prevMax
		gtkWindowIsFullscreen = prevFull
		gtkWidgetGetWidth = prevW
		gtkWidgetGetHeight = prevH
		gtkWidgetSetCursorFromName = prevSetName
		gtkWidgetSetCursor = prevSetCur
		pangoLayoutXyToIndex = prevXY
	})

	cstrString := func(p *byte) string {
		if p == nil {
			return ""
		}
		var b []byte
		for i := 0; ; i++ {
			c := *(*byte)(unsafe.Add(unsafe.Pointer(p), i))
			if c == 0 {
				return string(b)
			}
			b = append(b, c)
		}
	}

	var maximized int32
	gtkWindowIsMaximized = func(uintptr) int32 { return maximized }
	gtkWindowIsFullscreen = func(uintptr) int32 { return 0 }
	gtkWidgetGetWidth = func(uintptr) int32 { return 800 }
	gtkWidgetGetHeight = func(uintptr) int32 { return 600 }
	pangoLayoutXyToIndex = func(_ uintptr, _, _ int32, index, trailing *int32) int32 {
		*index, *trailing = 1, 0
		return 1
	}

	cursors := map[uintptr]string{}
	gtkWidgetSetCursorFromName = func(widget uintptr, name *byte) {
		cursors[widget] = cstrString(name)
	}
	gtkWidgetSetCursor = func(uintptr, uintptr) {}

	root := &view{
		id:     1,
		widget: 101,
		kind:   driver.KindView,
		style:  driver.ViewStyle{Opacity: 1, Cursor: driver.CursorCrosshair},
		frame:  driver.Bounds{Size: driver.Size{Width: 800, Height: 600}},
	}
	child := &view{
		id:     2,
		widget: 102,
		kind:   driver.KindView,
		parent: root,
		style:  driver.ViewStyle{Opacity: 1, Cursor: driver.CursorPointer},
		frame:  driver.Bounds{Origin: driver.Point{X: 400, Y: 0}, Size: driver.Size{Width: 400, Height: 300}},
	}
	text := &view{
		id:     3,
		widget: 103,
		kind:   driver.KindText,
		parent: root,
		style:  driver.ViewStyle{Opacity: 1, Cursor: driver.CursorHelp},
		frame:  driver.Bounds{Origin: driver.Point{X: 400, Y: 300}, Size: driver.Size{Width: 400, Height: 300}},
		text:   &textLayout{text: "link", layout: 1},
		spans:  []driver.TextSpan{{Start: 0, End: 4, Cursor: driver.CursorGrab}},
	}
	root.children = []*view{child, text}

	w := &window{
		win:       1,
		surface:   100,
		kind:      driver.SurfaceWindow,
		chrome:    chrome{titleBar: driver.TitleBarHidden},
		root:      root.id,
		views:     []*view{nil, root, child, text},
		pointerIn: true,
	}
	h := registerWindow(w)
	w.handle = h
	t.Cleanup(func() { windowHandles.Delete(h) })

	w.setCursor(root)
	w.setCursor(child)
	w.setCursor(text)

	// 1. Inside child: shows child's cursor.
	w.lastPointer = driver.Point{X: 600, Y: 150}
	w.updatePointerCursor()
	if cursors[w.surface] != "pointer" || cursors[child.widget] != "pointer" || w.cursorEdge != nil {
		t.Fatalf("inside child: surface=%q child=%q cursorEdge=%v", cursors[w.surface], cursors[child.widget], w.cursorEdge)
	}

	// 2. East edge over child: both surface and child widget get the resize cursor.
	w.lastPointer = driver.Point{X: 798, Y: 150}
	w.updatePointerCursor()
	if cursors[w.surface] != "e-resize" || cursors[child.widget] != "e-resize" || w.cursorEdge != child {
		t.Fatalf("east edge over child: surface=%q child=%q cursorEdge=%v", cursors[w.surface], cursors[child.widget], w.cursorEdge)
	}

	// 3. setCursor on the overridden child does not clobber the active resize cursor.
	w.setCursor(child)
	if cursors[child.widget] != "e-resize" {
		t.Fatalf("setCursor clobbered resize cursor: got %q, want e-resize", cursors[child.widget])
	}

	// 4. Move off edge onto text span: child widget restored, text shows span cursor.
	w.lastPointer = driver.Point{X: 600, Y: 450}
	w.updatePointerCursor()
	if w.cursorEdge != nil || cursors[child.widget] != "pointer" {
		t.Fatalf("after leaving child edge: child=%q cursorEdge=%v", cursors[child.widget], w.cursorEdge)
	}
	if w.cursorText != text || cursors[text.widget] != "grab" || cursors[w.surface] != "help" {
		t.Fatalf("on text span: surface=%q text=%q cursorText=%v", cursors[w.surface], cursors[text.widget], w.cursorText)
	}

	// 5. Move onto east edge over text span: resize cursor wins and span cursor is suppressed.
	w.lastPointer = driver.Point{X: 798, Y: 450}
	w.updatePointerCursor()
	if w.cursorText != nil || w.cursorEdge != text || cursors[w.surface] != "e-resize" || cursors[text.widget] != "e-resize" {
		t.Fatalf("east edge over text span: surface=%q text=%q cursorText=%v cursorEdge=%v", cursors[w.surface], cursors[text.widget], w.cursorText, w.cursorEdge)
	}

	// 6. Maximizing while resting on the edge restores the view and span cursors.
	maximized = 1
	w.updatePointerCursor()
	if w.cursorEdge != nil || w.cursorText != text || cursors[w.surface] != "help" || cursors[text.widget] != "grab" {
		t.Fatalf("maximized on edge: surface=%q text=%q cursorText=%v cursorEdge=%v", cursors[w.surface], cursors[text.widget], w.cursorText, w.cursorEdge)
	}

	// 7. Unmaximize back to resize cursor, then leave the window: text widget restores its style cursor.
	maximized = 0
	w.updatePointerCursor()
	if cursors[text.widget] != "e-resize" || w.cursorEdge != text {
		t.Fatalf("unmaximized on edge: text=%q cursorEdge=%v", cursors[text.widget], w.cursorEdge)
	}
	leaveCallback(0, h)
	if w.cursorEdge != nil || w.cursorText != nil || cursors[text.widget] != "help" {
		t.Fatalf("after leave: text=%q cursorEdge=%v cursorText=%v", cursors[text.widget], w.cursorEdge, w.cursorText)
	}
}

func TestSelectableTextCursorFollowsGlyphs(t *testing.T) {
	prevSetName := gtkWidgetSetCursorFromName
	prevSetCur := gtkWidgetSetCursor
	prevXY := pangoLayoutXyToIndex
	t.Cleanup(func() {
		gtkWidgetSetCursorFromName = prevSetName
		gtkWidgetSetCursor = prevSetCur
		pangoLayoutXyToIndex = prevXY
	})

	cstrString := func(p *byte) string {
		if p == nil {
			return ""
		}
		var b []byte
		for i := 0; ; i++ {
			c := *(*byte)(unsafe.Add(unsafe.Pointer(p), i))
			if c == 0 {
				return string(b)
			}
			b = append(b, c)
		}
	}

	// Glyphs occupy x in [0, 100): [0, 50) plain ("plain "), [50, 100) link ("link").
	// x >= 100 is blank trailing space inside the wider text box.
	pangoLayoutXyToIndex = func(_ uintptr, x, _ int32, index, trailing *int32) int32 {
		px := float64(x) / pangoScale
		switch {
		case px >= 0 && px < 50:
			*index, *trailing = 2, 0
			return 1
		case px >= 50 && px < 100:
			*index, *trailing = 7, 0
			return 1
		default:
			return 0
		}
	}

	cursors := map[uintptr]string{}
	gtkWidgetSetCursorFromName = func(widget uintptr, name *byte) {
		cursors[widget] = cstrString(name)
	}
	gtkWidgetSetCursor = func(uintptr, uintptr) {}

	area := &view{
		id:     1,
		widget: 101,
		kind:   driver.KindView,
		props:  driver.ViewProps{SelectionArea: true},
		style:  driver.ViewStyle{Opacity: 1},
		frame:  driver.Bounds{Size: driver.Size{Width: 400, Height: 200}},
	}
	text := &view{
		id:     2,
		widget: 102,
		kind:   driver.KindText,
		parent: area,
		events: 1 << driver.EventPress,
		style:  driver.ViewStyle{Opacity: 1},
		frame:  driver.Bounds{Origin: driver.Point{X: 10, Y: 10}, Size: driver.Size{Width: 300, Height: 30}},
		text:   &textLayout{text: "plain link", layout: 1},
		spans: []driver.TextSpan{
			{Start: 0, End: 6},
			{Start: 6, End: 10, Link: true, Cursor: driver.CursorPointer},
		},
	}
	attach := &view{
		id:     3,
		widget: 103,
		kind:   driver.KindView,
		parent: text,
		style:  driver.ViewStyle{Opacity: 1},
		frame:  driver.Bounds{Origin: driver.Point{X: 10, Y: 5}, Size: driver.Size{Width: 20, Height: 20}},
	}
	text.children = []*view{attach}
	button := &view{
		id:     4,
		widget: 104,
		kind:   driver.KindView,
		parent: area,
		events: 1 << driver.EventPress,
		style:  driver.ViewStyle{Opacity: 1},
		frame:  driver.Bounds{Origin: driver.Point{X: 10, Y: 60}, Size: driver.Size{Width: 120, Height: 30}},
	}
	btnText := &view{
		id:     5,
		widget: 105,
		kind:   driver.KindText,
		parent: button,
		props:  driver.ViewProps{Selectable: driver.SelectableOn},
		style:  driver.ViewStyle{Opacity: 1},
		frame:  driver.Bounds{Size: driver.Size{Width: 120, Height: 30}},
		text:   &textLayout{text: "Copy", layout: 1},
	}
	button.children = []*view{btnText}
	nonSel := &view{
		id:     6,
		widget: 106,
		kind:   driver.KindText,
		parent: area,
		props:  driver.ViewProps{Selectable: driver.SelectableOff},
		style:  driver.ViewStyle{Opacity: 1},
		frame:  driver.Bounds{Origin: driver.Point{X: 10, Y: 100}, Size: driver.Size{Width: 200, Height: 30}},
		text:   &textLayout{text: "plain", layout: 1},
	}
	area.children = []*view{text, button, nonSel}

	w := &window{
		win:       1,
		surface:   100,
		kind:      driver.SurfaceWindow,
		root:      area.id,
		views:     []*view{nil, area, text, attach, button, btnText, nonSel},
		pointerIn: true,
	}

	// 1. Over plain glyphs of selectable text: shows I-beam.
	w.lastPointer = driver.Point{X: 45, Y: 25}
	w.updatePointerCursor()
	if cursors[text.widget] != "text" || w.cursorText != text {
		t.Fatalf("over plain glyphs: text=%q cursorText=%v, want text", cursors[text.widget], w.cursorText)
	}

	// 2. Over trailing blank space inside the same text box: restores default arrow.
	w.lastPointer = driver.Point{X: 200, Y: 25}
	w.updatePointerCursor()
	if cursors[text.widget] != "" || w.cursorText != nil {
		t.Fatalf("over trailing blank space: text=%q cursorText=%v, want empty", cursors[text.widget], w.cursorText)
	}

	// 3. Over link span glyphs: span cursor wins over I-beam.
	w.lastPointer = driver.Point{X: 80, Y: 25}
	w.updatePointerCursor()
	if cursors[text.widget] != "pointer" || w.cursorText != text {
		t.Fatalf("over link glyphs: text=%q cursorText=%v, want pointer", cursors[text.widget], w.cursorText)
	}

	// 4. Over inline attachment child inside text: does not leak I-beam.
	w.lastPointer = driver.Point{X: 25, Y: 20}
	w.updatePointerCursor()
	if cursors[text.widget] != "" || w.cursorText != nil {
		t.Fatalf("over inline attachment: text=%q cursorText=%v, want empty", cursors[text.widget], w.cursorText)
	}

	// 5. Explicit Cursor on the text itself wins over automatic I-beam.
	text.style.Cursor = driver.CursorHelp
	w.setCursor(text)
	w.lastPointer = driver.Point{X: 45, Y: 25}
	w.updatePointerCursor()
	if cursors[text.widget] != "help" || w.cursorText != nil {
		t.Fatalf("explicit text cursor: text=%q cursorText=%v, want help", cursors[text.widget], w.cursorText)
	}
	text.style.Cursor = driver.CursorAuto
	w.setCursor(text)

	// 6. Text inside a pressable button stays default arrow even with SelectableOn.
	w.lastPointer = driver.Point{X: 30, Y: 75}
	w.updatePointerCursor()
	if cursors[btnText.widget] != "" || w.cursorText != nil {
		t.Fatalf("text in pressable button: btnText=%q cursorText=%v, want empty", cursors[btnText.widget], w.cursorText)
	}

	// 7. SelectableOff text inside SelectionArea stays default arrow.
	w.lastPointer = driver.Point{X: 30, Y: 115}
	w.updatePointerCursor()
	if cursors[nonSel.widget] != "" || w.cursorText != nil {
		t.Fatalf("SelectableOff text: nonSel=%q cursorText=%v, want empty", cursors[nonSel.widget], w.cursorText)
	}
}

func TestTextDecorationAndContentBounds(t *testing.T) {
	l := &textLayout{
		width:  60,
		height: 18,
		under:  []rect{{x: 0, y: -3, w: 60, h: 24}},
		over: []decorationLine{
			{x: 0, y: 28, w: 60, t: 4, style: driver.DecorationSolid},
			{x: 0, y: 24, w: 60, t: 3, style: driver.DecorationDouble},
			{x: 0, y: -5, w: 60, t: 3, style: driver.DecorationWavy},
		},
	}
	dec, ok := l.decorationBounds(4, 6)
	if !ok {
		t.Fatal("decorationBounds reported no decorations")
	}
	// Wavy at y=6-5=1 with amp=max(1.5*3,2)=4.5 and AA=1 reaches top <= -5;
	// solid at y=6+28=34 with t=4 and AA=1 reaches bottom >= 39.
	if dec.y > -5 || dec.y+dec.h < 39 || dec.x > 2 || dec.x+dec.w < 66 {
		t.Fatalf("decorationBounds = %+v, want top <= -5, bottom >= 39, left <= 2, right >= 66", dec)
	}
	cb := l.contentBounds(4, 6, 60, 18)
	if cb.y > dec.y || cb.y+cb.h < dec.y+dec.h || cb.x > dec.x || cb.x+cb.w < dec.x+dec.w {
		t.Fatalf("contentBounds = %+v, want to cover decorationBounds %+v", cb, dec)
	}
	// Empty over reports false.
	if _, ok := (&textLayout{width: 40, height: 16}).decorationBounds(0, 0); ok {
		t.Fatal("decorationBounds reported true for empty over")
	}
}

type noopPreparedText struct{}

func (noopPreparedText) Measure(driver.Points) driver.Size    { return driver.Size{} }
func (noopPreparedText) Layout(driver.Size) driver.TextLayout { return noopPreparedText{} }
func (noopPreparedText) Release()                             {}

type noopPlatform struct{}

func (noopPlatform) Prepare(*driver.AttributedText) driver.PreparedText { return noopPreparedText{} }
func (noopPlatform) Mount(*driver.MountBatch)                           {}
func (noopPlatform) RequestFrame()                                      {}
func (noopPlatform) SubmitGPU(driver.GPUFrame)                          {}

func TestTouchBrakingClaimsGlideAndSnap(t *testing.T) {
	prevSource := gdkDeviceGetSource
	gdkDeviceGetSource = func(uintptr) int32 { return gdkSourceTouchscreen }
	t.Cleanup(func() { gdkDeviceGetSource = prevSource })

	var events []driver.Event
	eng := engine.Start(noopPlatform{}, func(*core.Scope) core.Node { return core.View{} }, engine.Options{
		Event: func(_ uint32, ev driver.Event) { events = append(events, ev) },
	})
	t.Cleanup(eng.Close)

	visible := driver.ViewStyle{Opacity: 1}
	root := &view{id: 1, kind: driver.KindView, style: visible, frame: driver.Bounds{Size: driver.Size{Width: 300, Height: 400}}}
	scroll := &view{
		id:     2,
		style:  visible,
		kind:   driver.KindScroll,
		parent: root,
		frame:  driver.Bounds{Size: driver.Size{Width: 300, Height: 400}},
		size:   driver.Size{Width: 300, Height: 2000},
		events: 1<<driver.EventScrollDragStart | 1<<driver.EventScrollDragEnd |
			1<<driver.EventMomentumStart | 1<<driver.EventMomentumEnd | 1<<driver.EventScrollEnd,
	}
	child := &view{
		id:     3,
		style:  visible,
		kind:   driver.KindView,
		parent: scroll,
		frame:  driver.Bounds{Size: driver.Size{Width: 300, Height: 2000}},
		events: 1<<driver.EventPressDown | 1<<driver.EventPressUp | 1<<driver.EventPress,
	}
	scroll.children = []*view{child}
	root.children = []*view{scroll}
	w := &window{
		engine:   eng,
		root:     root.id,
		views:    []*view{nil, root, scroll, child},
		animator: driver.NewAnimator(func(driver.Event) {}),
		ticking:  true,
	}
	count := func(kind driver.EventKind) int {
		n := 0
		for _, ev := range events {
			if ev.Kind == kind {
				n++
			}
		}
		return n
	}
	const touchDevice uintptr = 1
	at := driver.Point{X: 100, Y: 200}

	// 1. Touch down stopping a glide (and touchpad wheelMotion) presses nothing when it lifts.
	m := scrollbar.Release(&scroll.scroll, scroll.frame.Size, scroll.size, driver.Point{Y: 100}, 1.2, 0, 1600, time.Now())
	scroll.offset = driver.Point{Y: 100}
	scroll.glide = &m
	w.wheelMotion = &m
	events = nil
	w.pointerDown(at, 1, touchDevice, 0, 1)
	if scroll.glide != nil || w.wheelMotion != nil {
		t.Fatal("braking pointerDown did not stop glide and wheelMotion")
	}
	if !w.touchMove(driver.Point{X: 100, Y: 196}) {
		t.Fatal("sub-slop touchMove after braking returned false; want true")
	}
	if !w.touchUp() {
		t.Fatal("touchUp after braking without drag returned false; want true")
	}
	w.pointerUp(at)
	if count(driver.EventPressDown) != 0 || count(driver.EventPressUp) != 0 || count(driver.EventPress) != 0 {
		t.Errorf("braking touch pressed child: %+v", events)
	}
	if got := count(driver.EventMomentumEnd); got != 1 {
		t.Errorf("momentum end count = %d, want 1", got)
	}
	if count(driver.EventScrollDragStart) != 0 || count(driver.EventScrollDragEnd) != 0 || count(driver.EventScrollEnd) != 0 {
		t.Errorf("braking tap emitted unexpected scroll events: %+v", events)
	}

	// 2. Touch down stopping a snap presses nothing when it lifts.
	scroll.scrolling = &scrollbar.OffsetAnimation{From: driver.Point{Y: 100}, To: driver.Point{Y: 400}, Start: time.Now(), Momentum: true}
	events = nil
	w.pointerDown(at, 1, touchDevice, 0, 1)
	if scroll.scrolling != nil {
		t.Fatal("braking pointerDown did not stop snap")
	}
	if !w.touchUp() {
		t.Fatal("touchUp after braking snap returned false; want true")
	}
	w.pointerUp(at)
	if count(driver.EventPressDown) != 0 || count(driver.EventPressUp) != 0 || count(driver.EventPress) != 0 {
		t.Errorf("snap braking touch pressed child: %+v", events)
	}
	if got := count(driver.EventMomentumEnd); got != 1 {
		t.Errorf("snap brake momentum end count = %d, want 1", got)
	}
	if count(driver.EventScrollDragStart) != 0 || count(driver.EventScrollDragEnd) != 0 || count(driver.EventScrollEnd) != 0 {
		t.Errorf("snap braking tap emitted unexpected scroll events: %+v", events)
	}

	// 3. Touch down stopping an animated ScrollTo presses nothing and does not emit momentum end.
	scroll.scrolling = &scrollbar.OffsetAnimation{From: driver.Point{Y: 100}, To: driver.Point{Y: 400}, Start: time.Now()}
	events = nil
	w.pointerDown(at, 1, touchDevice, 0, 1)
	if scroll.scrolling != nil {
		t.Fatal("braking pointerDown did not stop animated scroll")
	}
	if !w.touchUp() {
		t.Fatal("touchUp after braking animated scroll returned false; want true")
	}
	w.pointerUp(at)
	if count(driver.EventPressDown) != 0 || count(driver.EventPressUp) != 0 || count(driver.EventPress) != 0 {
		t.Errorf("animated scroll brake pressed child: %+v", events)
	}
	if count(driver.EventMomentumEnd) != 0 {
		t.Errorf("animated scroll brake reported momentum end: %+v", events)
	}

	// 4. Braking touch that drags past TouchSlop scrolls smoothly without pressing child.
	scroll.glide = &m
	scroll.offset = driver.Point{Y: 100}
	events = nil
	w.pointerDown(at, 1, touchDevice, 0, 1)
	if !w.touchMove(driver.Point{X: 100, Y: 195}) {
		t.Fatal("sub-slop move during braking drag returned false")
	}
	if count(driver.EventScrollDragStart) != 0 {
		t.Fatal("sub-slop move started drag")
	}
	if !w.touchMove(driver.Point{X: 100, Y: 150}) {
		t.Fatal("move past slop during braking drag returned false")
	}
	if !w.touchMove(driver.Point{X: 100, Y: 110}) {
		t.Fatal("continued move during braking drag returned false")
	}
	if count(driver.EventScrollDragStart) != 1 {
		t.Errorf("drag start count = %d, want 1", count(driver.EventScrollDragStart))
	}
	if scroll.offset.Y <= 100 {
		t.Errorf("offset.Y = %v, want > 100 after braking drag", scroll.offset.Y)
	}
	if !w.touchUp() {
		t.Fatal("touchUp after braking drag returned false")
	}
	w.pointerUp(driver.Point{X: 100, Y: 110})
	if count(driver.EventScrollDragEnd) != 1 {
		t.Errorf("drag end count = %d, want 1", count(driver.EventScrollDragEnd))
	}
	if count(driver.EventPressDown) != 0 || count(driver.EventPressUp) != 0 || count(driver.EventPress) != 0 {
		t.Errorf("braking drag pressed child: %+v", events)
	}
	scroll.glide = nil

	// 5. Touch at rest delivers press down, press up and press to the child.
	events = nil
	w.pointerDown(at, 1, touchDevice, 0, 1)
	if w.touchMove(driver.Point{X: 100, Y: 196}) {
		t.Fatal("sub-slop touchMove at rest returned true; want false")
	}
	if w.touchUp() {
		t.Fatal("touchUp at rest without drag returned true; want false")
	}
	w.pointerUp(at)
	if count(driver.EventPressDown) != 1 || count(driver.EventPressUp) != 1 || count(driver.EventPress) != 1 {
		t.Errorf("tap at rest events = %+v; want 1 PressDown, 1 PressUp, 1 Press", events)
	}

	// 6. NoScroll leaves touches alone.
	scroll.scroll.Behavior.NoScroll = true
	scroll.glide = &m
	events = nil
	w.pointerDown(at, 1, touchDevice, 0, 1)
	w.touchUp()
	w.pointerUp(at)
	if scroll.glide == nil {
		t.Fatal("NoScroll view had its glide cleared")
	}
	if count(driver.EventPressDown) != 1 || count(driver.EventPressUp) != 1 || count(driver.EventPress) != 1 {
		t.Errorf("tap on NoScroll view events = %+v; want 1 PressDown, 1 PressUp, 1 Press", events)
	}
}

func TestFontMetricsStayBounded(t *testing.T) {
	var m map[fontKey]driver.Points
	for i := range maxFontMetrics * 3 {
		remember(&m, fontKey{font: driver.FontKeyOf(driver.Font{Size: driver.Points(i)})}, driver.Points(i))
		if len(m) > maxFontMetrics {
			t.Fatalf("%d metrics cached, want at most %d", len(m), maxFontMetrics)
		}
	}
	last := fontKey{font: driver.FontKeyOf(driver.Font{Size: maxFontMetrics*3 - 1})}
	if m[last] != maxFontMetrics*3-1 {
		t.Error("the latest metric is not cached")
	}
}

func TestShieldedTouchpadScrollGlidesAndInterrupts(t *testing.T) {
	var events []driver.Event
	eng := engine.Start(noopPlatform{}, func(*core.Scope) core.Node { return core.View{} }, engine.Options{
		Event: func(_ uint32, ev driver.Event) { events = append(events, ev) },
	})
	t.Cleanup(eng.Close)

	visible := driver.ViewStyle{Opacity: 1}
	root := &view{id: 1, kind: driver.KindView, style: visible, frame: driver.Bounds{Size: driver.Size{Width: 300, Height: 400}}}
	scroll := &view{
		id:     2,
		style:  visible,
		kind:   driver.KindScroll,
		parent: root,
		frame:  driver.Bounds{Size: driver.Size{Width: 300, Height: 400}},
		size:   driver.Size{Width: 300, Height: 10000},
		events: 1<<driver.EventMomentumStart | 1<<driver.EventMomentumEnd | 1<<driver.EventScrollEnd,
	}
	root.children = []*view{scroll}
	w := &window{
		engine:   eng,
		root:     root.id,
		views:    []*view{nil, root, scroll},
		animator: driver.NewAnimator(func(driver.Event) {}),
		ticking:  true,
	}
	count := func(kind driver.EventKind) int {
		n := 0
		for _, ev := range events {
			if ev.Kind == kind {
				n++
			}
		}
		return n
	}

	at := driver.Point{X: 100, Y: 100}
	now := time.Now()

	// 1. Shielded smooth surface-unit scroll deltas followed by a stop event
	// glide past the deltas, decelerate smoothly, and come to rest.
	w.shieldScrollEvent(0, at, 0, 16, true, true, false, 1000, now)
	w.shieldScrollEvent(0, at, 0, 16, true, true, false, 1008, now.Add(8*time.Millisecond))
	w.shieldScrollEvent(0, at, 0, 16, true, true, false, 1016, now.Add(16*time.Millisecond))
	w.shieldScrollEvent(0, at, 0, 0, true, true, true, 1016, now.Add(16*time.Millisecond))
	if scroll.offset.Y != 48 {
		t.Fatalf("offset after deltas = %v, want 48", scroll.offset.Y)
	}
	if scroll.glide == nil || w.wheelMotion == nil {
		t.Fatal("shielded touchpad stop did not start wheel glide")
	}
	if count(driver.EventMomentumStart) != 1 {
		t.Fatalf("momentum start count = %d, want 1", count(driver.EventMomentumStart))
	}
	startOffset := scroll.offset.Y
	stepTime := time.Now()
	prevStep := driver.Points(0)
	prevPos := startOffset
	done := false
	for i := 1; i <= 400; i++ {
		if !w.stepGlide(scroll, stepTime.Add(time.Duration(i)*16*time.Millisecond)) {
			done = true
			break
		}
		step := scroll.offset.Y - prevPos
		if i > 2 && step > prevStep+0.01 {
			t.Fatalf("glide step %d accelerated: %v > %v", i, step, prevStep)
		}
		prevStep, prevPos = step, scroll.offset.Y
	}
	if !done {
		t.Fatal("glide did not finish")
	}
	if scroll.offset.Y <= startOffset+200 {
		t.Fatalf("glided to %v, want well past %v", scroll.offset.Y, startOffset)
	}
	if scroll.glide != nil || w.wheelMotion != nil {
		t.Fatal("completed glide left glide or wheelMotion set")
	}
	if count(driver.EventMomentumEnd) != 1 || count(driver.EventScrollEnd) != 1 {
		t.Fatalf("end events: momentumEnd=%d scrollEnd=%d, want 1/1", count(driver.EventMomentumEnd), count(driver.EventScrollEnd))
	}

	// 2. Touchpad hold (fingers landing over the shield) interrupts an active glide.
	events = nil
	w.shieldScrollEvent(0, at, 0, 16, true, true, false, 2000, now)
	w.shieldScrollEvent(0, at, 0, 16, true, true, false, 2008, now.Add(8*time.Millisecond))
	w.shieldScrollEvent(0, at, 0, 0, true, true, true, 2008, now.Add(8*time.Millisecond))
	if scroll.glide == nil || w.wheelMotion == nil {
		t.Fatal("second shielded flick did not start glide")
	}
	w.shieldTouchpadHold(gdkTouchpadPhaseBegin, 2040, now.Add(40*time.Millisecond))
	if scroll.glide != nil || w.wheelMotion != nil {
		t.Fatal("shielded touchpad hold did not stop active glide")
	}
	if count(driver.EventMomentumEnd) != 1 {
		t.Fatalf("momentum end after hold = %d, want 1", count(driver.EventMomentumEnd))
	}
	// Lifting fingers without scrolling clears the hold without starting a glide.
	w.shieldTouchpadHold(gdkTouchpadPhaseEnd, 2080, now.Add(80*time.Millisecond))
	if w.shieldScroll.active || scroll.glide != nil {
		t.Fatal("hold end without deltas left tracker active or started glide")
	}

	// 3. A new shielded scroll without a hold also stops an active glide.
	events = nil
	w.shieldScrollEvent(0, at, 0, 16, true, true, false, 3000, now)
	w.shieldScrollEvent(0, at, 0, 16, true, true, false, 3008, now.Add(8*time.Millisecond))
	w.shieldScrollEvent(0, at, 0, 0, true, true, true, 3008, now.Add(8*time.Millisecond))
	if scroll.glide == nil {
		t.Fatal("third shielded flick did not start glide")
	}
	w.shieldScrollEvent(0, at, 0, 10, true, true, false, 3050, now.Add(50*time.Millisecond))
	if scroll.glide != nil || w.wheelMotion != nil {
		t.Fatal("new shielded scroll did not stop previous glide")
	}
	if count(driver.EventMomentumEnd) != 1 {
		t.Fatalf("momentum end after new scroll = %d, want 1", count(driver.EventMomentumEnd))
	}
	// Pausing before stop ends cleanly without gliding.
	w.shieldScrollEvent(0, at, 0, 0, true, true, true, 3250, now.Add(250*time.Millisecond))
	if scroll.glide != nil || w.wheelMotion != nil {
		t.Fatal("paused stop unexpectedly started glide")
	}

	// 4. Discrete mouse wheel and Control+scroll never start a glide.
	w.shieldScrollEvent(0, at, 0, 1, false, false, false, 4000, now)
	if w.shieldScroll.active || scroll.glide != nil {
		t.Fatal("discrete wheel activated shieldScroll or started glide")
	}
	w.shieldScrollEvent(gdkControl, at, 0, 16, true, true, false, 4100, now)
	w.shieldScrollEvent(gdkControl, at, 0, 16, true, true, false, 4108, now.Add(8*time.Millisecond))
	w.shieldScrollEvent(gdkControl, at, 0, 0, true, true, true, 4108, now.Add(8*time.Millisecond))
	if w.shieldScroll.active || scroll.glide != nil {
		t.Fatal("Control+scroll activated shieldScroll or started glide")
	}

	// 5. Shift swaps axes so vertical touchpad flicks glide a horizontal scroll view.
	scroll.scroll.Horizontal = true
	scroll.size = driver.Size{Width: 10000, Height: 400}
	scroll.offset = driver.Point{}
	w.shieldScrollEvent(gdkShift, at, 0, 16, true, true, false, 5000, now)
	w.shieldScrollEvent(gdkShift, at, 0, 16, true, true, false, 5008, now.Add(8*time.Millisecond))
	w.shieldScrollEvent(gdkShift, at, 0, 0, true, true, true, 5008, now.Add(8*time.Millisecond))
	if scroll.offset.X != 32 || scroll.glide == nil {
		t.Fatalf("Shift horizontal scroll: offset.X=%v glide=%v, want 32 and non-nil", scroll.offset.X, scroll.glide != nil)
	}
	w.stopWheelGlide()

	// 6. ReduceMotion suppresses gliding.
	w.env.ReduceMotion = true
	w.shieldScrollEvent(gdkShift, at, 0, 16, true, true, false, 6000, now)
	w.shieldScrollEvent(gdkShift, at, 0, 16, true, true, false, 6008, now.Add(8*time.Millisecond))
	w.shieldScrollEvent(gdkShift, at, 0, 0, true, true, true, 6008, now.Add(8*time.Millisecond))
	if scroll.glide != nil {
		t.Fatal("ReduceMotion did not suppress shielded glide")
	}
}

func TestShieldedTouchpadScrollOnWheelAndCleanup(t *testing.T) {
	var events []driver.Event
	eng := engine.Start(noopPlatform{}, func(*core.Scope) core.Node { return core.View{} }, engine.Options{
		Event: func(_ uint32, ev driver.Event) { events = append(events, ev) },
	})
	t.Cleanup(eng.Close)

	visible := driver.ViewStyle{Opacity: 1}
	root := &view{id: 1, kind: driver.KindView, style: visible, frame: driver.Bounds{Size: driver.Size{Width: 300, Height: 400}}}
	taker := &view{
		id:     2,
		style:  visible,
		kind:   driver.KindView,
		parent: root,
		frame:  driver.Bounds{Size: driver.Size{Width: 300, Height: 400}},
		events: 1 << driver.EventWheel,
	}
	root.children = []*view{taker}
	w := &window{
		engine:   eng,
		root:     root.id,
		views:    []*view{nil, root, taker},
		animator: driver.NewAnimator(func(driver.Event) {}),
		ticking:  true,
	}

	at := driver.Point{X: 50, Y: 60}
	now := time.Now()
	w.shieldScrollEvent(0, at, 0, 12, true, true, false, 1000, now)
	w.shieldScrollEvent(0, at, 0, 12, true, true, false, 1008, now.Add(8*time.Millisecond))
	w.shieldScrollEvent(0, at, 0, 12, true, true, false, 1016, now.Add(16*time.Millisecond))
	w.shieldScrollEvent(0, at, 0, 0, true, true, true, 1016, now.Add(16*time.Millisecond))

	if len(events) != 4 {
		t.Fatalf("wheel events = %d, want 4 (3 changed + 1 ended)", len(events))
	}
	end := events[3]
	if end.Kind != driver.EventWheel || end.Phase != driver.GestureEnded || !end.Precise {
		t.Fatalf("end event = %+v, want precise EventWheel GestureEnded", end)
	}
	if math.Abs(float64(end.Velocity.Y)-(-1500)) > 5 {
		t.Fatalf("end Velocity.Y = %v, want ~-1500", end.Velocity.Y)
	}
	if w.wheelTaker != nil {
		t.Fatal("wheelTaker was not cleared after GestureEnded")
	}

	// Paused lift over OnWheel still sends GestureEnded with zero velocity.
	events = nil
	w.shieldScrollEvent(0, at, 0, 12, true, true, false, 2000, now)
	w.shieldScrollEvent(0, at, 0, 12, true, true, false, 2008, now.Add(8*time.Millisecond))
	w.shieldScrollEvent(0, at, 0, 0, true, true, true, 2200, now.Add(200*time.Millisecond))
	if len(events) != 3 || events[2].Phase != driver.GestureEnded || events[2].Velocity != (driver.Point{}) {
		t.Fatalf("paused OnWheel events = %+v, want final GestureEnded with zero velocity", events)
	}

	// pointerDown resets an in-progress shieldScroll cleanly.
	w.shieldScrollEvent(0, at, 0, 12, true, true, false, 3000, now)
	if !w.shieldScroll.active {
		t.Fatal("shieldScroll should be active")
	}
	w.pointerDown(at, 1, 0, 0, 1)
	if w.shieldScroll.active {
		t.Fatal("pointerDown did not reset shieldScroll")
	}
}

func TestBackdropPath(t *testing.T) {
	root := &view{id: 1, frame: driver.Bounds{Size: driver.Size{Width: 400, Height: 300}},
		style: driver.ViewStyle{Opacity: 1}}
	scroll := &view{id: 2, parent: root,
		frame:  driver.Bounds{Origin: driver.Point{X: 20, Y: 30}, Size: driver.Size{Width: 200, Height: 150}},
		offset: driver.Point{X: 5.4, Y: 10.6}, // rounds to (5, 11) as allocateView does
		style:  driver.ViewStyle{Opacity: 1}}
	host := &view{id: 3, parent: scroll,
		frame: driver.Bounds{Origin: driver.Point{X: 40, Y: 50}, Size: driver.Size{Width: 80, Height: 60}},
		style: driver.ViewStyle{Opacity: 1, Transform: driver.Transform{Scale: 2}}}
	detached := &view{id: 4, frame: driver.Bounds{Size: driver.Size{Width: 10, Height: 10}},
		style: driver.ViewStyle{Opacity: 1}}

	if _, _, ok := backdropPath(nil, host); ok {
		t.Error("backdropPath(nil, host) succeeded")
	}
	if _, _, ok := backdropPath(root, nil); ok {
		t.Error("backdropPath(root, nil) succeeded")
	}
	if _, _, ok := backdropPath(root, root); ok {
		t.Error("backdropPath(root, root) succeeded; root has no backdrop")
	}
	if _, _, ok := backdropPath(root, detached); ok {
		t.Error("backdropPath(root, detached) succeeded")
	}

	path, surfaceToHost, ok := backdropPath(root, host)
	if !ok {
		t.Fatal("backdropPath(root, host) returned ok=false")
	}
	if len(path) != 2 || path[root] != scroll || path[scroll] != host {
		t.Fatalf("path = %v, want root->scroll->host", path)
	}
	// Verify surfaceToHost is the exact inverse of host's composed placement.
	hostToSurface := root.placement(0, 0).Mul(scroll.placement(0, 0)).Mul(host.placement(5, 11))
	for _, pt := range [][2]float64{{0, 0}, {40, 30}, {80, 60}, {-10, -5}} {
		sx, sy := hostToSurface.Apply(pt[0], pt[1])
		hx, hy := surfaceToHost.Apply(sx, sy)
		if !closeTo(hx, pt[0]) || !closeTo(hy, pt[1]) {
			t.Errorf("local (%g,%g) -> surface (%g,%g) -> local (%g,%g)", pt[0], pt[1], sx, sy, hx, hy)
		}
	}

	// A layout scale animation starting from zero is clamped by layoutScale so picking can invert it, and the backdrop path still maps through it.
	collapsed := &view{id: 6, parent: root,
		frame: driver.Bounds{Size: driver.Size{Width: 10, Height: 10}},
		style: driver.ViewStyle{Opacity: 1}}
	collapsed.layout = &layoutAnim{fade: &driver.LayoutTransition{Property: driver.LayoutScale}, shownPart: 0}
	if _, _, ok := backdropPath(root, collapsed); !ok {
		t.Error("backdropPath through a collapsed layout scale failed")
	}
}

func TestAccessibilityLevelAndSpinButton(t *testing.T) {
	if got := roleNick(driver.KindInput, &driver.ViewProps{Role: driver.RoleSpinButton}, false); got != "spin-button" {
		t.Errorf("spin button input roleNick = %q, want spin-button", got)
	}
	if got := roleNick(driver.KindView, &driver.ViewProps{Role: driver.RoleHeader}, false); got != "heading" {
		t.Errorf("header roleNick = %q, want heading", got)
	}

	const levelProp = int32(42)
	prevEnums := enums
	prevInit := gValueInit
	prevUnset := gValueUnset
	prevSetInt := gValueSetInt
	prevSetBool := gValueSetBoolean
	prevSetStr := gValueSetString
	prevUpdateProp := gtkAccessibleUpdatePropertyValue
	prevResetProp := gtkAccessibleResetProperty
	prevUpdateState := gtkAccessibleUpdateStateValue
	prevResetState := gtkAccessibleResetState
	t.Cleanup(func() {
		enums = prevEnums
		gValueInit = prevInit
		gValueUnset = prevUnset
		gValueSetInt = prevSetInt
		gValueSetBoolean = prevSetBool
		gValueSetString = prevSetStr
		gtkAccessibleUpdatePropertyValue = prevUpdateProp
		gtkAccessibleResetProperty = prevResetProp
		gtkAccessibleUpdateStateValue = prevUpdateState
		gtkAccessibleResetState = prevResetState
	})

	enums = map[string]map[string]int32{
		"property": {"label": 1, "description": 2, "value-text": 3, "level": levelProp},
		"state":    {"disabled": -1, "selected": -1, "checked": -1, "pressed": -1, "expanded": -1, "hidden": -1, "busy": -1, "invalid": -1},
	}
	var lastType uintptr
	gValueInit = func(_ *gValue, typ uintptr) {
		lastType = typ
	}
	gValueUnset = func(*gValue) {}
	gValueSetInt = func(v *gValue, n int32) { v.data[0] = uint64(uint32(n)) }
	gValueSetBoolean = func(v *gValue, n int32) { v.data[0] = uint64(uint32(n)) }
	gValueSetString = func(*gValue, *byte) {}
	gtkAccessibleUpdateStateValue = func(uintptr, int32, *int32, *gValue) {}
	gtkAccessibleResetState = func(uintptr, int32) {}

	var ops []int32
	gtkAccessibleUpdatePropertyValue = func(_ uintptr, _ int32, prop *int32, val *gValue) {
		if *prop == levelProp {
			if lastType != gTypeInt {
				t.Errorf("level property GType = %d, want gTypeInt (%d)", lastType, gTypeInt)
			}
			ops = append(ops, int32(val.data[0]))
		}
	}
	gtkAccessibleResetProperty = func(_ uintptr, prop int32) {
		if prop == levelProp {
			ops = append(ops, 0)
		}
	}

	w := &window{}
	v := &view{widget: 1, props: driver.ViewProps{Role: driver.RoleHeader, Level: 3}}
	w.updateAccess(v)
	v.props.Level = 2
	w.updateAccess(v)
	v.props.Level = 2
	w.updateAccess(v)
	v.props.Level = 0
	w.updateAccess(v)
	want := []int32{3, 2, 0}
	if len(ops) != len(want) {
		t.Fatalf("level ops = %v, want %v", ops, want)
	}
	for i := range want {
		if ops[i] != want[i] {
			t.Fatalf("level ops = %v, want %v", ops, want)
		}
	}
}

func TestScrollZoomAndHitTesting(t *testing.T) {
	w := &window{animator: driver.NewAnimator(nil), env: driver.Environment{ReduceMotion: true}}
	child := &view{id: 2, kind: driver.KindView, frame: driver.Bounds{Origin: driver.Point{X: 20, Y: 30}, Size: driver.Size{Width: 40, Height: 40}},
		style: driver.ViewStyle{Opacity: 1}}
	scroll := &view{id: 1, kind: driver.KindScroll, frame: driver.Bounds{Size: driver.Size{Width: 200, Height: 200}},
		size: driver.Size{Width: 200, Height: 200}, style: driver.ViewStyle{Opacity: 1}, children: []*view{child}}
	child.parent = scroll
	w.views = []*view{nil, scroll, child}
	w.root = 1

	old := scroll.scroll
	scroll.scroll = driver.ScrollConfig{MinZoomScale: 0.5, MaxZoomScale: 4, ZoomScale: 2}
	w.configureScrollZoom(scroll, &old)
	if scroll.zoomScale() != 2 || scroll.zoomValue() != 2 {
		t.Fatalf("initial zoom = %v / %v, want 2", scroll.zoomScale(), scroll.zoomValue())
	}
	if got := hit(scroll, driver.Point{X: 50, Y: 70}, func(*view) bool { return true }); got != child {
		t.Fatalf("hit at zoomed child = %v, want child", got)
	}
	if got := hit(scroll, driver.Point{X: 25, Y: 35}, func(*view) bool { return true }); got != scroll {
		t.Fatalf("hit at unzoomed origin = %v, want scroll", got)
	}
	w.zoomTo(scroll, &driver.ZoomRequest{Scale: 3, Center: &driver.Point{X: 50, Y: 50}}, false)
	if scroll.zoomScale() != 3 || scroll.offset != (driver.Point{X: 50, Y: 50}) {
		t.Fatalf("after zoomTo(3): zoom=%v offset=%+v, want 3 and (50, 50)", scroll.zoomScale(), scroll.offset)
	}
	// Ctrl+wheel zooms around pointer and clamps to MaxZoomScale.
	if !w.wheelZoom(driver.Point{X: 100, Y: 100}, -10) {
		t.Fatal("wheelZoom did not claim zooming scroll view")
	}
	if scroll.zoomScale() != 4 {
		t.Fatalf("clamped wheelZoom = %v, want 4", scroll.zoomScale())
	}
}

func TestCanvasRasterScaleFollowsStyleAndScrollZoom(t *testing.T) {
	w := &window{env: driver.Environment{PixelRatio: 2}}
	scroll := &view{kind: driver.KindScroll, scroll: driver.ScrollConfig{MinZoomScale: 0.5, MaxZoomScale: 4, ZoomScale: 2}, zoom: 2}
	holder := &view{kind: driver.KindView, parent: scroll, style: driver.ViewStyle{Opacity: 1, Transform: driver.Transform{Scale: 1.5}}}
	canvas := &view{kind: driver.KindCanvas, parent: holder, style: driver.ViewStyle{Opacity: 1}}

	// Scroll zoom 2x * style transform 1.5x = 3x * pixelRatio 2 = 6.
	if got := w.canvasRasterScale(canvas, 100, 100); got != 6 {
		t.Fatalf("combined canvasRasterScale = %v, want 6", got)
	}
	// Step rounding: style scale 2.2 rounds up to step 2.5 (no scroll zoom).
	scroll.scroll = driver.ScrollConfig{}
	scroll.zoom = 1
	holder.style.Transform.Scale = 2.2
	if got := w.canvasRasterScale(canvas, 100, 100); got != 5 {
		t.Fatalf("stepped canvasRasterScale = %v, want 5", got)
	}
	// Cap at 4x (8 px/pt at ratio 2).
	holder.style.Transform.Scale = 8
	if got := w.canvasRasterScale(canvas, 100, 100); got != 8 {
		t.Fatalf("capped canvasRasterScale = %v, want 8", got)
	}
	// Large canvas past 4096×4096 at base ratio 2 stays at base ratio 2.
	if got := w.canvasRasterScale(canvas, 2048, 2048); got != 2 {
		t.Fatalf("budget-capped canvasRasterScale = %v, want 2", got)
	}
}

// A test's pinned ReduceMotion: false wins over the machine's Reduce Motion, as a test host's windows read the app's pinned environment.
func TestPinnedMotionWinsOverTheMachines(t *testing.T) {
	for _, pinned := range []bool{false, true} {
		w := &window{animator: driver.NewAnimator(nil), env: driver.Environment{ReduceMotion: true}, ticking: true,
			envPin: func(env driver.Environment) driver.Environment { env.ReduceMotion = pinned; return env }}
		scroll := &view{id: 1, kind: driver.KindScroll, frame: driver.Bounds{Size: driver.Size{Width: 200, Height: 200}},
			size: driver.Size{Width: 400, Height: 400}, style: driver.ViewStyle{Opacity: 1}}
		w.views = []*view{nil, scroll}
		w.root = 1
		scroll.scroll = driver.ScrollConfig{MinZoomScale: 0.5, MaxZoomScale: 4, ZoomScale: 1}
		w.zoomTo(scroll, &driver.ZoomRequest{Scale: 3}, true)
		if animated := scroll.zooming != nil; animated == pinned {
			t.Errorf("pinned ReduceMotion %v: animated zoom %v", pinned, animated)
		}
	}
}

// TestScrollByCarriesAGlide inserts rows above a gliding view, as an
// anchored Scroll does: the glide goes on from the shifted offset and
// stops at the content's new edges.
func TestScrollByCarriesAGlide(t *testing.T) {
	eng := engine.Start(noopPlatform{}, func(*core.Scope) core.Node { return core.View{} }, engine.Options{})
	t.Cleanup(eng.Close)
	for _, c := range []struct {
		name             string
		offset, velocity driver.Points
		insert           driver.Points
		touchpad         bool
		want             driver.Points // where it stops; 0 for where it would have plus insert
	}{
		{name: "down", offset: 2500, velocity: 1, insert: 960},
		{name: "down to the new end", offset: 5300, velocity: 1.5, insert: 960, want: 6560},
		{name: "up to the top", offset: 300, velocity: -1.5, insert: 100, want: -1},
		{name: "touchpad up to the top", offset: 300, velocity: -1.5, insert: 100, touchpad: true, want: -1},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, scroll := scrollByWindow(eng)
			scroll.offset.Y = c.offset
			start := time.Now()
			if c.touchpad {
				w.wheeled = scroll
				w.wheelGlide(0, float32(c.velocity))
			} else {
				lo, hi := scrollbar.Limits(&scroll.scroll, scroll.frame.Size, scroll.size, false)
				m := scrollbar.Release(&scroll.scroll, scroll.frame.Size, scroll.size, scroll.offset, float32(c.velocity), lo, hi, start)
				scroll.glide = &m
			}
			if scroll.glide == nil {
				t.Fatal("the view does not glide")
			}
			end := start.Add(10 * time.Second)
			want := c.want
			if want == 0 {
				ref := *scroll.glide
				at, _ := ref.At(end)
				want = at + c.insert
			} else if want < 0 {
				want = 0
			}

			w.stepGlide(scroll, start.Add(50*time.Millisecond))
			before := scroll.offset.Y
			scroll.size.Height += c.insert
			w.scrollBy(scroll, driver.Point{Y: c.insert})
			if got := scroll.offset.Y; got != before+c.insert {
				t.Fatalf("scrollBy moved %v to %v, want %v", before, got, before+c.insert)
			}
			w.stepGlide(scroll, start.Add(66*time.Millisecond))
			if step := scroll.offset.Y - before - c.insert; step*c.velocity <= 0 || math.Abs(float64(step)) > 40 {
				t.Fatalf("the next frame moved %v from the shifted offset %v", step, before+c.insert)
			}
			if w.stepGlide(scroll, end); scroll.glide != nil {
				t.Fatal("the glide did not end")
			}
			if got := scroll.offset.Y; math.Abs(float64(got-want)) > 0.01 {
				t.Errorf("it stopped at %v, want %v", got, want)
			}
		})
	}
}

// TestScrollByCarriesAFingerDrag inserts rows above a view a finger drags:
// the next move goes on from the shifted offset.
func TestScrollByCarriesAFingerDrag(t *testing.T) {
	eng := engine.Start(noopPlatform{}, func(*core.Scope) core.Node { return core.View{} }, engine.Options{})
	t.Cleanup(eng.Close)
	w, scroll := scrollByWindow(eng)
	scroll.offset.Y = 2500
	w.touchDown(driver.Point{X: 100, Y: 300})
	w.touchMove(driver.Point{X: 100, Y: 250})
	w.touchMove(driver.Point{X: 100, Y: 240})
	if got := scroll.offset.Y; got != 2510 {
		t.Fatalf("the drag moved to %v, want 2510", got)
	}
	scroll.size.Height += 960
	w.scrollBy(scroll, driver.Point{Y: 960})
	w.touchMove(driver.Point{X: 100, Y: 230})
	if got := scroll.offset.Y; got != 3480 {
		t.Fatalf("after rows landed above, the drag moved to %v, want 3480", got)
	}
}

// TestWheelEasesNotchesAndCarriesScrollBy turns a mouse wheel over a
// scroll view: the notches ease to where they add up, rows landing above
// carry that movement along, a reversed notch moves on from the shown
// offset, and a touchpad's scroll takes over at once.
func TestWheelEasesNotchesAndCarriesScrollBy(t *testing.T) {
	eng := engine.Start(noopPlatform{}, func(*core.Scope) core.Node { return core.View{} }, engine.Options{})
	t.Cleanup(eng.Close)
	w, scroll := scrollByWindow(eng)
	scroll.offset.Y = 1000
	at := driver.Point{X: 150, Y: 200}

	w.wheel(at, 0, 48, true)
	w.wheel(at, 0, 48, true)
	m := scroll.wheeling
	if m == nil || scroll.offset.Y != 1000 || m.From.Y != 1000 || m.To.Y != 1096 {
		t.Fatalf("two notches: offset %v, motion %+v; want 1000 easing to 1096", scroll.offset.Y, m)
	}
	w.step(scroll, m.Start.Add(100*time.Millisecond))
	if y := scroll.offset.Y; y <= 1000 || y >= 1096 {
		t.Fatalf("mid-ease offset = %v, want between 1000 and 1096", y)
	}
	scroll.size.Height += 960
	w.scrollBy(scroll, driver.Point{Y: 960})
	if !w.step(scroll, m.Start.Add(200*time.Millisecond)) {
		t.Fatal("the ease ended early")
	}
	w.step(scroll, m.Start.Add(scrollbar.Animation))
	if scroll.wheeling != nil || scroll.offset.Y != 2056 {
		t.Fatalf("after rows landed above, the ease ended at %v (motion %+v), want 2056", scroll.offset.Y, scroll.wheeling)
	}

	w.wheel(at, 0, 48, true)
	w.step(scroll, scroll.wheeling.Start.Add(50*time.Millisecond))
	shown := scroll.offset.Y
	w.wheel(at, 0, -48, true)
	if m := scroll.wheeling; m == nil || m.From.Y != shown || m.To.Y != shown-48 {
		t.Fatalf("reversed notch = %+v, want %v easing to %v", m, shown, shown-48)
	}

	w.wheel(at, 0, 10, false)
	if scroll.wheeling != nil || scroll.offset.Y != shown+10 {
		t.Fatalf("touchpad scroll: offset %v, motion %+v; want %v at once", scroll.offset.Y, scroll.wheeling, shown+10)
	}
}

// TestWheelNotchesPassOnAtThePendingEdge turns the wheel over an inner
// scroll view easing to its end: the next notch scrolls the outer view.
func TestWheelNotchesPassOnAtThePendingEdge(t *testing.T) {
	eng := engine.Start(noopPlatform{}, func(*core.Scope) core.Node { return core.View{} }, engine.Options{})
	t.Cleanup(eng.Close)
	w, outer := scrollByWindow(eng)
	visible := driver.ViewStyle{Opacity: 1}
	inner := &view{
		id: 3, kind: driver.KindScroll, style: visible, parent: outer,
		frame: driver.Bounds{Size: driver.Size{Width: 300, Height: 100}},
		size:  driver.Size{Width: 300, Height: 150},
	}
	outer.children = []*view{inner}
	w.views = append(w.views, inner)
	at := driver.Point{X: 150, Y: 50}

	w.wheel(at, 0, 48, true)
	w.wheel(at, 0, 48, true)
	if inner.wheeling == nil || inner.wheeling.To.Y != 50 || outer.wheeling != nil {
		t.Fatalf("inner motion %+v, outer motion %+v; want only the inner easing to its end at 50", inner.wheeling, outer.wheeling)
	}
	// A notch coming at once stays on the inner view at its edge: one
	// scroll moves one view.
	w.wheel(at, 0, 1, true)
	if outer.wheeling != nil || inner.wheeling == nil || inner.wheeling.To.Y != 50 {
		t.Fatalf("outer motion %+v, inner motion %+v; want the inner kept at 50 and the outer still", outer.wheeling, inner.wheeling)
	}
	// After a pause the next notch finds its view anew and passes on.
	w.wheelLast = time.Time{}
	w.wheel(at, 0, 48, true)
	if outer.wheeling == nil || outer.wheeling.To.Y != 48 || inner.wheeling == nil {
		t.Fatalf("outer motion %+v, inner motion %+v; want the outer easing to 48 while the inner goes on", outer.wheeling, inner.wheeling)
	}

	// Once inner has settled at its bottom edge while outer still eases down,
	// a reversed upward turn is taken by inner and must stop outer's downward ease
	// while leaving an orthogonal horizontal inner scroll untouched.
	horiz := &view{
		id: 4, kind: driver.KindScroll, style: visible, parent: inner,
		scroll: driver.ScrollConfig{Horizontal: true},
		frame:  driver.Bounds{Size: driver.Size{Width: 300, Height: 200}},
		size:   driver.Size{Width: 600, Height: 200},
	}
	inner.children = []*view{horiz}
	w.views = append(w.views, horiz)
	inner.wheeling = nil
	inner.offset.Y = 50
	w.wheelLast = time.Time{}
	w.wheel(at, 48, 0, true) // start horizontal ease
	if horiz.wheeling == nil {
		t.Fatal("horizontal view did not start easing")
	}
	w.wheelLast = time.Time{} // a new scroll, not the horizontal one
	w.wheel(at, 0, -48, true) // reverse vertically
	if outer.wheeling != nil {
		t.Fatalf("outer wheeling = %+v after vertical reversal, want stopped", outer.wheeling)
	}
	if inner.wheeling == nil || inner.wheeling.To.Y != 2 {
		t.Fatalf("inner wheeling = %+v, want easing up to 2", inner.wheeling)
	}
	if horiz.wheeling == nil {
		t.Fatal("vertical reversal stopped an unrelated horizontal ease")
	}
}

// TestWheelStaysOnItsViewAsAnotherComesUnder scrolls a page until a view
// that scrolls too comes under the pointer: the wheel's notches and the
// touchpad's scroll stay on the page, and only a new scroll moves the view.
func TestWheelStaysOnItsViewAsAnotherComesUnder(t *testing.T) {
	eng := engine.Start(noopPlatform{}, func(*core.Scope) core.Node { return core.View{} }, engine.Options{})
	t.Cleanup(eng.Close)
	w, page := scrollByWindow(eng)
	at := driver.Point{X: 150, Y: 50}
	block := &view{
		id: 3, kind: driver.KindScroll, style: driver.ViewStyle{Opacity: 1}, parent: page,
		frame: driver.Bounds{Size: driver.Size{Width: 300, Height: 100}},
		size:  driver.Size{Width: 300, Height: 400},
	}
	w.views = append(w.views, block)

	w.wheel(at, 0, 1, true)
	if page.wheeling == nil {
		t.Fatal("the page did not take the wheel")
	}
	to := page.wheeling.To.Y
	page.children = []*view{block} // the page brings the block under the pointer
	w.wheel(at, 0, 1, true)
	if block.wheeling != nil || page.wheeling == nil || page.wheeling.To.Y <= to {
		t.Fatalf("block motion %+v, page motion %+v; want the page going on past %v", block.wheeling, page.wheeling, to)
	}

	// A touchpad's scroll stays on the page however long it pauses.
	w.wheelBegin()
	page.wheeling, page.children = nil, nil
	w.wheel(at, 0, 10, false)
	page.children = []*view{block}
	w.wheelLast = time.Time{}
	from := page.offset.Y
	w.wheel(at, 0, 10, false)
	if block.offset.Y != 0 || page.offset.Y != from+10 {
		t.Fatalf("block at %v, page at %v; want the page moved 10 from %v", block.offset.Y, page.offset.Y, from)
	}

	// Fingers landing again begin a scroll the block takes.
	w.wheelBegin()
	w.wheel(at, 0, 10, false)
	if block.offset.Y != 10 {
		t.Fatalf("block at %v after a new scroll, want 10", block.offset.Y)
	}
}

// scrollByWindow is a window showing a 400-point scroll view of 6000
// points of content.
func scrollByWindow(eng *engine.Engine) (*window, *view) {
	visible := driver.ViewStyle{Opacity: 1}
	root := &view{id: 1, kind: driver.KindView, style: visible, frame: driver.Bounds{Size: driver.Size{Width: 300, Height: 400}}}
	scroll := &view{
		id: 2, kind: driver.KindScroll, style: visible, parent: root,
		frame: driver.Bounds{Size: driver.Size{Width: 300, Height: 400}},
		size:  driver.Size{Width: 300, Height: 6000},
	}
	root.children = []*view{scroll}
	w := &window{
		engine: eng, root: root.id, views: []*view{nil, root, scroll},
		animator: driver.NewAnimator(func(driver.Event) {}), ticking: true,
	}
	return w, scroll
}

func TestOverlayPopupBlocksClickThroughAndFindsPopupInput(t *testing.T) {
	visible := driver.ViewStyle{Opacity: 1}
	root := &view{id: 1, kind: driver.KindView, style: visible, frame: driver.Bounds{Size: driver.Size{Width: 400, Height: 400}}}
	behindBtn := &view{
		id: 2, kind: driver.KindView, parent: root, style: visible,
		events: 1 << driver.EventPress,
		frame:  driver.Bounds{Origin: driver.Point{X: 20, Y: 20}, Size: driver.Size{Width: 200, Height: 200}},
	}
	popup := &view{
		id: 3, kind: driver.KindView, parent: root, style: visible,
		props:  driver.ViewProps{BeyondWindow: true},
		events: 1 << driver.EventPressOutside,
		frame:  driver.Bounds{Origin: driver.Point{X: 50, Y: 50}, Size: driver.Size{Width: 160, Height: 160}},
	}
	input := &view{
		id: 4, kind: driver.KindInput, parent: popup, style: visible,
		frame: driver.Bounds{Origin: driver.Point{X: 10, Y: 10}, Size: driver.Size{Width: 120, Height: 30}},
	}
	clearBtn := &view{
		id: 5, kind: driver.KindView, parent: popup, style: visible,
		events: 1 << driver.EventPress,
		frame:  driver.Bounds{Origin: driver.Point{X: 110, Y: 15}, Size: driver.Size{Width: 20, Height: 20}},
	}
	popup.children = []*view{input, clearBtn}
	root.children = []*view{behindBtn, popup}

	// Unmatched click on padding inside the overlay popup must not click through to behindBtn.
	if got := viewAt(root, driver.Point{X: 100, Y: 150}, func(v *view) bool { return v.events.Has(driver.EventPress) }); got != nil {
		t.Fatalf("viewAt on overlay popup padding leaked through to %v, want nil", got.id)
	}

	// Click on the KindInput inside the popup identifies that field for focusing.
	if got := popupInputTarget(popup, driver.Point{X: 80, Y: 70}); got != input {
		t.Fatalf("popupInputTarget on input = %v, want input (%d)", got, input.id)
	}

	// Click on the pressable clear button above the input yields nil so the button press runs.
	if got := popupInputTarget(popup, driver.Point{X: 165, Y: 75}); got != nil {
		t.Fatalf("popupInputTarget on clearBtn = %v, want nil", got)
	}

	// Click outside the popup still reaches behindBtn.
	if got := viewAt(root, driver.Point{X: 30, Y: 30}, func(v *view) bool { return v.events.Has(driver.EventPress) }); got != behindBtn {
		t.Fatalf("viewAt outside popup = %v, want behindBtn (%d)", got, behindBtn.id)
	}
}

func TestImageWaitsForLayoutAcrossBatches(t *testing.T) {
	picturesBefore := pictures
	pictures = &pictureCache{entries: map[pictureKey]*pictureEntry{}}
	defer func() { pictures = picturesBefore }()
	v := &view{id: 1, kind: driver.KindImage}
	w := &window{views: []*view{nil, v}}
	w.animator = driver.NewAnimator(nil)
	w.EnableImages()
	src := driver.ImageSource{Data: []byte(t.Name())}
	cfg := &driver.ImageConfig{Source: src}
	w.apply(&driver.MountBatch{Items: []driver.MountItem{{Kind: driver.ItemImage, ID: 1, Payload: cfg}}})
	defer v.source.reset(driver.ImageSource{})
	if v.source.load != nil || v.source.pic != nil {
		t.Fatal("started a full-size decode before layout")
	}
	size := driver.Size{Width: 32, Height: 32}
	r := w.decodeRequest(v, &v.source)
	r.view = size
	key, ok := pictureCacheKey(src, r)
	if !ok {
		t.Fatal("uncacheable source")
	}
	pic := pictures.put(key, &picture{width: 32, height: 32})
	w.apply(&driver.MountBatch{Items: []driver.MountItem{{Kind: driver.ItemFrame, ID: 1, Frame: driver.Bounds{Size: size}}}})
	if v.source.pic == nil || v.source.pic.data != pic.data {
		t.Fatal("first layout did not load the view-sized picture")
	}
}

func TestImageLoadCanSupplyLayout(t *testing.T) {
	v := &view{events: 1 << driver.EventLoad}
	v.source.src = driver.ImageSource{URI: "asset:photo.png"}
	if v.waitForImageLayout() {
		t.Fatal("OnLoad cannot size the view if loading waits for layout")
	}
}

func TestImageStillOptionReloadsAndDecodesFirstFrame(t *testing.T) {
	pal := color.Palette{color.RGBA{R: 255, A: 255}, color.RGBA{G: 255, A: 255}}
	g := &gif.GIF{}
	for i := range 2 {
		m := image.NewPaletted(image.Rect(0, 0, 4, 4), pal)
		for j := range m.Pix {
			m.Pix[j] = byte(i)
		}
		g.Image = append(g.Image, m)
		g.Delay = append(g.Delay, 5)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}

	anim, err := decodeImage(context.Background(), buf.Bytes(), decodeRequest{})
	if err != nil {
		t.Fatalf("decodeImage(still=false): %v", err)
	}
	if len(anim.frames) != 2 {
		t.Fatalf("animated frames = %d, want 2", len(anim.frames))
	}

	still, err := decodeImage(context.Background(), buf.Bytes(), decodeRequest{still: true})
	if err != nil {
		t.Fatalf("decodeImage(still=true): %v", err)
	}
	if still.frames != nil || still.plays != 0 {
		t.Fatalf("still decode kept frames=%d plays=%d, want nil and 0", len(still.frames), still.plays)
	}
	if !bytes.Equal(still.pix, anim.frames[0].Pix) {
		t.Fatal("still decode pixels differ from animated frame 0")
	}

	w := &window{}
	v := &view{kind: driver.KindImage}
	src := driver.ImageSource{URI: "https://example.com/a.gif"}
	if !w.setImage(v, &driver.ImageConfig{Source: src, Still: false}) {
		t.Fatal("initial setImage did not report changed")
	}
	if w.setImage(v, &driver.ImageConfig{Source: src, Still: false}) {
		t.Fatal("identical setImage unexpectedly reported changed")
	}
	if !w.setImage(v, &driver.ImageConfig{Source: src, Still: true}) {
		t.Fatal("toggling Still on encoded source did not trigger reload")
	}

	px := image.NewRGBA(image.Rect(0, 0, 2, 2))
	pxSrc := driver.ImageSource{Pixels: px, Version: 1}
	w.setImage(v, &driver.ImageConfig{Source: pxSrc, Still: false})
	if w.setImage(v, &driver.ImageConfig{Source: pxSrc, Still: true}) {
		t.Fatal("toggling Still on pixel source unexpectedly triggered reload")
	}
}

func TestPressOutsideConsumesPrimaryClickDown(t *testing.T) {
	var events []driver.Event
	eng := engine.Start(noopPlatform{}, func(*core.Scope) core.Node { return core.View{} }, engine.Options{
		Event: func(_ uint32, ev driver.Event) { events = append(events, ev) },
	})
	t.Cleanup(eng.Close)

	visible := driver.ViewStyle{Opacity: 1}
	root := &view{
		id: 1, kind: driver.KindView, style: visible,
		frame: driver.Bounds{Size: driver.Size{Width: 400, Height: 400}},
	}
	target := &view{
		id: 2, kind: driver.KindView, parent: root, style: visible,
		events: 1<<driver.EventPress | 1<<driver.EventPressDown | 1<<driver.EventMouseDown | 1<<driver.EventContextMenu,
		frame:  driver.Bounds{Origin: driver.Point{X: 10, Y: 10}, Size: driver.Size{Width: 100, Height: 40}},
	}
	anchorBtn := &view{
		id: 3, kind: driver.KindView, parent: root, style: visible,
		events: 1<<driver.EventPress | 1<<driver.EventPressDown,
		frame:  driver.Bounds{Origin: driver.Point{X: 10, Y: 80}, Size: driver.Size{Width: 80, Height: 30}},
	}
	popup := &view{
		id: 4, kind: driver.KindView, parent: root, style: visible,
		events: 1 << driver.EventPressOutside,
		frame:  driver.Bounds{Origin: driver.Point{X: 200, Y: 200}, Size: driver.Size{Width: 120, Height: 120}},
	}
	root.children = []*view{target, anchorBtn, popup}

	w := &window{
		engine:   eng,
		root:     root.id,
		views:    []*view{nil, root, target, anchorBtn, popup},
		animator: driver.NewAnimator(func(driver.Event) {}),
		ticking:  true,
	}

	// 1. Primary click outside an unanchored popup (e.g. context menu) is absorbed by pressOutside.
	outsidePt := driver.Point{X: 50, Y: 25}
	if !w.pressOutsideConsumes(outsidePt) {
		t.Fatal("pressOutsideConsumes(outsidePt) = false, want true")
	}
	w.pointerDown(outsidePt, 1, 0, 0, 1)
	w.pointerUp(outsidePt)
	var sawOutsideOnly bool
	for _, ev := range events {
		if ev.Kind == driver.EventInputModality {
			continue
		}
		if ev.Kind == driver.EventPressOutside && ev.ID == popup.id {
			sawOutsideOnly = true
			continue
		}
		t.Fatalf("unexpected event %+v leaked past pressOutside", ev)
	}
	if !sawOutsideOnly {
		t.Fatalf("events = %+v, want EventPressOutside on popup", events)
	}

	// 2. Right click outside dismisses the popup and still opens the new context menu.
	events = nil
	w.pointerDown(outsidePt, 3, 0, 0, 1)
	var sawOutside, sawContext bool
	for _, ev := range events {
		if ev.Kind == driver.EventPressOutside && ev.ID == popup.id {
			sawOutside = true
		}
		if ev.Kind == driver.EventContextMenu && ev.ID == target.id {
			sawContext = true
		}
	}
	if !sawOutside || !sawContext {
		t.Fatalf("right click outside events = %+v, want both EventPressOutside and EventContextMenu", events)
	}

	// 3. Clicking the popup's own anchor button is not absorbed, so the button can toggle it closed.
	events = nil
	popup.props.OverlayAnchor = anchorBtn.frame
	anchorPt := driver.Point{X: 30, Y: 95}
	if w.pressOutsideConsumes(anchorPt) {
		t.Fatal("pressOutsideConsumes(anchorPt) = true, want false on OverlayAnchor")
	}
	w.pointerDown(anchorPt, 1, 0, 0, 1)
	w.pointerUp(anchorPt)
	var sawAnchorPress bool
	for _, ev := range events {
		if ev.Kind == driver.EventPress && ev.ID == anchorBtn.id {
			sawAnchorPress = true
		}
	}
	if !sawAnchorPress {
		t.Fatalf("anchor click events = %+v, want EventPress on anchorBtn", events)
	}

	// 4. A press inside a submenu above an open menu is not absorbed by the menu.
	events = nil
	popup.props.OverlayAnchor = driver.Bounds{}
	submenu := &view{
		id: 5, kind: driver.KindView, parent: root, style: visible,
		frame: driver.Bounds{Origin: driver.Point{X: 320, Y: 200}, Size: driver.Size{Width: 120, Height: 120}},
	}
	item := &view{
		id: 6, kind: driver.KindView, parent: submenu, style: visible,
		events: 1<<driver.EventPress | 1<<driver.EventPressDown,
		frame:  driver.Bounds{Origin: driver.Point{X: 10, Y: 10}, Size: driver.Size{Width: 80, Height: 30}},
	}
	submenu.children = []*view{item}
	root.children = append(root.children, submenu)
	w.views = append(w.views, submenu, item)
	submenuPt := driver.Point{X: 340, Y: 220}
	if w.pressOutsideConsumes(submenuPt) {
		t.Fatal("pressOutsideConsumes(submenuPt) = true, want false inside submenu")
	}
	w.pointerDown(submenuPt, 1, 0, 0, 1)
	w.pointerUp(submenuPt)
	var sawItemPress bool
	for _, ev := range events {
		if ev.Kind == driver.EventPress && ev.ID == item.id {
			sawItemPress = true
		}
	}
	if !sawItemPress {
		t.Fatalf("submenu click events = %+v, want EventPress on submenu item", events)
	}
}

func TestScrollbarDragSuppressesHoverAndMouseMove(t *testing.T) {
	prevDraw := gtkWidgetQueueDraw
	gtkWidgetQueueDraw = func(uintptr) {}
	t.Cleanup(func() { gtkWidgetQueueDraw = prevDraw })

	var events []driver.Event
	eng := engine.Start(noopPlatform{}, func(*core.Scope) core.Node { return core.View{} }, engine.Options{
		Event: func(_ uint32, ev driver.Event) { events = append(events, ev) },
	})
	t.Cleanup(eng.Close)

	visible := driver.ViewStyle{Opacity: 1}
	scroll := &view{
		id: 1, kind: driver.KindScroll, style: visible,
		frame: driver.Bounds{Size: driver.Size{Width: 300, Height: 200}},
		size:  driver.Size{Width: 300, Height: 1000},
	}
	row1 := &view{
		id: 2, kind: driver.KindView, parent: scroll, style: visible,
		events: 1<<driver.EventMouseEnter | 1<<driver.EventMouseLeave | 1<<driver.EventMouseMove,
		frame:  driver.Bounds{Origin: driver.Point{X: 0, Y: 0}, Size: driver.Size{Width: 300, Height: 80}},
	}
	row2 := &view{
		id: 3, kind: driver.KindView, parent: scroll, style: visible,
		events: 1<<driver.EventMouseEnter | 1<<driver.EventMouseLeave | 1<<driver.EventMouseMove,
		frame:  driver.Bounds{Origin: driver.Point{X: 0, Y: 80}, Size: driver.Size{Width: 300, Height: 80}},
	}
	scroll.children = []*view{row1, row2}

	w := &window{
		engine:   eng,
		root:     scroll.id,
		views:    []*view{nil, scroll, row1, row2},
		animator: driver.NewAnimator(func(driver.Event) {}),
		ticking:  true,
	}

	// Hover row1 first.
	w.movePointer(driver.Point{X: 100, Y: 40}, 0)
	events = nil

	// Press the scrollbar on the right edge and drag across row2.
	barPt := driver.Point{X: 295, Y: 20}
	if bar, _ := barAt(scroll, barPt); bar != scroll {
		t.Fatalf("barAt(%+v) = %v, want scroll", barPt, bar)
	}
	if !w.pressBar(barPt) {
		t.Fatal("pressBar(barPt) = false, want true")
	}
	events = nil

	w.movePointer(driver.Point{X: 100, Y: 120}, gdkButton1)
	for _, ev := range events {
		if ev.Kind == driver.EventMouseEnter || ev.Kind == driver.EventMouseLeave || ev.Kind == driver.EventMouseMove {
			t.Fatalf("unexpected pointer event %+v during scrollbar drag", ev)
		}
	}
}

func TestFrontmostSiblingAbsorbsMouseDownAndPress(t *testing.T) {
	prevSettings, prevDraw := gtkSettingsGetDefault, gtkWidgetQueueDraw
	gtkSettingsGetDefault = func() uintptr { return 0 }
	gtkWidgetQueueDraw = func(uintptr) {}
	t.Cleanup(func() {
		gtkSettingsGetDefault = prevSettings
		gtkWidgetQueueDraw = prevDraw
	})

	var events []driver.Event
	eng := engine.Start(noopPlatform{}, func(*core.Scope) core.Node { return core.View{} }, engine.Options{
		Event: func(_ uint32, ev driver.Event) { events = append(events, ev) },
	})
	t.Cleanup(eng.Close)

	visible := driver.ViewStyle{Opacity: 1}
	root := &view{
		id: 1, kind: driver.KindView, style: visible,
		frame: driver.Bounds{Size: driver.Size{Width: 400, Height: 400}},
	}
	behindRow := &view{
		id: 2, kind: driver.KindView, parent: root, style: visible,
		events: 1<<driver.EventMouseDown | 1<<driver.EventPressDown | 1<<driver.EventPress | 1<<driver.EventContextMenu,
		frame:  driver.Bounds{Origin: driver.Point{X: 0, Y: 0}, Size: driver.Size{Width: 400, Height: 100}},
	}
	// Custom scrollbar sibling (like base.Scrollbar) sits above the scroll content
	// with EventTouch (Responder) and no EventMouseDown or EventPress.
	customScrollbar := &view{
		id: 3, kind: driver.KindView, parent: root, style: visible,
		events: 1 << driver.EventTouch,
		frame:  driver.Bounds{Origin: driver.Point{X: 384, Y: 0}, Size: driver.Size{Width: 16, Height: 400}},
	}
	root.children = []*view{behindRow, customScrollbar}

	w := &window{
		engine:   eng,
		root:     root.id,
		views:    []*view{nil, root, behindRow, customScrollbar},
		animator: driver.NewAnimator(func(driver.Event) {}),
		ticking:  true,
	}

	barPt := driver.Point{X: 392, Y: 40}
	if w.mouseButtonDown(driver.MouseButtonLeft, barPt, driver.Modifiers{}) {
		t.Fatal("mouseButtonDown on custom scrollbar leaked to behindRow")
	}
	w.pointerDown(barPt, 1, 0, 0, 1)
	w.pointerUp(barPt)
	for _, ev := range events {
		if ev.ID == behindRow.id {
			t.Fatalf("unexpected event %+v leaked through customScrollbar to behindRow", ev)
		}
	}

	// Clicking directly on behindRow (away from customScrollbar) still reaches behindRow.
	events = nil
	rowPt := driver.Point{X: 100, Y: 40}
	if !w.mouseButtonDown(driver.MouseButtonLeft, rowPt, driver.Modifiers{}) {
		t.Fatal("mouseButtonDown directly on behindRow returned false, want true")
	}
}

func TestCaptureOverlaySkipsMutationsDuringBackdropAndTrayWalk(t *testing.T) {
	root := &view{id: 1, kind: driver.KindView}
	popupView := &view{id: 2, kind: driver.KindView, parent: root, widget: 0x100, props: driver.ViewProps{BeyondWindow: true}}
	topmostView := &view{id: 3, kind: driver.KindView, parent: root, widget: 0x200, props: driver.ViewProps{Topmost: true}}
	root.children = []*view{popupView, topmostView}

	const sentinelNode = uintptr(0xdead)
	p := &overlayPopup{v: popupView, node: sentinelNode, above: []uintptr{0xbeef}}
	w := &window{
		root:          root.id,
		overlayPopups: []*overlayPopup{p},
		backdropStop:  topmostView,
		backdropPath:  map[*view]*view{root: topmostView},
	}

	// Popup not on backdropPath is skipped from the window's backdrop without
	// mutating its cached render node or shared Topmost nodes.
	if !w.captureOverlay(root, popupView.widget, 0) {
		t.Fatal("captureOverlay did not skip off-path popup during backdrop pass")
	}
	if p.node != sentinelNode || len(p.above) != 1 {
		t.Fatalf("backdrop pass mutated popup state: node=%#x above=%v", p.node, p.above)
	}

	// Topmost overlay on backdropPath must fall through to backdropPath walking
	// instead of entering shareTopmost.
	if w.captureOverlay(root, topmostView.widget, 0) {
		t.Fatal("captureOverlay intercepted Topmost overlay during backdrop pass")
	}
	if len(p.above) != 1 {
		t.Fatalf("backdrop pass mutated popup above list: %v", p.above)
	}

	// Popup on backdropPath (e.g. a frosted child inside the popup) must fall
	// through so snapshotChildWidget descends along backdropPath.
	w.backdropPath = map[*view]*view{root: popupView}
	if w.captureOverlay(root, popupView.widget, 0) {
		t.Fatal("captureOverlay blocked backdropPath descent into popup")
	}

	// Tray walks never capture or share overlays.
	w.backdropStop = nil
	w.backdropPath = nil
	w.trayWalk = true
	if w.captureOverlay(root, popupView.widget, 0) || w.captureOverlay(root, topmostView.widget, 0) {
		t.Fatal("captureOverlay ran during trayWalk")
	}
}

// TestWheelTurnsSidewaysRow turns a mouse wheel over a row that only
// scrolls sideways: with no vertical view able to move, the turn scrolls
// the row; inside a list that can move, the list takes it; a touchpad's
// vertical swipe never turns sideways.
func TestWheelTurnsSidewaysRow(t *testing.T) {
	eng := engine.Start(noopPlatform{}, func(*core.Scope) core.Node { return core.View{} }, engine.Options{})
	t.Cleanup(eng.Close)
	w, list := scrollByWindow(eng)
	visible := driver.ViewStyle{Opacity: 1}
	row := &view{
		id: 3, kind: driver.KindScroll, style: visible, parent: list,
		scroll: driver.ScrollConfig{Horizontal: true},
		frame:  driver.Bounds{Size: driver.Size{Width: 300, Height: 100}},
		size:   driver.Size{Width: 900, Height: 100},
	}
	list.children = []*view{row}
	w.views = append(w.views, row)
	at := driver.Point{X: 150, Y: 50}

	w.wheel(at, 0, 1, true)
	if list.wheeling == nil || row.wheeling != nil {
		t.Fatalf("list motion %+v, row motion %+v; want the list to take the wheel", list.wheeling, row.wheeling)
	}

	list.wheeling = nil
	list.size.Height = 400    // nothing to scroll vertically
	w.wheelLast = time.Time{} // a new scroll
	w.wheel(at, 0, 1, true)
	if row.wheeling == nil || row.wheeling.To.X != 45 || list.wheeling != nil {
		t.Fatalf("row motion %+v, list motion %+v; want the row easing to 45", row.wheeling, list.wheeling)
	}

}
