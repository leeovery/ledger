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
// the keys folder where it names none, writes the record's attributes and
// sets encrypt in the settings, keeps the ring in the repository's cache as
// a key made here, which seals (D108), and sets the machine up for the
// filter. Then it stages .ledger/ again, so what git tracks of it is staged
// encrypted; it commits nothing. It refuses a record already encrypted, a
// keys folder with no key, or several and none named, and attributes of
// another's, and then writes nothing.
func (e Enabler) Enable(ctx context.Context, p project.Project, on On) (Enabled, error) {
	pl, err := e.plan(p, on)
	if err != nil {
		return Enabled{}, err
	}
	machine, err := e.Machine.SetUp(ctx)
	if err != nil {
		return Enabled{}, err
	}
	if _, err := unlock.CacheIn(p.GitDir()).Add(unlock.Seals(pl.ring)); err != nil {
		return Enabled{}, err
	}
	if err := write(p.Root, pl.files); err != nil {
		return Enabled{}, err
	}
	if err := p.Git(e.Git).Renormalize(ctx, []string{record.Dir}); err != nil {
		return Enabled{}, fmt.Errorf("stage %s/ encrypted: %w", record.Dir, err)
	}
	newest, _ := pl.ring.Newest()
	return Enabled{Key: newest.ID(), For: pl.key.Name(), Wrote: paths(pl.files), Machine: machine}, nil
}

// plan is what Enable writes, decided before it writes anything.
type plan struct {
	key   keys.Key // the person's key the ring is locked for
	ring  crypt.Ring
	files []file // in the order they are written, the settings last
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
		{settings.File, turnedOn},
	}
	return plan{key: chosen, ring: ring, files: files}, nil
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

// write writes files together, in order, with the permissions of each file
// it replaces, making the access files' folder first.
func write(root string, files []file) error {
	if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(access.Dir)), 0o755); err != nil {
		return err
	}
	writes := make([]atomicfile.File, len(files))
	for i, f := range files {
		at := filepath.Join(root, filepath.FromSlash(f.path))
		writes[i] = atomicfile.File{Path: at, Data: f.data, Perm: atomicfile.PermOf(at)}
	}
	return atomicfile.WriteAll(writes)
}

// paths are the paths of files, in order.
func paths(files []file) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.path
	}
	return out
}
