package detect

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

const manage = "import os\nos.environ.setdefault('DJANGO_SETTINGS_MODULE', 'site_.settings')\n"

func TestAt(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		kinds string
	}{
		"laravel":          {map[string]string{"artisan": "", "bootstrap/app.php": "", "composer.json": "{}", "package.json": "{}"}, "laravel php node"},
		"php":              {map[string]string{"composer.json": "{}"}, "php"},
		"django":           {map[string]string{"manage.py": manage}, "django python"},
		"django brackets":  {map[string]string{"manage.py": `os.environ["DJANGO_SETTINGS_MODULE"] = "a.b"`}, "django python"},
		"other manage.py":  {map[string]string{"manage.py": "print(1)", "requirements.txt": ""}, "python"},
		"node":             {map[string]string{"package.json": "\ufeff{}"}, "node"},
		"broken json":      {map[string]string{"package.json": "{"}, ""},
		"dart":             {map[string]string{"pubspec.yaml": "name: a"}, "dart"},
		"go":               {map[string]string{"go.mod": "module a", "package.json": "{}"}, "go node"},
		"virtual env only": {map[string]string{".venv/pyvenv.cfg": ""}, "python"},
		"nothing":          {map[string]string{"notes.txt": ""}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, c.files)
			got := ""
			if p := At(root); p != nil {
				got = strings.Join(p.Kinds, " ")
			}
			if got != c.kinds {
				t.Errorf("got %q, want %q", got, c.kinds)
			}
		})
	}
}

func TestFind(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"composer.json": "{}", "app/Models/User.php": "", "web/package.json": "{}", "web/src/x.js": ""})
	real, _ := filepath.EvalSymlinks(root)
	if p := Find(filepath.Join(root, "app", "Models")); p == nil || p.Root != real || p.Kinds[0] != "php" {
		t.Errorf("from inside: %+v", p)
	}
	if p := Find(filepath.Join(root, "web", "src")); p == nil || p.Kinds[0] != "node" {
		t.Errorf("the nearest one has to win: %+v", p)
	}
	t.Setenv("HOME", root)
	t.Setenv("USERPROFILE", root)
	if p := Find(filepath.Join(root, "app")); p != nil {
		t.Errorf("the home folder isn't a project: %+v", p)
	}
}

func TestProduction(t *testing.T) {
	for text, want := range map[string]bool{"APP_ENV=production\n": true, "APP_NAME=x\nAPP_ENV = \"prod\"": true, "APP_ENV=local": false, "# APP_ENV=production": false, "MY_APP_ENV=production": false} {
		root := t.TempDir()
		write(t, root, map[string]string{"artisan": "", "bootstrap/app.php": "", ".env": text})
		if got := At(root).Production; got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}
