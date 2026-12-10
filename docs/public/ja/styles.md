---
title: スタイルとテーマ
description: 型付きスタイル、Tailwind のクラス、状態スタイル、ライトとダークのテーマ。
group: コアコンセプト
order: 22
---

## スタイル

`core.Style` はボックスのレイアウト、見た目、テキストを 1 つの Go の値にまとめます。設定しないフィールドは未設定のままなので、スタイルは重ねられます。`Merge` は後のスタイルが設定したものだけを取り、子はテキストのフィールドを継承します。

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

- **色**：`core.RGB`、`core.RGBA`、`core.ParseColor`。`core.Transparent` で消します。
- **形**：角丸、ボーダー、アウトライン、影、グラデーションは CSS と同じです。`BorderCurveContinuous` は iOS のように滑らかに角を丸めます。
- **効果**：フィルター、マスク、ブレンドモード、3D 変形、トランジション。
- **背景効果**：`BackdropFilters` はビューの背後をぼかします。`GlassEffect` は macOS と iOS 26 で Liquid Glass を描き、ほかでは同じように模倣します。
- `core.Zero` は、前のスタイルが与えた長さをゼロにします。

```go
core.View{Style: core.Style{
	CornerRadii: core.Corners{TopLeft: 28, BottomRight: 28},
	BorderCurve: core.BorderCurveContinuous,
	Shadows:     []core.BoxShadow{core.Ring(1, core.RGBA(0x000000, 0.08)), ui.Shadow(0, 8, 24, -6, ui.Black(0.18))},
}}
```

## 状態

`Hover`、`Focus`、`Active`、`Selected`、`Checked`、`Disabled` などは、その状態のあいだ適用されるスタイルです。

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

`Active` は押下に従うので、ビューには押下ハンドラが必要です。状態スタイルだけではビューは押せるようにもフォーカス可能にもなりません。

## クラス

`Class` は Tailwind CSS 4 のクラスを、Tailwind の既定テーマとパレットで受け付けます。クラスはスタイルの下に合成されるので、衝突時はスタイルが勝ちます。

```go
core.View{Class: "flex items-center gap-3 rounded-xl border border-zinc-200 bg-white p-4 shadow-sm dark:border-zinc-800 dark:bg-zinc-900"}
```

- `ClassFunc` はシグナルに従います。
- 状態のバリアント：`hover:`、`checked:`、`group-hover:`、`peer-checked:`、`aria-checked:`、`data-open:`。
- 環境のバリアント：`dark:`、`rtl:`、`pointer-fine:`、`pointer-coarse:`。
- `[&_svg]:size-4` や `has-[>svg]:px-3` などの任意セレクタは NSGo の要素に一致します。
- パレットのロールを色として使えます：`bg-accent`、`text-text-muted/70`。

## テーマ

`core.Theme` はライト用とダーク用のパレット、角丸、フォントを持ちます。パレットのロールには `Background`、`Surface`、`Text`、`TextMuted`、`Border`、`Accent`、`Danger` などがあります。

```go
theme := core.DefaultTheme()
theme.Light.Accent, theme.Dark.Accent = core.RGB(0xbd481b), core.RGB(0xed986e)
theme.Radius = 10
cx.SetTheme(theme)
```

- `cx.SetTheme` はスコープとその下のすべてにテーマを与えるので、サイドバーだけ別のテーマにできます。
- `core.ParseTheme` は YAML のテーマファイルか、shadcn/ui のテーマの CSS 変数を読みます。
- `ui.WarmDuskTheme()` は既製の暖色テーマです。
- `theme.Dynamic = true` にすると、端末にダイナミックカラーがあればテーマがシステムの色（Android 12 以降の Material You）になり、壁紙を変えるとその場で追従します。`cx.Env().DynamicColors()` でその Material 3 のロールを読めます。
- `theme.Mapped(s)` はテーマのすべての色を `core.ColorMap` に通すので、あるパレットで書いた色を別のパレットで表示できます。`core.NewAnchorScheme` は選んだ色を対応する色に写して残りを補間し、`core.OKLCHScheme` と `core.HCTScheme` は明度、色相、彩度をずらします。`s.Map(c)` は 1 色を写します。
- `cx.SetAppearance` はライトかダークを強制し、`core.AppearanceSystem` はシステムに従います。`cx.Dark()` で表示中の外観がわかります。

## コンポーネントの色

色は `StyleFunc` の中で読みます。テーマや外観が変わると再実行されます。

```go
colors := ui.ColorsOf(cx)
core.Text{Content: "Hello", StyleFunc: func() core.Style {
	return core.Style{Color: colors.Text(), FontSize: 15}
}}
```

`ui.ColorsOf(cx)` は `ui` の色ロールを、`ui.TintsOf(cx)` はその半透明の塗りを返します。

## カーソル

押せる要素のポインタは変えず、プラットフォームの矢印のままにしてください。`Style.Cursor` は矢印では表せないもの、たとえば `core.CursorText` や `core.CursorColResize` のためのものです。`Style.CursorImage` はデスクトップと Web でカスタム画像を使います。
