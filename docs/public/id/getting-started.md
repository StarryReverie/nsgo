---
title: Persiapan
description: Pasang nsgo, buat aplikasi, dan jalankan.
group: Mulai
order: 10
---

## Persyaratan

Anda perlu [Go](https://go.dev/dl/) 1.27.4 atau lebih baru. Setiap target di-build dari Mac dengan Go saja, kecuali:

| Untuk | Anda juga perlu |
| --- | --- |
| Build untuk iOS, tvOS, atau watchOS | Xcode |
| Menjalankan di iPhone | Apple ID di Accounts Xcode, dan iPhone yang memercayai Mac, dengan Developer Mode aktif |
| Menjalankan di Android | `adb`, dari platform-tools Android SDK |
| Build untuk emulator Android x86_64 | Android NDK |
| Menjalankan di Linux | GTK 4.14 atau lebih baru, Pango, dan Cairo; libsoup 3 untuk gambar jaringan, WebKitGTK 6.0 untuk tampilan web, dan plug-in GStreamer untuk audio dan video |

Windows hanya butuh Go, dan juga mem-build paket Windows dan web. Di sistem Linux dengan pembatasan user namespace AppArmor, [WebKitGTK butuh profil bubblewrap](debugging.md#tampilan-web-di-linux).

## Memasang nsgo

```sh
brew install nsgo-dev/tap/nsgo
```

Tanpa Homebrew, di macOS dan Linux, skrip instalasi menaruhnya di `~/.local/bin`, atau `$NSGO_INSTALL_DIR`; `NSGO_VERSION=vX.Y.Z` memilih versi:

```sh
curl -fsSL https://nsgo.dev/install.sh | sh
```

Di sistem apa pun, termasuk Windows, Go dapat memasangnya:

```sh
go install github.com/nsgo-dev/nsgo/cmd/nsgo@latest
```

Masing-masing memasang rilis terbaru, dan `nsgo version` mencetaknya. Prarilis nightly dan commit `main` ada di [Versi](contributing.md#versi).

Di GitHub Actions, [setup-nsgo](https://github.com/nsgo-dev/setup-nsgo) memasang `nsgo` siap pakai, dan `version: go.mod` memilih rilis yang dipatok modul:

```yaml
- uses: nsgo-dev/setup-nsgo@v1
  with:
    version: go.mod
```

## Membuat aplikasi

```sh
nsgo init -module example.com/hello hello
cd hello
```

`init` menulis aplikasi penghitung:

| File | Isinya |
| --- | --- |
| `app.go` | Aplikasi: komponen `Root`, dan `main` yang memanggil `nsgo.Run(Root)` |
| `app_test.go` | Tes yang menekan tombol |
| `nsgo.yaml` | Nama, id, versi, dan target aplikasi |
| `go.mod`, `go.sum` | Modul, yang membutuhkan NSGo yang menjalankan `init` dan menjalankannya sebagai tool |
| `.gitignore` | Mengabaikan `.nsgo/` dan `dist/`, yang ditulis `nsgo` |

## Menjalankan

```sh
nsgo dev
```

`dev` mem-build aplikasi untuk mesin ini dan membukanya. Ubah `app.go` lalu simpan: aplikasi di-build ulang dan dimulai ulang. Build yang gagal tampil di atas aplikasi, dengan tombol untuk menyalin galat dan build lagi.

Jalankan di tempat lain dengan `-target`:

```sh
nsgo dev -target web                # in the browser
nsgo dev -target ios_simulator      # in the iOS simulator
nsgo dev -target tvos_simulator     # in the Apple TV simulator
nsgo dev -target watchos_simulator  # in the Apple Watch simulator
nsgo dev -target android            # on a connected device or emulator
```

`nsgo doctor` mendaftar setiap target, apakah mesin ini bisa mem-build dan menjalankannya, dan apa yang kurang untuk target lain, seperti Xcode, `adb`, atau perangkat. Perangkat, tracing, dan monitor kinerja ada di [Menjalankan dan debugging](debugging.md).

## Dengan coding agent

Skill NSGo mengajari coding agent, seperti Claude Code, Codex, dan Cursor, cara menulis, menguji, dan merilis aplikasi NSGo. Tambahkan ke direktori aplikasi, atau dengan `-g` untuk semua proyek:

```sh
bunx skills add nsgo-dev/nsgo
```

Agen yang membaca dokumentasi sendiri memulai dari <https://nsgo.dev/llms.txt>, yang mendaftar setiap halaman sebagai Markdown; <https://nsgo.dev/llms-full.txt> memuat semuanya. Agen juga bisa [mengendalikan aplikasi yang berjalan](debugging.md#agen).

## Selanjutnya

- [Aplikasi daftar tugas](tutorials/todo.md): state, daftar, dan tes, sekitar sepuluh menit.
- [Aplikasi catatan](tutorials/notes.md): tumpukan navigasi dan catatan yang disimpan di perangkat.
- [Repositori GitHub populer](tutorials/repos.md): memuat dari jaringan, dengan galat dan coba lagi.

## Cara lain untuk memulai

### Template lain

```sh
nsgo init -template notes hello                             # notes kept on the device
nsgo init -template server-todolist hello                   # a to-do list with its own server
nsgo init -template tabs hello                              # a phone app with a tab bar
nsgo init platformer2d mygame                               # a game, from NSGo Game
nsgo init -template fetch hello                             # a search over a web API
nsgo init -template github.com/nsgo-dev/nsgo-tsx#tsx hello  # a TSX app
nsgo init -template desktop hello                           # a desktop app with a sidebar
```

- **`server-todolist`** memiliki API [gin](https://gin-gonic.com) di atas [GORM](https://gorm.io) dan Postgres, dengan `Dockerfile` dan `compose.yaml` yang dijalankan `nsgo dev` di samping aplikasi ([layanan](debugging.md#layanan)). Tanpa itu, `nsgo dev` menjalankan API yang sama di dalam aplikasi dengan SQLite.
- **Template game** adalah template bernama sama dari [NSGo Game](https://github.com/nsgo-dev/game).
- **Aplikasi TSX** berasal dari [NSGo TSX](https://github.com/nsgo-dev/nsgo-tsx).

### Di modul Anda sendiri

Jalankan `nsgo init` tanpa `-module`. Perintah ini menulis aplikasi ke direktori saat ini, menambahkan NSGo ke `go.mod`, dan memakai `go get` untuk menambahkan modul yang diimpor template, tanpa merapikan sisanya. Dalam hal ini, build image server `server-todolist` dari akar modul.

### NSGo milik proyek

`go.mod` mematok NSGo proyek. Di dalam proyek, `nsgo` menjalankan versi itu apa pun versi yang Anda pasang, sehingga semua orang mem-build dengan cara yang sama ([nsgo milik modul](extensions.md#nsgo-milik-modul)). Tanpa apa pun terpasang, seperti di CI, jalankan lewat Go:

```sh
go tool nsgo test
```

Tambahkan pustaka dengan `nsgo add <module>` alih-alih `go get`: ia menampilkan perubahan lebih dulu dan menjaga NSGo di rilisnya ([Menambah pustaka](libraries.md#menambah-pustaka)).

### Template dari modul Go

Modul Go apa pun dapat menerbitkan template:

```sh
nsgo init -template example.com/my-templates@v1.2.0 hello
nsgo init -template 'example.com/my-templates#platformer' hello   # one of several
nsgo init -template example.com/my-templates -list
```

Untuk menerbitkannya, taruh proyek awal berisi `nsgo.yaml` dan `main.go` di `template/` modul, atau beberapa di `template/<name>/`. File berakhiran `.tmpl`, dan kedua file itu, adalah template Go yang menerima `.Name`, `.ID`, `.Slug`, dan `.Module`. Sertakan `go.mod.tmpl` untuk `go.mod` aplikasi, karena Go membuang `go.mod` bersarang dari modul.
