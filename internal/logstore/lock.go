package logstore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
)

// ErrLocked is returned, wrapped, when another writer held the lock for the
// whole of the wait.
var ErrLocked = errors.New("another ledger command is still writing the record")

// pollEvery is how often a writer waiting on the lock tries it again.
const pollEvery = 10 * time.Millisecond

// lock takes the lock file at path for this process alone, waiting up to wait
// for another to let it go, and returns how to let it go. The operating
// system lets it go if the process dies holding it.
func lock(ctx context.Context, path string, wait time.Duration) (unlock func() error, err error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open the record's lock: %w", err)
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
			return nil, errors.Join(fmt.Errorf("take the record's lock %s: %w", path, err), f.Close())
		}
		select {
		case <-waited.Done():
			return nil, errors.Join(gaveUp(ctx, path), f.Close())
		case <-time.After(pollEvery):
		}
	}
}

// gaveUp is why the wait ended: the caller's context, or the lock held too
// long.
func gaveUp(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return fmt.Errorf("%w, holding %s", ErrLocked, path)
}
