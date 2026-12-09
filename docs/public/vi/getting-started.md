---
title: Cài đặt
description: Cài nsgo, tạo ứng dụng và chạy nó.
group: Bắt đầu
order: 10
---

## Yêu cầu

Bạn cần [Go](https://go.dev/dl/) 1.27.4 trở lên. Mọi target đều build từ máy Mac chỉ với Go, ngoại trừ:

| Để | Cần thêm |
| --- | --- |
| Build cho iOS, tvOS hoặc watchOS | Xcode |
| Chạy trên iPhone | Apple ID trong mục Accounts của Xcode, iPhone tin cậy máy Mac và bật Developer Mode |
| Chạy trên Android | `adb`, từ platform-tools của Android SDK |
| Build cho trình giả lập Android x86_64 | Android NDK |
| Chạy trên Linux | GTK 4.14 trở lên, Pango và Cairo; libsoup 3 cho ảnh từ mạng, WebKitGTK 6.0 cho web view và plug-in GStreamer cho âm thanh và video |

Windows chỉ cần Go, và cũng build được gói Windows và web. Trên hệ thống Linux mà AppArmor hạn chế user namespace, [WebKitGTK cần một profile bubblewrap](debugging.md#web-view-trên-linux).

## Cài nsgo

```sh
brew install nsgo-dev/tap/nsgo
```

Không có Homebrew, trên macOS và Linux, script cài đặt đặt nó vào `~/.local/bin` hoặc `$NSGO_INSTALL_DIR`; `NSGO_VERSION=vX.Y.Z` chọn phiên bản:

```sh
curl -fsSL https://nsgo.dev/install.sh | sh
```

Trên mọi hệ thống, kể cả Windows, Go cài được nó:

```sh
go install github.com/nsgo-dev/nsgo/cmd/nsgo@latest
```

Mỗi cách đều cài bản phát hành mới nhất, và `nsgo version` in ra phiên bản. Bản nightly và commit của `main` có trong [Phiên bản](contributing.md#phiên-bản).

Trong GitHub Actions, [setup-nsgo](https://github.com/nsgo-dev/setup-nsgo) cài `nsgo` dựng sẵn, và `version: go.mod` chọn bản phát hành mà module ghim:

```yaml
- uses: nsgo-dev/setup-nsgo@v1
  with:
    version: go.mod
```

## Tạo ứng dụng

```sh
nsgo init -module example.com/hello hello
cd hello
```

`init` viết một ứng dụng đếm số:

| Tệp | Là gì |
| --- | --- |
| `app.go` | Ứng dụng: thành phần `Root`, và `main` gọi `nsgo.Run(Root)` |
| `app_test.go` | Một bài kiểm thử nhấn nút |
| `nsgo.yaml` | Tên, id, phiên bản và target của ứng dụng |
| `go.mod`, `go.sum` | Module, yêu cầu đúng NSGo đã chạy `init` và chạy nó như một tool |
| `.gitignore` | Bỏ qua `.nsgo/` và `dist/` do `nsgo` ghi |

## Chạy

```sh
nsgo dev
```

`dev` build ứng dụng cho máy này và mở nó. Sửa `app.go` rồi lưu: ứng dụng build lại và khởi động lại. Khi build lỗi, lỗi hiện đè lên ứng dụng, kèm nút sao chép lỗi và build lại.

Chạy ở nơi khác bằng `-target`:

```sh
nsgo dev -target web                # in the browser
nsgo dev -target ios_simulator      # in the iOS simulator
nsgo dev -target tvos_simulator     # in the Apple TV simulator
nsgo dev -target watchos_simulator  # in the Apple Watch simulator
nsgo dev -target android            # on a connected device or emulator
```

`nsgo doctor` liệt kê từng target, máy này có build và chạy được không, và còn thiếu gì cho các target khác, như Xcode, `adb` hay thiết bị. Thiết bị, tracing và trình theo dõi hiệu năng có trong [Chạy và gỡ lỗi](debugging.md).

## Với coding agent

Skill của NSGo dạy các coding agent như Claude Code, Codex và Cursor cách viết, kiểm thử và phát hành ứng dụng NSGo. Thêm nó vào thư mục ứng dụng, hoặc dùng `-g` cho mọi dự án:

```sh
bunx skills add nsgo-dev/nsgo
```

Agent tự đọc tài liệu sẽ bắt đầu từ <https://nsgo.dev/llms.txt>, nơi liệt kê mọi trang dạng Markdown; <https://nsgo.dev/llms-full.txt> chứa tất cả. Agent cũng có thể [điều khiển ứng dụng đang chạy](debugging.md#agent).

## Tiếp theo

- [Ứng dụng việc cần làm](tutorials/todo.md): trạng thái, danh sách và kiểm thử, khoảng mười phút.
- [Ứng dụng ghi chú](tutorials/notes.md): ngăn xếp điều hướng và ghi chú lưu trên thiết bị.
- [Kho GitHub phổ biến](tutorials/repos.md): tải từ mạng, có lỗi và thử lại.

## Những cách bắt đầu khác

### Mẫu khác

```sh
nsgo init -template notes hello                             # notes kept on the device
nsgo init -template server-todolist hello                   # a to-do list with its own server
nsgo init -template tabs hello                              # a phone app with a tab bar
nsgo init platformer2d mygame                               # a game, from NSGo Game
nsgo init -template fetch hello                             # a search over a web API
nsgo init -template github.com/nsgo-dev/nsgo-tsx#tsx hello  # a TSX app
nsgo init -template desktop hello                           # a desktop app with a sidebar
```

- **`server-todolist`** có API [gin](https://gin-gonic.com) trên [GORM](https://gorm.io) và Postgres, kèm `Dockerfile` và `compose.yaml` mà `nsgo dev` khởi động cạnh ứng dụng ([dịch vụ](debugging.md#dịch-vụ)). Không có chúng, `nsgo dev` chạy cùng API ngay trong ứng dụng trên SQLite.
- **Mẫu game** là các mẫu cùng tên của [NSGo Game](https://github.com/nsgo-dev/game).
- **Ứng dụng TSX** đến từ [NSGo TSX](https://github.com/nsgo-dev/nsgo-tsx).

### Trong module của riêng bạn

Chạy `nsgo init` không có `-module`. Nó viết ứng dụng vào thư mục hiện tại, thêm NSGo vào `go.mod`, và dùng `go get` thêm các module mà mẫu import, không dọn phần còn lại. Khi đó, hãy build image server của `server-todolist` từ gốc module.

### NSGo của dự án

`go.mod` ghim NSGo của dự án. Trong dự án, `nsgo` chạy phiên bản đó bất kể bạn cài phiên bản nào, để mọi người build giống nhau ([nsgo của module](extensions.md#nsgo-của-module)). Khi chưa cài gì, như trong CI, hãy chạy qua Go:

```sh
go tool nsgo test
```

Thêm thư viện bằng `nsgo add <module>` thay cho `go get`: nó hiện thay đổi trước và giữ NSGo trên các bản phát hành ([Thêm thư viện](libraries.md#thêm-thư-viện)).

### Mẫu từ module Go

Bất kỳ module Go nào cũng có thể phát hành mẫu:

```sh
nsgo init -template example.com/my-templates@v1.2.0 hello
nsgo init -template 'example.com/my-templates#platformer' hello   # one of several
nsgo init -template example.com/my-templates -list
```

Để phát hành, đặt một dự án khởi đầu chứa `nsgo.yaml` và `main.go` vào `template/` của module, hoặc nhiều dự án trong `template/<name>/`. Các tệp kết thúc bằng `.tmpl`, cùng hai tệp kia, là template Go nhận `.Name`, `.ID`, `.Slug` và `.Module`. Cung cấp `go.mod.tmpl` cho `go.mod` của ứng dụng, vì Go loại bỏ các `go.mod` lồng nhau khỏi module.
