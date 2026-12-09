---
title: Ambiente de desenvolvimento
description: Compile o NSGo a partir do código-fonte, execute a galeria e teste uma mudança.
group: Contribuir
order: 110
---

## Requisitos

macOS com Xcode e Go 1.27.4 ou superior compila todos os alvos. Os dispositivos precisam do que a [configuração](getting-started.md#requisitos) lista; `android_x64` precisa de um Android NDK.

```sh
git clone https://github.com/nsgo-dev/nsgo.git
cd nsgo
```

Leia [ARCHITECTURE.md](https://github.com/nsgo-dev/nsgo/blob/main/ARCHITECTURE.md) e [AGENTS.md](https://github.com/nsgo-dev/nsgo/blob/main/AGENTS.md) antes de mudar o código.

## A galeria

A galeria demonstra cada elemento, componente e serviço. Execute-a na raiz do repositório:

```sh
go tool nsgo dev examples/gallery                   # nsgo.yaml's dev target, exiting with the app
go tool nsgo dev -target web examples/gallery       # in the browser, serving until interrupted
go tool nsgo dev -target ios_simulator examples/gallery
go tool nsgo dev -target ios examples/gallery       # on the connected iPhone, signed by Xcode
go tool nsgo dev -target android examples/gallery   # on the connected device or emulator, over adb
go tool nsgo build -target all examples/gallery     # every platform's packages in examples/gallery/dist, what to hand out in dist/releases
```

## Verificar e testar

```sh
go tool nsgo check                 # vet every package
go tool nsgo check -target all     # vet every available Go/Xcode target instead
go tool nsgo test -- -timeout=20m  # every package's tests
go tool nsgo test -bench . ./core  # core's benchmarks
(cd benchmark && go run ./runner)  # measure against other frameworks
# capacity curve for NSGo's 600-cell grid, without rebuilding it
(cd benchmark && go run ./runner -frameworks nsgo -cases grid -grid-cols 20 -grid-rows 15 -out /tmp/grid.json)
```

- Sempre passe pelo `go tool nsgo`, nunca `go vet` ou `go test` diretamente.
- Verifique em um comando as plataformas que uma mudança toca: `check -target web,android -jobs 2`. A CI verifica todos os alvos.
- Neste repositório, `check` verifica a formatação `gofmt` dos arquivos Go rastreados pelo Git e executa `go fix -diff`. Use a versão do Go indicada em `go.mod`.
- Os testes dos backends de HarmonyOS e miniprogramas rodam sob WebAssembly:

```sh
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/harmonyos -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -tags=nsgominigame -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram,nsgominigame -count=1
go tool nsgo test -target harmonyos -run TestHarmonyOSPages -timeout 10m ./examples/gallery
```

## Versões

O NSGo é publicado em três canais:

- **Versões oficiais (`vX.Y.Z`)**: todas as verificações e testes passam em `main` antes da tag. Para apps e bibliotecas em produção.
- **Versões nightly (`vX.Y.(Z+1)-nightly.YYYYMMDD`)**: geradas diariamente a partir de `main` quando ele mudou, como prereleases do GitHub com `nsgo` pré-compilado.
- **Commits de `main`**: `go get github.com/nsgo-dev/nsgo@main` testa na hora as mudanças mescladas. Relate problemas com o commit e o alvo.

Os releases são feitos sob demanda. Para pedir um para uma biblioteca, vincule o trabalho e informe o último commit do NSGo de que ela precisa.

Um mantenedor publica em três passos:

1. Em um branch `chore/release-X.Y.Z`, execute `go run ./tools/changelog release X.Y.Z`. Ele versiona o changelog e, se o Java do runtime Android mudou, recompila `classes.dex` e `classes.jar` pelo [workflow do runtime Android](https://github.com/nsgo-dev/nsgo/blob/main/.github/workflows/android-runtime.yml).
2. Faça o merge desse pull request.
3. Execute `gh workflow run release.yml -f version=X.Y.Z`. Ele só cria a tag em `main` quando todas as verificações passam, e publica as notas em [Releases](https://github.com/nsgo-dev/nsgo/releases).

Cada release anexa arquivos `nsgo_X.Y.Z_<os>_<arch>` para macOS, Linux e Windows em arm64 e amd64, com `checksums.txt`. O script de instalação e o tap do Homebrew leem esses nomes.

## NSH

O NSGo lê o [Native Shell](https://github.com/longbridge/nsh) como referência de design; nenhum teste precisa dele. Clone-o ao lado do repositório na sua última tag de release:

```sh
git clone https://github.com/longbridge/nsh.git ../nsh
git -C ../nsh checkout "$(git -C ../nsh describe --tags --abbrev=0)"
```
