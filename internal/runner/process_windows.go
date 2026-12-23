package runner

import (
	"os/exec"
	"strconv"

	"github.com/MayR-Labs/tinkpad-go/internal/lang"
)

func group(c *exec.Cmd) { lang.Quiet(c) }

// kill ends the program and what it started
func kill(c *exec.Cmd, _ <-chan struct{}) {
	t := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(c.Process.Pid))
	lang.Quiet(t)
	if t.Run() != nil {
		_ = c.Process.Kill()
	}
}

// sweep does nothing: Windows can't find the children of a program that ended
func sweep(*exec.Cmd) {}
