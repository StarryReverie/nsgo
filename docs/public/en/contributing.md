---
title: Development setup
description: Build NSGo from source, run the gallery and test a change.
group: Contributing
order: 110
---

## Requirements

macOS with Xcode and Go 1.27.4 or later builds every target. Devices need what [Setup](getting-started.md#requirements) lists; `android_x64` needs an Android NDK.

```sh
git clone https://github.com/nsgo-dev/nsgo.git
cd nsgo
```

Read [ARCHITECTURE.md](https://github.com/nsgo-dev/nsgo/blob/main/ARCHITECTURE.md) and [AGENTS.md](https://github.com/nsgo-dev/nsgo/blob/main/AGENTS.md) before changing code.

## The gallery

The gallery demos every element, component and service. Run it from the repository's root:

```sh
go tool nsgo dev examples/gallery                   # nsgo.yaml's dev target, exiting with the app
go tool nsgo dev -target web examples/gallery       # in the browser, serving until interrupted
go tool nsgo dev -target ios_simulator examples/gallery
go tool nsgo dev -target ios examples/gallery       # on the connected iPhone, signed by Xcode
go tool nsgo dev -target android examples/gallery   # on the connected device or emulator, over adb
go tool nsgo build -target all examples/gallery     # every platform's packages in examples/gallery/dist, what to hand out in dist/releases
```

## Check and test

```sh
go tool nsgo check                 # vet every package
go tool nsgo check -target all     # vet every available Go/Xcode target instead
go tool nsgo test -- -timeout=20m  # every package's tests
go tool nsgo test -bench . ./core  # core's benchmarks
(cd benchmark && go run ./runner)  # measure against other frameworks
# capacity curve for NSGo's 600-cell grid, without rebuilding it
(cd benchmark && go run ./runner -frameworks nsgo -cases grid -grid-cols 20 -grid-rows 15 -out /tmp/grid.json)
```

- Always go through `go tool nsgo`, never `go vet` or `go test` directly.
- Vet the platforms a change touches in one command: `check -target web,android -jobs 2`. CI vets every target.
- In this checkout, `check` verifies `gofmt` formatting for tracked Go files and runs `go fix -diff`. Use the Go version in `go.mod`.
- The HarmonyOS and mini program backends' tests run under WebAssembly:

```sh
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/harmonyos -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -tags=nsgominigame -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram,nsgominigame -count=1
go tool nsgo test -target harmonyos -run TestHarmonyOSPages -timeout 10m ./examples/gallery
```

## Releases

NSGo ships in three channels:

- **Official versions (`vX.Y.Z`)**: every check and test passes on `main` before tagging. For production apps and libraries.
- **Nightly versions (`vX.Y.(Z+1)-nightly.YYYYMMDD`)**: cut daily from `main` when it changed, as GitHub prereleases with prebuilt `nsgo`.
- **`main` commits**: `go get github.com/nsgo-dev/nsgo@main` tries merged changes at once. Report problems with the commit and target.

Releases are cut on demand. To ask for one for a library, link the work and name the last NSGo commit it needs.

A maintainer releases in three steps:

1. On a `chore/release-X.Y.Z` branch, run `go run ./tools/changelog release X.Y.Z`. It versions the changelog and, if the Android runtime's Java changed, rebuilds `classes.dex` and `classes.jar` through the [Android runtime workflow](https://github.com/nsgo-dev/nsgo/blob/main/.github/workflows/android-runtime.yml).
2. Merge that pull request.
3. Run `gh workflow run release.yml -f version=X.Y.Z`. It tags `main` only once every check passes, and publishes the notes on [Releases](https://github.com/nsgo-dev/nsgo/releases).

Each release attaches `nsgo_X.Y.Z_<os>_<arch>` archives for macOS, Linux and Windows on arm64 and amd64, with `checksums.txt`. The install script and Homebrew tap read these names.

## NSH

NSGo reads [Native Shell](https://github.com/longbridge/nsh) as a design reference; no test needs it. Clone it beside the repository at its latest release tag:

```sh
git clone https://github.com/longbridge/nsh.git ../nsh
git -C ../nsh checkout "$(git -C ../nsh describe --tags --abbrev=0)"
```
