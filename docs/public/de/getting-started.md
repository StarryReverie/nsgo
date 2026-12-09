---
title: Einrichtung
description: nsgo installieren, eine App erstellen und starten.
group: Erste Schritte
order: 10
---

## Voraussetzungen

Du brauchst [Go](https://go.dev/dl/) 1.27.4 oder neuer. Jedes Ziel baut auf einem Mac allein mit Go, außer:

| Um | Brauchst du zusätzlich |
| --- | --- |
| Für iOS, tvOS oder watchOS zu bauen | Xcode |
| Auf einem iPhone auszuführen | Eine Apple-ID in den Accounts von Xcode, und das iPhone vertraut dem Mac, mit aktiviertem Entwicklermodus |
| Auf Android auszuführen | `adb` aus den platform-tools des Android-SDK |
| Für den x86_64-Android-Emulator zu bauen | Ein Android-NDK |
| Auf Linux auszuführen | GTK 4.14 oder neuer, Pango und Cairo; libsoup 3 für Netzwerkbilder, WebKitGTK 6.0 für Webansichten und GStreamer-Plug-ins für Audio und Video |

Windows braucht nur Go und baut auch die Windows- und Web-Pakete. Auf Linux-Systemen, auf denen AppArmor User-Namespaces einschränkt, [braucht WebKitGTK ein bubblewrap-Profil](debugging.md#webansichten-unter-linux).

## nsgo installieren

```sh
brew install nsgo-dev/tap/nsgo
```

Ohne Homebrew legt das Installationsskript es unter macOS und Linux in `~/.local/bin` oder `$NSGO_INSTALL_DIR` ab; `NSGO_VERSION=vX.Y.Z` wählt eine Version:

```sh
curl -fsSL https://nsgo.dev/install.sh | sh
```

Auf jedem System, auch Windows, installiert Go es:

```sh
go install github.com/nsgo-dev/nsgo/cmd/nsgo@latest
```

Jeder Weg installiert die neueste Version, die `nsgo version` ausgibt. Nightly-Vorabversionen und `main`-Commits stehen unter [Versionen](contributing.md#versionen).

In GitHub Actions installiert [setup-nsgo](https://github.com/nsgo-dev/setup-nsgo) das vorkompilierte `nsgo`; `version: go.mod` wählt das Release, das das Modul festlegt:

```yaml
- uses: nsgo-dev/setup-nsgo@v1
  with:
    version: go.mod
```

## Eine App erstellen

```sh
nsgo init -module example.com/hello hello
cd hello
```

`init` schreibt eine Zähler-App:

| Datei | Was sie ist |
| --- | --- |
| `app.go` | Die App: eine `Root`-Komponente und `main`, das `nsgo.Run(Root)` aufruft |
| `app_test.go` | Ein Test, der den Button drückt |
| `nsgo.yaml` | Name, ID, Version und Ziele der App |
| `go.mod`, `go.sum` | Das Modul, das das NSGo verlangt, das `init` ausgeführt hat, und es als Tool ausführt |
| `.gitignore` | Ignoriert `.nsgo/` und `dist/`, die `nsgo` schreibt |

## Starten

```sh
nsgo dev
```

`dev` baut die App für diesen Rechner und öffnet sie. Ändere `app.go` und speichere: Die App wird neu gebaut und startet neu. Ein fehlgeschlagener Build erscheint über der App, mit Buttons zum Kopieren des Fehlers und zum erneuten Bauen.

Starte sie anderswo mit `-target`:

```sh
nsgo dev -target web                # in the browser
nsgo dev -target ios_simulator      # in the iOS simulator
nsgo dev -target tvos_simulator     # in the Apple TV simulator
nsgo dev -target watchos_simulator  # in the Apple Watch simulator
nsgo dev -target android            # on a connected device or emulator
```

`nsgo doctor` listet jedes Ziel, ob dieser Rechner es baut und startet, und was für die anderen fehlt, etwa Xcode, `adb` oder ein Gerät. Geräte, Tracing und der Leistungsmonitor stehen unter [Ausführen und Debuggen](debugging.md).

## Mit einem Coding-Agenten

Der Skill von NSGo bringt Coding-Agenten wie Claude Code, Codex und Cursor bei, eine NSGo-App zu schreiben, zu testen und auszuliefern. Füge ihn dem Verzeichnis der App hinzu, oder mit `-g` für alle Projekte:

```sh
bunx skills add nsgo-dev/nsgo
```

Agenten, die die Dokumentation selbst lesen, starten bei <https://nsgo.dev/llms.txt>, das jede Seite als Markdown listet; <https://nsgo.dev/llms-full.txt> enthält alle. Ein Agent kann auch [die laufende App bedienen](debugging.md#agenten).

## Weiter

- [Eine Todo-App](tutorials/todo.md): Zustand, eine Liste und ein Test, in etwa zehn Minuten.
- [Eine Notizen-App](tutorials/notes.md): ein Navigationsstapel und auf dem Gerät gespeicherte Notizen.
- [Beliebte GitHub-Repositorys](tutorials/repos.md): Laden aus dem Netzwerk, mit Fehlern und erneutem Versuch.

## Weitere Wege zum Start

### Andere Vorlagen

```sh
nsgo init -template notes hello                             # notes kept on the device
nsgo init -template server-todolist hello                   # a to-do list with its own server
nsgo init -template tabs hello                              # a phone app with a tab bar
nsgo init platformer2d mygame                               # a game, from NSGo Game
nsgo init -template fetch hello                             # a search over a web API
nsgo init -template github.com/nsgo-dev/nsgo-tsx#tsx hello  # a TSX app
nsgo init -template desktop hello                           # a desktop app with a sidebar
```

- **`server-todolist`** hat eine [gin](https://gin-gonic.com)-API über [GORM](https://gorm.io) und Postgres, mit einem `Dockerfile` und einer `compose.yaml`, die `nsgo dev` neben der App startet ([Dienste](debugging.md#dienste)). Ohne sie führt `nsgo dev` dieselbe API in der App auf SQLite aus.
- **Spielvorlagen** sind die gleichnamigen Vorlagen von [NSGo Game](https://github.com/nsgo-dev/game).
- **TSX**-Apps kommen von [NSGo TSX](https://github.com/nsgo-dev/nsgo-tsx).

### In einem eigenen Modul

Führe `nsgo init` ohne `-module` aus. Es schreibt die App ins aktuelle Verzeichnis, fügt NSGo zu `go.mod` hinzu und ergänzt per `go get` die Module, die die Vorlage importiert, ohne den Rest aufzuräumen. Baue das Server-Image von `server-todolist` dann aus der Wurzel des Moduls.

### Das NSGo des Projekts

`go.mod` legt das NSGo des Projekts fest. Im Projekt führt `nsgo` diese Version aus, egal welche du installiert hast, sodass alle gleich bauen ([Das nsgo des Moduls](extensions.md#das-nsgo-des-moduls)). Ohne Installation, wie in CI, führe es über Go aus:

```sh
go tool nsgo test
```

Füge Bibliotheken mit `nsgo add <module>` statt `go get` hinzu: Es zeigt die Änderung zuerst und hält NSGo auf seinen Releases ([Bibliotheken hinzufügen](libraries.md#bibliotheken-hinzufügen)).

### Vorlagen aus Go-Modulen

Jedes Go-Modul kann Vorlagen veröffentlichen:

```sh
nsgo init -template example.com/my-templates@v1.2.0 hello
nsgo init -template 'example.com/my-templates#platformer' hello   # one of several
nsgo init -template example.com/my-templates -list
```

Zum Veröffentlichen lege ein Startprojekt mit `nsgo.yaml` und `main.go` in `template/` des Moduls, oder mehrere in `template/<name>/`. Dateien mit Endung `.tmpl` und diese beiden sind Go-Templates, die `.Name`, `.ID`, `.Slug` und `.Module` erhalten. Liefere `go.mod.tmpl` für das `go.mod` der App, da Go verschachtelte `go.mod`-Dateien aus Modulen entfernt.
