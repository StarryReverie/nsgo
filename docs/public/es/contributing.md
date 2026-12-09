---
title: Entorno de desarrollo
description: Compila NSGo desde el código, ejecuta la galería y prueba un cambio.
group: Contribuir
order: 110
---

## Requisitos

macOS con Xcode y Go 1.27.4 o posterior compila todos los objetivos. Los dispositivos necesitan lo que lista [Primeros pasos](getting-started.md#requisitos); `android_x64` necesita un NDK de Android.

```sh
git clone https://github.com/nsgo-dev/nsgo.git
cd nsgo
```

Lee [ARCHITECTURE.md](https://github.com/nsgo-dev/nsgo/blob/main/ARCHITECTURE.md) y [AGENTS.md](https://github.com/nsgo-dev/nsgo/blob/main/AGENTS.md) antes de cambiar código.

## La galería

La galería muestra cada elemento, componente y servicio. Ejecútala desde la raíz del repositorio:

```sh
go tool nsgo dev examples/gallery                   # nsgo.yaml's dev target, exiting with the app
go tool nsgo dev -target web examples/gallery       # in the browser, serving until interrupted
go tool nsgo dev -target ios_simulator examples/gallery
go tool nsgo dev -target ios examples/gallery       # on the connected iPhone, signed by Xcode
go tool nsgo dev -target android examples/gallery   # on the connected device or emulator, over adb
go tool nsgo build -target all examples/gallery     # every platform's packages in examples/gallery/dist, what to hand out in dist/releases
```

## Comprobar y probar

```sh
go tool nsgo check                 # vet every package
go tool nsgo check -target all     # vet every available Go/Xcode target instead
go tool nsgo test -- -timeout=20m  # every package's tests
go tool nsgo test -bench . ./core  # core's benchmarks
(cd benchmark && go run ./runner)  # measure against other frameworks
# capacity curve for NSGo's 600-cell grid, without rebuilding it
(cd benchmark && go run ./runner -frameworks nsgo -cases grid -grid-cols 20 -grid-rows 15 -out /tmp/grid.json)
```

- Usa siempre `go tool nsgo`, nunca `go vet` ni `go test` directamente.
- Comprueba en un solo comando las plataformas que toca un cambio: `check -target web,android -jobs 2`. La CI comprueba todos los objetivos.
- En este repositorio, `check` comprueba el formato `gofmt` de los archivos Go bajo control de Git y ejecuta `go fix -diff`. Usa la versión de Go indicada en `go.mod`.
- Las pruebas de los backends de HarmonyOS y miniprogramas se ejecutan en WebAssembly:

```sh
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/harmonyos -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -tags=nsgominigame -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram,nsgominigame -count=1
go tool nsgo test -target harmonyos -run TestHarmonyOSPages -timeout 10m ./examples/gallery
```

## Versiones

NSGo se publica en tres canales:

- **Versiones oficiales (`vX.Y.Z`)**: todas las comprobaciones y pruebas pasan en `main` antes de etiquetar. Para apps y bibliotecas en producción.
- **Versiones nightly (`vX.Y.(Z+1)-nightly.YYYYMMDD`)**: se cortan a diario desde `main` cuando cambió, como prereleases de GitHub con `nsgo` precompilado.
- **Commits de `main`**: `go get github.com/nsgo-dev/nsgo@main` prueba enseguida los cambios fusionados. Informa de problemas indicando el commit y el objetivo.

Las versiones se publican bajo demanda. Para pedir una para una biblioteca, enlaza el trabajo e indica el último commit de NSGo que necesita.

Un mantenedor publica en tres pasos:

1. En una rama `chore/release-X.Y.Z`, ejecuta `go run ./tools/changelog release X.Y.Z`. Pone versión al changelog y, si cambió el Java del runtime de Android, recompila `classes.dex` y `classes.jar` con el [flujo del runtime de Android](https://github.com/nsgo-dev/nsgo/blob/main/.github/workflows/android-runtime.yml).
2. Fusiona esa pull request.
3. Ejecuta `gh workflow run release.yml -f version=X.Y.Z`. Etiqueta `main` solo cuando pasan todas las comprobaciones y publica las notas en [Releases](https://github.com/nsgo-dev/nsgo/releases).

Cada versión adjunta archivos `nsgo_X.Y.Z_<os>_<arch>` para macOS, Linux y Windows en arm64 y amd64, con `checksums.txt`. El script de instalación y el tap de Homebrew leen estos nombres.

## NSH

NSGo lee [Native Shell](https://github.com/longbridge/nsh) como referencia de diseño; ninguna prueba lo necesita. Clónalo junto al repositorio en su última versión etiquetada:

```sh
git clone https://github.com/longbridge/nsh.git ../nsh
git -C ../nsh checkout "$(git -C ../nsh describe --tags --abbrev=0)"
```
