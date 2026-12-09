---
title: Установка
description: Установите nsgo, создайте приложение и запустите его.
group: Начало работы
order: 10
---

## Требования

Нужен [Go](https://go.dev/dl/) 1.27.4 или новее. Любая цель собирается на Mac одним Go, кроме:

| Чтобы | Нужно ещё |
| --- | --- |
| Собирать для iOS, tvOS или watchOS | Xcode |
| Запускать на iPhone | Apple ID в учётных записях Xcode и iPhone, доверяющий Mac, с включённым режимом разработчика |
| Запускать на Android | `adb` из platform-tools Android SDK |
| Собирать для эмулятора Android x86_64 | Android NDK |
| Запускать на Linux | GTK 4.14 или новее, Pango и Cairo; libsoup 3 для сетевых изображений, WebKitGTK 6.0 для веб-представлений и плагины GStreamer для аудио и видео |

Windows нужен только Go, и он тоже собирает пакеты для Windows и веба. В системах Linux, где AppArmor ограничивает пространства имён пользователей, [WebKitGTK нужен профиль bubblewrap](debugging.md#веб-представления-в-linux).

## Установить nsgo

```sh
brew install nsgo-dev/tap/nsgo
```

Без Homebrew на macOS и Linux скрипт установки кладёт его в `~/.local/bin` или `$NSGO_INSTALL_DIR`; `NSGO_VERSION=vX.Y.Z` выбирает версию:

```sh
curl -fsSL https://nsgo.dev/install.sh | sh
```

На любой системе, включая Windows, его устанавливает Go:

```sh
go install github.com/nsgo-dev/nsgo/cmd/nsgo@latest
```

Каждый способ ставит последнюю версию, которую выводит `nsgo version`. Ночные предварительные версии и коммиты `main` описаны в разделе [Версии](contributing.md#версии).

В GitHub Actions [setup-nsgo](https://github.com/nsgo-dev/setup-nsgo) устанавливает готовый `nsgo`, а `version: go.mod` выбирает релиз, закреплённый в модуле:

```yaml
- uses: nsgo-dev/setup-nsgo@v1
  with:
    version: go.mod
```

## Создать приложение

```sh
nsgo init -module example.com/hello hello
cd hello
```

`init` пишет приложение-счётчик:

| Файл | Что это |
| --- | --- |
| `app.go` | Приложение: компонент `Root` и `main`, который вызывает `nsgo.Run(Root)` |
| `app_test.go` | Тест, нажимающий кнопку |
| `nsgo.yaml` | Имя, id, версия и цели приложения |
| `go.mod`, `go.sum` | Модуль, требующий тот NSGo, что запустил `init`, и запускающий его как инструмент |
| `.gitignore` | Игнорирует `.nsgo/` и `dist/`, которые пишет `nsgo` |

## Запустить

```sh
nsgo dev
```

`dev` собирает приложение для этой машины и открывает его. Измените `app.go` и сохраните: приложение пересоберётся и перезапустится. Ошибка сборки показывается поверх приложения, с кнопками, чтобы скопировать ошибку и собрать снова.

Запустите в другом месте с `-target`:

```sh
nsgo dev -target web                # in the browser
nsgo dev -target ios_simulator      # in the iOS simulator
nsgo dev -target tvos_simulator     # in the Apple TV simulator
nsgo dev -target watchos_simulator  # in the Apple Watch simulator
nsgo dev -target android            # on a connected device or emulator
```

`nsgo doctor` перечисляет все цели, собирает и запускает ли их эта машина и чего не хватает для остальных, например Xcode, `adb` или устройства. Устройства, трассировка и монитор производительности — в разделе [Запуск и отладка](debugging.md).

## С агентом для кода

Навык NSGo учит агентов для кода, таких как Claude Code, Codex и Cursor, писать, тестировать и выпускать приложения NSGo. Добавьте его в папку приложения или с `-g` для всех проектов:

```sh
bunx skills add nsgo-dev/nsgo
```

Агенты, которые читают документацию сами, начинают с <https://nsgo.dev/llms.txt>, где перечислены все страницы в Markdown; <https://nsgo.dev/llms-full.txt> содержит их все. Агент также может [управлять запущенным приложением](debugging.md#агенты).

## Дальше

- [Приложение задач](tutorials/todo.md): состояние, список и тест примерно за десять минут.
- [Приложение заметок](tutorials/notes.md): стек навигации и заметки, хранящиеся на устройстве.
- [Популярные репозитории GitHub](tutorials/repos.md): загрузка из сети с ошибками и повтором.

## Другие способы начать

### Другие шаблоны

```sh
nsgo init -template notes hello                             # notes kept on the device
nsgo init -template server-todolist hello                   # a to-do list with its own server
nsgo init -template tabs hello                              # a phone app with a tab bar
nsgo init platformer2d mygame                               # a game, from NSGo Game
nsgo init -template fetch hello                             # a search over a web API
nsgo init -template github.com/nsgo-dev/nsgo-tsx#tsx hello  # a TSX app
nsgo init -template desktop hello                           # a desktop app with a sidebar
```

- **`server-todolist`** содержит API на [gin](https://gin-gonic.com) поверх [GORM](https://gorm.io) и Postgres, с `Dockerfile` и `compose.yaml`, которые `nsgo dev` запускает рядом с приложением ([сервисы](debugging.md#сервисы)). Без них `nsgo dev` запускает тот же API внутри приложения на SQLite.
- **Игровые шаблоны** — одноимённые шаблоны [NSGo Game](https://github.com/nsgo-dev/game).
- **Приложения TSX** берутся из [NSGo TSX](https://github.com/nsgo-dev/nsgo-tsx).

### В своём модуле

Запустите `nsgo init` без `-module`. Он запишет приложение в текущую папку, добавит NSGo в `go.mod` и через `go get` добавит модули, которые импортирует шаблон, не упорядочивая остальное. В этом случае собирайте образ сервера `server-todolist` из корня модуля.

### NSGo проекта

`go.mod` закрепляет NSGo проекта. Внутри проекта `nsgo` запускает эту версию, какая бы ни была установлена, чтобы все собирали одинаково ([nsgo модуля](extensions.md#nsgo-модуля)). Если ничего не установлено, как в CI, запускайте через Go:

```sh
go tool nsgo test
```

Добавляйте библиотеки через `nsgo add <module>` вместо `go get`: он сначала показывает изменения и держит NSGo на выпущенных версиях ([Добавление библиотек](libraries.md#добавление-библиотек)).

### Шаблоны из модулей Go

Любой модуль Go может публиковать шаблоны:

```sh
nsgo init -template example.com/my-templates@v1.2.0 hello
nsgo init -template 'example.com/my-templates#platformer' hello   # one of several
nsgo init -template example.com/my-templates -list
```

Чтобы опубликовать шаблон, положите стартовый проект с `nsgo.yaml` и `main.go` в `template/` модуля, а несколько — в `template/<name>/`. Файлы с окончанием `.tmpl` и эти два — шаблоны Go, получающие `.Name`, `.ID`, `.Slug` и `.Module`. Поставляйте `go.mod.tmpl` для `go.mod` приложения, так как Go удаляет вложенные `go.mod` из модулей.
