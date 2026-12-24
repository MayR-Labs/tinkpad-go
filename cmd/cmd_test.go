package cmd

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

var binary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "tinkpad-test-")
	if err != nil {
		panic(err)
	}
	binary = filepath.Join(dir, "tinkpad")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", binary, "../cmd/tinkpad").CombinedOutput(); err != nil {
		panic(fmt.Sprintf("%v: %s", err, out))
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type cli struct {
	t    *testing.T
	home string
}

// one gives a test its own Tinkpad, on a port the system picked
func one(t *testing.T) cli {
	c := cli{t, t.TempDir()}
	t.Cleanup(func() { c.try("", "stop") })
	return c
}

func (c cli) try(dir string, args ...string) (string, error) {
	x := exec.Command(binary, args...)
	x.Dir = dir
	x.Env = append(os.Environ(), "TINKPAD_HOME="+c.home, "CI=true", "NO_COLOR=1")
	out, err := x.CombinedOutput()
	return string(out), err
}

func (c cli) run(dir string, args ...string) string {
	c.t.Helper()
	out, err := c.try(dir, args...)
	if err != nil {
		c.t.Fatalf("tinkpad %v: %v\n%s", args, err, out)
	}
	return out
}

type status struct {
	Running bool
	Status  struct{ PID, Port, Pads, Projects int }
}

func (c cli) status() (s status) {
	c.t.Helper()
	if err := json.Unmarshal([]byte(c.run("", "status", "--json")), &s); err != nil {
		c.t.Fatal(err)
	}
	return s
}

func free(t *testing.T) string {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return fmt.Sprint(ln.Addr().(*net.TCPAddr).Port)
}

func TestLifeCycle(t *testing.T) {
	t.Parallel()
	c := one(t)
	project := t.TempDir()
	_ = os.WriteFile(filepath.Join(project, "package.json"), []byte("{}"), 0o644)
	if c.status().Running {
		t.Fatal("it runs before it was started")
	}
	port := free(t)
	out := c.run(project, "--port", port)
	if !strings.Contains(out, "The Node.js pad for") || !strings.Contains(out, "http://localhost:") || !strings.Contains(out, "#code=") {
		t.Errorf("%s", out)
	}
	first := c.status()
	if !first.Running || first.Status.Pads != 1 || first.Status.Projects != 1 {
		t.Errorf("%+v", first)
	}
	if out := c.run(t.TempDir(), "python"); !strings.Contains(out, "A Python pad") {
		t.Errorf("%s", out)
	}
	if s := c.status(); s.Status.PID != first.Status.PID || s.Status.Pads != 2 {
		t.Errorf("a second instance? %+v", s)
	}
	if out := c.run("", "end"); !strings.Contains(out, "stopped") {
		t.Errorf("%s", out)
	}
	if c.status().Running {
		t.Error("it still runs")
	}
	c.run(project, "--port", port)
	if s := c.status(); s.Status.Pads != 2 || s.Status.PID == first.Status.PID {
		t.Errorf("after a restart: %+v", s)
	}
}

func TestStartedAtOnce(t *testing.T) {
	t.Parallel()
	c := one(t)
	dir, port := t.TempDir(), free(t)
	var wg sync.WaitGroup
	for _, kind := range []string{"php", "python", "dart", "js"} {
		wg.Go(func() {
			if out, err := c.try(dir, kind, "--port", port); err != nil {
				t.Errorf("%s: %v\n%s", kind, err, out)
			}
		})
	}
	wg.Wait()
	if s := c.status(); s.Status.Pads != 4 {
		t.Errorf("%+v", s)
	}
	// One that came too late mustn't take over once the first has stopped
	c.run("", "stop")
	time.Sleep(500 * time.Millisecond)
	if c.status().Running {
		t.Error("it came back after it was stopped")
	}
}

func TestStopAliases(t *testing.T) {
	t.Parallel()
	c := one(t)
	for _, name := range []string{"stop", "kill", "close", "quit", "end"} {
		if out := c.run("", name); !strings.Contains(out, "isn't running") {
			t.Errorf("%s: %s", name, out)
		}
	}
}

func TestPortTaken(t *testing.T) {
	t.Parallel()
	c := one(t)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	taken := ln.Addr().(*net.TCPAddr).Port
	if out := c.run(t.TempDir(), "--port", fmt.Sprint(taken)); !strings.Contains(out, "is taken") {
		t.Errorf("%s", out)
	}
	if s := c.status(); s.Status.Port == taken || s.Status.Port == 0 {
		t.Errorf("%+v", s)
	}
}

func TestWrongUse(t *testing.T) {
	t.Parallel()
	c := one(t)
	for _, args := range [][]string{{"ruby"}, {"php", "js"}, {"-C", filepath.Join(c.home, "nope")}, {"stop", "x"}} {
		if out, err := c.try("", args...); err == nil {
			t.Errorf("%v was accepted: %s", args, out)
		}
	}
	if c.status().Running {
		t.Error("a mistake started it")
	}
}

func TestDoctor(t *testing.T) {
	t.Parallel()
	out := one(t).run(t.TempDir(), "doctor")
	for _, name := range []string{"Node.js", "PHP", "Python", "Dart", "Go"} {
		if !strings.Contains(out, name) {
			t.Errorf("%s is missing: %s", name, out)
		}
	}
}

func TestAppOnlyOnMacs(t *testing.T) {
	t.Parallel()
	c := one(t)
	if runtime.GOOS != "darwin" {
		if out, err := c.try("", "app"); err == nil || !strings.Contains(out, "only for Macs") {
			t.Errorf("%v %s", err, out)
		}
	}
	if out := c.run("", "status"); strings.Contains(out, "Make the app?") {
		t.Errorf("a script was asked: %s", out)
	}
}
