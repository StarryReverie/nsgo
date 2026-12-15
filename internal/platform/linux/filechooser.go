//go:build linux && !android

package linux

import (
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"

	"github.com/ebitengine/purego"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// GTK's own file chooser aborts without this schema.
const gtkFileChooserSchema = "org.gtk.gtk4.Settings.FileChooser"

// The oldest FileChooser portal GtkFileDialog uses.
const fileChooserPortalVersion = 3

const fileChooserPortalIface = "org.freedesktop.portal.FileChooser"

var (
	portalVariantGetUint32 func(v uintptr) uint32
	bindPortalProbe        = sync.OnceFunc(func() {
		bindInputSources()
		purego.RegisterLibFunc(&portalVariantGetUint32, glibLib, "g_variant_get_uint32")
	})
)

// withFileChooser calls show where GtkFileDialog can show its chooser and
// refuse with driver.NoFileChooser where it cannot. Without the schema,
// GtkFileDialog goes through the portal only to open files: its native
// chooser always builds a hidden GTK chooser as well, which aborts on the
// missing schema as soon as it switches to saving or to folders, before
// the portal is asked. So without the schema, portal, when given, asks
// the FileChooser portal itself in place of show, unless GDK_DEBUG turns
// portals off.
func (w *window) withFileChooser(refuse func(why string), show, portal func()) {
	if hasGSettingsSchema(gtkFileChooserSchema) {
		show()
		return
	}
	if portal != nil && !gdkDebugFlag(os.Getenv("GDK_DEBUG"), "no-portals") {
		portal()
		return
	}
	go func() {
		usesPortal := fileChooserUsesPortal()
		w.post(func() {
			if w.closing.Load() {
				return
			}
			if usesPortal {
				show()
			} else {
				refuse(driver.NoFileChooser)
			}
		})
	}()
}

// portalFileChoice is a FileChooser portal request a window waits on.
type portalFileChoice struct {
	bus     uintptr
	request string
	sub     uint32
	done    func(paths []string, why string)
	ended   bool
}

var bindFileChoicePortal = sync.OnceFunc(func() {
	bindGlobalHotKeys()
	cbFileChoiceResponse = newCallback(fileChoiceResponse)
})

// choosePortalFiles calls method of the FileChooser portal with options,
// the a{sv} text options builds from the request's handle token, and
// answers done on the GTK thread with the paths chosen: none when the
// user cancelled, and driver.NoFileChooser as why when the portal is
// missing or failed.
func (w *window) choosePortalFiles(method, title string, options func(token string) string, done func(paths []string, why string)) {
	bindFileChoicePortal()
	c := &portalFileChoice{done: done}
	w.fileChoices = append(w.fileChoices, c)
	appID := w.appID
	w.withPortalParent(func(parent string) {
		if c.ended {
			return
		}
		if !portalQueue().enqueue(func() {
			bus := portalBus(appID)
			w.post(func() {
				if c.ended {
					return
				}
				if bus == 0 {
					w.endFileChoice(c, nil, driver.NoFileChooser)
					return
				}
				c.bus = bus
				token := portalToken("nsgo_file")
				c.request = portalRequestPathForSender(goString(gDBusConnectionGetUniqueName(bus)), token)
				if c.request == "" {
					w.endFileChoice(c, nil, driver.NoFileChooser)
					return
				}
				// Subscribe before the call so the subscription wins a fast reply.
				if c.sub = subscribeFileChoiceResponse(bus, c.request, w.handle); c.sub == 0 {
					w.endFileChoice(c, nil, driver.NoFileChooser)
					return
				}
				awaited, opts := c.request, options(token)
				if !portalQueue().enqueue(func() {
					reply := portalCall(bus, globalShortcutPath, fileChooserPortalIface, method,
						gVariantNewString(cstr(parent)), gVariantNewString(cstr(title)), portalVariant("a{sv}", opts))
					request := ""
					if reply != 0 {
						request = portalTupleText(reply, 0)
						gVariantUnref(reply)
					}
					if request == awaited {
						return
					}
					// The call failed, or an older portal answers on a path of its own.
					w.post(func() {
						if c.ended || c.request != awaited {
							return
						}
						gDBusConnectionSignalUnsubscribe(c.bus, c.sub)
						c.sub = 0
						if request == "" {
							w.endFileChoice(c, nil, driver.NoFileChooser)
							return
						}
						c.request = request
						if c.sub = subscribeFileChoiceResponse(bus, request, w.handle); c.sub == 0 {
							w.endFileChoice(c, nil, driver.NoFileChooser)
						}
					})
				}) {
					w.endFileChoice(c, nil, driver.NoFileChooser)
				}
			})
		}) {
			w.endFileChoice(c, nil, driver.NoFileChooser)
		}
	})
}

func subscribeFileChoiceResponse(bus uintptr, request string, handle uintptr) uint32 {
	return gDBusConnectionSignalSubscribe(bus, cstr(globalShortcutName), cstr(globalRequestIface), cstr("Response"),
		cstr(request), nil, 0, cbFileChoiceResponse, handle, 0)
}

func fileChoiceResponse(conn, sender, path, iface, signal, params, data uintptr) {
	w := windowOf(data)
	if w == nil || params == 0 || gVariantNChildren(params) < 2 {
		return
	}
	request := goString(path)
	for _, c := range w.fileChoices {
		if c.ended || c.request != request {
			continue
		}
		results := gVariantGetChildValue(params, 1)
		var uris []string
		if list := gVariantLookupValue(results, cstr("uris"), 0); list != 0 {
			for i := range gVariantNChildren(list) {
				item := gVariantGetChildValue(list, i)
				uris = append(uris, portalValueText(item))
				gVariantUnref(item)
			}
			gVariantUnref(list)
		}
		gVariantUnref(results)
		paths, why := portalFileResult(portalTupleUint32(params, 0), uris)
		w.endFileChoice(c, paths, why)
		return
	}
}

// portalFileResult reads a FileChooser Response: code 0 chose uris, 1 is
// the user cancelling and anything else the portal failing.
func portalFileResult(code uint32, uris []string) (paths []string, why string) {
	switch code {
	case 0:
	case 1:
		return nil, ""
	default:
		return nil, driver.NoFileChooser
	}
	for _, uri := range uris {
		if u, err := url.Parse(uri); err == nil && u.Scheme == "file" && u.Path != "" {
			paths = append(paths, u.Path)
		}
	}
	if len(paths) == 0 {
		return nil, "the chosen file has no path"
	}
	return paths, ""
}

// endFileChoice answers c once, unless the window is closing.
func (w *window) endFileChoice(c *portalFileChoice, paths []string, why string) {
	if c.ended {
		return
	}
	c.ended = true
	if c.sub != 0 {
		gDBusConnectionSignalUnsubscribe(c.bus, c.sub)
		c.sub = 0
	}
	for i, other := range w.fileChoices {
		if other == c {
			w.fileChoices = append(w.fileChoices[:i], w.fileChoices[i+1:]...)
			break
		}
	}
	if !w.closing.Load() && w.engine != nil {
		c.done(paths, why)
	}
}

// closeFileChoices drops the window's portal requests, closing their
// dialogs, without answering them.
func (w *window) closeFileChoices() {
	for _, c := range w.fileChoices {
		c.ended = true
		if c.sub != 0 {
			gDBusConnectionSignalUnsubscribe(c.bus, c.sub)
			c.sub = 0
		}
		if bus, path := c.bus, c.request; bus != 0 && path != "" {
			portalQueue().enqueue(func() { gVariantUnrefNonZero(portalCall(bus, path, globalRequestIface, "Close")) })
		}
	}
	w.fileChoices = nil
}

// portalChooserOptions is the a{sv} text of a FileChooser call's options,
// with folder only when it is an existing folder.
func portalChooserOptions(token, accept, folder string, extra ...string) string {
	parts := []string{"'handle_token': <" + portalQuote(token) + ">", "'modal': <true>"}
	if accept != "" {
		parts = append(parts, "'accept_label': <"+portalQuote(accept)+">")
	}
	if folder != "" {
		if info, err := os.Stat(folder); err == nil && info.IsDir() {
			parts = append(parts, "'current_folder': <b"+portalQuote(folder)+">")
		}
	}
	parts = append(parts, extra...)
	return "{" + strings.Join(parts, ", ") + "}"
}

// fileChooserUsesPortal blocks on D-Bus; call it off the GTK thread.
var fileChooserUsesPortal = sync.OnceValue(func() bool {
	_, err := os.Stat("/.flatpak-info")
	return gtkUsesPortal(os.Getenv("GDK_DEBUG"), err == nil, portalActivatable, func() uint32 {
		return portalVersion("org.freedesktop.portal.FileChooser")
	}, fileChooserPortalVersion)
})

// gtkUsesPortal is gdk_display_should_use_portal from GTK 4.24.
func gtkUsesPortal(gdkDebug string, sandboxed bool, activatable func() bool, version func() uint32, minVersion uint32) bool {
	switch {
	case gdkDebugFlag(gdkDebug, "no-portals"):
		return false
	case gdkDebugFlag(gdkDebug, "portals"), sandboxed:
		return true
	case !activatable():
		return false
	}
	return version() >= max(minVersion, 1)
}

// gdkDebugFlag parses GDK_DEBUG like GTK: "all" inverts listed flags.
func gdkDebugFlag(value, flag string) bool {
	all, listed := false, false
	for _, f := range strings.FieldsFunc(value, func(ch rune) bool { return strings.ContainsRune(":;, \t", ch) }) {
		switch {
		case strings.EqualFold(f, "all"):
			all = true
		case strings.EqualFold(f, flag):
			listed = true
		}
	}
	return all != listed
}

func portalActivatable() bool {
	bindPortalProbe()
	bus := sessionBus()
	if bus == 0 {
		return false
	}
	var err uintptr
	reply := gDBusConnectionCallSync(bus, cstr("org.freedesktop.DBus"), cstr("/org/freedesktop/DBus"),
		cstr("org.freedesktop.DBus"), cstr("ListActivatableNames"), 0, 0, 0, -1, 0, &err)
	if reply == 0 {
		if err != 0 {
			gErrorFree(err)
		}
		return false
	}
	defer gVariantUnref(reply)
	names := gVariantGetChildValue(reply, 0)
	defer gVariantUnref(names)
	for i := range gVariantNChildren(names) {
		name := gVariantGetChildValue(names, i)
		found := goString(gVariantGetString(name, 0)) == globalShortcutName
		gVariantUnref(name)
		if found {
			return true
		}
	}
	return false
}

// portalVersion is 0 when the portal reports none.
func portalVersion(iface string) uint32 {
	bindPortalProbe()
	bus := sessionBus()
	if bus == 0 {
		return 0
	}
	args := [2]uintptr{gVariantNewString(cstr(iface)), gVariantNewString(cstr("version"))}
	var err uintptr
	reply := gDBusConnectionCallSync(bus, cstr(globalShortcutName), cstr(globalShortcutPath),
		cstr(dbusPropertiesIface), cstr("Get"), gVariantNewTuple(&args[0], 2), 0, 0, -1, 0, &err)
	if reply == 0 {
		if err != 0 {
			gErrorFree(err)
		}
		return 0
	}
	defer gVariantUnref(reply)
	boxed := gVariantGetChildValue(reply, 0)
	defer gVariantUnref(boxed)
	v := gVariantGetVariant(boxed)
	defer gVariantUnref(v)
	if goString(gVariantGetTypeString(v)) != "u" {
		return 0
	}
	return portalVariantGetUint32(v)
}

// portalPickDirectories asks the FileChooser portal for folders.
func (w *window) portalPickDirectories(r driver.DirectoriesRequest, id uint32) {
	extra := []string{"'directory': <true>"}
	if r.Limit > 1 {
		extra = append(extra, "'multiple': <true>")
	}
	w.choosePortalFiles("OpenFile", r.Title, func(token string) string {
		return portalChooserOptions(token, r.Button, r.Start, extra...)
	}, func(paths []string, why string) {
		ev := driver.Event{Kind: driver.EventFiles, Count: id, Text: why}
		var dirs []driver.Directory
		for _, p := range paths {
			d := driver.Directory{Path: p}
			if r.Persist {
				d.Token = p
			}
			dirs = append(dirs, d)
		}
		ev.Data = dirs
		w.engine.Dispatch(ev)
	})
}

// portalSaveFile asks the FileChooser portal where to save r, then writes
// it there off the main thread, checking a preflight once as a one-shot
// chooser does.
func portalSaveOptions(r driver.SaveRequest) []string {
	var extra []string
	if r.Name != "" {
		extra = append(extra, "'current_name': <"+portalQuote(r.Name)+">")
	}
	var rules []string
	for _, t := range r.SaveFilterTypes() {
		if ext, ok := strings.CutPrefix(t, "."); ok && ext != "" {
			rules = append(rules, "(uint32 0, "+portalQuote("*."+ext)+")")
		} else if t != "" {
			rules = append(rules, "(uint32 1, "+portalQuote(t)+")")
		}
	}
	if len(rules) > 0 {
		name := r.TypesName
		if name == "" {
			name = "Files"
		}
		cur := fmt.Sprintf("(%s, [%s])", portalQuote(name), strings.Join(rules, ", "))
		filters := fmt.Sprintf("[%s, ('All files', [(uint32 0, '*')])]", cur)
		extra = append(extra, "'filters': <"+filters+">", "'current_filter': <"+cur+">")
	}
	return extra
}

func (w *window) portalSaveFile(r driver.SaveRequest, id uint32) {
	extra := portalSaveOptions(r)
	w.choosePortalFiles("SaveFile", "", func(token string) string {
		return portalChooserOptions(token, "", r.Start, extra...)
	}, func(paths []string, why string) {
		if len(paths) == 0 {
			w.engine.Dispatch(driver.Event{Kind: driver.EventFiles, Count: id, Text: why})
			return
		}
		go w.saves.Save(r, id, paths[0], w.engine.Dispatch)
	})
}
