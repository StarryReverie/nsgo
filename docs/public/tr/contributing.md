---
title: Geliştirme ortamı
description: NSGo'yu kaynaktan derleyin, galeriyi çalıştırın ve bir değişikliği test edin.
group: Katkıda bulunma
order: 110
---

## Gereksinimler

Xcode'lu macOS ve Go 1.27.4 veya daha yenisi her hedefi derler. Cihazlar [Kurulum](getting-started.md#gereksinimler) bölümünün listelediklerini gerektirir; `android_x64` bir Android NDK gerektirir.

```sh
git clone https://github.com/nsgo-dev/nsgo.git
cd nsgo
```

Kodu değiştirmeden önce [ARCHITECTURE.md](https://github.com/nsgo-dev/nsgo/blob/main/ARCHITECTURE.md) ve [AGENTS.md](https://github.com/nsgo-dev/nsgo/blob/main/AGENTS.md) dosyalarını okuyun.

## Galeri

Galeri her öğeyi, bileşeni ve servisi gösterir. Onu deponun kökünden çalıştırın:

```sh
go tool nsgo dev examples/gallery                   # nsgo.yaml's dev target, exiting with the app
go tool nsgo dev -target web examples/gallery       # in the browser, serving until interrupted
go tool nsgo dev -target ios_simulator examples/gallery
go tool nsgo dev -target ios examples/gallery       # on the connected iPhone, signed by Xcode
go tool nsgo dev -target android examples/gallery   # on the connected device or emulator, over adb
go tool nsgo build -target all examples/gallery     # every platform's packages in examples/gallery/dist, what to hand out in dist/releases
```

## Denetlemek ve test etmek

```sh
go tool nsgo check                 # vet every package
go tool nsgo check -target all     # vet every available Go/Xcode target instead
go tool nsgo test -- -timeout=20m  # every package's tests
go tool nsgo test -bench . ./core  # core's benchmarks
(cd benchmark && go run ./runner)  # measure against other frameworks
# capacity curve for NSGo's 600-cell grid, without rebuilding it
(cd benchmark && go run ./runner -frameworks nsgo -cases grid -grid-cols 20 -grid-rows 15 -out /tmp/grid.json)
```

- Her zaman `go tool nsgo` üzerinden gidin, asla doğrudan `go vet` veya `go test` kullanmayın.
- Bir değişikliğin dokunduğu platformları tek komutta denetleyin: `check -target web,android -jobs 2`. CI her hedefi denetler.
- Bu depoda `check`, Git tarafından izlenen Go dosyalarının `gofmt` biçimini denetler ve `go fix -diff` çalıştırır. `go.mod` içinde belirtilen Go sürümünü kullanın.
- HarmonyOS ve mini program arka uçlarının testleri WebAssembly altında çalışır:

```sh
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/harmonyos -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -tags=nsgominigame -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram,nsgominigame -count=1
go tool nsgo test -target harmonyos -run TestHarmonyOSPages -timeout 10m ./examples/gallery
```

## Sürümler

NSGo üç kanalda yayınlanır:

- **Resmi sürümler (`vX.Y.Z`)**: etiketlemeden önce her denetim ve test `main` üzerinde geçer. Üretimdeki uygulamalar ve kitaplıklar için.
- **Nightly sürümler (`vX.Y.(Z+1)-nightly.YYYYMMDD`)**: `main` değiştiğinde her gün ondan, önceden derlenmiş `nsgo` ile GitHub ön sürümü olarak çıkarılır.
- **`main` commit'leri**: `go get github.com/nsgo-dev/nsgo@main` birleştirilmiş değişiklikleri hemen dener. Sorunları commit ve hedefle bildirin.

Sürümler isteğe bağlı çıkarılır. Bir kitaplık için istemek üzere işi bağlayın ve onun ihtiyaç duyduğu son NSGo commit'ini belirtin.

Bir bakımcı üç adımda yayınlar:

1. Bir `chore/release-X.Y.Z` dalında `go run ./tools/changelog release X.Y.Z` çalıştırın. Değişiklik günlüğüne sürüm verir ve Android çalışma zamanının Java'sı değiştiyse `classes.dex` ve `classes.jar`'ı [Android çalışma zamanı iş akışıyla](https://github.com/nsgo-dev/nsgo/blob/main/.github/workflows/android-runtime.yml) yeniden derler.
2. O pull request'i birleştirin.
3. `gh workflow run release.yml -f version=X.Y.Z` çalıştırın. `main`'i yalnızca her denetim geçtiğinde etiketler ve notları [Releases](https://github.com/nsgo-dev/nsgo/releases) üzerinde yayınlar.

Her sürüm, arm64 ve amd64 üzerinde macOS, Linux ve Windows için `nsgo_X.Y.Z_<os>_<arch>` arşivlerini `checksums.txt` ile ekler. Kurulum betiği ve Homebrew tap'i bu adları okur.

## NSH

NSGo, [Native Shell](https://github.com/longbridge/nsh)'i bir tasarım başvurusu olarak okur; hiçbir test ona ihtiyaç duymaz. Onu deponun yanına, en son sürüm etiketinde klonlayın:

```sh
git clone https://github.com/longbridge/nsh.git ../nsh
git -C ../nsh checkout "$(git -C ../nsh describe --tags --abbrev=0)"
```
