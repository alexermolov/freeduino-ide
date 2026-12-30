# Bundled indexes

This directory is populated at build time by `scripts/prepare-bundled.mjs`
(and by the release workflow) with the Arduino package and library indexes:

- `package_index.json.gz` — boards/platforms index
- `library_index.json.gz` — libraries index

They are embedded into the application and seeded into the isolated data
directory on first launch, so boards and libraries can be listed and searched
without any network access.

The generated files are git-ignored; this README keeps the directory (and the
`go:embed` directive in `index.go`) valid in a clean checkout.
