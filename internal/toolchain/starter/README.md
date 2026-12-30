# Starter libraries

`libraries/` is populated at build time by `scripts/prepare-bundled.mjs`
(and by the release workflow) with a small set of popular Arduino libraries
installed through `arduino-cli lib install`.

At runtime `SeedStarterLibraries` copies them into the isolated user library
directory once per installation, without overwriting libraries that already
exist there.

`core-<goos>-<goarch>.tar.gz` is a snapshot of `packages/` and `inventory.yaml`
produced by `arduino-cli core install` at build time (platform-specific, since
the toolchain binaries differ per OS/arch). At runtime `SeedStarterCore`
extracts the matching archive into the isolated data directory once per
installation (existing files are left untouched), so sketches compile without
any network access.

The generated `libraries/` folder and `core-*.tar.gz` are git-ignored; this
README keeps the directory (and the `go:embed` directive in `bundle.go`) valid
in a clean checkout.
