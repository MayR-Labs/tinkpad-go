package lang

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFits(t *testing.T) {
	for _, c := range []struct {
		composer bool
		want     string
		yes, no  []string
	}{
		{false, "26", []string{"26.0.0", "26.4.1"}, []string{"24.22.3", "27.0.0"}},
		{false, "v24.22", []string{"24.22.3"}, []string{"24.21.0"}},
		{false, "24.22.3", []string{"24.22.3"}, []string{"24.22.4"}},
		{false, "3.14-dev", []string{"3.14.0"}, []string{"3.13.9"}},
		{false, ">= 18", []string{"18.0.0", "26.0.0"}, []string{"16.20.2"}},
		{false, ">=18.0.0 <23", []string{"22.23.5"}, []string{"24.0.0", "17.9.9"}},
		{false, "^20.9 || ^22.0.0 || >=24", []string{"20.20.2", "22.1.0", "25.0.0"}, []string{"20.8.9", "21.0.0", "23.0.0"}},
		{false, "18 - 22", []string{"18.0.0", "22.23.5"}, []string{"23.0.0"}},
		{false, "22.x", []string{"22.23.5"}, []string{"24.0.0"}},
		{false, "~22.1", []string{"22.1.9"}, []string{"22.2.0"}},
		{false, "<=22", []string{"22.23.5"}, []string{"23.0.0"}},
		{false, ">22", []string{"23.0.0"}, []string{"22.23.5"}},
		{false, "*", []string{"16.0.0"}, nil},
		{true, "^8.2", []string{"8.2.0", "8.5.14"}, []string{"8.1.9", "9.0.0"}},
		{true, "^7.4|^8.0", []string{"7.4.33", "8.5.0"}, []string{"7.3.0"}},
		{true, "^7.4 || ^8.0@dev", []string{"8.5.0"}, []string{"7.3.0"}},
		{true, ">=8.1,<8.5", []string{"8.4.29"}, []string{"8.5.0"}},
		{true, "~8.1", []string{"8.5.0"}, []string{"9.0.0"}},
		{true, "~8.1.0 || ~8.2.0", []string{"8.1.30", "8.2.1"}, []string{"8.3.0"}},
		{true, "8.3.*", []string{"8.3.38"}, []string{"8.4.0"}},
		{true, "8.1 - 8.4", []string{"8.4.29"}, []string{"8.5.0"}},
		{true, "<=8.4", []string{"8.4.0"}, []string{"8.4.1"}},
		{true, ">8.1", []string{"8.1.1"}, []string{"8.1.0"}},
		{true, ">=8.1 !=8.4.1", []string{"8.4.2"}, []string{"8.4.1"}},
	} {
		for ok, versions := range map[bool][]string{true: c.yes, false: c.no} {
			for _, v := range versions {
				if got, understood := fits(v, c.want, c.composer); got != ok || !understood {
					t.Errorf("%s in %q: %v, understood %v", v, c.want, got, understood)
				}
			}
		}
	}
	for _, want := range []string{"", "lts/*", "lts/jod", "node", "system", "pypy3.10-7.3", "my-env", "3.13t"} {
		if _, understood := fits("24.22.3", want, false); understood {
			t.Errorf("%q was understood", want)
		}
	}
}

func TestAsks(t *testing.T) {
	for name, c := range map[string]struct {
		lang, version string
		files         map[string]string
		want          string
	}{
		"nvm":               {"node", "24.22.3", map[string]string{".nvmrc": "26\n"}, "This project asks for Node.js 26 (.nvmrc); running 24.22.3"},
		"nvm agrees":        {"node", "24.22.3", map[string]string{".nvmrc": "v24", "package.json": `{"engines":{"node":">=26"}}`}, ""},
		"a comment":         {"node", "24.22.3", map[string]string{".nvmrc": "\ufeff# ours\n\nv26.1.0 # new\n"}, "This project asks for Node.js 26.1.0 (.nvmrc); running 24.22.3"},
		"node-version":      {"node", "24.22.3", map[string]string{".node-version": "22.1.0"}, "This project asks for Node.js 22.1.0 (.node-version); running 24.22.3"},
		"past a name":       {"node", "24.22.3", map[string]string{".nvmrc": "lts/*", "package.json": `{"engines":{"npm":"1","node":"^20 || ^22"}}`}, "This project asks for Node.js ^20 || ^22 (package.json); running 24.22.3"},
		"odd package.json":  {"node", "24.22.3", map[string]string{"package.json": `{"engines":["node >= 26"]}`}, ""},
		"python":            {"python", "3.15.2", map[string]string{".python-version": "3.11\n3.12\n"}, "This project asks for Python 3.11 (.python-version); running 3.15.2"},
		"composer":          {"php", "8.1.9", map[string]string{"composer.json": `{"require":{"php":"^8.2","laravel/framework":"^11"}}`}, "This project asks for PHP ^8.2 (composer.json); running 8.1.9"},
		"composer agrees":   {"php", "8.5.14", map[string]string{"composer.json": `{"require":{"php":"^8.2"}}`}, ""},
		"composer, nothing": {"php", "8.5.14", map[string]string{"composer.json": `{"require":[]}`}, ""},
		"another language":  {"dart", "3.0.0", map[string]string{".nvmrc": "26"}, ""},
		"go":                {"go", "1.24.0", map[string]string{"go.mod": "module a\n\ngo 1.21\n\ntoolchain go1.27.5\n"}, "This project asks for Go 1.27.5 (go.mod), which Go 1.24.0 downloads when it runs"},
		"go agrees":         {"go", "1.27.5", map[string]string{"go.mod": "module a\n\ngo 1.26\n"}, ""},
		"no files":          {"node", "24.22.3", nil, ""},
	} {
		root := t.TempDir()
		for file, text := range c.files {
			if err := os.WriteFile(filepath.Join(root, file), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if got := Of(c.lang).Asks(root, Program{Version: c.version}); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}
