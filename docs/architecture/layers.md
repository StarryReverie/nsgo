# Package layers

NSGo's packages form layers, and each imports only downward: apps sit on components, components on `core`, and `core` on the protocol in `internal/driver`. Backends speak that protocol too, so `core` imports no platform. Read this before adding a package, changing what one imports or deciding where new code belongs.

[Code map](../../ARCHITECTURE.md#code-map) says what each package does; this document says how they stack and why.

On macOS, Windows and Linux, the `nsgotest` entry point also imports the host's native canvas and text implementation for windowless rendering and native headless metrics. It starts no platform host; `core` still imports no backend.

## Layers

Each layer imports only the layers below it, and packages within a layer may import each other. The tree groups packages by layer, not by folder:

```text
nsgo
├── Apps
│   ├── examples/gallery, tray           Demos of what apps are made of
│   ├── examples/embedded, embed-*       An embeddable app and its hosts
│   └── benchmark                        The same apps on other frameworks
│
├── Entry points
│   ├── nsgo (root)                      Run, NewView and their options
│   │   ├── internal/backend             Picks a backend and starts the app
│   │   ├── internal/dev                 The dev client of nsgo dev's builds
│   │   │   └── locales                  Its failure overlay's words
│   │   └── internal/restart             Starts a desktop app again once it exits
│   ├── keyboard                         System keyboard extensions and input methods (iOS, macOS, Linux IBus)
│   ├── nsgotest                         Runs apps in tests and drives nsgo dev -automation
│   ├── devtools                         In-app DevTools plugin hub and debug panel
│   │   └── locales                      Its panel catalogs
│   └── automation                       Registers app-defined MCP tools
│
├── Components
│   ├── ui                               Styled components on base
│   │   ├── chat                         A conversation
│   │   └── filepicker, editor, diff, commitgraph, flow, richeditor, terminal  A file picker and styled forms
│   ├── base                             Unstyled controls, popups, navigation
│   │   ├── datatable, dock, plot, toast Complex components
│   │   ├── commitgraph                  A Git history's revision graph
│   │   ├── flow                         A directed diagram
│   │   ├── textview, editor, diff       Complex components with heavier dependencies
│   │   ├── terminal                     A program in a pseudo-terminal
│   │   ├── locales                      Their catalogs
│   │   └── internal/                    What they share
│   ├── mobile                           What only phones have
│   ├── web                              Browser document metadata
│   ├── audio                            Sounds and players, on core's part
│   ├── gamepad                          Game controllers in the W3C Standard Gamepad layout
│   ├── attest                           Device attestation (App Attest / DeviceCheck, Play Integrity)
│   │   └── appattest                    Stdlib-only Go server verifier for Apple App Attest
│   ├── desktop                          What only desktops have
│   │   └── locales                      Its menus' and permission guide's words, which backends read
│   ├── updater                          Updating the app the platform's way
│   │   └── locales                      Its alerts' words
│   ├── icons/lucide                     The bundled icons
│   └── i18n                             The language the app shows
│       ├── internal/cldr                Dates and pseudo locales by CLDR's data
│       └── internal/icumsg              ICU MessageFormat parser and placeholder checks shared with cmd/nsgo
│
├── Backends
│   ├── internal/platform
│   │   ├── macos, ios                   AppKit and UIKit
│   │   ├── windows                      Win32 and Direct2D
│   │   ├── linux                        GTK 4
│   │   ├── android                      Java runtime over pipes
│   │   ├── web                          WebAssembly and the DOM
│   │   ├── miniprogram                  WebAssembly in a WeChat, QQ, Alipay or Douyin mini program
│   │   ├── apple                        Shared by macOS and iOS
│   │   ├── applelog                     Process diagnostics in Apple’s unified log
│   │   ├── privacy                      Shared permissions of macOS and iOS, which microphone shares too
│   │   ├── webstyle, canvas2d           Shared CSS and 2D canvas player of the web and mini programs
│   │   ├── field, hover, finger         Shared input
│   │   ├── scrollbar, textselect        Shared scrolling and selection
│   │   ├── speechd                      speech-dispatcher's protocol, Linux's speaking
│   │   ├── pcmoutput                    Shared pull-based PCM output loop and timing
│   │   ├── webpcm                       Shared Web Audio PCM output state of the web and mini games
│   │   ├── webstorage                   Shared Web Storage (localStorage) backend of the web and HarmonyOS fallback
│   │   ├── imagedecode, imageload       Shared images
│   │   ├── canvasmesh                   Shared triangle-mesh rasterizer of canvases without textured vertices
│   │   ├── menutext, menuspeech         Shared menu labels and the Speech menu's read of a focused page
│   │   ├── caption                      Shared caption buttons of Windows’ and Linux’s hidden title bars
│   │   ├── shareinbox                   Durable iOS App Group shares and their wakeup
│   │   ├── authscheme                   Shared private-scheme sign-ins in desktop browsers
│   │   ├── loopback                     Shared loopback redirects of desktops' sign-ins
│   │   ├── unixinstance                 Shared flock + Unix socket single-instance handoff on macOS and Linux
│   │   ├── updates                      Shared update checks of Linux, Android and iOS
│   │   ├── appimage                     Identifies an executable's own AppImage
│   │   ├── picked, fontfile             Shared picked photos and font files
│   │   ├── codescan                     Codes read in Go from camera frames, where the system reads none (Android, Windows, Linux)
│   │   ├── videoplay                    App and platform ownership of video playback
│   │   ├── queue, perfhud               Shared batches and readings
│   │   └── canvastest, imageloadtest    Shared test drawings and HTTP client checks
│   └── internal/audiosession            iOS's one audio session, shared with microphone and audio
│
├── Engine
│   ├── internal/engine                  One app on its goroutine, a batch per commit
│   └── internal/testhost                Where nsgotest finds a backend's test host
│
├── Core
│   ├── core                             Elements, styles, reactive graph, shadow tree
│   │   └── internal/
│   │       ├── parse                    Theme/Tailwind YAML parser and bounded generational parse cache
│   │       ├── scheduler                Adaptive-shrinking reactive flush queue and display-frame cadence
│   │       ├── scroll                   Bounded programmatic scroll command tracker
│   │       └── text                     Layout-hash text measurement cache
│   ├── internal/layout                  Block, flexbox and grid layout
│   ├── internal/colorspace              Shared color math: sRGB, luminance, OKLab, OKLCH, HCT
│   ├── internal/logging                 Leveled diagnostics and the platform log sink
│   └── internal/shader, shader/wgsl     The shader compilers
│
├── Protocol
│   ├── internal/automation              Requests the nsgo tool sends a running dev build's agent
│   ├── internal/crashreport             Crash output and pending report files
│   ├── internal/filelock                Cross-process advisory file locks and atomic replacement shared by engine and tool
│   ├── internal/appcast                 Appcast XML and build ordering shared by the tool and runtime
│   ├── internal/appstartup              Packaged startup identities shared by the tool and runtime
│   ├── internal/processstart            Process launch timestamp, with no backend dependency
│   ├── internal/webload                 Web loader startup timing marks, with no backend dependency
│   ├── internal/mimeinfo                Fixed extension/MIME table shared by the tool and runtime
│   ├── internal/keystroke               Shortcut stroke splitting shared by the tool, base/terminal and runtime
│   ├── internal/driver                  Mount items, events, TextEngine, shared values
│   ├── internal/devtools                What DevTools and the automation's agent read from core's trees
│   └── internal/shaderir                Shader IR, written as MSL, GLSL or HLSL
│
└── Build time, outside the layers
    ├── project                          nsgo.yaml's schema, strict loader and non-network validators
    ├── toolplugin                       The contract between the nsgo tool and its plugins
    ├── targets                          Build target names and group expansion
    ├── cmd/nsgo                         The nsgo tool
    ├── tools/changelog                  Folds changelog.d into CHANGELOG.md for a release
    ├── tools/lucidegen                  Generates icons/lucide
    └── tools/libghostty                 Builds libghostty-vt and its themes
```

What keeps each layer in its place:

| Layer | Never does |
| --- | --- |
| Apps | Import `internal/` |
| Entry points | Implement UI |
| Components | Style themselves or call the system |
| Backends | Decide what the UI contains |
| Engine | Touch main-thread-only UI objects |
| Core | Touch a native view or call the system |
| Protocol | Hold app logic |

The iOS-only support package `cmd/nsgo/shareextension` imports only the inbox and Objective-C block bridge; its host form is empty so the tool can keep it in vendored dependencies. The `nsgo` tool links no component or runtime, so changing them does not rebuild it. It shares packaged startup identities with backends through `internal/appstartup`, which has only constants and no dependencies, and imports the pure-Go shader compilers (`internal/shader`, `internal/shader/wgsl`, `internal/shaderir`) for `nsgo shader`. It is the only package that imports the MCP SDK (`github.com/modelcontextprotocol/go-sdk`), which every app's module graph gains through its `tool` line.

## Dependency graph

A line means "imports". `internal/moduletest/layering_test.go` checks the graph on every release and test build, including `nsgotui`, `nsgoandroidhost`, `nsgowatch`, `nsgoembed`, `nsgoharmony` and `nsgominiprogram`, and fails on an import no rule allows; `TestLayeringCoversBackendSelection` verifies that every backend-selection entry point and custom backend-selection tag in `internal/backend` is covered for both app and test-host builds. A backend may import `core` only in its `nsgotest` or `nsgoautomation` test host; a release backend never does.

```text
                     apps (examples/*)
         ┌───────────────────────┼────────────────────┐
         │                       │                    │
    nsgo (root)                  │                 nsgotest
         │                       │                    │
         │       ui/*  base/*  mobile  audio  desktop  │
         │             icons/*  i18n                  │
         │                       │                    │
 internal/platform/<target>      │                    │
    │    │                       │                    │
    │  internal/engine           │                    │
    │    └───────────────────────┼────────────────────┘
    │                          core
    │                            │
    └───────────────────► internal/driver
```

- Apps may import any public package directly, `core` included. `core`, or the public package itself, aliases each internal type a public package's API reaches; `TestPublicAPINamesNoInternalType` lists the public packages with `go list`, every package outside `internal/`, `cmd/`, `tools/` and `examples/`, so a new one is checked without a list to edit. The test also forbids protocol types that have been removed from the public API, including the window and share messages.
- `internal/driver` imports `internal/shaderir` for shader programs, `internal/mimeinfo` for file types, `internal/keystroke` for splitting a shortcut stroke into modifiers and key and `internal/colorspace` for color math. The latter three hold only fixed tables and standard-library helpers, so the build tool, `core` and `base` share them without linking the runtime: `core`'s color schemes, `base`'s color picker, plots and terminal, and the tool's launch screens compute colors through `internal/colorspace`.
- `core` imports its private subsystems under `core/internal/` (`parse`, `scheduler`, `scroll`, `text`), `internal/driver`, `internal/devtools`, `internal/crashreport`, `internal/layout`, `internal/colorspace`, `internal/logging`, `internal/platform/svgdecode`, `internal/processstart` and the shader compilers (`internal/shader`, `internal/shader/wgsl`, `internal/shaderir`). The public `automation` package imports only `core`, which imports `internal/automation` for the tool registry under `nsgoautomation`, `nsgotest` or `nsgocheck`. `internal/devtools` imports only `internal/driver`, for the batches and events it hands `nsgo dev -automation`'s agent, so DevTools' overlay, the layout audit's included, lives in `core` (`UpdateHighlights`).
- Backends import `internal/driver`, `internal/engine`, `desktop/locales`, `mobile/locales`, their shared packages and the shader writers, never the compilers, which only `core` links.
- Every package outside `cmd/`, `tools/` and `examples/` may import `internal/logging`, which imports nothing of NSGo's, and writes NSGo's diagnostics through it at their level rather than with the standard `log` package, so `NSGO_LOG` and a platform's sink, such as Apple's unified log, see them all; `TestLibraryDiagnosticsUseLogging` fails a library package that calls `log.Print`, `log.Printf` or `log.Println`, except `internal/logging` and `applelog`'s fallback.
- Only a backend's test host, built with the `nsgotest` tag, imports `core`; its surface (`testsurface.go`) also builds with `nsgoautomation`, for `nsgo dev -automation`'s live windows. The release, terminal, Android host, embed, watch, HarmonyOS and mini-program backend builds are checked separately so a test-only import cannot leak into an app.
- The root starts the dev client (`internal/dev`), which imports `internal/devtools` and `internal/driver` only in dev builds, to write `-trace`'s batches and DevTools' commits, its catalog `internal/dev/locales`, of `core` and `i18n` alone, for its failure overlay's words, and `nsgotest` only in `nsgo dev -automation`'s (`internal/dev/automation.go`, the `nsgodev` and `nsgoautomation` tags), whose agent `nsgotest` and the tool reach through `internal/automation`, which imports nothing of NSGo's; `TestLayering` lists that build too, and `TestMinimalAppLinks` fails a release app that links `testing`, `nsgotest` or the protocol.
- `audio` imports only `core`, as `mobile` does: `core` does the engine's part, so its sounds and players reach the platform through the batch.
- `nsgotest` imports `widget` for the timeline and activity values its test backend records, `keyboard` for `StartKeyboard`, and `miniprogram` for `RequestPayment` values its headless payment hook records. `internal/driver` holds the hooks without importing `widget`, `keyboard` or `miniprogram`.
- `nsgotest` imports `internal/shaderir/` for headless fragment translation checks. The `gpu` package keeps the separate pipeline translation API.
- `gamepad` imports `core`, `internal/driver` and `internal/platform/objcblock`, reaching GameController on Apple, XInput on Windows, evdev on Linux, `navigator.getGamepads` on the web, and `internal/driver`'s bridge on Android and in `nsgotest`.
- `i18n` imports only `core`, `internal/cldr` and `internal/icumsg`; `base`'s packages import it for their catalogs, as `mobile/locales` and `ui/chat/locales` do for theirs.
- `updater` imports only `core` and its catalogs; `internal/backend` imports it, to check as the app starts where the platform's updater keeps no schedule. `updater/updatekey`, the text form of update keys, imports nothing of NSGo's, so the tool and `project` link it.
- `ui` imports `base`, `core`, `mobile`, `desktop` and the icons; `base` never imports it.
- `base/terminal` is the package of `base` that is not portable (`unportable` in `layering_test.go`): `base/terminal` loads native libghostty-vt through purego (using NSGo's cgo-free bionic `internal/purego` subset on Android arm64 until upstream purego ships it) or an embedded browser WebAssembly module, runs programs on desktops and remote sessions there, on iOS, Android arm64 and in the browser, and elsewhere builds to report that it cannot.

## Inside core

`core` serves as both the public API facade and the portable runtime. Internally, its responsibilities are partitioned into seven logical subsystems arranged in an acyclic dependency graph:

| Subsystem | Owns | Extracted packages | Allowed subsystem dependencies |
| --- | --- | --- | --- |
| `scheduler` | Clocks (`Clock`, `ManualClock`), display-frame cadence (`RequestAnimationFrame`), reactive flush queues, work attribution (`ObserveWork`), deferred scheduling, view pacing | `core/internal/scheduler` | — |
| `reactive` | `Signal`, `Memo`, `Effect`, `Batch`, `Untracked`, reactive ownership (`Scope`), cycle detection, causal tracking, reactive collections | — | `scheduler` |
| `lifecycle` | Explicit resource lifetime (`Holder`, `Resource`, `Suspense`, `Persisted`), goroutine ownership checks, multi-window/surface lifecycle, app/host shutdown, `Environment`, crash reports | — | `reactive`, `scheduler` |
| `text` | `Text`, `Span`, layout-hash measurement caching, attachment text fitting, `TextSelection` geometry and Markdown/HTML serialization | `core/internal/text` | `reactive` |
| `layout` | `Style`, `Theme`, Tailwind/CSS/selector parsing, style interning, grid templates, `internal/layout` adapter, layout audit and highlights | `core/internal/parse` | `reactive`, `text` |
| `reconciler` | Shadow tree (`Tree`, `node`, `Ref`), commit pipeline, elements, hoisting/overlays, virtual lists, scroll tracking, navigation, focus, hit testing, input/pointer/keys | `core/internal/scroll` | `reactive`, `scheduler`, `lifecycle`, `layout`, `text` |
| `services` | Platform services, audio/video/camera, shaders/canvas/GPU, storage/secrets, permissions, notifications, auth, DevTools/automation bridges | — | `reactive`, `scheduler`, `lifecycle`, `reconciler` |

```text
          services     reconciler
          /  |  \      /   |   \
         /   |   \    /    |    \
        v    |    v  v     v     v
   lifecycle |   layout   text   |
        \    |    /  \    /      |
         \   |   /    \  /       |
          v  v  v      v         |
          reactive <─────────────┘
             │
             v
         scheduler
```

### `Scope` ownership vs. explicit resource lifetime

`*Scope` carries two distinct lifetime contracts:

- **Reactive owner (`cx.current()` / `rt.owner`)**: Dynamic and scoped to the innermost running computation (`Effect`, `Memo`, `renderEffect`), or switched explicitly via `Scope.Run`. Governs reactive primitives (`Effect`, `Memo`, `Cleanup`, `AfterFunc`, `Context`, `Child`, `Key.Provide`, `RequestAnimationFrame`, and reactive event registrations). Re-running a computation disposes everything its previous run created before running again.
- **Explicit resource lifetime (receiver `cx`)**: Bound directly to the `Scope` value passed by the caller, ignoring `rt.owner`. Governs long-lived surfaces and handles (`OpenWindow`, `OpenPanel`, `NewTray`, `OpenOverlay`, `NewAudioPlayer`, `LoadSound`, `NewHolder`, and `Post`) so passing an app or window scope from inside a transient handler or `Effect` keeps the resource alive past that handler's scope.

`Scope.Dispose` tears down owned state strictly LIFO: child scopes newest-first, then cleanups newest-first, then pending timers stopped, then `context.Context` cancelled, then the atomic `Disposed` flag set, then unlinking from parent and reactive sources.

### Enforcement

- `internal/moduletest/layering_test.go` (`TestLayering`, `TestCoreInternalDAG`) verifies that every `core/internal/*` package has an explicit layer rule, stays portable and private to `core`, forms an acyclic graph with no upward imports to `core`, and declares no package `init()` function.
- `core/subsystems_test.go` (`TestCoreSubsystemDAG`, `TestCoreSubsystemBoundaries`) verifies that the seven-subsystem DAG is acyclic, every non-test Go file in `core/` is assigned to a subsystem, and every file's module imports stay within its subsystem's allowed set.

## Why core and backends do not meet

Backends exchange view and service messages with `core` through the engine, so `core` builds and tests without importing a backend. Three packages join them:

- `internal/driver` is what they exchange: `core` writes a `MountBatch`, and a backend reports `driver.Event`s and implements `TextEngine`.
- `internal/engine` runs `core` and defines `engine.Platform`, which each backend implements.
- `nsgo` gathers `Run`'s and `NewView`'s options and hands the app to `internal/backend`, which picks the backend by build tags (`run_windows.go`, `view_windows.go`).

`nsgotest` is a backend of its own: headless, without the engine, applying each batch to a model of the native views. On a platform, it drives a backend's test host through `internal/testhost`; `App.PostTest` runs work that belongs to the test, such as nsgo-tsx's VM's, on the test goroutine.

`microphone` stands apart from the layers, as recording has nothing to do with views: it loads the system's audio libraries through purego, holds iOS's audio session while it records through `internal/audiosession`, which imports nothing of the module and which the backends' videos and speech and `audio.HoldSession` hold too, reaches Android's runtime, whose foreground service records, through `internal/driver`'s recording channel, which the backend connects outside any surface, as a recording belongs to the process, and elsewhere builds to report that it cannot. It asks for the microphone through `internal/platform/privacy`, which the Apple backends answer `core`'s permission requests, speech and iOS's camera with, so the permission has one implementation; `privacy` imports `internal/driver` and the block bridge `internal/platform/objcblock`. `widget` stands apart too, as widgets are drawn by an extension the tool compiles rather than by the engine: it imports `core`, for its colors, edges and fonts, writes timelines for the extension and loads the tool's library of Swift through purego ([tool](tool.md#widgets)). On Android its Live Activities reach the runtime through `internal/driver`'s Live Updates, a channel outside any surface, which the backend connects, as an activity outlives the app's views. `gameservices` follows the same boundary ([game services](gameservices.md)): it imports `core`, `internal/driver` and `internal/platform/objcblock`, reaches Apple's GameKit through `purego` on macOS, iOS and tvOS, talks to Android's runtime through `internal/driver`'s game services channel, uses `core.GameServicesOf` for `nsgotest`'s per-app fake, and returns `ErrUnsupported` on other targets. `miniprogram` does too ([mini programs](miniprogram.md#host-apis)): it imports `core` and `internal/driver` only, reaching the mini program runtime's `nsgoMP.host` through `syscall/js` under `nsgominiprogram` and returning `ErrUnsupported` elsewhere, gated by the environment's `MiniProgramAPIs`. `cloud` stands beside them: it imports `core` (for `Scope.Post`, `Scope.Cleanup` and `Scope.CloudStore`), `internal/driver` (for Android's runtime bridge) and `internal/platform/objcblock` (for Apple's notification and metadata-query blocks), reaching iCloud via purego on Darwin and returning `ErrUnavailable` elsewhere ([cloud storage](cloud.md)). `nativeext` stands beside them too: it imports only `core` (for `Scope.Post`, `Scope.Cleanup` and `Scope.Disposed`), loads versioned C-ABI shared libraries via `purego` on macOS and Linux and `syscall` on Windows, and returns `ErrUnsupported` on non-desktop targets ([native extensions](native-extensions.md)). `screencapture` follows the same boundary: it imports `core`, `internal/driver`, `internal/platform/objcblock` and `internal/platform/privacy`, reaches ScreenCaptureKit (`SCStream`, `SCContentSharingPicker`) and `AVAssetWriter` via `purego` on macOS 14+, `Windows.Graphics.Capture` via `syscall`/COM on Windows (holding a process-lifetime MTA usage cookie via `CoIncrementMTAUsage`), XDG `org.freedesktop.portal.ScreenCast` and PipeWire/GStreamer via `purego` on Linux, and `navigator.mediaDevices.getDisplayMedia` via `syscall/js` on the web, binds `nsgotest`'s per-app fake through `internal/driver`, and returns `ErrUnsupported` on other targets. `camera` stands beside it ([camera](camera.md)): it imports `core`, `internal/driver`, `internal/platform/objcblock` and `internal/platform/privacy`, reaches AVFoundation on macOS/iOS via `purego`, Media Foundation on Windows via `syscall`/COM, XDG Camera Portal and GStreamer on Linux via `purego`, Android's `Camera2`/`ImageReader` runtime through `internal/driver`, `navigator.mediaDevices` on the web, and `nsgotest`'s per-app fake through `internal/driver`, returning `ErrUnsupported` on non-Tier-1 targets. `audio/voice` follows the same standalone boundary beside `audio` and `microphone`: it imports `core`, `internal/audiosession`, `internal/driver`, `internal/platform/objcblock` and `internal/platform/privacy`, keeping `audio` portable and zero-bloat for apps that do not need full-duplex voice I/O, while reaching Apple `VoiceProcessingIO`, Windows WASAPI, Linux GStreamer/PulseAudio, Web `AudioWorklet`, Android's `VoiceSession` runtime bridge (`EXT_VOICE` / `VOICE_REPORT`), and `nsgotest`'s per-app fake (`driver.BindVoice`), returning `ErrUnsupported` on non-Tier-1 targets.

### Driver hooks

- `Applied` lets the dev trace time a backend applying a batch through `driver.Apply`.
- `BlobFile` lets the web backend bind a blob URL to a readable file with its metadata.
- `ResolvePageAddress` lets the web backend validate and canonicalize an app address with the browser's URL parser before the core updates its address or history.
- `RuntimeReporter`, which the Linux backend sets, lets `core.NativeRuntime` report the fonts and image decoders the backend uses without a surface.
- `ScopeCleanup`, which `core` sets, registers a cleanup on a scope's running owner, as `Scope.Cleanup` does, and returns what takes it off again, so a `gpu` resource's `Close` leaves nothing on the scope it was created under.
- `SystemFontLister`, which desktop backends set, lets `core.SystemFonts` list installed font families without a surface.
- `UpdateDownload` lets `core.DownloadUpdate` use the platform HTTP client without a surface. It verifies and stages the package before installation is requested through the engine.

Portable packages build unchanged for every target, with no purego, `syscall` or `unsafe`: `core`, `core/internal/*`, `base` but for `base/terminal`, `ui`, `i18n`, `internal/icumsg`, `mobile`, `web`, `audio`, `devtools`, `devtools/locales`, `desktop`, `icons`, `nsgotest`, `internal/automation`, `internal/driver`, `internal/appstartup`, `internal/keystroke`, `internal/mimeinfo`, `internal/layout`, `internal/colorspace`, `internal/testhost`, the shader compilers and `internal/engine`. No package has cgo files or hand-written C.

## Backends

Each `internal/platform/<target>` maps the same protocol onto its system ([platforms](../../ARCHITECTURE.md#platforms)):

| Target | A view becomes |
| --- | --- |
| `macos`, `ios` | A layer-backed `NSView` or `UIView` per node |
| `windows` | An entry in a retained tree one window draws with Direct2D |
| `linux` | A GTK widget per view that draws itself with Cairo |
| `web` | An absolutely positioned element per view |
| `android` | An Android view per node, in the Java process the Go executable talks to over pipes |
| `watchos` | A SwiftUI view per node in the host linked into the executable, its look a Canvas Go draws with Core Graphics |

The other packages under `internal/platform` hold what two or more backends share, such as `apple` for macOS and iOS or `hover` and `textselect` for Windows and Linux. Move code there once a second backend needs it, and add it to `platformShared` in `layering_test.go`. The pull request check flags new copies of multi-statement functions across backends. It compares pairs of declarations with the base branch, so a refactor can edit or move a pair the base already had. When two copies must remain, record the reason in a `// nsgo:allow-duplicate` comment immediately above the function.

Apple backends, `privacy` and `microphone` create Objective-C blocks through `objcblock`. It pins each Go template while `_Block_copy` makes native storage, checks allocation, and keeps a callback until the block's last native release. Descriptors in native memory and one invoke trampoline per signature live for the process. This bridge avoids [purego v0.11.3's temporary stack address converted to `uintptr`](https://github.com/ebitengine/purego/blob/v0.11.3/objc/objc_block_darwin.go#L239-L246) before the copy, which Go cannot update when its stack moves; NSH's `RcBlock` has no Go stack to cross. The public `apple` package hands apps the same bridge (`apple.NewBlock`), with `internal/platform/apple`'s main-thread queue (`OnMain`) and autorelease pools (`WithPool`), as forwarding functions rather than copies, so `layers` lets it import only those two.

## What an app links

Go's linker keeps what a reachable function, method or package initializer reaches, so each package keeps what only some apps use out of reach of the rest:

- An element mounts through its own method (`mountIn`), not a case of the tree's type switch, so the elements an app never makes leave their code out: DevTools' overlay with the layout audit, which only the dev client mounts, links only into dev builds, the hooks that keep the audit's boxes up to date included, which the overlay sets as it mounts; a release build keeps a flag frames set and the hooks' nil checks (`TestReleaseBuildsLinkNoDevClient`). Internal node state (`listNode`, `screenNode`, `hoistNode`) stores non-method spec types (`listSpec`, `screenSpec`, `overlaySpec`, `modalSpec`) and commit hooks so unused `core.List`, `core.Screen` and `core.Modal` implementations stay unreachable.
- No package variable, `init` or package-level regular expression reaches a compiler, codec or table that only some apps need: build it on first use inside a function, as `core`'s default transition program, WGSL's built-ins and `internal/cldr`'s deflated date tables (`packedLocales`) are. `core`'s theme/Tailwind YAML parser, `base/textview`'s Markdown parser, `i18n`/`internal/cldr`'s BCP 47 matcher, plural rules and number formatter, and `internal/driver.Sum256` are self-contained so apps do not pull `go.yaml.in/yaml/v3`, `regexp`, `github.com/yuin/goldmark`, `golang.org/x/text` or Go's FIPS140 crypto tables unconditionally. `ui.Spinner` and `ui.Checkbox` draw directly on `core.Canvas` so buttons and checkboxes do not pull `ParseSVG` or `encoding/xml`. `internal/backend`'s updater bridge builds only on desktop/Android targets; staging update packages, with `crypto/ed25519`, is a package of its own (`internal/platform/updatedownload`) that only Linux and Android import, enabling it on demand, and WinSparkle's language map, with `golang.org/x/text/language`, builds only for Windows, so other targets run neither package's initialization. A crash report's header line is written by hand (`crashreport.Header.appendLine`), as `encoding/json`'s Encoder writes it, which every app would otherwise link as it starts.
- A backend leaves to the system what it has: images download through its HTTP client (`imageload.HTTP`), installed lazily on first image, media, cursor, menu-icon or updater use rather than in `init()`, as do Apple's videos with request headers (`internal/platform/apple/videoresource.go`, a URLSession); the web decodes and encodes images and renders `core.SVG` documents (`Icon`, `SVGView`, `Drawing.DrawSVG`) with the browser's codecs without linking `encoding/xml` or the Go SVG parser, `js/wasm` resolves MIME types from `internal/mimeinfo` without stdlib `mime`, and Android reads APK and split-APK entries through `imageload.ZipIndex` (raw `compress/flate.NewReader`) without `archive/zip` or the flate compressor. What it must serve itself takes the standard library's smallest part: single-instance IPC on macOS, Linux and Windows uses `internal/engine`'s zero-`encoding/json` wire codec and raw `syscall` Unix sockets on macOS and Linux (`internal/platform/unixinstance`, `permissions_pipewire.go`), and a sign-in's loopback redirect reads its one request over `net` (`internal/platform/loopback`) only when auth sessions are used.
- A backend's shaders, canvases (including `internal/platform/canvas2d` on the web and mini programs), videos, web views, native components and GPU views link only when an app constructs one: `core`'s element mount methods type-assert the tree's `driver.TextEngine` (unwrapping wrappers via `driver.PlatformUnwrapper`) to the matching enabler interface in `internal/driver` (`ShaderEnabler`, `CanvasEnabler`, `VideoEnabler`, `WebViewEnabler`, `NativeEnabler`, `GPUEnabler`) before the batch commits, populating the backend's atomic operation tables on demand so unused features stay unreachable to Go's linker. A GPU view's table holds its item, resize, frame and release entry points, and the frame submitter connects then, so each backend's MSL, HLSL or GLSL writer links only for apps that mount one.
- A service links only into apps that call it, by the same means: the `core` call that sends a service's first item (`AuthSession`, `SetClipboardImage`, permission requests and guides, `TakePhoto` and `ScanCode`, a sound's load or a player's open, `StartSpeech`, a sensor stream, `ImageSize`, a menu item with an icon, `ShowAlert`, `NewTray`) type-asserts the platform to the service's enabler (`AuthSessionEnabler`, `ClipboardImageEnabler`, `PermissionEnabler`, `CameraEnabler`, `AudioEnabler`, `SpeechEnabler`, `SensorEnabler`, `ImageSizeEnabler`, `MenuIconEnabler`, `AlertEnabler`, `TrayEnabler`), whose method stores the handler in a `driver.Service` the backend's item reads, and an `Image` element's mount calls `ImageEnabler`, which makes the view's image, an interface, so its loading and decoding link only with an `Image`. The same holds in `core` for what an app turns on with a call: an Access's checks come with `ProvideAccess` (`runtime.access`), a tray icon's menus and panels with `NewTray` (`Tray.click`), SVG icon mounting with `ParseSVG`, overlay/modal placement and dismissal hooks with `Overlay`/`Modal`, navigation header layout/emission with `Stack`/`Screen`, canvas shading with a `ShaderPaint` (`shadeCanvases`), and restarting the program, with `os/exec`, with `Scope.Restart`, which takes the method of `driver.AppRestarter`, which `nsgo.Run` sets. A release of the none channel builds with `nsgo_noupdates`, which compiles the self-updaters and the update schedule away ([updates](updates.md#channels)). For release builds without plugins, `nsgo build` scans the app's NSGo-importing packages (skipping framework and third-party packages) and adds conservative opt-out tags (`nsgo_notailwind`, `nsgo_noselectionformat`, `nsgo_nocustomcursor`, `nsgo_noshader`, `nsgo_nokage`, `nsgo_nogrid`, `nsgo_noscancode`, `nsgo_nobuttonbusy`, `nsgo_nohost`, `nsgo_noauthsession`, `nsgo_nospeak`, `nsgo_nowebview`, `nsgo_noglass`, `nsgo_noimagedecode`) to omit subsystems whose `init()` chains or shared code the app does not reference; `nsgo_nokage` leaves `internal/shader` (and `go/parser`, `go/ast`, `go/scanner`) out when the app loads precompiled shader IR or compiles WGSL alone.
- A backend's hardware GPU device of no view links only with `gpu.HardwareRenderer`: the backend's `init` stores a value in `driver.GPUHeadlessHost`, and only `gpu.NewHardwareRenderer` calls its `driver.GPUHeadlessMaker` method, so the device and its shader writers stay unreachable elsewhere. Video frame decoding links the same way: each backend stores `driver.VideoFrameHost`, and only `core.ExtractVideoFrame` calls its `driver.VideoFrameExtractor` method.
- `gpu`'s pipeline shader translator (`gpu.TranslateShaderModule` and `gpu.PipelineCache`) selects shader backend translators by build constraint (`gpu/pipeline_translate_*.go`): app builds link only the target's native translators (MSL on Apple, HLSL on Windows, GLSL on Linux, Android and mini games, and GLSL ES and WGSL on the web), while `nsgocheck` (`nsgo test`), `nsgotest` and `nsgo_allshaders` link all four.
- Android's Go DNS resolver (`net.DefaultResolver`) is gated behind `nsgo_android_dns` (and `nsgodev`/`nsgotest`): `nsgo build` inspects the Android app's dependencies and adds `nsgo_android_dns` only when the app imports `net`, keeping `net` out of Android apps that do no Go networking of their own.
- What is large comes in by the app's own import, as code highlighting comes with `base/textview/highlight`, and formulas and diagrams with [NSGo Rich](https://github.com/nsgo-dev/nsgo-rich)'s isolated subpackages, `nsgo-rich/formula` and `nsgo-rich/diagram`, through `TextView`'s plugins.

`TestMinimalAppLinks` (`internal/moduletest/linked_test.go`) builds an app showing one text (`testdata/minimal`) for each target and fails when another package reaches one of `unlinked`'s optional packages, including Go's HTTP and TLS stack, the shader compilers, `canvas2d` and Go's image codecs on the web, and `net` on Android, or when it links any backend's shader, canvas, video, web view, native component or GPU view entry points (`featureSymbols`). `TestFeatureAppLinks` builds `testdata/features` to check that every target links them when an app constructs them, and `TestAndroidDNSLinks` checks `nsgo_android_dns`. `TestServiceAppLinks` builds `testdata/services`, which calls each such service, to check that each backend links its handling (`serviceSymbols`), and checks that `testdata/minimal`, built with `nsgo_noupdates`, links none of it and nothing that restarts the program. `TestTextViewAppLinks` builds a `ui.TextView` without plugins or `EmojiPicker` (`testdata/textview`) and fails when it links `base/internal/emoji` or `goldmark`. `TestUIAppLinks` builds an app of common `ui` controls (`testdata/uicommon`) and fails when it links `go.yaml.in/yaml/v3`, `goldmark`, `crypto/ed25519`, `ParseSVG`, `encoding/xml` (on mini programs), `golang.org/x/text` or `internal/cldr`'s date tables. `TestWebSVGLinksNoXML` builds `testdata/svgapp` (`core.Icon`, `core.SVGView`, `Drawing.DrawSVGIn` and `icons/lucide`) for `js/wasm` and fails when it links `encoding/xml` or `internal/driver.parseSVGTree`. `TestNetworkWatchersLinkOnUse` checks that native watcher methods and their bindings link only when the app reads network state. `TestPrecompiledShaderWebLinksNoParser` builds `testdata/shaderir` for `js/wasm` and checks that a web app using precompiled shader IR links GLSL emission and shader rendering without `go/parser`, `go/ast`, `go/scanner` or `internal/shader`.

The release build of an app showing one text went from 11.5 to 12.3 MB natively and 13.7 MB on the web to 7.5 to 8.1 MB and 10.3 MB with the earlier rules and the tool's smaller encoding/json ([packages](tool.md#packages)) (2026-11-10), and drops each unused backend subsystem and Android's DNS resolver further. As backends gained services it grew back to 11.6 MB on macOS arm64, which linking services on demand brought to 10.5 MB, and `examples/hello`'s from 12.4 to 11.0 MB (2026-12-05).

## A button, top to bottom

This follows a `base.Button` from an app to the Windows backend; another backend replaces only the Windows parts.

1. The app calls `nsgo.Run(Root)`, and `Root` returns a `base.Button`.
2. `internal/backend/run_windows.go` is the only `run` a Windows build has, so `nsgo.Run` reaches `windows.Run` through `backend.Run`.
3. `windows.Run` creates the window, which is an `engine.Platform`, and calls `engine.Start` with the app.
4. On the engine goroutine, `Button.Render` returns a `core.View` with the app's styles, its role and its handlers.
5. `core` resolves styles, prepares text through the window's `TextEngine` (DirectWrite), lays out and commits a `driver.MountBatch`.
6. `window.Mount` queues the batch (`internal/platform/queue`) and posts `wmApply` to wake the UI thread without waiting.
7. The UI thread applies the items to its retained views and draws them with Direct2D.
8. A press returns as a `driver.Event` through `Engine.Dispatch`; `OnPress` runs on the engine and leads to the next commit.

## Where a change goes

| Change | Layer |
| --- | --- |
| A look, a variant or a styled control | `ui`, or the app for what is its own |
| An unstyled component | A file of `base`, or a package under it if it is complex |
| What only phones or only desktops have | `mobile` or `desktop` |
| A new element or service | `core` and `internal/driver`, then every backend |
| A drawing or input bug on one target | `internal/platform/<target>`, then check the other backends |
| A new package | Its layer, with a rule in `layers` in `internal/moduletest/layering_test.go` |
