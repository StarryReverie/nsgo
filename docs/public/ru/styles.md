---
title: Стили и темы
description: Типизированные стили, классы Tailwind, стили состояний и светлая и тёмная темы.
group: Основные концепции
order: 22
---

## Стиль

`core.Style` хранит раскладку, вид и текст блока в одном значении Go. Незаданные поля остаются незаданными, поэтому стили комбинируются: `Merge` берёт только то, что задаёт более поздний стиль, а дети наследуют текстовые поля.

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

- **Цвета**: `core.RGB`, `core.RGBA`, `core.ParseColor`; `core.Transparent` сбрасывает цвет.
- **Формы**: скругления, рамки, контуры, тени и градиенты, как в CSS. `BorderCurveContinuous` скругляет углы как iOS.
- **Эффекты**: фильтры, маски, режимы смешивания, 3D-преобразования и переходы.
- **Подложки**: `BackdropFilters` размывает то, что за представлением. `GlassEffect` рисует Liquid Glass на macOS и iOS 26 и его имитацию в других местах.
- `core.Zero` обнуляет длину поверх стиля, который её задаёт.

```go
core.View{Style: core.Style{
	CornerRadii: core.Corners{TopLeft: 28, BottomRight: 28},
	BorderCurve: core.BorderCurveContinuous,
	Shadows:     []core.BoxShadow{core.Ring(1, core.RGBA(0x000000, 0.08)), ui.Shadow(0, 8, 24, -6, ui.Black(0.18))},
}}
```

## Состояния

`Hover`, `Focus`, `Active`, `Selected`, `Checked`, `Disabled` и другие — стили, действующие, пока длится состояние.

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

`Active` следует за нажатием, поэтому представлению нужен обработчик нажатия. Один лишь стиль состояния не делает представление нажимаемым или фокусируемым.

## Классы

`Class` принимает классы Tailwind CSS 4 со стандартной темой и палитрой Tailwind. Класс сливается под стилем, поэтому стиль побеждает.

```go
core.View{Class: "flex items-center gap-3 rounded-xl border border-zinc-200 bg-white p-4 shadow-sm dark:border-zinc-800 dark:bg-zinc-900"}
```

- `ClassFunc` следует сигналам.
- Варианты состояний работают: `hover:`, `checked:`, `group-hover:`, `peer-checked:`, `aria-checked:`, `data-open:`.
- Варианты окружения: `dark:`, `rtl:`, `pointer-fine:`, `pointer-coarse:`.
- Произвольные селекторы вроде `[&_svg]:size-4` и `has-[>svg]:px-3` находят элементы NSGo.
- Роли палитры работают как цвета: `bg-accent`, `text-text-muted/70`.

## Темы

У `core.Theme` есть палитра для светлого и для тёмного вида, радиус скругления и шрифты. Среди ролей палитры — `Background`, `Surface`, `Text`, `TextMuted`, `Border`, `Accent` и `Danger`.

```go
theme := core.DefaultTheme()
theme.Light.Accent, theme.Dark.Accent = core.RGB(0xbd481b), core.RGB(0xed986e)
theme.Radius = 10
cx.SetTheme(theme)
```

- `cx.SetTheme` задаёт тему scope и всему под ним, так что у боковой панели может быть своя.
- `core.ParseTheme` читает YAML-файл темы или CSS-переменные темы shadcn/ui.
- `ui.WarmDuskTheme()` — готовая тёплая тема.
- `theme.Dynamic = true` показывает тему в динамических цветах системы, где они есть (Material You на Android 12 и новее), и на месте следует за новыми обоями; `cx.Env().DynamicColors()` читает их роли Material 3.
- `theme.Mapped(s)` пропускает каждый цвет темы через `core.ColorMap`, и цвета, записанные в одной палитре, показываются в другой: `core.NewAnchorScheme` переводит выбранные цвета в их соответствия и интерполирует остальные, а `core.OKLCHScheme` и `core.HCTScheme` сдвигают светлоту, тон и насыщенность. `s.Map(c)` преобразует один цвет.
- `cx.SetAppearance` включает светлый или тёмный вид принудительно; `core.AppearanceSystem` следует системе. `cx.Dark()` сообщает, какой показан.

## Цвета в компонентах

Читайте цвета в `StyleFunc`, которая выполняется снова при смене темы или вида:

```go
colors := ui.ColorsOf(cx)
core.Text{Content: "Hello", StyleFunc: func() core.Style {
	return core.Style{Color: colors.Text(), FontSize: 15}
}}
```

`ui.ColorsOf(cx)` даёт цветовые роли `ui`, а `ui.TintsOf(cx)` — их полупрозрачные заливки.

## Курсоры

Не трогайте указатель над нажимаемыми элементами: они сохраняют стрелку платформы. `Style.Cursor` — для того, что стрелка не может выразить, например `core.CursorText` или `core.CursorColResize`. `Style.CursorImage` задаёт своё изображение на компьютерах и в вебе.
