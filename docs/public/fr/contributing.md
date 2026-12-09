---
title: Environnement de développement
description: Compiler NSGo depuis les sources, lancer la galerie et tester un changement.
group: Contribuer
order: 110
---

## Prérequis

macOS avec Xcode et Go 1.27.4 ou plus récent compile chaque cible. Les appareils demandent ce que liste l'[installation](getting-started.md#prérequis) ; `android_x64` demande un NDK Android.

```sh
git clone https://github.com/nsgo-dev/nsgo.git
cd nsgo
```

Lisez [ARCHITECTURE.md](https://github.com/nsgo-dev/nsgo/blob/main/ARCHITECTURE.md) et [AGENTS.md](https://github.com/nsgo-dev/nsgo/blob/main/AGENTS.md) avant de modifier le code.

## La galerie

La galerie montre chaque élément, composant et service. Lancez-la depuis la racine du dépôt :

```sh
go tool nsgo dev examples/gallery                   # nsgo.yaml's dev target, exiting with the app
go tool nsgo dev -target web examples/gallery       # in the browser, serving until interrupted
go tool nsgo dev -target ios_simulator examples/gallery
go tool nsgo dev -target ios examples/gallery       # on the connected iPhone, signed by Xcode
go tool nsgo dev -target android examples/gallery   # on the connected device or emulator, over adb
go tool nsgo build -target all examples/gallery     # every platform's packages in examples/gallery/dist, what to hand out in dist/releases
```

## Vérifier et tester

```sh
go tool nsgo check                 # vet every package
go tool nsgo check -target all     # vet every available Go/Xcode target instead
go tool nsgo test -- -timeout=20m  # every package's tests
go tool nsgo test -bench . ./core  # core's benchmarks
(cd benchmark && go run ./runner)  # measure against other frameworks
# capacity curve for NSGo's 600-cell grid, without rebuilding it
(cd benchmark && go run ./runner -frameworks nsgo -cases grid -grid-cols 20 -grid-rows 15 -out /tmp/grid.json)
```

- Passez toujours par `go tool nsgo`, jamais `go vet` ni `go test` directement.
- Vérifiez en une commande les plateformes qu'un changement touche : `check -target web,android -jobs 2`. La CI vérifie chaque cible.
- Dans ce dépôt, `check` vérifie le format `gofmt` des fichiers Go suivis par Git et exécute `go fix -diff`. Utilisez la version de Go indiquée dans `go.mod`.
- Les tests des backends HarmonyOS et mini-programmes tournent sous WebAssembly :

```sh
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/harmonyos -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -tags=nsgominigame -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram,nsgominigame -count=1
go tool nsgo test -target harmonyos -run TestHarmonyOSPages -timeout 10m ./examples/gallery
```

## Versions

NSGo est publié sur trois canaux :

- **Versions officielles (`vX.Y.Z`)** : toutes les vérifications et tous les tests passent sur `main` avant l'étiquetage. Pour les applications et bibliothèques en production.
- **Versions nightly (`vX.Y.(Z+1)-nightly.YYYYMMDD`)** : publiées chaque jour depuis `main` s'il a changé, en préversions GitHub avec `nsgo` précompilé.
- **Commits de `main`** : `go get github.com/nsgo-dev/nsgo@main` essaie tout de suite les changements fusionnés. Signalez les problèmes avec le commit et la cible.

Les versions sont publiées à la demande. Pour en demander une pour une bibliothèque, liez le travail et nommez le dernier commit de NSGo dont elle a besoin.

Un mainteneur publie en trois étapes :

1. Sur une branche `chore/release-X.Y.Z`, lancez `go run ./tools/changelog release X.Y.Z`. Il versionne le changelog et, si le Java du runtime Android a changé, recompile `classes.dex` et `classes.jar` via le [workflow du runtime Android](https://github.com/nsgo-dev/nsgo/blob/main/.github/workflows/android-runtime.yml).
2. Fusionnez cette pull request.
3. Lancez `gh workflow run release.yml -f version=X.Y.Z`. Il n'étiquette `main` qu'une fois toutes les vérifications passées, et publie les notes sur [Releases](https://github.com/nsgo-dev/nsgo/releases).

Chaque version joint des archives `nsgo_X.Y.Z_<os>_<arch>` pour macOS, Linux et Windows sur arm64 et amd64, avec `checksums.txt`. Le script d'installation et le tap Homebrew lisent ces noms.

## NSH

NSGo lit [Native Shell](https://github.com/longbridge/nsh) comme référence de conception ; aucun test n'en a besoin. Clonez-le à côté du dépôt sur sa dernière version étiquetée :

```sh
git clone https://github.com/longbridge/nsh.git ../nsh
git -C ../nsh checkout "$(git -C ../nsh describe --tags --abbrev=0)"
```
