# Starter libraries

`libraries/` contains a small set of popular Arduino libraries installed
through `arduino-cli lib install`. It is committed to the repository so builds
work without network access.

`core-<goos>-<goarch>.tar.gz` is a snapshot of `packages/` and `inventory.yaml`
produced by `arduino-cli core install` (platform-specific, since the toolchain
binaries differ per OS/arch). Snapshots for Windows and Linux are committed to
the repository. At runtime `SeedStarterCore` extracts the matching archive into
the isolated data directory once per installation (existing files are left
untouched), so sketches compile without any network access.

To update these artifacts run `node scripts/prepare-bundled.mjs` on the target
platform. Archives for other platforms (e.g. macOS) are git-ignored.

This README keeps the directory (and the `go:embed` directive in `bundle.go`)
valid in a clean checkout.
