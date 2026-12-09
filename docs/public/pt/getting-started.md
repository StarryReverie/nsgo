---
title: Configuração
description: Instale o nsgo, crie um app e execute-o.
group: Primeiros passos
order: 10
---

## Requisitos

Você precisa do [Go](https://go.dev/dl/) 1.27.4 ou superior. Todo alvo compila em um Mac só com Go, exceto:

| Para | Também é preciso |
| --- | --- |
| Compilar para iOS, tvOS ou watchOS | Xcode |
| Executar em um iPhone | Um Apple ID nas Contas do Xcode, e o iPhone confiando no Mac, com o Modo de Desenvolvedor ativado |
| Executar no Android | `adb`, do platform-tools do Android SDK |
| Compilar para o emulador Android x86_64 | Um Android NDK |
| Executar no Linux | GTK 4.14 ou superior, Pango e Cairo; libsoup 3 para imagens da rede, WebKitGTK 6.0 para visualizações web e plug-ins do GStreamer para áudio e vídeo |

O Windows só precisa do Go, e também compila os pacotes para Windows e web. Em sistemas Linux com restrições de namespaces de usuário do AppArmor, [o WebKitGTK precisa de um perfil bubblewrap](debugging.md#visualizações-web-no-linux).

## Instalar o nsgo

```sh
brew install nsgo-dev/tap/nsgo
```

Sem Homebrew, no macOS e Linux, o script de instalação o coloca em `~/.local/bin`, ou em `$NSGO_INSTALL_DIR`; `NSGO_VERSION=vX.Y.Z` escolhe uma versão:

```sh
curl -fsSL https://nsgo.dev/install.sh | sh
```

Em qualquer sistema, inclusive Windows, o Go o instala:

```sh
go install github.com/nsgo-dev/nsgo/cmd/nsgo@latest
```

Cada um instala a versão mais recente, que `nsgo version` mostra. Prévias nightly e commits de `main` estão em [Versões](contributing.md#versões).

No GitHub Actions, [setup-nsgo](https://github.com/nsgo-dev/setup-nsgo) instala o `nsgo` pré-compilado, e `version: go.mod` escolhe a versão que o módulo fixa:

```yaml
- uses: nsgo-dev/setup-nsgo@v1
  with:
    version: go.mod
```

## Criar um app

```sh
nsgo init -module example.com/hello hello
cd hello
```

`init` escreve um app contador:

| Arquivo | O que é |
| --- | --- |
| `app.go` | O app: um componente `Root` e `main`, que chama `nsgo.Run(Root)` |
| `app_test.go` | Um teste que pressiona o botão |
| `nsgo.yaml` | Nome, id, versão e alvos do app |
| `go.mod`, `go.sum` | O módulo, que exige o NSGo que executou `init` e o executa como ferramenta |
| `.gitignore` | Ignora `.nsgo/` e `dist/`, que o `nsgo` escreve |

## Executar

```sh
nsgo dev
```

`dev` compila o app para esta máquina e o abre. Altere `app.go` e salve: o app recompila e reinicia. Uma compilação com falha aparece sobre o app, com botões para copiar o erro e compilar de novo.

Execute em outro lugar com `-target`:

```sh
nsgo dev -target web                # in the browser
nsgo dev -target ios_simulator      # in the iOS simulator
nsgo dev -target tvos_simulator     # in the Apple TV simulator
nsgo dev -target watchos_simulator  # in the Apple Watch simulator
nsgo dev -target android            # on a connected device or emulator
```

`nsgo doctor` lista cada alvo, se esta máquina o compila e executa, e o que falta para os outros, como Xcode, `adb` ou um dispositivo. Dispositivos, tracing e o monitor de desempenho estão em [Executar e depurar](debugging.md).

## Com um agente de programação

A skill do NSGo ensina agentes de programação, como Claude Code, Codex e Cursor, a escrever, testar e lançar um app NSGo. Adicione-a ao diretório do app, ou com `-g` para todos os projetos:

```sh
bunx skills add nsgo-dev/nsgo
```

Agentes que leem a documentação por conta própria começam em <https://nsgo.dev/llms.txt>, que lista cada página em Markdown; <https://nsgo.dev/llms-full.txt> contém todas. Um agente também pode [operar o app em execução](debugging.md#agentes).

## Próximos passos

- [Um app de tarefas](tutorials/todo.md): estado, uma lista e um teste, em cerca de dez minutos.
- [Um app de notas](tutorials/notes.md): uma pilha de navegação e notas guardadas no dispositivo.
- [Repositórios populares do GitHub](tutorials/repos.md): carregar da rede, com erros e nova tentativa.

## Outras formas de começar

### Outros modelos

```sh
nsgo init -template notes hello                             # notes kept on the device
nsgo init -template server-todolist hello                   # a to-do list with its own server
nsgo init -template tabs hello                              # a phone app with a tab bar
nsgo init platformer2d mygame                               # a game, from NSGo Game
nsgo init -template fetch hello                             # a search over a web API
nsgo init -template github.com/nsgo-dev/nsgo-tsx#tsx hello  # a TSX app
nsgo init -template desktop hello                           # a desktop app with a sidebar
```

- **`server-todolist`** tem uma API [gin](https://gin-gonic.com) sobre [GORM](https://gorm.io) e Postgres, com um `Dockerfile` e um `compose.yaml` que o `nsgo dev` inicia ao lado do app ([serviços](debugging.md#serviços)). Sem eles, o `nsgo dev` executa a mesma API dentro do app, com SQLite.
- **Modelos de jogo** são os modelos de mesmo nome do [NSGo Game](https://github.com/nsgo-dev/game).
- **Apps TSX** vêm do [NSGo TSX](https://github.com/nsgo-dev/nsgo-tsx).

### Em um módulo próprio

Execute `nsgo init` sem `-module`. Ele escreve o app no diretório atual, adiciona o NSGo ao `go.mod` e adiciona com `go get` os módulos que o modelo importa, sem organizar o resto. Nesse caso, compile a imagem do servidor do `server-todolist` a partir da raiz do módulo.

### O NSGo do projeto

O `go.mod` fixa o NSGo do projeto. Dentro do projeto, `nsgo` executa essa versão qualquer que seja a instalada, para que todos compilem igual ([O nsgo do módulo](extensions.md#o-nsgo-do-módulo)). Sem nada instalado, como na CI, execute pelo Go:

```sh
go tool nsgo test
```

Adicione bibliotecas com `nsgo add <module>` em vez de `go get`: ele mostra a mudança primeiro e mantém o NSGo em versões publicadas ([Adicionar bibliotecas](libraries.md#adicionar-bibliotecas)).

### Modelos de módulos Go

Qualquer módulo Go pode publicar modelos:

```sh
nsgo init -template example.com/my-templates@v1.2.0 hello
nsgo init -template 'example.com/my-templates#platformer' hello   # one of several
nsgo init -template example.com/my-templates -list
```

Para publicar um, coloque um projeto inicial com `nsgo.yaml` e `main.go` em `template/` do módulo, ou vários em `template/<name>/`. Arquivos terminados em `.tmpl`, e esses dois, são templates Go que recebem `.Name`, `.ID`, `.Slug` e `.Module`. Forneça `go.mod.tmpl` para o `go.mod` do app, pois o Go remove `go.mod` aninhados dos módulos.
