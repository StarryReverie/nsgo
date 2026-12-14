---
title: Building
description: Build release packages for every target and find what to hand out.
group: Build and release
order: 80
---

## Build

```sh
nsgo build
```

`build` writes a release package for each target in `nsgo.yaml`'s `build.targets`.

- `-target` picks others; `all` means every target that needs only Go and Xcode.
- Experimental targets: `miniprogram` and [mini programs](mini-programs.md), `minigame` and [mini games](mini-games.md), and `harmonyos` for [HarmonyOS](harmonyos.md). `android_x64` needs an Android NDK.
- `-run` starts the build on this machine, or installs it on the device `-device` picks.

## What to hand out

Everything goes in `dist/releases`:

| In `dist/releases` | What |
| --- | --- |
| `*.dmg`, `*-setup.exe`, `*.deb`, `*.pkg.tar.gz`, `*.AppImage` | [Installers](installers.md) for macOS, Windows and Linux |
| `*.AppImage.zsync` | Delta update controls for AppImageUpdate and compatible launchers |
| `*-ios.ipa`, `*-tvos.ipa`, `*-watchos.ipa`, `*.apk` | The iOS, tvOS, watchOS and Android packages, for the stores or devices |
| `*.pkg`, `*.msix`, `*.aab`, `*.flatpak`, `*.tar.gz` and `flatpak/` | A `store` build's [store packages](stores.md) |
| `install.sh`, `install.ps1` | Scripts installing the app from [GitHub releases](publishing.md#publish-on-github) |
| `appcast-<target>.xml` | The feeds [updating](publishing.md#updates) apps read |
| `homebrew/<name>.rb`, `winget/` | Direct-release [Homebrew cask and winget manifests](publishing.md#channels) |
| `*-web.zip` | The site, to unpack and serve as it is |
| `miniprogram/<platform>/` | Each mini program's project, to upload from its developer tool |
| `minigame/<platform>/` | Each mini game's project, to upload from its developer tool |

Files are named `<name>-<version>-<system>-<arch>`, such as `hello-1.2.0-windows-x64-setup.exe`, each with a `.sha256` beside it. A build of another version empties the folder first.

The web build includes precompressed `.wasm.br` and `.wasm.gz`; see [Publishing on the web](../web.md) for how to serve them.

## Pinned packaging downloads

`nsgo fetch -target linux_x64,macos_arm64,windows_x64` lists the files `build` downloads to package, with their URLs and checksums. For offline CI, put them in a folder and point `NSGO_DOWNLOADS_DIR` at it. This does not cover Go modules or [libraries' native files](../libraries.md#libraries-from-go-packages).

In GitHub Actions, [setup-nsgo](https://github.com/nsgo-dev/setup-nsgo) with `fetch: linux_x64,macos_arm64,windows_x64` downloads them into `NSGO_DOWNLOADS_DIR`, checks their pins and caches them.

## Terminal

`nsgo dev -target tui` runs the app in a terminal, and `nsgo build -target tui_macos_arm64` (or another `tui_` target) builds a console executable. A cell is 8 by 16 points. Text, borders, scrolling, focus and editing work; canvases, images, media and animation do not yet. While `dev` owns the terminal, logs go to `.nsgo/tui.log`. See `examples/tui`.

## License notices

`build` puts `THIRD_PARTY_NOTICES.txt` in the package, with the licenses of everything the app links. `core.ThirdPartyNotices()` returns it, for a credits screen.

An unknown license fails the build and a copyleft one warns. Change the rules, allow a module you reviewed, or append notices for bundled non-Go assets (3D models, textures, fonts, audio) via `licenses.notices`:

```yaml
licenses:
  unknown: error
  copyleft: warn
  allow: [example.org/reviewed-module]
  notices:
    - path: THIRD_PARTY_NOTICES.md
    - name: Fox model
      license: CC-BY-4.0
      author: Example Studio
      source: https://example.com/fox
```

A `path`-only entry appends that project-relative file verbatim; a structured entry takes `name` and `license` with optional `author`, `source`, `text` and `path`. Extra notices are deduplicated, appended after Go module notices on every target, and fail the build if a referenced file is missing or outside the project.

`nsgo licenses` writes the same notices without building, for builds that compile the app with plain `go build` (such as a Nix package). It collects them for `-target` as a release build would (by default the desktop target that `GOOS` and `GOARCH` name, as a plain `go build` there would build), applies the same license policy, and writes the text with `-o FILE` (standard output without `-o`) and/or an overlay with `-overlay DIR`: `DIR/zz_nsgo_notices.go` and `DIR/overlay.json`, so `go build -overlay DIR/overlay.json` links the notices into `core.ThirdPartyNotices()`. The directory must be outside the app package.

Go code copied into the app's module by hand, such as a forked library, is first party unless its directory holds `nsgo-vendor.yaml`. Then the directory and its subpackages get a section of their own, labeled `<import path>, copied from <module> <version>` (with ` via <source>` when `source` is set), and the license policy applies to them as to a dependency; `licenses.allow` takes the directory's import path. `base`, `paths` (module directory to directory relative to the record) and `excluded` record how to sync the copy; nsgo only validates them.

```yaml
version: 1
module: go.mau.fi/gomuks
module_version: v0.0.0-20261213210920-89c56ff8f79c
source: github.com/crychic-dev/gomuks
base: c6e34f5f84242f649fedf32938e448fd2475f94f
paths:
  pkg/hicli: .
  pkg/slidingsync: slidingsync
excluded:
  - pkg/hicli/hitest
```

## Embed in another app

`-embed` packages the app for your own iOS or Android app, as an XCFramework or AAR. See [Embedding](../embedding.md).
