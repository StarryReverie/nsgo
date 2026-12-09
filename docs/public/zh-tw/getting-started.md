---
title: 環境設定
description: 安裝 nsgo，建立一個應用程式並執行它。
group: 快速開始
order: 10
---

## 環境要求

需要 [Go](https://go.dev/dl/) 1.27.4 或更新版本。除下表所列，每個目標都只需 Mac 上的 Go 就能建置：

| 要做的事 | 還需要 |
| --- | --- |
| 為 iOS、tvOS 或 watchOS 建置 | Xcode |
| 在 iPhone 上執行 | Xcode 的 Accounts 中有 Apple ID，iPhone 已信任這臺 Mac，並開啟開發者模式 |
| 在 Android 上執行 | Android SDK platform-tools 中的 `adb` |
| 為 x86_64 Android 模擬器建置 | Android NDK |
| 在 Linux 上執行 | GTK 4.14 或更新版本、Pango 和 Cairo；網路圖片需要 libsoup 3，網頁檢視需要 WebKitGTK 6.0，音訊和影片需要 GStreamer 外掛 |

Windows 只需要 Go，它也能建置 Windows 和 Web 套件。在 AppArmor 限制使用者名稱空間的 Linux 系統上，[WebKitGTK 需要 bubblewrap 配置](debugging.md#linux-網頁檢視)。

## 安裝 nsgo

```sh
brew install nsgo-dev/tap/nsgo
```

沒有 Homebrew 時，在 macOS 和 Linux 上可以用安裝指令碼，它把命令放進 `~/.local/bin`，或 `$NSGO_INSTALL_DIR`；`NSGO_VERSION=vX.Y.Z` 指定版本：

```sh
curl -fsSL https://nsgo.dev/install.sh | sh
```

在任何系統上（包括 Windows）都可以用 Go 安裝：

```sh
go install github.com/nsgo-dev/nsgo/cmd/nsgo@latest
```

以上方式都安裝最新正式版，`nsgo version` 會列印版本。Nightly 版本和 `main` 提交見[發佈版本](contributing.md#發佈版本)。

在 GitHub Actions 中，[setup-nsgo](https://github.com/nsgo-dev/setup-nsgo) 安裝預先編譯的 `nsgo`，`version: go.mod` 選用模組固定的版本：

```yaml
- uses: nsgo-dev/setup-nsgo@v1
  with:
    version: go.mod
```

## 建立應用程式

```sh
nsgo init -module example.com/hello hello
cd hello
```

`init` 會寫出一個計數器應用程式：

| 檔案 | 內容 |
| --- | --- |
| `app.go` | 應用程式：一個 `Root` 元件，以及呼叫 `nsgo.Run(Root)` 的 `main` |
| `app_test.go` | 一個按下按鈕的測試 |
| `nsgo.yaml` | 應用程式的名稱、id、版本和目標 |
| `go.mod`、`go.sum` | 模組，依賴執行 `init` 的那個 NSGo，並把它作為工具執行 |
| `.gitignore` | 忽略 `nsgo` 寫入的 `.nsgo/` 和 `dist/` |

## 執行應用程式

```sh
nsgo dev
```

`dev` 為這臺機器建置應用程式並開啟它。修改 `app.go` 並儲存，應用程式就會重新建置並重啟。建置失敗時，錯誤會顯示在應用程式上方，並附有複製錯誤和重新建置的按鈕。

用 `-target` 在別處執行：

```sh
nsgo dev -target web                # 在瀏覽器中
nsgo dev -target ios_simulator      # 在 iOS 模擬器中
nsgo dev -target tvos_simulator     # 在 Apple TV 模擬器中
nsgo dev -target watchos_simulator  # 在 Apple Watch 模擬器中
nsgo dev -target android            # 在已連線的裝置或模擬器上
```

`nsgo doctor` 列出每個目標在這臺機器上能否建置、能否執行，以及不能時缺少什麼，例如 Xcode、`adb` 或裝置。裝置、追蹤和效能監視器見[執行與除錯](debugging.md)。

## 使用程式設計智慧體

NSGo 的技能（skill）教 Claude Code、Codex、Cursor 等程式設計智慧體如何編寫、測試和發佈 NSGo 應用程式。在應用程式目錄中新增它，或加上 `-g` 用於所有專案：

```sh
bunx skills add nsgo-dev/nsgo
```

自行閱讀文件的智慧體可以從 <https://nsgo.dev/llms.txt> 開始，它以 Markdown 列出每個頁面；<https://nsgo.dev/llms-full.txt> 包含全部頁面。智慧體還可以[操作執行中的應用程式](debugging.md#智慧體)。

## 下一步

- [待辦事項應用程式](tutorials/todo.md)：狀態、清單和測試，大約十分鐘。
- [筆記應用程式](tutorials/notes.md)：導覽棧和儲存在裝置上的筆記。
- [GitHub 熱門儲存庫](tutorials/repos.md)：從網路載入，帶錯誤和重試。

## 更多建立方式

### 其他模板

```sh
nsgo init -template notes hello                             # 存在裝置上的筆記
nsgo init -template server-todolist hello                   # 自帶伺服器的待辦清單
nsgo init -template tabs hello                              # 帶分頁列的手機應用
nsgo init platformer2d mygame                               # NSGo Game 的遊戲模板
nsgo init -template fetch hello                             # 呼叫網路 API 的搜尋
nsgo init -template github.com/nsgo-dev/nsgo-tsx#tsx hello  # TSX 應用
nsgo init -template desktop hello                           # 帶側邊欄的桌面應用
```

- **`server-todolist`** 帶有基於 [GORM](https://gorm.io) 和 Postgres 的 [gin](https://gin-gonic.com) API，以及由 `nsgo dev` 在應用程式旁邊啟動的 `Dockerfile` 和 `compose.yaml`（[服務](debugging.md#服務)）。不用它們時，`nsgo dev` 在應用程式內部基於 SQLite 執行同一套 API。
- **遊戲模板**是 [NSGo Game](https://github.com/nsgo-dev/game) 中同名的模板。
- **TSX** 應用程式來自 [NSGo TSX](https://github.com/nsgo-dev/nsgo-tsx)。

### 在已有的模組裡

不帶 `-module` 執行 `nsgo init`。它把應用程式寫進當前目錄，把 NSGo 加入 `go.mod`，並用 `go get` 補上模板匯入的模組，不整理其餘部分。這時 `server-todolist` 的伺服器映像檔要從模組根目錄建置。

### 專案的 NSGo

`go.mod` 固定了專案的 NSGo 版本。在專案裡，無論你安裝的是哪個版本，`nsgo` 都會執行這個版本，所以大家建置的結果一致（[模組的 nsgo](extensions.md#模組的-nsgo)）。沒有安裝 `nsgo` 時（比如在 CI 裡），透過 Go 執行：

```sh
go tool nsgo test
```

新增程式庫時用 `nsgo add <模組>` 代替 `go get`：它會先列出變更，並讓 NSGo 保持在正式版本上（[新增程式庫](libraries.md#新增程式庫)）。

### 來自 Go 模組的模板

任何 Go 模組都可以發佈模板：

```sh
nsgo init -template example.com/my-templates@v1.2.0 hello
nsgo init -template 'example.com/my-templates#platformer' hello   # 多個模板中的一個
nsgo init -template example.com/my-templates -list
```

發佈時，把含有 `nsgo.yaml` 和 `main.go` 的起始專案放在模組的 `template/` 裡，多個則放在 `template/<name>/` 下。這兩個檔案和以 `.tmpl` 結尾的檔案是 Go 模板，可以使用 `.Name`、`.ID`、`.Slug` 和 `.Module`。Go 會從模組中去掉巢狀的 `go.mod`，所以要用 `go.mod.tmpl` 提供應用程式的 `go.mod`。
