---
title: Estilos y temas
description: Estilos tipados, clases de Tailwind, estilos de estado y temas claro y oscuro.
group: Conceptos básicos
order: 22
---

## Un estilo

`core.Style` guarda el diseño, la apariencia y el texto de una caja en un valor de Go. Los campos sin establecer quedan sin establecer, así que los estilos se combinan: `Merge` toma solo lo que establece el estilo posterior, y los hijos heredan los campos de texto.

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

- **Colores**: `core.RGB`, `core.RGBA`, `core.ParseColor`; `core.Transparent` borra uno.
- **Formas**: esquinas, bordes, contornos, sombras y degradados, como en CSS. `BorderCurveContinuous` redondea las esquinas como iOS.
- **Efectos**: filtros, máscaras, modos de fusión, transformaciones 3D y transiciones.
- **Fondos**: `BackdropFilters` desenfoca lo que hay detrás de una vista. `GlassEffect` dibuja Liquid Glass en macOS e iOS 26, y una imitación en otros sitios.
- `core.Zero` pone a cero una longitud que daba un estilo anterior.

```go
core.View{Style: core.Style{
	CornerRadii: core.Corners{TopLeft: 28, BottomRight: 28},
	BorderCurve: core.BorderCurveContinuous,
	Shadows:     []core.BoxShadow{core.Ring(1, core.RGBA(0x000000, 0.08)), ui.Shadow(0, 8, 24, -6, ui.Black(0.18))},
}}
```

## Estados

`Hover`, `Focus`, `Active`, `Selected`, `Checked`, `Disabled` y otros son estilos que se aplican mientras dura el estado.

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

`Active` sigue a una pulsación, así que la vista necesita un manejador de pulsación. Un estilo de estado por sí solo no hace que una vista sea pulsable ni enfocable.

## Clases

`Class` acepta clases de Tailwind CSS 4, con el tema y la paleta por defecto de Tailwind. Una clase se combina por debajo del estilo, así que el estilo gana.

```go
core.View{Class: "flex items-center gap-3 rounded-xl border border-zinc-200 bg-white p-4 shadow-sm dark:border-zinc-800 dark:bg-zinc-900"}
```

- `ClassFunc` sigue a señales.
- Variantes de estado: `hover:`, `checked:`, `group-hover:`, `peer-checked:`, `aria-checked:`, `data-open:`.
- Variantes de entorno: `dark:`, `rtl:`, `pointer-fine:`, `pointer-coarse:`.
- Selectores arbitrarios como `[&_svg]:size-4` y `has-[>svg]:px-3` coinciden con elementos de NSGo.
- Los roles de la paleta sirven como colores: `bg-accent`, `text-text-muted/70`.

## Temas

Un `core.Theme` tiene una paleta para claro y otra para oscuro, un radio de esquina y fuentes. Los roles de la paleta incluyen `Background`, `Surface`, `Text`, `TextMuted`, `Border`, `Accent` y `Danger`.

```go
theme := core.DefaultTheme()
theme.Light.Accent, theme.Dark.Accent = core.RGB(0xbd481b), core.RGB(0xed986e)
theme.Radius = 10
cx.SetTheme(theme)
```

- `cx.SetTheme` da tema a un scope y todo lo de debajo, así una barra lateral puede tener el suyo.
- `core.ParseTheme` lee un archivo de tema YAML o las variables CSS de un tema de shadcn/ui.
- `ui.WarmDuskTheme()` es un tema cálido listo para usar.
- `theme.Dynamic = true` muestra el tema con los colores dinámicos del sistema donde el dispositivo los tiene (Material You en Android 12 y posteriores) y sigue un fondo de pantalla nuevo en su sitio; `cx.Env().DynamicColors()` lee sus roles de Material 3.
- `theme.Mapped(s)` pasa cada color de un tema por un `core.ColorMap`, de modo que los colores escritos en una paleta se muestran en otra: `core.NewAnchorScheme` lleva colores elegidos a sus equivalentes e interpola el resto, y `core.OKLCHScheme` y `core.HCTScheme` desplazan la luminosidad, el tono y el croma. `s.Map(c)` transforma un solo color.
- `cx.SetAppearance` fuerza claro u oscuro; `core.AppearanceSystem` sigue al sistema. `cx.Dark()` dice cuál se muestra.

## Colores en componentes

Lee los colores en un `StyleFunc`, que se vuelve a ejecutar cuando cambia el tema o la apariencia:

```go
colors := ui.ColorsOf(cx)
core.Text{Content: "Hello", StyleFunc: func() core.Style {
	return core.Style{Color: colors.Text(), FontSize: 15}
}}
```

`ui.ColorsOf(cx)` da los roles de color de `ui`, y `ui.TintsOf(cx)` sus rellenos translúcidos.

## Cursores

Deja el puntero en paz en los elementos pulsables: mantienen la flecha de la plataforma. `Style.Cursor` es para lo que la flecha no puede expresar, como `core.CursorText` o `core.CursorColResize`. `Style.CursorImage` usa una imagen propia en escritorio y web.
