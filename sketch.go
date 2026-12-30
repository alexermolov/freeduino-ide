package main

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// sketchNameRe matches characters that are not allowed in a sketch folder
// name. Arduino sketch names may only contain letters, digits, underscores
// and hyphens; spaces and other characters are rejected by arduino-cli.
var sketchNameRe = regexp.MustCompile(`[^a-zA-Z0-9_\-]`)

// sanitizeSketchName turns a user-supplied name into a valid Arduino sketch
// folder name. Invalid characters are replaced with underscores and the name
// is forced to start with a letter or underscore, matching the Arduino sketch
// specification that arduino-cli enforces at compile time.
func sanitizeSketchName(raw string) string {
	name := strings.TrimSpace(raw)
	name = sketchNameRe.ReplaceAllString(name, "_")
	if name == "" {
		return ""
	}
	c := name[0]
	isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
	if !isLetter {
		name = "_" + name
	}
	return name
}

func (a *App) workspaceDir() string {
	return a.tc.WorkspaceDir()
}

// safeJoin joins rel onto base, refusing paths that escape base or refer to
// base itself (an empty or "." path would otherwise target the whole workspace).
func safeJoin(base, rel string) (string, error) {
	rel = filepath.Clean(rel)
	if rel == "" || rel == "." || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || strings.HasPrefix(rel, "../") {
		return "", errors.New("invalid path")
	}
	full := filepath.Join(base, rel)
	absBase, err := filepath.Abs(base)
	if err != nil {
		return "", err
	}
	absFull, err := filepath.Abs(full)
	if err != nil {
		return "", err
	}
	if absFull != absBase && !strings.HasPrefix(absFull, absBase+string(os.PathSeparator)) {
		return "", errors.New("path escapes workspace")
	}
	return full, nil
}

// GetWorkspaceDir returns the absolute sketches directory.
func (a *App) GetWorkspaceDir() string {
	return a.workspaceDir()
}

// ListSketches returns sketches (folders containing a .ino file) in the workspace.
func (a *App) ListSketches() ([]Sketch, error) {
	ws := a.workspaceDir()
	if err := os.MkdirAll(ws, 0o755); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(ws)
	if err != nil {
		return nil, err
	}
	sketches := make([]Sketch, 0)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(ws, e.Name())
		if !containsIno(dir) {
			continue
		}
		sketches = append(sketches, Sketch{Name: e.Name(), Path: e.Name()})
	}
	sort.Slice(sketches, func(i, j int) bool { return sketches[i].Name < sketches[j].Name })
	return sketches, nil
}

func containsIno(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".ino") {
			return true
		}
	}
	return false
}

// CreateSketch creates a new sketch folder with a template .ino file.
func (a *App) CreateSketch(name string) (Sketch, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Sketch{}, errors.New("sketch name is empty")
	}
	name = sanitizeSketchName(name)
	if name == "" {
		return Sketch{}, errors.New("invalid sketch name")
	}
	dir := filepath.Join(a.workspaceDir(), name)
	if _, err := os.Stat(dir); err == nil {
		return Sketch{}, errors.New("sketch already exists")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Sketch{}, err
	}
	ino := filepath.Join(dir, name+".ino")
	tmpl := "void setup() {\n  // put your setup code here, to run once:\n\n}\n\nvoid loop() {\n  // put your main code here, to run repeatedly:\n\n}\n"
	if err := os.WriteFile(ino, []byte(tmpl), 0o644); err != nil {
		return Sketch{}, err
	}
	return a.OpenSketch(name)
}

func (a *App) OpenSketch(name string) (Sketch, error) {
	dir, err := safeJoin(a.workspaceDir(), name)
	if err != nil {
		return Sketch{}, err
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return Sketch{}, errors.New("sketch not found")
	}
	files := make([]SketchFile, 0)
	filepath.Walk(dir, func(path string, fi os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if fi.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(a.workspaceDir(), path)
		if err != nil {
			return nil
		}
		files = append(files, SketchFile{
			Name: fi.Name(),
			Path: filepath.ToSlash(rel),
			Ext:  strings.TrimPrefix(filepath.Ext(fi.Name()), "."),
		})
		return nil
	})
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return Sketch{Name: name, Path: name, Files: files}, nil
}

// ReadFile reads a workspace-relative file.
func (a *App) ReadFile(relPath string) (string, error) {
	full, err := safeJoin(a.workspaceDir(), relPath)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// SaveFile writes a workspace-relative file.
func (a *App) SaveFile(relPath, content string) error {
	full, err := safeJoin(a.workspaceDir(), relPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	return os.WriteFile(full, []byte(content), 0o644)
}

// NewFile creates a new empty file inside a sketch.
func (a *App) NewFile(relPath string) error {
	full, err := safeJoin(a.workspaceDir(), relPath)
	if err != nil {
		return err
	}
	if _, err := os.Stat(full); err == nil {
		return errors.New("file already exists")
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	return os.WriteFile(full, []byte{}, 0o644)
}

// DeleteFile removes a workspace-relative file.
func (a *App) DeleteFile(relPath string) error {
	full, err := safeJoin(a.workspaceDir(), relPath)
	if err != nil {
		return err
	}
	return os.Remove(full)
}

// DeleteSketch removes a sketch folder and its contents.
func (a *App) DeleteSketch(name string) error {
	full, err := safeJoin(a.workspaceDir(), name)
	if err != nil {
		return err
	}
	return os.RemoveAll(full)
}

// resolveSketchDir returns the absolute directory of a sketch.
func (a *App) resolveSketchDir(name string) (string, error) {
	dir, err := safeJoin(a.workspaceDir(), name)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return "", errors.New("sketch directory not found")
	}
	return dir, nil
}
