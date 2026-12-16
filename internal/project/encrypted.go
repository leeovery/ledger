package project

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/logstore"
	"github.com/leeovery/ledger/internal/settings"
)

// Opener opens what a machine's keys open of the record, read out of git or
// from disk.
type Opener interface {
	// OpenTree is t, read out of git at commit, "" for the index, with each
	// line of the record a key on the machine opens, opened; and where a
	// line of it stayed sealed, as none of them opens it, the first such.
	OpenTree(ctx context.Context, commit string, t git.Tree) (git.Tree, Lock, error)
	// OpenFile is stored, the text of the record's file at path, as it is
	// on disk, with each line a key on the machine opens, opened; and where
	// a line of it stayed sealed, the first such.
	OpenFile(ctx context.Context, path string, stored []byte) ([]byte, Lock, error)
}

// NoKeys is a machine whose keys open nothing, as where they can't be read:
// it reads every line as it is, and names the first in stored form.
var NoKeys Opener = noKeys{}

type noKeys struct{}

func (noKeys) OpenTree(_ context.Context, _ string, t git.Tree) (git.Tree, Lock, error) {
	for _, f := range t.Files() {
		data, err := t.ReadFile(f)
		if err != nil {
			return git.Tree{}, Lock{}, err
		}
		if lock := firstStored(f, data); lock.Locked() {
			return t, lock, nil
		}
	}
	return t, Lock{}, nil
}

func (noKeys) OpenFile(_ context.Context, path string, stored []byte) ([]byte, Lock, error) {
	return stored, firstStored(path, stored), nil
}

// firstStored is the first line in stored form of the file at path, whose
// text is stored; none where it holds none.
func firstStored(path string, stored []byte) Lock {
	_, left, _ := crypt.Ring{}.Opened(stored)
	return Lock{File: path, Left: left}
}

// LockedHere is how every message of a record locked on the machine begins.
const LockedHere = "the record is locked on this machine"

// Lock is where a record is locked on a machine: a line of it, in stored
// form, that no key on the machine opens. The zero Lock is none.
type Lock struct {
	File string // from the repository's root
	crypt.Left
}

// Locked reports whether l names a line: the record is locked.
func (l Lock) Locked() bool { return l.Line > 0 }

// Where names l's line and its key, so a stored line quoted in a file,
// naming a key the project never had, is found and mended by hand rather
// than taken for a lock.
func (l Lock) Where() string {
	return fmt.Sprintf("%s:%d is sealed with key %s, which no key here opens", l.File, l.Line, l.Key)
}

// Opened is t, read out of git at commit, "" for the index, as p reads it.
// Where p keeps its record encrypted, or the settings t holds say the record
// was kept encrypted at commit, as before encryption was turned off, each
// line of the record keys opens is opened, and where a line of it stayed
// sealed, it gives the first: the record is locked on this machine.
// Elsewhere it is t as git holds it, never locked, and keys are never asked.
func (p Project) Opened(ctx context.Context, keys Opener, commit string, t git.Tree) (git.Tree, Lock, error) {
	if !p.Settings.Encrypt && !EncryptedIn(t) {
		return t, Lock{}, nil
	}
	return keys.OpenTree(ctx, commit, t)
}

// EncryptedIn reports whether the settings tree holds, where it holds and
// read them, keep the record encrypted.
func EncryptedIn(tree fs.FS) bool {
	text, err := fs.ReadFile(tree, settings.File)
	if err != nil {
		return false
	}
	on, _, _ := settings.EncryptOf(text)
	return on
}

// LockOnDisk is where the record in the working tree is locked on the
// machine whose keys are keys: of the files under .ledger/, in order, the
// first line in stored form that no key opens. Only a file holding a line in
// stored form is opened, so a record plain on disk asks keys nothing. A
// project that doesn't keep its record encrypted is never locked.
func (p Project) LockOnDisk(ctx context.Context, keys Opener) (Lock, error) {
	if !p.Settings.Encrypt {
		return Lock{}, nil
	}
	tree := p.WorkingTree()
	var lock Lock
	err := fs.WalkDir(tree, Dir, func(f string, d fs.DirEntry, err error) error {
		if f == Dir && errors.Is(err, fs.ErrNotExist) {
			return fs.SkipAll
		}
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		data, err := fs.ReadFile(tree, f)
		if err != nil || !crypt.Sealed(data) {
			return err
		}
		if _, lock, err = keys.OpenFile(ctx, f, data); err == nil && lock.Locked() {
			return fs.SkipAll
		}
		return err
	})
	return lock, err
}

// LogLock is where the log on disk is locked on the machine whose keys are
// keys: its first line in stored form that no key opens. A project that
// doesn't keep its record encrypted is never locked.
func (p Project) LogLock(ctx context.Context, keys Opener) (Lock, error) {
	if !p.Settings.Encrypt {
		return Lock{}, nil
	}
	text, err := p.Log().Read(ctx)
	if err != nil {
		return Lock{}, err
	}
	_, lock, err := keys.OpenFile(ctx, LogPath, text)
	return lock, err
}

// WithKeys is p, reading its record's log with keys, the machine's: in a
// project that keeps its record encrypted, Loader reads the log as far as
// the machine can, each line a key opens opened, up to the first that none
// does, so a record locked on the machine still reads.
func (p Project) WithKeys(keys Opener) Project {
	p.keys = keys
	return p
}

// openedLog is a log read as far as a machine's keys open it.
type openedLog struct {
	log  logstore.Store
	keys Opener
}

// Read is the log as far as the keys open it: each line a key opens,
// opened, up to the first that none does.
func (l openedLog) Read(ctx context.Context) ([]byte, error) {
	text, err := l.log.Read(ctx)
	if err != nil || !crypt.Sealed(text) {
		return text, err
	}
	opened, lock, err := l.keys.OpenFile(ctx, LogPath, text)
	if err != nil || !lock.Locked() {
		return opened, err
	}
	return linesBefore(opened, lock.Line), nil
}

// linesBefore is text's lines before line n, from 1.
func linesBefore(text []byte, n int) []byte {
	end := 0
	for line := range bytes.Lines(text) {
		if n--; n == 0 {
			break
		}
		end += len(line)
	}
	return text[:end]
}
