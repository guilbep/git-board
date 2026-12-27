//go:build unix

package home

import (
	"os/exec"
	"syscall"
)

// apart gives a program a session of its own: the Ctrl-C that stops home is
// not for it.
func apart(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
