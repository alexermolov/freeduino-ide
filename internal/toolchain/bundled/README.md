# Bundled arduino-cli

This directory is populated at build time by `scripts/prepare-bundled.mjs`
(and by the release workflow) with `arduino-cli` binaries named
`arduino-cli-<goos>-<goarch>[.exe]`. At runtime the binary matching the
current platform is extracted into the managed bin directory, so the app works
without downloading anything on first launch.

Downloaded binaries are git-ignored; this README keeps the directory (and the
`go:embed` directive in `bundle.go`) valid in a clean checkout.
