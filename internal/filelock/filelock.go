// Package filelock takes a lock file for one process at a time, as the
// operating system's flock holds it, so a process that dies holding it lets
// it go.
package filelock

import (
	"context"
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
)

// ErrHeld is returned, wrapped, when another held the lock for the whole of
// the wait.
var ErrHeld = errors.New("another process held the lock")

// pollEvery is how often a process waiting on the lock tries it again.
const pollEvery = 10 * time.Millisecond

// Take takes the lock file at path, made where there is none, for this
// process alone, waiting up to wait for another to let it go, and returns
// how to let it go. Where the wait runs out, its error matches ErrHeld;
// where ctx ends first, it is ctx's.
func Take(ctx context.Context, path string, wait time.Duration) (unlock func() error, err error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	fd := int(f.Fd())
	waited, stop := context.WithTimeout(ctx, wait)
	defer stop()
	for {
		err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() error { return errors.Join(syscall.Flock(fd, syscall.LOCK_UN), f.Close()) }, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			return nil, errors.Join(fmt.Errorf("flock %s: %w", path, err), f.Close())
		}
		select {
		case <-waited.Done():
			return nil, errors.Join(gaveUp(ctx), f.Close())
		case <-time.After(pollEvery):
		}
	}
}

// gaveUp is why the wait ended: the caller's context, or the lock held too
// long.
func gaveUp(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return ErrHeld
}
