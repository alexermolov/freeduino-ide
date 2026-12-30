# Bundled arduino-cli

This directory holds the `arduino-cli` binaries for the supported platforms
(`windows-amd64` and `linux-amd64`), named `arduino-cli-<goos>-<goarch>[.exe]`.
They are committed to the repository so builds work without downloading
anything. At runtime the binary matching the current platform is extracted into
the managed bin directory, so the app works without downloading anything on
first launch.

To update the binaries run `node scripts/prepare-bundled.mjs --version <ver>`
on the target platform (or pass `--platforms`). Binaries for other platforms
(e.g. macOS) are git-ignored.
