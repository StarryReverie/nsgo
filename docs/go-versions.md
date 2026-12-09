# Go versions

NSGo builds with one Go version: the newest patch of the newest minor. Go ships a minor every February and August, and keeps security fixes in the two newest minors, so the newest patch always carries every fix Go has published.

## Supported versions

| State | Version | What it means |
|-------|---------|---------------|
| Supported | 1.27.4 | `go.mod`'s `go` line; every blocking build and test; every release |
| Certifying | none | the next minor, tested by a canary that blocks nothing |
| Deprecated | none | a minor the floor left, documented for 30 days |
| Unsupported | 1.26 and older | an app that declares the floor selects it through `GOTOOLCHAIN` |

A move changes this table, `go.mod`, `benchmark/go.mod`, the fixture modules under `internal/testhost/testdata`, `minGo` in `cmd/nsgo/doctor.go`, which `nsgo init` and the Windows installer write, and every page that states the requirement in one commit. `TestGoVersions` fails while any of them disagrees.

## Rules

- **Patch.** Raise the floor within 7 days of a release, and within 24 hours when its notes name a security fix. A patch changes no language or API behavior, so it needs no observation.
- **Minor.** Start the canary when the new minor becomes Go's stable release. Certify it after its first patch ships and 14 days after its release, whichever is later, and raise the floor then.
- **CVE.** Raise the floor to the release that carries the fix and ship NSGo in the same window. When only a newer minor carries the fix, move the floor there. When no release carries a fix, record the reachable path and the mitigation in the issue and the release notes.
- **Floor.** The `go` line is the floor, and it is also what an app built on NSGo requires. Add no `toolchain` line: it would raise every consumer to one exact toolchain and defeat the switch.
- **Modules.** `benchmark/go.mod` and the fixture modules stay at or above the root floor.

## What a move declares

- While a minor is certifying, the requirement pages state the supported floor alone. This table names the certifying version and the day its canary started.
- A move lands as one commit: the `go` line, `minGo`, the requirement strings in every language, `README.md`, `docs/readme/README.*.md`, this table, and a changelog entry.
- The changelog entry names the new floor and says that an app declaring it selects it through `GOTOOLCHAIN` automatically, unless that variable names a fixed toolchain, in which case the floor must be installed. An app whose `go.mod` still names an older Go line raises it once with `go get` or `go mod tidy`.
- The release notes of the first release after a move state the floor.
- A minor the floor left is deprecated for 30 days: documented, not tested, and no fixes accepted. A patch the floor left is replaced at once, as patches are cumulative.

## Enforcement

`TestGoVersions` proves that the modules, the tool's minimum, this table and every requirement page name one floor, and that no module sets a toolchain.

| Check | Where | What it proves |
|-------|-------|----------------|
| Older consumer | `check.yml`, inside the required `Build and vet` | an app that declares the floor builds on an install one minor older, which selects the floor through `GOTOOLCHAIN` |
| Vulnerabilities | `go-versions.yml`, daily and on main's pushes that change `go.mod` or `go.sum` | `govulncheck` finds no reachable known vulnerability |
| Go canary | `go-versions.yml`, daily | the newest stable Go vets and tests NSGo while it is newer than the floor, without blocking a pull request |
| Go release watch | `go-versions.yml`, daily | an issue opens for a patch of the floor's minor and for a newer minor, and is retitled when a newer release replaces the one it names, so nobody has to watch go.dev |

## Review

Move the floor when Go publishes: a patch within the window above, a minor once its canary certifies it. The watch opens the issue; the supported table names the version to move to.
