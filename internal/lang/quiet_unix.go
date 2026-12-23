//go:build !windows

package lang

import "os/exec"

// Quiet keeps a program from opening a window of its own, which only Windows does
func Quiet(*exec.Cmd) {}
