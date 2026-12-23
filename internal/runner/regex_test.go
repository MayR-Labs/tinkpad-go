package runner

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/MayR-Labs/tinkpad-go/internal/lang"
)

// found writes a result as the page would read it: name=text for each group
func found(text string, r RegexResult) string {
	units := utf16.Encode([]rune(text))
	all := []string{}
	for _, m := range r.Matches {
		groups := []string{}
		for _, g := range m {
			s := "-"
			if g.From >= 0 {
				s = string(utf16.Decode(units[g.From:g.To]))
			}
			if g.Name != "" {
				s = g.Name + "=" + s
			}
			groups = append(groups, s)
		}
		all = append(all, strings.Join(groups, ","))
	}
	out := strings.Join(all, "|")
	if r.Replaced != nil {
		out += ">" + *r.Replaced
	}
	if r.Error != "" {
		out += "!" + r.Error
	}
	return out
}

func TestRegex(t *testing.T) {
	to := func(s string) *string { return &s }
	for _, flavour := range []string{"go", "php", "python"} {
		t.Run(flavour, func(t *testing.T) {
			var p lang.Program
			if flavour != "go" {
				p = program(t, flavour, "")
			}
			swap := map[string]string{"go": "${b}-$1", "php": "$2-$1", "python": `\g<b>-\1`}[flavour]
			for _, c := range []struct {
				name, pattern, flags, text string
				replace                    *string
				want                       string
			}{
				{"groups", `(\w)(?P<b>\d)?`, "", "a1 b", to(""), "a1,a,b=1|b,b,b=->" + " "},
				{"replace", `(\w)(?P<b>\d)`, "", "a1 b2", to(swap), "a1,a,b=1|b2,b,b=2>1-a 2-b"},
				{"flags", `^a.b$`, "ims", "x\nA\nB", nil, "A\nB"},
				{"after emoji", `[bd]`, "", "é😀b日d", nil, "b|d"},
				{"empty matches", `x*`, "", "ab", nil, "||"},
				{"slashes", `/a/`, "", "/a/", nil, "/a/"},
				{"nothing", `z`, "", "ab", to("y"), ">ab"},
				{"wrong", `a(`, "", "", nil, "~!"},
			} {
				r, err := Regex{Flavour: flavour, Pattern: c.pattern, Flags: c.flags, Text: c.text, Replace: c.replace}.Try(t.Context(), p, os.Environ())
				if err != nil {
					t.Fatalf("%s: %v", c.name, err)
				}
				got := found(c.text, r)
				if rest, ok := strings.CutPrefix(c.want, "~"); got != c.want && (!ok || !strings.HasPrefix(got, rest) || len(got) == len(rest)) {
					t.Errorf("%s: got %q, want %q", c.name, got, c.want)
				}
			}
			r, err := Regex{Flavour: flavour, Pattern: "a", Text: strings.Repeat("a", 5000)}.Try(t.Context(), p, os.Environ())
			if err != nil || len(r.Matches) != maxMatches || !r.More {
				t.Errorf("many: %d, more %v, %v", len(r.Matches), r.More, err)
			}
			if _, err := (Regex{Flavour: flavour, Pattern: "a", Flags: "e"}).Try(t.Context(), p, os.Environ()); err == nil {
				t.Error("an unknown flag was taken")
			}
		})
	}
}

func TestRegexThatNeverEnds(t *testing.T) {
	p := program(t, "python", "")
	began := time.Now()
	_, err := Regex{Flavour: "python", Pattern: `(a+)+$`, Text: strings.Repeat("a", 60) + "b"}.Try(t.Context(), p, os.Environ())
	if err == nil || !strings.Contains(err.Error(), "longer than") || time.Since(began) > 10*time.Second {
		t.Errorf("%v after %s", err, time.Since(began))
	}
}

func TestToUTF16(t *testing.T) {
	m := [][]RegexGroup{{{From: 0, To: 6}, {From: 3, To: 4}, {From: -1, To: -1}, {From: 6, To: 7}}}
	toUTF16("é😀b", m)
	if got := fmt.Sprint(m); got != "[[{ 0 3} { 1 1} { -1 -1} { 3 4}]]" {
		t.Error(got)
	}
}
