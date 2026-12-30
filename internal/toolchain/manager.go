package toolchain

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// ErrNotFound is returned when the arduino-cli binary cannot be located.
var ErrNotFound = errors.New("arduino-cli not found")

// EmitFunc receives streamed output lines from a running command.
type EmitFunc func(stream, text string)

// Manager locates (and if needed downloads) arduino-cli and runs commands
// using an isolated data directory under the application config folder.
type Manager struct {
	mu           sync.Mutex
	bin          string
	baseDir      string
	binDir       string
	dataDir      string
	downloadDir  string
	userDir      string
	workspaceDir string
	buildDir     string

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
	return NewManagerWithBase(base)
}

// NewManagerWithBase creates a Manager whose isolated directories live under
// base. Tests use it to keep files out of the real user config directory.
func NewManagerWithBase(base string) *Manager {
	return &Manager{
		baseDir:      base,
		binDir:       filepath.Join(base, "bin"),
		dataDir:      filepath.Join(base, "arduino"),
		downloadDir:  filepath.Join(base, "arduino", "downloads"),
		userDir:      filepath.Join(base, "arduino", "user"),
		workspaceDir: filepath.Join(base, "sketches"),
		buildDir:     filepath.Join(base, "build"),
	}
}

func (m *Manager) BaseDir() string      { return m.baseDir }
func (m *Manager) WorkspaceDir() string { return m.workspaceDir }
func (m *Manager) DataDir() string      { return m.dataDir }
func (m *Manager) BuildDir() string     { return m.buildDir }

func (m *Manager) env() []string {
	return []string{
		"ARDUINO_DIRECTORIES_DATA=" + m.dataDir,
		"ARDUINO_DIRECTORIES_DOWNLOADS=" + m.downloadDir,
		"ARDUINO_DIRECTORIES_USER=" + m.userDir,
		"ARDUINO_UPDATER_ENABLE_NOTIFICATION=false",
	}
}

// Resolve returns the path to a usable arduino-cli binary, preferring the
// managed copy (installed by the user or extracted from the bundled binary),
// then the copy in PATH.
func (m *Manager) Resolve() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.bin != "" {
		if fileExists(m.bin) {
			return m.bin, nil
		}
		m.bin = ""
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
	if p, err := exec.LookPath("arduino-cli"); err == nil {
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

// InstallBinary validates src as an arduino-cli executable and copies it into
// the managed bin directory so the app can use it without any network access.
func (m *Manager) InstallBinary(src string) (string, error) {
	src = strings.TrimSpace(src)
	if src == "" {
		return "", errors.New("empty arduino-cli path")
	}
	info, err := os.Stat(src)
	if err != nil {
		return "", fmt.Errorf("arduino-cli binary: %w", err)
	}
	if info.IsDir() {
		return "", errors.New("arduino-cli path is a directory")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, src, "version", "--format", "json").CombinedOutput(); err != nil {
		return "", fmt.Errorf("not a working arduino-cli binary: %v: %s", err, strings.TrimSpace(string(out)))
	}
	if err := os.MkdirAll(m.binDir, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(m.binDir, binaryName())
	if !sameFilePath(src, dest) {
		if err := copyFileAtomic(src, dest); err != nil {
			return "", err
		}
	}
	_ = os.Chmod(dest, 0o755)
	m.mu.Lock()
	m.bin = dest
	m.mu.Unlock()
	return dest, nil
}

func sameFilePath(a, b string) bool {
	aa, errA := filepath.Abs(a)
	bb, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return false
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(aa, bb)
	}
	return aa == bb
}

func copyFileAtomic(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dest), filepath.Base(dest)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := io.Copy(tmp, in); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, dest); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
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
	ID               string                    `json:"id"`
	Name             string                    `json:"name"`
	Author           string                    `json:"author"`
	Maintainer       string                    `json:"maintainer"`
	InstalledVersion string                    `json:"installed_version"`
	LatestVersion    string                    `json:"latest_version"`
	Releases         map[string]rawCoreRelease `json:"releases"`
}

// rawCoreRelease is a single version entry of a platform as reported by
// arduino-cli 1.x (core search/list --format json). The display name lives
// inside the release instead of the top-level platform object.
type rawCoreRelease struct {
	Name string `json:"name"`
}

// rawCoreName resolves the platform display name. Older arduino-cli versions
// put it at the top level; 1.x nests it under releases[<version>].name.
func rawCoreName(c rawCore) string {
	if c.Name != "" {
		return c.Name
	}
	if r, ok := c.Releases[c.LatestVersion]; ok && r.Name != "" {
		return r.Name
	}
	if r, ok := c.Releases[c.InstalledVersion]; ok && r.Name != "" {
		return r.Name
	}
	for _, r := range c.Releases {
		if r.Name != "" {
			return r.Name
		}
	}
	return ""
}

func mapCores(raw []rawCore) []Core {
	out := make([]Core, 0, len(raw))
	for _, c := range raw {
		author := c.Author
		if author == "" {
			author = c.Maintainer
		}
		out = append(out, Core{
			ID:               c.ID,
			Name:             rawCoreName(c),
			Author:           author,
			InstalledVersion: c.InstalledVersion,
			LatestVersion:    c.LatestVersion,
			Installed:        c.InstalledVersion != "",
		})
	}
	return out
}

func parseCores(out string) ([]Core, error) {
	var arr []rawCore
	if err := decodeJSON(out, &arr); err == nil {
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

// ListCores returns the platforms shown in the Boards Manager: everything the
// indexes offer (with install status), not only installed cores.
func (m *Manager) ListCores(ctx context.Context) ([]Core, error) {
	_ = m.SeedBundledIndexes()
	// "core search" without keywords lists every platform in the indexes, while
	// "core list" only reports installed ones. Prefer the full listing so an
	// index update is reflected in the UI, and fall back to "core list" when
	// searching fails (missing indexes on an unseeded build).
	searchOut, searchErr := m.Run(ctx, nil, "core", "search", "", "--format", "json")
	if searchErr == nil {
		if cores, err := parseCores(searchOut); err == nil {
			return cores, nil
		}
	}
	out, err := m.Run(ctx, nil, "core", "list", "--format", "json")
	if err != nil {
		if searchErr != nil {
			return nil, fmt.Errorf("%w: %s", searchErr, strings.TrimSpace(searchOut))
		}
		return nil, fmt.Errorf("%w: %s", err, strings.TrimSpace(out))
	}
	return parseCores(out)
}

func (m *Manager) SearchCores(ctx context.Context, query string) ([]Core, error) {
	_ = m.SeedBundledIndexes()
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
	_ = m.SeedBundledIndexes()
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

func fileExists(p string) bool {
	if p == "" {
		return false
	}
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}
