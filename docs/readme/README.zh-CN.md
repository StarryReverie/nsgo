<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../../.github/banner/zh-dark.webp">
    <img src="../../.github/banner/zh-light.webp" alt="NSGo：每个平台的原生 UI，用 Go 编写" width="100%">
  </picture>
</h1>

<p align="center">
  <a href="../../README.md">English</a> |
  <strong>简体中文</strong> |
  <a href="README.zh-TW.md">繁體中文</a> |
  <a href="README.ja.md">日本語</a> |
  <a href="README.ko.md">한국어</a> |
  <a href="README.es.md">Español</a> |
  <a href="README.fr.md">Français</a> |
  <a href="README.de.md">Deutsch</a> |
  <a href="README.pt.md">Português</a> |
  <a href="README.ru.md">Русский</a> |
  <a href="README.it.md">Italiano</a> |
  <a href="README.vi.md">Tiếng Việt</a> |
  <a href="README.id.md">Bahasa Indonesia</a> |
  <a href="README.tr.md">Türkçe</a>
</p>

<p align="center">
  <a href="https://github.com/nsgo-dev/nsgo/releases/latest"><img alt="版本" src="https://img.shields.io/github/v/release/nsgo-dev/nsgo"></a>
  <a href="https://pkg.go.dev/github.com/nsgo-dev/nsgo"><img alt="Go 文档" src="https://pkg.go.dev/badge/github.com/nsgo-dev/nsgo.svg"></a>
  <a href="../../LICENSE"><img alt="许可证" src="https://img.shields.io/badge/license-Apache--2.0-blue"></a>
</p>

<p align="center">
  <a href="https://github.com/oneo-me"><img alt="GitHub" src="https://img.shields.io/badge/GitHub-oneo--me-181717?logo=github&logoColor=white"></a>
  <a href="https://oneo.me"><img alt="博客" src="https://img.shields.io/badge/%E5%8D%9A%E5%AE%A2-oneo.me-0969da"></a>
  <a href="https://x.com/oneo666"><img alt="X" src="https://img.shields.io/badge/X-%40oneo666-000000?logo=x&logoColor=white"></a>
  <a href="https://t.me/nsgo_dev"><img alt="Telegram" src="https://img.shields.io/badge/Telegram-%40nsgo__dev-26a5e4?logo=telegram&logoColor=white"></a>
  <a href="https://github.com/sponsors/oneo-me"><img alt="GitHub 赞助" src="https://img.shields.io/badge/GitHub%20%E8%B5%9E%E5%8A%A9-ea4aaa?logo=githubsponsors&logoColor=white"></a>
</p>

<p align="center">
  以 Go 为后端的跨平台原生 UI 引擎：应用逻辑、响应式图和布局在 Go 中运行，各平台使用自己的原生 UI 绘制。<br>
  它参考 <a href="https://nsh.dev">Native Shell（NSH）</a> 的设计，面向想要 NSH 的模型、但不想写 Rust 的团队。
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../../docs/assets/screens/desktop-zh-dark.jpg">
    <img src="../../docs/assets/screens/desktop-zh-light.jpg" alt="macOS 上 gallery 的 Stocks 示例" width="75%">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../../docs/assets/screens/phone-zh-dark.jpg">
    <img src="../../docs/assets/screens/phone-zh-light.jpg" alt="手机上 gallery 的组件列表" width="21.6%">
  </picture>
</p>

## 亮点

- **原生视图。** 文字、输入法、滚动、菜单和无障碍都使用各平台自己的实现；某个平台独有的效果（例如 Liquid Glass），其他平台会模仿。
- **一台 Mac 构建所有平台。** Go 构建所有目标，iOS、tvOS 和 watchOS 另需 Xcode，只有 x86_64 Android 模拟器需要 NDK：不需要 Android SDK、JDK、GTK 或 Windows 工具链。
- **细粒度更新。** 组件只运行一次，signal 只更新读取它的部分；支持 flexbox 与 grid 布局、类 CSS 样式、Tailwind 类名、主题，动画跟随平台的帧时钟。
- **组件。** `base` 提供无样式组件，从按钮到百万行的 `DataTable`、图表、流程图、代码编辑器、富文本编辑器和终端；`ui` 为它们加上 NSGo 的外观。
- **平台服务。** 导航、通知、权限、选择器、分享、触感反馈、应用内购买、小组件和实时活动；桌面上还有窗口、面板、菜单、托盘图标和全局快捷键。
- **本地化。** YAML 消息目录，支持 CLDR 复数规则、数字和日期格式，以及从右到左布局。
- **像用户一样操作的测试。** `nsgotest` 点按、输入并读取屏幕上的内容，可无界面运行，也可在各平台上以原生输入运行并截图。
- **`nsgo` 工具。** 创建应用，以热重载和 DevTools 运行，并打包发布到应用商店、Flathub，或带自动更新的直接下载。
- **小而快。** 一个计数器应用在桌面上打包后约 8 MB，在 NSGo 的基准测试中启动比 NSH、MyGo 和 GPUI 更快。

## 平台

| 平台 | 绘制方式 | 状态 |
| --- | --- | --- |
| macOS | AppKit 和 Core Text | 可用 |
| iOS 及轻 App（App Clip） | UIKit 和 Core Text | 可在模拟器和真机上运行；轻 App 在模拟器上运行 |
| tvOS | UIKit，由遥控器移动焦点 | 可在模拟器上运行 |
| watchOS | SwiftUI 和 Core Graphics | 可在模拟器上运行 |
| Android | Android View | 可在 arm64 真机和 x86_64 模拟器上运行 |
| Windows | Direct2D 和 DirectWrite | 可用 |
| Linux | GTK 4、Pango 和 Cairo | 可用 |
| Web | 由 WebAssembly 驱动的 DOM 元素 | 可用 |
| 鸿蒙 | ArkUI | 试验性 |
| 微信、QQ、支付宝和抖音小程序 | 各平台自己的视图 | 试验性，受小程序 2 MB 包体限制 |
| 微信和抖音小游戏 | Go 绘制视图的画布 | 试验性 |

应用也可嵌入独立的 iOS、Android、Go 桌面和 Web 应用。各目标如何对接系统见 [ARCHITECTURE.md](../../ARCHITECTURE.md#platforms)。

## 快速开始

安装 [Go](https://go.dev/dl/) 1.27.4 或更新版本（构建 iOS、tvOS 和 watchOS 还需 Xcode）和 `nsgo`（[其他安装方式](../../docs/public/zh/getting-started.md#安装-nsgo)）后，创建应用并以热重载方式运行：

```sh
brew install nsgo-dev/tap/nsgo
curl -fsSL https://nsgo.dev/install.sh | sh # 不用 Homebrew 时（macOS 和 Linux）
nsgo init -module example.com/hello hello
cd hello
nsgo dev    # 加 -target web、ios_simulator、tvos_simulator、watchos_simulator、android 或 miniprogram_wechat 在别处运行
nsgo doctor # 列出本机能构建、运行哪些目标，以及其余目标缺什么
```

应用由返回元素的 Go 组件构成，signal 变化时只更新读取它的部分：

```go
package main

import (
	"fmt"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func Root(cx *core.Scope) core.Node {
	count := core.NewSignal(cx, 0)
	return core.View{Style: core.Style{Padding: core.All(24), Gap: 12}, Children: []core.Node{
		core.Text{TestID: "presses", ContentFunc: func() string {
			n := count.Get()
			if n == 1 {
				return "Pressed 1 time"
			}
			return fmt.Sprintf("Pressed %d times", n)
		}},
		ui.Button{Text: "Press me", OnPress: func() { count.Update(func(n int) int { return n + 1 }) }},
	}}
}

func main() { nsgo.Run(Root) }
```

测试像用户一样操作应用，`nsgo test` 可无界面运行它们，加 `-target` 则在指定平台上运行：

```go
func TestPress(t *testing.T) {
	app := nsgotest.Start(t, Root)
	count := func() int {
		t.Helper()
		text := app.Find("id:presses").Text
		var n int
		if _, err := fmt.Sscanf(text, "Pressed %d", &n); err != nil {
			t.Fatalf("reading the count from %q: %v", text, err)
		}
		return n
	}
	before := count()
	app.Press("role:button Press me")
	if after := count(); after != before+1 {
		t.Fatalf("after one press got %d, want %d", after, before+1)
	}
}
```

想在发布前试用 `main` 上的最新代码，运行 `go get github.com/nsgo-dev/nsgo@main`。

## 状态

NSGo 处于早期阶段，API 尚未稳定。每个版本的变更见 [Releases](https://github.com/nsgo-dev/nsgo/releases)，仍缺少的部分见[路线图](../../docs/roadmap.md)。

## 文档

[文档](https://nsgo.dev/zh/docs/)介绍组件与状态、布局、样式、导航、组件参考、本地化、测试、嵌入以及构建与发布；[在线体验](https://nsgo.dev/gallery/)可在浏览器中运行 gallery。

编程智能体可以通过 NSGo 的技能学习它（`bunx skills add nsgo-dev/nsgo`），并从 [llms.txt](https://nsgo.dev/llms.txt) 以 Markdown 阅读文档。

做游戏可以用 [NSGo Game](https://github.com/nsgo-dev/game)，它在 NSGo 上用 Go 开发 2D 和 3D 游戏，带场景编辑器和项目模板。可以从模板开始，例如 2D 平台跳跃，其他模板见[模板列表](https://github.com/nsgo-dev/game/blob/main/docs/zh/templates.md)：

```sh
nsgo init platformer2d mygame
```

用 TSX 写应用可以用 [NSGo TSX](https://github.com/nsgo-dev/nsgo-tsx)，像 NSH 一样写，热更新保留状态，并打包成由 Go 应用运行的、签名且沙盒化的包。可以从它的模板开始：

```sh
nsgo init -template github.com/nsgo-dev/nsgo-tsx#tsx myapp
```

## 开发

```sh
go tool nsgo dev examples/gallery   # 运行 gallery
go tool nsgo check                  # 检查所有包
go tool nsgo test                   # 运行所有包的测试
```

在推送的提交上运行 `go tool nsgo check` 和 `go tool nsgo test`，然后填写 pull request 模板里的 `Local CI` 块；`pr-triage.yml` 会据此打上 `local-ci-pass`、`local-ci-fail` 或 `local-ci-skipped`，[提交改动](https://nsgo.dev/zh/docs/contributing/changes/)说明了块里需要写什么。

其余的开发环境配置见[参与开发](https://nsgo.dev/zh/docs/contributing/)。修改代码前请先阅读 [ARCHITECTURE.md](../../ARCHITECTURE.md) 和 [AGENTS.md](../../AGENTS.md)，上次发布以来的变更见 [CHANGELOG.md](../../CHANGELOG.md)。

## 社区

欢迎到 Telegram 群组 nsgo-dev-community（[@nsgo_dev](https://t.me/nsgo_dev)）提问、交流想法，或分享你用 NSGo 做的东西。Bug 和改动建议请提到 [issues](https://github.com/nsgo-dev/nsgo/issues)。

<p align="center">
  <a href="https://t.me/nsgo_dev"><img src="../../docs/assets/telegram-qr.png" alt="Telegram 群组 @nsgo_dev 的二维码" width="200"></a>
</p>

## Star 历史

<p align="center">
  <a href="https://www.starhistory.link/nsgo-dev/nsgo"><picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://www.starhistory.link/nsgo-dev/nsgo.svg?style=default&theme=blue">
    <img src="https://www.starhistory.link/nsgo-dev/nsgo.svg?style=light&theme=blue" alt="Star 增长曲线" width="100%">
  </picture></a>
</p>

## 许可证

本项目以 [Apache License 2.0](../../LICENSE) 授权。NSGo 是 NSH 的移植，[NOTICE](../../NOTICE) 记录了移植所需的署名。

除非你明确声明，否则你提交给 NSGo 的任何贡献，按 Apache-2.0 许可证的定义，均以 Apache-2.0 授权，不附加任何额外条款或条件。
