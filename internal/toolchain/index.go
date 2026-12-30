package toolchain

import (
	"bytes"
	"compress/gzip"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The official Arduino indexes live on downloads.arduino.cc, which is blocked
// by Cloudflare in some regions (notably Russia). When the official host is
// unreachable we fall back to a community mirror that serves the same index
// files with all download URLs rewritten to the mirror. The mirror base can be
// overridden with FREEDUINO_INDEX_MIRROR (set it to "off" to disable the
// fallback and use the official index only).
const (
	defaultIndexMirror      = "https://arduino-downloads.amperka.ru"
	mirrorPackageIndexPath  = "/p/packages/package_index.json"
	mirrorLibraryIndexPath  = "/l/libraries/library_index.json"
	officialPackageIndexURL = "https://downloads.arduino.cc/packages/package_index.tar.bz2"

	indexMirrorEnv = "FREEDUINO_INDEX_MIRROR"
	offlineEnv     = "FREEDUINO_OFFLINE"

	indexPackageFileName = "package_index.json"
	indexLibraryFileName = "library_index.json"
	indexSourceFileName  = "freeduino-index-source"

	officialSource = "official"
	bundledSource  = "bundled"

	maxIndexSize = 256 << 20 // 256 MiB safety cap
)

// bundledIndexFS holds package_index.json and library_index.json (raw or
// gzip-compressed) prepared at build time by scripts/prepare-bundled.mjs. The
// placeholder README keeps the embed directive valid in a clean checkout.
//
//go:embed all:indexes
var bundledIndexFS embed.FS

// readBundledIndex returns the embedded index contents for name. Tests override
// this to supply fake indexes.
var readBundledIndex = readBundledIndexDefault

func readBundledIndexDefault(name string) ([]byte, error) {
	if data, err := bundledIndexFS.ReadFile("indexes/" + name + ".gz"); err == nil {
		zr, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("bundled index %s: %w", name, err)
		}
		defer zr.Close()
		return io.ReadAll(zr)
	}
	if data, err := bundledIndexFS.ReadFile("indexes/" + name); err == nil {
		return data, nil
	}
	return nil, fmt.Errorf("bundled index %s is not embedded (run scripts/prepare-bundled.mjs)", name)
}

// IsOffline reports whether network access is disabled through the
// FREEDUINO_OFFLINE environment variable.
func IsOffline() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(offlineEnv))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// probeOfficialIndex reports whether the official Arduino index host is
// reachable from this network. Tests override this to avoid network access.
var probeOfficialIndex = probeOfficialIndexDefault

func probeOfficialIndexDefault(ctx context.Context) bool {
	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, officialPackageIndexURL, nil)
	if err != nil {
		return false
	}
	// Only fetch the first byte; we just want to know the host is not blocked.
	req.Header.Set("Range", "bytes=0-0")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusPartialContent
}

// indexMirrorBase returns the configured mirror base URL (without a trailing
// slash) and whether the mirror is enabled.
func indexMirrorBase() (string, bool) {
	base := strings.TrimSpace(os.Getenv(indexMirrorEnv))
	if base == "" {
		base = defaultIndexMirror
	}
	switch strings.ToLower(base) {
	case "off", "none", "0", "false":
		return "", false
	}
	base = strings.TrimRight(base, "/")
	return base, base != ""
}

// indexSourceMarker returns the marker value that records a mirror-sourced
// index for the given base.
func mirrorSourceMarker(base string) string {
	return "mirror:" + base
}

func (m *Manager) indexFilePath(name string) string {
	return filepath.Join(m.dataDir, name)
}

func (m *Manager) readIndexSource() string {
	data, err := os.ReadFile(filepath.Join(m.dataDir, indexSourceFileName))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func (m *Manager) writeIndexSource(source string) error {
	if err := os.MkdirAll(m.dataDir, 0o755); err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(m.dataDir, indexSourceFileName), []byte(source+"\n"))
}

// indexesCurrent reports whether both index files are present and were
// produced by a source we still consider valid (official or the active mirror).
func (m *Manager) indexesCurrent() bool {
	if !fileExists(m.indexFilePath(indexPackageFileName)) || !fileExists(m.indexFilePath(indexLibraryFileName)) {
		return false
	}
	source := m.readIndexSource()
	if source == officialSource || source == bundledSource {
		return true
	}
	if base, ok := indexMirrorBase(); ok && source == mirrorSourceMarker(base) {
		return true
	}
	return false
}

// EnsureIndexes makes sure local package and library index files exist by
// seeding them from the copies embedded in the build. It never touches the
// network; use UpdateIndexes for an explicit refresh.
func (m *Manager) EnsureIndexes(_ context.Context) error {
	return m.SeedBundledIndexes()
}

// SeedBundledIndexes copies the embedded indexes into the data directory when
// no valid indexes are present yet. It performs no network access.
func (m *Manager) SeedBundledIndexes() error {
	if m.dataDir == "" {
		return nil
	}
	if m.indexesCurrent() {
		return nil
	}
	m.indexMu.Lock()
	defer m.indexMu.Unlock()
	if m.indexesCurrent() {
		return nil
	}
	// Read all indexes first so a missing embedded file doesn't leave the data
	// directory half-populated.
	contents := make(map[string][]byte, 2)
	for _, name := range []string{indexPackageFileName, indexLibraryFileName} {
		data, err := readBundledIndex(name)
		if err != nil {
			return err
		}
		contents[name] = data
	}
	for name, data := range contents {
		if err := writeFileAtomic(m.indexFilePath(name), data); err != nil {
			return err
		}
	}
	return m.writeIndexSource(bundledSource)
}

// UpdateIndexes refreshes the package and library indexes. It prefers the
// official host when it is reachable and otherwise downloads the indexes from
// the configured mirror, streaming progress through emit and returning the
// combined output.
func (m *Manager) UpdateIndexes(ctx context.Context, emit EmitFunc) (string, error) {
	if m.dataDir == "" {
		return "", errors.New("data directory is not configured")
	}
	m.indexMu.Lock()
	defer m.indexMu.Unlock()
	return m.updateIndexes(ctx, emit)
}

// updateIndexes must be called with m.indexMu held.
func (m *Manager) updateIndexes(ctx context.Context, emit EmitFunc) (string, error) {
	if IsOffline() {
		return "", errors.New("offline mode is enabled (" + offlineEnv + "); index updates are disabled")
	}
	var out bytes.Buffer
	logLine := func(format string, args ...interface{}) {
		text := fmt.Sprintf(format, args...)
		out.WriteString(text)
		out.WriteByte('\n')
		if emit != nil {
			emit("stdout", text)
		}
	}

	if probeOfficialIndex(ctx) {
		logLine("Downloading official Arduino indexes...")
		cliOut, err := m.Run(ctx, emit, "core", "update-index")
		if err == nil {
			_ = m.writeIndexSource(officialSource)
			return out.String() + cliOut, nil
		}
		if ctx.Err() != nil {
			return out.String(), ctx.Err()
		}
		logLine("Official index update failed: %v", err)
	} else {
		logLine("Official Arduino index is unavailable; switching to mirror.")
	}

	base, ok := indexMirrorBase()
	if !ok {
		return out.String(), errors.New("official index is unavailable and the mirror is disabled")
	}

	logLine("Updating indexes from mirror %s", base)
	msg, err := m.syncIndexesFromMirror(ctx, base, logLine)
	if err != nil {
		return out.String(), fmt.Errorf("update index: %w", err)
	}
	logLine("%s", msg)
	if err := m.writeIndexSource(mirrorSourceMarker(base)); err != nil {
		return out.String(), err
	}
	logLine("Indexes updated.")
	return out.String(), nil
}

type indexJob struct {
	name     string
	url      string
	validate func([]byte) error
}

func (m *Manager) syncIndexesFromMirror(ctx context.Context, base string, logLine func(string, ...interface{})) (string, error) {
	jobs := []indexJob{
		{
			name:     indexPackageFileName,
			url:      base + mirrorPackageIndexPath,
			validate: validatePackageIndex,
		},
		{
			name:     indexLibraryFileName,
			url:      base + mirrorLibraryIndexPath,
			validate: validateLibraryIndex,
		},
	}
	if err := os.MkdirAll(m.dataDir, 0o755); err != nil {
		return "", err
	}

	type jobResult struct {
		name string
		data []byte
		err  error
	}
	results := make(chan jobResult, len(jobs))
	for _, job := range jobs {
		job := job
		go func() {
			data, err := fetchIndex(ctx, job.url)
			if err == nil {
				if verr := job.validate(data); verr != nil {
					err = fmt.Errorf("invalid %s from %s: %w", job.name, job.url, verr)
				}
			}
			results <- jobResult{name: job.name, data: data, err: err}
		}()
	}

	var firstErr error
	for range jobs {
		res := <-results
		if res.err != nil {
			logLine("Failed to download %s: %v", res.name, res.err)
			if firstErr == nil {
				firstErr = res.err
			}
			continue
		}
		if err := writeFileAtomic(m.indexFilePath(res.name), res.data); err != nil {
			logLine("Failed to write %s: %v", res.name, err)
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		logLine("Downloaded %s (%d bytes)", res.name, len(res.data))
	}
	if firstErr != nil {
		return "", firstErr
	}
	return "Downloaded indexes from " + base, nil
}

func fetchIndex(ctx context.Context, url string) ([]byte, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: unexpected status %s", url, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxIndexSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxIndexSize {
		return nil, fmt.Errorf("download %s: response exceeds %d bytes", url, maxIndexSize)
	}
	return data, nil
}

func validatePackageIndex(data []byte) error {
	var idx struct {
		Packages []json.RawMessage `json:"packages"`
	}
	if err := json.Unmarshal(data, &idx); err != nil {
		return err
	}
	if len(idx.Packages) == 0 {
		return errors.New("no packages in index")
	}
	return nil
}

func validateLibraryIndex(data []byte) error {
	var idx struct {
		Libraries []json.RawMessage `json:"libraries"`
	}
	if err := json.Unmarshal(data, &idx); err != nil {
		return err
	}
	if len(idx.Libraries) == 0 {
		return errors.New("no libraries in index")
	}
	return nil
}

// writeFileAtomic writes data to path via a temporary file in the same
// directory so readers never observe a partially written index.
func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}
