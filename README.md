<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/banner/en-dark.webp">
    <img src=".github/banner/en-light.webp" alt="NSGo: native UI on every platform, written in Go" width="100%">
  </picture>
</h1>

<p align="center">
  <strong>English</strong> |
  <a href="docs/readme/README.zh-CN.md">简体中文</a> |
  <a href="docs/readme/README.zh-TW.md">繁體中文</a> |
  <a href="docs/readme/README.ja.md">日本語</a> |
  <a href="docs/readme/README.ko.md">한국어</a> |
  <a href="docs/readme/README.es.md">Español</a> |
  <a href="docs/readme/README.fr.md">Français</a> |
  <a href="docs/readme/README.de.md">Deutsch</a> |
  <a href="docs/readme/README.pt.md">Português</a> |
  <a href="docs/readme/README.ru.md">Русский</a> |
  <a href="docs/readme/README.it.md">Italiano</a> |
  <a href="docs/readme/README.vi.md">Tiếng Việt</a> |
  <a href="docs/readme/README.id.md">Bahasa Indonesia</a> |
  <a href="docs/readme/README.tr.md">Türkçe</a>
</p>

<p align="center">
  <a href="https://github.com/nsgo-dev/nsgo/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/nsgo-dev/nsgo"></a>
  <a href="https://pkg.go.dev/github.com/nsgo-dev/nsgo"><img alt="Go Reference" src="https://pkg.go.dev/badge/github.com/nsgo-dev/nsgo.svg"></a>
  <a href="LICENSE"><img alt="License" src="https://img.shields.io/badge/license-Apache--2.0-blue"></a>
</p>

<p align="center">
  <a href="https://github.com/oneo-me"><img alt="GitHub" src="https://img.shields.io/badge/GitHub-oneo--me-181717?logo=github&logoColor=white"></a>
  <a href="https://oneo.me"><img alt="Blog" src="https://img.shields.io/badge/Blog-oneo.me-0969da"></a>
  <a href="https://x.com/oneo666"><img alt="X" src="https://img.shields.io/badge/X-%40oneo666-000000?logo=x&logoColor=white"></a>
  <a href="https://t.me/nsgo_dev"><img alt="Telegram" src="https://img.shields.io/badge/Telegram-%40nsgo__dev-26a5e4?logo=telegram&logoColor=white"></a>
  <a href="https://github.com/sponsors/oneo-me"><img alt="GitHub Sponsors" src="https://img.shields.io/badge/GitHub%20Sponsors-ea4aaa?logo=githubsponsors&logoColor=white"></a>
</p>

<p align="center">
  A cross-platform native UI engine with a Go backend: app logic, the reactive graph and layout run in Go, and each platform draws with its own native UI.<br>
  It follows the design of <a href="https://nsh.dev">Native Shell (NSH)</a>, for teams that want NSH's model without writing Rust.
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/screens/desktop-en-dark.jpg">
    <img src="docs/assets/screens/desktop-en-light.jpg" alt="The gallery's Stocks demo on macOS" width="75%">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/screens/phone-en-dark.jpg">
    <img src="docs/assets/screens/phone-en-light.jpg" alt="The gallery's component list on a phone" width="21.6%">
  </picture>
</p>

## Highlights

- **Native views.** Text, input methods, scrolling, menus and accessibility are each platform's own, and what one platform has, such as Liquid Glass, the others imitate.
- **Every platform from one Mac.** Go builds every target, with Xcode for iOS, tvOS and watchOS and an NDK only for the x86_64 Android emulator: no Android SDK, JDK, GTK or Windows toolchain.
- **Fine-grained updates.** Components run once and signals update only what reads them, with flexbox and grid layout, CSS-like styles, Tailwind classes, themes and animations on the platform's frame clock.
- **Components.** `base` offers unstyled components from buttons to a million-row `DataTable`, charts, flow diagrams, a code editor, a rich-text editor and a terminal, and `ui` gives them NSGo's look.
- **Platform services.** Navigation, notifications, permissions, pickers, sharing, haptics, in-app purchases, widgets and Live Activities, and on desktops windows, panels, menus, tray icons and global shortcuts.
- **Localized.** YAML message catalogs with CLDR plurals, numbers and dates, and right-to-left layout.
- **Tests that act as users do.** `nsgotest` presses, types and reads what is on screen, headless or on each platform with native input and screenshots.
- **The `nsgo` tool.** Create apps, run them with hot reload and DevTools, and package them for app stores, Flathub and direct downloads with updates.
- **Small and fast.** A counter app packs to about 8 MB on the desktops and starts faster than NSH, MyGo and GPUI in NSGo's benchmarks.

## Platforms

| Platform | Draws with | Status |
| --- | --- | --- |
| macOS | AppKit and Core Text | Runs |
| iOS and App Clips | UIKit and Core Text | Runs in the simulator and on devices; App Clips in the simulator |
| tvOS | UIKit, driven by the remote's focus | Runs in the simulator |
| watchOS | SwiftUI and Core Graphics | Runs in the simulator |
| Android | Android Views | Runs on arm64 devices and x86_64 emulators |
| Windows | Direct2D and DirectWrite | Runs |
| Linux | GTK 4, Pango and Cairo | Runs |
| Web | DOM elements, from WebAssembly | Runs |
| HarmonyOS | ArkUI | Experimental |
| WeChat, QQ, Alipay and Douyin mini programs | Each platform's views | Experimental, within their 2 MB limit |
| WeChat and Douyin mini games | A canvas Go paints its views onto | Experimental |

Apps also embed in iOS, Android, Go desktop and web apps of their own. [ARCHITECTURE.md](ARCHITECTURE.md#platforms) says how each target reaches its system.

## Getting started

With [Go](https://go.dev/dl/) 1.27.4 or later, and Xcode for iOS, tvOS and watchOS, install `nsgo` ([other ways](docs/public/en/getting-started.md#install-nsgo)), then create an app and run it with hot reload:

```sh
brew install nsgo-dev/tap/nsgo
curl -fsSL https://nsgo.dev/install.sh | sh # or, without Homebrew, on macOS and Linux
nsgo init -module example.com/hello hello
cd hello
nsgo dev    # -target web, ios_simulator, tvos_simulator, watchos_simulator, android or miniprogram_wechat to run elsewhere
nsgo doctor # which targets this machine builds and runs, and what the others lack
```

An app is Go components that return elements, with signals updating what reads them:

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

Its tests use the app as a user does, and `nsgo test` runs them headless or, with `-target`, on a platform:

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

To try what is on `main` before it is released, run `go get github.com/nsgo-dev/nsgo@main`.

## Status

NSGo is early, and its API is not stable yet. [Releases](https://github.com/nsgo-dev/nsgo/releases) list what each release changed, and the [roadmap](docs/roadmap.md) what is still missing.

## Documentation

The [docs](https://nsgo.dev/docs/) cover components and state, layout, styles, navigation, a component reference, localization, testing, embedding, building and shipping; the [live demo](https://nsgo.dev/gallery/) runs the gallery in the browser.

Coding agents learn NSGo from its skill, `bunx skills add nsgo-dev/nsgo`, and read the docs as Markdown from [llms.txt](https://nsgo.dev/llms.txt).

For games, [NSGo Game](https://github.com/nsgo-dev/game) builds 2D and 3D games on NSGo in Go, with a scene editor and project templates. Start from one, such as the 2D platformer, or pick another from [its templates](https://github.com/nsgo-dev/game/blob/main/docs/en/templates.md):

```sh
nsgo init platformer2d mygame
```

For apps in TSX, [NSGo TSX](https://github.com/nsgo-dev/nsgo-tsx) writes them as NSH does, with hot updates that keep state, and ships them as signed, sandboxed packages a Go app runs. Start from its template:

```sh
nsgo init -template github.com/nsgo-dev/nsgo-tsx#tsx myapp
```

## Development

```sh
go tool nsgo dev examples/gallery   # run the gallery
go tool nsgo check                  # vet every package
go tool nsgo test                   # every package's tests
```

Run `go tool nsgo check` and `go tool nsgo test` on the commit you push, then fill the `Local CI` block in the pull request template, which `pr-triage.yml` turns into `local-ci-pass`, `local-ci-fail` or `local-ci-skipped`; [Making a change](https://nsgo.dev/docs/contributing/changes/) explains what the block needs.

[Contributing](https://nsgo.dev/docs/contributing/) has the rest of the setup. Read [ARCHITECTURE.md](ARCHITECTURE.md) and [AGENTS.md](AGENTS.md) before changing code, and [CHANGELOG.md](CHANGELOG.md) for what changed since the last release.

## Community

Questions, ideas and what you build with NSGo are welcome in nsgo-dev-community, the Telegram group [@nsgo_dev](https://t.me/nsgo_dev). Report bugs and propose changes in [issues](https://github.com/nsgo-dev/nsgo/issues).

<p align="center">
  <a href="https://t.me/nsgo_dev"><img src="docs/assets/telegram-qr.png" alt="The QR code of the Telegram group @nsgo_dev" width="200"></a>
</p>

## Star History

<p align="center">
  <a href="https://www.starhistory.link/nsgo-dev/nsgo"><picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://www.starhistory.link/nsgo-dev/nsgo.svg?style=default&theme=blue">
    <img src="https://www.starhistory.link/nsgo-dev/nsgo.svg?style=light&theme=blue" alt="Star History Chart" width="100%">
  </picture></a>
</p>

## License

Licensed under the [Apache License, Version 2.0](LICENSE). NSGo is a port of NSH, and [NOTICE](NOTICE) records the attribution that port owes.

Unless you explicitly state otherwise, any contribution intentionally submitted for inclusion in NSGo by you, as defined in the Apache-2.0 license, shall be licensed under Apache-2.0, without any additional terms or conditions.
