package runner

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/MayR-Labs/tinkpad-go/internal/lang"
)

// must is a list of languages that have to be installed ("node,php"), so CI
// can't pass by skipping them
var must = strings.Split(os.Getenv("TINKPAD_TEST_LANGS"), ",")

func program(t *testing.T, id, root string) lang.Program {
	t.Helper()
	chosen := os.Getenv("TINKPAD_TEST_" + strings.ToUpper(id)) // one particular version
	p, err := lang.Of(id).Find(os.Environ(), root, chosen)
	if err != nil {
		for _, m := range must {
			if m == id {
				t.Fatalf("%s: %v", id, err)
			}
		}
		t.Skipf("%s: %v", id, err)
	}
	return p
}

type result struct {
	events []Event
	out    string // both streams
	end    Event
}

func (r result) data(kind string) []map[string]any {
	var all []map[string]any
	for _, e := range r.events {
		if e.T == kind {
			var m map[string]any
			_ = json.Unmarshal(e.Data, &m)
			all = append(all, m)
		}
	}
	return all
}

// brief writes a run in one line: text, =value, !error@line
func (r result) brief() string {
	var b strings.Builder
	for _, e := range r.events {
		switch e.T {
		case "out":
			b.WriteString(e.Text)
		case "value":
			var m struct{ Value any }
			_ = json.Unmarshal(e.Data, &m)
			b.WriteString("=" + show(m.Value) + ";")
		case "error":
			var m struct {
				Type, Message string
				Trace         []struct {
					Line int
					Pad  bool
				}
			}
			_ = json.Unmarshal(e.Data, &m)
			line := 0
			for _, f := range m.Trace {
				if f.Pad {
					line = f.Line
					break
				}
			}
			fmt.Fprintf(&b, "!%s:%s@%d;", m.Type, m.Message, line)
		}
	}
	return b.String()
}

func show(v any) string {
	n, _ := v.(map[string]any)
	c, _ := n["c"].(string)
	items, isList := n["i"].([]any)
	if !isList {
		s, _ := n["v"].(string)
		if n["k"] == "str" {
			s = `"` + s + `"`
		}
		if c != "" {
			return c + "<" + s + ">"
		}
		return s
	}
	parts := []string{}
	for _, it := range items {
		pair := it.([]any)
		if n["k"] == "list" {
			parts = append(parts, show(pair[1]))
		} else {
			parts = append(parts, fmt.Sprint(pair[0])+":"+show(pair[1]))
		}
	}
	if n["m"] == true {
		parts = append(parts, "…")
	}
	open, shut := "{", "}"
	if n["k"] == "list" {
		open, shut = "[", "]"
	}
	return c + open + strings.Join(parts, ",") + shut
}

func run(t *testing.T, spec Spec) result {
	t.Helper()
	var r result
	if spec.Env == nil {
		spec.Env = append(os.Environ(), "NO_COLOR=1")
	}
	if spec.Dir == "" {
		spec.Dir = t.TempDir()
	}
	if spec.Timeout == 0 {
		spec.Timeout = 60 * time.Second
	}
	got, err := Start(spec, func(e Event) { r.events = append(r.events, e) })
	if err != nil {
		t.Fatal(err)
	}
	<-got.Done()
	r.end = r.events[len(r.events)-1]
	for _, e := range r.events {
		r.out += e.Text
	}
	return r
}

type sample struct{ name, code, want string }

func samples(t *testing.T, kind, root string, all []sample) {
	k, _ := lang.KindOf(kind)
	p := program(t, k.Lang, root)
	for _, s := range all {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			r := run(t, Spec{Kind: k, Program: p, Root: root, Code: s.code})
			got := strings.ReplaceAll(r.brief(), "\r\n", "\n")
			if s.want == got {
				return
			}
			if end, ok := strings.CutPrefix(s.want, "~"); ok && strings.Contains(got, end) {
				return
			}
			t.Errorf("%s\ngot  %q\nwant %q\nend  %+v", s.code, got, s.want, r.end)
			for _, e := range r.events {
				if e.T == "error" { // with the paths as the language gave them
					t.Logf("%s", e.Data)
				}
			}
		})
	}
}

func TestJavaScript(t *testing.T) {
	samples(t, "javascript", "", []sample{
		{"value", "1 + 2", "=3;"},
		{"prints", "console.log('hi')", "hi\n"},
		{"order", "console.log('a'); [1, 'b', null, undefined, true, 2n]", `a` + "\n" + `=[1,"b",null,undefined,true,2n];`},
		{"object", "({ a: 1, b: { c: [] }, get d() { return boom } })", "={a:1,b:{c:[]},d:a getter, not run};"},
		{"declaration", "const a = 5", ""},
		{"empty", "", ""},
		{"comment last", "7 // seven", "=7;"},
		{"await", "const x = await Promise.resolve(4)\nx * 2", "=8;"},
		{"forgotten await", "Promise.resolve([1])", "=[1];"},
		{"later", "setTimeout(() => console.log('late'), 30); 1", "=1;late\n"},
		{"import", "import { join, sep as s } from 'node:path'\nimport fs, * as all from 'fs'\njoin('a', 'b').length + (all.default === fs ? 1 : 0)", "=4;"},
		{"import on several lines", "import {\n  join, // one\n  basename\n} from 'path'\nthrow new Error(basename('/x/y'))", "!Error:y@5;"},
		{"import inside text", "const s = `\nimport x from 'nope'\n${'import(1)'}`\nimport 'node:os'\ns.length", "=31;"},
		{"import()", "(await import('node:os')).EOL.length > 0", "=true;"},
		{"import nothing", "import { nope } from 'node:path'", "!SyntaxError:The module 'node:path' has no export named 'nope'@1;"},
		{"export", "export const a = 1\nexport default a + 1", "=2;"},
		{"regex", "const r = /['\"`]import x from 'y'/\n'a/b'.split('/').length / 2", "=1;"},
		{"require", "require('path').basename('/a/b')", `="b";`},
		{"throws", "const a = 1\n  null.x", "!TypeError:Cannot read properties of null (reading 'x')@2;"},
		{"throws text", "throw 'no'", "!Thrown:no@0;"},
		{"throws later", "setTimeout(() => { throw new Error('late') }, 5)", "!Error:late@1;"},
		{"rejects", "Promise.reject(new Error('no'))", "!Error:no@1;"},
		{"syntax", "let a = 1\nlet b = = 2", "!SyntaxError:Unexpected token '='@2;"},
		{"not finished", "let a = 1\nif (a) {", "!SyntaxError:Unexpected end of input@2;"},
		{"own SyntaxError", "console.log('once'); JSON.parse('{')", "~once\n!SyntaxError:"},
		{"circular", "const a = { n: 1 }; a.me = a; a", "={n:1,me:the same Object again};"},
		{"class", "class P { constructor() { this.x = 1 } }\nnew P()", "=P{x:1};"},
		{"map", "new Map([['a', new Set([1])]])", "=Map{a:Set[1]};"},
		{"wide", "Array.from({ length: 5000 }, () => 0).length", "=5000;"},
		{"exit", "console.log('x'); process.exit(0); 1", "x\n"},
		{"emoji", "console.log('é😀'); '日本'", "é😀\n=\"日本\";"},
		{"strict", "'use strict'\nundefinedThing = 1", "!ReferenceError:undefinedThing is not defined@2;"},
		{"file names", "typeof __dirname + typeof import.meta.url", `="stringstring";`},
		{"for await", "for await (const x of [1, 2]) console.log(x)", "1\n2\n"},
	})
}

func TestTypeScript(t *testing.T) {
	p := program(t, "node", "")
	if !p.AtLeast(22, 13) {
		t.Skip("Node.js can't read TypeScript before 22.13")
	}
	samples(t, "javascript", "", []sample{
		{"types", "interface A { n: number }\nconst a: A = { n: 1 }\na.n as number", "=1;"},
		{"import type", "import type { Stats } from 'node:fs'\nimport { type Dirent, existsSync } from 'node:fs'\nconst f = (s: Stats | Dirent): number => 1\nf.length", "=1;"},
		{"throws", "const a: number = 1\n\nthrow new Error('at three')", "!Error:at three@3;"},
	})
}

func TestNodeProject(t *testing.T) {
	root := t.TempDir()
	files(t, root, map[string]string{
		"package.json":                       `{"name":"shop","type":"module"}`,
		"lib/add.js":                         "export const add = (a, b) => a + b\nexport const bad = () => { throw new Error('inside') }",
		"node_modules/esm-only/package.json": `{"name":"esm-only","type":"module","exports":{"import":"./x.js"}}`,
		"node_modules/esm-only/x.js":         "export default 'esm'",
		"node_modules/old/index.js":          "module.exports = { name: 'old' }",
	})
	all := []sample{
		{"relative", "import { add } from './lib/add.js'\nadd(1, 2)", "=3;"},
		{"package", "import old from 'old'\nold.name + require('old').name", `="oldold";`},
		{"trace", "import { bad } from './lib/add.js'\n\nbad()", "!Error:inside@3;"},
		{"folder", "require('fs').existsSync('package.json')", "=true;"},
		{"missing", "import x from 'not-there'", "~'not-there'"},
	}
	if program(t, "node", root).AtLeast(20, 6) {
		all = append(all, sample{"ESM only", "import x from 'esm-only'\nx", `="esm";`})
	}
	samples(t, "node", root, all)
}

func files(t *testing.T, root string, all map[string]string) {
	t.Helper()
	for name, text := range all {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPHP(t *testing.T) {
	samples(t, "php", "", []sample{
		{"value", "1 + 2", "=3;"},
		{"open tag", "<?php\n\n$a = 'x';\n$a . 'y';", `="xy";`},
		{"prints", "echo 'hi';", "hi"},
		{"order", "echo \"a\\n\"; ['x' => 1.0, 'y' => [true, null]]", "a\n={x:1.0,y:[true,null]};"},
		{"comment last", "5 // five", "=5;"},
		{"comment after", "5; // five\n# more", "=5;"},
		{"assignment", "$x = [1, 2]", "=[1,2];"},
		{"closure", "$f = function ($a) { return $a * 2; };\n$f(4)", "=8;"},
		{"arrow", "array_map(fn ($a) => $a + 1, [1])", "=[2];"},
		{"match", "match (true) { default => 'm' }", `="m";`},
		{"block last", "foreach ([1, 2] as $i) { echo $i; }", "12"},
		{"if else", "if (false) { echo 1; } else { echo 2; }\n'end'", "2=\"end\";"},
		{"do while", "$i = 0; do { $i++; } while ($i < 3);\n$i", "=3;"},
		{"function", "function twice($n) { return $n * 2; }\ntwice(4)", "=8;"},
		{"class", "final class P { public $a = 1; protected $b = 'q'; private ?P $c = null; }\nnew P", `=P{a:1,b:"q",c:null};`},
		{"enum", "enum Suit: string { case A = 'a'; }\nSuit::A", "=Suit<A = 'a'>;"},
		{"use", "use DateTimeImmutable as D;\n(new D('2026-01-02 03:04:05 UTC'))->format('Y')", `="2026";`},
		{"strict types", "declare(strict_types=1);\nstrlen('abc')", "=3;"},
		{"interpolation", "$a = ['k' => 1]; \"x{$a['k']}y\"", `="x1y";`},
		{"heredoc", "$s = <<<T\n  a; b\n  T;\n$s", `="a; b";`},
		{"throws", "\n\nthrow new RuntimeException('no');", "!RuntimeException:no@3;"},
		{"throws inside", "function f() {\n  throw new Exception('in');\n}\nf()", "!Exception:in@2;"},
		{"warning", "echo $nope; 'on'", "!Warning:Undefined variable $nope@1;=\"on\";"},
		{"silenced", "@file_get_contents('/nope/x')", "=false;"},
		{"syntax", "$a = 1;\n$b = = 2;", "!ParseError:syntax error, unexpected token \"=\"@2;"},
		{"fatal", "class A { function f() {} }\nclass B extends A { function f(int $x) {} }", "~!Fatal error:Declaration of B::f(int $x) must be compatible with A::f()@2;"},
		{"dump", "dump(1, 'b');\necho 'x';", "=1;=\"b\";x"},
		{"dd", "dd(['a']);\necho 'never';", "=[\"a\"];"},
		{"return", "return 'early';\necho 1;", `="early";`},
		{"exit", "echo 'a'; exit; echo 'b';", "a"},
		{"binary", "chr(255)", "=binary, 1 bytes<ff>;"},
		{"circular", "$a = new stdClass; $a->me = $a; $a", "=stdClass{me:the same stdClass again};"},
		{"buffered", "ob_start(); echo 'held'; 1", "held=1;"},
		{"names are free", "isset($e) || isset($code) || isset($root)", "=false;"},
	})
}

func TestPHPProject(t *testing.T) {
	root := t.TempDir()
	files(t, root, map[string]string{
		"composer.json":       "{}",
		"vendor/autoload.php": "<?php spl_autoload_register(function ($c) { if ($c === 'App\\Cart') { eval('namespace App; class Cart { public $n = 2; }'); } });",
	})
	samples(t, "php", root, []sample{
		{"autoload", "(new App\\Cart)->n", "=2;"},
		{"folder", "basename(getcwd()) === '" + filepath.Base(root) + "'", "=true;"},
	})
}

// Old packages on a new PHP raise deprecations while the project starts. Only
// the pad's own are the person's business; warnings always are.
func TestPHPStartingAProject(t *testing.T) {
	root := t.TempDir()
	files(t, root, map[string]string{
		"composer.json":       "{}",
		"vendor/autoload.php": "<?php trigger_error('old package', E_USER_DEPRECATED); (function (int $a = 1, $b) {})(1, 2); function old() { trigger_error('old call', E_USER_DEPRECATED); return 1; }",
		"bootstrap/app.php": `<?php
trigger_error('old config', E_USER_DEPRECATED);
trigger_error('bad config', E_USER_WARNING);
return new class {
    function make($name) { return $this; }
    function bootstrap() { trigger_error('old provider', E_USER_DEPRECATED); }
    function bound($name) { return false; }
};`,
	})
	samples(t, "laravel", root, []sample{
		{"laravel", "1 + 2", "!Warning:bad config@0;=3;"},
		{"laravel, the pad's own", "\ntrigger_error('mine', E_USER_DEPRECATED);\n4", "!Warning:bad config@0;!Deprecated:mine@2;=4;"},
	})
	samples(t, "php", root, []sample{
		{"php", "1 + 2", "=3;"},
		{"php, the pad's own", "trigger_error('mine', E_USER_DEPRECATED);\n4", "!Deprecated:mine@1;=4;"},
		{"php, called by the pad", "old()", "!Deprecated:old call@0;=1;"},
	})
}

func TestPython(t *testing.T) {
	root := t.TempDir()
	files(t, root, map[string]string{"shop.py": "def bad():\n    raise ValueError('inside')\n", "requirements.txt": ""})
	samples(t, "python", root, []sample{
		{"value", "1 + 2", "=3;"},
		{"prints", "print('hi')", "hi\n=None;"},
		{"order", "print('a')\n{'x': 1.5, 'y': [True, None], 3: (1,)}", "a\n={x:1.5,y:[True,None],3:tuple[1]};"},
		{"assignment", "x = 5", ""},
		{"empty", "# nothing", ""},
		{"await", "import asyncio\nasync def f():\n    await asyncio.sleep(0)\n    return 4\nawait f()", "=4;"},
		{"await in the middle", "import asyncio\nx = await asyncio.sleep(0, 3)\nx + 1", "=4;"},
		{"forgotten await", "async def f(): return 'x'\nf()", `="x";`},
		{"future", "from __future__ import annotations\nfrom dataclasses import dataclass\n@dataclass\nclass P:\n    n: Nope\nP(1)", "=P{n:1};"},
		{"object", "class A:\n    def __init__(self): self.n = 1\nA()", "=A{n:1};"},
		{"main", "if __name__ == '__main__':\n    print('main')", "main\n"},
		{"throws", "a = 1\nnope", "!NameError:name 'nope' is not defined@2;"},
		{"throws inside", "from shop import bad\n\nbad()", "!ValueError:inside@3;"},
		{"syntax", "a = 1\nb = = 2", "!SyntaxError:invalid syntax@2;"},
		{"indent", "def f():\nreturn 1", "~!IndentationError:"},
		{"circular", "a = [1]\na.append(a)\na", "=[1,the same list again];"},
		{"wide", "list(range(200))", "~98,99,…];"},
		// No value here: stdout and stderr are two pipes, so which comes first is luck
		{"stderr", "import sys\nx = print('e', file=sys.stderr)", "e\n"},
		{"exit", "import sys\nprint('a')\nsys.exit(0)", "a\n"},
		{"emoji", "'é😀'", `="é😀";`},
		{"pickle", "import pickle\nclass A: pass\ntype(pickle.loads(pickle.dumps(A()))).__name__", `="A";`},
	})
}

func TestDart(t *testing.T) {
	root := t.TempDir()
	files(t, root, map[string]string{"pubspec.yaml": "name: shop\n", "lib/cart.dart": "int add(int a, int b) => a + b;\nNever bad() => throw StateError('inside');\n"})
	samples(t, "dart", root, []sample{
		{"value", "1 + 2", "=3;"},
		{"prints", "print('hi');", "hi\n"},
		{"order", "print('a');\n[1, 'b', null, true, {'x': 1.5}]", "a\n=List<Object?>[1,\"b\",null,true,_Map<String, double>{x:1.5}];"},
		{"declaration", "final a = 5;", ""},
		{"empty", "", ""},
		{"comment last", "7 // seven", "=7;"},
		{"promoted", "int? x;\nx = 4;\nx + 1", "=5;"},
		{"await", "Future<int> f() async => 4;\nfinal x = await f();\nx * 2", "=8;"},
		{"forgotten await", "Future<int> f() async => 4;\nf()", "=4;"},
		{"future of nothing", "Future<void> f() async { print('x'); }\nf()", "x\n"},
		{"class", "class P { final int n; P(this.n); Map toJson() => {'n': n}; }\nP(3)", "=P{n:3};"},
		{"enum", "enum Suit { hearts, clubs }\nSuit.clubs", "=Suit<clubs>;"},
		{"library", "import 'dart:collection';\nQueue.of([1, 2]).length + max(1, 2)", "=4;"},
		{"project", "import 'lib/cart.dart';\nadd(1, 2)", "=3;"},
		{"main", "import 'lib/cart.dart';\nvoid main() {\n  print(add(2, 2));\n}", "4\n"},
		{"main with arguments", "Future<void> main(List<String> args) async => print(args.length);", "0\n"},
		{"throws", "final a = 1;\n\nthrow StateError('no');", "!StateError:Bad state: no@3;"},
		{"throws inside", "import 'lib/cart.dart';\nclass A {}\n\nbad();", "!StateError:Bad state: inside@4;"},
		{"doesn't compile", "final a = 1;\nprint(nope);", "~@2;"},
		{"switch value", "final n = 2;\nswitch (n) { 1 => 'one', _ => 'many' }", `="many";`},
		{"loop", "for (final x in [1, 2]) {\n  print(x);\n}", "1\n2\n"},
	})
}

func TestGo(t *testing.T) {
	samples(t, "go", "", []sample{
		{"value", "6 * 7", "=42;"},
		{"several lines", "x := 5\ny := x * 2 // twice\ny + 1", "=11;"},
		{"declaration", "x := 5", ""},
		{"prints", `fmt.Println("hi")`, "hi\n"},
		{"imports itself", `strings.Fields(" a b ")`, `=[]string["a","b"];`},
		{"own imports", "import \"os\"\nimport (\n\t\"fmt\"\n\tstr \"strings\"\n)\nstr.ToUpper(\"a\")", `="A";`},
		{"struct", "type User struct {\n\tName string\n\tage int\n}\nfunc (u User) Old() bool { return u.age > 60 }\nu := &User{\"Ada\", 85}\nfmt.Println(u.Old())\nu", "true\n=*main.User{Name:\"Ada\",age:85};"},
		{"function sees var", "func twice(n int) int { return n * rate }\nvar rate = 2\ntwice(4)", "=8;"},
		{"generics", "func Map[T, U any](in []T, f func(T) U) (out []U) {\n\tfor _, x := range in {\n\t\tout = append(out, f(x))\n\t}\n\treturn\n}\nMap([]int{1, 2}, func(n int) string { return strconv.Itoa(n) })", `=[]string["1","2"];`},
		{"map", `map[string]int{"b": 2, "a": 1}`, "=map[string]int{a:1,b:2};"},
		{"says itself", `time.Duration(1500) * time.Millisecond`, "=time.Duration<1.5s>;"},
		{"private field", `struct{ at time.Time }{time.Unix(0, 0).UTC()}`, "=struct { at time.Time }{at:time.Time<1970-01-01 00:00:00 +0000 UTC>};"},
		{"bytes", `[]byte("hi")`, `=[]uint8<"hi">;`},
		{"nil error left out", `strconv.Atoi("12")`, "=12;"},
		{"error given back", `strconv.Atoi("no")`, `!*strconv.NumError:strconv.Atoi: parsing "no": invalid syntax@0;`},
		{"no value", "var wg sync.WaitGroup\nwg.Add(1)\ngo func() { defer wg.Done(); fmt.Println(\"in\") }()\nwg.Wait()", "in\n"},
		{"no value of its own", "func say() { fmt.Println(\"said\") }\nsay()", "said\n"},
		{"circular", "type N struct{ Next *N }\nn := &N{}\nn.Next = n\nn", "=*main.N{Next:the same *main.N again};"},
		{"nil pointer", "var p *int\np", "=*int<nil>;"},
		{"called at once", "func() int { return 3 }()", "=3;"},
		{"control", "if true {\n\tfmt.Print(1)\n} else {\n\tfmt.Print(2)\n}\nfor i := 0; i < 2; i++ { fmt.Print(i) }", "101"},
		{"whole program", "package main\n\nimport \"fmt\"\n\nvar who = \"you\"\n\nfunc main() {\n\tfmt.Println(\"hi\", who)\n}", "hi you\n"},
		{"empty", "", ""},

		{"undefined", "\n\nx := foo + 1", "!Doesn't compile:undefined: foo@3;"},
		{"mismatch", "x := 1\n  x = \"a\"", "!Doesn't compile:cannot use \"a\" (untyped string constant) as int value in assignment@2;"},
		{"not finished", "a := 1\nif a == 1 {", "!Doesn't compile:syntax error: unexpected EOF, expected }@2;"},
		{"unknown package", "import \"example.com/no\"\nno.X()", "!Doesn't compile:no required module provides package example.com/no; to add it:\ngo get example.com/no@1;"},
		{"panics", "a := []int{1}\ni := 3\n\na[i]", "!panic:runtime error: index out of range [3] with length 1@4;"},
		{"panics inside", "func f() {\n\tpanic(errors.New(\"no\"))\n}\nf()", "!panic:no@2;"},
		{"deadlock", "c := make(chan int)\n<-c", "!fatal error:all goroutines are asleep - deadlock!@2;"},
		{"deadlocked elsewhere", "done := make(chan int)\ngo func() {\n\tpanic(\"inside\")\n}()\n<-done", "!panic:inside@3;"},
	})
	goKind, _ := lang.KindOf("go")
	r := run(t, Spec{Kind: goKind, Program: program(t, "go", ""), Code: "fmt.Fprintln(os.Stderr, \"panic: not one\")\nos.Exit(3)"})
	if r.end.Code != 3 || r.out != "panic: not one\n" || len(r.data("error")) != 0 {
		t.Errorf("exit: %+v %q", r.end, r.brief())
	}
}

func TestGoProject(t *testing.T) {
	root := t.TempDir()
	files(t, root, map[string]string{
		"go.mod":                "module example.com/shop\n\ngo 1.18\n",
		"internal/cart/cart.go": "package cart\n\ntype Cart struct{ total int }\n\nfunc New(n int) *Cart { return &Cart{n} }\n\nfunc (c *Cart) Fail() {\n\tpanic(\"empty\")\n}\n",
		"data.txt":              "here",
	})
	t.Cleanup(func() {
		if left, _ := os.ReadDir(root); len(left) != 3 {
			t.Errorf("the project has %d files now", len(left))
		}
	})
	samples(t, "go", root, []sample{
		{"internal package", "import \"example.com/shop/internal/cart\"\ncart.New(3)", "=*cart.Cart{total:3};"},
		{"its folder", "os.ReadFile(\"data.txt\")", `=[]uint8<"here">;`},
		{"panics inside", "import \"example.com/shop/internal/cart\"\n\ncart.New(3).Fail()", "!panic:empty@3;"},
		{"undefined", "import \"example.com/shop/internal/cart\"\ncart.Nope()", "!Doesn't compile:undefined: cart.Nope@2;"},
	})
}

func TestStopping(t *testing.T) {
	p := program(t, "python", "")
	k, _ := lang.KindOf("python")
	t.Run("timeout", func(t *testing.T) {
		t.Parallel()
		began := time.Now()
		r := run(t, Spec{Kind: k, Program: p, Code: "print('on', flush=True)\nwhile True: pass", Timeout: time.Second})
		if r.end.Reason != "timeout" || time.Since(began) > 15*time.Second {
			t.Errorf("%+v after %s", r.end, time.Since(began))
		}
	})
	t.Run("too much output", func(t *testing.T) {
		t.Parallel()
		r := run(t, Spec{Kind: k, Program: p, Code: "while True: print('x' * 100)", Limit: 200 << 10})
		if r.end.Reason != "output" || len(r.out) > 300<<10 || len(r.events) > 200 {
			t.Errorf("%+v, %d bytes in %d events", r.end, len(r.out), len(r.events))
		}
	})
	t.Run("children too", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		beat := filepath.Join(dir, "beat")
		code := fmt.Sprintf("import subprocess, sys, time\nsubprocess.Popen([sys.executable, '-c', '''\nimport time\nwhile True:\n    open(%q, 'a').write('x'); time.sleep(0.05)\n'''])\nprint('ready', flush=True)\ntime.sleep(60)", filepath.ToSlash(beat))
		ready := make(chan struct{})
		var end Event
		got, err := Start(Spec{Kind: k, Program: p, Code: code, Dir: dir, Env: os.Environ()}, func(e Event) {
			if e.T == "out" && strings.Contains(e.Text, "ready") {
				close(ready)
			}
			end = e
		})
		if err != nil {
			t.Fatal(err)
		}
		<-ready
		time.Sleep(500 * time.Millisecond)
		got.Stop()
		<-got.Done()
		if end.Reason != "stopped" {
			t.Errorf("%+v", end)
		}
		if runtime.GOOS == "windows" {
			time.Sleep(500 * time.Millisecond)
		}
		a, _ := os.Stat(beat)
		time.Sleep(400 * time.Millisecond)
		b, _ := os.Stat(beat)
		if a == nil || b == nil || a.Size() != b.Size() {
			t.Errorf("a child kept running: %v, then %v", a, b)
		}
	})
}

func TestNothingIsLeftBehind(t *testing.T) {
	p := program(t, "python", "")
	k, _ := lang.KindOf("python")
	r := run(t, Spec{Kind: k, Program: p, Code: "import sys, os\nprint(os.path.dirname(sys.modules['sys'].orig_argv[1]))" /* the run's own folder */})
	dir := strings.TrimSpace(r.out)
	if !strings.Contains(dir, "tinkpad-") {
		t.Fatalf("unexpected folder %q", dir)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("%s is still there", dir)
	}
}
