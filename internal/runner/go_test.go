package runner

import (
	"path/filepath"
	"strings"
	"testing"
)

// These don't need Go to be installed
func TestGoText(t *testing.T) {
	marks := strings.NewReplacer("/*line "+goPad+":", "<", "*/", ">")
	for name, c := range map[string]struct{ code, want string }{
		"kept apart":           {"a := 1\ntype T int\nfunc f() {}\na", "type T int|func f() {}|func main() {|a := 1; _ = a|tinkpadShow(a)|}"},
		"var a function uses":  {"var a, b = 1, 2\nfunc f() int { return a }\nf()", "var a, b = 1, 2|func f() int { return a }|func main() {|tinkpadShow(f())|}"},
		"var that needs order": {"x := 1\nvar a = x\nfunc f() int { return a }", "func f() int { return a }|func main() {|x := 1; _ = x|var a = x; _ = a|}"},
		"a parameter's name":   {"func f(url string) { fmt.Print(url.X) }", `import "fmt"|func f(url string) { fmt.Print(url.X) }|func main() {|}`},
		"unused import":        {"import (\n\"os\"\n\"strings\")\nstrings.ToUpper(\"\")", "import (|_ \"os\"|\"strings\")|func main() {|tinkpadShow(strings.ToUpper(\"\"))|}"},
		"called at once":       {"func(a int) {}(1)", "func main() {|tinkpadShow(func(a int) {}(1))|}"},
		"method":               {"func (t *T[K]) f() {}", "func (t *T[K]) f() {}|func main() {|}"},
		"two on a line":        {"a := 1; a++", "func main() {|a := 1; _ = a|a++|}"},
		"other package":        {"package shop\nfunc main() { println(1) }", "func main() { println(1) }"},
	} {
		text, _ := goText(c.code, true)
		text = marks.Replace(text)
		var b strings.Builder
		for i := 0; i < len(text); i++ { // without the marks, which TestGo checks for real
			if text[i] == '<' && i+1 < len(text) && text[i+1] >= '1' && text[i+1] <= '9' {
				i += strings.IndexByte(text[i:], '>')
				continue
			}
			b.WriteByte(text[i])
		}
		if got := strings.ReplaceAll(strings.Trim(strings.TrimPrefix(b.String(), "package main\n"), "\n"), "\n", "|"); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, c.want)
		}
	}
}

func TestGoStandardNames(t *testing.T) {
	for name, want := range map[string]string{"rand": "math/rand", "template": "text/template", "http": "net/http", "json": "encoding/json"} {
		if goStd[name] != want {
			t.Errorf("%s is %q", name, goStd[name])
		}
	}
	for p, want := range map[string]bool{"math/rand/v2": true, "crypto/rand": true, "fmt": true, "shop/fmt": false, "github.com/x/json": false} {
		if goIsStd(p) != want {
			t.Errorf("%s: %v", p, !want)
		}
	}
}

// Versions of Go differ in the folder they put before the pad's name
func TestGoFrame(t *testing.T) {
	root, dir := filepath.Join(t.TempDir(), "shop"), t.TempDir()
	g := &goFixer{dir: dir, root: root, last: 9}
	for file, pad := range map[string]bool{
		"tinkpad_pad/pad.go":                               true,
		"./tinkpad_pad/pad.go":                             true,
		"tinkpad_pad/tinkpad_pad/pad.go":                   true,
		filepath.Join(root, "tinkpad_pad", "pad.go"):       true,
		filepath.Join(dir, "tinkpad_pad", "pad.go"):        true,
		filepath.Join(dir, "pad.go"):                       true,
		"/somewhere/else/tinkpad_pad/pad.go":               true,
		"pad.go":                                           false, // the project's own
		"internal/pad.go":                                  false,
		filepath.Join(root, "internal", "cart", "cart.go"): false,
	} {
		if f := g.frame(file, 3, 1, ""); f["pad"] != pad || f["line"] != 3 {
			t.Errorf("%s: %v", file, f)
		}
	}
}
