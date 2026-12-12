package desktop

import "github.com/nsgo-dev/nsgo/core"

// An app run with nsgo.Run's app function opens what it shows itself, as
// an Avalonia application does: windows, panels, tray icons and global
// shortcuts, on macOS. Each belongs to the owner that opened it and goes
// with it; the windows share the app's signals. Where the platform opens
// no windows of the app's, the functions that open one return nil, whose
// methods do nothing, and the app shows its main view
// (nsgo.SetMainView).

type (
	// Window is a desktop window or panel, including a root view's main window.
	Window = core.Window
	// WindowOptions are a window's title, size, constraints, key and where it takes the pointer.
	WindowOptions = core.WindowOptions
	// PanelOptions are a panel's size, exact frame, whether it takes its content's, whether it hides as it loses the focus, whether it never takes it, whether it skips show/hide transitions, whether it draws anything of its own, and where it takes the pointer.
	PanelOptions = core.PanelOptions
	// PanelDock keeps a panel centered along a display's usable edge.
	PanelDock = core.PanelDock
	// WindowClosing is a close the user asked for, which
	// Window.OnClosing may cancel.
	WindowClosing = core.WindowClosing
	// ShutdownMode says when the app ends by itself.
	ShutdownMode = core.ShutdownMode
	// QuitRequest is a user or system request to quit. Forced reports a system session ending.
	QuitRequest = core.QuitRequest
	// Tray is a tray icon: in the macOS menu bar, or a Linux StatusNotifierItem.
	Tray = core.Tray
	// TrayOptions are a tray icon's image or view, and what its clicks
	// show.
	TrayOptions = core.TrayOptions
	// NativeHandle is a window's identity on its platform, which Window.NativeHandle returns for system APIs NSGo does not wrap.
	NativeHandle = core.NativeHandle
	// NativeHandleKind names the platform handle a NativeHandle holds.
	NativeHandleKind = core.NativeHandleKind
	// WindowCapabilities describes what desktop windows and panels the app opens can do on the current platform and session.
	WindowCapabilities = core.WindowCapabilities
)

// HotKeyState is what the platform answered a global shortcut's registration.
type HotKeyState = core.HotKeyState

// HotKey is a global shortcut's registration, whose State follows the platform's answers.
type HotKey = core.HotKey

// StandardDir names one of the user's standard folders.
type StandardDir = core.StandardDir

// FrontmostAppInfo is the application in front on the desktop: its ID, its name, its process ID and whether its frontmost window is in full screen.
type FrontmostAppInfo = core.FrontmostAppInfo

// The kinds of NativeHandle.
const (
	// NativeHandleNone is no handle, as Window.NativeHandle reports false.
	NativeHandleNone = core.NativeHandleNone
	// NativeHandleAppKit is a macOS window: Handle is its windowNumber, a CGWindowID, and Object its NSWindow.
	NativeHandleAppKit = core.NativeHandleAppKit
	// NativeHandleWin32 is a Windows top-level window: Handle is its HWND.
	NativeHandleWin32 = core.NativeHandleWin32
	// NativeHandleX11 is an X11 window: Handle is its XID.
	NativeHandleX11 = core.NativeHandleX11
)

const (
	ShutdownOnLastWindowClose = core.ShutdownOnLastWindowClose
	ShutdownOnMainWindowClose = core.ShutdownOnMainWindowClose
	ShutdownOnExplicit        = core.ShutdownOnExplicit
)

// OpenWindow opens a window showing content, which belongs to cx and closes
// when cx goes — not the batch a build owns while it runs this code, so a
// window opened from a click outlives the rebuild that click causes. A window with
// opts.Key already open shows and takes the focus instead:
//
//	settings := desktop.OpenWindow(cx, desktop.WindowOptions{Title: "Settings", Key: "settings"}, Settings)
func OpenWindow(cx *core.Scope, opts WindowOptions, content func(cx *core.Scope) core.Node) *Window {
	return cx.OpenWindow(opts, content)
}

// OpenPanel opens a hidden panel showing content: a borderless window above the others, which takes the keyboard without activating the app, for Window.Toggle, a global shortcut or a tray icon to show, as a launcher or a tray icon's panel does. Like OpenWindow, the panel belongs to cx itself rather than the running owner. With PanelOptions.NoActivate it never takes the keyboard, for Window.ShowAt to place beside another app's text caret, as an input method's candidate window does:
//
//	candidates := desktop.OpenPanel(cx, desktop.PanelOptions{Width: 320, Height: 40, NoActivate: true}, Candidates)
//	candidates.ShowAt(caret, core.PlaceBottom)
//
// A popup card draws itself on a Transparent panel, which shows nothing around it, sized to it with FitContent, up to Width and Height:
//
//	lookup := desktop.OpenPanel(cx, desktop.PanelOptions{Width: 380, Height: 520, FitContent: true, Transparent: true, HideOnBlur: true}, Card)
//
// An overlay that must cover a display or sit at exact screen coordinates sets PanelOptions.Frame (with Move: true), and NoAnimation to appear without a show/hide fade:
//
//	overlay := desktop.OpenPanel(cx, desktop.PanelOptions{Frame: desktop.WindowFrame{X: b.Origin.X, Y: b.Origin.Y, Move: true, Width: b.Size.Width, Height: b.Size.Height}, Transparent: true, NoAnimation: true}, Picker)
func OpenPanel(cx *core.Scope, opts PanelOptions, content func(cx *core.Scope) core.Node) *Window {
	return cx.OpenPanel(opts, content)
}

// CanDockPanels reports whether PanelOptions.Dock can attach a panel to a display's usable edge; a missing library or protocol on Wayland returns false.
func CanDockPanels(cx *core.Scope) bool { return cx.Env().CanDockPanels() }

// Capabilities reports what windows and panels this app opens can do on the current platform and session, tracked: whether they can be placed at screen coordinates, change stacking level, open transparent, be excluded from screen captures, skip the taskbar, show on every workspace or dock to a display edge. Unlike CanPlaceWindows, CanSetWindowLevel, CanMakeWindowsTransparent, CanSkipTaskbar, CanExcludeWindowsFromCapture and CanSetWindowWorkspaces, which answer for the scope's own window, Capabilities answers from startup in the app's own scope and in a tray icon's scope before any window opens, and follows session changes such as an X11 compositing manager starting or stopping. It is zero in an embedded view, a simulated web build and on targets without desktop windows. Tests set it with nsgotest.Environment(core.Environment{WindowCapabilities: ...}).
func Capabilities(cx *core.Scope) WindowCapabilities { return cx.Env().WindowCapabilities() }

// CurrentWindow returns the window cx is in, including a root view's main window. It is nil in a windowless app scope.
func CurrentWindow(cx *core.Scope) *Window { return cx.CurrentWindow() }

// SetShutdownMode says when the app ends by itself: as its last window
// closes (the default), as its main window closes, or only by
// core.Scope.Quit, as a tray app does.
func SetShutdownMode(cx *core.Scope, mode ShutdownMode) { cx.SetShutdownMode(mode) }

// SetMainWindow makes w the main window: the one
// ShutdownOnMainWindowClose follows and reopening the app shows. The
// window nsgo.SetMainView opens is main.
func SetMainWindow(cx *core.Scope, w *Window) { cx.SetMainWindow(w) }

// SetMainWindowFrame opens the main window nsgo.SetMainView opens at f, as nsgo.WindowFrame does, so an app restores the frame it keeps in its storage, which Run's options cannot read, without the window showing at WindowSize and then moving. Call it in the app's function before SetMainView:
//
//	frame := core.NewPersisted(app, "window.frame", core.WindowFrame{}, core.PersistOptions{})
//	desktop.SetMainWindowFrame(app, core.Untracked(app, frame.Get))
//	nsgo.SetMainView(app, func(cx *core.Scope) core.Node {
//		cx.Effect(func() {
//			if f := desktop.Frame(cx); f.Width > 0 {
//				_ = frame.Set(f)
//			}
//		})
//		return view(cx)
//	})
//
// It takes the frame desktop.Frame reports and opens the window there as desktop.WindowOptions.Frame does: macOS and Windows at its position and size, keeping one whose top edge no screen shows in reach, and Linux at its size, placed as it maps under X11, where Frame reports a position, and where the compositor puts it under Wayland. A frame without a size leaves the window at Run's. It also applies when SetMainView opens the main window again after it closed; a window already open moves with SetWindowFrame. On macOS, while nsgo dev runs, the frame the dev tool keeps for the main window wins. Root views, phones and the web ignore it.
func SetMainWindowFrame(cx *core.Scope, f WindowFrame) { cx.SetMainWindowFrame(f) }

// SetMainWindowMaximized opens the main window nsgo.SetMainView opens maximized, zoomed on macOS, when on is true, as nsgo.WindowMaximized does, and at its size when false, so an app restores the state it keeps in its storage, which Run's options cannot read, without the window showing at its size first. Call it in the app's function before SetMainView, with SetMainWindowFrame for the size restoring gives back:
//
//	desktop.SetMainWindowFrame(app, frame)
//	desktop.SetMainWindowMaximized(app, maximized)
//	nsgo.SetMainView(app, view)
//
// It also applies when SetMainView opens the main window again after it closed; a window already open changes with SetMaximized. Root views, phones and the web ignore it.
func SetMainWindowMaximized(cx *core.Scope, on bool) { cx.SetMainWindowMaximized(on) }

// MainWindow returns the app's main window, including a root view's main window, or nil if none is open.
func MainWindow(cx *core.Scope) *Window { return cx.MainWindow() }

// OnReopen runs fn when the user opens the app again while it runs: by
// clicking it in the Dock or launching it a second time. Without a
// handler the main window shows and takes the focus.
func OnReopen(cx *core.Scope, fn func()) { cx.OnReopen(fn) }

// OnQuitRequest runs fn when the user chooses Quit, when closing a window would end the desktop app (after OnClosing), when the system ends the session, or when NSGo's Windows setup or uninstaller closes the app. Handlers run newest first and may cancel or defer a user quit. Check QuitRequest.Forced before asking the user for a decision. core.Scope.Quit and Restart quit without asking.
//
//	desktop.OnQuitRequest(cx, func(q *desktop.QuitRequest) {
//		if q.Forced() || !dirty.Get() {
//			return
//		}
//		done := q.Defer()
//		base.ShowAlertDialog(cx, discard, func(label string) { done(label == "Discard") })
//	})
func OnQuitRequest(cx *core.Scope, fn func(q *QuitRequest)) { cx.OnQuitRequest(fn) }

// RequestQuit asks the app to quit as a desktop Quit menu item does.
func RequestQuit(cx *core.Scope) {
	if IsAvailable(cx) {
		cx.RequestQuit()
	}
}

// OnOpenFiles runs fn with the paths of files the system asks the app to
// open: the file types nsgo.yaml's file_types declares, opened from the
// Finder, the Dock or Open With, on Windows and Linux the files named
// on the command line, and on iOS temporary copies imported through the
// scene delegate. Move iOS imports into cx.DataDir() to preserve them. Files the
// app launched to open wait for the first handler.
func OnOpenFiles(cx *core.Scope, fn func(paths []string)) { cx.OnOpenFiles(fn) }

// OnOpenLinks runs fn with links of the app's own URL schemes, which nsgo.yaml's url_schemes declares and the macOS, Windows and Linux packages register, that the system asks the app to open: clicked in a browser or another app, or opened with open, start or xdg-open. They reach the running app, on Windows and Linux through its one-instance claim, which brings its window to the front if it shows and does not run OnReopen; the link the app launched to open waits for the first handler. On Windows and Linux any link the app is started with arrives, as a development build registers no scheme, so check the scheme; on Windows a launch that names a link opens no files with it, as the shell does not escape a link's quotes. A link carries whatever the page that made it chose, so treat its contents as untrusted input and confirm with the user before acting on it.
func OnOpenLinks(cx *core.Scope, fn func(links []string)) { cx.OnOpenLinks(fn) }

// NewTray adds a tray icon, which cx keeps: an image, or a view that draws it and may change, a panel its primary click shows under it, and a menu its secondary click shows. Title shows beside either image or view on macOS. Read Tray.ClickBounds in OnClick or Menu to place a custom panel with Window.ShowAt where bounds are available. Read Tray.Visible to show another indicator while macOS's menu bar has no room for the icon, as behind a MacBook's notch.
func NewTray(cx *core.Scope, opts TrayOptions) *Tray { return cx.NewTray(opts) }

const (
	// HotKeyPending waits for the platform's answer.
	HotKeyPending = core.HotKeyPending
	// HotKeyRegistered is a shortcut the platform fires.
	HotKeyRegistered = core.HotKeyRegistered
	// HotKeyTaken is a combination another registration holds: the app's own, or another app's on Windows and X11; on macOS another app's only when it registered exclusively; on Wayland one the compositor or the user did not bind.
	HotKeyTaken = core.HotKeyTaken
	// HotKeyUnsupported is a key the platform cannot make a global shortcut, or a platform or session with none.
	HotKeyUnsupported = core.HotKeyUnsupported
)

// RegisterHotKey runs fn when key, in core.Scope.OnKey's form such as "alt+space", is pressed whichever app has the focus, while the current owner lives. The handle's State is Pending until the platform answers, then Registered, Taken or Unsupported, and Pending again while a change to the app's shortcuts registers them anew. Global shortcuts work on macOS, on Linux and, for an app run with nsgo.Run(App), on Windows; elsewhere, nsgo.NewView's hosts included, the handle is Unsupported. Linux uses X11 passive grabs, and its compositor's global-shortcut portal on Wayland, where the shortcut is Registered once the user accepts the binding, and Taken when the binding leaves it out.
func RegisterHotKey(cx *core.Scope, key string, fn func()) *HotKey { return cx.RegisterHotKey(key, fn) }

// SetDockVisible shows the app in the Dock and the app switcher, or
// leaves it to its tray icon and windows, on macOS; nsgo.HideDock starts
// it hidden.
func SetDockVisible(cx *core.Scope, on bool) { cx.SetDockVisible(on) }

// AddRecentFile records path as a document the user opened, which the system offers again: in the Dock menu and File › Open Recent on macOS, for the types nsgo.yaml's file_types declares (add an entry with folders: true so macOS keeps folders), and in the Recent category of the Jump List on Windows, for the types the app is registered to open (Windows shows folders in the Jump List only for apps registered for them, which NSGo's installer does not register). Linux records both files and folders in the desktop's recently used files under the app's ID, respecting GTK's history setting. Choosing one reaches OnOpenFiles. Elsewhere it does nothing.
func AddRecentFile(cx *core.Scope, path string) { cx.AddRecentFile(path) }

// ClearRecentFiles forgets the documents AddRecentFile recorded, the app's alone.
func ClearRecentFiles(cx *core.Scope) { cx.ClearRecentFiles() }

// Restart ends the app as core.Scope.Quit does, and nsgo.Run starts it
// again with the arguments it started with once it has exited, on macOS,
// Windows and Linux, so a setting read at launch takes effect. Under nsgo
// dev, and in a view a host embeds, it only quits.
func Restart(cx *core.Scope) { cx.Restart() }

// RequestRestart asks the OnQuitRequest handlers before restarting. A
// canceled request leaves the app running; a deferred one waits for its answer.
func RequestRestart(cx *core.Scope) {
	if IsAvailable(cx) {
		cx.RequestRestart()
	}
}

// RestartWith is Restart, starting the app again with the arguments args returns (or those it started with when args is nil). It gets those the app started with, after its name, as Restart passes them: NSGo's launch flags, such as --nsgo-fps, are among them, and the links the app was launched to open and the login marker are not. args runs after the app has quit, off the engine goroutine, so capture any signal values before calling RestartWith. An app turns on a mode for the next launch alone by adding a flag, such as --nsgo-fps for the performance monitor and one of its own, and off by leaving them out:
//
//	desktop.RestartWith(cx, func(args []string) []string {
//		return append(args, "--nsgo-fps", "--diagnostic")
//	})
//
// Under nsgo dev, and in a view a host embeds, it only quits.
func RestartWith(cx *core.Scope, args func(launched []string) []string) { cx.RestartWith(args) }

// RequestRestartWith is RequestRestart, starting the app again with the arguments args returns (RestartWith).
func RequestRestartWith(cx *core.Scope, args func(launched []string) []string) {
	if IsAvailable(cx) {
		cx.RequestRestartWith(args)
	}
}

const (
	DocumentsDir = core.DocumentsDir
	DownloadsDir = core.DownloadsDir
	DesktopDir   = core.DesktopDir
	PicturesDir  = core.PicturesDir
	MusicDir     = core.MusicDir
	// VideosDir is macOS's Movies.
	VideosDir = core.VideosDir
)

// UserDir returns the absolute path of the user's folder dir as the system names it now, which may not exist yet: under the home directory on macOS (a sandboxed app's container links them), the known folder on Windows, which follows one the user moved, and the XDG user directory on Linux, where only the desktop has a default and a folder set to the home directory is disabled. Elsewhere, and for a folder the system does not name, it returns core.ErrUserDirUnavailable: phones and the web reach the user's files through core.Scope.PickFiles and PickDirectories.
func UserDir(cx *core.Scope, dir StandardDir) (string, error) { return cx.UserDir(dir) }

// RevealFile opens the file manager with path selected.
func RevealFile(cx *core.Scope, path string, done func(error)) { cx.RevealFile(path, done) }

// TrashFile moves path to the user's recoverable Trash or Recycle Bin. It never deletes permanently: where the item cannot be recycled, done gets core.ErrNoTrash and the item stays.
func TrashFile(cx *core.Scope, path string, done func(trashedAt string, err error)) {
	cx.TrashFile(path, done)
}

// SetLaunchAtLogin has the system start the app as the user logs in, or no more. macOS takes only an app in a bundle, as nsgo build makes it: SMAppService registers it on macOS 13 and later, and a per-user LaunchAgent, which takes effect at the next login, on macOS 11 and 12. Windows uses the user's Run key, or StartupTask in an MSIX; Linux writes an XDG entry, uses Snap's declared autostart file, or requests Flatpak's Background portal. A portal may ask for consent, and Windows does not override a startup task disabled by the user or policy. A failure is logged.
func SetLaunchAtLogin(cx *core.Scope, on bool) { cx.SetLaunchAtLogin(on) }

// LaunchAtLogin calls done with whether the system starts the app at login: false where registration is unavailable, and on Windows while Startup apps or policy disables it. On Flatpak it reports only the last Background portal reply in this run, false before any reply: that portal has no read-only autostart query.
func LaunchAtLogin(cx *core.Scope, done func(on bool)) { cx.LaunchAtLogin(done) }

// LaunchedAtLogin reports whether the system started this run as a login item, as a tray app reads it to open no window then. It is known when the app's function first runs and stays the same for the run, reopens included; a restart (Restart) reports false. macOS reads the launch Apple event, or the LaunchAgent's marker on macOS 11 and 12, and Windows and Linux the marker their login entries start the app with, or the StartupTask activation kind in an MSIX; phones and the web report false. Tests set it with nsgotest.Environment(core.Environment{LaunchedAtLogin: true}).
func LaunchedAtLogin(cx *core.Scope) bool { return cx.Env().LaunchedAtLogin() }

// FrontmostApp returns the application in front on the desktop, the app itself included, tracked: an effect or binding reading it runs again when another app comes to the front or the one in front enters or leaves full screen.
//
//	front := desktop.FrontmostApp(cx)
//	coding := front.ID == "com.microsoft.VSCode" && !front.FullScreen
//
// It is zero where CanReadFrontmostApp is false. Tests set it with nsgotest.Environment(core.Environment{FrontmostApp: ..., CanReadFrontmostApp: true}).
func FrontmostApp(cx *core.Scope) FrontmostAppInfo { return cx.FrontmostApp() }

// CanReadFrontmostApp reports whether FrontmostApp follows the application in front, tracked: on macOS, Windows, X11 and Wayland compositors exposing version 2 or later of wlr foreign-toplevel management. Wayland provides application IDs but no PID. Other compositors, phones, the web and mini programs report false, as does code whose Access refuses core.AccessFrontmostApp.
func CanReadFrontmostApp(cx *core.Scope) bool { return cx.CanReadFrontmostApp() }
