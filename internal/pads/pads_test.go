package pads

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func load(t *testing.T, dir string) *Pads {
	t.Helper()
	p, err := Load(dir, []string{"PATH=" + os.Getenv("PATH"), "SECRET=daemon"})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func folder(t *testing.T, files ...string) string {
	t.Helper()
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	for _, f := range files {
		p := filepath.Join(dir, filepath.FromSlash(f))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestOpen(t *testing.T) {
	shop, bare := folder(t, "artisan", "bootstrap/app.php", "composer.json", "package.json"), folder(t)
	p := load(t, t.TempDir())
	defer p.Close()
	open := func(dir, kind string, plain bool) string {
		t.Helper()
		o, err := p.Open(Request{Dir: dir, Kind: kind, Plain: plain})
		if err != nil {
			return "error"
		}
		return o.Pad
	}
	kindOf := func(id string) string {
		return p.pad(id).Kind + map[bool]string{true: "", false: "+project"}[p.pad(id).Project == ""]
	}

	first := open(shop, "", false)
	for _, c := range []struct {
		dir, kind string
		plain     bool
		want      string
	}{
		{shop, "", false, "laravel+project"}, {shop, "php", false, "php+project"}, {shop, "js", false, "node+project"}, {shop, "python", false, "python"},
		{shop, "php", true, "php"}, {bare, "", false, ""}, {bare, "node", false, "javascript"}, {bare, "dart", false, "dart"},
	} {
		if got := kindOf(open(c.dir, c.kind, c.plain)); got != c.want {
			t.Errorf("%q in %s (plain %v): got %q, want %q", c.kind, filepath.Base(c.dir), c.plain, got, c.want)
		}
	}
	if again := open(filepath.Join(shop, "bootstrap"), "", false); again != first {
		t.Error("the same project got a second pad")
	}
	if len(p.data.Projects) != 1 {
		t.Errorf("%d projects", len(p.data.Projects))
	}
	for _, kind := range []string{"laravel", "django", "ruby"} {
		if open(bare, kind, false) != "error" {
			t.Errorf("%s opened without a project", kind)
		}
	}
	py := open(bare, "python", false)
	code := "1"
	_ = p.Update(py, Change{Code: &code})
	if open(bare, "python", false) == py {
		t.Error("a pad with code in it was handed out as a new one")
	}
}

// The reason for package env: what one shell exports must stay with its project
func TestEnvironmentStaysWithItsProject(t *testing.T) {
	a, b, home := folder(t, "package.json"), folder(t, "package.json"), t.TempDir()
	p := load(t, home)
	env := func(o Opened) string {
		p.mu.Lock()
		defer p.mu.Unlock()
		e, _, err := p.environ(p.pad(o.Pad))
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(e, " ")
	}
	one, _ := p.Open(Request{Dir: a, Env: []string{"PATH=/a", "DATABASE_URL=for-a", "TINKPAD_HOME=x"}})
	two, _ := p.Open(Request{Dir: b, Env: []string{"PATH=/b"}})
	none, _ := p.Open(Request{Dir: folder(t), Env: []string{"PATH=/c", "DATABASE_URL=for-c"}})
	for o, want := range map[Opened]string{one: "PATH=/a DATABASE_URL=for-a", two: "PATH=/b", none: "PATH=/c"} {
		if got := env(o); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	p.Close()
	if b, _ := os.ReadFile(filepath.Join(home, padsFile)); strings.Contains(string(b), "for-a") || strings.Contains(string(b), "for-c") {
		t.Error("a variable was saved to disk")
	}
	p = load(t, home)
	defer p.Close()
	if got := env(one); got != "PATH=/a" {
		t.Errorf("after a restart: %q", got)
	}
}

func TestKeptAfterRestart(t *testing.T) {
	home := t.TempDir()
	p := load(t, home)
	pad, err := p.New("php", "", "echo 1;")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Set(json.RawMessage(`{"theme":"dark","timeout":5}`)); err != nil {
		t.Fatal(err)
	}
	p.Close()
	p = load(t, home)
	defer p.Close()
	if got := p.pad(pad.ID); got == nil || got.Code != "echo 1;" {
		t.Errorf("%+v", got)
	}
	if s := p.Settings(); s.Theme != "dark" || s.Timeout != 5 || !s.Wrap {
		t.Errorf("%+v", s)
	}
}

func TestDamagedFileIsKept(t *testing.T) {
	home := t.TempDir()
	_ = os.WriteFile(filepath.Join(home, padsFile), []byte(`{"pads":[{"id"`), 0o600)
	p := load(t, home)
	defer p.Close()
	if b, _ := os.ReadFile(filepath.Join(home, padsFile+".damaged")); len(b) == 0 {
		t.Error("the damaged file is gone")
	}
}

func TestCloseAndReopen(t *testing.T) {
	p := load(t, t.TempDir())
	defer p.Close()
	a, _ := p.New("php", "", "1")
	empty, _ := p.New("php", "", " \n")
	_ = p.Remove(a.ID)
	_ = p.Remove(empty.ID)
	id, err := p.Reopen("")
	if err != nil || id != a.ID || p.pad(id).Code != "1" {
		t.Errorf("%s %v", id, err)
	}
	if _, err := p.Reopen(""); err == nil {
		t.Error("an empty pad was kept")
	}
}

func TestForget(t *testing.T) {
	p := load(t, t.TempDir())
	defer p.Close()
	o, _ := p.Open(Request{Dir: folder(t, "package.json")})
	code := "1"
	_ = p.Update(o.Pad, Change{Code: &code})
	if err := p.Forget(p.data.Projects[0].ID); err != nil {
		t.Fatal(err)
	}
	if len(p.data.Pads) != 0 {
		t.Error("its pad is still open")
	}
	if id, err := p.Reopen(""); err != nil || p.pad(id).Kind != "javascript" || p.pad(id).Project != "" {
		t.Errorf("reopened as %+v %v", p.pad(id), err)
	}
}

func TestSettings(t *testing.T) {
	p := load(t, t.TempDir())
	defer p.Close()
	for _, bad := range []string{`{"nope":1}`, `{"programs":{"php":"php"}}`, `{"programs":{"ruby":"/x"}}`, `[]`} {
		if _, err := p.Set(json.RawMessage(bad)); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
	s, _ := p.Set(json.RawMessage(`{"font":900,"accent":"\"><script>","layout":"x"}`))
	if s.Font != 14 || s.Accent != "violet" || s.Layout != "auto" {
		t.Errorf("%+v", s)
	}
	abs, _ := filepath.Abs("php")
	v, _ := json.Marshal(abs)
	if s, err := p.Set(json.RawMessage(`{"programs":{"php":` + string(v) + `}}`)); err != nil || s.Programs["php"] != abs {
		t.Errorf("%+v %v", s, err)
	}
	if s, _ := p.Set(json.RawMessage(`{"programs":{"php":" "}}`)); len(s.Programs) != 0 {
		t.Errorf("%+v", s)
	}
}

// Another version than the project asks for is worth a note, not a refusal
func TestAnotherVersion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script")
	}
	bin, root := t.TempDir(), folder(t, "package.json")
	for path, text := range map[string]string{filepath.Join(bin, "node"): "#!/bin/sh\necho v24.22.3\n", filepath.Join(root, ".nvmrc"): "26\n"} {
		if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	p := load(t, t.TempDir())
	defer p.Close()
	o, err := p.Open(Request{Dir: root, Env: []string{"PATH=" + bin}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.ProgramOf(o.Pad)
	if err != nil || got.Note != "This project asks for Node.js 26 (.nvmrc); running 24.22.3" || got.Problem != "" {
		t.Errorf("%+v %v", got, err)
	}
	if err := p.Run(o.Pad, "1"); err != nil {
		t.Errorf("it doesn't run: %v", err)
	}
	plain, _ := p.Open(Request{Dir: root, Kind: "node", Plain: true, Env: []string{"PATH=" + bin}})
	if got, err := p.ProgramOf(plain.Pad); err != nil || got.Version != "24.22.3" || got.Note != "" {
		t.Errorf("outside the project: %+v %v", got, err)
	}
}

// A page that stops reading must not hold the others up
func TestSlowPageIsLetGo(t *testing.T) {
	p := load(t, t.TempDir())
	defer p.Close()
	slow := p.Follow("x")
	pad, _ := p.New("php", "", "")
	for i := range 2000 {
		code := strings.Repeat("x", i+1)
		_ = p.Update(pad.ID, Change{Code: &code})
	}
	if p.Count().Pages != 0 {
		t.Error("it is still followed")
	}
	p.Leave(slow) // twice is fine
}
