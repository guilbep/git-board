package home

import (
	"sync/atomic"
	"time"
)

// A search of a word opens each board's file. They stay open for the next
// one, as a person types on: awakeFor after the last.
const awakeFor = 30 * time.Second

// awake counts the boards whose files stay open, for all the homes of the
// process.
var awake atomic.Int64

// mostAwake is how many may: a file is three with what sqlite puts beside
// it, and half of the process's limit is left for the rest.
var mostAwake = int64(min(openFiles()/6, 2000))

// restLater puts the board to rest in a while, or now when enough are
// awake. b.mu is held.
func (b *resting) restLater() {
	if !b.up {
		if awake.Add(1) > mostAwake {
			awake.Add(-1)
			b.r.Rest()
			return
		}
		b.up = true
	}
	if b.timer == nil {
		b.timer = time.AfterFunc(awakeFor, func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			if b.r != nil && time.Since(b.asked) >= awakeFor { // else a search came since: its own timer rests it
				b.r.Rest()
				b.slept()
			}
		})
	} else {
		b.timer.Reset(awakeFor)
	}
	b.asked = time.Now()
}

// slept is told once the files are closed. b.mu is held.
func (b *resting) slept() {
	if b.up {
		b.up = false
		awake.Add(-1)
	}
}
