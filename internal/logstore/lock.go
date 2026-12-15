package logstore

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/leeovery/ledger/internal/filelock"
)

// ErrLocked is returned, wrapped, when another writer held the lock for the
// whole of the wait.
var ErrLocked = errors.New("another ledger command is still writing the record")

// lock takes the lock file at path for this process alone, waiting up to wait
// for another to let it go, and returns how to let it go. The operating
// system lets it go if the process dies holding it.
func lock(ctx context.Context, path string, wait time.Duration) (unlock func() error, err error) {
	unlock, err = filelock.Take(ctx, path, wait)
	switch {
	case errors.Is(err, filelock.ErrHeld):
		return nil, fmt.Errorf("%w, holding %s", ErrLocked, path)
	case ctx.Err() != nil && errors.Is(err, ctx.Err()):
		return nil, err
	case err != nil:
		return nil, fmt.Errorf("take the record's lock %s: %w", path, err)
	}
	return unlock, nil
}
