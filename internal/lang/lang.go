// Package lang knows the languages Tinkpad runs: what their programs are
// called, where to find them, and how to install one that is missing.
package lang

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/MayR-Labs/tinkpad-go/internal/env"
)

// Kind is a kind of pad
type Kind struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Lang string `json:"lang"` // empty for one that isn't a language
	// Project kinds only make sense inside a project
	Project bool `json:"project,omitempty"`
}

// Kinds are all of them, in the order to offer them
var Kinds = []Kind{
	{ID: "javascript", Name: "JavaScript", Lang: "node"},
	{ID: "php", Name: "PHP", Lang: "php"},
	{ID: "python", Name: "Python", Lang: "python"},
	{ID: "dart", Name: "Dart", Lang: "dart"},
	{ID: "go", Name: "Go", Lang: "go"},
	{ID: "laravel", Name: "Laravel", Lang: "php", Project: true},
	{ID: "django", Name: "Django", Lang: "python", Project: true},
	{ID: "node", Name: "Node.js", Lang: "node", Project: true},
	{ID: "regex", Name: "Regex"},
}

// KindOf finds a kind by its id
func KindOf(id string) (Kind, bool) {
	for _, k := range Kinds {
		if k.ID == id {
			return k, true
		}
	}
	return Kind{}, false
}

var aliases = map[string]string{"js": "javascript", "nodejs": "node", "py": "python", "python3": "python", "golang": "go", "regexp": "regex"}

// Parse reads what a person typed
func Parse(s string) (Kind, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if a, ok := aliases[s]; ok {
		s = a
	}
	return KindOf(s)
}

// Hint is one way to install a language
type Hint struct {
	With    string `json:"with"`
	Command string `json:"command"`
}

// Lang is a language's program
type Lang struct {
	ID       string
	Name     string
	URL      string // where to download it by hand
	programs []string
	ask      string // how to ask for the version; --version if empty
	version  *regexp.Regexp
	min      [2]int
	hints    map[string]string // package manager -> what to install
}

// Langs are all of them
var Langs = []Lang{
	{ID: "node", Name: "Node.js", URL: "https://nodejs.org/en/download", programs: []string{"node"}, version: regexp.MustCompile(`v(\d+\.\d+\.\d+)`), min: [2]int{16, 0},
		hints: map[string]string{"brew": "node", "apt": "nodejs", "dnf": "nodejs", "pacman": "nodejs", "zypper": "nodejs", "apk": "nodejs", "winget": "OpenJS.NodeJS.LTS", "scoop": "nodejs-lts"}},
	{ID: "php", Name: "PHP", URL: "https://www.php.net/downloads", programs: []string{"php"}, version: regexp.MustCompile(`PHP (\d+\.\d+\.\d+)`), min: [2]int{7, 4},
		hints: map[string]string{"brew": "php", "apt": "php-cli", "dnf": "php-cli", "pacman": "php", "zypper": "php8-cli", "apk": "php", "scoop": "php"}},
	{ID: "python", Name: "Python", URL: "https://www.python.org/downloads/", programs: []string{"python3", "python", "py"}, version: regexp.MustCompile(`Python (\d+\.\d+\.\d+)`), min: [2]int{3, 8},
		hints: map[string]string{"brew": "python", "apt": "python3", "dnf": "python3", "pacman": "python", "zypper": "python3", "apk": "python3", "winget": "Python.Python.3.14", "scoop": "python"}},
	{ID: "dart", Name: "Dart", URL: "https://dart.dev/get-dart", programs: []string{"dart"}, version: regexp.MustCompile(`version: (\d+\.\d+\.\d+)`), min: [2]int{3, 0},
		hints: map[string]string{"brew": "dart-lang/dart/dart", "pacman": "dart", "winget": "Google.DartSDK", "scoop": "dart"}},
	{ID: "go", Name: "Go", URL: "https://go.dev/dl/", programs: []string{"go"}, ask: "version", version: regexp.MustCompile(`\bgo(\d+\.\d+(?:\.\d+)?)`), min: [2]int{1, 21},
		hints: map[string]string{"brew": "go", "apt": "golang-go", "dnf": "golang", "pacman": "go", "zypper": "go", "apk": "go", "winget": "GoLang.Go", "scoop": "go"}},
}

// Of finds a language by its id
func Of(id string) *Lang {
	for i := range Langs {
		if Langs[i].ID == id {
			return &Langs[i]
		}
	}
	return nil
}

// Program is an installed one
type Program struct {
	Path    string `json:"path"`
	Version string `json:"version"`
}

// AtLeast compares the version
func (p Program) AtLeast(major, minor int) bool {
	parts := strings.Split(p.Version, ".")
	if len(parts) < 2 {
		return false
	}
	a, _ := strconv.Atoi(parts[0])
	b, _ := strconv.Atoi(parts[1])
	return a > major || (a == major && b >= minor)
}

// ErrMissing means the language isn't installed
var ErrMissing = errors.New("isn't installed")

// Find looks for the language's program: the one the person chose, the
// project's own, then the PATH in environ.
func (l *Lang) Find(environ []string, root, chosen string) (Program, error) {
	if chosen != "" {
		p, err := l.check(environ, chosen)
		if err != nil {
			return p, fmt.Errorf("%s: %w", chosen, err)
		}
		return p, nil
	}
	var tries []string
	if l.ID == "python" {
		tries = venvs(environ, root)
	}
	for _, name := range l.programs {
		tries = append(tries, onPath(environ, name)...)
	}
	var old error
	for _, path := range tries {
		p, err := l.check(environ, path)
		if err == nil {
			return p, nil
		}
		if old == nil && errors.As(err, new(tooOld)) {
			old = err
		}
	}
	if old != nil {
		return Program{}, old
	}
	return Program{}, fmt.Errorf("%s %w", l.Name, ErrMissing)
}

type tooOld struct{ error }

// venvs are the Pythons of the project's virtual environments and the active one
func venvs(environ []string, root string) []string {
	var out []string
	for _, name := range []string{".venv", "venv", "env"} {
		if dir := filepath.Join(root, name); root != "" && exists(filepath.Join(dir, "pyvenv.cfg")) {
			out = append(out, venvPython(dir))
		}
	}
	if v := env.Get(environ, "VIRTUAL_ENV"); v != "" {
		out = append(out, venvPython(v))
	}
	return out
}

func venvPython(dir string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(dir, "Scripts", "python.exe")
	}
	return filepath.Join(dir, "bin", "python")
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// onPath lists every match on the PATH of environ, which is another shell's
// and not this process's own. Relative entries are left out: they would mean
// something else in every folder.
func onPath(environ []string, name string) []string {
	exts := []string{""}
	if runtime.GOOS == "windows" {
		exts = []string{".exe", ".cmd", ".bat", ".com"}
	}
	var out []string
	for _, dir := range filepath.SplitList(env.Get(environ, "PATH")) {
		if !filepath.IsAbs(dir) {
			continue
		}
		for _, ext := range exts {
			path := filepath.Join(dir, name+ext)
			if st, err := os.Stat(path); err == nil && !st.IsDir() && (runtime.GOOS == "windows" || st.Mode()&0o111 != 0) {
				out = append(out, path)
			}
		}
	}
	return out
}

type stamp struct {
	path string
	size int64
	at   time.Time
}

var (
	seen   = map[stamp]Program{}
	seenMu sync.Mutex
)

// check asks a program for its version. Windows has a "python" that only opens
// the Microsoft Store, and version managers leave programs that do nothing, so
// being there isn't enough.
func (l *Lang) check(environ []string, path string) (Program, error) {
	st, err := os.Stat(path)
	if err != nil {
		return Program{}, errors.New("there is no such program")
	}
	key := stamp{path, st.Size(), st.ModTime()}
	seenMu.Lock()
	p, ok := seen[key]
	seenMu.Unlock()
	if !ok || st.Size() < 64<<10 { // a small file may be a script that picks a version each time
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		c := exec.CommandContext(ctx, path, cmp.Or(l.ask, "--version"))
		c.Env = env.With(environ, "GOTOOLCHAIN", "local", "GOROOT", "") // go's own version, not one it would fetch
		c.WaitDelay = time.Second
		Quiet(c)
		out, _ := c.CombinedOutput()
		m := l.version.FindSubmatch(out)
		if m == nil {
			return Program{}, fmt.Errorf("it doesn't answer like %s", l.Name)
		}
		p = Program{Path: path, Version: string(m[1])}
		seenMu.Lock()
		seen[key] = p
		seenMu.Unlock()
	}
	if !p.AtLeast(l.min[0], l.min[1]) {
		return p, tooOld{fmt.Errorf("%s %s is too old: Tinkpad needs %d.%d or later", l.Name, p.Version, l.min[0], l.min[1])}
	}
	return p, nil
}

var managers = []struct{ id, name, program, command string }{
	{"brew", "Homebrew", "brew", "brew install %s"},
	{"winget", "winget", "winget", "winget install %s"},
	{"scoop", "Scoop", "scoop", "scoop install %s"},
	{"apt", "apt", "apt-get", "sudo apt install %s"},
	{"dnf", "dnf", "dnf", "sudo dnf install %s"},
	{"pacman", "pacman", "pacman", "sudo pacman -S %s"},
	{"zypper", "zypper", "zypper", "sudo zypper install %s"},
	{"apk", "apk", "apk", "sudo apk add %s"},
}

// Hints says how to install the language with the package managers this
// computer has. When it has none, it names the usual one.
func (l *Lang) Hints(environ []string) []Hint {
	hints := []Hint{}
	usual := map[string]string{"darwin": "brew", "windows": "winget"}[runtime.GOOS]
	for _, all := range []bool{false, true} {
		for _, m := range managers {
			pkg := l.hints[m.id]
			if pkg == "" || (!all && len(onPath(environ, m.program)) == 0) || (all && m.id != usual) {
				continue
			}
			hints = append(hints, Hint{With: m.name, Command: fmt.Sprintf(m.command, pkg)})
		}
		if len(hints) > 0 {
			break
		}
	}
	return hints
}
