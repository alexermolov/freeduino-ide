# Starter libraries

`libraries/` is populated at build time by `scripts/prepare-bundled.mjs`
(and by the release workflow) with a small set of popular Arduino libraries
installed through `arduino-cli lib install`.

At runtime `SeedStarterLibraries` copies them into the isolated user library
directory once per installation, without overwriting libraries that already
exist there.

The generated `libraries/` folder is git-ignored; this README keeps the
directory (and the `go:embed` directive in `bundle.go`) valid in a clean
checkout.
