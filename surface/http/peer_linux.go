package httpapi

import "io/fs"

// peersKnown says why this system can't tell who makes a connection, nil
// when it can.
func peersKnown(proc fs.FS) error { return peersOn(proc) }
