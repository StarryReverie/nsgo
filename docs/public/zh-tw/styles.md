---
title: 樣式與主題
description: 型別化的樣式、Tailwind 類名、狀態樣式，以及淺色和深色主題。
group: 核心概念
order: 22
---

## 樣式

`core.Style` 用一個 Go 值描述盒子的版面配置、外觀和文字。未設定的欄位保持未設定，所以樣式可以疊加：`Merge` 只取後一個樣式設定了的欄位，子元素繼承文字相關的欄位。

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

- **顏色**：`core.RGB`、`core.RGBA`、`core.ParseColor`；`core.Transparent` 清除顏色。
- **形狀**：圓角、邊框、描邊、陰影和漸變，與 CSS 相同。`BorderCurveContinuous` 像 iOS 那樣圓滑過渡。
- **效果**：濾鏡、遮罩、混合模式、3D 變換和過渡。
- **背景效果**：`BackdropFilters` 模糊檢視後面的內容。`GlassEffect` 在 macOS 和 iOS 26 上繪製液態玻璃，其他平台模仿同樣的效果。
- `core.Zero` 把長度設為零，覆蓋之前樣式給出的值。

```go
core.View{Style: core.Style{
	CornerRadii: core.Corners{TopLeft: 28, BottomRight: 28},
	BorderCurve: core.BorderCurveContinuous,
	Shadows:     []core.BoxShadow{core.Ring(1, core.RGBA(0x000000, 0.08)), ui.Shadow(0, 8, 24, -6, ui.Black(0.18))},
}}
```

## 狀態

`Hover`、`Focus`、`Active`、`Selected`、`Checked`、`Disabled` 等都是樣式，在對應狀態下生效。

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

`Active` 跟隨按下，所以檢視需要按下處理函式。僅有狀態樣式不會讓檢視可按或可聚焦。

## 類名

`Class` 接受 Tailwind CSS 4 類名，使用 Tailwind 的預設主題和調色盤。類名合併在樣式之下，衝突時樣式優先。

```go
core.View{Class: "flex items-center gap-3 rounded-xl border border-zinc-200 bg-white p-4 shadow-sm dark:border-zinc-800 dark:bg-zinc-900"}
```

- `ClassFunc` 跟隨 訊號。
- 支援狀態變體：`hover:`、`checked:`、`group-hover:`、`peer-checked:`、`aria-checked:`、`data-open:`。
- 環境變體：`dark:`、`rtl:`、`pointer-fine:`、`pointer-coarse:`。
- `[&_svg]:size-4`、`has-[>svg]:px-3` 等任意選擇器匹配 NSGo 的元素。
- 調色盤角色可以當顏色用：`bg-accent`、`text-text-muted/70`。

## 主題

`core.Theme` 有一套淺色調色盤、一套深色調色盤、圓角和字型。調色盤角色包括 `Background`、`Surface`、`Text`、`TextMuted`、`Border`、`Accent` 和 `Danger`。

```go
theme := core.DefaultTheme()
theme.Light.Accent, theme.Dark.Accent = core.RGB(0xbd481b), core.RGB(0xed986e)
theme.Radius = 10
cx.SetTheme(theme)
```

- `cx.SetTheme` 給一個 scope 及其下的所有內容設定主題，所以側欄可以有自己的主題。
- `core.ParseTheme` 讀取 YAML 主題檔案，或 shadcn/ui 主題的 CSS 變數。
- `ui.WarmDuskTheme()` 是現成的暖色主題。
- `theme.Dynamic = true` 讓主題在裝置有動態配色時使用系統的動態配色（Android 12 及以上的 Material You），換桌布後原地更新；`cx.Env().DynamicColors()` 讀取其中的 Material 3 角色。
- `theme.Mapped(s)` 讓主題的每個顏色經過一個 `core.ColorMap`，用一套調色盤寫的顏色就能顯示成另一套：`core.NewAnchorScheme` 把選定的顏色對應到相應的顏色並內插其餘顏色，`core.OKLCHScheme` 和 `core.HCTScheme` 平移明度、色相和彩度。`s.Map(c)` 對應單一顏色。
- `cx.SetAppearance` 強制淺色或深色；`core.AppearanceSystem` 跟隨系統。`cx.Dark()` 說明當前顯示哪種。

## 元件中的顏色

在 `StyleFunc` 裡讀取顏色，主題或外觀變化時它會重新執行：

```go
colors := ui.ColorsOf(cx)
core.Text{Content: "你好", StyleFunc: func() core.Style {
	return core.Style{Color: colors.Text(), FontSize: 15}
}}
```

`ui.ColorsOf(cx)` 給出 `ui` 的顏色角色，`ui.TintsOf(cx)` 給出它們的半透明填充。

## 指標

不要改可按元素的指標：它們保持平台的箭頭。`Style.Cursor` 用於箭頭表達不了的情況，比如 `core.CursorText` 或 `core.CursorColResize`。`Style.CursorImage` 在桌面和 Web 上使用自定義圖片。
