package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The window needs the first thread, so its test runs this program once more
func TestMain(m *testing.M) {
	if at := os.Getenv("APP_TEST_LINK"); at != "" {
		err := Run(Host{
			Link: func(first bool) (string, error) {
				if !first { // the page asked. Quit the way the Dock does.
					go func() {
						time.Sleep(300 * time.Millisecond)
						to, what := send(class("NSApplication"), "sharedApplication"), "terminate:"
						if os.Getenv("APP_TEST_STOP") != "" { // or by the menu
							to, what = send(to, "delegate"), "tinkpadStop:"
						}
						send(to, "performSelectorOnMainThread:withObject:waitUntilDone:", sel(what), id(0), false)
					}()
				}
				return at, nil
			},
			Running: func() int { return 0 },
			Stop: func() error {
				res, err := http.Post(at, "text/plain", strings.NewReader("stopped"))
				if err == nil {
					res.Body.Close()
				}
				return err
			},
		})
		fmt.Println(err)
		os.Exit(1)
	}
	if word := os.Getenv(mark); word != "" { // what the shell in TestShell starts
		fmt.Print("welcome\n", word)
		_ = json.NewEncoder(os.Stdout).Encode(os.Environ())
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func compile(t *testing.T, dir, prints string) string {
	t.Helper()
	at := filepath.Join(dir, "tinkpad")
	from := filepath.Join(t.TempDir(), "main.go")
	if err := os.WriteFile(from, []byte("package main\nfunc main() { print(\""+prints+"\") }"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("go", "build", "-o", at, from).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return at
}

func TestBuild(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	program, at := compile(t, t.TempDir(), "one"), filepath.Join(h, "Applications", "Tinkpad.app")
	if err := build(program, at, "1.2.3-beta+4"); err != nil {
		t.Fatal(err)
	}
	if Find() != at {
		t.Errorf("found %q", Find())
	}
	if out, err := exec.Command("codesign", "--verify", "--strict", at).CombinedOutput(); err != nil {
		t.Errorf("macOS says: %s", out)
	}
	if out, err := exec.Command("plutil", "-extract", "CFBundleVersion", "raw", filepath.Join(at, "Contents/Info.plist")).Output(); err != nil || strings.TrimSpace(string(out)) != "1.2.3" {
		t.Errorf("version %s %v", out, err)
	}
	if stale(at) != "" {
		t.Error("a new app is old already")
	}

	compile(t, filepath.Dir(program), "another") // an update
	if stale(at) != program {
		t.Error("the update wasn't noticed")
	}
	if err := build(program, at, "1.2.4"); err != nil {
		t.Fatal(err)
	}
	if out, _ := exec.Command(filepath.Join(at, inside)).CombinedOutput(); string(out) != "another" || stale(at) != "" {
		t.Errorf("not updated: %s", out)
	}
	if left, _ := os.ReadDir(filepath.Dir(at)); len(left) != 1 {
		t.Errorf("something was left behind: %v", left)
	}

	os.Remove(program)
	if stale(at) != "" {
		t.Error("it can't be made again from a program that is gone")
	}
	if was, err := Remove(); err != nil || was != at || Find() != "" {
		t.Errorf("%s %v", was, err)
	}
}

func TestSomeoneElses(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	other := filepath.Join(h, "Applications", "Tinkpad.app", "Contents")
	if err := write(filepath.Join(other, "Info.plist"), []byte("<string>com.example.other</string>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if Find() != "" {
		t.Skip("this Mac has the app")
	}
	if _, err := Install("1.0.0"); err == nil {
		t.Error("it replaced another app")
	}
}

func TestShell(t *testing.T) {
	h := t.TempDir()
	if err := os.WriteFile(filepath.Join(h, ".zshrc"), []byte("echo noise\nexport FROM_RC=$'two\\nlines'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", h)
	t.Setenv("ZDOTDIR", "")
	os.Unsetenv("ZDOTDIR")
	exe, _ := os.Executable()
	got := ask("/bin/zsh", exe)
	if !slices.Contains(got, "FROM_RC=two\nlines") {
		t.Errorf("%q", got)
	}
	for _, kv := range got {
		if strings.HasPrefix(kv, "TINKPAD_") || strings.HasPrefix(kv, "PWD=") {
			t.Errorf("%s came along", kv)
		}
	}
	if got := ask("/usr/bin/false", exe); got != nil {
		t.Errorf("a broken shell gave %q", got)
	}
}

func TestLeads(t *testing.T) {
	for address, want := range map[string]bool{"http://localhost:4070/#x": false, "about:blank": false, "https://example.com": true, "http://example.com": true, "file:///etc/passwd": true, "mailto:a@b.c": true} {
		if leads(address) != want {
			t.Errorf("%s: %v", address, !want)
		}
	}
}

// The page can ask the app for things, and gets to save before it closes
func TestWindow(t *testing.T) {
	t.Run("quit", func(t *testing.T) { window(t, "", "leave") })
	t.Run("stop", func(t *testing.T) { window(t, "APP_TEST_STOP=1", "leave", "stopped") })
}

func window(t *testing.T, how string, wants ...string) {
	t.Parallel()
	said := make(chan string, 9)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			b, _ := io.ReadAll(r.Body)
			said <- string(b)
			return
		}
		fmt.Fprint(w, `<!doctype html><title>Hi</title><script>
const app = (what) => webkit.messageHandlers.tinkpad.postMessage(what), say = (body) => fetch('/', { method: 'POST', body })
addEventListener('tinkpad', async (e) => { await say(e.detail); app('left') })
app('start').then(say)</script>`)
	}))
	defer s.Close()
	link := strings.Replace(s.URL, "127.0.0.1", "localhost", 1) + "/"
	exe, _ := os.Executable()
	c := exec.Command(exe)
	h := t.TempDir() // WebKit keeps things by the name of the program
	c.Env = append(os.Environ(), "APP_TEST_LINK="+link, "HOME="+h, "CFFIXED_USER_HOME="+h, how)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- c.Wait() }()
	limit := time.After(20 * time.Second)
	for _, want := range append([]string{link}, wants...) {
		select {
		case got := <-said:
			if got != want {
				t.Errorf("%q, not %q", got, want)
			}
		case err := <-ended:
			t.Fatalf("the app ended: %v", err)
		case <-limit:
			c.Process.Kill()
			t.Fatal("the page said nothing")
		}
	}
	select {
	case err := <-ended:
		if err != nil {
			t.Error(err)
		}
	case <-limit:
		c.Process.Kill()
		t.Error("the app didn't end")
	}
}
