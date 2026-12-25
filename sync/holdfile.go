package sync

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"
)

// holdWait is how long HoldFile waits for another process.
const holdWait = 10 * time.Second

// HoldFile takes the lock on the file at path, made when it isn't there,
// and waits while another process or goroutine holds it: up to holdWait.
// The system drops it when the process ends, however it ends.
func HoldFile(ctx context.Context, path string) (release func(), err error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	end := time.Now().Add(holdWait)
	for {
		err = tryLock(f)
		switch {
		case err == nil:
			return func() {
				unlockFile(f) // first: a process forking as it closes shares the open file, and with it the lock
				f.Close()
			}, nil
		case !errors.Is(err, errHeld):
			err = fmt.Errorf("locking %s: %w", path, err)
		case ctx.Err() != nil:
			err = ctx.Err()
		case time.Now().After(end):
			err = fmt.Errorf("another git-board holds %s: try again", path)
		default:
			time.Sleep(5 * time.Millisecond)
			continue
		}
		f.Close()
		return nil, err
	}
}
