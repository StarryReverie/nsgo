---
title: Windows and panels
description: Open and place desktop windows, panels and tray icons, bind global shortcuts, and read displays.
group: Platform features
order: 63
---

## An app of windows

`nsgo.Run(Root)` shows one window. To open windows, panels and tray icons yourself, pass a function of the app instead. It runs once, and what it opens shares its signals:

```go
func main() { nsgo.Run(App) }

func App(app *core.Scope) {
	nsgo.SetMainView(app, Root)
	desktop.NewTray(app, desktop.TrayOptions{Title: "Timer"})
}
```

`nsgo.Run(App, nsgo.StartHidden())` opens the main window hidden, for a tray app; `app.MainWindow().Show()` shows it. This works on macOS, Windows and Linux.

`desktop.RestartWith` and `desktop.RequestRestartWith` restart the app with the arguments a function makes of those it launched with, NSGo's launch flags such as `--nsgo-fps` among them, so a mode for the next launch alone needs no saved state; `desktop.Restart` keeps the arguments it started with.

## Size and placement

- `desktop.SetWindowConstraints` limits the size and turns off resizing, minimizing or maximizing.
- `desktop.SetWindowFrame` moves and sizes the current window; `Window.SetFrame` moves and sizes any open window handle from another scope, and `desktop.Frame` or `Window.Frame` reads it. Wayland places windows itself, so check `desktop.CanPlaceWindows` inside a window or `desktop.Capabilities(cx).Place` before opening one.
- `Window.Scope` returns an open window's surface scope, `Window.Mount` mounts, replaces or unmounts its content from any scope while sharing the same reactive graph, `Window.OnClose` runs when the window closes, and `Window.Visible` tracks visibility across `Show`, `Hide`, `Focus`, blur and `Close`.
- `desktop.SetMaximized` maximizes; `nsgo.WindowMaximized()` opens the main window that way, and `desktop.SetMainWindowMaximized` does from the app function, before `nsgo.SetMainView`, with a state the app saved.
- `desktop.SetWindowLevel` floats a window above others; `desktop.SetWindowWorkspaces` keeps it on every workspace, as for a timer.
- `WindowOptions.Parent` makes a child window that closes with its parent.
- `desktop.Capabilities` reports from startup—including in the app scope and tray scopes before any window opens—what windows and panels opened in this session support (`Place`, `Level`, `Transparent`, `ExcludeFromCapture`, `SkipTaskbar`, `Workspaces` and `DockPanels`), so tray apps can hide options a session such as Wayland cannot fulfill.

To reopen the main window where the user left it, save its frame and restore it before the window shows:

```go
func App(app *core.Scope) {
	frame := core.NewPersisted(app, "window.frame", core.WindowFrame{}, core.PersistOptions{})
	desktop.SetMainWindowFrame(app, core.Untracked(app, frame.Get))
	nsgo.SetMainView(app, func(cx *core.Scope) core.Node {
		cx.Effect(func() {
			if f := desktop.Frame(cx); f.Width > 0 {
				_ = frame.Set(f)
			}
		})
		return Root(cx)
	})
}
```

Keep resize handlers quick: a resize waits up to 16 ms for your layout.

## Title bars

The default title bar takes the color along the top of your content, so it blends in. `desktop.TitleBarSystem` keeps the system's opaque bar.

`desktop.TitleBarHidden` removes the title bar, as a game or immersive app wants; the window controls stay. Mark your own bar with `Desktop.WindowDrag` so the window still moves:

```go
nsgo.Run(App, nsgo.WindowTitleBar(core.TitleBarHidden, 40))
```

`desktop.TitleBar` reads the bar's height and where the window controls sit. Without a menu bar, Alt or F10 opens the application menu on Windows and Linux.

On macOS 26 and later, a window with Liquid Glass keeps its glass and title bar looking active even when the window loses focus. Set `NativeInactiveAppearance: true` in `desktop.WindowOptions` or pass `nsgo.WindowNativeInactiveAppearance()` for the main window to let AppKit dim both normally. This does not change other windows or an embedding host's chrome.

## Transparent windows

`desktop.WindowOptions{Transparent: true}` (or `nsgo.WindowTransparent()`) draws no background, so the desktop shows wherever the app draws nothing, as for a desktop pet. `NoShadow` drops the shadow, and `SkipTaskbar` keeps it off the taskbar. `desktop.CanMakeWindowsTransparent` says whether the current window supports it, and `desktop.Capabilities(cx).Transparent` whether a window or panel opened in this session will.

## Click-through windows

`desktop.SetWindowPointerEvents` lets the pointer through to the windows below: `WindowPointerNone` everywhere, as for a HUD, or `WindowPointerPainted` only where nothing is drawn, as around a desktop pet:

```go
desktop.OpenPanel(cx, desktop.PanelOptions{Width: 600, Height: 400, PointerEvents: desktop.WindowPointerPainted}, Pet)
```

`Image.HitTestAlpha` lets the pointer through transparent pixels of an image on macOS and Windows. A window that takes no pointer needs another way back, such as a shortcut or tray icon.

## Keeping out of screen captures

`ExcludeFromCapture: true` in `WindowOptions` or `PanelOptions` keeps a window out of screenshots, recordings and screen sharing, as for a recorder's controls or a password prompt. `desktop.CanExcludeWindowsFromCapture` says whether it works for the current window, and `desktop.Capabilities(cx).ExcludeFromCapture` says so from the app or a tray scope before opening one: on macOS and Windows 10 2004 or later.

## Panels

`desktop.OpenPanel` opens a borderless window above the others, shown from a shortcut or a tray icon:

```go
lookup := desktop.OpenPanel(cx, desktop.PanelOptions{Width: 380, Height: 520, Transparent: true, FitContent: true, HideOnBlur: true}, Card)
desktop.RegisterHotKey(cx, "alt+space", lookup.Toggle)
```

- `Transparent` panels show only what you draw, so a card's rounded corners and shadow are all that shows. `FitContent` sizes the panel to its content.
- `Key` deduplicates open panels by key (returning the existing open panel instead of opening another).
- `HideOnBlur` hides it when it loses focus; `CloseOnBlur` closes it instead; `NoActivate` leaves the keyboard where it was.
- `Frame` (with `Move: true`) places a panel at exact screen coordinates when `Show`, `Focus` or `Toggle` runs, without clamping into a display's visible frame — so an overlay can cover a whole display, menu bar and Dock included. Calling `desktop.SetWindowFrame` with `Move: true` before `Show` keeps that exact frame as well. `NoAnimation` turns off the platform's show and hide transition (`NSWindowAnimationBehaviorNone` on macOS, DWM transitions disabled on Windows).
- To let a user drag a panel by a view inside it, handle `View.OnPan` and move the panel from `PanEvent.ScreenPosition` with `desktop.SetWindowFrame`, recording the starting `desktop.Frame` and `ScreenPosition` on `GestureBegan` so moving the window does not feed back into the drag's coordinates.
- On macOS, a backdrop material frosts the desktop behind a transparent panel:

```go
desktop.OpenPanel(cx, desktop.PanelOptions{Width: 320, Height: 64, Transparent: true}, func(cx *core.Scope) core.Node {
	return core.View{
		Style: core.Style{CornerRadius: 16, BackdropFilters: []core.Filter{core.Blur(30)}},
		IOS:   core.IOSViewProps{BackdropMaterial: core.BackdropThin},
	}
})
```

- `Window.ShowAt` and `Window.MoveTo` place a panel beside a screen rectangle such as `Tray.ClickBounds()`, passing an optional `core.AlignStart`, `core.AlignCenter` or `core.AlignEnd` to align along the anchor's side before clamping into the display. `Window.Frame()` and `desktop.Frame(cx)` track where the panel ended up, so its content can position a caret after clamping:

```go
if anchor, ok := tray.ClickBounds(); ok {
	_ = panel.ShowAt(anchor, core.PlaceBottom, core.AlignEnd)
}
// Inside the panel or an effect:
frame := panel.Frame()
```

- `Dock` keeps a panel at a screen edge, as for an input method's candidates:

```go
panel := desktop.OpenPanel(cx, desktop.PanelOptions{
	Width: 320, Height: 80, NoActivate: true,
	Dock: desktop.PanelDock{Edge: core.PlaceBottom, Margin: 12},
}, Candidates)
panel.OnPlacementError(cx, func(err error) { /* offer another presentation */ })
panel.Show()
```

A window, panel or tray belongs to the scope you pass, so passing the app's scope keeps it alive after the button that opened it is gone.

## Tray icons

`desktop.NewTray` adds a menu bar or notification area icon with a `Menu`, an `OnClick` or a `Panel`. `TrayOptions.View` draws a live icon whose `cx.Dark()` and `dark:` classes follow the bar it sits in (menu bar, taskbar or top bar); `Title` shows text beside it on macOS.

macOS hides icons it has no room for. `tray.Visible()` says whether the user can see it, so an app can show its own control instead:

```go
tray := desktop.NewTray(app, desktop.TrayOptions{Title: "0:42"})
controls := desktop.OpenPanel(app, desktop.PanelOptions{Width: 160, Height: 44, NoActivate: true}, recordingControls)
app.Effect(func() {
	if tray.Visible() {
		controls.Hide()
	} else {
		controls.Show()
	}
})
```

## Global shortcuts

`desktop.RegisterHotKey` binds a shortcut that works while any app is in front. `State` says whether the system took it, so a shortcut setting can ask for another:

```go
shortcut := desktop.RegisterHotKey(cx, "alt+space", launcher.Toggle)
warning := core.Text{ContentFunc: func() string {
	if shortcut.State() == desktop.HotKeyTaken {
		return "Another app uses Alt+Space"
	}
	return ""
}}
```

## The pointer and idle time

- `desktop.CursorPoint` reads the pointer's position, even outside the app.
- `desktop.WatchPointer` observes pointer moves, drags, clicks and scrolls across other apps with monotonic event timestamps and desktop coordinates; check `desktop.CanWatchPointer`, and call the returned `stop` function to remove the hook.
- `desktop.IdleTime` says how long since the user last touched the keyboard or mouse; `desktop.WatchIdle` calls back when they go idle and return, as a chat app's away status does.

None of these work on most Wayland compositors, phones or the web.

## Full screen

`desktop.CanFullScreen(cx)` reports whether the surface can enter full screen: true on desktop windows and on the web when `document.fullscreenEnabled` allows it. `desktop.SetFullScreen(cx, true, displayID)` fills a display; `false` leaves full screen. On the web, call it from a press, and register `desktop.OnFullScreenError(cx, fn)` to hear refusals (`desktop.ErrFullScreenNotAllowed`, such as no user activation or an iframe without `allow="fullscreen"`) or unsupported browsers (`desktop.ErrFullScreenUnsupported`). `cx.Env().FullScreen()` follows the state.

## Displays

`cx.Env().Display()` describes the window's display and `cx.Env().Displays()` lists them all, with their refresh rate and HDR support. Each display's `ID` is the platform's identifier: the decimal `CGDirectDisplayID` on macOS, the GDI monitor device name (`\\.\DISPLAY1`) on Windows, and the GDK connector name (`DP-1`) on Linux.

## Screen capture

Package `screencapture` streams BGRA frames from displays or windows across macOS 14+, Windows, Linux and the web, and records H.264 or HEVC `.mov`/`.mp4` files (`screencapture.Record`) on macOS 14+. Other targets (iOS, tvOS, watchOS, Android, terminal, mini programs, mini games and HarmonyOS) report `screencapture.Supported(cx) == false` and answer `screencapture.ErrUnsupported`.

Use `screencapture.PickFrames` for portable capture across macOS 14+ (`SCContentSharingPicker`), Windows (`GraphicsCapturePicker`), Linux (`org.freedesktop.portal.ScreenCast` + PipeWire/GStreamer, using `cx.Env().PortalParent()` automatically) and the web (`navigator.mediaDevices.getDisplayMedia`):

```go
stop := screencapture.PickFrames(cx, screencapture.PickOptions{
	Sources: screencapture.SourceAny,
	FPS:     30,
	Cursor:  true,
}, func(f screencapture.Frame) {
	// Runs on a capture goroutine; hop with cx.Post before touching signals.
}, func(err error) {
	if errors.Is(err, screencapture.ErrCancelled) {
		// User dismissed the system picker.
	}
})
```

On macOS 14+ and Windows, `screencapture.Displays` (whose `ID`, `Frame` and `Scale` match `cx.Env().Displays()`) and `screencapture.Windows` also enumerate targets directly for `screencapture.Frames` (and `screencapture.Record` on macOS 14+). On macOS, check or ask for `core.PermissionScreenRecording` first; without it, `Displays`, `Windows`, `Frames` and `Record` answer `screencapture.ErrDenied`:

```go
stop := screencapture.Record(cx, "demo.mp4", screencapture.Options{
	Display:     screencapture.DisplayID(cx.Env().Display().ID),
	FPS:         30,
	Cursor:      true,
	ExcludeSelf: true,
}, func(rec screencapture.Recording, err error) {
	if err != nil {
		// On system interruption (display unplugged, permission revoked),
		// rec.Path still points to the finalized playable file when frames were written.
	}
})
```

In headless tests, configure `app.SetScreenDisplays`, `app.SetScreenWindows`, `app.SetScreenCaptureDenied`, `app.SetScreenCapturePickError`, `app.EmitScreenFrame` and `app.InterruptScreenCapture`, and inspect `app.ScreenCaptureOptions()`, `app.ScreenCapturePickOptions()` and `app.ScreenRecordings()`.
