---
title: Styles et thèmes
description: Styles typés, classes Tailwind, styles d'état, et thèmes clair et sombre.
group: Concepts clés
order: 22
---

## Un style

`core.Style` réunit la mise en page, l'apparence et le texte d'une boîte dans une valeur Go. Les champs non définis le restent, donc les styles se combinent : `Merge` ne prend que ce que fixe le style suivant, et les enfants héritent des champs de texte.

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

- **Couleurs** : `core.RGB`, `core.RGBA`, `core.ParseColor` ; `core.Transparent` en efface une.
- **Formes** : coins, bordures, contours, ombres et dégradés, comme en CSS. `BorderCurveContinuous` arrondit les coins comme iOS.
- **Effets** : filtres, masques, modes de fusion, transformations 3D et transitions.
- **Arrière-plans** : `BackdropFilters` floute ce qui est derrière une vue. `GlassEffect` dessine le Liquid Glass sur macOS et iOS 26, et une imitation ailleurs.
- `core.Zero` remet une longueur à rien par-dessus un style qui en donne une.

```go
core.View{Style: core.Style{
	CornerRadii: core.Corners{TopLeft: 28, BottomRight: 28},
	BorderCurve: core.BorderCurveContinuous,
	Shadows:     []core.BoxShadow{core.Ring(1, core.RGBA(0x000000, 0.08)), ui.Shadow(0, 8, 24, -6, ui.Black(0.18))},
}}
```

## États

`Hover`, `Focus`, `Active`, `Selected`, `Checked`, `Disabled` et d'autres sont des styles qui s'appliquent tant que l'état dure.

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

`Active` suit un appui, donc la vue a besoin d'un gestionnaire d'appui. Un style d'état seul ne rend pas une vue pressable ni focalisable.

## Classes

`Class` prend des classes Tailwind CSS 4, avec le thème et la palette par défaut de Tailwind. Une classe fusionne sous le style, donc le style l'emporte.

```go
core.View{Class: "flex items-center gap-3 rounded-xl border border-zinc-200 bg-white p-4 shadow-sm dark:border-zinc-800 dark:bg-zinc-900"}
```

- `ClassFunc` suit des signaux.
- Les variantes d'état fonctionnent : `hover:`, `checked:`, `group-hover:`, `peer-checked:`, `aria-checked:`, `data-open:`.
- Variantes d'environnement : `dark:`, `rtl:`, `pointer-fine:`, `pointer-coarse:`.
- Les sélecteurs arbitraires comme `[&_svg]:size-4` et `has-[>svg]:px-3` ciblent les éléments NSGo.
- Les rôles de la palette servent de couleurs : `bg-accent`, `text-text-muted/70`.

## Thèmes

Un `core.Theme` a une palette claire et une sombre, un rayon de coin et des polices. Les rôles de la palette incluent `Background`, `Surface`, `Text`, `TextMuted`, `Border`, `Accent` et `Danger`.

```go
theme := core.DefaultTheme()
theme.Light.Accent, theme.Dark.Accent = core.RGB(0xbd481b), core.RGB(0xed986e)
theme.Radius = 10
cx.SetTheme(theme)
```

- `cx.SetTheme` applique un thème à un scope et tout ce qu'il contient, donc une barre latérale peut avoir le sien.
- `core.ParseTheme` lit un fichier de thème YAML, ou les variables CSS d'un thème shadcn/ui.
- `ui.WarmDuskTheme()` est un thème chaud prêt à l'emploi.
- `theme.Dynamic = true` affiche le thème dans les couleurs dynamiques du système là où l'appareil en a (Material You à partir d'Android 12) et suit un nouveau fond d'écran sur place ; `cx.Env().DynamicColors()` lit leurs rôles Material 3.
- `theme.Mapped(s)` fait passer chaque couleur d'un thème par un `core.ColorMap`, pour que des couleurs écrites dans une palette s'affichent dans une autre : `core.NewAnchorScheme` envoie des couleurs choisies sur leurs équivalentes et interpole le reste, `core.OKLCHScheme` et `core.HCTScheme` décalent la luminosité, la teinte et la chroma. `s.Map(c)` transforme une seule couleur.
- `cx.SetAppearance` force le clair ou le sombre ; `core.AppearanceSystem` suit le système. `cx.Dark()` dit lequel s'affiche.

## Couleurs dans les composants

Lisez les couleurs dans un `StyleFunc`, qui se réexécute quand le thème ou l'apparence change :

```go
colors := ui.ColorsOf(cx)
core.Text{Content: "Hello", StyleFunc: func() core.Style {
	return core.Style{Color: colors.Text(), FontSize: 15}
}}
```

`ui.ColorsOf(cx)` donne les rôles de couleur de `ui`, et `ui.TintsOf(cx)` leurs remplissages translucides.

## Curseurs

Laissez le pointeur tranquille sur les éléments pressables : ils gardent la flèche de la plateforme. `Style.Cursor` sert à ce que la flèche ne peut pas dire, comme `core.CursorText` ou `core.CursorColResize`. `Style.CursorImage` prend une image personnalisée sur ordinateur et sur le web.
