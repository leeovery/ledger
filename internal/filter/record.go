package filter

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/record"
)

// Keyring finds the rings a file is opened and sealed with.
type Keyring interface {
	// Opening is the ring that opens what it can of stored, lines git
	// stores in commit, "" where git names none, as for a file it cleans.
	// Where finding a key fails, it gives the ring found so far with the
	// error.
	Opening(ctx context.Context, commit string, stored []byte) (crypt.Ring, error)
	// Sealing is the ring whose newest key seals new lines.
	Sealing(ctx context.Context) (crypt.Ring, error)
}

// Stored reads what git last stored of a file, for clean to keep the
// ciphertext of each line nobody changed (D102).
type Stored interface {
	// Versions are what git last stored of the file at path, the one to
	// keep lines from first: what the index holds of it, read as the index
	// is now, or during a merge what each side holds; then what HEAD holds.
	Versions(ctx context.Context, path string) ([][]byte, error)
}

// Record is the filter of an encrypted record, each line on its own: it
// seals plain lines as git stores a file, and opens those a key opens as
// git checks one out. It serves one process.
type Record struct {
	Keys   Keyring
	Stored Stored
	// Warn is told, once a process, of lines a checkout left sealed, as a
	// *LeftSealedError.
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
	if err != nil && !r.warned {
		r.warned = true
		r.Warn(&LeftSealedError{Err: err})
	}
	return ring.Open(f.Content), nil
}

// Clean is the file as git stores it, as crypt's SealWith says: each line
// the stored version holds keeps its ciphertext, so nothing changes that
// nobody changed, whichever key sealed it (D102); each other plain line is
// sealed with the newest key that may seal (D108); and a line already
// sealed stays as it is, unless a key here opens it and the stored version
// doesn't hold it, as one pasted in. With no key to seal with, a plain line
// is refused, so no plain line is ever stored (D104): the error is a
// *LockedError.
func (r *Record) Clean(ctx context.Context, f File) ([]byte, error) {
	sealing, err := r.Keys.Sealing(ctx)
	if err != nil {
		return nil, err
	}
	prior, err := r.prior(ctx, f.Path)
	if err != nil {
		return nil, err
	}
	held, err := r.Keys.Opening(ctx, "", slices.Concat(prior, f.Content))
	if err != nil {
		return nil, err
	}
	stored, err := held.SealWith(sealing, crypt.File{Plain: f.Content, Prior: prior})
	if errors.Is(err, crypt.ErrLocked) {
		u, ok := r.Keys.(unstagedKeys)
		return nil, &LockedError{Unstaged: ok && u.Unstaged()}
	}
	return stored, err
}

// prior is the stored version of the file at path, each version once, the
// one to keep lines from first: what the process last checked out of it,
// then what git last stored of it, as Stored reads it. Each version ends in
// a newline, so no two lines run together.
func (r *Record) prior(ctx context.Context, path string) ([]byte, error) {
	versions, err := r.Stored.Versions(ctx, path)
	if err != nil {
		return nil, fmt.Errorf("read what git last stored of it: %w", err)
	}
	if last, ok := r.smudged[path]; ok {
		versions = slices.Insert(versions, 0, last)
	}
	var prior []byte
	for i, v := range versions {
		if slices.ContainsFunc(versions[:i], func(w []byte) bool { return bytes.Equal(v, w) }) {
			continue
		}
		prior = append(prior, v...)
		if len(v) > 0 && !bytes.HasSuffix(v, []byte("\n")) {
			prior = append(prior, '\n')
		}
	}
	return prior, nil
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
	if e.Unstaged {
		return "stage the access file ledger encrypt on wrote first, with git add " + access.Dir + ", then add again"
	}
	return access.GetAccess
}

// fixer is an error that says how to fix it.
type fixer interface {
	error
	Fix() string
}

// LeftSealedError is a checkout that left lines sealed, as finding the keys
// to open them failed.
type LeftSealedError struct {
	Err error
}

func (e *LeftSealedError) Error() string {
	return fmt.Sprintf("lines of %s were left sealed, as finding the keys to open them failed: %v", record.Dir, e.Err)
}

func (e *LeftSealedError) Unwrap() error { return e.Err }

// Fix is the fix of why, where it has one, then how to check the lines out
// again.
func (e *LeftSealedError) Fix() string {
	// git checkout alone passes over a file left sealed: its stat matches
	// the index, and cleaning it again gives the blob the index holds. So
	// the files holding sealed lines go first, and only they, which keeps
	// what is staged and every other file's edits.
	again := "this checks them out again, opened: grep -rlE '^L1:[0-9a-f]{8}:' " + record.Dir +
		" | xargs rm -f -- && git checkout -- " + record.Dir
	if f, ok := errors.AsType[fixer](e.Err); ok {
		return f.Fix() + "; then " + again
	}
	return "once that is fixed, " + again
}
