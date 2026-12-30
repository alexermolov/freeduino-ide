# Bundled indexes

This directory holds the Arduino package and library indexes, committed to the
repository so builds work without network access:

- `package_index.json.gz` — boards/platforms index
- `library_index.json.gz` — libraries index

They are embedded into the application and seeded into the isolated data
directory on first launch, so boards and libraries can be listed and searched
without any network access.

To update the indexes run `node scripts/prepare-bundled.mjs --skip-cli --skip-libs --skip-core`
(or use the mirror via `--index-mirror URL`).

This README keeps the directory (and the `go:embed` directive in `index.go`)
valid in a clean checkout.
