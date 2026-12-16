---
title: Images and icons
description: Show pictures from URLs, resources, bytes or pixels, and draw icons.
group: Core concepts
order: 24
---

## A picture

`core.Image` shows a bitmap or SVG from a URL, a file, the app's resources or bytes. The platform loads, decodes and caches it in the background.

```go
core.Image{
	Source: core.Src("https://example.com/cover.jpg"),
	ResizeMode: core.Cover,
	Style: core.Style{Width: core.Pt(160), Height: core.Pt(100), CornerRadius: 12},
}
```

- `ResizeMode`: `core.Cover` fills and crops, `core.Contain` fits, `core.Center` keeps the natural size.
- `TintColor` recolors, `BlurRadius` blurs, `ObjectPosition` aligns.
- `Sampling: core.ImageSamplingNearest` keeps pixel art crisp.
- Give the image a size, or a size in its source: without one it is 0 by 0.
- GIF, WebP and APNG animations play by default; set `Still: true` to decode only the first frame without playing frame animations, or `StillFunc` to follow state, as a list row reused for another picture does. SVGs stay sharp at any size.
- `core.RasterizeSVG` draws an SVG document into premultiplied RGBA pixels at a fixed size (up to 8192 per side and 16 Mi pixels total, omitting `<text>`), fitted according to its `preserveAspectRatio`, in plain Go off the main thread, for `core.ImageSource.Pixels` to show.

## Resources

Files under `resources/` ship with the app. Load one with `asset:`; `Scales` picks `@2x` and `@3x` files for the screen:

```go
core.Image{Source: core.ImageSource{
	URI:    "asset:images/cover.png",
	Scales: core.ScalesOf(1, 2, 3),
}}
```

- `Placeholder` shows while loading, and `FadeDuration` fades the picture in.
- `OnLoad` and `OnError` follow the load.
- `cx.PrefetchImage` downloads ahead; `cx.ImageSize` reads a size without showing.
- `cx.SetImageCacheLimit` sets the memory cache, 32 MiB by default.
- `MaxPixels` caps the longer side an image decodes at, in pixels, on Apple targets (`0` leaves it to the view's size).

## Frames the app draws

`Pixels` shows an `*image.RGBA` the app writes, such as a video decoder's or emulator's frames, with no encoding. Write into the same buffer and bump `Version` for each frame:

```go
frame := image.NewRGBA(image.Rect(0, 0, 960, 540))
version := core.NewSignal(cx, uint64(0))
var tick func(time.Time)
tick = func(at time.Time) {
	if decoder.WriteDue(at, frame) { // writes the next frame into frame.Pix
		version.Set(version.Get() + 1)
	}
	cx.RequestAnimationFrame(tick)
}
cx.RequestAnimationFrame(tick)

core.Image{ResizeMode: core.Contain, SourceFunc: func() core.ImageSource {
	return core.ImageSource{Pixels: frame, Version: version.Get()}
}}
```

`core.Canvas` and `core.Shader` take pixels the same way.

## Compressed textures

`core.ImageSource.Compressed` carries a block-compressed texture (`BC1`, `BC3`, `BC7`, `ETC2` RGB8/RGBA8 linear and sRGB, or `ASTC` 4×4 linear and sRGB) with optional mip levels, and `ImageSource.Data` or `URI` also recognizes Khronos KTX 2.0 (`.ktx2`) containers with uncompressed or zlib-compressed payloads:

```go
atlas := core.ImageSource{
	Compressed: &core.CompressedImage{
		Format: core.CompressedASTC4x4UnormSRGB,
		Width:  2048,
		Height: 2048,
		Data:   astcBlocks,
	},
}
```

- `core.Image`, `core.Canvas` (`DrawImage*`, `DrawTintedImage*`, `DrawAtlas`, `DrawVertices`), `core.Shader` and `gpu.Device.CreateTextureFromImage` accept compressed sources like any other image.
- Backends whose GPU supports the format upload the blocks natively (Metal on Apple targets, OpenGL ES 3.0 on Android, WebGL 2 for shaders and shaded canvas ops on the web), avoiding a full RGBA expansion in memory; unsupported formats and CPU-drawn backends decode level 0 to RGBA once and cache it.
- `cx.ImageSize` answers a `Compressed` source immediately from its dimensions, and `cx.KeepImage` pins it in the backend's image caches.

## Capture a view

`cx.Capture(&ref, done)` gives PNG bytes of a mounted view, or of the whole window with `nil`. It includes canvases, shaders and native views, on every platform but mini programs, HarmonyOS and watchOS. To share it, write it to a file in the cache folder and pass it to `core.ShareOptions.Files`.

A web view's `Ref.Snapshot(core.WebSnapshot{FullPage: true}, done)` renders its whole page, even when it is off screen.

## Icons

`core.Icon` draws an SVG in the current text color, as tall as the font size:

```go
core.Icon{SVG: lucide.Search, Style: core.Style{FontSize: 20}, Label: "Search"}
```

`icons/lucide` has every Lucide icon, such as `lucide.ArrowUpRight`. An icon is hidden from screen readers unless `Label` names it.

## The styled image

`ui.Image` puts a picture in a rounded frame, with a placeholder while loading and an icon if it fails:

```go
ui.Image{
	Source:      core.Src("asset:images/cover.png"),
	Label:       "Cover",
	ResizeMode:  core.Cover,
	AspectRatio: 16.0 / 9.0,
	Placeholder: ui.Skeleton{Style: core.Style{Height: core.Pt(180)}},
}
```

With `Source.Pixels`, `ui.Image` shows the pixel buffer immediately, without a placeholder or load events. Its dimensions set the aspect ratio unless you supply `AspectRatio` or `Source.Size`.

## GPU textures

In a GPU view, `gpu.Device.CreateTextureFromSource(cx, src, desc, done)` decodes an `asset:`, URL, file or `Data` image with the platform's decoder off the frame loop (using `createImageBitmap` on the web so pixels never enter the wasm heap, `CGImageSource` on Apple, `BitmapFactory` on Android, and `imagedecode` on Windows and Linux), uploads it to a 2D texture, and invokes `done` on the engine goroutine. On a [standalone renderer](testing.md#drawings-without-a-window), call the renderer's `WaitIdle` to receive the result.

Set `Format` to `gpu.FormatRGBA8UnormSRGB` for sRGB sampling, `AlphaMode` to `gpu.AlphaPremultiplied` (default) or `gpu.AlphaStraight`, and `GenerateMipmaps: true` for mipmaps. Fetch and decode failures wrap `core.ImageNetwork` and `core.ImageDecode`.
