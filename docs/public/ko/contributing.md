---
title: 개발 환경
description: 소스에서 NSGo를 빌드하고, 갤러리를 실행하고, 변경을 테스트합니다.
group: 기여하기
order: 110
---

## 요구 사항

Xcode와 Go 1.27.4 이상이 있는 macOS에서 모든 타깃을 빌드합니다. 기기에서 실행하려면 [설정](getting-started.md#요구-사항)에 있는 것이, `android_x64`에는 Android NDK가 필요합니다.

```sh
git clone https://github.com/nsgo-dev/nsgo.git
cd nsgo
```

코드를 바꾸기 전에 [ARCHITECTURE.md](https://github.com/nsgo-dev/nsgo/blob/main/ARCHITECTURE.md)와 [AGENTS.md](https://github.com/nsgo-dev/nsgo/blob/main/AGENTS.md)를 읽으세요.

## 갤러리

갤러리는 모든 요소, 컴포넌트, 서비스의 데모입니다. 저장소 루트에서 실행합니다.

```sh
go tool nsgo dev examples/gallery                   # nsgo.yaml's dev target, exiting with the app
go tool nsgo dev -target web examples/gallery       # in the browser, serving until interrupted
go tool nsgo dev -target ios_simulator examples/gallery
go tool nsgo dev -target ios examples/gallery       # on the connected iPhone, signed by Xcode
go tool nsgo dev -target android examples/gallery   # on the connected device or emulator, over adb
go tool nsgo build -target all examples/gallery     # every platform's packages in examples/gallery/dist, what to hand out in dist/releases
```

## 검사와 테스트

```sh
go tool nsgo check                 # vet every package
go tool nsgo check -target all     # vet every available Go/Xcode target instead
go tool nsgo test -- -timeout=20m  # every package's tests
go tool nsgo test -bench . ./core  # core's benchmarks
(cd benchmark && go run ./runner)  # measure against other frameworks
# capacity curve for NSGo's 600-cell grid, without rebuilding it
(cd benchmark && go run ./runner -frameworks nsgo -cases grid -grid-cols 20 -grid-rows 15 -out /tmp/grid.json)
```

- `go vet`이나 `go test`를 직접 쓰지 말고 항상 `go tool nsgo`를 거치세요.
- 변경이 닿는 플랫폼은 한 명령으로 검사합니다: `check -target web,android -jobs 2`. CI는 모든 타깃을 검사합니다.
- 이 저장소에서 `check`는 Git이 추적하는 Go 파일의 `gofmt` 형식을 검사하고 `go fix -diff`를 실행합니다. `go.mod`에 명시된 Go 버전을 사용하세요.
- HarmonyOS와 미니 프로그램 백엔드 테스트는 WebAssembly에서 실행됩니다.

```sh
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/harmonyos -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -tags=nsgominigame -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram,nsgominigame -count=1
go tool nsgo test -target harmonyos -run TestHarmonyOSPages -timeout 10m ./examples/gallery
```

## 릴리스

NSGo에는 채널이 셋 있습니다.

- **정식 버전(`vX.Y.Z`)**: `main`에서 모든 검사와 테스트가 통과한 뒤 태그합니다. 프로덕션 앱과 라이브러리용입니다.
- **Nightly 버전(`vX.Y.(Z+1)-nightly.YYYYMMDD`)**: `main`이 바뀐 날 매일 만들어지며, 미리 빌드한 `nsgo`가 있는 GitHub 프리릴리스입니다.
- **`main` 커밋**: `go get github.com/nsgo-dev/nsgo@main`으로 병합된 변경을 바로 써 봅니다. 문제는 커밋과 타깃을 붙여 알려 주세요.

릴리스는 필요할 때 합니다. 라이브러리를 위해 요청할 때는 관련 작업 링크와 필요한 마지막 NSGo 커밋을 알려 주세요.

메인테이너는 세 단계로 릴리스합니다.

1. `chore/release-X.Y.Z` 브랜치에서 `go run ./tools/changelog release X.Y.Z`를 실행합니다. 변경 기록에 버전을 붙이고, Android 런타임의 Java가 바뀌었으면 [Android 런타임 워크플로](https://github.com/nsgo-dev/nsgo/blob/main/.github/workflows/android-runtime.yml)로 `classes.dex`와 `classes.jar`를 다시 빌드합니다.
2. 그 풀 리퀘스트를 병합합니다.
3. `gh workflow run release.yml -f version=X.Y.Z`를 실행합니다. 모든 검사가 통과해야 `main`에 태그하고 [Releases](https://github.com/nsgo-dev/nsgo/releases)에 노트를 게시합니다.

각 릴리스에는 macOS, Linux, Windows의 arm64와 amd64용 `nsgo_X.Y.Z_<os>_<arch>` 아카이브와 `checksums.txt`가 붙습니다. 설치 스크립트와 Homebrew tap이 이 이름을 씁니다.

## NSH

NSGo는 [Native Shell](https://github.com/longbridge/nsh)을 설계 참고로 삼으며, 테스트는 그것이 필요 없습니다. 저장소 옆에 최신 릴리스 태그로 클론합니다.

```sh
git clone https://github.com/longbridge/nsh.git ../nsh
git -C ../nsh checkout "$(git -C ../nsh describe --tags --abbrev=0)"
```
