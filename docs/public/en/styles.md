---
title: Styles and themes
description: Typed styles, Tailwind classes, state styles, and light and dark themes.
group: Core concepts
order: 22
---

## A style

`core.Style` holds a box's layout, look and text in one Go value. Unset fields stay unset, so styles combine: `Merge` takes only what the later style sets, and children inherit text fields.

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

- **Colors**: `core.RGB`, `core.RGBA`, `core.ParseColor` (or `core.ParseColorValue` for `currentColor` and deferred `color-mix()`); `core.Transparent` clears one, and deferred colors such as `core.CurrentColor` go in `Style.DeferredColors`.
- **Shapes**: corners, borders, outlines, shadows and gradients, as in CSS. `BorderCurveContinuous` rounds corners as iOS does.
- **Effects**: filters, masks, blend modes, 3D transforms and transitions.
- **Backdrops**: `BackdropFilters` blurs what is behind a view; `BackdropMaterial` picks an iOS or macOS system material (blending behind transparent windows, panels and anchored overlay panels on macOS). `GlassEffect` draws Liquid Glass on macOS and iOS 26, and an imitation elsewhere.
- `core.Zero` sets a length to nothing over a style that gives one.

```go
core.View{Style: core.Style{
	CornerRadii: core.Corners{TopLeft: 28, BottomRight: 28},
	BorderCurve: core.BorderCurveContinuous,
	Shadows:     []core.BoxShadow{core.Ring(1, core.RGBA(0x000000, 0.08)), ui.Shadow(0, 8, 24, -6, ui.Black(0.18))},
}}
```

## States

`Hover`, `Focus`, `Active`, `Selected`, `Checked`, `Disabled` and others are styles that apply while the state holds.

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

`Active` follows a press, so the view needs a press handler. A state style alone does not make a view pressable or focusable.

## Classes

`Class` takes Tailwind CSS 4 classes, with Tailwind's default theme and palette. A class merges under the style, so the style wins.

```go
core.View{Class: "flex items-center gap-3 rounded-xl border border-zinc-200 bg-white p-4 shadow-sm dark:border-zinc-800 dark:bg-zinc-900"}
```

- `ClassFunc` follows signals.
- State variants work: `hover:`, `checked:`, `group-hover:`, `peer-checked:`, `aria-checked:`, `data-open:`.
- Environment variants: `dark:`, `rtl:`, `pointer-fine:`, `pointer-coarse:`.
- Arbitrary selectors such as `[&_svg]:size-4` and `has-[>svg]:px-3` match NSGo elements.
- Palette roles work as colors: `bg-accent`, `text-text-muted/70`.

## Themes

A `core.Theme` has a palette for light and one for dark, a corner radius and fonts. The palette's roles include `Background`, `Surface`, `Text`, `TextMuted`, `Border`, `Accent` and `Danger`.

```go
theme := core.DefaultTheme()
theme.Light.Accent, theme.Dark.Accent = core.RGB(0xbd481b), core.RGB(0xed986e)
theme.Radius = 10
cx.SetTheme(theme)
```

- `cx.SetTheme` themes a scope and everything under it, so a sidebar can have its own.
- `core.ParseTheme` reads a YAML theme file, or a shadcn/ui theme's CSS variables.
- `ui.WarmDuskTheme()` is a ready-made warm theme.
- Without an explicit `cx.SetTheme`, `core.DefaultTheme` follows the OS system accent color on Linux, macOS and Windows (deriving hover, pressed, contrast text, focus ring and selection live) and falls back to default blue elsewhere; `cx.Env().AccentColor()` reads the raw color (`0` when unavailable).
- `theme.Dynamic = true` shows the theme in the system's dynamic colors where the device has them, Material You's on Android 12 and later, and follows a new wallpaper in place; `cx.Env().DynamicColors()` reads their Material 3 roles.
- `theme.Mapped(s)` passes every color of a theme through a `core.ColorMap`, so colors written in one palette show in another: `core.NewAnchorScheme` maps chosen colors onto their counterparts and blends the rest, while `core.OKLCHScheme` and `core.HCTScheme` shift lightness, hue and chroma. `s.Map(c)` maps one color.
- `cx.SetAppearance` forces light or dark; `core.AppearanceSystem` follows the system. `cx.Dark()` says which shows.

## Colors in components

Read colors in a `StyleFunc`, which reruns when the theme or appearance changes:

```go
colors := ui.ColorsOf(cx)
core.Text{Content: "Hello", StyleFunc: func() core.Style {
	return core.Style{Color: colors.Text(), FontSize: 15}
}}
```

`ui.ColorsOf(cx)` gives `ui`'s color roles, and `ui.TintsOf(cx)` their translucent fills.

## Cursors

Leave the pointer alone on pressables: they keep the platform's arrow. `Style.Cursor` is for what the arrow cannot say, such as `core.CursorText` or `core.CursorColResize`. `Style.CursorImage` takes a custom image on desktops and the web.
