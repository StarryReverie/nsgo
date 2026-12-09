---
title: Lingkungan pengembangan
description: Build NSGo dari sumber, jalankan galeri, dan uji perubahan.
group: Berkontribusi
order: 110
---

## Persyaratan

macOS dengan Xcode dan Go 1.27.4 atau lebih baru mem-build setiap target. Perangkat butuh apa yang tercantum di [Persiapan](getting-started.md#persyaratan); `android_x64` butuh Android NDK.

```sh
git clone https://github.com/nsgo-dev/nsgo.git
cd nsgo
```

Baca [ARCHITECTURE.md](https://github.com/nsgo-dev/nsgo/blob/main/ARCHITECTURE.md) dan [AGENTS.md](https://github.com/nsgo-dev/nsgo/blob/main/AGENTS.md) sebelum mengubah kode.

## Galeri

Galeri memperagakan setiap elemen, komponen, dan layanan. Jalankan dari akar repositori:

```sh
go tool nsgo dev examples/gallery                   # nsgo.yaml's dev target, exiting with the app
go tool nsgo dev -target web examples/gallery       # in the browser, serving until interrupted
go tool nsgo dev -target ios_simulator examples/gallery
go tool nsgo dev -target ios examples/gallery       # on the connected iPhone, signed by Xcode
go tool nsgo dev -target android examples/gallery   # on the connected device or emulator, over adb
go tool nsgo build -target all examples/gallery     # every platform's packages in examples/gallery/dist, what to hand out in dist/releases
```

## Memeriksa dan menguji

```sh
go tool nsgo check                 # vet every package
go tool nsgo check -target all     # vet every available Go/Xcode target instead
go tool nsgo test -- -timeout=20m  # every package's tests
go tool nsgo test -bench . ./core  # core's benchmarks
(cd benchmark && go run ./runner)  # measure against other frameworks
# capacity curve for NSGo's 600-cell grid, without rebuilding it
(cd benchmark && go run ./runner -frameworks nsgo -cases grid -grid-cols 20 -grid-rows 15 -out /tmp/grid.json)
```

- Selalu lewat `go tool nsgo`, jangan langsung `go vet` atau `go test`.
- Periksa platform yang disentuh perubahan dalam satu perintah: `check -target web,android -jobs 2`. CI memeriksa setiap target.
- Di repositori ini, `check` memeriksa format `gofmt` pada berkas Go yang dilacak Git dan menjalankan `go fix -diff`. Gunakan versi Go dalam `go.mod`.
- Tes backend HarmonyOS dan mini program berjalan di bawah WebAssembly:

```sh
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/harmonyos -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./internal/platform/miniprogram -- -tags=nsgominigame -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram -count=1
go tool nsgo test -env GOOS=js -env GOARCH=wasm ./miniprogram -- -tags=nsgominiprogram,nsgominigame -count=1
go tool nsgo test -target harmonyos -run TestHarmonyOSPages -timeout 10m ./examples/gallery
```

## Versi

NSGo dirilis lewat tiga kanal:

- **Versi resmi (`vX.Y.Z`)**: setiap pemeriksaan dan tes lolos di `main` sebelum diberi tag. Untuk aplikasi dan pustaka produksi.
- **Versi nightly (`vX.Y.(Z+1)-nightly.YYYYMMDD`)**: dibuat setiap hari dari `main` bila ada perubahan, sebagai prarilis GitHub dengan `nsgo` siap pakai.
- **Commit `main`**: `go get github.com/nsgo-dev/nsgo@main` langsung mencoba perubahan yang sudah digabung. Laporkan masalah beserta commit dan target.

Rilis dibuat sesuai permintaan. Untuk meminta rilis bagi sebuah pustaka, tautkan pekerjaannya dan sebutkan commit NSGo terakhir yang dibutuhkannya.

Maintainer merilis dalam tiga langkah:

1. Di branch `chore/release-X.Y.Z`, jalankan `go run ./tools/changelog release X.Y.Z`. Ia memberi versi pada changelog dan, bila Java runtime Android berubah, mem-build ulang `classes.dex` dan `classes.jar` lewat [workflow runtime Android](https://github.com/nsgo-dev/nsgo/blob/main/.github/workflows/android-runtime.yml).
2. Gabungkan pull request itu.
3. Jalankan `gh workflow run release.yml -f version=X.Y.Z`. Ia hanya memberi tag pada `main` setelah setiap pemeriksaan lolos, dan menerbitkan catatannya di [Releases](https://github.com/nsgo-dev/nsgo/releases).

Setiap rilis melampirkan arsip `nsgo_X.Y.Z_<os>_<arch>` untuk macOS, Linux, dan Windows di arm64 dan amd64, dengan `checksums.txt`. Skrip instalasi dan tap Homebrew membaca nama-nama ini.

## NSH

NSGo membaca [Native Shell](https://github.com/longbridge/nsh) sebagai referensi desain; tidak ada tes yang membutuhkannya. Clone di samping repositori pada tag rilis terbarunya:

```sh
git clone https://github.com/longbridge/nsh.git ../nsh
git -C ../nsh checkout "$(git -C ../nsh describe --tags --abbrev=0)"
```
