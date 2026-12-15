package filter

import (
	"context"
	"errors"

	"github.com/leeovery/ledger/internal/crypt"
)

// Keyring finds the rings a file is opened and sealed with.
type Keyring interface {
	// Opening is the ring that opens what it can of stored, a stored file
	// git is checking out of commit, "" where git names none.
	Opening(ctx context.Context, commit string, stored []byte) (crypt.Ring, error)
	// Sealing is the ring whose newest key seals new lines.
	Sealing(ctx context.Context) (crypt.Ring, error)
}

// Record is the filter of an encrypted record, each line on its own: it
// seals plain lines as git stores a file, and opens those a key opens as
// git checks one out.
type Record struct {
	Keys Keyring
}

// Smudge is the file as it is checked out: each line a key on the machine
// opens, opened, and every other line as it is, so a clone with no key
// still checks out (D104).
func (r Record) Smudge(ctx context.Context, f File) ([]byte, error) {
	ring, err := r.Keys.Opening(ctx, f.Treeish, f.Content)
	if err != nil {
		return nil, err
	}
	return ring.Open(f.Content), nil
}

// Clean is the file as git stores it: each plain line sealed with the
// newest key that may seal, and each line already sealed as it is. With no
// key to seal with, a plain line is refused, so no plain line is ever stored
// (D104): the error is a *LockedError.
func (r Record) Clean(ctx context.Context, f File) ([]byte, error) {
	ring, err := r.Keys.Sealing(ctx)
	if err != nil {
		return nil, err
	}
	stored, err := ring.Seal(crypt.File{Plain: f.Content})
	if errors.Is(err, crypt.ErrLocked) {
		return nil, &LockedError{}
	}
	return stored, err
}

// LockedError is a plain line to store where no key on the machine may seal
// it: the record is locked here.
type LockedError struct{}

func (*LockedError) Error() string {
	return "the record is locked on this machine, so no plain line can be stored"
}

// Unwrap is crypt.ErrLocked.
func (*LockedError) Unwrap() error { return crypt.ErrLocked }

// Fix is how the machine gets a key that seals.
func (*LockedError) Fix() string {
	return "ask someone who can read the record to give your key access; ledger key list prints its public key"
}
