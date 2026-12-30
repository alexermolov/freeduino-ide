package toolchain

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

// The bundled directory holds arduino-cli binaries for each target platform
// (arduino-cli-<goos>-<goarch>[.exe]) and the starter directory holds a
// pre-seeded set of libraries. Both are populated at build time by
// scripts/prepare-bundled.mjs; the placeholder README files keep the embed
// directives valid in a clean checkout.
//
//go:embed all:bundled
var bundledFS embed.FS

//go:embed all:starter
var starterFS embed.FS

func bundledBinaryName() string {
	name := "arduino-cli-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

// installBundledBinary extracts the embedded arduino-cli for the current
// platform into the managed bin directory. It reports whether a bundled
// binary was available.
func (m *Manager) installBundledBinary() (string, bool) {
	data, err := bundledFS.ReadFile("bundled/" + bundledBinaryName())
	if err != nil {
		return "", false
	}
	if err := os.MkdirAll(m.binDir, 0o755); err != nil {
		return "", false
	}
	dest := filepath.Join(m.binDir, binaryName())
	tmp := dest + ".tmp"
	if err := os.WriteFile(tmp, data, 0o755); err != nil {
		return "", false
	}
	_ = os.Chmod(tmp, 0o755)
	_ = os.Remove(dest)
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return "", false
	}
	return dest, true
}

const starterMarkerName = "starter-libraries.seeded"

// SeedStarterLibraries copies the bundled starter libraries into the isolated
// user library directory. Libraries that already exist in the user directory
// are left untouched, and seeding happens only once per installation.
func (m *Manager) SeedStarterLibraries() error {
	marker := filepath.Join(m.baseDir, starterMarkerName)
	if fileExists(marker) {
		return nil
	}

	entries, err := fs.ReadDir(starterFS, "starter/libraries")
	if err != nil {
		// No starter libraries embedded in this build.
		return nil
	}

	libRoot := filepath.Join(m.userDir, "libraries")
	if err := os.MkdirAll(libRoot, 0o755); err != nil {
		return err
	}

	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dest := filepath.Join(libRoot, e.Name())
		if _, err := os.Stat(dest); err == nil {
			// A library with this name is already present; don't overwrite it.
			continue
		}
		if err := copyFSDir(starterFS, "starter/libraries/"+e.Name(), dest); err != nil {
			return err
		}
	}

	if err := os.MkdirAll(m.baseDir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(marker, []byte("1\n"), 0o644)
}

func copyFSDir(src fs.FS, srcRoot, destRoot string) error {
	return fs.WalkDir(src, srcRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(filepath.FromSlash(srcRoot), filepath.FromSlash(p))
		if err != nil {
			return err
		}
		dest := filepath.Join(destRoot, rel)
		if d.IsDir() {
			return os.MkdirAll(dest, 0o755)
		}
		data, err := fs.ReadFile(src, p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		return os.WriteFile(dest, data, 0o644)
	})
}
