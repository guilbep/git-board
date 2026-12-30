//go:build linux

package tui

import (
	"fmt"
	"os"
	"os/exec"
	"testing"

	"golang.org/x/sys/unix"
)

// A command says nothing to the terminal but its own words: bubbletea asked
// it for its background, and waited 5 seconds where none answers. The command
// is this test's own program, which starts the same packages.
func TestNoCommandAsksTheTerminal(t *testing.T) {
	t.Parallel()
	ptmx, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Skip(err)
	}
	defer ptmx.Close()
	fd := int(ptmx.Fd())
	n, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal(err)
	}
	tty, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer tty.Close()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestSaysItsCI$")
	cmd.Env = []string{"TERM=xterm-256color", "HOME=" + t.TempDir(), "PATH=" + os.Getenv("PATH"), "SAYS_CI=1"}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, tty, tty
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	said := make([]byte, 4096)
	k, err := ptmx.Read(said)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(said[:k]); got != "CI=false\r\n" {
		t.Errorf("the terminal got %q", got)
	}
}

// TestSaysItsCI is the command of the test above: the environment is as it was.
func TestSaysItsCI(*testing.T) {
	if os.Getenv("SAYS_CI") != "" {
		_, set := os.LookupEnv("CI")
		fmt.Printf("CI=%t\n", set)
		os.Exit(0)
	}
}
