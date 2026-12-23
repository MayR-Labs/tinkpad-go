//go:build !windows

package runner

import (
	"os/exec"
	"syscall"
	"time"
)

// group puts the program in a process group, so what it starts can be stopped
// with it
func group(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

// kill asks the group to end, then makes it
func kill(c *exec.Cmd, ended <-chan struct{}) {
	_ = syscall.Kill(-c.Process.Pid, syscall.SIGTERM)
	select {
	case <-ended:
	case <-time.After(700 * time.Millisecond):
	}
	_ = syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
}

// sweep ends what a finished program left behind. Its group keeps the number
// for as long as any of them live, and no new process can take it meanwhile.
func sweep(c *exec.Cmd) { _ = syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
