//go:build !unix

package home

// openFiles is how many files this process may have open.
func openFiles() int { return 4096 }
