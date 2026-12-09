---
title: Kurulum
description: nsgo'yu kurun, bir uygulama oluşturun ve çalıştırın.
group: Başlarken
order: 10
---

## Gereksinimler

[Go](https://go.dev/dl/) 1.27.4 veya daha yenisi gerekir. Her hedef, yalnızca Go ile bir Mac'ten derlenir; şunlar hariç:

| Bunun için | Ayrıca gereken |
| --- | --- |
| iOS, tvOS veya watchOS için derlemek | Xcode |
| iPhone'da çalıştırmak | Xcode'un Accounts bölümünde bir Apple ID ve Mac'e güvenen, Geliştirici Modu açık bir iPhone |
| Android'de çalıştırmak | Android SDK platform-tools içindeki `adb` |
| x86_64 Android öykünücüsü için derlemek | Android NDK |
| Linux'ta çalıştırmak | GTK 4.14 veya daha yenisi, Pango ve Cairo; ağ görselleri için libsoup 3, web görünümleri için WebKitGTK 6.0, ses ve video için GStreamer eklentileri |

Windows yalnızca Go'ya ihtiyaç duyar ve Windows ile web paketlerini de derler. AppArmor'un kullanıcı ad alanlarını kısıtladığı Linux sistemlerinde [WebKitGTK bir bubblewrap profili gerektirir](debugging.md#linuxta-web-görünümleri).

## nsgo kurmak

```sh
brew install nsgo-dev/tap/nsgo
```

Homebrew olmadan, macOS ve Linux'ta kurulum betiği onu `~/.local/bin` veya `$NSGO_INSTALL_DIR` içine koyar; `NSGO_VERSION=vX.Y.Z` bir sürüm seçer:

```sh
curl -fsSL https://nsgo.dev/install.sh | sh
```

Windows dahil her sistemde Go onu kurabilir:

```sh
go install github.com/nsgo-dev/nsgo/cmd/nsgo@latest
```

Her yol en son sürümü kurar; `nsgo version` onu yazdırır. Nightly ön sürümler ve `main` commit'leri [Sürümler](contributing.md#sürümler) bölümündedir.

GitHub Actions'ta [setup-nsgo](https://github.com/nsgo-dev/setup-nsgo) önceden derlenmiş `nsgo`'yu kurar; `version: go.mod` modülün sabitlediği sürümü seçer:

```yaml
- uses: nsgo-dev/setup-nsgo@v1
  with:
    version: go.mod
```

## Uygulama oluşturmak

```sh
nsgo init -module example.com/hello hello
cd hello
```

`init` bir sayaç uygulaması yazar:

| Dosya | Nedir |
| --- | --- |
| `app.go` | Uygulama: bir `Root` bileşeni ve `nsgo.Run(Root)` çağıran `main` |
| `app_test.go` | Düğmeye basan bir test |
| `nsgo.yaml` | Uygulamanın adı, kimliği, sürümü ve hedefleri |
| `go.mod`, `go.sum` | `init`'i çalıştıran NSGo'yu gerektiren ve onu araç olarak çalıştıran modül |
| `.gitignore` | `nsgo`'nun yazdığı `.nsgo/` ve `dist/` dizinlerini yok sayar |

## Çalıştırmak

```sh
nsgo dev
```

`dev` uygulamayı bu makine için derler ve açar. `app.go`'yu değiştirip kaydedin: uygulama yeniden derlenir ve yeniden başlar. Başarısız bir derleme, hatayı kopyalama ve yeniden derleme düğmeleriyle uygulamanın üzerinde gösterilir.

`-target` ile başka yerde çalıştırın:

```sh
nsgo dev -target web                # in the browser
nsgo dev -target ios_simulator      # in the iOS simulator
nsgo dev -target tvos_simulator     # in the Apple TV simulator
nsgo dev -target watchos_simulator  # in the Apple Watch simulator
nsgo dev -target android            # on a connected device or emulator
```

`nsgo doctor` her hedefi, bu makinenin onu derleyip çalıştırıp çalıştıramadığını ve diğerleri için neyin eksik olduğunu (Xcode, `adb` veya bir cihaz gibi) listeler. Cihazlar, izleme ve performans izleyicisi [Çalıştırma ve hata ayıklama](debugging.md) bölümündedir.

## Bir kodlama ajanıyla

NSGo'nun skill'i, Claude Code, Codex ve Cursor gibi kodlama ajanlarına bir NSGo uygulamasını yazmayı, test etmeyi ve yayınlamayı öğretir. Uygulama dizinine ekleyin veya tüm projeler için `-g` ile:

```sh
bunx skills add nsgo-dev/nsgo
```

Belgeleri kendisi okuyan ajanlar, her sayfayı Markdown olarak listeleyen <https://nsgo.dev/llms.txt> adresinden başlar; <https://nsgo.dev/llms-full.txt> hepsini içerir. Bir ajan [çalışan uygulamayı da yönetebilir](debugging.md#ajanlar).

## Sonraki adımlar

- [Yapılacaklar uygulaması](tutorials/todo.md): durum, liste ve test, yaklaşık on dakika.
- [Not uygulaması](tutorials/notes.md): bir gezinme yığını ve cihazda saklanan notlar.
- [Popüler GitHub depoları](tutorials/repos.md): hata ve yeniden deneme ile ağdan yükleme.

## Başlamanın diğer yolları

### Diğer şablonlar

```sh
nsgo init -template notes hello                             # notes kept on the device
nsgo init -template server-todolist hello                   # a to-do list with its own server
nsgo init -template tabs hello                              # a phone app with a tab bar
nsgo init platformer2d mygame                               # a game, from NSGo Game
nsgo init -template fetch hello                             # a search over a web API
nsgo init -template github.com/nsgo-dev/nsgo-tsx#tsx hello  # a TSX app
nsgo init -template desktop hello                           # a desktop app with a sidebar
```

- **`server-todolist`**, [GORM](https://gorm.io) ve Postgres üzerinde bir [gin](https://gin-gonic.com) API'si içerir; `nsgo dev`'in uygulamanın yanında başlattığı bir `Dockerfile` ve `compose.yaml` ile birlikte ([servisler](debugging.md#servisler)). Bunlar olmadan `nsgo dev` aynı API'yi uygulamanın içinde SQLite ile çalıştırır.
- **Oyun şablonları**, [NSGo Game](https://github.com/nsgo-dev/game) içindeki aynı adlı şablonlardır.
- **TSX** uygulamaları [NSGo TSX](https://github.com/nsgo-dev/nsgo-tsx) kaynaklıdır.

### Kendi modülünüzde

`nsgo init`'i `-module` olmadan çalıştırın. Uygulamayı geçerli dizine yazar, NSGo'yu `go.mod`'a ekler ve şablonun içe aktardığı modülleri `go get` ile ekler; gerisini düzenlemez. Bu durumda `server-todolist`'in sunucu imajını modülün kökünden derleyin.

### Projenin NSGo'su

`go.mod`, projenin NSGo'sunu sabitler. Proje içinde `nsgo`, hangi sürümü kurmuş olursanız olun o sürümü çalıştırır; böylece herkes aynı şekilde derler ([Modülün nsgo'su](extensions.md#modülün-nsgosu)). Hiçbir şey kurulu değilken, CI'da olduğu gibi, Go üzerinden çalıştırın:

```sh
go tool nsgo test
```

Kitaplıkları `go get` yerine `nsgo add <module>` ile ekleyin: önce değişikliği gösterir ve NSGo'yu yayınlanmış sürümlerinde tutar ([Kitaplık eklemek](libraries.md#kitaplık-eklemek)).

### Go modüllerinden şablonlar

Herhangi bir Go modülü şablon yayınlayabilir:

```sh
nsgo init -template example.com/my-templates@v1.2.0 hello
nsgo init -template 'example.com/my-templates#platformer' hello   # one of several
nsgo init -template example.com/my-templates -list
```

Yayınlamak için `nsgo.yaml` ve `main.go` içeren bir başlangıç projesini modülün `template/` dizinine, birden fazlaysa `template/<name>/` altına koyun. `.tmpl` ile biten dosyalar ve bu ikisi, `.Name`, `.ID`, `.Slug` ve `.Module` alan Go şablonlarıdır. Go iç içe `go.mod` dosyalarını modüllerden çıkardığı için uygulamanın `go.mod`'u için `go.mod.tmpl` sağlayın.
