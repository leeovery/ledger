// Package logstore keeps the record's log as a file: read whole, and added to
// only under a lock that every checkout of the repository shares.
package logstore

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"github.com/leeovery/ledger/internal/atomicfile"
)

// defaultWait is how long Append waits for another writer by default.
const defaultWait = 10 * time.Second

// Store is the log at Path, with its lock at Lock.
type Store struct {
	Path string
	Lock string        // a file every writer of the log locks, from reading to appending
	Wait time.Duration // how long Append waits for another writer; zero: ten seconds
	// Guard, where set, is asked under the lock, before the log is read:
	// its error stops the write, and nothing is written.
	Guard func() error
}

// Read is the log's text. A log not yet written reads as empty.
func (s Store) Read(ctx context.Context) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(s.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the record: %w", err)
	}
	return data, nil
}

// Append adds what next returns to the end of the log. It holds the lock from
// reading the log, which it hands to next, to writing it, so two writers never
// build on the same text. The log is replaced whole, so a reader never sees
// part of a line. If next fails, nothing is written.
func (s Store) Append(ctx context.Context, next func(log []byte) ([]byte, error)) error {
	return s.Rewrite(ctx, func(log []byte) ([]byte, error) {
		added, err := next(log)
		if err != nil {
			return nil, err
		}
		return append(log, added...), nil
	})
}

// Rewrite replaces the log with what next returns, given the log's text. It
// holds the lock from reading the log to writing it, so no writer builds on
// text another is replacing. The log is replaced whole, and only where its
// text changes. If next fails, nothing is written.
func (s Store) Rewrite(ctx context.Context, next func(log []byte) ([]byte, error)) error {
	return s.Hold(ctx, func() error {
		log, err := s.Read(ctx)
		if err != nil {
			return err
		}
		text, err := next(bytes.Clone(log))
		if err != nil {
			return err
		}
		if bytes.Equal(text, log) {
			return nil
		}
		if err := atomicfile.Write(s.Path, text, s.mode()); err != nil {
			return fmt.Errorf("write the record: %w", err)
		}
		return nil
	})
}

// Hold runs fn holding the lock, once the guard, if any, passes under it, so
// no other writer of the log runs while it does: for a writer that replaces
// the log together with other files.
func (s Store) Hold(ctx context.Context, fn func() error) (err error) {
	unlock, err := lock(ctx, s.Lock, cmp.Or(s.Wait, defaultWait))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, unlock()) }()
	if s.Guard != nil {
		if err := s.Guard(); err != nil {
			return err
		}
	}
	return fn()
}

// mode keeps the log's own permissions, or gives a new one the usual.
func (s Store) mode() os.FileMode {
	if info, err := os.Stat(s.Path); err == nil {
		return info.Mode().Perm()
	}
	return 0o644
}
