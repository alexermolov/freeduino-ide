package toolchain

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"embed"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// The bundled directory holds arduino-cli binaries for each target platform
// (arduino-cli-<goos>-<goarch>[.exe]) and the starter directory holds a
// pre-seeded set of libraries. They are committed to the repository for
// Windows and Linux so builds do not depend on downloading anything; the
// placeholder README files keep the embed directives valid in a clean
// checkout. Use scripts/prepare-bundled.mjs to refresh the artifacts.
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

const (
	starterMarkerName     = "starter-libraries.seeded"
	starterCoreMarkerName = "starter-core.seeded"
)

func starterCoreArchiveName() string {
	return "starter/core-" + runtime.GOOS + "-" + runtime.GOARCH + ".tar.gz"
}

// SeedStarterCore extracts the bundled core snapshot (packages/ plus
// inventory.yaml produced by `arduino-cli core install` at build time) into
// the data directory. Existing files are left untouched and seeding happens
// only once per installation.
func (m *Manager) SeedStarterCore() error {
	marker := filepath.Join(m.baseDir, starterCoreMarkerName)
	if fileExists(marker) {
		return nil
	}
	data, err := starterFS.ReadFile(starterCoreArchiveName())
	if err != nil {
		// No bundled core in this build.
		return nil
	}
	if err := os.MkdirAll(m.dataDir, 0o755); err != nil {
		return err
	}
	if err := extractTarGz(bytes.NewReader(data), m.dataDir); err != nil {
		return err
	}
	if err := os.MkdirAll(m.baseDir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(marker, []byte("1\n"), 0o644)
}

// extractTarGz unpacks a tar.gz stream into destRoot without allowing paths to
// escape it. Files that already exist in destRoot are skipped so a user's
// installed versions are never clobbered.
func extractTarGz(r io.Reader, destRoot string) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	root := filepath.Clean(destRoot)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		name := filepath.Clean(filepath.FromSlash(hdr.Name))
		if name == "." || name == "" || filepath.IsAbs(name) || name == ".." || strings.HasPrefix(name, ".."+string(os.PathSeparator)) {
			continue
		}
		dest := filepath.Join(root, name)
		if dest != root && !strings.HasPrefix(dest, root+string(os.PathSeparator)) {
			continue
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(dest, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if info, err := os.Stat(dest); err == nil && info.Mode().IsRegular() {
				continue
			}
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				return err
			}
			mode := hdr.FileInfo().Mode().Perm()
			if mode == 0 {
				mode = 0o644
			}
			f, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			if _, err := io.Copy(f, tr); err != nil {
				f.Close()
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
			_ = os.Chmod(dest, mode)
		case tar.TypeSymlink:
			// The Linux avr-gcc toolchain relies on symlinks (libcc1.so,
			// liblto_plugin.so, ...). Skip absolute or escaping links and
			// anything that already exists.
			linkName := filepath.Clean(filepath.FromSlash(hdr.Linkname))
			if filepath.IsAbs(linkName) || linkName == ".." || strings.HasPrefix(linkName, ".."+string(os.PathSeparator)) {
				continue
			}
			if _, err := os.Lstat(dest); err == nil {
				continue
			}
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				return err
			}
			// Ignore failures on platforms that cannot create symlinks
			// without extra privileges (e.g. Windows).
			_ = os.Symlink(linkName, dest)
		case tar.TypeLink:
			// Hard links (e.g. avr-g++ -> avr-c++) reference another
			// file in the same archive by its path relative to root.
			targetName := filepath.Clean(filepath.FromSlash(hdr.Linkname))
			if targetName == "." || targetName == ".." || filepath.IsAbs(targetName) || strings.HasPrefix(targetName, ".."+string(os.PathSeparator)) {
				continue
			}
			target := filepath.Join(root, targetName)
			if target != root && !strings.HasPrefix(target, root+string(os.PathSeparator)) {
				continue
			}
			if _, err := os.Lstat(dest); err == nil {
				continue
			}
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				return err
			}
			if err := os.Link(target, dest); err != nil {
				// Fall back to copying when hard links are unavailable.
				if copyErr := copyFile(target, dest, hdr.FileInfo().Mode().Perm()); copyErr != nil {
					continue
				}
			}
		}
	}
	return nil
}

// copyFile copies src to dest with the given permissions. It is used as a
// fallback for hard links on filesystems that do not support them.
func copyFile(src, dest string, mode os.FileMode) error {
	if mode == 0 {
		mode = 0o644
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	_ = os.Chmod(dest, mode)
	return nil
}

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
