---
title: Configuración
description: Instala nsgo, crea una app y ejecútala.
group: Primeros pasos
order: 10
---

## Requisitos

Necesitas [Go](https://go.dev/dl/) 1.27.4 o posterior. Todos los objetivos se compilan desde un Mac solo con Go, excepto:

| Para | También necesitas |
| --- | --- |
| Compilar para iOS, tvOS o watchOS | Xcode |
| Ejecutar en un iPhone | Un Apple ID en Cuentas de Xcode, y el iPhone confiando en el Mac, con el modo desarrollador activado |
| Ejecutar en Android | `adb`, de platform-tools del Android SDK |
| Compilar para el emulador Android x86_64 | Un Android NDK |
| Ejecutar en Linux | GTK 4.14 o posterior, Pango y Cairo; libsoup 3 para imágenes de red, WebKitGTK 6.0 para vistas web y plugins de GStreamer para audio y vídeo |

Windows solo necesita Go y también compila los paquetes de Windows y web. En sistemas Linux con restricciones de espacios de nombres de usuario de AppArmor, [WebKitGTK necesita un perfil de bubblewrap](debugging.md#vistas-web-en-linux).

## Instalar nsgo

```sh
brew install nsgo-dev/tap/nsgo
```

Sin Homebrew, en macOS y Linux, el script de instalación lo pone en `~/.local/bin`, o en `$NSGO_INSTALL_DIR`; `NSGO_VERSION=vX.Y.Z` elige una versión:

```sh
curl -fsSL https://nsgo.dev/install.sh | sh
```

En cualquier sistema, Windows incluido, Go lo instala:

```sh
go install github.com/nsgo-dev/nsgo/cmd/nsgo@latest
```

Cada uno instala la última versión, y `nsgo version` la muestra. Las versiones nightly y los commits de `main` están en [Versiones](contributing.md#versiones).

En GitHub Actions, [setup-nsgo](https://github.com/nsgo-dev/setup-nsgo) instala el `nsgo` precompilado, y `version: go.mod` elige la versión que fija el módulo:

```yaml
- uses: nsgo-dev/setup-nsgo@v1
  with:
    version: go.mod
```

## Crear una app

```sh
nsgo init -module example.com/hello hello
cd hello
```

`init` escribe una app de contador:

| Archivo | Qué es |
| --- | --- |
| `app.go` | La app: un componente `Root` y `main`, que llama a `nsgo.Run(Root)` |
| `app_test.go` | Una prueba que pulsa el botón |
| `nsgo.yaml` | El nombre, id, versión y objetivos de la app |
| `go.mod`, `go.sum` | El módulo, que requiere el NSGo que ejecutó `init` y lo ejecuta como herramienta |
| `.gitignore` | Ignora `.nsgo/` y `dist/`, que escribe `nsgo` |

## Ejecutarla

```sh
nsgo dev
```

`dev` compila la app para esta máquina y la abre. Cambia `app.go` y guarda: la app se recompila y se reinicia. Un error de compilación aparece sobre la app, con botones para copiar el error y volver a compilar.

Ejecútala en otro sitio con `-target`:

```sh
nsgo dev -target web                # in the browser
nsgo dev -target ios_simulator      # in the iOS simulator
nsgo dev -target tvos_simulator     # in the Apple TV simulator
nsgo dev -target watchos_simulator  # in the Apple Watch simulator
nsgo dev -target android            # on a connected device or emulator
```

`nsgo doctor` lista cada objetivo, si esta máquina lo compila y ejecuta, y qué le falta para los demás, como Xcode, `adb` o un dispositivo. Los dispositivos, el rastreo y el monitor de rendimiento están en [Ejecución y depuración](debugging.md).

## Con un agente de código

La skill de NSGo enseña a agentes de código como Claude Code, Codex y Cursor a escribir, probar y publicar una app NSGo. Añádela al directorio de la app, o con `-g` para todos los proyectos:

```sh
bunx skills add nsgo-dev/nsgo
```

Los agentes que leen la documentación empiezan en <https://nsgo.dev/llms.txt>, que lista cada página en Markdown; <https://nsgo.dev/llms-full.txt> las contiene todas. Un agente también puede [manejar la app en ejecución](debugging.md#agentes).

## Siguiente

- [Una app de tareas](tutorials/todo.md): estado, una lista y una prueba, en unos diez minutos.
- [Una app de notas](tutorials/notes.md): una pila de navegación y notas guardadas en el dispositivo.
- [Repositorios populares de GitHub](tutorials/repos.md): carga desde la red, con errores y reintento.

## Otras formas de empezar

El resto de esta página es para cuando el contador no es el punto de partida que quieres.

### Otras plantillas

```sh
nsgo init -template notes hello                             # notes kept on the device
nsgo init -template server-todolist hello                   # a to-do list with its own server
nsgo init -template tabs hello                              # a phone app with a tab bar
nsgo init platformer2d mygame                               # a game, from NSGo Game
nsgo init -template fetch hello                             # a search over a web API
nsgo init -template github.com/nsgo-dev/nsgo-tsx#tsx hello  # a TSX app
nsgo init -template desktop hello                           # a desktop app with a sidebar
```

- **`server-todolist`** tiene una API [gin](https://gin-gonic.com) sobre [GORM](https://gorm.io) y Postgres, con un `Dockerfile` y un `compose.yaml` que `nsgo dev` arranca junto a la app ([servicios](debugging.md#servicios)). Sin ellos, `nsgo dev` ejecuta la misma API dentro de la app sobre SQLite.
- **Las plantillas de juegos** son las plantillas de [NSGo Game](https://github.com/nsgo-dev/game) con ese nombre.
- **Las apps TSX** son de [NSGo TSX](https://github.com/nsgo-dev/nsgo-tsx).

### En un módulo propio

Ejecuta `nsgo init` sin `-module`. Escribe la app en el directorio actual, añade NSGo a `go.mod` y añade con `go get` los módulos que importa la plantilla, sin ordenar el resto. En ese caso, construye la imagen del servidor de `server-todolist` desde la raíz del módulo.

### El NSGo del proyecto

`go.mod` fija el NSGo del proyecto. Dentro del proyecto, `nsgo` ejecuta esa versión sea cual sea la que instalaste, así todos compilan igual ([El nsgo del módulo](extensions.md#el-nsgo-del-módulo)). Sin nada instalado, como en CI, ejecútalo con Go:

```sh
go tool nsgo test
```

Añade bibliotecas con `nsgo add <module>` en lugar de `go get`: muestra el cambio primero y mantiene NSGo en sus versiones publicadas ([Añadir bibliotecas](libraries.md#añadir-bibliotecas)).

### Plantillas desde módulos Go

Cualquier módulo Go puede publicar plantillas:

```sh
nsgo init -template example.com/my-templates@v1.2.0 hello
nsgo init -template 'example.com/my-templates#platformer' hello   # one of several
nsgo init -template example.com/my-templates -list
```

Para publicar una, pon un proyecto inicial con `nsgo.yaml` y `main.go` en el `template/` del módulo, o varios en `template/<name>/`. Esos dos archivos y los que terminan en `.tmpl` son plantillas de Go que reciben `.Name`, `.ID`, `.Slug` y `.Module`. Incluye un `go.mod.tmpl` para el `go.mod` de la app, ya que Go descarta los `go.mod` anidados de los módulos.
