### Added

- `nsgo licenses [-target T] [-o FILE] [-overlay DIR] [dir]` writes the app's third-party license notices without building, for plain `go build` packages (such as Nix): `-o` writes the notices text (standard output by default) and `-overlay` writes `zz_nsgo_notices.go` and `overlay.json` into a directory outside the app package, so `go build -overlay DIR/overlay.json` embeds them in `core.ThirdPartyNotices()`
