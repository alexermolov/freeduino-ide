package toolchain

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const testPackageIndex = `{"packages":[{"name":"arduino","platforms":[],"tools":[]}]}`
const testLibraryIndex = `{"libraries":[{"name":"Servo","url":"https://mirror.example/l/libraries/Servo.zip"}]}`

func TestIndexMirrorBase(t *testing.T) {
	t.Setenv(indexMirrorEnv, "")
	if base, ok := indexMirrorBase(); !ok || base != defaultIndexMirror {
		t.Fatalf("default mirror = %q, %v; want %q, true", base, ok, defaultIndexMirror)
	}

	t.Setenv(indexMirrorEnv, "https://mirror.example/")
	if base, ok := indexMirrorBase(); !ok || base != "https://mirror.example" {
		t.Fatalf("custom mirror = %q, %v; want trimmed URL", base, ok)
	}

	t.Setenv(indexMirrorEnv, "off")
	if base, ok := indexMirrorBase(); ok || base != "" {
		t.Fatalf("disabled mirror = %q, %v; want disabled", base, ok)
	}
}

func TestIsOffline(t *testing.T) {
	t.Setenv(offlineEnv, "")
	if IsOffline() {
		t.Fatal("offline mode must be off by default")
	}
	for _, v := range []string{"1", "true", "YES", " on "} {
		t.Setenv(offlineEnv, v)
		if !IsOffline() {
			t.Fatalf("IsOffline() = false for %q", v)
		}
	}
	t.Setenv(offlineEnv, "0")
	if IsOffline() {
		t.Fatal("IsOffline() = true for 0")
	}
}

func stubBundledIndexes(t *testing.T) {
	t.Helper()
	oldRead := readBundledIndex
	readBundledIndex = func(name string) ([]byte, error) {
		switch name {
		case indexPackageFileName:
			return []byte(testPackageIndex), nil
		case indexLibraryFileName:
			return []byte(testLibraryIndex), nil
		}
		return nil, fmt.Errorf("unexpected index %s", name)
	}
	t.Cleanup(func() { readBundledIndex = oldRead })
}

func failProbe(t *testing.T) {
	t.Helper()
	oldProbe := probeOfficialIndex
	probeOfficialIndex = func(context.Context) bool {
		t.Fatal("official index probe must not be called")
		return false
	}
	t.Cleanup(func() { probeOfficialIndex = oldProbe })
}

func forceMirrorProbe(t *testing.T) {
	t.Helper()
	oldProbe := probeOfficialIndex
	probeOfficialIndex = func(context.Context) bool { return false }
	t.Cleanup(func() { probeOfficialIndex = oldProbe })
}

func TestSeedBundledIndexesIsOffline(t *testing.T) {
	stubBundledIndexes(t)
	failProbe(t)

	m := newTestManager(t)
	if err := m.EnsureIndexes(context.Background()); err != nil {
		t.Fatalf("EnsureIndexes: %v", err)
	}
	for _, name := range []string{indexPackageFileName, indexLibraryFileName} {
		data, err := os.ReadFile(filepath.Join(m.dataDir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if len(data) == 0 {
			t.Fatalf("%s is empty", name)
		}
	}
	if got := m.readIndexSource(); got != bundledSource {
		t.Fatalf("index source marker = %q; want %q", got, bundledSource)
	}

	// A second call must hit the fast path.
	if err := m.SeedBundledIndexes(); err != nil {
		t.Fatalf("second SeedBundledIndexes: %v", err)
	}
}

func TestSeedBundledIndexesKeepsCurrentIndexes(t *testing.T) {
	failProbe(t)
	// If the indexes are already valid, no embedded read should happen.
	oldRead := readBundledIndex
	readBundledIndex = func(name string) ([]byte, error) {
		t.Fatalf("bundled index %s must not be read when indexes are current", name)
		return nil, nil
	}
	defer func() { readBundledIndex = oldRead }()

	m := newTestManager(t)
	if err := os.MkdirAll(m.dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(m.dataDir, indexPackageFileName), []byte(testPackageIndex), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(m.dataDir, indexLibraryFileName), []byte(testLibraryIndex), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := m.writeIndexSource(officialSource); err != nil {
		t.Fatal(err)
	}
	if err := m.SeedBundledIndexes(); err != nil {
		t.Fatalf("SeedBundledIndexes: %v", err)
	}
}

func TestUpdateIndexesFromMirror(t *testing.T) {
	forceMirrorProbe(t)

	var mu sync.Mutex
	counts := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		counts[r.URL.Path]++
		mu.Unlock()
		switch r.URL.Path {
		case mirrorPackageIndexPath:
			_, _ = w.Write([]byte(testPackageIndex))
		case mirrorLibraryIndexPath:
			_, _ = w.Write([]byte(testLibraryIndex))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv(indexMirrorEnv, srv.URL)

	m := newTestManager(t)
	if _, err := m.UpdateIndexes(context.Background(), nil); err != nil {
		t.Fatalf("UpdateIndexes: %v", err)
	}
	for _, name := range []string{indexPackageFileName, indexLibraryFileName} {
		data, err := os.ReadFile(filepath.Join(m.dataDir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if len(data) == 0 {
			t.Fatalf("%s is empty", name)
		}
	}
	if got := m.readIndexSource(); got != mirrorSourceMarker(srv.URL) {
		t.Fatalf("index source marker = %q; want %q", got, mirrorSourceMarker(srv.URL))
	}
	if counts[mirrorPackageIndexPath] != 1 || counts[mirrorLibraryIndexPath] != 1 {
		t.Fatalf("unexpected request counts: %v", counts)
	}
}

func TestUpdateIndexesDisabledOffline(t *testing.T) {
	failProbe(t)
	t.Setenv(offlineEnv, "1")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("unexpected network request while offline: %s", r.URL.Path)
	}))
	defer srv.Close()
	t.Setenv(indexMirrorEnv, srv.URL)

	m := newTestManager(t)
	if _, err := m.UpdateIndexes(context.Background(), nil); err == nil {
		t.Fatal("expected an error when updating indexes in offline mode")
	}
	if got := m.readIndexSource(); got != "" {
		t.Fatalf("index source marker must not be written offline, got %q", got)
	}
}

func TestUpdateIndexesRejectsInvalidMirrorData(t *testing.T) {
	forceMirrorProbe(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case mirrorPackageIndexPath:
			_, _ = w.Write([]byte("not json"))
		case mirrorLibraryIndexPath:
			_, _ = w.Write([]byte(testLibraryIndex))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv(indexMirrorEnv, srv.URL)

	m := newTestManager(t)
	var lines []string
	out, err := m.UpdateIndexes(context.Background(), func(_ string, text string) {
		lines = append(lines, text)
	})
	if err == nil {
		t.Fatalf("expected error for invalid package index, got output %q", out)
	}
	if !strings.Contains(out, indexPackageFileName) {
		t.Fatalf("output should mention failed index: %q", out)
	}
	if fileExists(filepath.Join(m.dataDir, indexPackageFileName)) {
		t.Fatal("invalid package index must not be written")
	}
	if _, err := os.Stat(filepath.Join(m.dataDir, indexLibraryFileName)); err != nil {
		t.Fatalf("valid library index should still be written: %v", err)
	}
	if got := m.readIndexSource(); got != "" {
		t.Fatalf("index source marker should not be written on partial failure, got %q", got)
	}
	if len(lines) == 0 {
		t.Fatal("expected emitted progress lines")
	}
}
