package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"freeduino-ide/internal/toolchain"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	return &App{tc: toolchain.NewManagerWithBase(t.TempDir())}
}

func TestSafeJoinValidRelative(t *testing.T) {
	base := t.TempDir()
	full, err := safeJoin(base, "a/b.txt")
	if err != nil {
		t.Fatalf("safeJoin rejected a valid path: %v", err)
	}
	if want := filepath.Join(base, "a", "b.txt"); full != want {
		t.Fatalf("safeJoin = %q; want %q", full, want)
	}
}

func TestSafeJoinRejectsEscapes(t *testing.T) {
	base := t.TempDir()
	absOutside := filepath.Join(t.TempDir(), "secret.txt")
	bad := []string{
		"..",
		"../secret",
		"a/../../secret",
		absOutside,
	}
	for _, p := range bad {
		if _, err := safeJoin(base, p); err == nil {
			t.Errorf("safeJoin(%q) succeeded; want error", p)
		}
	}
}

func TestSafeJoinRejectsEmptyAndRoot(t *testing.T) {
	base := t.TempDir()
	for _, p := range []string{"", ".", "./", "a/..", "a/../"} {
		if _, err := safeJoin(base, p); err == nil {
			t.Errorf("safeJoin(%q) succeeded; want error", p)
		}
	}
}

func TestDeleteSketchRejectsWorkspaceRoot(t *testing.T) {
	a := newTestApp(t)
	if _, err := a.CreateSketch("Blink"); err != nil {
		t.Fatalf("CreateSketch: %v", err)
	}
	for _, name := range []string{"", ".", "Blink/.."} {
		if err := a.DeleteSketch(name); err == nil {
			t.Errorf("DeleteSketch(%q) succeeded; want error", name)
		}
	}
	if _, err := a.OpenSketch("Blink"); err != nil {
		t.Fatalf("sketch was deleted by a rejected DeleteSketch: %v", err)
	}
}

func TestPrepareBuildDirRejectsInvalidSketch(t *testing.T) {
	a := newTestApp(t)
	for _, name := range []string{"", ".", "..", "sub/dir", `sub\dir`} {
		if _, err := a.prepareBuildDir(name); err == nil {
			t.Errorf("prepareBuildDir(%q) succeeded; want error", name)
		}
	}
	dir, err := a.prepareBuildDir("Blink")
	if err != nil {
		t.Fatalf("prepareBuildDir(Blink): %v", err)
	}
	if want := filepath.Join(a.tc.BuildDir(), "Blink"); dir != want {
		t.Fatalf("prepareBuildDir(Blink) = %q; want %q", dir, want)
	}
}

func TestCreateSketchSanitizesName(t *testing.T) {
	a := newTestApp(t)
	cases := []struct{ in, want string }{
		{"Blink", "Blink"},
		{"My Sketch", "My_Sketch"},
		{"1st", "_1st"},
		{"bad/name", "bad_name"},
		{"  spaced  ", "spaced"},
	}
	for _, c := range cases {
		sk, err := a.CreateSketch(c.in)
		if err != nil {
			t.Fatalf("CreateSketch(%q): %v", c.in, err)
		}
		if sk.Name != c.want {
			t.Errorf("CreateSketch(%q).Name = %q; want %q", c.in, sk.Name, c.want)
		}
	}
}

func TestCreateSketchRejectsEmptyAndDuplicate(t *testing.T) {
	a := newTestApp(t)
	if _, err := a.CreateSketch("   "); err == nil {
		t.Fatal("expected error for empty sketch name")
	}
	if _, err := a.CreateSketch("Blink"); err != nil {
		t.Fatalf("first CreateSketch: %v", err)
	}
	if _, err := a.CreateSketch("Blink"); err == nil {
		t.Fatal("expected error for duplicate sketch name")
	}
}

func TestSketchFileCRUD(t *testing.T) {
	a := newTestApp(t)
	if _, err := a.CreateSketch("Blink"); err != nil {
		t.Fatalf("CreateSketch: %v", err)
	}

	if err := a.SaveFile("Blink/Blink.ino", "void setup() {}\n"); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}
	got, err := a.ReadFile("Blink/Blink.ino")
	if err != nil || got != "void setup() {}\n" {
		t.Fatalf("ReadFile = %q, %v", got, err)
	}

	if err := a.NewFile("Blink/extra.h"); err != nil {
		t.Fatalf("NewFile: %v", err)
	}
	if err := a.NewFile("Blink/extra.h"); err == nil {
		t.Fatal("expected error for duplicate NewFile")
	}

	sk, err := a.OpenSketch("Blink")
	if err != nil {
		t.Fatalf("OpenSketch: %v", err)
	}
	var paths []string
	for _, f := range sk.Files {
		paths = append(paths, f.Path)
	}
	for _, want := range []string{"Blink/Blink.ino", "Blink/extra.h"} {
		found := false
		for _, p := range paths {
			if p == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("OpenSketch files = %v; missing %q", paths, want)
		}
	}

	if err := a.DeleteFile("Blink/extra.h"); err != nil {
		t.Fatalf("DeleteFile: %v", err)
	}
	if _, err := os.Stat(filepath.Join(a.workspaceDir(), "Blink", "extra.h")); !os.IsNotExist(err) {
		t.Fatalf("extra.h still exists after DeleteFile: %v", err)
	}

	if err := a.DeleteSketch("Blink"); err != nil {
		t.Fatalf("DeleteSketch: %v", err)
	}
	if _, err := a.OpenSketch("Blink"); err == nil {
		t.Fatal("expected OpenSketch to fail after DeleteSketch")
	}
}

func TestSketchFileOperationsRejectEscape(t *testing.T) {
	a := newTestApp(t)
	if err := a.SaveFile("../escape.txt", "x"); err == nil || !strings.Contains(err.Error(), "invalid path") {
		t.Fatalf("SaveFile escape error = %v; want invalid path", err)
	}
	if _, err := a.ReadFile("../escape.txt"); err == nil {
		t.Fatal("expected ReadFile escape to fail")
	}
	if err := a.DeleteSketch("../other"); err == nil {
		t.Fatal("expected DeleteSketch escape to fail")
	}
}
