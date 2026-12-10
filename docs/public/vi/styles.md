---
title: Kiểu dáng và chủ đề
description: Kiểu dáng có kiểu, class Tailwind, kiểu theo trạng thái và chủ đề sáng, tối.
group: Khái niệm cốt lõi
order: 22
---

## Một kiểu dáng

`core.Style` gói bố cục, diện mạo và văn bản của hộp trong một giá trị Go. Trường không đặt vẫn để trống, nên kiểu dáng kết hợp được: `Merge` chỉ lấy những gì kiểu sau đặt, và con thừa kế các trường văn bản.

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

- **Màu**: `core.RGB`, `core.RGBA`, `core.ParseColor`; `core.Transparent` xóa màu.
- **Hình dạng**: bo góc, viền, đường bao, đổ bóng và gradient, như CSS. `BorderCurveContinuous` bo góc như iOS.
- **Hiệu ứng**: bộ lọc, mặt nạ, chế độ hòa trộn, biến đổi 3D và chuyển tiếp.
- **Nền phía sau**: `BackdropFilters` làm mờ những gì sau view. `GlassEffect` vẽ Liquid Glass trên macOS và iOS 26, và bản mô phỏng ở nơi khác.
- `core.Zero` đặt độ dài về không, đè lên kiểu đã đặt giá trị.

```go
core.View{Style: core.Style{
	CornerRadii: core.Corners{TopLeft: 28, BottomRight: 28},
	BorderCurve: core.BorderCurveContinuous,
	Shadows:     []core.BoxShadow{core.Ring(1, core.RGBA(0x000000, 0.08)), ui.Shadow(0, 8, 24, -6, ui.Black(0.18))},
}}
```

## Trạng thái

`Hover`, `Focus`, `Active`, `Selected`, `Checked`, `Disabled` và các trạng thái khác là kiểu dáng áp dụng khi trạng thái còn.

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

`Active` theo lần nhấn, nên view cần trình xử lý nhấn. Chỉ một kiểu trạng thái không làm view nhấn được hay nhận focus được.

## Class

`Class` nhận class Tailwind CSS 4, với chủ đề và bảng màu mặc định của Tailwind. Class được hợp nhất bên dưới style, nên style thắng.

```go
core.View{Class: "flex items-center gap-3 rounded-xl border border-zinc-200 bg-white p-4 shadow-sm dark:border-zinc-800 dark:bg-zinc-900"}
```

- `ClassFunc` theo signal.
- Biến thể trạng thái hoạt động: `hover:`, `checked:`, `group-hover:`, `peer-checked:`, `aria-checked:`, `data-open:`.
- Biến thể môi trường: `dark:`, `rtl:`, `pointer-fine:`, `pointer-coarse:`.
- Selector tùy ý như `[&_svg]:size-4` và `has-[>svg]:px-3` khớp với phần tử NSGo.
- Vai trò trong bảng màu dùng được như màu: `bg-accent`, `text-text-muted/70`.

## Chủ đề

`core.Theme` có một bảng màu sáng và một bảng màu tối, bán kính bo góc và phông chữ. Các vai trò của bảng màu gồm `Background`, `Surface`, `Text`, `TextMuted`, `Border`, `Accent` và `Danger`.

```go
theme := core.DefaultTheme()
theme.Light.Accent, theme.Dark.Accent = core.RGB(0xbd481b), core.RGB(0xed986e)
theme.Radius = 10
cx.SetTheme(theme)
```

- `cx.SetTheme` đặt chủ đề cho một scope và mọi thứ bên dưới, nên thanh bên có thể có chủ đề riêng.
- `core.ParseTheme` đọc tệp chủ đề YAML, hoặc biến CSS của chủ đề shadcn/ui.
- `ui.WarmDuskTheme()` là chủ đề tông ấm có sẵn.
- `theme.Dynamic = true` hiển thị chủ đề bằng màu động của hệ thống khi thiết bị có (Material You trên Android 12 trở lên) và cập nhật tại chỗ khi đổi hình nền; `cx.Env().DynamicColors()` đọc các vai trò Material 3 của chúng.
- `theme.Mapped(s)` cho mọi màu của chủ đề đi qua một `core.ColorMap`, nhờ đó màu viết theo một bảng màu hiển thị theo bảng màu khác: `core.NewAnchorScheme` ánh xạ các màu đã chọn sang màu tương ứng và nội suy phần còn lại, còn `core.OKLCHScheme` và `core.HCTScheme` dịch độ sáng, sắc độ và độ bão hòa. `s.Map(c)` ánh xạ một màu.
- `cx.SetAppearance` ép sáng hoặc tối; `core.AppearanceSystem` theo hệ thống. `cx.Dark()` cho biết đang hiển thị chế độ nào.

## Màu trong thành phần

Đọc màu trong `StyleFunc`, hàm chạy lại khi chủ đề hoặc chế độ hiển thị đổi:

```go
colors := ui.ColorsOf(cx)
core.Text{Content: "Hello", StyleFunc: func() core.Style {
	return core.Style{Color: colors.Text(), FontSize: 15}
}}
```

`ui.ColorsOf(cx)` cho các vai trò màu của `ui`, và `ui.TintsOf(cx)` cho các lớp tô bán trong suốt của chúng.

## Con trỏ

Đừng động vào con trỏ trên các phần tử nhấn được: chúng giữ mũi tên của nền tảng. `Style.Cursor` dành cho những gì mũi tên không diễn tả được, như `core.CursorText` hay `core.CursorColResize`. `Style.CursorImage` nhận ảnh tùy chỉnh trên máy tính và web.
