---
title: Stili e temi
description: Stili tipizzati, classi Tailwind, stili di stato e temi chiaro e scuro.
group: Concetti chiave
order: 22
---

## Uno stile

`core.Style` riunisce layout, aspetto e testo di un riquadro in un valore Go. I campi non impostati restano tali, quindi gli stili si combinano: `Merge` prende solo ciò che imposta lo stile successivo, e i figli ereditano i campi di testo.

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

- **Colori**: `core.RGB`, `core.RGBA`, `core.ParseColor`; `core.Transparent` ne azzera uno.
- **Forme**: angoli, bordi, contorni, ombre e sfumature, come in CSS. `BorderCurveContinuous` arrotonda gli angoli come iOS.
- **Effetti**: filtri, maschere, modalità di fusione, trasformazioni 3D e transizioni.
- **Sfondi**: `BackdropFilters` sfoca ciò che sta dietro una vista. `GlassEffect` disegna il Liquid Glass su macOS e iOS 26, e un'imitazione altrove.
- `core.Zero` azzera una lunghezza sopra uno stile che ne imposta una.

```go
core.View{Style: core.Style{
	CornerRadii: core.Corners{TopLeft: 28, BottomRight: 28},
	BorderCurve: core.BorderCurveContinuous,
	Shadows:     []core.BoxShadow{core.Ring(1, core.RGBA(0x000000, 0.08)), ui.Shadow(0, 8, 24, -6, ui.Black(0.18))},
}}
```

## Stati

`Hover`, `Focus`, `Active`, `Selected`, `Checked`, `Disabled` e altri sono stili che valgono finché dura lo stato.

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

`Active` segue una pressione, quindi la vista ha bisogno di un gestore di pressione. Uno stile di stato da solo non rende una vista premibile né focalizzabile.

## Classi

`Class` accetta classi Tailwind CSS 4, con il tema e la palette predefiniti di Tailwind. Una classe si fonde sotto lo stile, quindi vince lo stile.

```go
core.View{Class: "flex items-center gap-3 rounded-xl border border-zinc-200 bg-white p-4 shadow-sm dark:border-zinc-800 dark:bg-zinc-900"}
```

- `ClassFunc` segue i segnali.
- Le varianti di stato funzionano: `hover:`, `checked:`, `group-hover:`, `peer-checked:`, `aria-checked:`, `data-open:`.
- Varianti di ambiente: `dark:`, `rtl:`, `pointer-fine:`, `pointer-coarse:`.
- Selettori arbitrari come `[&_svg]:size-4` e `has-[>svg]:px-3` corrispondono agli elementi NSGo.
- I ruoli della palette funzionano come colori: `bg-accent`, `text-text-muted/70`.

## Temi

Un `core.Theme` ha una palette chiara e una scura, un raggio degli angoli e dei font. I ruoli della palette includono `Background`, `Surface`, `Text`, `TextMuted`, `Border`, `Accent` e `Danger`.

```go
theme := core.DefaultTheme()
theme.Light.Accent, theme.Dark.Accent = core.RGB(0xbd481b), core.RGB(0xed986e)
theme.Radius = 10
cx.SetTheme(theme)
```

- `cx.SetTheme` applica un tema a uno scope e a tutto ciò che contiene, così una barra laterale può averne uno suo.
- `core.ParseTheme` legge un file di tema YAML, o le variabili CSS di un tema shadcn/ui.
- `ui.WarmDuskTheme()` è un tema caldo pronto all'uso.
- `theme.Dynamic = true` mostra il tema nei colori dinamici del sistema dove il dispositivo li ha (Material You da Android 12) e segue un nuovo sfondo sul posto; `cx.Env().DynamicColors()` ne legge i ruoli Material 3.
- `theme.Mapped(s)` fa passare ogni colore di un tema per un `core.ColorMap`, così i colori scritti in una palette appaiono in un'altra: `core.NewAnchorScheme` porta i colori scelti sui loro corrispondenti e interpola il resto, mentre `core.OKLCHScheme` e `core.HCTScheme` spostano luminosità, tonalità e croma. `s.Map(c)` trasforma un solo colore.
- `cx.SetAppearance` forza chiaro o scuro; `core.AppearanceSystem` segue il sistema. `cx.Dark()` dice quale è attivo.

## Colori nei componenti

Leggi i colori in una `StyleFunc`, che viene rieseguita quando cambiano tema o aspetto:

```go
colors := ui.ColorsOf(cx)
core.Text{Content: "Hello", StyleFunc: func() core.Style {
	return core.Style{Color: colors.Text(), FontSize: 15}
}}
```

`ui.ColorsOf(cx)` dà i ruoli di colore di `ui`, e `ui.TintsOf(cx)` i loro riempimenti traslucidi.

## Cursori

Lascia stare il puntatore sugli elementi premibili: mantengono la freccia della piattaforma. `Style.Cursor` serve per ciò che la freccia non sa dire, come `core.CursorText` o `core.CursorColResize`. `Style.CursorImage` accetta un'immagine personalizzata su desktop e web.
