---
title: 环境准备
description: 安装 nsgo，创建一个应用并运行它。
group: 入门
order: 10
---

## 环境要求

需要 [Go](https://go.dev/dl/) 1.27.4 或更新版本。除下表所列，每个目标都只需 Mac 上的 Go 就能构建：

| 要做的事 | 还需要 |
| --- | --- |
| 为 iOS、tvOS 或 watchOS 构建 | Xcode |
| 在 iPhone 上运行 | Xcode 的 Accounts 中有 Apple ID，iPhone 已信任这台 Mac，并开启开发者模式 |
| 在 Android 上运行 | Android SDK platform-tools 中的 `adb` |
| 为 x86_64 Android 模拟器构建 | Android NDK |
| 在 Linux 上运行 | GTK 4.14 或更新版本、Pango 和 Cairo；网络图片需要 libsoup 3，网页视图需要 WebKitGTK 6.0，音频和视频需要 GStreamer 插件 |

Windows 只需要 Go，它也能构建 Windows 和 Web 包。在 AppArmor 限制用户命名空间的 Linux 系统上，[WebKitGTK 需要 bubblewrap 配置](debugging.md#linux-网页视图)。

## 安装 nsgo

```sh
brew install nsgo-dev/tap/nsgo
```

没有 Homebrew 时，在 macOS 和 Linux 上可以用安装脚本，它把命令放进 `~/.local/bin`，或 `$NSGO_INSTALL_DIR`；`NSGO_VERSION=vX.Y.Z` 指定版本：

```sh
curl -fsSL https://nsgo.dev/install.sh | sh
```

在任何系统上（包括 Windows）都可以用 Go 安装：

```sh
go install github.com/nsgo-dev/nsgo/cmd/nsgo@latest
```

以上方式都安装最新正式版，`nsgo version` 会打印版本。Nightly 版本和 `main` 提交见[发布版本](contributing.md#发布版本)。

在 GitHub Actions 中，[setup-nsgo](https://github.com/nsgo-dev/setup-nsgo) 安装预编译的 `nsgo`，`version: go.mod` 选用模块固定的版本：

```yaml
- uses: nsgo-dev/setup-nsgo@v1
  with:
    version: go.mod
```

## 创建应用

```sh
nsgo init -module example.com/hello hello
cd hello
```

`init` 会写出一个计数器应用：

| 文件 | 内容 |
| --- | --- |
| `app.go` | 应用：一个 `Root` 组件，以及调用 `nsgo.Run(Root)` 的 `main` |
| `app_test.go` | 一个按下按钮的测试 |
| `nsgo.yaml` | 应用的名称、id、版本和目标 |
| `go.mod`、`go.sum` | 模块，依赖运行 `init` 的那个 NSGo，并把它作为工具运行 |
| `.gitignore` | 忽略 `nsgo` 写入的 `.nsgo/` 和 `dist/` |

## 运行应用

```sh
nsgo dev
```

`dev` 为这台机器构建应用并打开它。修改 `app.go` 并保存，应用就会重新构建并重启。构建失败时，错误会显示在应用上方，并附有复制错误和重新构建的按钮。

用 `-target` 在别处运行：

```sh
nsgo dev -target web                # 在浏览器中
nsgo dev -target ios_simulator      # 在 iOS 模拟器中
nsgo dev -target tvos_simulator     # 在 Apple TV 模拟器中
nsgo dev -target watchos_simulator  # 在 Apple Watch 模拟器中
nsgo dev -target android            # 在已连接的设备或模拟器上
```

`nsgo doctor` 列出每个目标在这台机器上能否构建、能否运行，以及不能时缺少什么，例如 Xcode、`adb` 或设备。设备、追踪和性能监视器见[运行与调试](debugging.md)。

## 使用编程智能体

NSGo 的技能（skill）教 Claude Code、Codex、Cursor 等编程智能体如何编写、测试和发布 NSGo 应用。在应用目录中添加它，或加上 `-g` 用于所有项目：

```sh
bunx skills add nsgo-dev/nsgo
```

自行阅读文档的智能体可以从 <https://nsgo.dev/llms.txt> 开始，它以 Markdown 列出每个页面；<https://nsgo.dev/llms-full.txt> 包含全部页面。智能体还可以[操作运行中的应用](debugging.md#智能体)。

## 下一步

- [待办应用](tutorials/todo.md)：状态、列表和测试，大约十分钟。
- [笔记应用](tutorials/notes.md)：导航栈和保存在设备上的笔记。
- [GitHub 热门仓库](tutorials/repos.md)：从网络加载，带错误和重试。

## 更多创建方式

### 其他模板

```sh
nsgo init -template notes hello                             # 存在设备上的笔记
nsgo init -template server-todolist hello                   # 自带服务器的待办清单
nsgo init -template tabs hello                              # 带标签栏的手机应用
nsgo init platformer2d mygame                               # NSGo Game 的游戏模板
nsgo init -template fetch hello                             # 调用网络 API 的搜索
nsgo init -template github.com/nsgo-dev/nsgo-tsx#tsx hello  # TSX 应用
nsgo init -template desktop hello                           # 带侧边栏的桌面应用
```

- **`server-todolist`** 带有基于 [GORM](https://gorm.io) 和 Postgres 的 [gin](https://gin-gonic.com) API，以及由 `nsgo dev` 在应用旁边启动的 `Dockerfile` 和 `compose.yaml`（[服务](debugging.md#服务)）。不用它们时，`nsgo dev` 在应用内部基于 SQLite 运行同一套 API。
- **游戏模板**是 [NSGo Game](https://github.com/nsgo-dev/game) 中同名的模板。
- **TSX** 应用来自 [NSGo TSX](https://github.com/nsgo-dev/nsgo-tsx)。

### 在已有的模块里

不带 `-module` 运行 `nsgo init`。它把应用写进当前目录，把 NSGo 加入 `go.mod`，并用 `go get` 补上模板导入的模块，不整理其余部分。这时 `server-todolist` 的服务器镜像要从模块根目录构建。

### 项目的 NSGo

`go.mod` 固定了项目的 NSGo 版本。在项目里，无论你安装的是哪个版本，`nsgo` 都会运行这个版本，所以大家构建的结果一致（[模块的 nsgo](extensions.md#模块的-nsgo)）。没有安装 `nsgo` 时（比如在 CI 里），通过 Go 运行：

```sh
go tool nsgo test
```

添加库时用 `nsgo add <模块>` 代替 `go get`：它会先列出改动，并让 NSGo 保持在正式版本上（[添加库](libraries.md#添加库)）。

### 来自 Go 模块的模板

任何 Go 模块都可以发布模板：

```sh
nsgo init -template example.com/my-templates@v1.2.0 hello
nsgo init -template 'example.com/my-templates#platformer' hello   # 多个模板中的一个
nsgo init -template example.com/my-templates -list
```

发布时，把含有 `nsgo.yaml` 和 `main.go` 的起始项目放在模块的 `template/` 里，多个则放在 `template/<name>/` 下。这两个文件和以 `.tmpl` 结尾的文件是 Go 模板，可以使用 `.Name`、`.ID`、`.Slug` 和 `.Module`。Go 会从模块中去掉嵌套的 `go.mod`，所以要用 `go.mod.tmpl` 提供应用的 `go.mod`。
