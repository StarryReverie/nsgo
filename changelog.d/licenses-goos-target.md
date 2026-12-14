### Changed

- `nsgo licenses` without `-target` collects notices for the desktop target `GOOS` and `GOARCH` name, so a cross `go build` such as a Nix package needs no `-target` of its own
