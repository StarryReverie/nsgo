---
title: 스타일과 테마
description: 타입이 있는 스타일, Tailwind 클래스, 상태 스타일, 라이트와 다크 테마.
group: 핵심 개념
order: 22
---

## 스타일

`core.Style`은 박스의 레이아웃, 외형, 텍스트를 하나의 Go 값에 담습니다. 설정하지 않은 필드는 설정되지 않은 채로 남으므로 스타일을 겹칠 수 있습니다. `Merge`는 뒤 스타일이 설정한 것만 가져가고, 자식은 텍스트 필드를 상속합니다.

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

- **색**: `core.RGB`, `core.RGBA`, `core.ParseColor`. `core.Transparent`로 지웁니다.
- **모양**: 모서리, 테두리, 윤곽선, 그림자, 그라데이션은 CSS와 같습니다. `BorderCurveContinuous`는 iOS처럼 부드럽게 둥글립니다.
- **효과**: 필터, 마스크, 블렌드 모드, 3D 변환, 트랜지션.
- **배경 효과**: `BackdropFilters`는 뷰 뒤를 흐리게 합니다. `GlassEffect`는 macOS와 iOS 26에서 Liquid Glass를 그리고, 다른 곳에서는 같은 방식으로 흉내 냅니다.
- `core.Zero`는 앞의 스타일이 준 길이를 0으로 만듭니다.

```go
core.View{Style: core.Style{
	CornerRadii: core.Corners{TopLeft: 28, BottomRight: 28},
	BorderCurve: core.BorderCurveContinuous,
	Shadows:     []core.BoxShadow{core.Ring(1, core.RGBA(0x000000, 0.08)), ui.Shadow(0, 8, 24, -6, ui.Black(0.18))},
}}
```

## 상태

`Hover`, `Focus`, `Active`, `Selected`, `Checked`, `Disabled` 등은 그 상태 동안 적용되는 스타일입니다.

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

`Active`는 누름을 따르므로 뷰에 누름 핸들러가 필요합니다. 상태 스타일만으로는 뷰가 눌리거나 포커스를 받지 않습니다.

## 클래스

`Class`는 Tailwind CSS 4 클래스를 Tailwind의 기본 테마와 팔레트로 받습니다. 클래스는 스타일 아래에 합쳐지므로 충돌하면 스타일이 이깁니다.

```go
core.View{Class: "flex items-center gap-3 rounded-xl border border-zinc-200 bg-white p-4 shadow-sm dark:border-zinc-800 dark:bg-zinc-900"}
```

- `ClassFunc`는 시그널을 따릅니다.
- 상태 변형: `hover:`, `checked:`, `group-hover:`, `peer-checked:`, `aria-checked:`, `data-open:`.
- 환경 변형: `dark:`, `rtl:`, `pointer-fine:`, `pointer-coarse:`.
- `[&_svg]:size-4`, `has-[>svg]:px-3` 같은 임의 선택자는 NSGo 요소에 일치합니다.
- 팔레트 역할을 색으로 쓸 수 있습니다: `bg-accent`, `text-text-muted/70`.

## 테마

`core.Theme`은 라이트용과 다크용 팔레트, 모서리 반경, 글꼴을 가집니다. 팔레트 역할에는 `Background`, `Surface`, `Text`, `TextMuted`, `Border`, `Accent`, `Danger` 등이 있습니다.

```go
theme := core.DefaultTheme()
theme.Light.Accent, theme.Dark.Accent = core.RGB(0xbd481b), core.RGB(0xed986e)
theme.Radius = 10
cx.SetTheme(theme)
```

- `cx.SetTheme`은 스코프와 그 아래 전체에 테마를 주므로, 사이드바만 다른 테마를 가질 수 있습니다.
- `core.ParseTheme`은 YAML 테마 파일이나 shadcn/ui 테마의 CSS 변수를 읽습니다.
- `ui.WarmDuskTheme()`은 미리 만든 따뜻한 테마입니다.
- `theme.Dynamic = true`로 하면 기기에 동적 색상이 있을 때 테마가 시스템의 색(Android 12 이상의 Material You)을 쓰고, 배경화면을 바꾸면 그 자리에서 따라갑니다. `cx.Env().DynamicColors()`로 그 Material 3 역할을 읽습니다.
- `theme.Mapped(s)`는 테마의 모든 색을 `core.ColorMap`에 통과시켜, 한 팔레트로 쓴 색을 다른 팔레트로 보여 줍니다. `core.NewAnchorScheme`은 고른 색을 대응하는 색으로 옮기고 나머지는 보간하며, `core.OKLCHScheme`과 `core.HCTScheme`은 명도, 색상, 채도를 옮깁니다. `s.Map(c)`는 색 하나를 변환합니다.
- `cx.SetAppearance`는 라이트나 다크를 강제하고, `core.AppearanceSystem`은 시스템을 따릅니다. `cx.Dark()`로 표시 중인 외형을 압니다.

## 컴포넌트의 색

색은 `StyleFunc` 안에서 읽습니다. 테마나 외형이 바뀌면 다시 실행됩니다.

```go
colors := ui.ColorsOf(cx)
core.Text{Content: "Hello", StyleFunc: func() core.Style {
	return core.Style{Color: colors.Text(), FontSize: 15}
}}
```

`ui.ColorsOf(cx)`는 `ui`의 색 역할을, `ui.TintsOf(cx)`는 그 반투명 채우기를 줍니다.

## 커서

누를 수 있는 요소의 포인터는 바꾸지 말고 플랫폼의 화살표로 두세요. `Style.Cursor`는 `core.CursorText`나 `core.CursorColResize`처럼 화살표로 표현할 수 없는 것을 위한 것입니다. `Style.CursorImage`는 데스크톱과 웹에서 사용자 지정 이미지를 씁니다.
