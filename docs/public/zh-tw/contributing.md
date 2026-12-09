---
title: 開發環境
description: 從原始碼建置 NSGo，執行線上體驗應用程式並測試變更。
group: 參與貢獻
order: 110
---

## 環境要求

裝有 Xcode 和 Go 1.27.4 或更新版本的 macOS 能建置每個目標。在裝置上執行需要[環境設定](getting-started.md#環境要求)中列出的內容；`android_x64` 需要 Android NDK。

```sh
git clone https://github.com/nsgo-dev/nsgo.git
cd nsgo
```

修改程式碼前請閱讀 [ARCHITECTURE.md](https://github.com/nsgo-dev/nsgo/blob/main/ARCHITECTURE.md) 和 [AGENTS.md](https://github.com/nsgo-dev/nsgo/blob/main/AGENTS.md)。

## 線上體驗應用程式

線上體驗應用程式（gallery）演示每個元素、元件和服務。在儲存庫根目錄執行：

```sh
go tool nsgo dev examples/gallery                   # nsgo.yaml 的 dev 目標，應用退出後隨之退出
go tool nsgo dev -target web examples/gallery       # 在瀏覽器中執行，直到中斷
go tool nsgo dev -target ios_simulator examples/gallery
go tool nsgo dev -target ios examples/gallery       # 在已連線的 iPhone 上執行，由 Xcode 簽名
go tool nsgo dev -target android examples/gallery   # 在已連線的裝置或模擬器上執行，透過 adb
go tool nsgo build -target all examples/gallery     # 在 examples/gallery/dist 中生成所有平臺的包，交付物在 dist/releases
```

## 檢查與測試

```sh
go tool nsgo check                 # vet every package
go tool nsgo check -target all     # vet every available Go/Xcode target instead
go tool nsgo test -- -timeout=20m  # every package's tests
go tool nsgo test -bench . ./core  # core's benchmarks
(cd benchmark && go run ./runner)  # measure against other frameworks
# capacity curve for NSGo's 600-cell grid, without rebuilding it
(cd benchmark && go run ./runner -frameworks nsgo -cases grid -grid-cols 20 -grid-rows 15 -out /tmp/grid.json)
```

- 始終透過 `go tool nsgo` 執行，不要直接用 `go vet` 或 `go test`。
- 在一條命令中檢查變更涉及的平台：`check -target web,android -jobs 2`。CI 會檢查所有目標。
- 在本儲存庫中，`check` 會檢查 Git 追蹤的 Go 檔案是否符合 `gofmt` 格式，並執行 `go fix -diff`。請使用 `go.mod` 指定的 Go 版本。
- 鴻蒙和小程式後端的測試在 WebAssembly 下執行：

```sh
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/harmonyos -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -tags=nsgominigame -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram,nsgominigame -count=1
go tool nsgo test -target harmonyos -run TestHarmonyOSPages -timeout 10m ./examples/gallery
```

## 發佈版本

NSGo 有三個發佈渠道：

- **正式版本（`vX.Y.Z`）**：在 `main` 上所有檢查和測試透過後才打標籤。適合生產應用程式和程式庫。
- **Nightly 版本（`vX.Y.(Z+1)-nightly.YYYYMMDD`）**：`main` 有變化時每天生成，作為帶預編譯 `nsgo` 的 GitHub 預發佈版本。
- **`main` 提交**：`go get github.com/nsgo-dev/nsgo@main` 可以立即試用已合併的變更。遇到問題請附上提交雜湊和目標報告。

正式版本按需發佈。要為某個程式庫申請發佈，請附上相關工作，並指出它需要的最後一個 NSGo 提交。

維護者分三步發佈：

1. 在 `chore/release-X.Y.Z` 分支上執行 `go run ./tools/changelog release X.Y.Z`。它為更新日誌標上版本；如果 Android 執行時的 Java 有變化，還會透過 [Android 執行時工作流](https://github.com/nsgo-dev/nsgo/blob/main/.github/workflows/android-runtime.yml)重新建置 `classes.dex` 和 `classes.jar`。
2. 合併這個拉取請求。
3. 執行 `gh workflow run release.yml -f version=X.Y.Z`。它只在所有檢查透過後才給 `main` 打標籤，並在 [Releases](https://github.com/nsgo-dev/nsgo/releases) 上發佈更新說明。

每次發佈都附帶 macOS、Linux 和 Windows 上 arm64 與 amd64 的 `nsgo_X.Y.Z_<os>_<arch>` 壓縮套件，以及 `checksums.txt`。安裝指令碼和 Homebrew tap 依賴這些檔名。

## NSH

NSGo 把 [Native Shell](https://github.com/longbridge/nsh) 作為設計參考；測試不依賴它。把它克隆到儲存庫旁，檢出最新的發佈標籤：

```sh
git clone https://github.com/longbridge/nsh.git ../nsh
git -C ../nsh checkout "$(git -C ../nsh describe --tags --abbrev=0)"
```
