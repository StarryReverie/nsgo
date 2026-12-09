---
title: Ambiente di sviluppo
description: Compila NSGo dai sorgenti, esegui la galleria e testa una modifica.
group: Contribuire
order: 110
---

## Requisiti

macOS con Xcode e Go 1.27.4 o successivo compila ogni target. I dispositivi richiedono ciò che elenca l'[installazione](getting-started.md#requisiti); `android_x64` richiede un Android NDK.

```sh
git clone https://github.com/nsgo-dev/nsgo.git
cd nsgo
```

Leggi [ARCHITECTURE.md](https://github.com/nsgo-dev/nsgo/blob/main/ARCHITECTURE.md) e [AGENTS.md](https://github.com/nsgo-dev/nsgo/blob/main/AGENTS.md) prima di modificare il codice.

## La galleria

La galleria mostra ogni elemento, componente e servizio. Eseguila dalla radice del repository:

```sh
go tool nsgo dev examples/gallery                   # nsgo.yaml's dev target, exiting with the app
go tool nsgo dev -target web examples/gallery       # in the browser, serving until interrupted
go tool nsgo dev -target ios_simulator examples/gallery
go tool nsgo dev -target ios examples/gallery       # on the connected iPhone, signed by Xcode
go tool nsgo dev -target android examples/gallery   # on the connected device or emulator, over adb
go tool nsgo build -target all examples/gallery     # every platform's packages in examples/gallery/dist, what to hand out in dist/releases
```

## Verificare e testare

```sh
go tool nsgo check                 # vet every package
go tool nsgo check -target all     # vet every available Go/Xcode target instead
go tool nsgo test -- -timeout=20m  # every package's tests
go tool nsgo test -bench . ./core  # core's benchmarks
(cd benchmark && go run ./runner)  # measure against other frameworks
# capacity curve for NSGo's 600-cell grid, without rebuilding it
(cd benchmark && go run ./runner -frameworks nsgo -cases grid -grid-cols 20 -grid-rows 15 -out /tmp/grid.json)
```

- Passa sempre da `go tool nsgo`, mai direttamente da `go vet` o `go test`.
- Verifica in un solo comando le piattaforme toccate da una modifica: `check -target web,android -jobs 2`. La CI verifica ogni target.
- In questo repository, `check` verifica il formato `gofmt` dei file Go tracciati da Git ed esegue `go fix -diff`. Usa la versione di Go indicata in `go.mod`.
- I test dei backend HarmonyOS e miniprogrammi girano sotto WebAssembly:

```sh
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/harmonyos -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -tags=nsgominigame -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram,nsgominigame -count=1
go tool nsgo test -target harmonyos -run TestHarmonyOSPages -timeout 10m ./examples/gallery
```

## Versioni

NSGo esce su tre canali:

- **Versioni ufficiali (`vX.Y.Z`)**: ogni verifica e test passa su `main` prima del tag. Per app e librerie in produzione.
- **Versioni nightly (`vX.Y.(Z+1)-nightly.YYYYMMDD`)**: create ogni giorno da `main` se è cambiato, come prerelease GitHub con `nsgo` precompilato.
- **Commit di `main`**: `go get github.com/nsgo-dev/nsgo@main` prova subito le modifiche unite. Segnala i problemi con commit e target.

Le release si fanno su richiesta. Per chiederne una per una libreria, collega il lavoro e indica l'ultimo commit di NSGo che le serve.

Un manutentore pubblica in tre passi:

1. Su un branch `chore/release-X.Y.Z`, esegui `go run ./tools/changelog release X.Y.Z`. Versiona il changelog e, se il Java del runtime Android è cambiato, ricompila `classes.dex` e `classes.jar` tramite il [workflow del runtime Android](https://github.com/nsgo-dev/nsgo/blob/main/.github/workflows/android-runtime.yml).
2. Unisci quella pull request.
3. Esegui `gh workflow run release.yml -f version=X.Y.Z`. Mette il tag su `main` solo quando ogni verifica passa, e pubblica le note su [Releases](https://github.com/nsgo-dev/nsgo/releases).

Ogni release allega archivi `nsgo_X.Y.Z_<os>_<arch>` per macOS, Linux e Windows su arm64 e amd64, con `checksums.txt`. Lo script di installazione e il tap Homebrew leggono questi nomi.

## NSH

NSGo usa [Native Shell](https://github.com/longbridge/nsh) come riferimento di design; nessun test ne ha bisogno. Clonalo accanto al repository al suo ultimo tag di release:

```sh
git clone https://github.com/longbridge/nsh.git ../nsh
git -C ../nsh checkout "$(git -C ../nsh describe --tags --abbrev=0)"
```
