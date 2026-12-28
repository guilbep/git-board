//go:build !unix

package proof

import "os/exec"

func apart(*exec.Cmd) {}
