package toolchain

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

type tarEntry struct {
	name     string
	body     string
	mode     int64
	typ      byte
	linkname string
}

func buildTarGz(t *testing.T, entries []tarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		typ := e.typ
		if typ == 0 {
			typ = tar.TypeReg
		}
		hdr := &tar.Header{Name: e.name, Mode: e.mode, Typeflag: typ, Linkname: e.linkname}
		if typ == tar.TypeReg {
			hdr.Size = int64(len(e.body))
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if typ == tar.TypeReg {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestExtractTarGz(t *testing.T) {
	archive := buildTarGz(t, []tarEntry{
		{name: "packages/", typ: tar.TypeDir, mode: 0o755},
		{name: "packages/a.txt", body: "hello", mode: 0o644},
		{name: "packages/tool", body: "#!/bin/sh\necho hi\n", mode: 0o755},
		{name: "../evil.txt", body: "bad", mode: 0o644},
	})

	dest := t.TempDir()
	if err := extractTarGz(bytes.NewReader(archive), dest); err != nil {
		t.Fatalf("extractTarGz: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dest, "packages", "a.txt"))
	if err != nil || string(got) != "hello" {
		t.Fatalf("a.txt = %q, %v; want hello", got, err)
	}
	if _, err := os.Stat(filepath.Join(dest, "..", "evil.txt")); err == nil {
		t.Fatal("path traversal entry was extracted")
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(dest, "packages", "tool"))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o111 == 0 {
			t.Fatalf("executable bit lost: mode %v", info.Mode())
		}
	}

	// Existing files must not be overwritten.
	if err := os.WriteFile(filepath.Join(dest, "packages", "b.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive2 := buildTarGz(t, []tarEntry{
		{name: "packages/b.txt", body: "replace", mode: 0o644},
		{name: "packages/c.txt", body: "new", mode: 0o644},
	})
	if err := extractTarGz(bytes.NewReader(archive2), dest); err != nil {
		t.Fatalf("second extractTarGz: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(dest, "packages", "b.txt")); string(got) != "keep" {
		t.Fatalf("existing file overwritten: %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(dest, "packages", "c.txt")); string(got) != "new" {
		t.Fatalf("new file missing: %q", got)
	}
}

func TestExtractTarGzLinks(t *testing.T) {
	archive := buildTarGz(t, []tarEntry{
		{name: "packages/", typ: tar.TypeDir, mode: 0o755},
		{name: "packages/avr-c++", body: "binary", mode: 0o755},
		{name: "packages/avr-g++", typ: tar.TypeLink, linkname: "packages/avr-c++", mode: 0o755},
		{name: "packages/libcc1.so.0.0.0", body: "lib", mode: 0o755},
		{name: "packages/libcc1.so.0", typ: tar.TypeSymlink, linkname: "libcc1.so.0.0.0", mode: 0o777},
		{name: "packages/escape", typ: tar.TypeSymlink, linkname: "../../outside", mode: 0o777},
	})

	dest := t.TempDir()
	if err := extractTarGz(bytes.NewReader(archive), dest); err != nil {
		t.Fatalf("extractTarGz: %v", err)
	}

	// Hard links work on every platform.
	if info, err := os.Stat(filepath.Join(dest, "packages", "avr-g++")); err != nil || info.Size() != int64(len("binary")) {
		t.Fatalf("hard link missing or wrong: %v", err)
	}

	if runtime.GOOS != "windows" {
		link := filepath.Join(dest, "packages", "libcc1.so.0")
		if target, err := os.Readlink(link); err != nil || target != "libcc1.so.0.0.0" {
			t.Fatalf("symlink = %q, %v; want libcc1.so.0.0.0", target, err)
		}
		if info, err := os.Stat(link); err != nil || info.Size() != int64(len("lib")) {
			t.Fatalf("symlink does not resolve to file: %v", err)
		}
		if _, err := os.Lstat(filepath.Join(dest, "packages", "escape")); err == nil {
			t.Fatal("escaping symlink was created")
		}
	}
}

func TestSeedStarterCore(t *testing.T) {
	if _, err := starterFS.ReadFile(starterCoreArchiveName()); err != nil {
		t.Skip("no bundled core embedded in this build")
	}

	m := newTestManager(t)
	// Pre-existing inventory must be preserved.
	if err := os.MkdirAll(m.dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	inv := filepath.Join(m.dataDir, "inventory.yaml")
	if err := os.WriteFile(inv, []byte("user-owned"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := m.SeedStarterCore(); err != nil {
		t.Fatalf("SeedStarterCore: %v", err)
	}
	if !fileExists(filepath.Join(m.baseDir, starterCoreMarkerName)) {
		t.Fatal("core marker file was not written")
	}
	if got, _ := os.ReadFile(inv); string(got) != "user-owned" {
		t.Fatalf("pre-existing inventory overwritten: %q", got)
	}
	if _, err := os.Stat(filepath.Join(m.dataDir, "packages")); err != nil {
		t.Fatalf("bundled core packages were not extracted: %v", err)
	}
}

func newTestManager(t *testing.T) *Manager {
	t.Helper()
	base := t.TempDir()
	return &Manager{
		baseDir:     base,
		binDir:      filepath.Join(base, "bin"),
		dataDir:     filepath.Join(base, "arduino"),
		downloadDir: filepath.Join(base, "arduino", "downloads"),
		userDir:     filepath.Join(base, "arduino", "user"),
	}
}

func TestBundledBinaryInstall(t *testing.T) {
	if _, err := bundledFS.ReadFile("bundled/" + bundledBinaryName()); err != nil {
		t.Skip("no bundled arduino-cli for this platform")
	}

	m := newTestManager(t)
	path, ok := m.installBundledBinary()
	if !ok {
		t.Fatal("expected bundled binary to be installed")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat installed binary: %v", err)
	}
	if info.Size() == 0 {
		t.Fatal("installed binary is empty")
	}
	if got, err := m.Resolve(); err != nil || got != path {
		t.Fatalf("Resolve() = %q, %v; want %q", got, err, path)
	}
}

func TestSeedStarterLibraries(t *testing.T) {
	entries, err := starterFS.ReadDir("starter/libraries")
	if err != nil || len(entries) == 0 {
		t.Skip("no starter libraries embedded in this build")
	}

	m := newTestManager(t)
	// Pre-existing library must not be overwritten.
	preexisting := filepath.Join(m.userDir, "libraries", entries[0].Name())
	if err := os.MkdirAll(preexisting, 0o755); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(preexisting, "user-owned.txt")
	if err := os.WriteFile(sentinel, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := m.SeedStarterLibraries(); err != nil {
		t.Fatalf("SeedStarterLibraries: %v", err)
	}
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatalf("pre-existing library was overwritten: %v", err)
	}
	if !fileExists(filepath.Join(m.baseDir, starterMarkerName)) {
		t.Fatal("marker file was not written")
	}

	// Other libraries must be copied.
	if len(entries) > 1 {
		other := filepath.Join(m.userDir, "libraries", entries[1].Name())
		if info, err := os.Stat(other); err != nil || !info.IsDir() {
			t.Fatalf("expected starter library %q to be seeded: %v", entries[1].Name(), err)
		}
	}

	// Seeding runs once: removing a seeded library and calling again must not
	// bring it back.
	if len(entries) > 1 {
		other := filepath.Join(m.userDir, "libraries", entries[1].Name())
		if err := os.RemoveAll(other); err != nil {
			t.Fatal(err)
		}
		if err := m.SeedStarterLibraries(); err != nil {
			t.Fatalf("second SeedStarterLibraries: %v", err)
		}
		if _, err := os.Stat(other); err == nil {
			t.Fatal("libraries were re-seeded after the marker was written")
		}
	}
}
