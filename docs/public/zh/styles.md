---
title: 样式与主题
description: 类型化的样式、Tailwind 类名、状态样式，以及浅色和深色主题。
group: 核心概念
order: 22
---

## 样式

`core.Style` 用一个 Go 值描述盒子的布局、外观和文字。未设置的字段保持未设置，所以样式可以叠加：`Merge` 只取后一个样式设置了的字段，子元素继承文字相关的字段。

```go
card := core.Style{
	Background: core.RGB(0xffffff),
	CornerRadius: 12,
	Padding: core.All(16),
	Gap: 12,
	BorderWidth: 1,
	BorderColor: core.RGBA(0x000000, 0.1),
}
```

- **颜色**：`core.RGB`、`core.RGBA`、`core.ParseColor`；`core.Transparent` 清除颜色。
- **形状**：圆角、边框、描边、阴影和渐变，与 CSS 相同。`BorderCurveContinuous` 像 iOS 那样圆滑过渡。
- **效果**：滤镜、遮罩、混合模式、3D 变换和过渡。
- **背景效果**：`BackdropFilters` 模糊视图后面的内容；`BackdropMaterial` 选择 iOS 或 macOS 的系统材质（在 macOS 的透明窗口、面板和锚定浮层面板中会与窗口后方内容混合）。`GlassEffect` 在 macOS 和 iOS 26 上绘制液态玻璃，其他平台模仿同样的效果。
- `core.Zero` 把长度设为零，覆盖之前样式给出的值。

```go
core.View{Style: core.Style{
	CornerRadii: core.Corners{TopLeft: 28, BottomRight: 28},
	BorderCurve: core.BorderCurveContinuous,
	Shadows:     []core.BoxShadow{core.Ring(1, core.RGBA(0x000000, 0.08)), ui.Shadow(0, 8, 24, -6, ui.Black(0.18))},
}}
```

## 状态

`Hover`、`Focus`、`Active`、`Selected`、`Checked`、`Disabled` 等都是样式，在对应状态下生效。

```go
core.View{
	OnPress: func(core.PressEvent) { open() },
	Style: core.Style{
		Background: core.RGB(0x007aff),
		Active:     &core.Style{Opacity: core.Alpha(0.85)},
		Hover:      &core.Style{Background: core.RGB(0x006be0)},
	},
	Disabled: func() bool { return saving },
}
```

`Active` 跟随按下，所以视图需要按下处理函数。仅有状态样式不会让视图可按或可聚焦。

## 类名

`Class` 接受 Tailwind CSS 4 类名，使用 Tailwind 的默认主题和调色板。类名合并在样式之下，冲突时样式优先。

```go
core.View{Class: "flex items-center gap-3 rounded-xl border border-zinc-200 bg-white p-4 shadow-sm dark:border-zinc-800 dark:bg-zinc-900"}
```

- `ClassFunc` 跟随 signal。
- 支持状态变体：`hover:`、`checked:`、`group-hover:`、`peer-checked:`、`aria-checked:`、`data-open:`。
- 环境变体：`dark:`、`rtl:`、`pointer-fine:`、`pointer-coarse:`。
- `[&_svg]:size-4`、`has-[>svg]:px-3` 等任意选择器匹配 NSGo 的元素。
- 调色板角色可以当颜色用：`bg-accent`、`text-text-muted/70`。

## 主题

`core.Theme` 有一套浅色调色板、一套深色调色板、圆角和字体。调色板角色包括 `Background`、`Surface`、`Text`、`TextMuted`、`Border`、`Accent` 和 `Danger`。

```go
theme := core.DefaultTheme()
theme.Light.Accent, theme.Dark.Accent = core.RGB(0xbd481b), core.RGB(0xed986e)
theme.Radius = 10
cx.SetTheme(theme)
```

- `cx.SetTheme` 给一个 scope 及其下的所有内容设置主题，所以侧栏可以有自己的主题。
- `core.ParseTheme` 读取 YAML 主题文件，或 shadcn/ui 主题的 CSS 变量。
- `ui.WarmDuskTheme()` 是现成的暖色主题。
- `theme.Dynamic = true` 让主题在设备有动态配色时使用系统的动态配色（Android 12 及以上的 Material You），换壁纸后原地更新；`cx.Env().DynamicColors()` 读取其中的 Material 3 角色。
- `theme.Mapped(s)` 让主题的每个颜色经过一个 `core.ColorMap`，用一套调色板写的颜色就能显示成另一套：`core.NewAnchorScheme` 把选定的颜色映射到对应颜色并插值其余颜色，`core.OKLCHScheme` 和 `core.HCTScheme` 平移明度、色相和彩度。`s.Map(c)` 映射单个颜色。
- `cx.SetAppearance` 强制浅色或深色；`core.AppearanceSystem` 跟随系统。`cx.Dark()` 说明当前显示哪种。

## 组件中的颜色

在 `StyleFunc` 里读取颜色，主题或外观变化时它会重新运行：

```go
colors := ui.ColorsOf(cx)
core.Text{Content: "你好", StyleFunc: func() core.Style {
	return core.Style{Color: colors.Text(), FontSize: 15}
}}
```

`ui.ColorsOf(cx)` 给出 `ui` 的颜色角色，`ui.TintsOf(cx)` 给出它们的半透明填充。

## 指针

不要改可按元素的指针：它们保持平台的箭头。`Style.Cursor` 用于箭头表达不了的情况，比如 `core.CursorText` 或 `core.CursorColResize`。`Style.CursorImage` 在桌面和 Web 上使用自定义图片。
