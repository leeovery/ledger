package filter

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// Keyring finds the rings a file is opened and sealed with.
type Keyring interface {
	// Opening is the ring that opens what it can of stored, lines git
	// stores in commit, "" where git names none, as for a file it cleans.
	// Where finding a key fails, it gives the ring found with the error.
	Opening(ctx context.Context, commit string, stored []byte) (crypt.Ring, error)
	// Sealing is the ring whose newest key seals new lines.
	Sealing(ctx context.Context) (crypt.Ring, error)
	// HoldsKeys reports whether the machine holds a key at all.
	HoldsKeys() (bool, error)
}

// Stored reads what git last stored of a file, for clean to keep the
// ciphertext of each line nobody changed (D102).
type Stored interface {
	// Versions are what git last stored of the file at path, the one to
	// keep lines from first: what the index holds of it, read as the index
	// is now, or during a merge what each side holds; then what HEAD holds.
	Versions(ctx context.Context, path string) ([][]byte, error)
	// Gone are what git last stored of each file of the record gone from
	// the work tree, as a file moved with plain mv leaves it.
	Gone(ctx context.Context) ([][]byte, error)
}

// Record is the filter of an encrypted record, each line on its own: it
// seals plain lines as git stores a file, and opens those a key opens as
// git checks one out. It serves one process.
type Record struct {
	Keys   Keyring
	Stored Stored
	// Older is whether the record is at a format older than this Ledger
	// writes, which a machine it is locked on can't migrate, nor join until
	// it is.
	Older bool
	// Warn is told, once a process, that finding the keys failed: of lines
	// a checkout left sealed, as a *LeftSealedError, or of lines a clean
	// couldn't open, as an *UnopenedError.
	Warn func(error)
	// warned is whether Warn has been told.
	warned bool
	// smudged is what the process last checked out of each file, as git
	// stores it, by path: git may clean the file again before it has
	// written the index.
	smudged map[string][]byte
}

// Smudge is the file as it is checked out: each line a key on the machine
// opens, opened, and every other line as it is, so a clone with no key
// still checks out (D104). It never fails: where finding a key fails, it
// opens what the keys found so far open, and warns, so a checkout is never
// stopped by the record.
func (r *Record) Smudge(ctx context.Context, f File) ([]byte, error) {
	if r.smudged == nil {
		r.smudged = make(map[string][]byte)
	}
	r.smudged[f.Path] = f.Content
	ring, err := r.Keys.Opening(ctx, f.Treeish, f.Content)
	if err != nil {
		r.warn(&LeftSealedError{Err: err})
	}
	return ring.Open(f.Content), nil
}

// warn tells Warn of err, the first time finding the keys fails.
func (r *Record) warn(err error) {
	if !r.warned {
		r.warned = true
		r.Warn(err)
	}
}

// Clean is the file as git stores it, as crypt's SealWith says: each line
// git last stored keeps its ciphertext, so nothing changes that nobody
// changed, whichever key sealed it (D102), and a file moved with plain mv
// keeps the ciphertext git holds where it was; each other plain line is
// sealed with the newest key that may seal (D108); and a line already
// sealed stays as it is, unless a key here opens it and git doesn't hold
// it, as one pasted in. With no key to seal with, a plain line is refused,
// so no plain line is ever stored (D104): the error is a *LockedError.
// Where finding the keys that open what git stored fails, it seals with
// those found, and warns.
func (r *Record) Clean(ctx context.Context, f File) ([]byte, error) {
	sealing, err := r.Keys.Sealing(ctx)
	if err != nil {
		return nil, err
	}
	file, err := r.toSeal(ctx, f)
	if err != nil {
		return nil, err
	}
	held, err := r.Keys.Opening(ctx, "", bytes.Join(slices.Concat(file.Prior, file.Moved, [][]byte{file.Plain}), []byte("\n")))
	if err != nil {
		r.warn(&UnopenedError{Err: err})
	}
	stored, err := held.SealWith(sealing, file)
	if errors.Is(err, crypt.ErrLocked) {
		u, ok := r.Keys.(unstagedKeys)
		return nil, &LockedError{Unstaged: ok && u.Unstaged(), Older: r.Older}
	}
	return stored, err
}

// toSeal is f to seal, with what git last stored that its lines may keep
// the ciphertext of, each version once, the one to keep lines from first:
// what the process last checked out of it, then what git last stored of
// it, as Stored reads it; or where git stores nothing of it, what it stored
// of the files gone from the work tree. With no key on the machine, no line
// git stored opens, so nothing is read.
func (r *Record) toSeal(ctx context.Context, f File) (crypt.File, error) {
	file := crypt.File{Plain: f.Content}
	holds, err := r.Keys.HoldsKeys()
	if err != nil || !holds {
		return file, err
	}
	versions, err := r.Stored.Versions(ctx, f.Path)
	if err != nil {
		return file, fmt.Errorf("read what git last stored of it: %w", err)
	}
	if last, ok := r.smudged[f.Path]; ok {
		versions = slices.Insert(versions, 0, last)
	}
	for i, v := range versions {
		if !slices.ContainsFunc(versions[:i], func(w []byte) bool { return bytes.Equal(v, w) }) {
			file.Prior = append(file.Prior, v)
		}
	}
	if len(file.Prior) == 0 {
		if file.Moved, err = r.Stored.Gone(ctx); err != nil {
			return file, fmt.Errorf("read what git last stored of files gone from the work tree: %w", err)
		}
	}
	return file, nil
}

// unstagedKeys is a Keyring that knows when a key made on the machine
// seals nothing only because no access file in the index locks it yet.
type unstagedKeys interface {
	Unstaged() bool
}

// LockedError is a plain line to store where no key on the machine may seal
// it: the record is locked here.
type LockedError struct {
	// Unstaged is a key made on the machine that would seal, once the
	// access file locking it is staged.
	Unstaged bool
	// Older is whether the record is at an older format, which the machine
	// gets access to only once someone with access migrates it.
	Older bool
}

func (*LockedError) Error() string {
	return "the record is locked on this machine, so no plain line can be stored"
}

// Unwrap is crypt.ErrLocked.
func (*LockedError) Unwrap() error { return crypt.ErrLocked }

// Fix is how the machine gets a key that seals: for the person who made
// it, by staging its access file in a git command of its own, as the
// filter reads the index once a command.
func (e *LockedError) Fix() string {
	switch {
	case e.Unstaged:
		return "stage the access file ledger encrypt on wrote first, with git add " + access.Dir + ", then add again"
	case e.Older:
		return project.MigrationWaits
	}
	return access.GetAccess
}

// fixer is an error that says how to fix it.
type fixer interface {
	error
	Fix() string
}

// UnopenedError is a clean that carried on though finding the keys that
// open what git stored failed: a line under a key not found can't keep its
// ciphertext, and is sealed again.
type UnopenedError struct {
	Err error
}

func (e *UnopenedError) Error() string {
	return fmt.Sprintf("lines of %s under a key that wasn't found may be sealed again, as finding the keys to open them failed: %v", record.Dir, e.Err)
}

func (e *UnopenedError) Unwrap() error { return e.Err }

// LeftSealedError is a checkout that left lines sealed, as finding the keys
// to open them failed.
type LeftSealedError struct {
	Err error
}

func (e *LeftSealedError) Error() string {
	return fmt.Sprintf("lines of %s were left sealed, as finding the keys to open them failed: %v", record.Dir, e.Err)
}

func (e *LeftSealedError) Unwrap() error { return e.Err }

// Fix is the fix of why, where it has one, then that the lines are
// checked out again, opened, by the next ledger command once it is fixed.
func (e *LeftSealedError) Fix() string {
	again := "any ledger command checks them out again, opened"
	if f, ok := errors.AsType[fixer](e.Err); ok {
		return f.Fix() + "; then " + again
	}
	return "once that is fixed, " + again
}
