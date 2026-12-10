---
title: Stiller ve temalar
description: Türlendirilmiş stiller, Tailwind sınıfları, durum stilleri ve açık ile koyu temalar.
group: Temel kavramlar
order: 22
---

## Bir stil

`core.Style`, bir kutunun yerleşimini, görünümünü ve metnini tek bir Go değerinde tutar. Ayarlanmayan alanlar ayarlanmamış kalır, bu yüzden stiller birleştirilebilir: `Merge` yalnızca sonraki stilin ayarladıklarını alır ve çocuklar metin alanlarını devralır.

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

- **Renkler**: `core.RGB`, `core.RGBA`, `core.ParseColor`; `core.Transparent` bir rengi temizler.
- **Şekiller**: CSS'teki gibi köşeler, kenarlıklar, dış çizgiler, gölgeler ve gradyanlar. `BorderCurveContinuous` köşeleri iOS gibi yuvarlar.
- **Efektler**: filtreler, maskeler, karışım modları, 3B dönüşümler ve geçişler.
- **Arka planlar**: `BackdropFilters` bir görünümün arkasındakini bulanıklaştırır. `GlassEffect`, macOS ve iOS 26'da Liquid Glass, başka yerlerde bir taklidini çizer.
- `core.Zero`, uzunluk veren bir stilin üstünde uzunluğu sıfırlar.

```go
core.View{Style: core.Style{
	CornerRadii: core.Corners{TopLeft: 28, BottomRight: 28},
	BorderCurve: core.BorderCurveContinuous,
	Shadows:     []core.BoxShadow{core.Ring(1, core.RGBA(0x000000, 0.08)), ui.Shadow(0, 8, 24, -6, ui.Black(0.18))},
}}
```

## Durumlar

`Hover`, `Focus`, `Active`, `Selected`, `Checked`, `Disabled` ve diğerleri, durum sürdükçe uygulanan stillerdir.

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

`Active` bir basışı izler, bu yüzden görünümün bir basma işleyicisi olmalıdır. Bir durum stili tek başına bir görünümü basılabilir veya odaklanabilir yapmaz.

## Sınıflar

`Class`, Tailwind'in varsayılan teması ve paletiyle Tailwind CSS 4 sınıflarını alır. Sınıf stilin altında birleştirilir, yani stil kazanır.

```go
core.View{Class: "flex items-center gap-3 rounded-xl border border-zinc-200 bg-white p-4 shadow-sm dark:border-zinc-800 dark:bg-zinc-900"}
```

- `ClassFunc` sinyalleri izler.
- Durum varyantları çalışır: `hover:`, `checked:`, `group-hover:`, `peer-checked:`, `aria-checked:`, `data-open:`.
- Ortam varyantları: `dark:`, `rtl:`, `pointer-fine:`, `pointer-coarse:`.
- `[&_svg]:size-4` ve `has-[>svg]:px-3` gibi rastgele seçiciler NSGo öğeleriyle eşleşir.
- Palet rolleri renk olarak kullanılabilir: `bg-accent`, `text-text-muted/70`.

## Temalar

Bir `core.Theme`'in açık ve koyu için birer paleti, bir köşe yarıçapı ve yazı tipleri vardır. Paletin rolleri arasında `Background`, `Surface`, `Text`, `TextMuted`, `Border`, `Accent` ve `Danger` bulunur.

```go
theme := core.DefaultTheme()
theme.Light.Accent, theme.Dark.Accent = core.RGB(0xbd481b), core.RGB(0xed986e)
theme.Radius = 10
cx.SetTheme(theme)
```

- `cx.SetTheme` bir kapsama ve altındaki her şeye tema verir; böylece bir kenar çubuğunun kendi teması olabilir.
- `core.ParseTheme` bir YAML tema dosyasını veya bir shadcn/ui temasının CSS değişkenlerini okur.
- `ui.WarmDuskTheme()` hazır bir sıcak temadır.
- `theme.Dynamic = true`, cihazda dinamik renkler varsa temayı sistemin dinamik renkleriyle (Android 12 ve sonrasında Material You) gösterir ve yeni bir duvar kağıdını yerinde izler; `cx.Env().DynamicColors()` bunların Material 3 rollerini okur.
- `theme.Mapped(s)` bir temanın her rengini bir `core.ColorMap`'den geçirir, böylece bir palette yazılan renkler başka bir palette görünür: `core.NewAnchorScheme` seçilen renkleri karşılıklarına taşır ve gerisini ara değerlerle bulur, `core.OKLCHScheme` ve `core.HCTScheme` ise açıklığı, tonu ve kromayı kaydırır. `s.Map(c)` tek bir rengi dönüştürür.
- `cx.SetAppearance` açık veya koyuyu zorlar; `core.AppearanceSystem` sistemi izler. `cx.Dark()` hangisinin gösterildiğini söyler.

## Bileşenlerde renkler

Renkleri, tema veya görünüm değiştiğinde yeniden çalışan bir `StyleFunc` içinde okuyun:

```go
colors := ui.ColorsOf(cx)
core.Text{Content: "Hello", StyleFunc: func() core.Style {
	return core.Style{Color: colors.Text(), FontSize: 15}
}}
```

`ui.ColorsOf(cx)` `ui`'nin renk rollerini, `ui.TintsOf(cx)` ise yarı saydam dolgularını verir.

## Fare imleçleri

Basılabilir öğelerde işaretçiye dokunmayın: platformun okunu korurlar. `Style.Cursor`, okun anlatamadığı şeyler içindir; örneğin `core.CursorText` veya `core.CursorColResize`. `Style.CursorImage` masaüstü ve web'de özel bir görsel alır.
