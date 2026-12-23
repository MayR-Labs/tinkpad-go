package runner

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/MayR-Labs/tinkpad-go/internal/env"
)

// Go has no way to run loose statements, so a pad becomes a program: imports,
// types and functions stay at the top, the rest goes into main, and the last
// value is shown. A line comment before every piece tells the compiler where
// it came from, so Go itself speaks of the pad's lines.
//
// Inside a project the program is laid over it with -overlay, as a package of
// the project's module. Nothing is written there, and internal packages work.

// goPackage is the folder the pad seems to be in
const goPackage = "tinkpad_pad"

// goPad is what line comments call the pad. Which folder Go puts before it
// depends on Go's version, on the overlay and on the system, so a pad is known
// by this end and not by its whole path.
const goPad = goPackage + "/pad.go"

// goStd are the packages of the standard library, by the names code uses. A
// pad gets those it uses without importing them. Where two share a name, the
// first is meant.
var goStd = func() map[string]string {
	m := map[string]string{}
	for _, p := range strings.Fields(`math/rand text/template text/scanner runtime/pprof
		archive/tar archive/zip bufio bytes cmp compress/bzip2 compress/flate compress/gzip compress/lzw compress/zlib container/heap container/list
		container/ring context crypto crypto/aes crypto/cipher crypto/des crypto/dsa crypto/ecdh crypto/ecdsa crypto/ed25519 crypto/elliptic crypto/hmac
		crypto/md5 crypto/rand crypto/rc4 crypto/rsa crypto/sha1 crypto/sha256 crypto/sha3 crypto/sha512 crypto/subtle crypto/tls crypto/x509
		crypto/x509/pkix database/sql database/sql/driver debug/buildinfo debug/dwarf debug/elf debug/macho debug/pe embed encoding encoding/ascii85
		encoding/asn1 encoding/base32 encoding/base64 encoding/binary encoding/csv encoding/gob encoding/hex encoding/json encoding/pem encoding/xml
		errors expvar flag fmt go/ast go/build go/constant go/doc go/format go/importer go/parser go/printer go/scanner go/token go/types go/version
		hash hash/adler32 hash/crc32 hash/crc64 hash/fnv hash/maphash html html/template image image/color image/color/palette image/draw image/gif
		image/jpeg image/png index/suffixarray io io/fs io/ioutil iter log log/slog log/syslog maps math math/big math/bits math/cmplx mime
		mime/multipart mime/quotedprintable net net/http net/http/cookiejar net/http/httptest net/http/httptrace net/http/httputil net/http/pprof
		net/mail net/netip net/rpc net/rpc/jsonrpc net/smtp net/textproto net/url os os/exec os/signal os/user path path/filepath reflect regexp
		regexp/syntax runtime runtime/debug runtime/metrics runtime/trace slices sort strconv strings structs sync sync/atomic syscall testing
		testing/fstest testing/iotest testing/quick text/tabwriter text/template/parse time unicode unicode/utf16 unicode/utf8 unique unsafe weak`) {
		if name := goName(p); m[name] == "" {
			m[name] = p
		}
	}
	return m
}()

// goName is what a package of the standard library is called
func goName(p string) string {
	if path.Base(p) == "v2" {
		p = path.Dir(p)
	}
	return path.Base(p)
}

func goIsStd(p string) bool {
	return strings.TrimSuffix(p, "/v2") == goStd[goName(p)] || p == "crypto/rand" || p == "html/template"
}

// goPiece is a statement or declaration. what is PACKAGE, IMPORT, CONST, TYPE,
// VAR or FUNC for a declaration, and ILLEGAL for anything else.
type goPiece struct {
	from, to int
	what     token.Token
}

// goSplit finds the statements and declarations of a pad
func goSplit(code string) []goPiece {
	var (
		sc    scanner.Scanner
		set   = token.NewFileSet()
		file  = set.AddFile("", -1, len(code))
		out   []goPiece
		toks  []token.Token // of this piece
		at    goPiece
		depth int
	)
	sc.Init(file, []byte(code), func(token.Position, string) {}, 0)
	end := func() {
		if len(toks) > 0 {
			at.what = goWhat(toks)
			out = append(out, at)
		}
		toks, depth = nil, 0
	}
	for {
		pos, tok, lit := sc.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.SEMICOLON && depth <= 0 {
			end()
			continue
		}
		from := file.Offset(pos)
		if len(toks) == 0 {
			at.from = from
		}
		toks = append(toks, tok)
		if tok == token.SEMICOLON && lit != ";" { // one the scanner added
			continue
		}
		if lit == "" {
			lit = tok.String()
		}
		at.to = min(from+len(lit), len(code))
		switch tok {
		case token.LPAREN, token.LBRACK, token.LBRACE:
			depth++
		case token.RPAREN, token.RBRACK, token.RBRACE:
			depth--
		}
	}
	end()
	return out
}

func goWhat(toks []token.Token) token.Token {
	switch toks[0] {
	case token.PACKAGE, token.IMPORT, token.CONST, token.TYPE, token.VAR:
		return toks[0]
	case token.FUNC: // or a function's value, such as `func() { … }()`
		i := 1
		if len(toks) > 1 && toks[1] == token.LPAREN { // the receiver of a method
			for depth := 0; i < len(toks); i++ {
				if toks[i] == token.LPAREN {
					depth++
				} else if toks[i] == token.RPAREN {
					if depth--; depth == 0 {
						i++
						break
					}
				}
			}
			if i+1 >= len(toks) || toks[i+1] != token.LPAREN {
				return token.ILLEGAL
			}
		}
		if i < len(toks) && toks[i] == token.IDENT {
			return token.FUNC
		}
	}
	return token.ILLEGAL
}

// goText is a pad made into a program. shows says whether it shows the value
// of the last line.
func goText(code string, show bool) (text string, shows bool) {
	pieces := goSplit(code)
	of := func(p goPiece) string { return code[p.from:p.to] }
	marked := func(p goPiece) string {
		line := strings.LastIndexByte(code[:p.from], '\n') + 1
		return fmt.Sprintf("/*line "+goPad+":%d:%d*/%s", strings.Count(code[:p.from], "\n")+1, p.from-line+1, of(p))
	}

	// What the functions use, and what the pad's variables are called
	used, vars, silent, whole := map[string]bool{}, map[string]bool{}, map[string]bool{}, false
	for _, p := range pieces {
		switch p.what {
		case token.FUNC:
			f := goParse(of(p))
			if f == nil {
				continue
			}
			for _, x := range f.Unresolved {
				used[x.Name] = true
			}
			if fn, ok := f.Decls[0].(*ast.FuncDecl); ok && fn.Recv == nil {
				whole = whole || fn.Name.Name == "main"
				silent[fn.Name.Name] = fn.Type.Results == nil
			}
		case token.VAR, token.ILLEGAL:
			for _, name := range goNames(of(p), p.what) {
				vars[name] = true
			}
		}
	}

	var imports, top, body strings.Builder
	for i, p := range pieces {
		switch {
		case p.what == token.PACKAGE:
		case p.what == token.IMPORT:
			imports.WriteString(marked(p) + "\n")
		case whole, p.what == token.CONST, p.what == token.TYPE, p.what == token.FUNC:
			top.WriteString(marked(p) + "\n")
		case p.what == token.VAR && goGoesUp(of(p), used, vars):
			top.WriteString(marked(p) + "\n")
		case show && i == len(pieces)-1 && goIsValue(of(p), silent):
			shows = true
			body.WriteString("tinkpadShow(" + marked(p) + ")\n")
		default:
			body.WriteString(marked(p))
			// Go refuses variables nobody uses, which a scratchpad is full of
			if names := goNames(of(p), p.what); len(names) > 0 {
				body.WriteString("; " + strings.Repeat("_, ", len(names)-1) + "_ = " + strings.Join(names, ", "))
			}
			body.WriteString("\n")
		}
	}
	if !whole {
		top.WriteString("func main() {\n" + body.String() + "}\n")
	}
	return goImport("package main\n", imports.String(), top.String()), shows
}

// goParse reads one declaration, or returns nil
func goParse(decl string) *ast.File {
	f, err := parser.ParseFile(token.NewFileSet(), "", "package p\n"+decl, 0)
	if err != nil || len(f.Decls) == 0 {
		return nil
	}
	return f
}

// goNames are the variables that `var x` or `x := …` makes
func goNames(s string, what token.Token) []string {
	var ids []ast.Expr
	if what == token.VAR {
		f := goParse(s)
		if f == nil {
			return nil
		}
		for _, spec := range f.Decls[0].(*ast.GenDecl).Specs {
			for _, id := range spec.(*ast.ValueSpec).Names {
				ids = append(ids, id)
			}
		}
	} else {
		if !strings.Contains(s, ":=") {
			return nil
		}
		f := goParse("func _() {\n" + s + "\n}")
		if f == nil {
			return nil
		}
		if a, ok := f.Decls[0].(*ast.FuncDecl).Body.List[0].(*ast.AssignStmt); ok && a.Tok == token.DEFINE {
			ids = a.Lhs
		}
	}
	var names []string
	for _, x := range ids {
		if id, ok := x.(*ast.Ident); ok && id.Name != "_" && !slices.Contains(names, id.Name) {
			names = append(names, id.Name)
		}
	}
	return names
}

// goGoesUp says whether a `var` belongs outside main: a function uses it, and
// its value doesn't depend on another variable, which may change before it
func goGoesUp(s string, used, vars map[string]bool) bool {
	if !slices.ContainsFunc(goNames(s, token.VAR), func(n string) bool { return used[n] }) {
		return false
	}
	return !slices.ContainsFunc(goParse(s).Unresolved, func(x *ast.Ident) bool { return vars[x.Name] })
}

// goIsValue says whether s has a value worth showing. A call may still turn
// out to have none, which only the compiler knows.
func goIsValue(s string, silent map[string]bool) bool {
	x, err := parser.ParseExpr(s)
	if err != nil {
		return false
	}
	call, ok := x.(*ast.CallExpr)
	if !ok {
		return true
	}
	switch f := call.Fun.(type) {
	case *ast.Ident:
		return !silent[f.Name] && !slices.Contains([]string{"panic", "print", "println", "close", "delete", "clear"}, f.Name)
	case *ast.SelectorExpr: // fmt.Println gives back how much it wrote
		pkg, _ := f.X.(*ast.Ident)
		return pkg == nil || pkg.Name != "fmt" || !strings.Contains(f.Sel.Name, "rint")
	}
	return true
}

// goImport puts the parts together, adds the imports of the standard library
// that are missing, and lets go of those nobody uses
func goImport(head, imports, rest string) string {
	text := head + imports + rest
	set := token.NewFileSet()
	f, _ := parser.ParseFile(set, "", text, 0)
	if f == nil {
		return text
	}
	free := map[*ast.Ident]bool{}
	for _, x := range f.Unresolved {
		free[x] = true
	}
	used := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if s, ok := n.(*ast.SelectorExpr); ok {
			if x, ok := s.X.(*ast.Ident); ok && free[x] {
				used[x.Name] = true
			}
		}
		return true
	})
	offset := func(p token.Pos) int { return set.PositionFor(p, false).Offset }
	have := map[string]bool{}
	for _, im := range slices.Backward(f.Imports) { // from the end, so the offsets stay right
		p, _ := strconv.Unquote(im.Path.Value)
		switch {
		case im.Name == nil && goIsStd(p):
			have[goName(p)] = true
			if !used[goName(p)] {
				at := offset(im.Path.Pos())
				text = text[:at] + "_ " + text[at:]
			}
		case im.Name == nil:
			have[path.Base(p)] = true
		case im.Name.Name != "_" && im.Name.Name != ".":
			have[im.Name.Name] = true
			if !used[im.Name.Name] {
				text = text[:offset(im.Name.Pos())] + "_" + text[offset(im.Name.End()):]
			}
		}
	}
	add := ""
	for name := range used {
		if goStd[name] != "" && !have[name] {
			add += "import " + strconv.Quote(goStd[name]) + "\n"
		}
	}
	return head + add + text[len(head):]
}

// ---------- building ----------

// goBuild compiles a pad. do runs a command until it ends or the pad is
// stopped, and gives its output.
type goBuild struct {
	spec    Spec
	dir     string // of this run
	environ []string
	fix     *goFixer
}

func newGoBuild(spec Spec, dir, mark string) (*goBuild, error) {
	helper, err := scripts.ReadFile("scripts/tinkpad.go.txt")
	if err != nil {
		return nil, err
	}
	if real, err := filepath.EvalSymlinks(spec.Root); err == nil && spec.Root != "" {
		spec.Root = real // go looks for the pad at the folder's real place
	}
	b := &goBuild{spec: spec, dir: dir, fix: &goFixer{dir: dir, root: spec.Root, last: strings.Count(strings.TrimRight(spec.Code, " \t\r\n"), "\n") + 1}}
	// A go finds its own files. A GOROOT meant for another would mislead it.
	b.environ = env.With(runEnv(spec.Env), "GOROOT", "", "PWD", cmp.Or(spec.Root, spec.Dir), "TINKPAD_MARK", mark)
	files := map[string]string{"tinkpad.go": string(helper)}
	if spec.Root == "" {
		b.environ = env.With(b.environ, "GOWORK", "off", "GOFLAGS", "", "GO111MODULE", "on")
		v := strings.SplitN(spec.Program.Version, ".", 3)
		files["go.mod"] = "module pad\n\ngo " + strings.Join(v[:min(2, len(v))], ".") + "\n"
	} else {
		over := map[string]string{}
		for _, name := range []string{"pad.go", "tinkpad.go"} {
			over[filepath.Join(spec.Root, goPackage, name)] = filepath.Join(dir, name)
		}
		o, _ := json.Marshal(map[string]any{"Replace": over})
		files["overlay.json"] = string(o)
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			return nil, err
		}
	}
	return b, nil
}

func (b *goBuild) program() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(b.dir, "pad.exe")
	}
	return filepath.Join(b.dir, "pad")
}

// run builds the pad and says whether that worked. What Go has against it is
// emitted.
func (b *goBuild) run(ctx context.Context, emit func(Event)) bool {
	args := []string{"build", "-buildvcs=false", "-ldflags=-s -w", "-o", b.program()}
	at, pkg := b.dir, "."
	if b.spec.Root != "" {
		at, pkg = b.spec.Root, "./"+goPackage
		args = append(args, "-overlay", filepath.Join(b.dir, "overlay.json"))
	}
	for show := true; ; show = false {
		text, shows := goText(strings.ReplaceAll(b.spec.Code, "\r\n", "\n"), show)
		if err := os.WriteFile(filepath.Join(b.dir, "pad.go"), []byte(text), 0o600); err != nil {
			emit(goWrong(err.Error()))
			return false
		}
		var out strings.Builder
		c := exec.Command(b.spec.Program.Path, append(slices.Clone(args), pkg)...)
		c.Dir, c.Env, c.Stdout, c.Stderr = at, env.With(b.environ, "PWD", at), &out, &out
		wait, err := follow(ctx, c)
		if err == nil {
			err = wait()
		}
		if err == nil {
			return true
		}
		if ctx.Err() != nil {
			return false
		}
		if shows && strings.Contains(out.String(), "(no value) used as value") {
			continue // the last line has none
		}
		events := b.fix.compiler(out.String())
		if len(events) == 0 {
			events = []Event{goWrong(strings.TrimSpace(out.String() + "\n" + err.Error()))}
		}
		for _, e := range events {
			emit(e)
		}
		return false
	}
}

func goWrong(message string, trace ...any) Event {
	b, _ := json.Marshal(map[string]any{"t": "error", "type": "Doesn't compile", "message": message, "trace": append([]any{}, trace...)})
	return Event{T: "error", Data: b}
}

// ---------- what Go says ----------

type goFixer struct {
	dir, root string
	last      int             // the pad's last line
	dying     strings.Builder // what a panic prints, up to the end
}

var goError = regexp.MustCompile(`^(?:vet: )?(.+?\.go):(\d+)(?::(\d+))?: (.*)$`)

// compiler reads the errors of `go build`
func (g *goFixer) compiler(out string) []Event {
	var events []Event
	message, trace, open := "", []any(nil), false
	end := func() {
		if open {
			events = append(events, goWrong(message, trace...))
		}
		open = false
	}
	for line := range strings.Lines(out) {
		line = strings.TrimRight(line, "\r\n")
		m := goError.FindStringSubmatch(line)
		switch {
		case m != nil:
			end()
			n, _ := strconv.Atoi(m[2])
			col, _ := strconv.Atoi(m[3])
			message, trace, open = m[4], []any{g.frame(m[1], n, col, "")}, true
		case strings.HasPrefix(line, "\t") && open: // goes on
			message += "\n" + strings.TrimPrefix(line, "\t")
		case line == "", strings.HasPrefix(line, "# "), strings.HasPrefix(line, "go: downloading "), strings.HasSuffix(line, "too many errors"):
		case open && strings.HasPrefix(line, "go: "), !open:
			end()
			message, trace, open = strings.TrimPrefix(line, "go: "), nil, true
		default:
			message += "\n" + line
		}
	}
	end()
	return events
}

func (g *goFixer) frame(file string, line, col int, fn string) map[string]any {
	full := filepath.FromSlash(file)
	if !filepath.IsAbs(full) {
		full = filepath.Join(cmp.Or(g.root, g.dir), full)
	}
	f := map[string]any{"file": full, "line": line, "fn": fn, "pad": false}
	if strings.HasSuffix(filepath.ToSlash(full), "/"+goPad) || full == filepath.Join(g.dir, "pad.go") {
		f["file"], f["line"], f["pad"] = "pad.go", max(1, min(line, g.last)), true
	}
	if col > 0 {
		f["col"] = col
	}
	return f
}

func (g *goFixer) report(_ string, data json.RawMessage) (json.RawMessage, bool) { return data, true }

// stderr holds back what a panic prints. It isn't known to be one until the
// program has ended.
func (g *goFixer) stderr(line string) (string, *Event) {
	if g.dying.Len() == 0 && !strings.HasPrefix(line, "panic: ") && !strings.HasPrefix(line, "fatal error: ") && !strings.HasPrefix(line, "runtime: goroutine stack exceeds ") {
		return line, nil
	}
	g.dying.WriteString(line)
	return "", nil
}

var (
	goRoutine = regexp.MustCompile(`(?m)^goroutine \d+.*\[.*\]:\s*$`)
	goAt      = regexp.MustCompile(`^\t(.+?\.(?:go|s)):(\d+)(?: \+0x[0-9a-f]+)?$`)
	goArgs    = regexp.MustCompile(`\([^()]*\)$`)
)

// finish turns a panic into a report, once the program has ended
func (g *goFixer) finish(code int) (string, *Event) {
	text := strings.ReplaceAll(g.dying.String(), "\r\n", "\n")
	at := goRoutine.FindStringIndex(text)
	if at == nil || code != 2 {
		return text, nil
	}
	kind, message := "panic", []string{}
	for line := range strings.Lines(text[:at[0]]) {
		line = strings.TrimRight(line, "\n")
		if rest, ok := strings.CutPrefix(line, "fatal error: "); ok {
			kind, line, message = "fatal error", rest, nil
		}
		if strings.HasPrefix(line, "[signal ") || strings.HasPrefix(line, "runtime: ") {
			continue
		}
		message = append(message, strings.TrimPrefix(line, "panic: "))
	}
	trace, fn := []any{}, ""
	for line := range strings.Lines(strings.TrimPrefix(text[at[1]:], "\n")) {
		line = strings.TrimRight(line, "\n")
		if line == "" || len(trace) == 60 {
			break // the other goroutines
		}
		m := goAt.FindStringSubmatch(line)
		if m == nil {
			fn = line
			continue
		}
		if strings.HasPrefix(fn, "panic(") || strings.HasPrefix(fn, "runtime.") || path.Base(filepath.ToSlash(m[1])) == "tinkpad.go" {
			continue
		}
		name, _, _ := strings.Cut(goArgs.ReplaceAllString(fn, ""), " in goroutine")
		if name = strings.TrimPrefix(name, "main."); name == "main" {
			name = ""
		}
		n, _ := strconv.Atoi(m[2])
		trace = append(trace, g.frame(m[1], n, 0, name))
	}
	b, _ := json.Marshal(map[string]any{"t": "error", "type": kind, "message": strings.TrimSpace(strings.Join(message, "\n")), "trace": trace})
	return "", &Event{T: "error", Data: b}
}
