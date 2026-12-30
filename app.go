package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"sort"
	"strings"
	"sync"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"freeduino-ide/internal/serial"
	"freeduino-ide/internal/toolchain"
)

// App is the Wails application backend.
type App struct {
	ctx    context.Context
	tc     *toolchain.Manager
	serial *serial.Monitor

	buildMu     sync.Mutex
	buildCancel context.CancelFunc

	deviceWatchMu sync.Mutex
	deviceWatch   bool
}

// devicePollInterval controls how often the device watcher scans for newly
// connected or disconnected serial ports. Listing serial port names is cheap
// enough for a short interval; arduino-cli is only queried when the set of
// ports actually changes.
const devicePollInterval = 2 * time.Second

// NewApp creates a new App.
func NewApp() *App {
	return &App{
		tc:     toolchain.NewManager(),
		serial: serial.NewMonitor(),
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	_ = os.MkdirAll(a.tc.WorkspaceDir(), 0o755)
	// Seed everything that ships with the app from local embedded copies;
	// startup never touches the network.
	if err := a.tc.SeedBundledIndexes(); err != nil {
		println("seed bundled indexes:", err.Error())
	}
	if err := a.tc.SeedStarterCore(); err != nil {
		println("seed starter core:", err.Error())
	}
	if err := a.tc.SeedStarterLibraries(); err != nil {
		println("seed starter libraries:", err.Error())
	}

	a.startDeviceWatcher(ctx)
}

func (a *App) shutdown(ctx context.Context) {
	_ = a.serial.Close()
	a.CancelBuild()
}

// ---------------------------------------------------------------------------
// Device watcher
// ---------------------------------------------------------------------------

// startDeviceWatcher launches a background loop that polls the OS serial port
// list and notifies the frontend whenever devices are plugged in or removed.
func (a *App) startDeviceWatcher(ctx context.Context) {
	a.deviceWatchMu.Lock()
	if a.deviceWatch {
		a.deviceWatchMu.Unlock()
		return
	}
	a.deviceWatch = true
	a.deviceWatchMu.Unlock()
	go a.watchDevices(ctx)
}

func (a *App) watchDevices(ctx context.Context) {
	last, err := a.serial.ListPorts()
	if err != nil {
		last = nil
	}
	last = sortedPorts(last)

	ticker := time.NewTicker(devicePollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		cur, err := a.serial.ListPorts()
		if err != nil {
			continue
		}
		cur = sortedPorts(cur)
		if samePorts(last, cur) {
			continue
		}
		last = cur

		ev := DevicesEvent{SerialPorts: cur}
		// arduino-cli can take a moment to classify a freshly attached board, so
		// retry briefly when the new port is not reported yet.
		for attempt := 0; attempt < 3; attempt++ {
			ports, listErr := a.tc.ListPorts(ctx)
			if listErr == nil {
				ev.Ports = ports
				ev.PortsValid = true
				if coversPorts(ports, cur) {
					break
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(500 * time.Millisecond):
			}
		}
		wailsruntime.EventsEmit(a.ctx, "devices:changed", ev)
	}
}

func sortedPorts(ports []string) []string {
	out := append([]string(nil), ports...)
	sort.Strings(out)
	return out
}

func samePorts(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func coversPorts(ports []toolchain.Port, serialPorts []string) bool {
	if len(serialPorts) == 0 {
		return true
	}
	have := make(map[string]struct{}, len(ports))
	for _, p := range ports {
		have[p.Address] = struct{}{}
	}
	for _, s := range serialPorts {
		if _, ok := have[s]; !ok {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// Toolchain setup
// ---------------------------------------------------------------------------

// GetSetupStatus reports whether arduino-cli is available.
func (a *App) GetSetupStatus() SetupStatus {
	st := SetupStatus{
		BaseDir:      a.tc.BaseDir(),
		WorkspaceDir: a.tc.WorkspaceDir(),
		Platform:     goruntime.GOOS + "/" + goruntime.GOARCH,
	}
	if p, err := a.tc.Resolve(); err == nil {
		st.Ready = true
		st.BinaryPath = p
		st.Version = a.toolchainVersion()
	}
	return st
}

func (a *App) toolchainVersion() string {
	ctx, cancel := context.WithTimeout(a.ctx, 5*time.Second)
	defer cancel()
	out, err := a.tc.Run(ctx, nil, "version", "--format", "json")
	if err != nil {
		return ""
	}
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		return ""
	}
	for _, k := range []string{"VersionString", "Version"} {
		if v, ok := m[k].(string); ok && v != "" {
			return v
		}
	}
	return ""
}

// EnsureToolchain resolves an available arduino-cli. It never downloads
// anything; when no binary is available the user can pick a local one with
// SelectToolchainBinary.
func (a *App) EnsureToolchain() (SetupStatus, error) {
	if _, err := a.tc.Resolve(); err != nil {
		return a.GetSetupStatus(), errors.New("arduino-cli not found: install it into PATH or select a local binary")
	}
	return a.GetSetupStatus(), nil
}

// SelectToolchainBinary asks the user for a local arduino-cli executable and
// installs it into the managed bin directory.
func (a *App) SelectToolchainBinary() (SetupStatus, error) {
	path, err := wailsruntime.OpenFileDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title: "Select arduino-cli executable",
	})
	if err != nil {
		return a.GetSetupStatus(), err
	}
	if path == "" {
		return a.GetSetupStatus(), nil
	}
	if _, err := a.tc.InstallBinary(path); err != nil {
		return a.GetSetupStatus(), err
	}
	return a.GetSetupStatus(), nil
}

// ---------------------------------------------------------------------------
// Boards / cores / libraries / programmers
// ---------------------------------------------------------------------------

func (a *App) ListBoards() ([]toolchain.Board, error) {
	return a.tc.ListBoards(a.ctx)
}

func (a *App) ListPorts() ([]toolchain.Port, error) {
	return a.tc.ListPorts(a.ctx)
}

func (a *App) ListCores() ([]toolchain.Core, error) {
	return a.tc.ListCores(a.ctx)
}

func (a *App) SearchCores(query string) ([]toolchain.Core, error) {
	return a.tc.SearchCores(a.ctx, query)
}

func (a *App) ListLibraries() ([]toolchain.Library, error) {
	return a.tc.ListLibraries(a.ctx)
}

func (a *App) SearchLibraries(query string) ([]toolchain.Library, error) {
	return a.tc.SearchLibraries(a.ctx, query)
}

func (a *App) ListProgrammers() ([]toolchain.Programmer, error) {
	return a.tc.ListProgrammers(a.ctx)
}

func (a *App) UpdateCoreIndex() (BuildResult, error) {
	ctx, done, err := a.beginOperation()
	if err != nil {
		return BuildResult{}, err
	}
	defer done()
	emit := func(stream, text string) {
		wailsruntime.EventsEmit(a.ctx, "build:output", BuildEvent{Stream: stream, Text: text})
	}
	out, err := a.tc.UpdateIndexes(ctx, emit)
	if err == nil {
		return BuildResult{Success: true, Output: out}, nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		emit("stdout", "[build cancelled]")
		return BuildResult{Success: false, Output: out}, nil
	}
	return BuildResult{Success: false, Output: out}, err
}

func (a *App) InstallCore(id string) (BuildResult, error) {
	return a.installCommand("core", "install", id)
}

func (a *App) UpdateCore(id string) (BuildResult, error) {
	return a.installCommand("core", "upgrade", id)
}

func (a *App) RemoveCore(id string) (BuildResult, error) {
	return a.installCommand("core", "uninstall", id)
}

func (a *App) InstallLibrary(name string) (BuildResult, error) {
	return a.installCommand("lib", "install", name)
}

func (a *App) UninstallLibrary(name string) (BuildResult, error) {
	return a.installCommand("lib", "uninstall", name)
}

// installCommand runs a core/library management command and refreshes the
// completion index since installed headers may have changed.
func (a *App) installCommand(args ...string) (BuildResult, error) {
	if toolchain.IsOffline() && installNeedsNetwork(args) {
		return BuildResult{}, errors.New("offline mode is enabled (FREEDUINO_OFFLINE): installing from the internet is disabled")
	}
	// Make sure the indexes are present so core/library installs resolve URLs
	// from the local copies; this never touches the network.
	_ = a.tc.SeedBundledIndexes()
	ctx, done, err := a.beginOperation()
	if err != nil {
		return BuildResult{}, err
	}
	defer done()
	res, err := a.runCommand(ctx, args...)
	a.tc.InvalidateCompletions()
	return res, err
}

func installNeedsNetwork(args []string) bool {
	if len(args) < 2 {
		return false
	}
	switch args[0] {
	case "core":
		return args[1] == "install" || args[1] == "upgrade"
	case "lib":
		return args[1] == "install"
	}
	return false
}

// GetCompletionIndex returns code-completion symbols scanned from the
// currently installed libraries and cores.
func (a *App) GetCompletionIndex() toolchain.CompletionIndex {
	return a.tc.CompletionIndex()
}

// ReadExternalFile reads a header file from the installed libraries or cores.
// It is used by go-to-definition to open a symbol's source.
func (a *App) ReadExternalFile(path string) (string, error) {
	full, err := a.tc.ResolveExternalFile(path)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// ---------------------------------------------------------------------------
// Build / upload
// ---------------------------------------------------------------------------

// Compile runs arduino-cli compile for the sketch.
func (a *App) Compile(req BuildRequest) (BuildResult, error) {
	return a.build(req, false)
}

// Upload compiles and uploads the sketch to the board.
func (a *App) Upload(req BuildRequest) (BuildResult, error) {
	return a.build(req, true)
}

func (a *App) build(req BuildRequest, upload bool) (BuildResult, error) {
	sketchDir, err := a.resolveSketchDir(req.Sketch)
	if err != nil {
		return BuildResult{}, err
	}

	ctx, done, err := a.beginOperation()
	if err != nil {
		return BuildResult{}, err
	}
	defer done()

	// Make sure the embedded indexes are present so arduino-cli does not try to
	// download them while compiling or uploading.
	_ = a.tc.SeedBundledIndexes()

	// arduino-cli upload only flashes an already compiled sketch: without a
	// prior compile it looks in its own build cache and fails with "Compiled
	// sketch not found". Compile into an explicit output directory first so both
	// Verify and Upload are self-contained.
	buildDir, err := a.prepareBuildDir(req.Sketch)
	if err != nil {
		return BuildResult{}, err
	}

	compileArgs := []string{"compile", "--output-dir", buildDir}
	if req.FQBN != "" {
		compileArgs = append(compileArgs, "--fqbn", req.FQBN)
	}
	if req.Verbose {
		compileArgs = append(compileArgs, "--verbose")
	}
	compileArgs = append(compileArgs, sketchDir)

	res, err := a.runCommand(ctx, compileArgs...)
	if !res.Success || err != nil || !upload {
		return res, err
	}

	uploadArgs := []string{"upload", "--input-dir", buildDir}
	if req.Port != "" {
		uploadArgs = append(uploadArgs, "-p", req.Port)
	}
	if req.Programmer != "" {
		uploadArgs = append(uploadArgs, "--programmer", req.Programmer)
	}
	if req.FQBN != "" {
		uploadArgs = append(uploadArgs, "--fqbn", req.FQBN)
	}
	if req.Verbose {
		uploadArgs = append(uploadArgs, "--verbose")
	}
	uploadArgs = append(uploadArgs, sketchDir)

	upRes, upErr := a.runCommand(ctx, uploadArgs...)
	upRes.Output = res.Output + upRes.Output
	return upRes, upErr
}

// beginOperation reserves the single compile/upload/toolchain slot. The
// returned cleanup func must be called when the operation finishes.
func (a *App) beginOperation() (context.Context, func(), error) {
	a.buildMu.Lock()
	defer a.buildMu.Unlock()
	if a.buildCancel != nil {
		return nil, nil, errors.New("a build is already in progress")
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.buildCancel = cancel
	return ctx, func() {
		a.buildMu.Lock()
		a.buildCancel = nil
		a.buildMu.Unlock()
		cancel()
	}, nil
}

// prepareBuildDir returns a clean output directory for a sketch build. The
// sketch name must be a single path element so RemoveAll can never escape the
// build directory or wipe it.
func (a *App) prepareBuildDir(sketch string) (string, error) {
	name := filepath.Clean(sketch)
	if name == "" || name == "." || name == ".." || filepath.IsAbs(name) || strings.ContainsAny(name, `/\`) {
		return "", errors.New("invalid sketch name")
	}
	dir := filepath.Join(a.tc.BuildDir(), name)
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// CancelBuild stops the running compile/upload command.
func (a *App) CancelBuild() {
	a.buildMu.Lock()
	defer a.buildMu.Unlock()
	if a.buildCancel != nil {
		a.buildCancel()
	}
}

// runCommand runs an arduino-cli command, streaming output via events.
func (a *App) runCommand(ctx context.Context, args ...string) (BuildResult, error) {
	emit := func(stream, text string) {
		wailsruntime.EventsEmit(a.ctx, "build:output", BuildEvent{Stream: stream, Text: text})
	}
	out, err := a.tc.Run(ctx, emit, args...)
	if err == nil {
		return BuildResult{Success: true, Output: out}, nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		wailsruntime.EventsEmit(a.ctx, "build:output", BuildEvent{Stream: "stdout", Text: "[build cancelled]"})
		return BuildResult{Success: false, Output: out}, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return BuildResult{Success: false, Output: out}, nil
	}
	if errors.Is(err, toolchain.ErrNotFound) {
		return BuildResult{Success: false, Output: out}, fmt.Errorf("arduino-cli is not installed; run setup first")
	}
	return BuildResult{Success: false, Output: out}, err
}

// ---------------------------------------------------------------------------
// Serial monitor
// ---------------------------------------------------------------------------

func (a *App) SerialListPorts() ([]string, error) {
	return a.serial.ListPorts()
}

func (a *App) SerialOpen(port string, baud int) error {
	err := a.serial.Open(port, baud, func(data string) {
		wailsruntime.EventsEmit(a.ctx, "serial:data", data)
	}, func() {
		wailsruntime.EventsEmit(a.ctx, "serial:state", SerialState{Open: false})
	})
	if err == nil {
		wailsruntime.EventsEmit(a.ctx, "serial:state", SerialState{Open: true, Port: port, Baud: baud})
	}
	return err
}

func (a *App) SerialClose() error {
	err := a.serial.Close()
	wailsruntime.EventsEmit(a.ctx, "serial:state", SerialState{Open: false})
	return err
}

func (a *App) SerialSend(data string) error {
	return a.serial.Write(data)
}

func (a *App) SerialStatus() SerialState {
	return SerialState{Open: a.serial.IsOpen()}
}

// ---------------------------------------------------------------------------
// Debugger
// ---------------------------------------------------------------------------

// GetDebugInfo returns debugger capability information.
func (a *App) GetDebugInfo() DebugInfo {
	return DebugInfo{
		Supported: false,
		Message: "Full source-level debugging is not implemented in this build. " +
			"Hardware debugging requires an ARM Cortex-M board (Zero, MKR, Nano 33, Portenta) " +
			"with a CMSIS-DAP probe. Classic AVR boards (Uno, Nano, Mega) have no hardware " +
			"debugging support; use Serial.println() or debugWIRE.",
		Boards: []string{
			"arduino:samd:arduino_zero_native",
			"arduino:samd:mkr1000",
			"arduino:samd:nano_33_iot",
			"arduino:mbed_nano:nano33ble",
			"arduino:mbed_portenta:envie_m7",
		},
	}
}
