---
title: Среда разработки
description: Соберите NSGo из исходников, запустите галерею и протестируйте изменение.
group: Участие в разработке
order: 110
---

## Требования

macOS с Xcode и Go 1.27.4 или новее собирает любую цель. Устройствам нужно то, что перечислено в разделе [Установка](getting-started.md#требования); `android_x64` нужен Android NDK.

```sh
git clone https://github.com/nsgo-dev/nsgo.git
cd nsgo
```

Прочитайте [ARCHITECTURE.md](https://github.com/nsgo-dev/nsgo/blob/main/ARCHITECTURE.md) и [AGENTS.md](https://github.com/nsgo-dev/nsgo/blob/main/AGENTS.md), прежде чем менять код.

## Галерея

Галерея демонстрирует каждый элемент, компонент и сервис. Запускайте её из корня репозитория:

```sh
go tool nsgo dev examples/gallery                   # nsgo.yaml's dev target, exiting with the app
go tool nsgo dev -target web examples/gallery       # in the browser, serving until interrupted
go tool nsgo dev -target ios_simulator examples/gallery
go tool nsgo dev -target ios examples/gallery       # on the connected iPhone, signed by Xcode
go tool nsgo dev -target android examples/gallery   # on the connected device or emulator, over adb
go tool nsgo build -target all examples/gallery     # every platform's packages in examples/gallery/dist, what to hand out in dist/releases
```

## Проверка и тесты

```sh
go tool nsgo check                 # vet every package
go tool nsgo check -target all     # vet every available Go/Xcode target instead
go tool nsgo test -- -timeout=20m  # every package's tests
go tool nsgo test -bench . ./core  # core's benchmarks
(cd benchmark && go run ./runner)  # measure against other frameworks
# capacity curve for NSGo's 600-cell grid, without rebuilding it
(cd benchmark && go run ./runner -frameworks nsgo -cases grid -grid-cols 20 -grid-rows 15 -out /tmp/grid.json)
```

- Всегда используйте `go tool nsgo`, а не `go vet` или `go test` напрямую.
- Проверяйте платформы, которые затрагивает изменение, одной командой: `check -target web,android -jobs 2`. CI проверяет все цели.
- В этом репозитории `check` проверяет форматирование `gofmt` для отслеживаемых Git файлов Go и запускает `go fix -diff`. Используйте версию Go из `go.mod`.
- Тесты бэкендов HarmonyOS и мини-программ работают под WebAssembly:

```sh
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/harmonyos -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -tags=nsgominigame -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram,nsgominigame -count=1
go tool nsgo test -target harmonyos -run TestHarmonyOSPages -timeout 10m ./examples/gallery
```

## Версии

NSGo выходит по трём каналам:

- **Официальные версии (`vX.Y.Z`)**: все проверки и тесты проходят на `main` до присвоения тега. Для рабочих приложений и библиотек.
- **Ночные версии (`vX.Y.(Z+1)-nightly.YYYYMMDD`)**: создаются ежедневно из `main`, если он изменился, как предварительные выпуски GitHub с собранным `nsgo`.
- **Коммиты `main`**: `go get github.com/nsgo-dev/nsgo@main` сразу даёт попробовать слитые изменения. Сообщайте о проблемах с указанием коммита и цели.

Выпуски делаются по запросу. Чтобы попросить выпуск для библиотеки, дайте ссылку на работу и назовите последний нужный ей коммит NSGo.

Сопровождающий выпускает в три шага:

1. В ветке `chore/release-X.Y.Z` запустите `go run ./tools/changelog release X.Y.Z`. Он проставляет версию в changelog и, если менялся Java-код Android-рантайма, пересобирает `classes.dex` и `classes.jar` через [workflow Android-рантайма](https://github.com/nsgo-dev/nsgo/blob/main/.github/workflows/android-runtime.yml).
2. Слейте этот pull request.
3. Запустите `gh workflow run release.yml -f version=X.Y.Z`. Он ставит тег на `main` только после прохождения всех проверок и публикует примечания на странице [Releases](https://github.com/nsgo-dev/nsgo/releases).

К каждому выпуску прикладываются архивы `nsgo_X.Y.Z_<os>_<arch>` для macOS, Linux и Windows на arm64 и amd64, с `checksums.txt`. Скрипт установки и tap Homebrew читают эти имена.

## NSH

NSGo использует [Native Shell](https://github.com/longbridge/nsh) как образец дизайна; ни одному тесту он не нужен. Клонируйте его рядом с репозиторием на последнем теге выпуска:

```sh
git clone https://github.com/longbridge/nsh.git ../nsh
git -C ../nsh checkout "$(git -C ../nsh describe --tags --abbrev=0)"
```
