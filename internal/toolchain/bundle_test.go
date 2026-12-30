package toolchain

import (
	"os"
	"path/filepath"
	"testing"
)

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
