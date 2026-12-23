package lang

import (
	"errors"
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
