// Package detect finds out what kind of project a folder belongs to
package detect

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Project is a folder Tinkpad can run code in
type Project struct {
	ID   string `json:"id"`
	Root string `json:"root"`
	Name string `json:"name"`
	// Kinds are the pads that fit it, the best one first
	Kinds []string `json:"kinds"`
	// Production is set when the project's own settings say it is one
	Production bool `json:"production,omitempty"`
	// Flutter projects can't run code that draws
	Flutter bool `json:"flutter,omitempty"`
}

// Find looks in dir and the folders above it for a project. The nearest one
// wins. The home folder never counts: a stray package.json there would claim
// everything inside it.
func Find(dir string) *Project {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	home, _ := os.UserHomeDir()
	if real, err := filepath.EvalSymlinks(home); err == nil {
		home = real
	}
	for {
		up := filepath.Dir(dir)
		if dir == home || dir == up {
			return nil
		}
		if p := At(dir); p != nil {
			return p
		}
		dir = up
	}
}

// At looks at one folder only
func At(root string) *Project {
	p := &Project{ID: id(root), Root: root, Name: filepath.Base(root), Kinds: []string{}}
	has := func(names ...string) bool {
		for _, n := range names {
			if _, err := os.Stat(filepath.Join(root, n)); err == nil {
				return true
			}
		}
		return false
	}
	add := func(kind string, when bool) {
		if when {
			p.Kinds = append(p.Kinds, kind)
		}
	}
	laravel := has("artisan") && has("bootstrap/app.php")
	django := DjangoSettings(root) != ""
	add("laravel", laravel)
	add("django", django)
	add("dart", has("pubspec.yaml"))
	add("go", has("go.mod"))
	add("php", laravel || has("composer.json"))
	add("python", django || has("pyproject.toml", "requirements.txt", "setup.py", "setup.cfg", "Pipfile", ".venv/pyvenv.cfg", "venv/pyvenv.cfg"))
	add("node", isNode(root))
	if len(p.Kinds) == 0 {
		return nil
	}
	if laravel {
		p.Production = production.MatchString(text(root, ".env"))
	}
	p.Flutter = flutter.MatchString(text(root, "pubspec.yaml"))
	return p
}

var (
	settings   = regexp.MustCompile(`DJANGO_SETTINGS_MODULE['"]\s*(?:,|\]\s*=)\s*['"]([\w.]+)['"]`)
	production = regexp.MustCompile(`(?mi)^\s*APP_ENV\s*=\s*["']?prod(uction)?["']?\s*$`)
	flutter    = regexp.MustCompile(`(?m)^\s+sdk:\s*flutter\s*$`)
)

// DjangoSettings reads the settings module named in manage.py
func DjangoSettings(root string) string {
	if m := settings.FindStringSubmatch(text(root, "manage.py")); m != nil {
		return m[1]
	}
	return ""
}

func isNode(root string) bool {
	b := text(root, "package.json")
	return b != "" && json.Valid([]byte(b))
}

func text(root, name string) string {
	b, _ := os.ReadFile(filepath.Join(root, name))
	return strings.TrimPrefix(string(b), "\ufeff")
}

func id(root string) string {
	h := sha256.Sum256([]byte(root))
	return hex.EncodeToString(h[:6])
}
