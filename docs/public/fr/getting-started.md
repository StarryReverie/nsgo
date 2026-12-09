---
title: Installation
description: Installer nsgo, créer une application et la lancer.
group: Démarrer
order: 10
---

## Prérequis

Il vous faut [Go](https://go.dev/dl/) 1.27.4 ou plus récent. Chaque cible se compile depuis un Mac avec Go seul, sauf :

| Pour | Il faut aussi |
| --- | --- |
| Compiler pour iOS, tvOS ou watchOS | Xcode |
| Lancer sur un iPhone | Un identifiant Apple dans les comptes de Xcode, et l'iPhone faisant confiance au Mac, avec le mode développeur activé |
| Lancer sur Android | `adb`, des platform-tools du SDK Android |
| Compiler pour l'émulateur Android x86_64 | Un NDK Android |
| Lancer sur Linux | GTK 4.14 ou plus récent, Pango et Cairo ; libsoup 3 pour les images réseau, WebKitGTK 6.0 pour les vues web et les plug-ins GStreamer pour l'audio et la vidéo |

Windows n'a besoin que de Go, et compile aussi les paquets Windows et web. Sur les systèmes Linux où AppArmor restreint les espaces de noms utilisateur, [WebKitGTK a besoin d'un profil bubblewrap](debugging.md#vues-web-sous-linux).

## Installer nsgo

```sh
brew install nsgo-dev/tap/nsgo
```

Sans Homebrew, sur macOS et Linux, le script d'installation le place dans `~/.local/bin`, ou `$NSGO_INSTALL_DIR` ; `NSGO_VERSION=vX.Y.Z` choisit une version :

```sh
curl -fsSL https://nsgo.dev/install.sh | sh
```

Sur tout système, Windows compris, Go l'installe :

```sh
go install github.com/nsgo-dev/nsgo/cmd/nsgo@latest
```

Chacun installe la dernière version, que `nsgo version` affiche. Les préversions nightly et les commits de `main` sont dans [Versions](contributing.md#versions).

Dans GitHub Actions, [setup-nsgo](https://github.com/nsgo-dev/setup-nsgo) installe le `nsgo` précompilé, et `version: go.mod` choisit la version que le module épingle :

```yaml
- uses: nsgo-dev/setup-nsgo@v1
  with:
    version: go.mod
```

## Créer une application

```sh
nsgo init -module example.com/hello hello
cd hello
```

`init` écrit une application compteur :

| Fichier | Ce que c'est |
| --- | --- |
| `app.go` | L'application : un composant `Root`, et `main`, qui appelle `nsgo.Run(Root)` |
| `app_test.go` | Un test qui appuie sur le bouton |
| `nsgo.yaml` | Le nom, l'id, la version et les cibles de l'application |
| `go.mod`, `go.sum` | Le module, qui requiert le NSGo ayant lancé `init` et l'exécute comme outil |
| `.gitignore` | Ignore `.nsgo/` et `dist/`, qu'écrit `nsgo` |

## La lancer

```sh
nsgo dev
```

`dev` compile l'application pour cette machine et l'ouvre. Modifiez `app.go` et enregistrez : l'application se recompile et redémarre. Une compilation en échec s'affiche par-dessus l'application, avec des boutons pour copier l'erreur et recompiler.

Lancez-la ailleurs avec `-target` :

```sh
nsgo dev -target web                # in the browser
nsgo dev -target ios_simulator      # in the iOS simulator
nsgo dev -target tvos_simulator     # in the Apple TV simulator
nsgo dev -target watchos_simulator  # in the Apple Watch simulator
nsgo dev -target android            # on a connected device or emulator
```

`nsgo doctor` liste chaque cible, si cette machine la compile et la lance, et ce qui manque pour les autres, comme Xcode, `adb` ou un appareil. Appareils, traces et moniteur de performances sont dans [Exécution et débogage](debugging.md).

## Avec un agent de codage

La skill de NSGo apprend aux agents de codage, comme Claude Code, Codex et Cursor, à écrire, tester et publier une application NSGo. Ajoutez-la au dossier de l'application, ou avec `-g` pour tous les projets :

```sh
bunx skills add nsgo-dev/nsgo
```

Les agents qui lisent eux-mêmes la documentation partent de <https://nsgo.dev/llms.txt>, qui liste chaque page en Markdown ; <https://nsgo.dev/llms-full.txt> les contient toutes. Un agent peut aussi [piloter l'application en cours](debugging.md#agents).

## Ensuite

- [Une application de tâches](tutorials/todo.md) : état, liste et test, en une dizaine de minutes.
- [Une application de notes](tutorials/notes.md) : une pile de navigation et des notes gardées sur l'appareil.
- [Dépôts GitHub populaires](tutorials/repos.md) : chargement depuis le réseau, avec erreurs et nouvel essai.

## D'autres façons de commencer

### Autres modèles

```sh
nsgo init -template notes hello                             # notes kept on the device
nsgo init -template server-todolist hello                   # a to-do list with its own server
nsgo init -template tabs hello                              # a phone app with a tab bar
nsgo init platformer2d mygame                               # a game, from NSGo Game
nsgo init -template fetch hello                             # a search over a web API
nsgo init -template github.com/nsgo-dev/nsgo-tsx#tsx hello  # a TSX app
nsgo init -template desktop hello                           # a desktop app with a sidebar
```

- **`server-todolist`** a une API [gin](https://gin-gonic.com) sur [GORM](https://gorm.io) et Postgres, avec un `Dockerfile` et un `compose.yaml` que `nsgo dev` démarre à côté de l'application ([services](debugging.md#services)). Sans eux, `nsgo dev` exécute la même API dans l'application, sur SQLite.
- **Les modèles de jeu** sont ceux du même nom de [NSGo Game](https://github.com/nsgo-dev/game).
- **Les applications TSX** viennent de [NSGo TSX](https://github.com/nsgo-dev/nsgo-tsx).

### Dans votre propre module

Lancez `nsgo init` sans `-module`. Il écrit l'application dans le dossier courant, ajoute NSGo à `go.mod` et ajoute avec `go get` les modules qu'importe le modèle, sans ranger le reste. Construisez alors l'image du serveur de `server-todolist` depuis la racine du module.

### Le NSGo du projet

`go.mod` fixe le NSGo du projet. Dans le projet, `nsgo` exécute cette version quelle que soit celle installée, pour que tout le monde compile pareil ([Le nsgo du module](extensions.md#le-nsgo-du-module)). Sans rien d'installé, comme en CI, passez par Go :

```sh
go tool nsgo test
```

Ajoutez des bibliothèques avec `nsgo add <module>` plutôt que `go get` : il montre d'abord le changement et garde NSGo sur ses versions publiées ([Ajouter des bibliothèques](libraries.md#ajouter-des-bibliothèques)).

### Modèles issus de modules Go

Tout module Go peut publier des modèles :

```sh
nsgo init -template example.com/my-templates@v1.2.0 hello
nsgo init -template 'example.com/my-templates#platformer' hello   # one of several
nsgo init -template example.com/my-templates -list
```

Pour en publier un, placez un projet de départ contenant `nsgo.yaml` et `main.go` dans le `template/` du module, ou plusieurs dans `template/<name>/`. Les fichiers terminés par `.tmpl`, et ces deux-là, sont des modèles Go qui reçoivent `.Name`, `.ID`, `.Slug` et `.Module`. Fournissez `go.mod.tmpl` pour le `go.mod` de l'application, car Go retire des modules les `go.mod` imbriqués.
