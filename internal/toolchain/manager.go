package toolchain

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// ErrNotFound is returned when the arduino-cli binary cannot be located.
var ErrNotFound = errors.New("arduino-cli not found")

// EmitFunc receives streamed output lines from a running command.
type EmitFunc func(stream, text string)

// Manager locates (and if needed downloads) arduino-cli and runs commands
// using an isolated data directory under the application config folder.
type Manager struct {
	ensureMu sync.Mutex

	mu           sync.Mutex
	bin          string
	baseDir      string
	binDir       string
	dataDir      string
	downloadDir  string
	userDir      string
	workspaceDir string

	compMu    sync.Mutex
	compCache *CompletionIndex

	indexMu sync.Mutex
}

// NewManager creates a Manager with directories resolved from the user config.
func NewManager() *Manager {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".freeduino-ide")
	} else {
		base = filepath.Join(base, "freeduino-ide")
	}
	return &Manager{
		baseDir:      base,
		binDir:       filepath.Join(base, "bin"),
		dataDir:      filepath.Join(base, "arduino"),
		downloadDir:  filepath.Join(base, "arduino", "downloads"),
		userDir:      filepath.Join(base, "arduino", "user"),
		workspaceDir: filepath.Join(base, "sketches"),
	}
}

func (m *Manager) BaseDir() string      { return m.baseDir }
func (m *Manager) WorkspaceDir() string { return m.workspaceDir }
func (m *Manager) DataDir() string      { return m.dataDir }

func (m *Manager) env() []string {
	return []string{
		"ARDUINO_DIRECTORIES_DATA=" + m.dataDir,
		"ARDUINO_DIRECTORIES_DOWNLOADS=" + m.downloadDir,
		"ARDUINO_DIRECTORIES_USER=" + m.userDir,
		"ARDUINO_UPDATER_ENABLE_NOTIFICATION=false",
	}
}

// Resolve returns the path to a usable arduino-cli binary, searching the
// managed copy, then PATH.
func (m *Manager) Resolve() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.bin != "" {
		if fileExists(m.bin) {
			return m.bin, nil
		}
		m.bin = ""
	}
	if p, err := exec.LookPath("arduino-cli"); err == nil {
		m.bin = p
		return p, nil
	}
	managed := filepath.Join(m.binDir, binaryName())
	if fileExists(managed) {
		m.bin = managed
		return managed, nil
	}
	if p, ok := m.installBundledBinary(); ok {
		m.bin = p
		return p, nil
	}
	return "", ErrNotFound
}

// Ready reports whether arduino-cli can be resolved.
func (m *Manager) Ready() bool {
	_, err := m.Resolve()
	return err == nil
}

// Ensure makes sure arduino-cli is available, downloading it if necessary.
func (m *Manager) Ensure(ctx context.Context, progress func(string)) (string, error) {
	if p, err := m.Resolve(); err == nil {
		return p, nil
	}
	m.ensureMu.Lock()
	defer m.ensureMu.Unlock()
	// Re-check after acquiring the lock in case another call downloaded it.
	if p, err := m.Resolve(); err == nil {
		return p, nil
	}
	if progress != nil {
		progress("arduino-cli not found, downloading the latest release...")
	}
	path, err := m.download(ctx, progress)
	if err != nil {
		return "", err
	}
	m.mu.Lock()
	m.bin = path
	m.mu.Unlock()
	return path, nil
}

func (m *Manager) download(ctx context.Context, progress func(string)) (string, error) {
	url, err := downloadURL()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(m.binDir, 0o755); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("download arduino-cli: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download arduino-cli: unexpected status %s", resp.Status)
	}

	ext := ".tar.gz"
	if strings.HasSuffix(url, ".zip") {
		ext = ".zip"
	}
	tmp := filepath.Join(os.TempDir(), "freeduino-arduino-cli"+ext)
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		os.Remove(tmp)
		return "", err
	}
	f.Close()
	defer os.Remove(tmp)

	if progress != nil {
		progress("Extracting arduino-cli...")
	}
	dest := filepath.Join(m.binDir, binaryName())
	if ext == ".zip" {
		if err := extractZipBinary(tmp, dest); err != nil {
			return "", err
		}
	} else {
		if err := extractTarGzBinary(tmp, dest); err != nil {
			return "", err
		}
	}
	_ = os.Chmod(dest, 0o755)
	if progress != nil {
		progress("arduino-cli installed: " + dest)
	}
	return dest, nil
}

// Run executes an arduino-cli command and streams its output through emit.
func (m *Manager) Run(ctx context.Context, emit EmitFunc, args ...string) (string, error) {
	bin, err := m.Resolve()
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(os.Environ(), m.env()...)
	configureProcAttr(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		return "", err
	}

	var mu sync.Mutex
	var buf bytes.Buffer
	var wg sync.WaitGroup
	wg.Add(2)
	scan := func(r io.Reader, name string) {
		defer wg.Done()
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 0, 64*1024), 2*1024*1024)
		for sc.Scan() {
			line := sc.Text()
			mu.Lock()
			buf.WriteString(line)
			buf.WriteByte('\n')
			mu.Unlock()
			if emit != nil {
				emit(name, line)
			}
		}
	}
	go scan(stdout, "stdout")
	go scan(stderr, "stderr")
	wg.Wait()
	err = cmd.Wait()
	if err != nil && ctx.Err() != nil {
		return buf.String(), ctx.Err()
	}
	return buf.String(), err
}

// RunJSON runs a command and decodes its JSON output into dest.
func (m *Manager) RunJSON(ctx context.Context, dest interface{}, args ...string) error {
	out, err := m.Run(ctx, nil, args...)
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(out))
	}
	if err := decodeJSON(out, dest); err != nil {
		return fmt.Errorf("parse arduino-cli json: %w", err)
	}
	return nil
}

func decodeJSON(out string, dest interface{}) error {
	out = strings.TrimSpace(out)
	out = strings.TrimPrefix(out, "\ufeff")
	if out == "" {
		return nil
	}
	return json.Unmarshal([]byte(out), dest)
}

// ---------------------------------------------------------------------------
// Higher level queries
// ---------------------------------------------------------------------------

func (m *Manager) ListBoards(ctx context.Context) ([]Board, error) {
	_ = m.EnsureIndexes(ctx)
	var raw struct {
		Boards []struct {
			Name string `json:"name"`
			FQBN string `json:"fqbn"`
		} `json:"boards"`
	}
	if err := m.RunJSON(ctx, &raw, "board", "listall", "--format", "json"); err != nil {
		return nil, err
	}
	out := make([]Board, 0, len(raw.Boards))
	for _, b := range raw.Boards {
		out = append(out, Board{Name: b.Name, FQBN: b.FQBN})
	}
	return out, nil
}

type rawDetectedPort struct {
	Port struct {
		Address  string `json:"address"`
		Label    string `json:"label"`
		Protocol string `json:"protocol"`
	} `json:"port"`
	MatchingBoards []struct {
		Name string `json:"name"`
		FQBN string `json:"fqbn"`
	} `json:"matching_boards"`
}

func (m *Manager) ListPorts(ctx context.Context) ([]Port, error) {
	_ = m.EnsureIndexes(ctx)
	var raw struct {
		DetectedPorts []rawDetectedPort `json:"detected_ports"`
		Ports         []rawDetectedPort `json:"ports"`
	}
	if err := m.RunJSON(ctx, &raw, "board", "list", "--format", "json"); err != nil {
		return nil, err
	}
	dp := raw.DetectedPorts
	if len(dp) == 0 {
		dp = raw.Ports
	}
	out := make([]Port, 0, len(dp))
	for _, p := range dp {
		port := Port{
			Address:  p.Port.Address,
			Label:    p.Port.Label,
			Protocol: p.Port.Protocol,
		}
		for _, b := range p.MatchingBoards {
			port.Boards = append(port.Boards, Board{Name: b.Name, FQBN: b.FQBN})
		}
		out = append(out, port)
	}
	return out, nil
}

type rawCore struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Author           string `json:"author"`
	InstalledVersion string `json:"installed_version"`
	LatestVersion    string `json:"latest_version"`
}

func mapCores(raw []rawCore) []Core {
	out := make([]Core, 0, len(raw))
	for _, c := range raw {
		out = append(out, Core{
			ID:               c.ID,
			Name:             c.Name,
			Author:           c.Author,
			InstalledVersion: c.InstalledVersion,
			LatestVersion:    c.LatestVersion,
			Installed:        c.InstalledVersion != "",
		})
	}
	return out
}

func parseCores(out string) ([]Core, error) {
	var arr []rawCore
	if err := decodeJSON(out, &arr); err == nil && len(arr) > 0 {
		return mapCores(arr), nil
	}
	var obj struct {
		Platforms []rawCore `json:"platforms"`
	}
	if err := decodeJSON(out, &obj); err != nil {
		return nil, err
	}
	return mapCores(obj.Platforms), nil
}

func (m *Manager) ListCores(ctx context.Context) ([]Core, error) {
	out, err := m.Run(ctx, nil, "core", "list", "--format", "json")
	if err != nil {
		return nil, fmt.Errorf("%w: %s", err, strings.TrimSpace(out))
	}
	return parseCores(out)
}

func (m *Manager) SearchCores(ctx context.Context, query string) ([]Core, error) {
	_ = m.EnsureIndexes(ctx)
	out, err := m.Run(ctx, nil, "core", "search", query, "--format", "json")
	if err != nil {
		return nil, fmt.Errorf("%w: %s", err, strings.TrimSpace(out))
	}
	return parseCores(out)
}

func (m *Manager) ListLibraries(ctx context.Context) ([]Library, error) {
	var raw struct {
		InstalledLibraries []struct {
			Library struct {
				Name     string `json:"name"`
				Version  string `json:"version"`
				Author   string `json:"author"`
				Sentence string `json:"sentence"`
			} `json:"library"`
		} `json:"installed_libraries"`
	}
	if err := m.RunJSON(ctx, &raw, "lib", "list", "--format", "json"); err != nil {
		return nil, err
	}
	out := make([]Library, 0, len(raw.InstalledLibraries))
	for _, l := range raw.InstalledLibraries {
		out = append(out, Library{
			Name:             l.Library.Name,
			Version:          l.Library.Version,
			Author:           l.Library.Author,
			Sentence:         l.Library.Sentence,
			InstalledVersion: l.Library.Version,
			Installed:        true,
		})
	}
	return out, nil
}

func (m *Manager) SearchLibraries(ctx context.Context, query string) ([]Library, error) {
	_ = m.EnsureIndexes(ctx)
	var raw struct {
		Libraries []struct {
			Name   string `json:"name"`
			Latest struct {
				Version  string `json:"version"`
				Author   string `json:"author"`
				Sentence string `json:"sentence"`
			} `json:"latest"`
		} `json:"libraries"`
	}
	if err := m.RunJSON(ctx, &raw, "lib", "search", query, "--format", "json"); err != nil {
		return nil, err
	}
	out := make([]Library, 0, len(raw.Libraries))
	for _, l := range raw.Libraries {
		out = append(out, Library{
			Name:          l.Name,
			Version:       l.Latest.Version,
			Author:        l.Latest.Author,
			Sentence:      l.Latest.Sentence,
			LatestVersion: l.Latest.Version,
		})
	}
	return out, nil
}

func (m *Manager) ListProgrammers(ctx context.Context) ([]Programmer, error) {
	var raw struct {
		Programmers []struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Platform string `json:"platform"`
		} `json:"programmers"`
	}
	if err := m.RunJSON(ctx, &raw, "programmer", "list", "--format", "json"); err != nil {
		return nil, err
	}
	out := make([]Programmer, 0, len(raw.Programmers))
	for _, p := range raw.Programmers {
		out = append(out, Programmer{ID: p.ID, Name: p.Name, Platform: p.Platform})
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func binaryName() string {
	if runtime.GOOS == "windows" {
		return "arduino-cli.exe"
	}
	return "arduino-cli"
}

func downloadURL() (string, error) {
	const base = "https://downloads.arduino.cc/arduino-cli/arduino-cli_latest_"
	switch runtime.GOOS {
	case "windows":
		if runtime.GOARCH == "arm64" {
			return base + "Windows_ARM64.zip", nil
		}
		return base + "Windows_64bit.zip", nil
	case "darwin":
		if runtime.GOARCH == "arm64" {
			return base + "macOS_ARM64.tar.gz", nil
		}
		return base + "macOS_64bit.tar.gz", nil
	case "linux":
		if runtime.GOARCH == "arm64" {
			return base + "Linux_ARM64.tar.gz", nil
		}
		return base + "Linux_64bit.tar.gz", nil
	}
	return "", fmt.Errorf("unsupported platform %s/%s", runtime.GOOS, runtime.GOARCH)
}

func fileExists(p string) bool {
	if p == "" {
		return false
	}
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func extractZipBinary(zipPath, dest string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if strings.EqualFold(filepath.Base(f.Name), binaryName()) {
			rc, err := f.Open()
			if err != nil {
				return err
			}
			defer rc.Close()
			return writeFileFromReader(dest, rc)
		}
	}
	return errors.New("arduino-cli binary not found in archive")
}

func extractTarGzBinary(tarPath, dest string) error {
	f, err := os.Open(tarPath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		if strings.EqualFold(filepath.Base(hdr.Name), binaryName()) {
			return writeFileFromReader(dest, tr)
		}
	}
	return errors.New("arduino-cli binary not found in archive")
}

func writeFileFromReader(dest string, r io.Reader) error {
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
