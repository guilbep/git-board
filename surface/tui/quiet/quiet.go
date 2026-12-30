// Package quiet keeps bubbletea from asking the terminal its background as
// the program starts, before main, for every command: where a terminal does
// not answer (an editor's, an agent's), git board ls waited 5 seconds.
//
// bubbletea asks in its init, and not where CI is set. Go starts packages in
// the order of their import paths, each after what it imports: this one,
// which imports the standard library alone, before github.com/muesli/termenv,
// which bubbletea needs. TestNoCommandAsksTheTerminal fails if that changes.
package quiet

import "os"

var ci, had = os.LookupEnv("CI")

func init() { _ = os.Setenv("CI", "1") }

// Restore sets the environment back, once bubbletea has started.
func Restore() {
	if had {
		_ = os.Setenv("CI", ci)
	} else {
		_ = os.Unsetenv("CI")
	}
}
