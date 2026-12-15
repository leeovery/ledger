// Package encryption turns encryption on for a project's record: its
// project key, the access file locking it for the person, the attributes
// that send the record through Ledger's filter, and the setting.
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
	"strings"
	"time"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/atomicfile"
	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/filter"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/keys"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
	"github.com/leeovery/ledger/internal/setup"
	"github.com/leeovery/ledger/internal/unlock"
)

// Enabler turns encryption on for a project's record, locked for a key in
// the person's keys folder, Keys, and sets the machine up for it.
type Enabler struct {
	Git     git.Runner
	Keys    keys.Folder
	Machine setup.Machine
	Now     func() time.Time
}

// On is what turning encryption on takes: the keys the machine holds, as
// read from the keys folder, and the name of the one to lock the project
// key for, "" for the only one.
type On struct {
	Held []keys.Key
	Key  string
}

// Enabled is what Enable did.
type Enabled struct {
	Key   crypt.KeyID // the project key it made
	For   string      // the name of the person's key it locked the project key for
	Wrote []string    // the files it wrote, from the repository's root
	// Machine is the global git config changed to run Ledger's filter.
	Machine bool
}

// refusedError is a project encryption won't be turned on for, and what to
// do about it.
type refusedError struct {
	why, fix string
}

func (e *refusedError) Error() string { return e.why }

// Fix is what lets encryption be turned on.
func (e *refusedError) Fix() string { return e.fix }

// Enable turns encryption on for p's record (D100, D101). It makes a ring of
// one new project key, locks it for the key on names, or the only key in
// the keys folder where it names none, and sets the machine up for the
// filter. It keeps the ring in the repository's cache as a key made here,
// which seals while an access file in the index locks it (D108). It writes
// and stages the access file, then the record's attributes, then stages
// .ledger/ again, so what git tracks of it is staged encrypted. Last, it
// sets encrypt in the settings. Where any step of those fails, it undoes
// what it wrote, even where it was interrupted, and takes the key it made
// out of the cache, so encryption stays off and Enable can be run again. It
// commits nothing. It refuses a record already encrypted, a keys folder
// with no key, or several and none named, and attributes of another's, and
// then writes nothing.
func (e Enabler) Enable(ctx context.Context, p project.Project, on On) (Enabled, error) {
	pl, err := e.plan(p, on)
	if err != nil {
		return Enabled{}, err
	}
	machine, err := e.Machine.SetUp(ctx)
	if err != nil {
		return Enabled{}, err
	}
	cache := unlock.CacheIn(p.GitDir())
	if _, err := cache.Add(ctx, unlock.MadeHere(pl.ring)); err != nil {
		return Enabled{}, err
	}
	w := &writing{root: p.Root, repo: p.Git(e.Git)}
	if failed := w.turnOn(ctx, pl); failed != nil {
		// An interrupt that stopped it mustn't stop the undoing too.
		undoing := context.WithoutCancel(ctx)
		failed.undo = errors.Join(w.undo(undoing), cache.Remove(undoing, ids(pl.ring)))
		return Enabled{}, failed
	}
	newest, _ := pl.ring.Newest()
	return Enabled{Key: newest.ID(), For: pl.key.Name(), Wrote: paths(append(pl.files, pl.settings)), Machine: machine}, nil
}

// writing is one run of Enable writing a project's files: what it made and
// staged, so a failure can undo it.
type writing struct {
	root   string
	repo   git.Repo
	made   []string // the files it made, from the repository's root, in order
	staged []string // those of made it staged
	dirs   []string // the folders it made, in order
	// renormalizing is whether it began to stage .ledger/ again encrypted.
	renormalizing bool
}

// turnOn writes and stages each of pl's files in turn, then stages what git
// tracks of .ledger/ again, through the filter the attributes now name, then
// turns the setting on. Each file is staged before the next is written: the
// filter seals with the key made here only once the access file is in the
// index, and git may clean a file of the record as soon as the attributes
// are there.
func (w *writing) turnOn(ctx context.Context, pl plan) *notOnError {
	for _, f := range pl.files {
		if err := w.write(f); err != nil {
			return &notOnError{what: "write " + f.path, err: err, fix: retryFix}
		}
		if err := w.repo.Stage(ctx, []string{f.path}); err != nil {
			return &notOnError{what: "stage " + f.path, err: err, fix: stagingFix}
		}
		if slices.Contains(w.made, f.path) {
			w.staged = append(w.staged, f.path)
		}
	}
	w.renormalizing = true
	if err := w.repo.Renormalize(ctx, []string{record.Dir}); err != nil {
		return &notOnError{what: "stage " + record.Dir + "/ encrypted", err: err, fix: stagingFix}
	}
	if err := w.write(pl.settings); err != nil {
		return &notOnError{what: "write " + pl.settings.path, err: err, fix: retryFix}
	}
	return nil
}

// write writes f with the permissions of the file it replaces, making its
// folder first, and notes what it made.
func (w *writing) write(f file) error {
	at := filepath.Join(w.root, filepath.FromSlash(f.path))
	if _, err := os.Stat(filepath.Dir(at)); errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			return err
		}
		w.dirs = append(w.dirs, filepath.Dir(at))
	}
	_, err := os.Lstat(at)
	there := err == nil
	if err := atomicfile.Write(at, f.data, atomicfile.PermOf(at)); err != nil {
		return err
	}
	if !there {
		w.made = append(w.made, f.path)
	}
	return nil
}

// undo undoes what w wrote: it removes the files and folders it made, and
// takes those files it staged out of the index. Where it began to stage
// .ledger/ again encrypted, under attributes it made, it stages again,
// plain, each file there the index holds sealed. A file that was there
// before, it leaves as this run wrote it.
func (w *writing) undo(ctx context.Context) error {
	var errs []error
	for _, made := range slices.Backward(w.made) {
		if err := os.Remove(filepath.Join(w.root, filepath.FromSlash(made))); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	for _, dir := range slices.Backward(w.dirs) {
		_ = os.Remove(dir) // a folder holding something else stays
	}
	errs = append(errs, w.repo.Untrack(ctx, w.staged))
	if w.renormalizing && slices.Contains(w.made, filter.AttributesFile) {
		errs = append(errs, w.restagePlain(ctx))
	}
	return errors.Join(errs...)
}

// restagePlain stages again, as they are on disk, the files under .ledger/
// the index holds sealed: git add --renormalize stages what it can of them
// before it fails, so some may be sealed though it failed.
func (w *writing) restagePlain(ctx context.Context) error {
	index, err := w.repo.IndexTree(ctx, []string{record.Dir}, func(string) bool { return true })
	if err != nil {
		return err
	}
	var sealed []string
	for _, path := range index.Files() {
		data, err := index.ReadFile(path)
		if err != nil {
			return err
		}
		// An empty ring lacks the key of every stored line.
		if len(crypt.Ring{}.Lacks(data)) > 0 {
			sealed = append(sealed, path)
		}
	}
	return w.repo.Renormalize(ctx, sealed)
}

// Fixes for a failed encrypt on, once it is undone.
const (
	stagingFix = "once git can stage, as when another git command holding the index has finished, run ledger encrypt on again"
	retryFix   = "once what stopped it is fixed, run ledger encrypt on again"
)

// notOnError is encrypt on stopped once it began to write. What it wrote is
// undone, so encryption stays off, unless undoing failed too.
type notOnError struct {
	what string // what it couldn't do, as "stage .ledger/ encrypted"
	err  error
	fix  string // how to turn encryption on, once undone
	undo error  // why undoing what it wrote failed, if it did
}

func (e *notOnError) Error() string {
	if e.undo == nil {
		return fmt.Sprintf("can't %s, so encryption stays off: %v", e.what, e.err)
	}
	return fmt.Sprintf("can't %s: %v; undoing it failed too, so encryption may be half on: %v", e.what, e.err, e.undo)
}

func (e *notOnError) Unwrap() []error {
	if e.undo == nil {
		return []error{e.err}
	}
	return []error{e.err, e.undo}
}

// Fix is how to turn encryption on. Where undoing failed, running encrypt
// on again still does it, as it writes every file afresh.
func (e *notOnError) Fix() string {
	if e.undo == nil {
		return e.fix
	}
	return "once what stopped it is fixed, run ledger encrypt on again, which writes what it needs afresh"
}

// plan is what Enable writes, decided before it writes anything.
type plan struct {
	key   keys.Key // the person's key the ring is locked for
	ring  crypt.Ring
	files []file // the access file, then the attributes, each staged once written
	// settings turn encryption on, written once the rest is staged.
	settings file
}

// plan plans turning encryption on for p's record, as on says, refusing as
// Enable says.
func (e Enabler) plan(p project.Project, on On) (plan, error) {
	text, s, err := p.CurrentSettings()
	if err != nil {
		return plan{}, err
	}
	if s.Encrypt {
		return plan{}, &refusedError{why: fmt.Sprintf("encryption is already on: %s sets encrypt = true", settings.File)}
	}
	chosen, err := e.pick(on.Held, on.Key)
	if err != nil {
		return plan{}, err
	}
	if err := ensureAttributesFree(p.Root); err != nil {
		return plan{}, err
	}
	turnedOn, err := settings.SetEncryptOn(text)
	if err != nil {
		return plan{}, err
	}
	ring, err := newRing(e.Now())
	if err != nil {
		return plan{}, err
	}
	locked, err := access.Lock(ring, chosen.Recipient())
	if err != nil {
		return plan{}, err
	}
	files := []file{
		{access.Dir + "/" + chosen.Name(), locked.Encode()},
		{filter.AttributesFile, filter.Attributes()},
	}
	return plan{key: chosen, ring: ring, files: files, settings: file{settings.File, turnedOn}}, nil
}

// pick is the key named name among held, the machine's keys, or the only
// one in the keys folder where name is "". A key given beside the folder has
// no name to give its access file, so it is never picked.
func (e Enabler) pick(held []keys.Key, name string) (keys.Key, error) {
	var named []keys.Key
	var names []string
	for _, k := range held {
		if k.Name() != "" {
			named = append(named, k)
			names = append(names, k.Name())
		}
	}
	switch {
	case len(named) == 0:
		return keys.Key{}, &refusedError{
			why: fmt.Sprintf("there's no key in the keys folder, %s, to lock the record's project key for", e.Keys),
			fix: "make one with ledger key new NAME, then ledger encrypt on",
		}
	case name == "" && len(named) > 1:
		return keys.Key{}, &refusedError{
			why: fmt.Sprintf("the keys folder holds %d keys, %s, and encrypt on locks the project key for one", len(named), strings.Join(names, ", ")),
			fix: "name it: ledger encrypt on --key NAME",
		}
	case name == "":
		return named[0], nil
	}
	for _, k := range named {
		if k.Name() == name {
			return k, nil
		}
	}
	return keys.Key{}, &refusedError{
		why: fmt.Sprintf("the keys folder holds no key named %s: it holds %s", name, strings.Join(names, ", ")),
		fix: "ledger encrypt on --key NAME, naming one of them",
	}
}

// ensureAttributesFree refuses a record whose attributes are already there,
// unless they are the filter's own.
func ensureAttributesFree(root string) error {
	there, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(filter.AttributesFile)))
	switch {
	case errors.Is(err, fs.ErrNotExist), err == nil && bytes.Equal(there, filter.Attributes()):
		return nil
	case err != nil:
		return err
	}
	return &refusedError{
		why: fmt.Sprintf("%s is already there, holding attributes of its own, and encrypt on writes the record's", filter.AttributesFile),
		fix: fmt.Sprintf("move %s aside, then ledger encrypt on", filter.AttributesFile),
	}
}

// newRing is a ring of one new project key, made at made.
func newRing(made time.Time) (crypt.Ring, error) {
	k, err := crypt.NewKey(made)
	if err != nil {
		return crypt.Ring{}, err
	}
	return crypt.NewRing(k)
}

// file is a file's text, and its path from the repository's root.
type file struct {
	path string
	data []byte
}

// ids are the ids of r's keys.
func ids(r crypt.Ring) []crypt.KeyID {
	var out []crypt.KeyID
	for _, k := range r.Keys() {
		out = append(out, k.ID())
	}
	return out
}

// paths are the paths of files, in order.
func paths(files []file) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.path
	}
	return out
}
