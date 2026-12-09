---
title: Installazione
description: Installa nsgo, crea un'app ed eseguila.
group: Per iniziare
order: 10
---

## Requisiti

Serve [Go](https://go.dev/dl/) 1.27.4 o successivo. Ogni target si compila da un Mac con il solo Go, tranne:

| Per | Serve anche |
| --- | --- |
| Compilare per iOS, tvOS o watchOS | Xcode |
| Eseguire su un iPhone | Un Apple ID negli Account di Xcode, e l'iPhone che si fida del Mac, con la Modalità sviluppatore attiva |
| Eseguire su Android | `adb`, dai platform-tools dell'Android SDK |
| Compilare per l'emulatore Android x86_64 | Un Android NDK |
| Eseguire su Linux | GTK 4.14 o successivo, Pango e Cairo; libsoup 3 per le immagini di rete, WebKitGTK 6.0 per le viste web e i plug-in GStreamer per audio e video |

Windows richiede solo Go, e compila anche i pacchetti Windows e web. Sui sistemi Linux in cui AppArmor limita i namespace utente, [WebKitGTK richiede un profilo bubblewrap](debugging.md#viste-web-su-linux).

## Installare nsgo

```sh
brew install nsgo-dev/tap/nsgo
```

Senza Homebrew, su macOS e Linux, lo script di installazione lo mette in `~/.local/bin`, o in `$NSGO_INSTALL_DIR`; `NSGO_VERSION=vX.Y.Z` sceglie una versione:

```sh
curl -fsSL https://nsgo.dev/install.sh | sh
```

Su qualsiasi sistema, Windows compreso, lo installa Go:

```sh
go install github.com/nsgo-dev/nsgo/cmd/nsgo@latest
```

Ognuno installa l'ultima versione, che `nsgo version` stampa. Le anteprime nightly e i commit di `main` sono in [Versioni](contributing.md#versioni).

In GitHub Actions, [setup-nsgo](https://github.com/nsgo-dev/setup-nsgo) installa `nsgo` precompilato, e `version: go.mod` sceglie la release fissata dal modulo:

```yaml
- uses: nsgo-dev/setup-nsgo@v1
  with:
    version: go.mod
```

## Creare un'app

```sh
nsgo init -module example.com/hello hello
cd hello
```

`init` scrive un'app contatore:

| File | Cos'è |
| --- | --- |
| `app.go` | L'app: un componente `Root`, e `main`, che chiama `nsgo.Run(Root)` |
| `app_test.go` | Un test che preme il pulsante |
| `nsgo.yaml` | Nome, id, versione e target dell'app |
| `go.mod`, `go.sum` | Il modulo, che richiede il NSGo che ha eseguito `init` e lo esegue come strumento |
| `.gitignore` | Ignora `.nsgo/` e `dist/`, che scrive `nsgo` |

## Eseguirla

```sh
nsgo dev
```

`dev` compila l'app per questa macchina e la apre. Modifica `app.go` e salva: l'app si ricompila e si riavvia. Una compilazione fallita compare sopra l'app, con pulsanti per copiare l'errore e ricompilare.

Eseguila altrove con `-target`:

```sh
nsgo dev -target web                # in the browser
nsgo dev -target ios_simulator      # in the iOS simulator
nsgo dev -target tvos_simulator     # in the Apple TV simulator
nsgo dev -target watchos_simulator  # in the Apple Watch simulator
nsgo dev -target android            # on a connected device or emulator
```

`nsgo doctor` elenca ogni target, se questa macchina lo compila e lo esegue, e cosa manca per gli altri, come Xcode, `adb` o un dispositivo. Dispositivi, tracing e il monitor delle prestazioni sono in [Esecuzione e debug](debugging.md).

## Con un agente di programmazione

La skill di NSGo insegna agli agenti di programmazione, come Claude Code, Codex e Cursor, a scrivere, testare e rilasciare un'app NSGo. Aggiungila alla cartella dell'app, o con `-g` per tutti i progetti:

```sh
bunx skills add nsgo-dev/nsgo
```

Gli agenti che leggono la documentazione da soli partono da <https://nsgo.dev/llms.txt>, che elenca ogni pagina in Markdown; <https://nsgo.dev/llms-full.txt> le contiene tutte. Un agente può anche [guidare l'app in esecuzione](debugging.md#agenti).

## Avanti

- [Un'app di attività](tutorials/todo.md): stato, una lista e un test, in circa dieci minuti.
- [Un'app di note](tutorials/notes.md): una pila di navigazione e note conservate sul dispositivo.
- [Repository GitHub popolari](tutorials/repos.md): caricare dalla rete, con errori e nuovo tentativo.

## Altri modi per iniziare

### Altri modelli

```sh
nsgo init -template notes hello                             # notes kept on the device
nsgo init -template server-todolist hello                   # a to-do list with its own server
nsgo init -template tabs hello                              # a phone app with a tab bar
nsgo init platformer2d mygame                               # a game, from NSGo Game
nsgo init -template fetch hello                             # a search over a web API
nsgo init -template github.com/nsgo-dev/nsgo-tsx#tsx hello  # a TSX app
nsgo init -template desktop hello                           # a desktop app with a sidebar
```

- **`server-todolist`** ha un'API [gin](https://gin-gonic.com) su [GORM](https://gorm.io) e Postgres, con un `Dockerfile` e un `compose.yaml` che `nsgo dev` avvia accanto all'app ([servizi](debugging.md#servizi)). Senza di essi, `nsgo dev` esegue la stessa API dentro l'app su SQLite.
- **I modelli di gioco** sono quelli omonimi di [NSGo Game](https://github.com/nsgo-dev/game).
- **Le app TSX** vengono da [NSGo TSX](https://github.com/nsgo-dev/nsgo-tsx).

### In un tuo modulo

Esegui `nsgo init` senza `-module`. Scrive l'app nella cartella corrente, aggiunge NSGo a `go.mod` e aggiunge con `go get` i moduli che il modello importa, senza riordinare il resto. In questo caso, compila l'immagine del server di `server-todolist` dalla radice del modulo.

### Il NSGo del progetto

`go.mod` fissa il NSGo del progetto. Dentro il progetto, `nsgo` esegue quella versione qualunque sia quella installata, così tutti compilano allo stesso modo ([Il nsgo del modulo](extensions.md#il-nsgo-del-modulo)). Senza nulla installato, come in CI, eseguilo tramite Go:

```sh
go tool nsgo test
```

Aggiungi librerie con `nsgo add <module>` invece di `go get`: mostra prima la modifica e mantiene NSGo sulle versioni rilasciate ([Aggiungere librerie](libraries.md#aggiungere-librerie)).

### Modelli da moduli Go

Qualsiasi modulo Go può pubblicare modelli:

```sh
nsgo init -template example.com/my-templates@v1.2.0 hello
nsgo init -template 'example.com/my-templates#platformer' hello   # one of several
nsgo init -template example.com/my-templates -list
```

Per pubblicarne uno, metti un progetto iniziale con `nsgo.yaml` e `main.go` nella cartella `template/` del modulo, o più progetti in `template/<name>/`. I file che finiscono in `.tmpl`, e quei due, sono template Go che ricevono `.Name`, `.ID`, `.Slug` e `.Module`. Fornisci `go.mod.tmpl` per il `go.mod` dell'app, perché Go rimuove dai moduli i `go.mod` annidati.
