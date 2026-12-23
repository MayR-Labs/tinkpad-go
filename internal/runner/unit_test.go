package runner

import (
	"fmt"
	"strings"
	"testing"
)

// The same output has to give the same events however it is cut into writes
func TestCollectorCutAnywhere(t *testing.T) {
	const mark = "abc"
	in := "héy 😀\n\x1eTP" + mark + `{"t":"value","value":1}` + "\nmid\x1eT not a mark\x1eTP" + mark + `{"t":"note"}` + "\n\xff end"
	want := "héy 😀\n|value|mid\x1eT not a mark|note|\uFFFD end"
	for size := 1; size <= len(in); size++ {
		var got strings.Builder
		c := newCollector(mark, 1<<20, func(e Event) {
			if e.T == "out" {
				got.WriteString(e.Text)
			} else {
				got.WriteString("|" + e.T + "|")
			}
		}, nil, func() {})
		w := c.stream("stdout")
		for i := 0; i < len(in); i += size {
			_, _ = w.Write([]byte(in[i:min(i+size, len(in))]))
		}
		c.close(0)
		if g := strings.ReplaceAll(got.String(), "||", "|"); g != want {
			t.Fatalf("in pieces of %d\ngot  %q\nwant %q", size, g, want)
		}
	}
}

func TestDartSplit(t *testing.T) {
	for _, c := range []struct {
		code string
		want []string
	}{
		{"1", []string{"1"}},
		{"var a = 1; a", []string{"var a = 1", "a"}},
		{"final m = {'a': 1};\nm", []string{"final m = {'a': 1}", "m"}},
		{"if (a) { b(); } else { c(); }\nd()", []string{"if (a) { b(); } else { c(); }", "d()"}},
		{"do { a(); } while (x);\nb", []string{"do { a(); } while (x)", "b"}},
		{"try { a(); } on E catch (e) { b(); } finally { c(); } d", []string{"try { a(); } on E catch (e) { b(); } finally { c(); }", "d"}},
		{"int f(int a, {int b = 1}) { return a; }\nf(1)", []string{"int f(int a, {int b = 1}) { return a; }", "f(1)"}},
		{"Future<void> f() async { }\nf()", []string{"Future<void> f() async { }", "f()"}},
		{"class A<T> extends B { int x = 1; }\nA()", []string{"class A<T> extends B { int x = 1; }", "A()"}},
		{"print('}; ${a('};')} ;'); /* ; /* } */ ; */ // ;\nx", []string{"print('}; ${a('};')} ;')", "x"}},
		{"r'\\'; '''a';b'''", []string{"r'\\'", "'''a';b'''"}},
		{"xs.map((x) { return x; }).toList()", []string{"xs.map((x) { return x; }).toList()"}},
		{"{'a': 1}", []string{"{'a': 1}"}},
		{"{ print(1); }\n2", []string{"{ print(1); }", "2"}},
		{"const {1, 2}.length", []string{"const {1, 2}.length"}},
		{"final y = switch (x) { 1 => 2, _ => 3 }; y", []string{"final y = switch (x) { 1 => 2, _ => 3 }", "y"}},
		{"switch (x) { case 1: a(); }\nb", []string{"switch (x) { case 1: a(); }", "b"}},
	} {
		got := []string{}
		for _, p := range dartSplit(c.code) {
			got = append(got, c.code[p.from:p.to])
		}
		if fmt.Sprintf("%q", got) != fmt.Sprintf("%q", c.want) {
			t.Errorf("%s\ngot  %q\nwant %q", c.code, got, c.want)
		}
	}
}

func TestDartIsValue(t *testing.T) {
	for s, want := range map[string]bool{
		"1 + 2": true, "a": true, "print(1)": true, "await f()": true, "x = 5": true, "(a, b)": true, "[1]": true, "(x) => x": true,
		"a < b": true, "a.b<int>(c)": true, "const Foo(1)": true, "{'a': 1}": true, "switch (x) { 1 => 2, _ => 3 }": true, "a ? b : c": true,
		"int x = 5": false, "final x = 5": false, "List<int> x = []": false, "int? x": false, "Map<String, List<int>> m = {}": false,
		"int f(int x) => x * 2": false, "f() { return 1; }": false, "Future<int> f() async => 4": false, "for (;;) {}": false, "return 1": false,
		"switch (x) { case 1: a(); }": false, "{ print(1); }": false, "const x = 1": false, "": false, "throw 'x'": false, "(int, int) p = (1, 2)": false,
	} {
		if got := dartIsValue(s); got != want {
			t.Errorf("%s: got %v", s, got)
		}
	}
}

// Each line of the program has to be where the person wrote it, column included
func TestDartLines(t *testing.T) {
	code := "import 'lib/a.dart';\nvar a = 1; class B {\n  int x = 2;\n}\n// note\n  b(\n    a);"
	f := dartPad(code, "/shop")
	lines, mine := strings.Split(f.text, "\n"), strings.Split(code, "\n")
	seen := map[int]bool{}
	for i, n := range f.lines {
		if n == 0 {
			continue
		}
		seen[n] = true
		got, want := strings.TrimRight(lines[i], " ;"), mine[n-1]
		if n == 1 {
			if got != "import 'file:///shop/lib/a.dart'" {
				t.Errorf("import became %q", got)
			}
			continue
		}
		if at := strings.Index(want, strings.TrimSpace(got)); at < 0 || !strings.HasPrefix(got, strings.Repeat(" ", at)) || strings.HasPrefix(got, strings.Repeat(" ", at+1)) {
			t.Errorf("line %d: %q isn't in place in %q", n, got, want)
		}
	}
	for _, n := range []int{1, 2, 3, 4, 6, 7} {
		if !seen[n] {
			t.Errorf("line %d is missing from\n%s", n, f.text)
		}
	}
}

func TestDartErrors(t *testing.T) {
	d := &dartFixer{lines: []int{0, 0, 3, 0}}
	_, ev := d.stderr("/tmp/tinkpad-1/pad.dart:4:7: Error: Expected ';' after this.\n")
	if ev == nil || !strings.Contains(string(ev.Data), `"line":3`) || !strings.Contains(string(ev.Data), `"pad":true`) {
		t.Fatalf("%+v", ev)
	}
	if s, _ := d.stderr("  print(nope);\n"); s != "" {
		t.Errorf("the excerpt was printed: %q", s)
	}
	d.report("start", nil)
	if s, ev := d.stderr("mine.dart:1:1: Error: text of the pad\n"); s == "" || ev != nil {
		t.Error("the pad's own output was changed")
	}
}
