package encryption

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/filter"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// Keyring finds the ring that opens a stored file's lines.
type Keyring interface {
	// Opening is the ring that opens what it can of stored, lines git
	// stores in commit, "" where git names none. Where finding a key fails,
	// it gives the ring found so far with the error.
	Opening(ctx context.Context, commit string, stored []byte) (crypt.Ring, error)
}

// Reopener checks out again the files of an encrypted record that a
// checkout left sealed, once a key on the machine opens them, so the record
// is plain on disk with nothing to run (D100).
type Reopener struct {
	Git git.Runner
}

// Reopened is what Reopen found of the files of a record holding lines a
// checkout left sealed, each by its path from the repository's root, in
// order.
type Reopened struct {
	// CheckedOut are those it checked out again, opened.
	CheckedOut []string
	// Edited are those holding lines a key here opens that it left as they
	// are, as each has edits of the person's own, which checking it out
	// again would lose.
	Edited []string
	// Locked are those holding a line still that no key here opens.
	Locked []string
}

// Reopen checks out again each file of p's record holding lines a checkout
// left sealed that a key keys finds now opens. A line is left sealed where
// it is in stored form on disk and the index holds the file with that same
// line, as smudge leaves a line no key opened; a line in stored form the
// index doesn't hold was typed or pasted in, and is text. Only a file whose
// text on disk is what the index holds, byte for byte, is checked out
// again, so no edit is lost; one with edits of its own is left as it is.
// Where checking out fails, an interrupt among the ways, each file is put
// back as it was. Where no file of the record holds a line in stored form,
// it reads the files and asks git nothing.
func (r Reopener) Reopen(ctx context.Context, p project.Project, keys Keyring) (Reopened, error) {
	disk, err := storedOnDisk(p.Root)
	if err != nil || len(disk) == 0 {
		return Reopened{}, err
	}
	repo := p.Git(r.Git)
	index, err := repo.IndexTree(ctx, []string{record.Dir}, func(path string) bool { return disk[path] != nil })
	if err != nil {
		return Reopened{}, err
	}
	var found Reopened
	for _, path := range slices.Sorted(maps.Keys(disk)) {
		stored, err := index.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) || index.Target(path) != path {
			continue // git stores no file there, or stores a link
		}
		if err == nil {
			err = found.judge(ctx, keys, path, disk[path], stored)
		}
		if err != nil {
			return Reopened{}, err
		}
	}
	if err := checkOutAgain(ctx, p.Root, repo, found.CheckedOut); err != nil {
		return Reopened{}, err
	}
	return found, nil
}

// judge notes the file at path, its text disk on disk and stored in the
// index, where it holds lines a checkout left sealed: to check out again
// where a key keys finds opens one, unless it has edits of its own, then
// edited; and locked where one stays sealed.
func (r *Reopened) judge(ctx context.Context, keys Keyring, path string, disk, stored []byte) error {
	left := leftSealed(disk, stored)
	if len(left) == 0 {
		return nil
	}
	ring, err := keys.Opening(ctx, "", left)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	opened, sealed := opens(ring, left)
	switch {
	case opened && bytes.Equal(disk, stored):
		r.CheckedOut = append(r.CheckedOut, path)
	case opened:
		r.Edited = append(r.Edited, path)
	}
	if sealed {
		r.Locked = append(r.Locked, path)
	}
	return nil
}

// storedOnDisk is the text of each file of the record in the checkout at
// root that the filter seals and that holds a line in stored form, by its
// path from root. A link is passed over: git stores where it leads.
func storedOnDisk(root string) (map[string][]byte, error) {
	found := make(map[string][]byte)
	err := filepath.WalkDir(filepath.Join(root, record.Dir), func(at string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, at)
		if err != nil {
			return err
		}
		path := filepath.ToSlash(rel)
		if !d.Type().IsRegular() || !filter.Seals(path) {
			return nil
		}
		data, err := os.ReadFile(at)
		if errors.Is(err, fs.ErrNotExist) {
			return nil // removed since the folder was read
		}
		if err == nil && crypt.Sealed(data) {
			found[path] = data
		}
		return err
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return found, err
}

// leftSealed are the lines of disk, a file's text on disk, in stored form
// that stored, what git stores of it, holds as they are, each ending in a
// newline: lines a checkout left sealed.
func leftSealed(disk, stored []byte) []byte {
	held := make(map[string]bool)
	for line := range bytes.Lines(stored) {
		held[string(bytes.TrimSuffix(line, []byte("\n")))] = true
	}
	var left []byte
	for line := range bytes.Lines(disk) {
		text := bytes.TrimSuffix(line, []byte("\n"))
		if held[string(text)] && crypt.Sealed(text) {
			left = append(append(left, text...), '\n')
		}
	}
	return left
}

// opens reports whether ring opens a line of left, lines in stored form,
// and whether it leaves one sealed.
func opens(ring crypt.Ring, left []byte) (opened, sealed bool) {
	for line := range bytes.Lines(left) {
		if _, still := ring.Opened(line); still {
			sealed = true
		} else {
			opened = true
		}
	}
	return opened, sealed
}

// checkOutAgain removes each file at paths, from the repository's root at
// root, then checks it out of the index again. Where that fails, each is
// put back as it was, and the index under them too, even where it was
// interrupted.
func checkOutAgain(ctx context.Context, root string, repo git.Repo, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	w, err := begin(ctx, root, repo, paths)
	if err != nil {
		return err
	}
	if err := removeAndCheckOut(ctx, w, paths); err != nil {
		err = fmt.Errorf("check %s out again: %w", strings.Join(paths, ", "), err)
		if undo := w.undo(context.WithoutCancel(ctx)); undo != nil {
			return errors.Join(err, fmt.Errorf("putting them back as they were failed too: %w", undo))
		}
		return err
	}
	return nil
}

// removeAndCheckOut removes each file at paths, then checks them out of the
// index.
func removeAndCheckOut(ctx context.Context, w *writing, paths []string) error {
	for _, path := range paths {
		if err := w.remove(path); err != nil {
			return err
		}
	}
	return w.repo.CheckOut(ctx, paths)
}

// EditedError is files holding lines a checkout left sealed, which a key
// here now opens, that weren't checked out again, as each has edits of the
// person's own beside them, which checking it out again would lose.
type EditedError struct {
	Paths []string // from the repository's root
}

func (e *EditedError) Error() string {
	return "not checked out again, as each holds edits of your own beside lines a checkout left sealed that a key here now opens: " +
		strings.Join(e.Paths, ", ")
}

// Fix is how to check the files out again by hand.
func (e *EditedError) Fix() string { return byHand(e.Paths) }

// byHand is how to check out again the files at paths, from the
// repository's root, keeping the edits of the person's own each holds.
func byHand(paths []string) string {
	files := strings.Join(paths, " ")
	return "copy your edits aside, then rm " + files + " && git checkout -- " + files + ", and make them again"
}
