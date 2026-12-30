package toolchain

import (
	"context"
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

func TestEnsureIndexesFromMirror(t *testing.T) {
	oldProbe := probeOfficialIndex
	probeOfficialIndex = func(context.Context) bool { return false }
	defer func() { probeOfficialIndex = oldProbe }()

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
	ctx := context.Background()

	if err := m.EnsureIndexes(ctx); err != nil {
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
	if got := m.readIndexSource(); got != mirrorSourceMarker(srv.URL) {
		t.Fatalf("index source marker = %q; want %q", got, mirrorSourceMarker(srv.URL))
	}
	if counts[mirrorPackageIndexPath] != 1 || counts[mirrorLibraryIndexPath] != 1 {
		t.Fatalf("unexpected request counts: %v", counts)
	}

	// A second call must hit the fast path without any network requests.
	if err := m.EnsureIndexes(ctx); err != nil {
		t.Fatalf("second EnsureIndexes: %v", err)
	}
	if counts[mirrorPackageIndexPath] != 1 || counts[mirrorLibraryIndexPath] != 1 {
		t.Fatalf("EnsureIndexes re-downloaded current indexes: %v", counts)
	}

	// Removing one index triggers a refresh.
	if err := os.Remove(filepath.Join(m.dataDir, indexLibraryFileName)); err != nil {
		t.Fatal(err)
	}
	if err := m.EnsureIndexes(ctx); err != nil {
		t.Fatalf("EnsureIndexes after removal: %v", err)
	}
	if _, err := os.Stat(filepath.Join(m.dataDir, indexLibraryFileName)); err != nil {
		t.Fatalf("library index not restored: %v", err)
	}
	if counts[mirrorLibraryIndexPath] != 2 {
		t.Fatalf("expected library index to be re-downloaded, counts: %v", counts)
	}
}

func TestEnsureIndexesOfficialMarkerSkipsNetwork(t *testing.T) {
	oldProbe := probeOfficialIndex
	probeOfficialIndex = func(context.Context) bool {
		t.Fatal("probe must not be called when indexes are current")
		return false
	}
	defer func() { probeOfficialIndex = oldProbe }()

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
	if err := m.EnsureIndexes(context.Background()); err != nil {
		t.Fatalf("EnsureIndexes: %v", err)
	}
}

func TestUpdateIndexesRejectsInvalidMirrorData(t *testing.T) {
	oldProbe := probeOfficialIndex
	probeOfficialIndex = func(context.Context) bool { return false }
	defer func() { probeOfficialIndex = oldProbe }()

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
