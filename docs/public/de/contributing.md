---
title: Entwicklungsumgebung
description: NSGo aus dem Quellcode bauen, die Galerie ausführen und eine Änderung testen.
group: Mitwirken
order: 110
---

## Voraussetzungen

macOS mit Xcode und Go 1.27.4 oder neuer baut jedes Ziel. Geräte brauchen, was die [Einrichtung](getting-started.md#voraussetzungen) listet; `android_x64` braucht ein Android-NDK.

```sh
git clone https://github.com/nsgo-dev/nsgo.git
cd nsgo
```

Lies [ARCHITECTURE.md](https://github.com/nsgo-dev/nsgo/blob/main/ARCHITECTURE.md) und [AGENTS.md](https://github.com/nsgo-dev/nsgo/blob/main/AGENTS.md), bevor du Code änderst.

## Die Galerie

Die Galerie zeigt jedes Element, jede Komponente und jeden Dienst. Führe sie aus der Wurzel des Repositorys aus:

```sh
go tool nsgo dev examples/gallery                   # nsgo.yaml's dev target, exiting with the app
go tool nsgo dev -target web examples/gallery       # in the browser, serving until interrupted
go tool nsgo dev -target ios_simulator examples/gallery
go tool nsgo dev -target ios examples/gallery       # on the connected iPhone, signed by Xcode
go tool nsgo dev -target android examples/gallery   # on the connected device or emulator, over adb
go tool nsgo build -target all examples/gallery     # every platform's packages in examples/gallery/dist, what to hand out in dist/releases
```

## Prüfen und testen

```sh
go tool nsgo check                 # vet every package
go tool nsgo check -target all     # vet every available Go/Xcode target instead
go tool nsgo test -- -timeout=20m  # every package's tests
go tool nsgo test -bench . ./core  # core's benchmarks
(cd benchmark && go run ./runner)  # measure against other frameworks
# capacity curve for NSGo's 600-cell grid, without rebuilding it
(cd benchmark && go run ./runner -frameworks nsgo -cases grid -grid-cols 20 -grid-rows 15 -out /tmp/grid.json)
```

- Geh immer über `go tool nsgo`, nie direkt über `go vet` oder `go test`.
- Prüfe die Plattformen, die eine Änderung berührt, in einem Befehl: `check -target web,android -jobs 2`. CI prüft jedes Ziel.
- In diesem Git-Checkout prüft `check` die von Git erfassten Go-Dateien mit `gofmt` und führt `go fix -diff` aus. Verwende die in `go.mod` angegebene Go-Version.
- Die Tests der Backends für HarmonyOS und Miniprogramme laufen unter WebAssembly:

```sh
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/harmonyos -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -tags=nsgominigame -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram,nsgominigame -count=1
go tool nsgo test -target harmonyos -run TestHarmonyOSPages -timeout 10m ./examples/gallery
```

## Versionen

NSGo erscheint in drei Kanälen:

- **Offizielle Versionen (`vX.Y.Z`)**: Alle Prüfungen und Tests bestehen auf `main`, bevor getaggt wird. Für Produktions-Apps und Bibliotheken.
- **Nightly-Versionen (`vX.Y.(Z+1)-nightly.YYYYMMDD`)**: täglich aus `main` erstellt, wenn es sich geändert hat, als GitHub-Vorabversionen mit vorgebautem `nsgo`.
- **`main`-Commits**: `go get github.com/nsgo-dev/nsgo@main` probiert zusammengeführte Änderungen sofort aus. Melde Probleme mit Commit und Ziel.

Releases werden nach Bedarf erstellt. Um eines für eine Bibliothek anzufragen, verlinke die Arbeit und nenne den letzten NSGo-Commit, den sie braucht.

Ein Maintainer veröffentlicht in drei Schritten:

1. Auf einem Branch `chore/release-X.Y.Z` führe `go run ./tools/changelog release X.Y.Z` aus. Es versioniert das Changelog und baut, wenn sich das Java der Android-Laufzeit geändert hat, `classes.dex` und `classes.jar` über den [Workflow der Android-Laufzeit](https://github.com/nsgo-dev/nsgo/blob/main/.github/workflows/android-runtime.yml) neu.
2. Führe diesen Pull Request zusammen.
3. Führe `gh workflow run release.yml -f version=X.Y.Z` aus. Es taggt `main` erst, wenn jede Prüfung besteht, und veröffentlicht die Hinweise unter [Releases](https://github.com/nsgo-dev/nsgo/releases).

Jedes Release hängt Archive `nsgo_X.Y.Z_<os>_<arch>` für macOS, Linux und Windows auf arm64 und amd64 an, mit `checksums.txt`. Das Installationsskript und der Homebrew-Tap lesen diese Namen.

## NSH

NSGo liest [Native Shell](https://github.com/longbridge/nsh) als Design-Referenz; kein Test braucht es. Klone es neben das Repository, auf sein neuestes Release-Tag:

```sh
git clone https://github.com/longbridge/nsh.git ../nsh
git -C ../nsh checkout "$(git -C ../nsh describe --tags --abbrev=0)"
```
