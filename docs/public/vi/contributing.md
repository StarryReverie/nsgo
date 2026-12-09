---
title: Môi trường phát triển
description: Build NSGo từ mã nguồn, chạy gallery và kiểm thử thay đổi.
group: Đóng góp
order: 110
---

## Yêu cầu

macOS có Xcode và Go 1.27.4 trở lên build được mọi target. Thiết bị cần những gì [Cài đặt](getting-started.md#yêu-cầu) liệt kê; `android_x64` cần Android NDK.

```sh
git clone https://github.com/nsgo-dev/nsgo.git
cd nsgo
```

Đọc [ARCHITECTURE.md](https://github.com/nsgo-dev/nsgo/blob/main/ARCHITECTURE.md) và [AGENTS.md](https://github.com/nsgo-dev/nsgo/blob/main/AGENTS.md) trước khi sửa mã.

## Gallery

Gallery trình diễn mọi phần tử, thành phần và dịch vụ. Chạy nó từ gốc repository:

```sh
go tool nsgo dev examples/gallery                   # nsgo.yaml's dev target, exiting with the app
go tool nsgo dev -target web examples/gallery       # in the browser, serving until interrupted
go tool nsgo dev -target ios_simulator examples/gallery
go tool nsgo dev -target ios examples/gallery       # on the connected iPhone, signed by Xcode
go tool nsgo dev -target android examples/gallery   # on the connected device or emulator, over adb
go tool nsgo build -target all examples/gallery     # every platform's packages in examples/gallery/dist, what to hand out in dist/releases
```

## Kiểm tra và kiểm thử

```sh
go tool nsgo check                 # vet every package
go tool nsgo check -target all     # vet every available Go/Xcode target instead
go tool nsgo test -- -timeout=20m  # every package's tests
go tool nsgo test -bench . ./core  # core's benchmarks
(cd benchmark && go run ./runner)  # measure against other frameworks
# capacity curve for NSGo's 600-cell grid, without rebuilding it
(cd benchmark && go run ./runner -frameworks nsgo -cases grid -grid-cols 20 -grid-rows 15 -out /tmp/grid.json)
```

- Luôn đi qua `go tool nsgo`, không bao giờ gọi trực tiếp `go vet` hay `go test`.
- Kiểm tra các nền tảng mà thay đổi chạm tới trong một lệnh: `check -target web,android -jobs 2`. CI kiểm tra mọi target.
- Trong kho mã này, `check` kiểm tra định dạng `gofmt` của các tệp Go do Git theo dõi và chạy `go fix -diff`. Hãy dùng phiên bản Go ghi trong `go.mod`.
- Kiểm thử của backend HarmonyOS và mini program chạy dưới WebAssembly:

```sh
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/harmonyos -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -tags=nsgominigame -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram,nsgominigame -count=1
go tool nsgo test -target harmonyos -run TestHarmonyOSPages -timeout 10m ./examples/gallery
```

## Phiên bản

NSGo phát hành trên ba kênh:

- **Phiên bản chính thức (`vX.Y.Z`)**: mọi kiểm tra và kiểm thử đều qua trên `main` trước khi gắn tag. Dành cho ứng dụng và thư viện production.
- **Phiên bản nightly (`vX.Y.(Z+1)-nightly.YYYYMMDD`)**: tạo hằng ngày từ `main` khi có thay đổi, dưới dạng prerelease GitHub kèm `nsgo` dựng sẵn.
- **Commit của `main`**: `go get github.com/nsgo-dev/nsgo@main` dùng thử ngay các thay đổi đã merge. Báo lỗi kèm commit và target.

Bản phát hành được tạo theo yêu cầu. Để xin một bản cho thư viện, hãy liên kết công việc và nêu commit NSGo cuối cùng mà nó cần.

Người bảo trì phát hành theo ba bước:

1. Trên nhánh `chore/release-X.Y.Z`, chạy `go run ./tools/changelog release X.Y.Z`. Nó gắn phiên bản cho changelog và, nếu Java của runtime Android thay đổi, build lại `classes.dex` và `classes.jar` qua [workflow runtime Android](https://github.com/nsgo-dev/nsgo/blob/main/.github/workflows/android-runtime.yml).
2. Merge pull request đó.
3. Chạy `gh workflow run release.yml -f version=X.Y.Z`. Nó chỉ gắn tag cho `main` khi mọi kiểm tra đều qua, và đăng ghi chú lên [Releases](https://github.com/nsgo-dev/nsgo/releases).

Mỗi bản phát hành đính kèm các archive `nsgo_X.Y.Z_<os>_<arch>` cho macOS, Linux và Windows trên arm64 và amd64, cùng `checksums.txt`. Script cài đặt và tap Homebrew đọc các tên này.

## NSH

NSGo dùng [Native Shell](https://github.com/longbridge/nsh) làm tham chiếu thiết kế; không bài kiểm thử nào cần nó. Clone nó cạnh repository, ở tag phát hành mới nhất:

```sh
git clone https://github.com/longbridge/nsh.git ../nsh
git -C ../nsh checkout "$(git -C ../nsh describe --tags --abbrev=0)"
```
