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
	"github.com/leeovery/ledger/internal/filelock"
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
	// StillSealed are those it checked out again that came back with a line
	// a key here opens still sealed, as where the ledger git runs as the
	// filter finds no key.
	StillSealed []string
}

// ErrBusy is returned, wrapped, by Reopen where another ledger command is
// checking out again what a checkout left sealed.
var ErrBusy = errors.New("another ledger command is checking out again what a checkout left sealed")

// reopenLock is the lock Reopen takes, in the git folder every worktree
// shares. It is never the record's own, ledger.lock, which a writer holds
// while git runs the filter.
const reopenLock = "ledger.reopen.lock"

// Reopen checks out again each file of p's record holding lines a checkout
// left sealed that a key keys finds now opens. A line is left sealed where
// it is in stored form on disk and the index holds the file with that same
// line, as smudge leaves a line no key opened; a line in stored form the
// index doesn't hold was typed or pasted in, and is text. Only a file with
// no edits of the person's own is checked out again: each of its lines on
// disk is the index's, as stored or opened, so nothing is lost; any other
// is left as it is, as is one changed since it was read, and named edited.
// Each file checked out is read again, as the filter that opens it runs in
// a process of its own. Where checking out fails, an interrupt among the
// ways, each file is put back as it was. Where another command is
// reopening the record, it does nothing, and its error matches ErrBusy.
// Where no file of the record holds a line in stored form, it reads the
// files and asks git nothing.
func (r Reopener) Reopen(ctx context.Context, p project.Project, keys Keyring) (Reopened, error) {
	disk, err := storedOnDisk(p.Root)
	if err != nil || len(disk) == 0 {
		return Reopened{}, err
	}
	unlock, err := filelock.Take(ctx, filepath.Join(p.GitDir(), reopenLock), 0)
	if errors.Is(err, filelock.ErrHeld) {
		return Reopened{}, fmt.Errorf("check out again what a checkout left sealed: %w", ErrBusy)
	}
	if err != nil {
		return Reopened{}, err
	}
	defer func() { _ = unlock() }() // the lock goes with the process in any case
	repo := p.Git(r.Git)
	left, err := leftIn(ctx, repo, keys, disk)
	if err != nil {
		return Reopened{}, err
	}
	return reopen(ctx, p.Root, repo, left)
}

// leftFile is a file of the record holding lines a checkout left sealed.
type leftFile struct {
	path         string // from the repository's root
	disk, stored []byte // its text on disk, and in the index
	left         []byte // its lines left sealed
	ring         crypt.Ring
}

// leftIn are the files of disk, their text on disk by path, that hold lines
// a checkout left sealed, as the index holds them, each with the ring keys
// find for it, in order.
func leftIn(ctx context.Context, repo git.Repo, keys Keyring, disk map[string][]byte) ([]leftFile, error) {
	index, err := repo.IndexTree(ctx, []string{record.Dir}, func(path string) bool { return disk[path] != nil })
	if err != nil {
		return nil, err
	}
	var files []leftFile
	for _, path := range slices.Sorted(maps.Keys(disk)) {
		stored, err := index.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) || index.Target(path) != path {
			continue // git stores no file there, or stores a link
		}
		if err != nil {
			return nil, err
		}
		left := leftSealed(disk[path], stored)
		if len(left) == 0 {
			continue
		}
		ring, err := keys.Opening(ctx, "", stored)
		if err != nil {
			return nil, fmt.Errorf("open %s: %w", path, err)
		}
		files = append(files, leftFile{path: path, disk: disk[path], stored: stored, left: left, ring: ring})
	}
	return files, nil
}

// reopen checks out again each of files a key here opens a line left sealed
// in, but those with edits of the person's own, then reads each back, and
// says what became of every file.
func reopen(ctx context.Context, root string, repo git.Repo, files []leftFile) (Reopened, error) {
	var found Reopened
	var again []leftFile
	for _, f := range files {
		opened, sealed := opens(f.ring, f.left)
		switch {
		case opened && f.unedited():
			again = append(again, f)
		case opened:
			found.Edited = append(found.Edited, f.path)
		}
		if sealed {
			found.Locked = append(found.Locked, f.path)
		}
	}
	changed, err := checkOutAgain(ctx, root, repo, again)
	if err != nil {
		return Reopened{}, err
	}
	found.Edited = append(found.Edited, changed...)
	slices.Sort(found.Edited)
	for _, f := range again {
		if slices.Contains(changed, f.path) {
			continue
		}
		still, err := f.sealedStill(root)
		if err != nil {
			return Reopened{}, err
		}
		if still {
			found.StillSealed = append(found.StillSealed, f.path)
		} else {
			found.CheckedOut = append(found.CheckedOut, f.path)
		}
	}
	return found, nil
}

// sealedStill reports whether f, checked out again under root, came back
// holding a line left sealed that f's ring opens.
func (f leftFile) sealedStill(root string) (bool, error) {
	now, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f.path)))
	if err != nil {
		return false, err
	}
	opened, _ := opens(f.ring, leftSealed(now, f.stored))
	return opened, nil
}

// unedited reports whether f on disk is as a checkout leaves it: each line
// the index's, as stored or opened with f's ring, so checking it out again
// loses nothing of the person's.
func (f leftFile) unedited() bool {
	disk, stored := slices.Collect(bytes.Lines(f.disk)), slices.Collect(bytes.Lines(f.stored))
	if len(disk) != len(stored) {
		return false
	}
	for i, line := range disk {
		if !bytes.Equal(line, stored[i]) && !bytes.Equal(line, f.ring.Open(stored[i])) {
			return false
		}
	}
	return true
}

// pathsOf are the paths of files, in order.
func pathsOf(files []leftFile) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.path
	}
	return out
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
		if _, _, still := ring.Opened(line); still {
			sealed = true
		} else {
			opened = true
		}
	}
	return opened, sealed
}

// checkOutAgain checks each of files, in the checkout at root, out of the
// index again, removing it first, and gives the paths of those it left as
// they are, as each changed since it was judged. Where that fails, each is
// put back as it was, and the index under them too, even where it was
// interrupted.
func checkOutAgain(ctx context.Context, root string, repo git.Repo, files []leftFile) ([]string, error) {
	if len(files) == 0 {
		return nil, nil
	}
	paths := pathsOf(files)
	w, err := begin(ctx, root, repo, paths)
	if err != nil {
		return nil, err
	}
	changed, err := removeAndCheckOut(ctx, w, files)
	if err != nil {
		err = fmt.Errorf("check %s out again: %w", strings.Join(paths, ", "), err)
		if undo := w.undo(context.WithoutCancel(ctx)); undo != nil {
			return nil, errors.Join(err, fmt.Errorf("putting them back as they were failed too: %w", undo))
		}
		return nil, err
	}
	return changed, nil
}

// removeAndCheckOut removes each of files still on disk as it was judged,
// then checks those out of the index, and gives the paths of the others.
// The person may edit a file while the keys are found, and checking it out
// again would lose the edit.
func removeAndCheckOut(ctx context.Context, w *writing, files []leftFile) ([]string, error) {
	var removed, changed []string
	for _, f := range files {
		ok, err := w.removeIfStill(f.path, f.disk)
		if err != nil {
			return nil, err
		}
		if ok {
			removed = append(removed, f.path)
		} else {
			changed = append(changed, f.path)
		}
	}
	if len(removed) == 0 {
		return changed, nil
	}
	return changed, w.repo.CheckOut(ctx, removed)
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

// StillSealedError is files checked out again that came back holding lines
// a key here opens still sealed, as where the ledger git runs as the
// filter, the one filter.ledger.process names in the global git config,
// finds no key.
type StillSealedError struct {
	Paths []string // from the repository's root
}

func (e *StillSealedError) Error() string {
	return "checked out again, but the filter git runs left sealed lines a key here opens: " + strings.Join(e.Paths, ", ")
}

// Fix is how to have the filter open them.
func (e *StillSealedError) Fix() string {
	return filterFindsKeys + "; then any ledger command checks them out again"
}

// filterFindsKeys is how to have the filter git runs open what a key here
// opens.
const filterFindsKeys = "have filter.ledger.process in the global git config run a ledger that finds your keys, as this one does"

// byHand is how to check out again the files at paths, from the
// repository's root, keeping the edits of the person's own each holds.
func byHand(paths []string) string {
	files := strings.Join(paths, " ")
	return "copy your edits aside, then rm " + files + " && git checkout -- " + files + ", and make them again"
}
