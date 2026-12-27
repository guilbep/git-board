//go:build !unix

package home

import "os/exec"

func apart(*exec.Cmd) {}
