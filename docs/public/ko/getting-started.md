---
title: 설정
description: nsgo를 설치하고, 앱을 만들어 실행합니다.
group: 시작하기
order: 10
---

## 요구 사항

[Go](https://go.dev/dl/) 1.27.4 이상이 필요합니다. 아래 표에 있는 경우를 빼면, 모든 타깃은 Mac의 Go만으로 빌드됩니다.

| 하려는 일 | 추가로 필요한 것 |
| --- | --- |
| iOS, tvOS, watchOS용 빌드 | Xcode |
| iPhone에서 실행 | Xcode Accounts의 Apple ID, Mac을 신뢰하는 iPhone, 개발자 모드 |
| Android에서 실행 | Android SDK platform-tools의 `adb` |
| x86_64 Android 에뮬레이터용 빌드 | Android NDK |
| Linux에서 실행 | GTK 4.14 이상, Pango, Cairo. 네트워크 이미지에 libsoup 3, 웹 뷰에 WebKitGTK 6.0, 오디오와 비디오에 GStreamer 플러그인 |

Windows는 Go만 있으면 되고, Windows와 웹 패키지도 빌드합니다. AppArmor가 사용자 네임스페이스를 제한하는 Linux에서는 [WebKitGTK에 bubblewrap 프로필이 필요](debugging.md#linux-웹-뷰)합니다.

## nsgo 설치

```sh
brew install nsgo-dev/tap/nsgo
```

Homebrew가 없는 macOS와 Linux에서는 설치 스크립트가 `~/.local/bin`(또는 `$NSGO_INSTALL_DIR`)에 설치합니다. `NSGO_VERSION=vX.Y.Z`로 릴리스를 고릅니다.

```sh
curl -fsSL https://nsgo.dev/install.sh | sh
```

Windows를 포함한 모든 시스템에서 Go로 설치할 수 있습니다.

```sh
go install github.com/nsgo-dev/nsgo/cmd/nsgo@latest
```

어느 방법이든 최신 릴리스가 설치되며, `nsgo version`으로 확인합니다. Nightly 버전과 `main` 커밋은 [릴리스](contributing.md#릴리스)를 보세요.

GitHub Actions에서는 [setup-nsgo](https://github.com/nsgo-dev/setup-nsgo)가 미리 빌드된 `nsgo`를 설치하며, `version: go.mod`로 모듈이 고정한 릴리스를 고릅니다.

```yaml
- uses: nsgo-dev/setup-nsgo@v1
  with:
    version: go.mod
```

## 앱 만들기

```sh
nsgo init -module example.com/hello hello
cd hello
```

`init`은 카운터 앱을 만듭니다.

| 파일 | 내용 |
| --- | --- |
| `app.go` | 앱: `Root` 컴포넌트와 `nsgo.Run(Root)`를 호출하는 `main` |
| `app_test.go` | 버튼을 누르는 테스트 |
| `nsgo.yaml` | 앱의 이름, ID, 버전, 타깃 |
| `go.mod`, `go.sum` | 모듈. `init`을 실행한 NSGo를 요구하고 도구로 실행 |
| `.gitignore` | `nsgo`가 쓰는 `.nsgo/`와 `dist/`를 무시 |

## 실행

```sh
nsgo dev
```

`dev`는 이 기기용으로 앱을 빌드해 엽니다. `app.go`를 바꾸고 저장하면 앱이 다시 빌드되고 재시작됩니다. 빌드에 실패하면 앱 위에 오류가 표시되고, 오류 복사와 다시 빌드 버튼이 나옵니다.

`-target`으로 다른 곳에서 실행합니다.

```sh
nsgo dev -target web                # in the browser
nsgo dev -target ios_simulator      # in the iOS simulator
nsgo dev -target tvos_simulator     # in the Apple TV simulator
nsgo dev -target watchos_simulator  # in the Apple Watch simulator
nsgo dev -target android            # on a connected device or emulator
```

`nsgo doctor`는 각 타깃을 이 기기에서 빌드하고 실행할 수 있는지, 아니라면 무엇이 부족한지(Xcode, `adb`, 기기 등) 보여 줍니다. 기기, 트레이스, 성능 모니터는 [실행과 디버깅](debugging.md)을 보세요.

## 코딩 에이전트와 함께

NSGo의 스킬은 Claude Code, Codex, Cursor 같은 코딩 에이전트에게 NSGo 앱을 작성하고, 테스트하고, 배포하는 법을 알려 줍니다. 앱 디렉터리에 추가하거나 `-g`로 모든 프로젝트에 추가합니다.

```sh
bunx skills add nsgo-dev/nsgo
```

문서를 직접 읽는 에이전트는 <https://nsgo.dev/llms.txt>에서 시작합니다. 모든 페이지가 Markdown으로 나열되어 있고, <https://nsgo.dev/llms-full.txt>에는 모든 페이지가 들어 있습니다. 에이전트는 [실행 중인 앱을 조작](debugging.md#에이전트)할 수도 있습니다.

## 다음

- [할 일 앱](tutorials/todo.md): 상태, 리스트, 테스트를 약 10분 안에.
- [메모 앱](tutorials/notes.md): 내비게이션 스택과 기기에 저장되는 메모.
- [인기 GitHub 저장소](tutorials/repos.md): 오류와 재시도를 갖춘 네트워크 로딩.

## 다른 시작 방법

여기서부터는 카운터가 아닌 다른 곳에서 시작하고 싶을 때를 위한 내용입니다.

### 다른 템플릿

```sh
nsgo init -template notes hello                             # notes kept on the device
nsgo init -template server-todolist hello                   # a to-do list with its own server
nsgo init -template tabs hello                              # a phone app with a tab bar
nsgo init platformer2d mygame                               # a game, from NSGo Game
nsgo init -template fetch hello                             # a search over a web API
nsgo init -template github.com/nsgo-dev/nsgo-tsx#tsx hello  # a TSX app
nsgo init -template desktop hello                           # a desktop app with a sidebar
```

- **`server-todolist`**에는 [GORM](https://gorm.io)과 Postgres를 쓰는 [gin](https://gin-gonic.com) API, 그리고 `nsgo dev`가 앱 옆에서 실행하는 `Dockerfile`과 `compose.yaml`이 있습니다([서비스](debugging.md#서비스)). 이것들 없이도 `nsgo dev`는 같은 API를 SQLite로 앱 안에서 실행합니다.
- **게임 템플릿**은 [NSGo Game](https://github.com/nsgo-dev/game)의 같은 이름 템플릿입니다.
- **TSX** 앱은 [NSGo TSX](https://github.com/nsgo-dev/nsgo-tsx)의 것입니다.

### 기존 모듈에서

`-module` 없이 `nsgo init`을 실행합니다. 현재 디렉터리에 앱을 만들고 `go.mod`에 NSGo를 추가하며, 템플릿이 가져오는 모듈을 `go get`으로 더합니다. 나머지는 정리하지 않습니다. 이때 `server-todolist`의 서버 이미지는 모듈 루트에서 빌드하세요.

### 프로젝트의 NSGo

`go.mod`가 프로젝트의 NSGo를 고정합니다. 프로젝트 안에서는 어떤 버전을 설치했든 `nsgo`가 그 버전을 실행하므로, 모두가 같은 결과로 빌드합니다([모듈의 nsgo](extensions.md#모듈의-nsgo)). 아무것도 설치하지 않은 CI 등에서는 Go로 실행합니다.

```sh
go tool nsgo test
```

라이브러리는 `go get` 대신 `nsgo add <module>`로 추가합니다. 변경 내용을 먼저 보여 주고 NSGo를 정식 릴리스로 유지합니다([라이브러리 추가](libraries.md#라이브러리-추가)).

### Go 모듈의 템플릿

어떤 Go 모듈이든 템플릿을 게시할 수 있습니다.

```sh
nsgo init -template example.com/my-templates@v1.2.0 hello
nsgo init -template 'example.com/my-templates#platformer' hello   # one of several
nsgo init -template example.com/my-templates -list
```

게시하려면 `nsgo.yaml`과 `main.go`가 있는 스타터를 모듈의 `template/`에, 여러 개라면 `template/<name>/`에 둡니다. 이 두 파일과 `.tmpl`로 끝나는 파일은 Go 템플릿이며 `.Name`, `.ID`, `.Slug`, `.Module`을 받습니다. Go는 모듈에서 중첩된 `go.mod`를 빼므로, 앱의 `go.mod`는 `go.mod.tmpl`로 제공합니다.
