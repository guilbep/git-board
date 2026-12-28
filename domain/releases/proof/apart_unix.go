//go:build unix

package proof

import (
	"os/exec"
	"syscall"
)

// apart gives a program a session of its own, without the terminal: it
// can't ask for a passphrase there.
func apart(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
