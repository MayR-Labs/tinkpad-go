package runner

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Dart has no way to run loose statements, so a pad becomes a program: its
// imports and classes stay at the top, the rest goes into main, and the last
// value is shown. Every piece keeps its column, and lines remembers where each
// line came from, so errors point at what the person wrote.

type dartFile struct {
	text  string
	lines []int // the pad's line for each line of text; 0 for one Tinkpad added
}

// piece is a statement or declaration
type piece struct {
	from, to int // without the closing semicolon
	semi     bool
}

const dartTop = `import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math';
import 'tinkpad.dart' as tinkpad_;`

var (
	dartDirective = regexp.MustCompile(`^(?:@[\w.]+(?:\([^)]*\))?\s*)*(?:import|export|library|part)\b\s*(?:['"\w]|;|$)`)
	dartType      = regexp.MustCompile(`^(?:@[\w.]+(?:\([^)]*\))?\s*)*(?:(?:(?:abstract|base|interface|final|sealed|mixin)\s+)*(?:class|enum|mixin|extension)\s+[\w<]|typedef\s+\w)`)
	dartAccessor  = regexp.MustCompile(`^(?:external\s+)?(?:[\w<>?,. ]+\s+)?(?:get\s+\w+\s*(?:=>|\{|async\b|sync\b)|set\s+\w+\s*\()`)
	dartMain      = regexp.MustCompile(`^(?:[\w<>?]+\s+)?main\s*\([^)]*\)\s*(?:async\s*)?(?:\{|=>)`)
	dartURI       = regexp.MustCompile(`^((?:import|export|part)\s+)(['"])([^'"$\n]+)(['"])`)

	dartControl = regexp.MustCompile(`^(?:if|for|while|do|switch|try|await\s+for)\b`)
	dartGoesOn  = regexp.MustCompile(`^(?:else|catch|on|finally)\b`)
	dartPlain   = regexp.MustCompile(`^(?:final|var|late|void|return|throw|assert|break|continue|rethrow|yield|if|for|while|do|try|external|await\s+for)\b|^const\s+(?:[\w<>?,. ]+\s+)?\w+\s*=`)
	dartTyped   = regexp.MustCompile(`^(?:\([^()]*\)\??|[A-Za-z_$][\w$.]*(?:<[^=;()]*>)?\??)\s+[A-Za-z_$][\w$]*\s*(?:=[^=]|,|$)`)
	dartCases   = regexp.MustCompile(`(?:^|[;{}\s])(?:case\b[^:]*:|default\s*:)`)
	dartMap     = regexp.MustCompile(`^\{\s*(?:\}|(?:'[^'\n]*'|"[^"\n]*"|[\w.$]+)\s*[:,}]|\.\.\.)`)
)

func dartPad(code, root string) dartFile {
	code = strings.ReplaceAll(code, "\r\n", "\n")
	pieces := dartSplit(code)
	text := func(p piece) string { return code[p.from:p.to] }

	for _, p := range pieces {
		if dartMain.MatchString(text(p)) {
			return whole(code, pieces, root)
		}
	}

	var f dartFile
	add := func(s string, line int) {
		for i, l := range strings.Split(s, "\n") {
			if i > 0 {
				f.text += "\n"
			}
			f.text += l
			n := 0
			if line > 0 {
				n = line + i
			}
			f.lines = append(f.lines, n)
		}
		f.text += "\n"
	}
	lineOf := func(at int) int { return strings.Count(code[:at], "\n") + 1 }
	put := func(p piece, end string) {
		start := strings.LastIndexByte(code[:p.from], '\n') + 1
		add(blank(code[start:p.from])+dartLink(text(p), root)+end, lineOf(p.from))
	}
	closing := func(p piece) string {
		if p.semi {
			return ";"
		}
		return ""
	}

	var top, body []piece
	add(dartTop, 0)
	for _, p := range pieces {
		s := text(p)
		switch {
		case dartDirective.MatchString(s):
			put(p, ";")
		case dartType.MatchString(s) || dartAccessor.MatchString(s):
			top = append(top, p)
		default:
			body = append(body, p)
		}
	}
	for _, p := range top {
		put(p, closing(p))
	}
	add("Future<void> main() async {", 0)
	for i, p := range body {
		if i == len(body)-1 && p.to == pieces[len(pieces)-1].to && dartIsValue(text(p)) {
			add("await tinkpad_.show(", 0)
			put(p, "")
			add(");", 0)
			continue
		}
		end := closing(p)
		if !p.semi && !strings.HasSuffix(text(p), "}") {
			end = ";"
		}
		put(p, end)
	}
	add("}", 0)
	return f
}

// whole keeps a pad that has its own main as it is
func whole(code string, pieces []piece, root string) dartFile {
	var f dartFile
	at := 0
	for _, p := range pieces {
		f.text += code[at:p.from] + dartLink(code[p.from:p.to], root)
		at = p.to
	}
	f.text += code[at:]
	for i := range strings.Count(code, "\n") + 1 {
		f.lines = append(f.lines, i+1)
	}
	return f
}

func blank(s string) string { return strings.Repeat(" ", len([]rune(s))) }

// dartLink points a relative import at the project, because the pad runs from
// another folder
func dartLink(s, root string) string {
	m := dartURI.FindStringSubmatch(s)
	if m == nil || root == "" || strings.Contains(m[3], ":") {
		return s
	}
	path := filepath.ToSlash(filepath.Join(root, filepath.FromSlash(m[3])))
	if !strings.HasPrefix(path, "/") {
		path = "/" + path // C:/…
	}
	return m[1] + m[2] + (&url.URL{Scheme: "file", Path: path}).String() + m[4] + s[len(m[0]):]
}

func dartIsValue(s string) bool {
	switch {
	case s == "":
		return false
	case strings.HasPrefix(s, "switch"):
		open := strings.IndexByte(s, '{')
		return open > 0 && !dartCases.MatchString(s[open:]) && strings.Contains(s[open:], "=>")
	case strings.HasPrefix(s, "{"):
		return dartMap.MatchString(s)
	case dartPlain.MatchString(s), dartTyped.MatchString(s):
		return false
	}
	return !dartFunction(s)
}

// dartFunction says whether s declares one, like `int twice(int n) => n * 2`
func dartFunction(s string) bool {
	if s[0] == '(' || s[0] == '[' || s[0] == '<' {
		return false
	}
	sc := dartScan{s: s}
	depth, closed := 0, false
	for sc.i < len(s) {
		tok, at := sc.next()
		if tok == "" {
			break
		}
		switch tok {
		case "(", "[", "{":
			if tok == "{" && depth == 0 && closed {
				return true
			}
			depth++
			closed = false
		case ")", "]", "}":
			depth--
			closed = depth == 0 && tok == ")"
		case "async", "sync":
			if depth == 0 && closed {
				return true
			}
		case "=":
			if depth == 0 {
				return closed && strings.HasPrefix(s[at:], "=>")
			}
		default:
			if depth == 0 {
				closed = false
			}
		}
	}
	return false
}

// dartSplit finds the statements and declarations of a pad
func dartSplit(code string) []piece {
	var out []piece
	sc := dartScan{s: code}
	from, to, depth := -1, 0, 0
	assigned, before := false, "" // `=` seen outside brackets; the token before
	end := func(semi bool) {
		if from >= 0 {
			out = append(out, piece{from, to, semi})
		}
		from, depth, assigned, before = -1, 0, false, ""
	}
	for {
		tok, at := sc.next()
		if tok == "" {
			break
		}
		if tok == ";" && depth <= 0 {
			if from < 0 && len(out) > 0 {
				out[len(out)-1].semi = true
			}
			end(true)
			continue
		}
		if from < 0 {
			from = at
		}
		to = sc.i
		switch tok {
		case "(", "[", "{":
			depth++
			if tok == "{" && depth == 1 && at > from && !assigned && before != ")" && before != "async" && before != "sync" && before != "*" && !dartType.MatchString(code[from:]) && !dartControl.MatchString(code[from:]) && !dartAccessor.MatchString(code[from:to]) {
				assigned = true // part of a value, such as `const {…}`
			}
		case ")", "]", "}":
			depth--
			if tok != "}" || depth != 0 || assigned {
				break
			}
			s := code[from:to]
			rest := strings.TrimLeft(code[to:], " \t\r\n")
			switch {
			case strings.HasPrefix(s, "{") && dartMap.MatchString(s):
			case strings.HasPrefix(s, "switch") && dartIsValue(s):
			case dartControl.MatchString(s) && dartGoesOn.MatchString(rest):
			case strings.HasPrefix(s, "do") && dartControl.MatchString(s) && strings.HasPrefix(rest, "while"):
				assigned = true // ends at the semicolon after while (…)
			default:
				end(false)
				continue
			}
		case "=":
			if depth == 0 {
				assigned = true
			}
		}
		before = tok
	}
	if from >= 0 {
		out = append(out, piece{from, to, false})
	}
	return out
}

// dartScan reads tokens: words, strings (as `'`), and single characters.
// Comments and spaces are left out. `==`, `<=` and the like come whole, while
// `=>` and `=` both come as `=`.
type dartScan struct {
	s string
	i int
}

func (d *dartScan) next() (tok string, at int) {
	s := d.s
	for d.i < len(s) {
		c := s[d.i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			d.i++
			continue
		case strings.HasPrefix(s[d.i:], "//"):
			if n := strings.IndexByte(s[d.i:], '\n'); n >= 0 {
				d.i += n
			} else {
				d.i = len(s)
			}
			continue
		case strings.HasPrefix(s[d.i:], "/*"):
			d.comment()
			continue
		}
		at = d.i
		switch {
		case c == '\'' || c == '"':
			d.str(false)
			return "'", at
		case c == 'r' && d.i+1 < len(s) && (s[d.i+1] == '\'' || s[d.i+1] == '"'):
			d.i++
			d.str(true)
			return "'", at
		case wordByte(c):
			for d.i < len(s) && wordByte(s[d.i]) {
				d.i++
			}
			return s[at:d.i], at
		}
		for _, op := range []string{"==", "!=", "<=", ">="} {
			if strings.HasPrefix(s[d.i:], op) {
				d.i += 2
				return op, at
			}
		}
		if strings.HasPrefix(s[d.i:], "=>") {
			d.i += 2
			return "=", at
		}
		d.i++
		return s[at:d.i], at
	}
	return "", d.i
}

func wordByte(c byte) bool {
	return c == '_' || c == '$' || c >= 0x80 || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// comment skips one, which may hold others
func (d *dartScan) comment() {
	deep := 0
	for d.i < len(d.s) {
		switch {
		case strings.HasPrefix(d.s[d.i:], "/*"):
			deep++
			d.i += 2
		case strings.HasPrefix(d.s[d.i:], "*/"):
			deep--
			d.i += 2
			if deep == 0 {
				return
			}
		default:
			d.i++
		}
	}
}

// str skips a string, with the code inside its ${…}
func (d *dartScan) str(raw bool) {
	s := d.s
	quote := s[d.i : d.i+1]
	if strings.HasPrefix(s[d.i:], strings.Repeat(quote, 3)) {
		quote = strings.Repeat(quote, 3)
	}
	d.i += len(quote)
	for d.i < len(s) {
		switch {
		case strings.HasPrefix(s[d.i:], quote):
			d.i += len(quote)
			return
		case !raw && s[d.i] == '\\':
			d.i = min(d.i+2, len(s))
		case !raw && strings.HasPrefix(s[d.i:], "${"):
			d.i += 2
			for depth := 1; depth > 0; {
				tok, _ := d.next()
				switch tok {
				case "":
					return
				case "{":
					depth++
				case "}":
					depth--
				}
			}
		case s[d.i] == '\n' && len(quote) == 1:
			return // not closed: Dart will say so
		default:
			d.i++
		}
	}
}

// ---------- what Dart says ----------

type dartFixer struct {
	lines   []int
	started bool // the pad compiled and began
	inError bool
}

func (d *dartFixer) line(n int) int {
	for i := min(n, len(d.lines)) - 1; i >= 0; i-- {
		if d.lines[i] > 0 {
			return d.lines[i]
		}
	}
	for _, l := range d.lines {
		if l > 0 {
			return l
		}
	}
	return 1
}

func (d *dartFixer) report(kind string, data json.RawMessage) (json.RawMessage, bool) {
	if kind == "start" {
		d.started = true
		return nil, false
	}
	if kind != "error" {
		return data, true
	}
	var m map[string]any
	if json.Unmarshal(data, &m) != nil {
		return data, true
	}
	trace, _ := m["trace"].([]any)
	for _, f := range trace {
		if f, ok := f.(map[string]any); ok && f["pad"] == true {
			n, _ := f["line"].(float64)
			f["line"] = d.line(int(n))
		}
	}
	b, err := json.Marshal(m)
	if err != nil {
		return data, true
	}
	return b, true
}

func (d *dartFixer) finish(int) (string, *Event) { return "", nil }

var dartError = regexp.MustCompile(`^(?:file://)?(.*\.dart):(\d+):(\d+): (Error|Warning|Context|Info): (.*?)\s*$`)

// stderr turns the compiler's errors into reports. The lines of code it prints
// after each are left out: they show the program Tinkpad made.
func (d *dartFixer) stderr(line string) (string, *Event) {
	if d.started {
		return line, nil
	}
	m := dartError.FindStringSubmatch(strings.TrimRight(line, "\r\n"))
	if m == nil {
		if d.inError {
			return "", nil
		}
		return line, nil
	}
	d.inError = true
	if m[4] == "Context" || m[4] == "Info" {
		return "", nil
	}
	n, _ := strconv.Atoi(m[2])
	col, _ := strconv.Atoi(m[3])
	frame := map[string]any{"file": m[1], "line": n, "col": col, "fn": "", "pad": false}
	if strings.HasSuffix(filepath.ToSlash(m[1]), "pad.dart") {
		frame["file"], frame["line"], frame["pad"] = "pad.dart", d.line(n), true
	}
	report := map[string]any{"t": "error", "type": "Doesn't compile", "message": m[5], "trace": []any{frame}}
	if m[4] == "Warning" {
		report["type"], report["mild"] = "Warning", true
	}
	b, _ := json.Marshal(report)
	return "", &Event{T: "error", Data: b}
}
