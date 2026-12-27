//go:build !linux

package httpapi

import "io/fs"

// peersKnown is an error where git-board does not know how to ask.
func peersKnown(fs.FS) error { return errOtherSystem }
