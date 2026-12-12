---
title: 窗口与面板
description: 打开和放置桌面窗口、面板和托盘图标，绑定全局快捷键，读取显示器信息。
group: 平台功能
order: 63
---

## 多窗口应用

`nsgo.Run(Root)` 显示一个窗口。要自己打开窗口、面板和托盘图标，改为传入一个应用函数。它只运行一次，打开的内容共享它的 signal：

```go
func main() { nsgo.Run(App) }

func App(app *core.Scope) {
	nsgo.SetMainView(app, Root)
	desktop.NewTray(app, desktop.TrayOptions{Title: "Timer"})
}
```

`nsgo.Run(App, nsgo.StartHidden())` 隐藏地打开主窗口，适合托盘应用；`app.MainWindow().Show()` 显示它。适用于 macOS、Windows 和 Linux。

`desktop.RestartWith` 和 `desktop.RequestRestartWith` 用函数从启动时收到的参数（其中包含 `--nsgo-fps` 等 NSGo 启动标志）造出的参数重新启动应用，所以只对下次启动生效的模式不必先写入状态；`desktop.Restart` 沿用启动时的参数。

## 尺寸与位置

- `desktop.SetWindowConstraints` 限制尺寸，并可禁止调整大小、最小化或最大化。
- `desktop.SetWindowFrame` 移动和调整窗口；`desktop.Frame` 读取它。Wayland 自己放置窗口，请检查 `desktop.CanPlaceWindows`。
- `desktop.SetMaximized` 最大化；`nsgo.WindowMaximized()` 让主窗口以最大化打开；`desktop.SetMainWindowMaximized` 则在应用函数中、`nsgo.SetMainView` 之前，按应用保存的状态这样做。
- `desktop.SetWindowLevel` 让窗口浮在其他窗口之上；`desktop.SetWindowWorkspaces` 让它出现在每个工作区，比如计时器。
- `WindowOptions.Parent` 创建随父窗口关闭的子窗口。

要在用户上次离开的位置重新打开主窗口，保存它的位置和大小，并在窗口显示前恢复：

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

调整大小时的处理请保持简短：调整大小会等待你的布局最多 16 毫秒。

## 标题栏

默认标题栏会取内容顶部的颜色，与内容融为一体。`desktop.TitleBarSystem` 保留系统的不透明标题栏。

`desktop.TitleBarHidden` 去掉标题栏，适合游戏或沉浸式应用；窗口按钮保留。给你自己的标题栏加上 `Desktop.WindowDrag`，窗口仍可拖动：

```go
nsgo.Run(App, nsgo.WindowTitleBar(core.TitleBarHidden, 40))
```

`desktop.TitleBar` 读取标题栏的高度和窗口按钮的位置。没有菜单栏时，在 Windows 和 Linux 上按 Alt 或 F10 打开应用菜单。

## 透明窗口

`desktop.WindowOptions{Transparent: true}`（或 `nsgo.WindowTransparent()`）不绘制背景，应用没画的地方显示桌面，适合桌面宠物。`NoShadow` 去掉阴影，`SkipTaskbar` 不在任务栏显示。`desktop.CanMakeWindowsTransparent` 说明系统是否支持。

## 点击穿透窗口

`desktop.SetWindowPointerEvents` 让指针穿过窗口到达下面的窗口：`WindowPointerNone` 全部穿透，适合 HUD；`WindowPointerPainted` 只在没有绘制的地方穿透，适合桌面宠物周围：

```go
desktop.OpenPanel(cx, desktop.PanelOptions{Width: 600, Height: 400, PointerEvents: desktop.WindowPointerPainted}, Pet)
```

`Image.HitTestAlpha` 在 macOS 和 Windows 上让指针穿过图片的透明像素。不接收指针的窗口需要别的返回方式，比如快捷键或托盘图标。

## 不出现在屏幕录制中

`WindowOptions` 或 `PanelOptions` 中的 `ExcludeFromCapture: true` 让窗口不出现在截图、录屏和屏幕共享中，适合录屏控件或密码输入框。`desktop.CanExcludeWindowsFromCapture` 说明是否支持：macOS 和 Windows 10 2004 及以上。

## 面板

`desktop.OpenPanel` 打开一个浮在其他窗口之上的无边框窗口，从快捷键或托盘图标显示：

```go
lookup := desktop.OpenPanel(cx, desktop.PanelOptions{Width: 380, Height: 520, Transparent: true, FitContent: true, HideOnBlur: true}, Card)
desktop.RegisterHotKey(cx, "alt+space", lookup.Toggle)
```

- `Transparent` 面板只显示你画的内容，所以只有卡片的圆角和阴影可见。`FitContent` 让面板适应内容尺寸。
- `HideOnBlur` 在失去焦点时隐藏；`NoActivate` 让键盘焦点留在原处。
- `Frame`（设置 `Move: true`）在 `Show`、`Focus` 或 `Toggle` 时按精确屏幕坐标放置面板，不裁剪到显示器的可见区域，适合需要覆盖整块屏幕（包括菜单栏和 Dock）的浮层；在 `Show` 之前调用带 `Move: true` 的 `desktop.SetWindowFrame` 同样会保留该精确区域。`NoAnimation` 关闭平台的显示和隐藏过渡动画（macOS 上为 `NSWindowAnimationBehaviorNone`，Windows 上禁用 DWM 过渡）。
- 在 macOS 上，背景材质会让透明面板后面的桌面呈现磨砂效果：

```go
desktop.OpenPanel(cx, desktop.PanelOptions{Width: 320, Height: 64, Transparent: true}, func(cx *core.Scope) core.Node {
	return core.View{
		Style: core.Style{CornerRadius: 16, BackdropFilters: []core.Filter{core.Blur(30)}},
		IOS:   core.IOSViewProps{BackdropMaterial: core.BackdropThin},
	}
})
```

- `Dock` 让面板停靠在屏幕边缘，比如输入法的候选框：

```go
panel := desktop.OpenPanel(cx, desktop.PanelOptions{
	Width: 320, Height: 80, NoActivate: true,
	Dock: desktop.PanelDock{Edge: core.PlaceBottom, Margin: 12},
}, Candidates)
panel.OnPlacementError(cx, func(err error) { /* offer another presentation */ })
panel.Show()
```

窗口、面板和托盘图标属于你传入的 scope，所以传入应用的 scope 时，即使打开它的按钮已经消失，它们仍然存在。

## 托盘图标

`desktop.NewTray` 在菜单栏或通知区域添加图标，带 `Menu`、`OnClick` 或 `Panel`。`TrayOptions.View` 绘制动态图标；`Title` 在 macOS 上在旁边显示文字。

macOS 会隐藏放不下的图标。`tray.Visible()` 说明用户能否看到它，应用可以改为显示自己的控件：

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

## 全局快捷键

`desktop.RegisterHotKey` 绑定在任何应用位于前台时都有效的快捷键。`State` 说明系统是否接受，快捷键设置可以据此请用户换一个：

```go
shortcut := desktop.RegisterHotKey(cx, "alt+space", launcher.Toggle)
warning := core.Text{ContentFunc: func() string {
	if shortcut.State() == desktop.HotKeyTaken {
		return "Alt+Space 已被其他应用使用"
	}
	return ""
}}
```

## 指针与空闲时间

- `desktop.CursorPoint` 读取指针位置，即使在应用之外。
- `desktop.WatchPointer` 监听其他应用中的指针移动、拖拽、点击与滚轮事件，附带单调时间戳和桌面坐标；先检查 `desktop.CanWatchPointer`，调用返回的 `stop` 移除监听。
- `desktop.IdleTime` 说明用户多久没碰键盘和鼠标；`desktop.WatchIdle` 在用户离开和回来时回调，就像聊天应用的"离开"状态。

大多数 Wayland 合成器、手机和 Web 都不支持。

## 全屏

`desktop.SetFullScreen(cx, true, displayID)` 占满某个显示器；`false` 退出全屏。在 Web 上请在按下时调用。`cx.Env().FullScreen()` 跟踪状态。

## 显示器

`cx.Env().Display()` 描述窗口所在的显示器，`cx.Env().Displays()` 列出所有显示器，包括刷新率和 HDR 支持。
