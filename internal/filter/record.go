package filter

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/shellword"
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
// ciphertext of each line nobody changed (D102), and to say how to take out
// an edit it refuses.
type Stored interface {
	// Versions are what git last stored of the file at path, the one to
	// keep lines from first: what the index holds of it, read as the index
	// is now, or during a merge what each side holds; then what HEAD holds.
	Versions(ctx context.Context, path string) ([][]byte, error)
	// InIndex reports whether the index holds the file at path, for git
	// checkout -- to check out: not where a merge left it unmerged, nor
	// where only HEAD holds it.
	InIndex(ctx context.Context, path string) (bool, error)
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
	// AccessFix is how a machine with no key that seals gets access, as
	// the record's format stands.
	AccessFix project.AccessFix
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
		return nil, r.locked(ctx, f.Path)
	}
	return stored, err
}

// locked is the refusal of a plain line of the file at path. Where the index
// can't be read, the file is refused as one the index doesn't hold, so a
// failed read never hides why.
func (r *Record) locked(ctx context.Context, path string) *LockedError {
	if u, ok := r.Keys.(unstagedKeys); ok && u.Unstaged() {
		return &LockedError{Unstaged: true, AccessFix: r.AccessFix}
	}
	refused := &LockedError{AccessFix: r.AccessFix}
	if held, err := r.Stored.InIndex(ctx, path); err == nil && held {
		refused.StoredAt = path
	}
	return refused
}

// toSeal is f to seal, with what git last stored that its lines may keep
// the ciphertext of, each version once, the one to keep lines from first:
// what the process last checked out of it, then what git last stored of
// it, as Stored reads it; or where git stores nothing of it, what it stored
// of the files gone from the work tree. With no key on the machine, no line
// git stored opens, so nothing is read here.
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
	// StoredAt is the file's path, from the repository's root, where the
	// index holds it to check out again; else "", as in a merge conflict,
	// where git checkout -- would fail once the file is removed.
	StoredAt string
	project.AccessFix
}

func (*LockedError) Error() string {
	return "the record is locked on this machine, so no plain line can be stored"
}

// Unwrap is crypt.ErrLocked.
func (*LockedError) Unwrap() error { return crypt.ErrLocked }

// Fix is how the machine gets a key that seals: for the person who made
// it, by staging its access file in a git command of its own, as the
// filter reads the index once a command. For anyone else, an edit of a file
// the index holds comes out first: from git 2.98, git status cleans an
// edited file too, so fails until it does, and a git pull can fail, even
// the one that brings the access.
func (e *LockedError) Fix() string {
	if e.Unstaged {
		return "stage the access file ledger encrypt on wrote first, with git add " + access.Dir + ", then add again"
	}
	if e.StoredAt != "" {
		return CheckOutByHand(e.StoredAt) + ", so git works here again, and make them again once the record opens on this machine; " + e.AccessFix.Fix()
	}
	return e.AccessFix.Fix()
}

// CheckOutByHand is how a person checks out again the files at paths, from
// the repository's root, keeping a copy of their own edits to each.
func CheckOutByHand(paths ...string) string {
	quoted := make([]string, len(paths))
	for i, p := range paths {
		quoted[i] = shellword.Quote(p)
	}
	files := strings.Join(quoted, " ")
	return "copy your edits aside, then rm " + files + " && git checkout -- " + files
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
