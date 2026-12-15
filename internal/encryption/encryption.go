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
// sets encrypt in the settings, so where any step before fails, encryption
// stays off and Enable can be run again. It commits nothing. It refuses a
// record already encrypted, a keys folder with no key, or several and none
// named, and attributes of another's, and then writes nothing.
func (e Enabler) Enable(ctx context.Context, p project.Project, on On) (Enabled, error) {
	pl, err := e.plan(p, on)
	if err != nil {
		return Enabled{}, err
	}
	machine, err := e.Machine.SetUp(ctx)
	if err != nil {
		return Enabled{}, err
	}
	if _, err := unlock.CacheIn(p.GitDir()).Add(ctx, unlock.MadeHere(pl.ring)); err != nil {
		return Enabled{}, err
	}
	if err := stage(ctx, p, p.Git(e.Git), pl.files); err != nil {
		return Enabled{}, err
	}
	if err := write(p.Root, pl.settings); err != nil {
		return Enabled{}, err
	}
	newest, _ := pl.ring.Newest()
	return Enabled{Key: newest.ID(), For: pl.key.Name(), Wrote: paths(append(pl.files, pl.settings)), Machine: machine}, nil
}

// stage writes and stages each of files in turn, then stages what git
// tracks of .ledger/ again, through the filter the attributes now name.
// Each is staged before the next is written: the filter seals with the key
// made here only once the access file is in the index, and git may clean a
// file of the record as soon as the attributes are there.
func stage(ctx context.Context, p project.Project, repo git.Repo, files []file) error {
	for _, f := range files {
		if err := write(p.Root, f); err != nil {
			return err
		}
		if err := repo.Stage(ctx, []string{f.path}); err != nil {
			return &stagingError{err: err}
		}
	}
	if err := repo.Renormalize(ctx, []string{record.Dir}); err != nil {
		return &stagingError{err: err}
	}
	return nil
}

// stagingError is git failing to stage the record encrypted, which leaves
// encryption off.
type stagingError struct {
	err error
}

func (e *stagingError) Error() string {
	return fmt.Sprintf("can't stage %s/ encrypted, so encryption stays off: %v", record.Dir, e.err)
}

func (e *stagingError) Unwrap() error { return e.err }

// Fix is how to stage it.
func (e *stagingError) Fix() string {
	return "once git can stage, as when another git command holding the index has finished, run ledger encrypt on again"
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

// write writes f with the permissions of the file it replaces, making its
// folder first.
func write(root string, f file) error {
	at := filepath.Join(root, filepath.FromSlash(f.path))
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		return err
	}
	return atomicfile.Write(at, f.data, atomicfile.PermOf(at))
}

// paths are the paths of files, in order.
func paths(files []file) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.path
	}
	return out
}
