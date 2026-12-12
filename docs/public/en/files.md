---
title: Files and storage
description: Pick and save files and photos, read bundled assets, store data, sync through the cloud and keep secrets.
group: Platform features
order: 65
---

## Photos and files

`cx.PickImages` shows the system's photo picker:

```go
cx.PickImages(core.PickOptions{Limit: 1, MaxDimension: 2048}, func(files []core.PickedFile) {
	if len(files) == 1 {
		avatar.Set(files[0].Data)
	}
})
```

- `cx.TakePhoto` opens the camera; `cx.Env().CanTakePhoto` says whether there is one.
- `cx.ScanCode` scans a QR code or barcode; treat its text as untrusted. It needs `NSCameraUsageDescription` and Android's `CAMERA` permission.
- `cx.PickFiles` picks files, `cx.PickDirectories` picks folders, and `cx.SaveFile` shows a save dialog. `SaveOptions.Accept` can refuse a destination before writing.
- `cx.ChooseSaveDestination` shows the save dialog as `cx.SaveFile` does but answers the chosen path without writing, for an app that writes the file itself, such as a download; macOS, Windows and Linux answer one, and elsewhere it answers an unavailable error.
- `PickDirectoriesOptions.Persist` keeps access to a folder across launches: save its `Token`, then reopen it with `cx.OpenDirectory`.
- `PickDirectoriesOptions.Write` lets the app write into the folder with the `Directory`'s `Create`, `Mkdir`, `Rename` and `Remove`, which work on Android too, where the folder has no `Path`; there, call them off the app's goroutine and rename only within one folder. Without `Write` they fail with `fs.ErrPermission`, and the web cannot write into a folder.
- `cx.PickScreenColor` picks a color from anywhere on screen.

Tests answer pickers in place of the system UI, through `app.PickImages`, `app.PickFiles` and the like.

### Saving photos

`mobile.SavePhoto` adds an image to the photo library on iOS and Android. iOS needs `NSPhotoLibraryAddUsageDescription`. On desktops, use `cx.SaveFile`.

### Bundled assets

Files under `resources/` ship with the app. Read one with `cx.ReadAsset("asset:maps/level.bin", done)`; a missing file gives `core.ErrAssetNotFound`. Use `cx.ReadAssetWith` with `core.ReadAssetOptions{OnProgress: ...}` to receive loaded and total bytes (`0` when unknown) on the engine goroutine as large assets arrive, with a completion update before `done`. In headless tests, `nsgotest.AssetReader` simulates bundled asset reads and chunked progress.

Dotfiles and files that look like credentials, such as `*.pem` or `credentials.json`, are refused when packaging. List a safe one explicitly:

```yaml
build:
  allow_resources:
    - resources/.well-known/
    - resources/certs/public-ca.pem
```

## Storage

`cx.Storage()` keeps strings by key, on the device:

```go
store := cx.Storage()
if tab, ok := store.GetItem("tab"); ok {
	selected.Set(tab)
}
if err := store.SetItem("tab", "library"); err != nil {
	log.Printf("settings could not be saved: %v", err)
}
```

- Reads follow changes. `SetItem` fails above the quota, 5 MiB by default.
- `cx.DataDir()` and `cx.CacheDir()` hold larger files; `cx.LogsDir()` holds logs; `cx.ConfigDir()` holds settings, in `$XDG_CONFIG_HOME` on Linux and the data directory elsewhere.
- On the web, storage is `localStorage`; set [`web.storage: indexeddb`](web.md#web-storage) for more.
- Storage is not encrypted: keep tokens in [secrets](#secrets).

### Local SQLite with GORM

For local relational data (offline caches, drafts or sync queues), import `gorm.io/gorm` with `github.com/ncruces/go-sqlite3/gormlite` and require `github.com/ncruces/go-sqlite3@v0.38.2` directly so the app uses the pure-Go driver with no cgo and no JIT. Do not use `gorm.io/driver/sqlite` (`github.com/mattn/go-sqlite3`): NSGo builds desktop and `android_arm64` targets with `CGO_ENABLED=0`, where `mattn/go-sqlite3` compiles a stub that fails at runtime.

Open durable databases inside `cx.DataDir()` in WAL mode with a busy timeout (keep regenerable caches in `cx.CacheDir()`), and run queries off the engine goroutine. Build the SQLite URI with `"file:" + (&url.URL{Path: filepath.ToSlash(path)}).EscapedPath()` rather than `url.URL{Scheme: "file", Path: ...}`: on Windows, `url.URL` turns `C:/...` into `file://C:/...` (a UNC path), and `ncruces/go-sqlite3`'s POSIX Wasm SQLite build does not strip a leading `/` from `file:///C:/...`:

```go
if err := os.MkdirAll(cx.DataDir(), 0o755); err != nil {
	return nil, err
}
p := (&url.URL{Path: filepath.ToSlash(filepath.Join(cx.DataDir(), "app.db"))}).EscapedPath()
dsn := "file:" + p + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
db, err := gorm.Open(gormlite.Open(dsn), &gorm.Config{})
```

- For in-memory databases (including the web, which has no local filesystem or `cx.DataDir()`), import `github.com/ncruces/go-sqlite3/vfs/memdb` and open `file:/app.db?vfs=memdb` with `sqlDB.SetMaxOpenConns(1)` instead of `:memory:` (which creates a separate empty database per pooled connection). If the app closes all connections and reopens the database in the same process, call `memdb.Create("app.db", nil)` once (without a leading `/`) so SQLite does not drop the database when its last connection closes.
- Keep `sqlDB.SetMaxOpenConns(1)` for local app databases: on 64-bit targets each `ncruces/go-sqlite3` connection reserves 256 MB of virtual address space (`mmap(..., PROT_NONE)`, committing 320 KB initially and growing on demand); on tight-memory targets such as watchOS, lower that cap with `sqlite3.WithMaxMemory`.
- On `web`, bundling SQLite and GORM increases the Wasm module significantly (a minimal NSGo app measures ~39 MB raw, ~7.3 MB brotli / ~9.0 MB gzip). Apps that want SQLite natively without that web cost can isolate database code under `//go:build !js` with a `//go:build js` fallback backed by `cx.Storage()` or memory.
- Verified across macOS (arm64 and x86_64), Windows x64, Linux x86_64, iOS 27 simulator, Android 35 arm64 emulator (including WAL crash recovery after hard process kill on macOS, Linux, Windows and Android) and web Chrome (`vfs=memdb`); remaining target checks (live tvOS/watchOS simulators, physical devices, Windows arm64, HarmonyOS and mini programs) are tracked in the [roadmap](https://github.com/nsgo-dev/nsgo/blob/main/docs/roadmap.md).

### The user's folders

`desktop.UserDir` returns the Documents, Downloads, Desktop, Pictures, Music or Videos folder on desktops. Elsewhere it fails, and the app asks with a picker instead:

```go
dir, err := desktop.UserDir(cx, desktop.DownloadsDir)
if err != nil {
	dir = cx.DataDir()
}
```

### Crash reports

Release builds keep crash traces. `cx.CrashReports()` lists them on the next launch; `Open()` reads one and `Acknowledge()` deletes it.

## Disk space

`cx.DiskSpace` reports total and available space. Apple builds must declare a reason in `apple.privacy.accessed_apis` ([Apple's reasons](https://developer.apple.com/documentation/bundleresources/app-privacy-configuration/nsprivacyaccessedapitypes/nsprivacyaccessedapitype)).

## Cloud storage

Package `cloud` syncs small entries and files across devices, with iCloud on Apple platforms and Play Games Saved Games on Android:

```go
if cx.Env().CanUseCloudStorage() {
	cloud.WriteFile(cx, "saves/slot1.sav", saveBytes, func(err error) {
		if err != nil {
			status.Set(err.Error())
		}
	})
}

cloud.WatchChanges(cx, func(ev cloud.ChangeEvent) {
	reload(ev.Keys, ev.Files)
})

cloud.OnConflict(cx, func(c cloud.Conflict) {
	_ = c.Resolve(mergeSaves(c.Local, c.Remote))
})
```

Enable iCloud in `nsgo.yaml`; the signing profile must allow it:

```yaml
cloud:
  kv_store: true
  containers:
    - iCloud.com.example.myapp
```

Without a backend, as on Windows, Linux and the web, calls return `cloud.ErrUnavailable`. On Apple platforms, `cloud.ListFiles` includes files that exist in iCloud even when evicted locally, and `cloud.ReadFile` starts downloading them and returns `cloud.ErrDownloading` rather than `cloud.ErrNotFound`; retry later (or after `cloud.WatchChanges`) instead of treating the file as missing and overwriting it. On Steam, Auto-Cloud syncs `cx.DataDir()` with no code.

## Secrets

`cx.Secrets()` keeps tokens and passwords in the system's secure store. Calls may wait, so run them on a goroutine:

```go
secrets := cx.Secrets()
go func() {
	token, ok, err := secrets.Get("refresh-token")
	cx.Post(func() {
		if err == nil && ok {
			login(token)
		}
	})
}()
```

| Platform | Where a secret is kept |
| --- | --- |
| macOS | A generic password of the login keychain: `kSecAttrService` is the service, `kSecAttrAccount` the account; setting `AccessGroup` moves the item to the data protection keychain |
| iOS, tvOS, watchOS | A generic password of the data protection keychain under an explicit `kSecAttrAccessGroup` (`<TEAM>.<bundle id>` on devices, `<bundle id>` on simulators, unless `AccessGroup` is set) |
| Windows | A generic credential of the Credential Manager whose target is `service/account`, at most 2560 bytes |
| Linux | An item of the Secret Service (GNOME Keyring, KWallet) with `service` and `account` attributes; unavailable where the session runs none or it has no default keyring |
| Android | Encrypted with an AES key of the Android Keystore, in the app's private files, outside backups; reads also fall back to values `expo-secure-store` encrypted into its `SecureStore` `SharedPreferences` |
| WeChat mini programs | Platform-encrypted storage (`wx.setStorage` / `wx.getStorage` with `encrypt: true`, base library 2.21.3+); unavailable on older base libraries |
| Web, other mini programs | Unavailable (`core.ErrSecretsUnavailable`): browsers have no OS-protected client secret store (keep web sessions in server-set `HttpOnly` cookies), and QQ, Alipay and Douyin mini programs lack encrypted storage |

Moving from another framework? Set `Service`, and on Apple `AccessGroup`, to read the items it wrote:

```go
s := cx.Secrets()
s.Service = "app:no-auth" // the service an earlier build used
s.Accessible = core.SecretAfterFirstUnlockThisDeviceOnly
err := s.Set("refresh-token", token)
```

On iOS, tvOS and watchOS, both development builds (`nsgo dev` / `nsgo build -run`) and signed store IPAs claim the same explicit `keychain-access-groups` (`<TEAM>.<bundle id>` by default, plus any groups declared in `apple.keychain_access_groups`), so installing a development build over a TestFlight or App Store build keeps stored secrets readable. Apps already shipped with an earlier NSGo IPA that copied the profile's `<TEAM>.*` wildcard can include `"*"` in `apple.keychain_access_groups` for a transition release; `cx.Secrets()` moves existing items from `<TEAM>.*` into `<TEAM>.<bundle id>` on first access and removes the wildcard copies so `"*"` can be dropped in a later release.

Tests keep secrets in memory, in `app.Secrets`.
