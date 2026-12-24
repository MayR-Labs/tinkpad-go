package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

const (
	program = "TINKPAD_PROGRAM"
	mark    = "TINKPAD_MARK"
)

// LoadShell takes over the variables of the person's shell. An app gets hardly
// any from macOS: without this, code in a pad couldn't find what Homebrew or a
// version manager installed.
func LoadShell() {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/zsh"
	}
	got := ask(shell, self())
	for _, kv := range got {
		name, value, _ := strings.Cut(kv, "=")
		_ = os.Setenv(name, value)
	}
	if len(got) == 0 { // the shell is broken, or waits for something
		path := filepath.SplitList(os.Getenv("PATH"))
		for _, dir := range []string{"/usr/local/bin", "/opt/homebrew/bin"} {
			if !slices.Contains(path, dir) && exists(dir) {
				path = append([]string{dir}, path...)
			}
		}
		_ = os.Setenv("PATH", strings.Join(path, string(os.PathListSeparator)))
	}
}

// ask starts the shell the way a terminal does, and has it run this program,
// which prints what it was given. What the shell prints itself is passed over.
func ask(shell, exe string) []string {
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	word := rand.Text()
	c := exec.CommandContext(ctx, shell, "-i", "-l", "-c", `"$`+program+`" shell-env`)
	c.Env = append(os.Environ(), program+"="+exe, mark+"="+word)
	if h, err := os.UserHomeDir(); err == nil {
		c.Dir = h
	}
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // there is no terminal for it to take
	c.WaitDelay = time.Second                          // for what it leaves in the background
	out, _ := c.Output()
	_, rest, ok := bytes.Cut(out, []byte(word))
	if !ok {
		return nil
	}
	var all []string
	if json.NewDecoder(bytes.NewReader(rest)).Decode(&all) != nil {
		return nil
	}
	return slices.DeleteFunc(all, func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return name == "" || slices.Contains([]string{program, mark, refreshed, "SHLVL", "PWD", "OLDPWD", "_"}, name)
	})
}
