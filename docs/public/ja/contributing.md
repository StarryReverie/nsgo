---
title: 開発環境
description: ソースから NSGo をビルドし、ギャラリーを動かし、変更をテストする。
group: コントリビュート
order: 110
---

## 必要なもの

Xcode と Go 1.27.4 以降のある macOS ですべてのターゲットをビルドできます。デバイスで動かすには[セットアップ](getting-started.md#必要なもの)にあるものが、`android_x64` には Android NDK が必要です。

```sh
git clone https://github.com/nsgo-dev/nsgo.git
cd nsgo
```

コードを変える前に [ARCHITECTURE.md](https://github.com/nsgo-dev/nsgo/blob/main/ARCHITECTURE.md) と [AGENTS.md](https://github.com/nsgo-dev/nsgo/blob/main/AGENTS.md) を読んでください。

## ギャラリー

ギャラリーはすべての要素、コンポーネント、サービスのデモです。リポジトリのルートで実行します。

```sh
go tool nsgo dev examples/gallery                   # nsgo.yaml's dev target, exiting with the app
go tool nsgo dev -target web examples/gallery       # in the browser, serving until interrupted
go tool nsgo dev -target ios_simulator examples/gallery
go tool nsgo dev -target ios examples/gallery       # on the connected iPhone, signed by Xcode
go tool nsgo dev -target android examples/gallery   # on the connected device or emulator, over adb
go tool nsgo build -target all examples/gallery     # every platform's packages in examples/gallery/dist, what to hand out in dist/releases
```

## チェックとテスト

```sh
go tool nsgo check                 # vet every package
go tool nsgo check -target all     # vet every available Go/Xcode target instead
go tool nsgo test -- -timeout=20m  # every package's tests
go tool nsgo test -bench . ./core  # core's benchmarks
(cd benchmark && go run ./runner)  # measure against other frameworks
# capacity curve for NSGo's 600-cell grid, without rebuilding it
(cd benchmark && go run ./runner -frameworks nsgo -cases grid -grid-cols 20 -grid-rows 15 -out /tmp/grid.json)
```

- `go vet` や `go test` を直接使わず、必ず `go tool nsgo` を通してください。
- 変更が触れるプラットフォームは 1 つのコマンドで検査します：`check -target web,android -jobs 2`。CI はすべてのターゲットを検査します。
- このリポジトリでは `check` が Git で追跡中の Go ファイルの `gofmt` 形式を確認し、`go fix -diff` を実行します。`go.mod` に記載の Go バージョンを使ってください。
- HarmonyOS とミニプログラムのバックエンドのテストは WebAssembly で動きます。

```sh
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/harmonyos -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -tags=nsgominigame -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram,nsgominigame -count=1
go tool nsgo test -target harmonyos -run TestHarmonyOSPages -timeout 10m ./examples/gallery
```

## リリース

NSGo には 3 つのチャンネルがあります。

- **正式版（`vX.Y.Z`）**：`main` ですべてのチェックとテストが通ってからタグを付けます。本番のアプリとライブラリ向けです。
- **Nightly 版（`vX.Y.(Z+1)-nightly.YYYYMMDD`）**：`main` が変わった日に毎日作られ、ビルド済みの `nsgo` 付きの GitHub プレリリースになります。
- **`main` のコミット**：`go get github.com/nsgo-dev/nsgo@main` でマージ済みの変更をすぐ試せます。問題はコミットとターゲットを添えて報告してください。

リリースは必要に応じて行います。ライブラリのために求めるときは、その作業へのリンクと必要な最後の NSGo のコミットを示してください。

メンテナは 3 段階でリリースします。

1. `chore/release-X.Y.Z` ブランチで `go run ./tools/changelog release X.Y.Z` を実行します。変更履歴にバージョンを付け、Android ランタイムの Java が変わっていれば [Android ランタイムのワークフロー](https://github.com/nsgo-dev/nsgo/blob/main/.github/workflows/android-runtime.yml)で `classes.dex` と `classes.jar` をビルドし直します。
2. そのプルリクエストをマージします。
3. `gh workflow run release.yml -f version=X.Y.Z` を実行します。すべてのチェックが通ってから `main` にタグを付け、[Releases](https://github.com/nsgo-dev/nsgo/releases) にノートを公開します。

各リリースには macOS、Linux、Windows の arm64 と amd64 向けの `nsgo_X.Y.Z_<os>_<arch>` アーカイブと `checksums.txt` が付きます。インストールスクリプトと Homebrew の tap はこの名前を使います。

## NSH

NSGo は [Native Shell](https://github.com/longbridge/nsh) を設計の参考にしており、テストはそれを必要としません。リポジトリの横に最新のリリースタグでクローンします。

```sh
git clone https://github.com/longbridge/nsh.git ../nsh
git -C ../nsh checkout "$(git -C ../nsh describe --tags --abbrev=0)"
```
