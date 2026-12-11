// Package project finds the repository set up for Ledger that the working
// folder is in, and builds the record's reading and writing over its files.
package project

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/logstore"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// Dir is the record's folder, at the repository's root.
const Dir = ".ledger"

// lockFile is the record's lock, in the git common directory, so sessions in
// one checkout never take the same id. Each worktree has its own log, so a
// worktree's new ids can still clash with another's; renumber resolves that.
const lockFile = "ledger.lock"

// ErrNotSetUp is returned, wrapped, where the working folder is in no
// repository set up for Ledger.
var ErrNotSetUp = errors.New("this project isn't set up for Ledger")

// notSetUpError says why the project isn't set up, and what sets it up.
type notSetUpError struct {
	why string
	fix string
}

func (e *notSetUpError) Error() string { return ErrNotSetUp.Error() + ": " + e.why }

func (e *notSetUpError) Unwrap() error { return ErrNotSetUp }

// Fix is what sets the project up.
func (e *notSetUpError) Fix() string { return e.fix }

// locator finds the checkout the working folder is in.
type locator interface {
	Locate(ctx context.Context) (git.Checkout, error)
}

// Project is a repository set up for Ledger: one whose root holds
// .ledger.toml.
type Project struct {
	Root     string // the checkout's top folder
	Settings settings.Settings
	gitDir   string // the git folder every worktree shares
	rules    record.Rules
}

// Open is the project the working folder is in. Where it is in none, its
// error matches ErrNotSetUp.
func Open(ctx context.Context, repo locator) (Project, error) {
	checkout, err := repo.Locate(ctx)
	if errors.Is(err, git.ErrNoCheckout) {
		return Project{}, &notSetUpError{why: "the folder is in no git repository", fix: "git init, then ledger init"}
	}
	if err != nil {
		return Project{}, err
	}
	s, err := settings.Load(checkout.TopLevel)
	if errors.Is(err, fs.ErrNotExist) {
		return Project{}, &notSetUpError{why: fmt.Sprintf("there's no %s at %s", settings.File, checkout.TopLevel), fix: "ledger init"}
	}
	if err != nil {
		return Project{}, err
	}
	people := make([]record.Person, len(s.People))
	for i, p := range s.People {
		people[i] = record.Person(p)
	}
	rules, err := record.NewRules(record.Person(s.Owner), people)
	if err != nil {
		return Project{}, fmt.Errorf("%s: %w", settings.File, err)
	}
	return Project{Root: checkout.TopLevel, Settings: s, gitDir: checkout.CommonDir, rules: rules}, nil
}

// Rules are the rules the project's record is replayed by.
func (p Project) Rules() record.Rules { return p.rules }

// Log is the project's log, with its lock.
func (p Project) Log() logstore.Store {
	return logstore.Store{
		Path: filepath.Join(p.Root, Dir, record.LogFile),
		Lock: filepath.Join(p.gitDir, lockFile),
	}
}

// Files are the files in .ledger/ that the record names.
func (p Project) Files() Files {
	return Files{dir: filepath.Join(p.Root, Dir), frozen: p.Settings.Frozen}
}

// Adder is the project's record's writer, dating entries by now. It refuses
// where the record's format isn't the one this Ledger writes.
func (p Project) Adder(now func() time.Time) (record.Adder, error) {
	if err := writable(p.Settings.Format, record.Format); err != nil {
		return record.Adder{}, err
	}
	return record.Adder{Log: p.Log(), Files: p.Files(), Rules: p.rules, Now: now}, nil
}

// formatError is a record of a format this Ledger doesn't write.
type formatError struct {
	format int // the record's, from the settings
	writes int // this Ledger's
}

func (e *formatError) Error() string {
	age := "older"
	if e.format > e.writes {
		age = "newer"
	}
	return fmt.Sprintf("%s: the record is format %d, %s than this Ledger, which writes format %d, so it can be read but not written",
		settings.File, e.format, age, e.writes)
}

// Fix moves Ledger to a newer record's format, or an older record to Ledger's.
func (e *formatError) Fix() string {
	if e.format > e.writes {
		return "upgrade Ledger"
	}
	return "ledger migrate"
}

// writable is the problem with writing a record of format to a Ledger that
// writes the format writes, if there is one.
func writable(format, writes int) error {
	if format != writes {
		return &formatError{format: format, writes: writes}
	}
	return nil
}

// Loader reads the project's record.
func (p Project) Loader() record.Loader {
	return record.Loader{Log: p.Log(), Rules: p.rules}
}
