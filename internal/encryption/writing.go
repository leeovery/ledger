package encryption

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/leeovery/ledger/internal/atomicfile"
	"github.com/leeovery/ledger/internal/git"
)

// writing is one run's writes to a project's files and to the index under
// some paths, with what each replaced, so a failure can put them back.
type writing struct {
	root  string
	repo  git.Repo
	index git.SavedIndex // the index under the paths the run stages, before it
	was   []was          // each file the run wrote or removed, as it was before, in order
	dirs  []string       // the folders it made, outermost first
}

// was is a file as it was before a run changed it: its text and
// permissions, or not there.
type was struct {
	path  string // from the repository's root
	there bool
	data  []byte
	perm  fs.FileMode
}

// begin is a run that writes files under root, and stages what is under
// staging, each from the repository's root: it saves the index there first.
func begin(ctx context.Context, root string, repo git.Repo, staging []string) (*writing, error) {
	saved, err := repo.SaveIndex(ctx, staging)
	if err != nil {
		return nil, err
	}
	return &writing{root: root, repo: repo, index: saved}, nil
}

// write writes f with the permissions of the file it replaces, making its
// folders first.
func (w *writing) write(f file) error {
	at := w.onDisk(f.path)
	before, err := w.before(f.path)
	if err != nil {
		return err
	}
	if err := w.makeDirs(filepath.Dir(at)); err != nil {
		return err
	}
	if err := atomicfile.Write(at, f.data, atomicfile.PermOf(at)); err != nil {
		return err
	}
	w.changed(before)
	return nil
}

// writeNew writes f as write does, refusing where a file is at its path
// already. On a filesystem that ignores case, a file whose name differs
// from it only in case is there.
func (w *writing) writeNew(f file) error {
	if _, err := os.Lstat(w.onDisk(f.path)); !errors.Is(err, fs.ErrNotExist) {
		if err == nil {
			err = fmt.Errorf("a file is there already, by that name or one differing only in case: %w", fs.ErrExist)
		}
		return err
	}
	return w.write(f)
}

// remove removes the file at path, from the repository's root. A file
// gone already is left to whoever removed it: the run never puts it back.
func (w *writing) remove(path string) error {
	before, err := w.before(path)
	if err != nil || !before.there {
		return err
	}
	_, err = w.removeAt(before)
	return err
}

// removeIfStill removes the file at path, from the repository's root, only
// where its text is still judged, as read before, and reports whether it
// did. A file changed or gone since is left as it is.
func (w *writing) removeIfStill(path string, judged []byte) (bool, error) {
	before, err := w.before(path)
	if err != nil || !before.there || !bytes.Equal(before.data, judged) {
		return false, err
	}
	return w.removeAt(before)
}

// removeAt removes the file f is as it was, noting it, and reports whether
// it was there to remove.
func (w *writing) removeAt(f was) (bool, error) {
	err := os.Remove(w.onDisk(f.path))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	w.changed(f)
	return true, nil
}

// before is the file at path as it is now.
func (w *writing) before(path string) (was, error) {
	at := w.onDisk(path)
	data, err := os.ReadFile(at)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return was{path: path}, nil
	case err != nil:
		return was{}, err
	}
	return was{path: path, there: true, data: data, perm: atomicfile.PermOf(at)}, nil
}

// changed notes f, as it was before the run changed it, where the run
// hadn't changed it already.
func (w *writing) changed(f was) {
	if !slices.ContainsFunc(w.was, func(o was) bool { return o.path == f.path }) {
		w.was = append(w.was, f)
	}
}

// makeDirs makes dir and each folder above it that isn't there, noting
// each.
func (w *writing) makeDirs(dir string) error {
	var missing []string
	for at := dir; ; at = filepath.Dir(at) {
		if _, err := os.Stat(at); !errors.Is(err, fs.ErrNotExist) || at == w.root {
			break
		}
		missing = append(missing, at)
	}
	slices.Reverse(missing)
	// Noted first: a MkdirAll that fails part way leaves those it made.
	w.dirs = append(w.dirs, missing...)
	if len(missing) == 0 {
		return nil
	}
	return os.MkdirAll(dir, 0o755)
}

// undo puts back what w changed: each file as it was, then the folders it
// made taken away, then the index under the paths it staged as it was.
func (w *writing) undo(ctx context.Context) error {
	var errs []error
	for _, f := range slices.Backward(w.was) {
		if err := f.restore(w.onDisk(f.path)); err != nil {
			errs = append(errs, fmt.Errorf("put %s back: %w", f.path, err))
		}
	}
	for _, dir := range slices.Backward(w.dirs) {
		_ = os.Remove(dir) // a folder holding something else stays
	}
	if err := w.repo.RestoreIndex(ctx, w.index); err != nil {
		errs = append(errs, fmt.Errorf("put the index back: %w", err))
	}
	return errors.Join(errs...)
}

// restore puts the file at at back as f was.
func (f was) restore(at string) error {
	if f.there {
		return atomicfile.Write(at, f.data, f.perm)
	}
	if err := os.Remove(at); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (w *writing) onDisk(path string) string {
	return filepath.Join(w.root, filepath.FromSlash(path))
}

// stoppedError is a command that stopped once it began to write. What it
// wrote is undone, so things are as they were, unless undoing failed too.
type stoppedError struct {
	run  command
	what string // what it couldn't do, as "stage .ledger/ encrypted"
	err  error
	fix  string // how to run it, once undone
	undo error  // why undoing what it wrote failed, if it did
}

// command is one of the package's commands, as its failures word it.
type command struct {
	name  string // as it is run: "ledger encrypt on"
	stays string // what holds once it is undone: "encryption stays off"
	half  string // what may hold where undoing failed: "encryption may be half on"
	// again is how to run it once undoing failed, from where that left it.
	again string
}

func (e *stoppedError) Error() string {
	if e.undo == nil {
		return fmt.Sprintf("can't %s, so %s: %v", e.what, e.run.stays, e.err)
	}
	return fmt.Sprintf("can't %s: %v; undoing it failed too, so %s: %v", e.what, e.err, e.run.half, e.undo)
}

func (e *stoppedError) Unwrap() []error {
	if e.undo == nil {
		return []error{e.err}
	}
	return []error{e.err, e.undo}
}

// Fix is how to run the command, once what stopped it is fixed.
func (e *stoppedError) Fix() string {
	if e.undo == nil {
		return e.fix
	}
	return e.run.again
}

// stagingFix is the fix for a run that couldn't stage.
func (c command) stagingFix() string {
	return "once git can stage, as when another git command holding the index has finished, run " + c.name + " again"
}

// retryFix is the fix for a run stopped otherwise.
func (c command) retryFix() string {
	return "once what stopped it is fixed, run " + c.name + " again"
}
