# NSGo architecture

NSGo is a Go port of the design of [Native Shell (NSH)](https://github.com/longbridge/nsh). A Go engine owns the reactive graph, the shadow tree, styles, layout and text. Each commit produces one batch of mount items, and a thin platform backend applies it to native views and runs what animates on its own frame clock. Sections below say what exists; the [roadmap](docs/roadmap.md) orders what is missing.

## Reference implementation

NSH, checked out beside the repository at its latest release ([contributing](docs/public/en/contributing.md#nsh)), is a reference, not a constraint ([principles](AGENTS.md#principles)): port its design rather than its code. [NSGo and NSH](docs/architecture/nsh.md) says what NSGo keeps, changes, adds and leaves out.

## Code map

Apps import the public packages; `internal/` holds the implementation, which only this module can import ([boundaries](#boundaries)).

| Package | NSH counterpart | Responsibility |
| --- | --- | --- |
| `nsgo` (module root) | `run_app`, `AppView` | `nsgo.Run` of a root view or of an app that opens its windows ([application](docs/architecture/application.md)), and `nsgo.NewView` in a host's window ([embedding](docs/architecture/embedding.md)), on the backend build tags pick (`internal/backend`) |
| `core` | `nsh-core` | The app's API: elements, styles, Tailwind classes, themes, the reactive graph and regions, services; the shadow tree, layout and text preparation |
| `base` | `nsh-base` | Unstyled components, a file each: controls, popups, navigation, panels and tables ([components](docs/architecture/components.md)) |
| `base/datatable`, `base/dock`, `base/plot`, `base/toast` | `nsh-base` | Complex components, a package each: a virtualized table, a dock, charts and toasts |
| `base/dragdrop` | — (NSH's component-local drags) | Application values dragged between views in one window, through the shared responder ([interaction](docs/architecture/interaction.md#in-app-drags)) |
| `base/commitgraph` | — | A Git history's revision graph: its layout, collapsed merges and a row's drawing ([commit graph](docs/architecture/components.md#commit-graph)) |
| `base/camera` | — | A plane the user pans and zooms around the app's content ([camera](docs/architecture/components.md#camera)) |
| `base/flow` | — | A directed diagram: its layered layout and orthogonal routes, for a camera to show ([flow diagram](docs/architecture/components.md#flow-diagram)) |
| `ui`, `ui/chat`, `ui/filepicker`, `ui/editor`, `ui/diff`, `ui/commitgraph`, `ui/flow`, `ui/richeditor`, `ui/terminal` | `examples/nsh-gallery-ui` | Styled components on `base`, a file each, a conversation, a file picker and the styled forms of `base/editor`, `base/diff`, `base/commitgraph`, `base/flow`, `base/richeditor` and `base/terminal` as packages ([themes](docs/architecture/themes.md#ui)) |
| `mobile`, `desktop` | `nsh/mobile`, `nsh/desktop` | What only phones have (the tab bar) and only desktops (the window, menus) |
| `web` | `nsh/web` | Scoped browser document metadata through `Head`, ignored by native and embedded hosts ([publishing](docs/public/en/web.md)) |
| `base/textview`, `base/textview/highlight` | `nsh-base`'s `text_view`, `highlight` | `TextView`: Markdown, HTML or the app's blocks, and its code highlighting ([text view](docs/architecture/textview.md)) |
| `base/terminal`, `ui/terminal`, `tools/libghostty` | — (Ghostty's libghostty-vt) | `Terminal` and its `View`, its styled form, local programs and remote byte streams with libghostty-vt loaded through purego or instantiated as browser WebAssembly, and the command building the library ([terminal](docs/architecture/terminal.md)) |
| `base/editor`, `base/diff` | `nsh-base`'s `editor`, `diff` | `Editor`, a code editor, and `DiffView`, the changes between texts or of a patch ([editor](docs/architecture/editor.md)) |
| `base/richeditor`, `ui/richeditor` | `nsh-base`'s `rich_editor` | `RichEditor`, a ProseMirror-style document with Tiptap's extensions, and its styled form ([rich editor](docs/architecture/richeditor.md)) |
| `base/internal/*` | `nsh-base`'s `syntax`, `window` | What `base`'s packages share: highlighting, the rows a virtualized view makes, part styles and sheets |
| `i18n`, `*/locales`, `internal/cldr` | — | The language the app shows, and what the code `nsgo` writes from a package's catalogs runs on, formatting by CLDR's data; `base`'s own catalogs ([languages](docs/architecture/languages.md)) |
| `icons/lucide`, `tools/lucidegen` | — (NSH loads SVG as images) | The bundled Lucide pack, an accessor per icon, and its generator ([icons](docs/architecture/icons.md)) |
| `audio` | `nsh`'s `Sound` and `AudioPlayer` | Overlapping, panned short sounds and streaming players on macOS, iOS, Windows, Linux, Android and the web, with shared state in `core` ([audio playback](docs/architecture/audio.md)) |
| `audio/stream` | — | Optional native audio input for authenticated HTTP media and application-owned seekable readers ([streamed sources](docs/architecture/audio.md#streamed-sources)) |
| `audio/sequence` | — | Continuous stereo PCM across prepared tracks, on one output's frame clock, with bounded lookahead and a WAV reader ([PCM sequences](docs/architecture/audio.md#pcm-sequences)) |
| `audio/voice` | — | Experimental synchronized full-duplex voice I/O (`voice.Open`) with OS 3A (AEC/NS/AGC) capability reporting and explicit raw-duplex fallback on macOS, iOS, Android, Windows, Linux and the web, `nsgotest` headless fake, and `ErrUnsupported` elsewhere ([full-duplex voice I/O](docs/architecture/audio.md#full-duplex-voice-io)) |
| `cloud` | — | Provider-neutral cloud key-value and file/snapshot storage: iCloud KV store and ubiquity files on macOS and iOS, Google Play Games Saved Games hook on Android, and isolated per-app in-memory testing in `nsgotest` ([cloud storage](docs/architecture/cloud.md)) |
| `gamepad` | — | Connected game controllers (`Pads`) and per-frame button and axis readings (`State`) in the W3C Standard Gamepad layout on macOS, iOS, Windows, Linux, Android and the web |
| `microphone` | — | Recording the default input (`Capture`) on macOS, iOS, Windows (WASAPI) and Linux (PulseAudio/ALSA), and WAV files (`RecordWAV`) on macOS, iOS, Windows, Linux and Android (in the runtime's foreground service, [Android recording](docs/architecture/android-recording.md)), reporting `ErrUnsupported` elsewhere |
| `screencapture` | — | Listing displays (matching `Env.Displays` IDs) and other apps' windows, streaming BGRA frames (`Frames`), interactive system-picker frame capture (`PickFrames`) and recording H.264/HEVC `.mov`/`.mp4` files (`Record`): ScreenCaptureKit (`SCContentSharingPicker`) and `AVAssetWriter` on macOS 14+, `Windows.Graphics.Capture` on Windows, XDG `org.freedesktop.portal.ScreenCast` + PipeWire/GStreamer on Linux, `getDisplayMedia` on the web, a per-app headless fake in `nsgotest`, and `ErrUnsupported` elsewhere |
| `camera` | — | Listing cameras (matching `Env.Cameras` IDs) and streaming real-time raw video frames (`NV12`, `I420`, `BGRA`, `RGBA`) across Tier 1 targets (AVFoundation, Media Foundation, XDG Camera Portal/GStreamer, Android Camera2/`ImageReader`, browser `MediaDevices`), with a per-app headless fake in `nsgotest` and `ErrUnsupported` elsewhere ([camera](docs/architecture/camera.md)) |
| `internal/audiosession` | — | iOS's one `AVAudioSession`, set by the highest level its holders ask for: videos, speech, `microphone` and audio's players and sounds ([sessions](docs/architecture/audio.md#sessions)) |
| `updater`, `updater/locales`, `updater/updatekey` | `nsh/updater` | Updating the app the way its platform and channel do: Sparkle, WinSparkle, the appcast `nsgo build` signs with the key `updatekey` reads, or the App Store ([updates](docs/architecture/updates.md)) |
| `widget` | — | Timelines of views that macOS and iOS widgets show, drawn by a SwiftUI extension the tool compiles, and Live Activities, which the extension draws on iOS and Android's runtime posts as Live Updates ([widgets](docs/architecture/tool.md#widgets)) |
| `keyboard` | — | Portable types, session proxy and options for system-level custom keyboard extensions and input methods (`nsgo.RunKeyboard`, `keyboard.Session`, `keyboard.Handler`) on iOS (`com.apple.keyboard-service`), macOS (`InputMethodKit`) and Linux (`IBus`), reporting `keyboard.ErrUnsupported` elsewhere ([keyboard extensions](docs/architecture/keyboard.md)) |
| `gameservices` | — | Provider-neutral platform game services: player sign-in, achievements, leaderboards and native Game Center / Play Games UI overlays, via `purego` GameKit on macOS/iOS/tvOS and Android's runtime bridge, reporting `ErrUnsupported` elsewhere ([game services](docs/architecture/gameservices.md)) |
| `attest`, `attest/appattest` | — | Device attestation: Apple App Attest (`DCAppAttestService`) and DeviceCheck (`DCDevice`) through `purego` and `objcblock`, Android Play Integrity Standard API through the runtime bridge, `ErrUnsupported` elsewhere, plus a stdlib-only Go verifier (`attest/appattest`) for servers ([device attestation](docs/architecture/attest.md)) |
| `miniprogram` | — | WeChat's and Douyin's mini program and mini game host APIs: launch options, sharing, hosted data and the friend ranking drawn by an open data context, ads, virtual payments, subscribe messages and the game club button, over the runtime's `nsgoMP.host`, gated by `Env.HasMiniProgramAPI` and reporting `ErrUnsupported` elsewhere ([mini programs](docs/architecture/miniprogram.md#host-apis)) |
| `apple` | — | What an app calling an Apple framework NSGo does not wrap needs on macOS, iOS, tvOS and watchOS: GC-safe Objective-C blocks, the main thread and autorelease pools, forwarded to `internal/platform/objcblock` and `internal/platform/apple` and empty on other targets ([native code](docs/public/en/native-code.md#macos-ios-and-tvos)) |
| `nativeext` | — | Versioned in-process desktop native extension ABI (`nsgo_nativeext_entry_v1`, `include/nsgo_nativeext.h`), YAML manifest & integrity verifier, opaque handle tables, engine-goroutine callback scheduling via `core.Scope.Post`, and purego/syscall loaders for macOS, Windows and Linux, reporting `ErrUnsupported` elsewhere ([native extensions](docs/architecture/native-extensions.md)) |
| `nsgotest` | `nsh-testing` | App tests, headless or on a platform, and the agent `nsgo dev -automation` drives a running app through ([testing](docs/architecture/testing.md)) |
| `automation` | — | Registers app-defined MCP tools for Go apps and libraries ([automation](docs/architecture/tool.md#automation)) |
| `devtools`, `devtools/locales` | — | Plugin-style in-app DevTools hub and debug panel (floating dock pill, grouped dock rail, Elements, State, Profiler, Causal, Logs, command palette, messages, shared state and custom plugins) that runs without a dev server and strips out of release builds ([tool](docs/architecture/tool.md#dev-loop)) |
| `internal/automation` | — (MyGo's `plugins/automation`) | The requests the nsgo tool sends a running dev build's agent ([automation](docs/architecture/tool.md#automation)) |
| `internal/testhost` | `nsh-testing`'s agent | A backend's test host for `nsgotest`: the main thread, native input, screenshots |
| `internal/appcast` | — | The update feed format and build ordering shared by the tool and the backends ([updates](docs/architecture/updates.md)) |
| `internal/appstartup` | — | Packaged startup identities shared by the tool and native backends without linking the runtime |
| `internal/processstart` | — | The OS or browser launch timestamp used by `core.ProcessStart`, without a backend |
| `internal/mimeinfo` | — | Fixed extension/MIME tables shared by packaging and the driver, independent of the host's database |
| `internal/driver` | `nsh-core`'s mount protocol | The mount protocol, events and `TextEngine`; what every backend runs, such as the `Animator` |
| `internal/devtools` | — | What DevTools read from a running app's trees and send them; `core` draws their overlay, the layout audit's included ([tool](docs/architecture/tool.md#dev-loop)) |
| `internal/layout` | Taffy | Block, flexbox and grid layout, checked against Taffy's fixtures |
| `internal/colorspace` | — (Material Color Utilities' CAM16 and HCT) | The color math the module shares: sRGB's transfer function and luminance, and OKLab, OKLCH and HCT conversions with gamut mapping |
| `internal/shader`, `internal/shader/wgsl`, `internal/shaderir` | — (a fork of Ebitengine's Kage); `nsh-core`'s `shader` | The shader compilers: Go's syntax and WGSL checked into an IR, written as MSL, GLSL or HLSL ([shaders](docs/architecture/shaders.md)) |
| `internal/engine` | `nsh-engine` | The engine goroutine: a mailbox, a batch per commit, storage files, the performance monitor |
| `internal/platform/tui` | `nsh-platform-tui` | Terminal cells, fixed-grid text and terminal input under the `nsgotui` tag ([terminal backend](docs/architecture/terminal.md#backend)) |
| `internal/platform/<target>` | `nsh-platform-*` | Native view mounting, text engine and input for one target |
| `internal/platform/*` | Platforms' shared code | What backends share: `apple` for macOS and iOS, `privacy` for their permissions, which `microphone` shares too, `webstyle` and `canvas2d` for the web and mini programs, `loopback` for desktops' sign-in redirects, images ([images](docs/architecture/images.md)), picked photos, process readings, update checks |
| `examples/gallery` | `examples/gallery` | NSH's gallery in Go, with headless tests; the website runs its web build |
| `examples/previews` | | The docs' component examples, one demo per marked code block, in one web build the website mounts per block |
| `examples/embedded`, `examples/embed-*` | `examples/embed-*` | An app to embed, and desktop, iOS and Android apps and a web page embedding it |
| `examples/gallery-miniprogram` | — | The gallery for mini programs: the components they show, on `base` in `ui`'s look, small enough for their 2 MB package, with tests |
| `examples/minigame` | — | Catch the Star, the smallest mini game: a star to tap for 20 seconds, the best score in storage and no network, built for WeChat and Douyin, with tests |
| `examples/orbit` | — | Six live native views on a ring in perspective, one animated angle turning the cards, a floor dial shader and the header, with tests |
| `examples/feed` | — | An adaptive Material 3 community reader UI showcasing fade-through destinations, spring-swiped category tabs with a frame-clock indicator, layered parallax push/pop page transitions, a resizable master-detail split, and an interactive drag-to-dismiss bottom sheet, with tests |
| `examples/widgets` | — | A counter whose macOS and iOS widgets show its count in each family, and whose Live Activity changes it, with tests |
| `examples/keyboard` | — | A companion app and cross-platform Pinyin demo input method (`examples/keyboard/cmd/keyboard`) packaged for iOS, macOS and Linux, with `nsgotest.StartKeyboard` tests |
| `examples/appclip` | — | A café whose iOS App Clip, a package of its own, orders at the table its link names, with tests |
| `examples/hello` | — | A greeting in English and Chinese, built for every target but mini programs, whose 2 MB it is past, and an App Clip greeting the name its link gives, to try the packages and installers, with tests |
| `examples/nativeext` | — | A desktop host exposing command and declarative UI contribution points to an in-process C native extension (`plugin/wordcount.c`), with lifecycle tests |
| `examples/a11ycanvas` | — | The release-gate screen-reader fixture: a `Canvas` of `CanvasNode` controls (slider, tri-state checkbox, disclosure, disabled, busy, polite and assertive live regions, scroll/dismiss) and the buttons the [checklist](docs/architecture/accessibility.md#release-gate-real-screen-reader-verification-checklist) presses, with tests |
| `targets` | — | The build target names `nsgo` accepts and their group expansion (`all`, `tui`, `miniprogram`, bare OS names), shared with external tools |
| `toolplugin` | — | The contract of the tool's plugins, the Go tools an app's `go.mod` pins that join `build`, `dev`, `check` and `test` ([plugins](docs/architecture/tool.md#plugins)) |
| `project` | — | `nsgo.yaml`'s typed configuration (`Config`), strict loader (`Load`) with validation and defaults without network or Git calls, and effective channel resolution (`Channel`), shared by `cmd/nsgo` and external tools |
| `cmd/nsgo` | `nsh-cli` | The `nsgo` tool, run on an app's `nsgo.yaml` ([tool](docs/architecture/tool.md)), with `nsgo mcp` serving agents MCP; `apk` signs Android packages in Go, `authenticode` signs Windows images and MSIX packages in Go, and `install` holds the scripts installing a release from GitHub |

[nsgo-dev/game](https://github.com/nsgo-dev/game) is the companion repository for Go games built on NSGo's public API. The [games roadmap](docs/roadmap.md#games) tracks its 2D and 3D goals and the NSGo primitives they need. [nsgo-dev/nsgo-tsx](https://github.com/nsgo-dev/nsgo-tsx) is the one for apps written in TSX, with their signed packages and sandbox, joining the tool as a [plugin](docs/architecture/tool.md#plugins).

## Platforms

Every target builds on macOS with Go; iOS, tvOS and watchOS also need Xcode, and x86_64 Android an NDK's clang. Targets and major feature areas are classified into **Tier 1**, **Tier 2** and **Experimental** levels in [`support-tiers.yaml`](support-tiers.yaml) with explicit CI, testing, performance, compatibility, accessibility and release-blocking gates ([support tiers](docs/architecture/support-tiers.md)); **Experimental** targets and features never block core stable releases.

| Target | Tier | Release gate | Package | Reaches the system through | Status |
| --- | --- | --- | --- | --- | --- |
| macOS | Tier 1 | Blocking | `internal/platform/macos` | purego and the Objective-C runtime; `CGO_ENABLED=0` | Runs |
| iOS | Tier 1 | Blocking | `internal/platform/ios` | The same; cgo only to link with Xcode's linker, and for an embedded framework's one export | Runs in the simulator and on devices; App Clips in the simulator |
| Android | Tier 1 | Blocking | `internal/platform/android` | A Go executable the prebuilt Java runtime starts and talks to over pipes | Runs on arm64 devices and x86_64 emulators |
| Windows | Tier 1 | Blocking | `internal/platform/windows` | `syscall` and COM: Direct2D, DirectWrite, WebView2, Media Foundation | Runs |
| Linux | Tier 1 | Blocking | `internal/platform/linux` | GTK 4, Pango and Cairo loaded with purego; WebKitGTK and GStreamer | Runs |
| Web | Tier 1 | Blocking | `internal/platform/web` | `syscall/js` in WebAssembly; DOM elements | Runs |
| tvOS | Tier 2 | Non-blocking | `internal/platform/ios` | iOS's backend linked with tvOS's SDK (Go's `GOOS=ios`), the remote moving a focus | Runs in the simulator |
| watchOS | Tier 2 | Non-blocking | `internal/platform/watchos` | A SwiftUI host the tool links into the Go executable (`GOOS=ios`, arm64 alone: Series 9, Ultra 2 and later), each view a node Go draws into with Core Graphics | Runs in the simulator |
| Terminal | Experimental | Non-blocking | `internal/platform/tui` | tcell in pure Go on macOS, Windows and Linux; `nsgotui` | Cell text, views, editing and input; [limits](docs/architecture/terminal.md#backend) |
| Mini programs: WeChat, QQ, Alipay, Douyin | Experimental | Non-blocking | `internal/platform/miniprogram` | `syscall/js` in WebAssembly in the logic layer; a runtime that hands the render layer a tree of views with `setData`, through each platform's APIs and markup | Runs in a stand-in host, unchecked in the platforms' tools, and larger apps exceed the platforms' 2 MB package |
| Mini games: WeChat, Douyin | Experimental | Non-blocking | `internal/platform/miniprogram` with `nsgominigame` | The same WebAssembly, with Go painting every view onto the game's screen canvas, through WebGL 2 when the game compiles shaders | Neither platform's tool has run one yet |
| HarmonyOS | Experimental | Non-blocking | `internal/platform/harmonyos` | `GOOS=js/wasm` in ArkWeb under an ArkTS host, which draws what it mounts with ArkUI `FrameNode`s | Runs on emulators, with optional HAP signing |

A mini program runs the engine in its logic layer, which has no DOM: text breaks into lines there on an offscreen canvas's widths, and the render layer draws views and lines where they were placed ([mini programs](docs/architecture/miniprogram.md)). Android runs the app as a second process because Go builds Android shared libraries only with cgo and the NDK, and executables without cgo for arm64 only. iOS forbids child processes, so it links in-process with Xcode. watchOS has no public UIKit or Core Animation, so its views are SwiftUI's in `cmd/nsgo/watch/Host.swift`, which places, clips and scrolls them; Go keeps their state, hit-tests touches, runs what animates on the host's frames, and builds only the views within a screen of what each scroll view shows, as a watch has the memory for a screen's views, not a page's.

## Boundaries

Packages import only downward, which `internal/moduletest/layering_test.go` checks on every target; [package layers](docs/architecture/layers.md) holds the graph and the rules for each layer.

- Each API has one home, `base`'s components have no look and `ui`'s are `base`'s in one ([principles](AGENTS.md#principles), [components](AGENTS.md#components)).
- The main thread waits for the engine in bounded platform paths. A resized macOS, Windows or Linux window waits up to 16 ms for layout; the backend applies its queued commit before returning to the system's drawing path. AppKit's synchronous save delegate waits up to five seconds for a preflight answer, which the backend delivers before queuing the mount batch. The engine never touches main-thread-only UI objects.
- What animates runs on the platform's frame clock, which stops when idle: the engine sends transitions and animated values once, never a commit per frame ([animation](docs/architecture/animation.md)).
- The reactive graph belongs to the engine goroutine and never locks; other goroutines reach it through `Scope.Post`.
- Text is prepared and laid out on the engine side through a platform `TextEngine`; the main thread only draws the result.
- One engine is one app with no global state, so a host app embeds several; its windows are surfaces of that engine, a tree each.
- Go code, an app's and its components', is trusted native code; only TSX, now nsgo-tsx's, is signed, sandboxed and held to capabilities (decided by the user, 2026-11-08).
- Layout (`internal/layout`) ports Taffy 0.15's algorithms step by step and passes every Taffy fixture that applies to NSH's features.

## Tool

`nsgo` is the only build entry point; it shells out to `go` and Xcode's tools ([tool](docs/architecture/tool.md)).

- Targets name an OS and an architecture (`macos_arm64`, `windows_x64`). Universal macOS apps and dual-ABI Android App Bundles combine their architecture builds in one package.
- Plugins, Go tools the app's module pins and its `nsgo.yaml` enables, join `build`, `dev`, `check` and `test` ([plugins](docs/architecture/tool.md#plugins)), such as nsgo-tsx's, which compiles an app's TSX ahead into its package, so the tool links none of it.
- A package's catalogs compile to Go committed beside them, so apps parse no catalog and `go build` needs no tool.
- Desktop installers are written in Go: Linux packages, the native Windows setup and uninstaller, and disk images' layouts, with `hdiutil` for the image ([installers](docs/architecture/tool.md#installers)).

## Core flows

**Render.** Components run once and bind signals to element parts; regions (`Show`, `Each`, `Dynamic`, `Catch`) rebuild only their span. A commit resolves styles, prepares text, lays out and sends what changed as one `MountBatch` ([core](docs/architecture/core.md)).

**Mount.** The platform receives the batch with a single hop to its main thread and applies the items in order. Services answer with events ([services](docs/architecture/services.md)).

**Input.** Native gestures become engine events, queued without blocking; their handlers run on the engine and lead to the next commit.

## Open questions

Record a design question here, and confirm the answer with the user before choosing it.

- **Implicit presentations in `ui`.** `ui.Dialog`, `ui.NumberInput` and `ui/commitgraph.View` still swap their form on touch screens or by width ([device differences](docs/architecture/device-differences.md#presentation)), while menus, dropdowns and `dock.Area` take the form the app sets, popups and docked panels by default, and `ui` adds no choice of its own (decided by the user, 2026-11-12). Make `ui`'s a field the app sets too?
- **Texts drawn into one layer on Apple platforms.** Core Animation spends about 10 µs a frame on each text layer that changes, so a table of 600 numbers changing every frame holds about 90 fps at 120 Hz on a Mac ([performance](docs/architecture/performance.md#keeping-frames-cheap), #51). Drawing a container's texts into one layer of its own reached 135–143 fps in #51's measurements, but its texts would no longer stack, clip, fade, move or transform as their views do, and with few texts it cost about 30 MB more. Draw texts so, and when?
- **Bluetooth's first contract.** The [Bluetooth Low Energy](docs/architecture/bluetooth.md) design ([#58](https://github.com/nsgo-dev/nsgo/issues/58)) leaves five choices to an answer: is the first API central-only, or do advertising and the peripheral role join it; does a second scan replace the first or fail; do operation IDs and the negotiated MTU and write limits reach the public API or stay backend details; is Bluetooth one `AccessBluetooth` capability or separate scan and connect grants; and which background guarantees follow [#12](https://github.com/nsgo-dev/nsgo/issues/12): restored connections, scans, notification delivery, or all three under separate policies?
- **Sizes on a TV.** `ui`'s sizes are constants on every device, but a TV is read from across a room. Since `core` scales nothing by device, does `ui` take larger sizes on a TV, or leave them to the app ([roadmap](docs/roadmap.md#apple-tv))?
- **Remote push.** [Remote push](docs/architecture/remote-push.md#open-decisions) is designed but not built. Decision 2 is settled (decided 2026-12-09, [#3111](https://github.com/nsgo-dev/nsgo/issues/3111)): FCM stays with `-embed` Gradle hosts and standalone `nsgo build` APKs ship no prebuilt FCM adapter. Four choices remain: the public API's shape, whether a background push runs app code with no view, whether data delivery takes a capability of its own beside `AccessNotifications`, and which provider metadata the API exposes, a press's ID among it. Which answers?
- **Scenes an iOS app opens.** Each scene beyond an iPad app's first shows the main view in a tree of its own, opened as the user opens a window ([application](docs/architecture/application.md#ios)). An app opening a scene itself (`requestSceneSessionActivation`), showing a given view or document in it, and getting back what each scene showed through its session's user activity (`stateRestorationActivity`) need public API: does `desktop.OpenWindow` open a scene on an iPad, or does `mobile` take a scene API of its own, and what does a scene carry to say what it shows?
- **Contacts and calendar.** [The design](docs/architecture/contacts-calendar.md#open-decisions) for #57 waits on five answers: whether the first release writes contacts and events or only picks and reads, whether contacts and calendar are separate capabilities and how contacts' limited and calendars' write-only access read through `core.Permission`, which contact fields, recurrence forms and attendee data are stable across platforms, whether the calendar reports the provider's changes or apps query again, and whether provider IDs are strings or handles that expire with an engine. Which, before building it?

## Verification

`core`, `internal/driver` and `internal/engine` have headless tests; apps test themselves with `nsgotest`, and `nsgo test -target` runs them on each backend with its native input. The Windows and Linux backends' tests open a real window and check input, services and pixels. [`platform-capabilities.yaml`](platform-capabilities.yaml) and `nsgotest.RunBackendContract` define and verify the cross-platform capability matrix and shared backend contracts ([platform capabilities](docs/architecture/platform-capabilities.md)).

## Subjects

| Document | Read before changing |
| --- | --- |
| [Package layers](docs/architecture/layers.md) | A package's imports, or where new code belongs |
| [Support tiers](docs/architecture/support-tiers.md) | Tier 1, Tier 2 and Experimental platform/feature levels (`support-tiers.yaml`), quality gates, release blockers, ownership and module-extraction boundaries |
| [API stability](docs/architecture/api-stability.md) | Public package tiers (`api-stability.yaml`), deprecation rules or breaking API changes |
| [Platform capabilities](docs/architecture/platform-capabilities.md) | The 12-target capability matrix (`platform-capabilities.yaml`), fallback contracts or shared backend contract tests |
| [Accessibility](docs/architecture/accessibility.md) | The 12-target accessibility capability matrix (`accessibility-capabilities.yaml`), `CanvasNode` semantic-tree contract or screen-reader verification checklist |
| [Core](docs/architecture/core.md) | The graph, elements, regions, layers, commit, storage or the mount protocol |
| [Reactive props](docs/architecture/reactive-props.md) | The `X`/`XFunc` twin-field design decision, benchmarks, and `textFuncExceptions` burn-down plan |
| [Styles](docs/architecture/styles.md) | `Style` or how a backend draws a view |
| [Themes](docs/architecture/themes.md) | Themes, theme files or the gallery's look |
| [Text](docs/architecture/text.md) | Text, a `TextEngine`, `Input` or selection |
| [Scrolling](docs/architecture/scrolling.md) | `Scroll`, `List` or a scroll view |
| [Interaction](docs/architecture/interaction.md) | Accessibility, pointers, focus, touches, gestures or drops |
| [Services](docs/architecture/services.md) | A service, a menu, the desktop window or the app's lifecycle |
| [Cloud storage](docs/architecture/cloud.md) | `cloud`, iCloud KV/ubiquity files, Play Games saved games, entitlements or `nsgotest` cloud simulation |
| [Remote push](docs/architecture/remote-push.md) | Remote notification tokens, payload delivery or provider adapters |
| [Contacts and calendar](docs/architecture/contacts-calendar.md) | Contacts, calendars, events or their permissions, which are designed and not built |
| [Location and motion](docs/architecture/location-motion.md) | Location fixes, motion samples or sensor permissions |
| [Picture in Picture](docs/architecture/picture-in-picture.md) | Video Picture in Picture on iOS, tvOS, macOS and the web, or iOS custom content |
| [Android floating windows](docs/architecture/android-floating-windows.md) | Android system overlays, service ownership or overlay permissions |
| [Foldable displays](docs/architecture/foldable.md) | Hinge geometry, reserved regions or a hinge's state in the environment |
| [Mention completion](docs/architecture/mention-completion.md) | `core.Suggest`, `base.SuggestList` or Composer's mentions |
| [Android recording](docs/architecture/android-recording.md) | Long-running microphone capture, foreground services or level metering |
| [Bluetooth Low Energy](docs/architecture/bluetooth.md) | Bluetooth central sessions, GATT operations or platform permissions |
| [Updates](docs/architecture/updates.md) | `updater`, an update check, the updaters `nsgo build` bundles or a release channel |
| [Application and windows](docs/architecture/application.md) | `nsgo.Run`, the windows, panels and tray icons an app opens, global shortcuts or shutdown |
| [Hosted views](docs/architecture/native-views.md) | `WebView`, `Video` or `Native` components |
| [Audio playback](docs/architecture/audio.md) | The `audio` package, its native players and audio-session sharing |
| [Camera frame streaming](docs/architecture/camera.md) | The `camera` package, Tier 1 backends, Android's bounded `Camera2`/`ImageReader` bridge and `nsgotest`'s fake |
| [Game services](docs/architecture/gameservices.md) | The `gameservices` package, GameKit / Play Games hooks and `nsgotest`'s fake |
| [Device attestation](docs/architecture/attest.md) | `attest`, `attest/appattest`, Apple App Attest / DeviceCheck, Android Play Integrity and `nsgotest`'s fake |
| [Images](docs/architecture/images.md) | How backends load, cache, decode or play images |
| [Canvas](docs/architecture/canvas.md) | `Canvas`, `Drawing` or a backend's canvas player |
| [Animation](docs/architecture/animation.md) | Animated values, layout animations or a backend's frame clock |
| [Shaders](docs/architecture/shaders.md) | `Shader`, the shader compiler or a backend's shader view |
| [GPU view](docs/architecture/gpu.md) | The planned `gpu` package, vertex/fragment shader IR extensions or a backend's 3D GPU surface (designed, not yet built) |
| [Components](docs/architecture/components.md) | A component in `base`: controls, popups, resizable panels or the dock |
| [Device differences](docs/architecture/device-differences.md) | A component that changes by device, input or width |
| [Text view](docs/architecture/textview.md) | `TextView`, its parsers, parts or highlighting |
| [Text-level search](docs/architecture/text-search.md) | Document matches, search highlights or shared find state |
| [Editor](docs/architecture/editor.md) | `Editor`, `DiffView` or their highlighting |
| [Rich editor](docs/architecture/richeditor.md) | `RichEditor`, its kernel, extensions or formats |
| [Terminal](docs/architecture/terminal.md) | `base/terminal`, its emulator binding or pseudo-terminals |
| [Languages](docs/architecture/languages.md) | `i18n`, a package's catalogs or the code `nsgo` writes from them |
| [Icons](docs/architecture/icons.md) | SVG parsing, `core.Icon` or the Lucide pack |
| [Performance](docs/architecture/performance.md) | The performance monitor, a frame clock or a per-frame path |
| [Embedding](docs/architecture/embedding.md) | `nsgo.NewView`, the host channel or `-embed` packages |
| [Android engine and view lifetime](docs/architecture/android-lifecycle.md) | `NsgoEngine`, `NsgoView`'s attach and detach, or Android embedding in services and several Activities |
| [Mini programs](docs/architecture/miniprogram.md) | The mini program backend, its runtime, the `miniprogram_*` and `minigame_*` targets or package `miniprogram` |
| [HarmonyOS](docs/architecture/harmonyos.md) | The ArkTS host, the render layer or the `harmonyos` target |
| [Testing](docs/architecture/testing.md) | `nsgotest`, its steps or a backend's test host |
| [Tool](docs/architecture/tool.md) | `nsgo`: the dev server, tests on targets, packages or signing |
| [Native extensions](docs/architecture/native-extensions.md) | `nativeext`, the versioned in-process desktop C ABI, YAML extension manifests, handle ownership or resident unload semantics |
| [Keyboard extensions](docs/architecture/keyboard.md) | `keyboard`, system custom keyboards and input methods on iOS, macOS and Linux, `nsgo.yaml`'s `keyboard` section or `nsgotest.StartKeyboard` |
| [TSX](docs/architecture/tsx.md) | TSX, signed packages or the sandbox, which nsgo-tsx holds |
| [NSGo and NSH](docs/architecture/nsh.md) | Porting NSH's work, departing from it or moving to its next release |
