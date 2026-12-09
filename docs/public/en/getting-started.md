---
title: Setup
description: Install nsgo, create an app and run it.
group: Get started
order: 10
---

## Requirements

You need [Go](https://go.dev/dl/) 1.27.4 or later. Every target builds from a Mac with Go alone, except:

| To | You also need |
| --- | --- |
| Build for iOS, tvOS or watchOS | Xcode |
| Run on an iPhone | An Apple ID in Xcode's Accounts, and the iPhone trusting the Mac, with Developer Mode on |
| Run on Android | `adb`, from the Android SDK's platform-tools |
| Build for the x86_64 Android emulator | An Android NDK |
| Run on Linux | GTK 4.14 or newer, Pango and Cairo; libsoup 3 for network images, WebKitGTK 6.0 for web views and GStreamer plug-ins for audio and video |

Windows needs Go alone, and also builds the Windows and web packages. On Linux systems with AppArmor user namespace restrictions, [WebKitGTK needs a bubblewrap profile](debugging.md#linux-web-views).

## Install nsgo

```sh
brew install nsgo-dev/tap/nsgo
```

Without Homebrew, on macOS and Linux, the install script puts it in `~/.local/bin`, or `$NSGO_INSTALL_DIR`; `NSGO_VERSION=vX.Y.Z` picks a release:

```sh
curl -fsSL https://nsgo.dev/install.sh | sh
```

On any system, Windows included, Go installs it:

```sh
go install github.com/nsgo-dev/nsgo/cmd/nsgo@latest
```

Each installs the latest release, and `nsgo version` prints it. Nightly prereleases and `main` commits are in [Releases](contributing.md#releases).

In GitHub Actions, [setup-nsgo](https://github.com/nsgo-dev/setup-nsgo) installs the prebuilt `nsgo`, and `version: go.mod` picks the release the module pins:

```yaml
- uses: nsgo-dev/setup-nsgo@v1
  with:
    version: go.mod
```

## Create an app

```sh
nsgo init -module example.com/hello hello
cd hello
```

`init` writes a counter app:

| File | What it is |
| --- | --- |
| `app.go` | The app: a `Root` component, and `main`, which calls `nsgo.Run(Root)` |
| `app_test.go` | A test that presses the button |
| `nsgo.yaml` | The app's name, id, version and targets |
| `go.mod`, `go.sum` | The module, requiring the NSGo that ran `init` and running it as a tool |
| `.gitignore` | Ignores `.nsgo/` and `dist/`, which `nsgo` writes |

## Run it

```sh
nsgo dev
```

`dev` builds the app for this machine and opens it. Change `app.go` and save: the app rebuilds and restarts. A failed build shows over the app, with buttons to copy the error and to build again.

Run it elsewhere with `-target`:

```sh
nsgo dev -target web                # in the browser
nsgo dev -target ios_simulator      # in the iOS simulator
nsgo dev -target tvos_simulator     # in the Apple TV simulator
nsgo dev -target watchos_simulator  # in the Apple Watch simulator
nsgo dev -target android            # on a connected device or emulator
```

`nsgo doctor` lists every target, whether this machine builds and runs it, and what it lacks for the others, such as Xcode, `adb` or a device. Devices, tracing and the performance monitor are in [Running and debugging](debugging.md).

## With a coding agent

NSGo's skill teaches coding agents, such as Claude Code, Codex and Cursor, how to write, test and ship an NSGo app. Add it to the app's directory, or with `-g` for every project:

```sh
bunx skills add nsgo-dev/nsgo
```

Agents that read docs themselves start from <https://nsgo.dev/llms.txt>, which lists every page as Markdown; <https://nsgo.dev/llms-full.txt> holds them all. An agent can also [drive the running app](debugging.md#agents).

## Next

- [A todo app](tutorials/todo.md): state, a list and a test, in about ten minutes.
- [A notes app](tutorials/notes.md): a navigation stack and notes kept on the device.
- [Popular GitHub repositories](tutorials/repos.md): loading from the network, with errors and a retry.

## More ways to start

### Other templates

```sh
nsgo init -template notes hello                             # notes kept on the device
nsgo init -template server-todolist hello                   # a to-do list with its own server
nsgo init -template tabs hello                              # a phone app with a tab bar
nsgo init platformer2d mygame                               # a game, from NSGo Game
nsgo init -template fetch hello                             # a search over a web API
nsgo init -template github.com/nsgo-dev/nsgo-tsx#tsx hello  # a TSX app
nsgo init -template desktop hello                           # a desktop app with a sidebar
```

- **`server-todolist`** has a [gin](https://gin-gonic.com) API over [GORM](https://gorm.io) and Postgres, with a `Dockerfile` and a `compose.yaml` that `nsgo dev` starts beside the app ([services](debugging.md#services)). Without them, `nsgo dev` runs the same API inside the app on SQLite.
- **Game templates** are the [NSGo Game](https://github.com/nsgo-dev/game) templates of that name.
- **TSX** apps are [NSGo TSX](https://github.com/nsgo-dev/nsgo-tsx)'s.

### In a module of your own

Run `nsgo init` without `-module`. It writes the app into the current directory, adds NSGo to `go.mod`, and has `go get` add the modules the template imports, without tidying the rest. Build `server-todolist`'s server image from the module's root then.

### The project's NSGo

`go.mod` pins the project's NSGo. Inside the project, `nsgo` runs that version whatever version you installed, so everyone builds alike ([The module's nsgo](extensions.md#the-modules-nsgo)). With nothing installed, as in CI, run it through Go:

```sh
go tool nsgo test
```

Add libraries with `nsgo add <module>` rather than `go get`: it shows the change first and keeps NSGo on its releases ([Adding libraries](libraries.md#adding-libraries)).

### Templates from Go modules

Any Go module can publish templates:

```sh
nsgo init -template example.com/my-templates@v1.2.0 hello
nsgo init -template 'example.com/my-templates#platformer' hello   # one of several
nsgo init -template example.com/my-templates -list
```

To publish one, put a starter holding `nsgo.yaml` and `main.go` in the module's `template/`, or several in `template/<name>/`. Files ending in `.tmpl`, and those two, are Go templates that receive `.Name`, `.ID`, `.Slug` and `.Module`. Ship `go.mod.tmpl` for the app's `go.mod`, as Go drops nested `go.mod` files from modules.
