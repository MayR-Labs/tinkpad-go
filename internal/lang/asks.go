package lang

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// asks are the files in which a project says what version it wants. The first
// one that says something Asks understands decides.
var asks = map[string][]struct {
	file string
	read func(text string) string
}{
	"node": {
		{".nvmrc", firstLine},
		{".node-version", firstLine},
		{"package.json", func(text string) string {
			var p struct{ Engines struct{ Node string } }
			_ = json.Unmarshal([]byte(text), &p)
			return p.Engines.Node
		}},
	},
	"python": {{".python-version", firstLine}},
	"php": {{"composer.json", func(text string) string {
		var c struct{ Require struct{ PHP string } }
		_ = json.Unmarshal([]byte(text), &c)
		return c.Require.PHP
	}}},
}

func firstLine(text string) string {
	for line := range strings.Lines(text) {
		line, _, _ = strings.Cut(line, "#")
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}

// Asks compares the program with the version the project in root asks for. It
// returns a note when they differ, and nothing when they agree or when the
// project asks for nothing it can compare, such as "lts/*".
func (l *Lang) Asks(root string, p Program) string {
	if root == "" {
		return ""
	}
	if l.ID == "go" {
		return goAsks(root, p)
	}
	for _, a := range asks[l.ID] {
		b, err := os.ReadFile(filepath.Join(root, a.file))
		if err != nil {
			continue
		}
		want := strings.TrimSpace(a.read(strings.TrimPrefix(string(b), "\ufeff")))
		ok, understood := fits(p.Version, want, l.ID == "php")
		if !understood {
			continue
		}
		if ok {
			return ""
		}
		if len(want) > 1 && want[0] == 'v' {
			want = want[1:]
		}
		return fmt.Sprintf("This project asks for %s %s (%s); running %s", l.Name, want, a.file, p.Version)
	}
	return ""
}

var goMod = regexp.MustCompile(`(?m)^(?:go\s+|toolchain\s+go)(\d+)\.(\d+)(?:\.(\d+))?`)

// goAsks reads go.mod, whose version is the least that will do. An older go
// downloads the one it needs by itself.
func goAsks(root string, p Program) string {
	b, _ := os.ReadFile(filepath.Join(root, "go.mod"))
	var have, want [3]int
	if n, _ := fmt.Sscanf(p.Version, "%d.%d.%d", &have[0], &have[1], &have[2]); n < 2 {
		return ""
	}
	for _, m := range goMod.FindAllStringSubmatch(string(b), -1) {
		var v [3]int
		for i := range v {
			v[i], _ = strconv.Atoi(m[i+1])
		}
		if less(want, v) {
			want = v
		}
	}
	if !less(have, want) {
		return ""
	}
	return fmt.Sprintf("This project asks for Go %d.%d.%d (go.mod), which Go %s downloads when it runs", want[0], want[1], want[2], p.Version)
}

var (
	hyphen    = regexp.MustCompile(`(\S+)\s+-\s+(\S+)`)
	spaced    = regexp.MustCompile(`([<>=!^~])\s+`)
	stability = regexp.MustCompile(`@\w+`)
	term      = regexp.MustCompile(`^(>=|<=|<>|!=|==|[<>=^~-])?v?(\d+|[xX*])(?:\.(\d+|[xX*]))?(?:\.(\d+|[xX*]))?(?:-[\w.]+)?$`)
)

// fits reads the ranges of npm and Composer, and plain versions, where "3.11"
// means any 3.11. The second result is false when it can't read want.
func fits(version, want string, composer bool) (ok, understood bool) {
	var have [3]int
	if n, _ := fmt.Sscanf(version, "%d.%d.%d", &have[0], &have[1], &have[2]); n != 3 || want == "" {
		return false, false
	}
	if composer {
		want = strings.ReplaceAll(stability.ReplaceAllString(want, ""), ",", " ")
	}
	want = hyphen.ReplaceAllString(want, ">=$1 -$2") // from - to, "to" included
	want = spaced.ReplaceAllString(want, "$1")
	for _, all := range strings.Split(strings.ReplaceAll(want, "||", "|"), "|") {
		fit := true
		for _, one := range strings.Fields(all) {
			m := term.FindStringSubmatch(one)
			if m == nil {
				return false, false
			}
			fit = fit && within(have, m[1], m[2:], composer)
		}
		ok = ok || fit
	}
	return ok, true
}

func within(have [3]int, op string, parts []string, composer bool) bool {
	var from [3]int
	n := 0
	for n < 3 {
		v, err := strconv.Atoi(parts[n])
		if err != nil {
			break
		}
		from[n] = v
		n++
	}
	if n == 0 {
		return true // *
	}
	// next is the first version after those that begin with the first i parts
	next := func(i int) [3]int {
		to := [3]int{}
		copy(to[:], from[:i])
		to[i-1]++
		return to
	}
	after, before := !less(have, from), less(have, next(n))
	switch op {
	case ">=":
		return after
	case "<":
		return !after
	case ">", "<=":
		if composer { // 8.1 is 8.1.0 here, and any 8.1 to npm
			before = less(have, next(3))
		}
		return before == (op == "<=")
	case "-":
		return before
	case "!=", "<>":
		return !after || !before
	case "^":
		return after && less(have, next(1))
	case "~":
		keep := min(n, 2)
		if composer { // ~8.1 lets the 1 grow, and npm doesn't
			keep = max(n-1, 1)
		}
		return after && less(have, next(keep))
	}
	return after && before
}

func less(a, b [3]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}
