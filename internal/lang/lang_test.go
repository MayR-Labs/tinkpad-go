package lang

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	for in, want := range map[string]string{"JS": "javascript", "py": "python", "laravel": "laravel", "node": "node", "ruby": ""} {
		if k, _ := Parse(in); k.ID != want {
			t.Errorf("%s: %q", in, k.ID)
		}
	}
}

func fake(t *testing.T, dir, name, says string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("#!/bin/sh\necho '"+says+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFind(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses shell scripts")
	}
	a, b, root := t.TempDir(), t.TempDir(), t.TempDir()
	environ := []string{"PATH=" + a + ":.:" + b}
	py := Of("python")
	if _, err := py.Find(environ, "", ""); !errors.Is(err, ErrMissing) {
		t.Errorf("nothing there: %v", err)
	}
	fake(t, a, "python3", "a program that only opens a shop")
	good := fake(t, b, "python3", "Python 3.12.1")
	if p, err := py.Find(environ, "", ""); err != nil || p.Path != good || p.Version != "3.12.1" {
		t.Errorf("past one that doesn't work: %+v %v", p, err)
	}
	venv := fake(t, filepath.Join(root, ".venv", "bin"), "python", "Python 3.11.0")
	_ = os.WriteFile(filepath.Join(root, ".venv", "pyvenv.cfg"), nil, 0o644)
	if p, _ := py.Find(environ, root, ""); p.Path != venv {
		t.Errorf("the project's own comes first: %+v", p)
	}
	old := fake(t, b, "node", "v12.0.0")
	if _, err := Of("node").Find(environ, "", ""); err == nil || !strings.Contains(err.Error(), "too old") {
		t.Errorf("too old: %v", err)
	}
	if _, err := py.Find(environ, "", old); err == nil {
		t.Error("node was taken for python")
	}
}

func TestHints(t *testing.T) {
	for _, l := range Langs {
		if len(l.Hints(nil)) == 0 && runtime.GOOS == "darwin" {
			t.Errorf("%s has no hint for macOS", l.ID)
		}
		if l.URL == "" {
			t.Errorf("%s has no address", l.ID)
		}
	}
}

func TestAll(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses shell scripts")
	}
	home, bin, nvm, root := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "[nvm]"), t.TempDir()
	t.Setenv("HOME", home)
	first := fake(t, bin, "node", "v22.1.0")
	fake(t, filepath.Join(nvm, "versions", "node", "v26.0.0", "bin"), "node", "v26.0.0")
	fake(t, filepath.Join(nvm, "versions", "node", "v24.9.0", "bin"), "node", "v24.9.0")
	fake(t, filepath.Join(nvm, "versions", "node", "v8.0.0", "bin"), "node", "v8.0.0")
	fake(t, filepath.Join(home, ".volta", "tools", "image", "node", "24.10.0", "bin"), "node", "v24.10.0")
	if err := os.Symlink(first, filepath.Join(home, "node")); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(root, ".nvmrc"), []byte("24"), 0o644)
	got := []string{}
	for _, x := range Of("node").All([]string{"PATH=" + bin + ":" + home, "NVM_DIR=" + nvm}, root) {
		if strings.HasPrefix(x.Path, "/usr/") || strings.HasPrefix(x.Path, "/opt/") || strings.HasPrefix(x.Path, "/home/linuxbrew") {
			continue // Homebrew's, on the computer that runs this
		}
		got = append(got, fmt.Sprint(x.Version, " ", x.From, " ", x.Fits))
	}
	if want := "22.1.0 PATH false,26.0.0 nvm false,24.10.0 Volta true,24.9.0 nvm true"; strings.Join(got, ",") != want {
		t.Errorf("got  %s\nwant %s", strings.Join(got, ","), want)
	}
}
