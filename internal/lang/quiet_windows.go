package lang

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// Quiet keeps a program from opening a window of its own
func Quiet(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP}
}
