//go:build !linux && !darwin

package httpapi

import "net/netip"

// peersKnown is an error where git-board does not know how to ask.
func peersKnown() error { return errOtherSystem }

func peerOf(_, _ netip.AddrPort) (peer, error) { return peer{}, errOtherSystem }

func established(int) bool { return false }
