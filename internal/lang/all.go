package lang

import (
	"cmp"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/MayR-Labs/tinkpad-go/internal/env"
)

// Installed is a program found on this computer
type Installed struct {
	Program
	From string `json:"from"`           // where it was found, such as "nvm"
	Fits bool   `json:"fits,omitempty"` // it is a version the project asks for
}

// place is where a version manager or installer keeps its versions. ~ is the
// home folder, and $NAME a variable; a place with one that isn't set is passed
// over.
type place struct{ from, glob string }

var places = map[string][]place{
	"node": {
		{"nvm", "$NVM_DIR/versions/node/*/bin/node"}, {"nvm", "~/.nvm/versions/node/*/bin/node"},
		{"Herd", "~/Library/Application Support/Herd/config/nvm/versions/node/*/bin/node"},
		{"fnm", "$FNM_DIR/node-versions/*/installation/bin/node"}, {"fnm", "~/.local/share/fnm/node-versions/*/installation/bin/node"}, {"fnm", "~/Library/Application Support/fnm/node-versions/*/installation/bin/node"},
		{"Volta", "~/.volta/tools/image/node/*/bin/node"},
		{"asdf", "~/.asdf/installs/nodejs/*/bin/node"}, {"mise", "~/.local/share/mise/installs/node/*/bin/node"},
		{"nvm", "$NVM_HOME/v*/node.exe"}, {"nvm", "$APPDATA/nvm/v*/node.exe"}, {"Herd", "~/.config/herd/bin/nvm/v*/node.exe"}, {"fnm", "$APPDATA/fnm/node-versions/*/installation/node.exe"},
		{"Volta", "$LOCALAPPDATA/Volta/tools/image/node/*/node.exe"}, {"Program Files", "$PROGRAMFILES/nodejs/node.exe"},
	},
	"php": {
		{"Herd", "~/Library/Application Support/Herd/bin/php[0-9][0-9]"}, {"Herd", "~/.config/herd/bin/php*/php.exe"}, {"Herd", "~/.config/herd-lite/bin/php"},
		{"asdf", "~/.asdf/installs/php/*/bin/php"}, {"mise", "~/.local/share/mise/installs/php/*/bin/php"}, {"phpenv", "~/.phpenv/versions/*/bin/php"},
		{"MAMP", "/Applications/MAMP/bin/php/php*/bin/php"}, {"Laragon", "C:/laragon/bin/php/php-*/php.exe"}, {"XAMPP", "C:/xampp/php/php.exe"},
	},
	"python": {
		{"pyenv", "$PYENV_ROOT/versions/*/bin/python"}, {"pyenv", "~/.pyenv/versions/*/bin/python"}, {"pyenv", "~/.pyenv/pyenv-win/versions/*/python.exe"},
		{"uv", "~/.local/share/uv/python/*/bin/python3"}, {"uv", "$APPDATA/uv/python/*/python.exe"},
		{"asdf", "~/.asdf/installs/python/*/bin/python"}, {"mise", "~/.local/share/mise/installs/python/*/bin/python"},
		{"python.org", "/Library/Frameworks/Python.framework/Versions/3.*/bin/python3"}, {"python.org", "$LOCALAPPDATA/Programs/Python/Python3*/python.exe"}, {"python.org", "$PROGRAMFILES/Python3*/python.exe"},
	},
	"dart": {
		{"Flutter", "$FLUTTER_ROOT/bin/cache/dart-sdk/bin/dart*"}, {"Flutter", "~/flutter/bin/cache/dart-sdk/bin/dart*"}, {"fvm", "~/fvm/versions/*/bin/cache/dart-sdk/bin/dart*"},
		{"asdf", "~/.asdf/installs/dart/*/dart-sdk/bin/dart"}, {"mise", "~/.local/share/mise/installs/dart/*/bin/dart"}, {"Program Files", "$PROGRAMFILES/Dart/dart-sdk/bin/dart.exe"},
	},
	"go": {
		{"Go SDK", "~/sdk/go*/bin/go*"}, {"downloaded by Go", "$GOMODCACHE/golang.org/toolchain@*/bin/go*"}, {"downloaded by Go", "~/go/pkg/mod/golang.org/toolchain@*/bin/go*"},
		{"asdf", "~/.asdf/installs/golang/*/go/bin/go"}, {"mise", "~/.local/share/mise/installs/go/*/bin/go"},
		{"go.dev", "/usr/local/go/bin/go"}, {"system", "/usr/lib/go-*/bin/go"}, {"go.dev", "$PROGRAMFILES/Go/bin/go.exe"},
	},
}

// formulas are the names Homebrew has versions under, such as node@22
var formulas = map[string]string{"node": "bin/node", "php": "bin/php", "python": "bin/python3*", "go": "bin/go", "dart": "bin/dart"}

// versioned matches programs that carry their version in their name
var versioned = map[string]*regexp.Regexp{
	"php":    regexp.MustCompile(`^php\d(\.?\d)?$`),
	"python": regexp.MustCompile(`^python3\.\d+$`),
	"go":     regexp.MustCompile(`^go1\.\d+(\.\d+)?$`),
}

var plainName = regexp.MustCompile(`^(node|php[\d.]*|python[\d.]*|dart|go)$`)

// All finds every version on this computer: the project's own, those on the
// PATH, and those that version managers keep. The first is the one that runs
// when nobody chose; the others come from the newest to the oldest.
func (l *Lang) All(environ []string, root string) []Installed {
	var tries []Installed
	add := func(from string, paths ...string) {
		for _, p := range paths {
			tries = append(tries, Installed{Program: Program{Path: p}, From: from})
		}
	}
	if l.ID == "python" {
		for _, v := range venvs(environ, root) {
			from := "active environment"
			if rel, err := filepath.Rel(root, v); err == nil && root != "" && !strings.HasPrefix(rel, "..") {
				from = "the project's " + strings.SplitN(filepath.ToSlash(rel), "/", 2)[0]
			}
			add(from, v)
		}
	}
	own := len(tries)
	for _, name := range l.programs {
		add("PATH", onPath(environ, name)...)
	}
	if re := versioned[l.ID]; re != nil {
		for _, dir := range filepath.SplitList(env.Get(environ, "PATH")) {
			if !filepath.IsAbs(dir) {
				continue
			}
			files, _ := os.ReadDir(dir)
			for _, f := range files {
				if re.MatchString(strings.TrimSuffix(f.Name(), ".exe")) {
					add("PATH", filepath.Join(dir, f.Name()))
				}
			}
		}
	}
	if runtime.GOOS != "windows" {
		for _, brew := range []string{"/opt/homebrew", "/usr/local", "/home/linuxbrew/.linuxbrew"} {
			for _, f := range []string{l.ID, l.ID + "@*"} {
				add("Homebrew", glob(environ, brew+"/opt/"+f+"/"+formulas[l.ID])...)
			}
		}
	}
	for _, p := range places[l.ID] {
		add(p.from, glob(environ, p.glob)...)
	}

	// The same program can be reached in many ways. A virtual environment's is
	// a link to the one it was made with, and still another one.
	seen := map[string]bool{}
	var once []Installed
	for i, t := range tries {
		key := t.Path
		if i >= own {
			if real, err := filepath.EvalSymlinks(t.Path); err == nil {
				key = real
			}
		}
		if !seen[key] {
			seen[key] = true
			once = append(once, t)
		}
	}
	ok := make([]bool, len(once))
	var wg sync.WaitGroup
	room := make(chan struct{}, 4)
	for i := range once {
		wg.Go(func() {
			room <- struct{}{}
			defer func() { <-room }()
			p, err := l.check(environ, once[i].Path)
			once[i].Program, ok[i] = p, err == nil
		})
	}
	wg.Wait()
	w := l.wants(root)
	out := []Installed{}
	for i, x := range once {
		if ok[i] {
			x.Fits = w.fits != nil && w.fits(x.Program)
			out = append(out, x)
		}
	}
	if len(out) > 1 {
		slices.SortStableFunc(out[1:], func(a, b Installed) int { return newer(a.Version, b.Version) })
	}
	return out
}

// newer sorts the newest version first
func newer(a, b string) int {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range min(len(x), len(y)) {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m != n {
			return cmp.Compare(n, m)
		}
	}
	return cmp.Compare(len(y), len(x))
}

var variable = regexp.MustCompile(`^\$(\w+)`)

func glob(environ []string, pattern string) []string {
	if rest, ok := strings.CutPrefix(pattern, "~"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil
		}
		pattern = escape(home) + rest
	} else if m := variable.FindStringSubmatch(pattern); m != nil {
		v := env.Get(environ, m[1])
		if !filepath.IsAbs(v) {
			return nil
		}
		pattern = escape(v) + pattern[len(m[0]):]
	}
	found, _ := filepath.Glob(filepath.FromSlash(pattern))
	return slices.DeleteFunc(found, func(p string) bool { return !plainName.MatchString(strings.TrimSuffix(filepath.Base(p), ".exe")) })
}

// escape keeps a folder with brackets in its name from being read as a pattern
func escape(dir string) string {
	if runtime.GOOS == "windows" {
		return dir // a backslash separates there, and can't escape
	}
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(dir)
}

// Check looks at a program somebody chose
func (l *Lang) Check(environ []string, path string) (Program, error) { return l.check(environ, path) }
