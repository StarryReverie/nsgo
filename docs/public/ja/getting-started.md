---
title: セットアップ
description: nsgo をインストールし、アプリを作って実行する。
group: はじめに
order: 10
---

## 必要なもの

[Go](https://go.dev/dl/) 1.27.4 以降が必要です。次の表にあるもの以外、すべてのターゲットは Mac 上の Go だけでビルドできます。

| やりたいこと | 追加で必要なもの |
| --- | --- |
| iOS、tvOS、watchOS 向けにビルド | Xcode |
| iPhone で実行 | Xcode の Accounts に Apple ID、Mac を信頼した iPhone、デベロッパモード |
| Android で実行 | Android SDK platform-tools の `adb` |
| x86_64 Android エミュレータ向けにビルド | Android NDK |
| Linux で実行 | GTK 4.14 以降、Pango、Cairo。ネットワーク画像に libsoup 3、Web ビューに WebKitGTK 6.0、音声と動画に GStreamer プラグイン |

Windows は Go だけで動き、Windows と Web のパッケージもビルドできます。AppArmor がユーザー名前空間を制限している Linux では、[WebKitGTK に bubblewrap のプロファイルが必要](debugging.md#linux-の-web-ビュー)です。

## nsgo のインストール

```sh
brew install nsgo-dev/tap/nsgo
```

Homebrew がない macOS と Linux では、インストールスクリプトが `~/.local/bin`（または `$NSGO_INSTALL_DIR`）に入れます。`NSGO_VERSION=vX.Y.Z` でリリースを選べます。

```sh
curl -fsSL https://nsgo.dev/install.sh | sh
```

Windows を含むどのシステムでも Go でインストールできます。

```sh
go install github.com/nsgo-dev/nsgo/cmd/nsgo@latest
```

いずれも最新リリースが入り、`nsgo version` で確認できます。Nightly 版と `main` のコミットは[リリース](contributing.md#リリース)を参照してください。

GitHub Actions では [setup-nsgo](https://github.com/nsgo-dev/setup-nsgo) がビルド済みの `nsgo` をインストールします。`version: go.mod` でモジュールが固定したリリースを選べます。

```yaml
- uses: nsgo-dev/setup-nsgo@v1
  with:
    version: go.mod
```

## アプリを作る

```sh
nsgo init -module example.com/hello hello
cd hello
```

`init` はカウンターアプリを書き出します。

| ファイル | 内容 |
| --- | --- |
| `app.go` | アプリ本体：`Root` コンポーネントと、`nsgo.Run(Root)` を呼ぶ `main` |
| `app_test.go` | ボタンを押すテスト |
| `nsgo.yaml` | アプリの名前、ID、バージョン、ターゲット |
| `go.mod`、`go.sum` | モジュール。`init` を実行した NSGo を要求し、ツールとして実行する |
| `.gitignore` | `nsgo` が書く `.nsgo/` と `dist/` を無視する |

## 実行する

```sh
nsgo dev
```

`dev` はこのマシン向けにアプリをビルドして開きます。`app.go` を変えて保存すると、アプリが再ビルドされて再起動します。ビルドに失敗するとアプリの上にエラーが表示され、エラーのコピーと再ビルドのボタンが出ます。

`-target` で別の場所で実行します。

```sh
nsgo dev -target web                # in the browser
nsgo dev -target ios_simulator      # in the iOS simulator
nsgo dev -target tvos_simulator     # in the Apple TV simulator
nsgo dev -target watchos_simulator  # in the Apple Watch simulator
nsgo dev -target android            # on a connected device or emulator
```

`nsgo doctor` は各ターゲットについて、このマシンでビルド・実行できるか、できない場合に何が足りないか（Xcode、`adb`、デバイスなど）を一覧にします。デバイス、トレース、パフォーマンスモニターは[実行とデバッグ](debugging.md)を参照してください。

## コーディングエージェントと使う

NSGo のスキルは、Claude Code、Codex、Cursor などのコーディングエージェントに NSGo アプリの書き方、テスト、出荷を教えます。アプリのディレクトリに追加するか、`-g` ですべてのプロジェクトに追加します。

```sh
bunx skills add nsgo-dev/nsgo
```

自分でドキュメントを読むエージェントは <https://nsgo.dev/llms.txt> から始めます。ここにはすべてのページが Markdown で並び、<https://nsgo.dev/llms-full.txt> には全ページが入っています。エージェントは[実行中のアプリを操作する](debugging.md#エージェント)こともできます。

## 次へ

- [ToDo アプリ](tutorials/todo.md)：状態、リスト、テストを約 10 分で。
- [メモアプリ](tutorials/notes.md)：ナビゲーションスタックと端末に保存するメモ。
- [人気の GitHub リポジトリ](tutorials/repos.md)：エラーと再試行つきでネットワークから読み込む。

## ほかの始め方

ここから先は、カウンター以外から始めたいときのための内容です。

### ほかのテンプレート

```sh
nsgo init -template notes hello                             # notes kept on the device
nsgo init -template server-todolist hello                   # a to-do list with its own server
nsgo init -template tabs hello                              # a phone app with a tab bar
nsgo init platformer2d mygame                               # a game, from NSGo Game
nsgo init -template fetch hello                             # a search over a web API
nsgo init -template github.com/nsgo-dev/nsgo-tsx#tsx hello  # a TSX app
nsgo init -template desktop hello                           # a desktop app with a sidebar
```

- **`server-todolist`** には、[GORM](https://gorm.io) と Postgres を使う [gin](https://gin-gonic.com) の API と、`nsgo dev` がアプリの横で起動する `Dockerfile` と `compose.yaml` があります（[サービス](debugging.md#サービス)）。それらを使わない場合、`nsgo dev` は同じ API を SQLite でアプリ内に動かします。
- **ゲームのテンプレート**は [NSGo Game](https://github.com/nsgo-dev/game) にある同名のテンプレートです。
- **TSX** アプリは [NSGo TSX](https://github.com/nsgo-dev/nsgo-tsx) のものです。

### 既存のモジュールで

`-module` なしで `nsgo init` を実行します。カレントディレクトリにアプリを書き、`go.mod` に NSGo を追加し、テンプレートが import するモジュールを `go get` で加えます。ほかは整理しません。この場合、`server-todolist` のサーバーイメージはモジュールのルートからビルドします。

### プロジェクトの NSGo

`go.mod` がプロジェクトの NSGo を固定します。プロジェクト内では、インストールしたバージョンに関係なく `nsgo` がそのバージョンを実行するので、全員が同じようにビルドできます（[モジュールの nsgo](extensions.md#モジュールの-nsgo)）。何もインストールしていない CI などでは Go から実行します。

```sh
go tool nsgo test
```

ライブラリは `go get` ではなく `nsgo add <module>` で追加します。変更内容を先に表示し、NSGo を正式リリースに保ちます（[ライブラリの追加](libraries.md#ライブラリの追加)）。

### Go モジュールのテンプレート

どの Go モジュールでもテンプレートを公開できます。

```sh
nsgo init -template example.com/my-templates@v1.2.0 hello
nsgo init -template 'example.com/my-templates#platformer' hello   # one of several
nsgo init -template example.com/my-templates -list
```

公開するには、`nsgo.yaml` と `main.go` を含むスターターをモジュールの `template/` に置くか、複数なら `template/<name>/` に置きます。この 2 つと `.tmpl` で終わるファイルは Go テンプレートで、`.Name`、`.ID`、`.Slug`、`.Module` を受け取ります。Go はモジュールから入れ子の `go.mod` を除くので、アプリの `go.mod` は `go.mod.tmpl` で用意します。
