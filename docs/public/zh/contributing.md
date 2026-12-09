---
title: 开发环境
description: 从源码构建 NSGo，运行在线体验应用并测试改动。
group: 参与项目
order: 110
---

## 环境要求

装有 Xcode 和 Go 1.27.4 或更新版本的 macOS 能构建每个目标。在设备上运行需要[环境准备](getting-started.md#环境要求)中列出的内容；`android_x64` 需要 Android NDK。

```sh
git clone https://github.com/nsgo-dev/nsgo.git
cd nsgo
```

修改代码前请阅读 [ARCHITECTURE.md](https://github.com/nsgo-dev/nsgo/blob/main/ARCHITECTURE.md) 和 [AGENTS.md](https://github.com/nsgo-dev/nsgo/blob/main/AGENTS.md)。

## 在线体验应用

在线体验应用（gallery）演示每个元素、组件和服务。在仓库根目录运行：

```sh
go tool nsgo dev examples/gallery                   # nsgo.yaml 的 dev 目标，应用退出后随之退出
go tool nsgo dev -target web examples/gallery       # 在浏览器中运行，直到中断
go tool nsgo dev -target ios_simulator examples/gallery
go tool nsgo dev -target ios examples/gallery       # 在已连接的 iPhone 上运行，由 Xcode 签名
go tool nsgo dev -target android examples/gallery   # 在已连接的设备或模拟器上运行，通过 adb
go tool nsgo build -target all examples/gallery     # 在 examples/gallery/dist 中生成所有平台的包，交付物在 dist/releases
```

## 检查与测试

```sh
go tool nsgo check                 # vet every package
go tool nsgo check -target all     # vet every available Go/Xcode target instead
go tool nsgo test -- -timeout=20m  # every package's tests
go tool nsgo test -bench . ./core  # core's benchmarks
(cd benchmark && go run ./runner)  # measure against other frameworks
# capacity curve for NSGo's 600-cell grid, without rebuilding it
(cd benchmark && go run ./runner -frameworks nsgo -cases grid -grid-cols 20 -grid-rows 15 -out /tmp/grid.json)
```

- 始终通过 `go tool nsgo` 运行，不要直接用 `go vet` 或 `go test`。
- 在一条命令中检查改动涉及的平台：`check -target web,android -jobs 2`。CI 会检查所有目标。
- 在本仓库中，`check` 会检查 Git 跟踪的 Go 文件是否符合 `gofmt` 格式，并运行 `go fix -diff`。请使用 `go.mod` 指定的 Go 版本。
- 鸿蒙和小程序后端的测试在 WebAssembly 下运行：

```sh
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/harmonyos -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -tags=nsgominigame -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram,nsgominigame -count=1
go tool nsgo test -target harmonyos -run TestHarmonyOSPages -timeout 10m ./examples/gallery
```

## 发布版本

NSGo 有三个发布渠道：

- **正式版本（`vX.Y.Z`）**：在 `main` 上所有检查和测试通过后才打标签。适合生产应用和库。
- **Nightly 版本（`vX.Y.(Z+1)-nightly.YYYYMMDD`）**：`main` 有变化时每天生成，作为带预编译 `nsgo` 的 GitHub 预发布版本。
- **`main` 提交**：`go get github.com/nsgo-dev/nsgo@main` 可以立即试用已合并的改动。遇到问题请附上提交哈希和目标报告。

正式版本按需发布。要为某个库申请发布，请附上相关工作，并指出它需要的最后一个 NSGo 提交。

维护者分三步发布：

1. 在 `chore/release-X.Y.Z` 分支上运行 `go run ./tools/changelog release X.Y.Z`。它为更新日志标上版本；如果 Android 运行时的 Java 有变化，还会通过 [Android 运行时工作流](https://github.com/nsgo-dev/nsgo/blob/main/.github/workflows/android-runtime.yml)重新构建 `classes.dex` 和 `classes.jar`。
2. 合并这个拉取请求。
3. 运行 `gh workflow run release.yml -f version=X.Y.Z`。它只在所有检查通过后才给 `main` 打标签，并在 [Releases](https://github.com/nsgo-dev/nsgo/releases) 上发布更新说明。

每次发布都附带 macOS、Linux 和 Windows 上 arm64 与 amd64 的 `nsgo_X.Y.Z_<os>_<arch>` 压缩包，以及 `checksums.txt`。安装脚本和 Homebrew tap 依赖这些文件名。

## NSH

NSGo 把 [Native Shell](https://github.com/longbridge/nsh) 作为设计参考；测试不依赖它。把它克隆到仓库旁，检出最新的发布标签：

```sh
git clone https://github.com/longbridge/nsh.git ../nsh
git -C ../nsh checkout "$(git -C ../nsh describe --tags --abbrev=0)"
```
