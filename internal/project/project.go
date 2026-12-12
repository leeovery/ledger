// Package project finds the repository set up for Ledger that the working
// folder is in, and builds the record's reading and writing over its files.
package project

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/logstore"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// Dir is the record's folder, at the repository's root.
const Dir = record.Dir

// LogPath is the log's path from the repository's root.
const LogPath = record.LogPath

// SessionsDir holds the session files, from the repository's root.
const SessionsDir = Dir + "/sessions"

// IsSession reports whether f, a path from the repository's root, is a
// session file: sessions/<date>.md.
func IsSession(f string) bool {
	return path.Dir(f) == SessionsDir && path.Ext(f) == ".md"
}

// SessionFiles are the session files tree holds, a tree rooted at the
// repository's root, by path, in order.
func SessionFiles(tree fs.FS) ([]string, error) {
	entries, err := fs.ReadDir(tree, SessionsDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		if f := path.Join(SessionsDir, e.Name()); !e.IsDir() && IsSession(f) {
			files = append(files, f)
		}
	}
	return files, nil
}

// SessionFile is the day's session file, from the repository's root.
func SessionFile(d record.Date) string {
	return path.Join(SessionsDir, string(d)+".md")
}

// SessionDays are the days with a session file in tree, a tree rooted at
// the repository's root, oldest first: each session file named for its day,
// as 2026-12-11.md.
func SessionDays(tree fs.FS) ([]record.Date, error) {
	files, err := SessionFiles(tree)
	if err != nil {
		return nil, err
	}
	var days []record.Date
	for _, f := range files {
		if d, err := record.ParseDate(strings.TrimSuffix(path.Base(f), ".md")); err == nil {
			days = append(days, d)
		}
	}
	return days, nil
}

// OutsideDir are paths, from the repository's root, that lie outside .ledger/,
// cleaned, each once, in order.
func OutsideDir(paths []string) []string {
	var outside []string
	for _, f := range paths {
		f = path.Clean(f)
		if f != Dir && !strings.HasPrefix(f, Dir+"/") && !slices.Contains(outside, f) {
			outside = append(outside, f)
		}
	}
	return outside
}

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
	p, err := Locate(ctx, repo)
	if err != nil {
		return Project{}, err
	}
	set, err := p.SetUp()
	if err != nil {
		return Project{}, err
	}
	if !set {
		return Project{}, &notSetUpError{why: fmt.Sprintf("there's no %s at %s", settings.File, p.Root), fix: "ledger init"}
	}
	s, err := settings.Load(p.Root)
	if err != nil {
		return Project{}, err
	}
	return p.withSettings(s)
}

// SetUp reports whether the repository is set up for Ledger: its root holds
// .ledger.toml, a file or a link to one. A link that leads nowhere is no
// settings; anything else there is refused.
func (p Project) SetUp() (bool, error) {
	info, err := os.Stat(filepath.Join(p.Root, settings.File))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, err
	case !info.Mode().IsRegular():
		return false, fmt.Errorf("%s at %s isn't a file", settings.File, p.Root)
	}
	return true, nil
}

// GitDir is the git folder every worktree of the repository shares.
func (p Project) GitDir() string { return p.gitDir }

// Locate is the checkout the working folder is in, as a project whose
// settings are still to be read, by As, from what a check judges. Where it
// is in no git repository, its error matches ErrNotSetUp.
func Locate(ctx context.Context, repo locator) (Project, error) {
	checkout, err := repo.Locate(ctx)
	if errors.Is(err, git.ErrNoCheckout) {
		return Project{}, &notSetUpError{why: "the folder is in no git repository", fix: "git init, then ledger init"}
	}
	if err != nil {
		return Project{}, err
	}
	return Project{Root: checkout.TopLevel, gitDir: checkout.CommonDir}, nil
}

// As is the project by the settings tree holds, a tree rooted at the
// repository's root such as the index or a commit, named by what; and
// whether tree holds settings at all.
func (p Project) As(tree fs.FS, what string) (Project, bool, error) {
	text, err := fs.ReadFile(tree, settings.File)
	if errors.Is(err, fs.ErrNotExist) {
		return Project{}, false, nil
	}
	if err != nil {
		return Project{}, false, err
	}
	s, err := settings.Parse(text)
	if err != nil {
		return Project{}, false, fmt.Errorf("%s: %w", what, err)
	}
	p, err = p.withSettings(s)
	return p, err == nil, err
}

// withSettings is p with the settings s, and the rules they give.
func (p Project) withSettings(s settings.Settings) (Project, error) {
	people := make([]record.Person, len(s.People))
	for i, person := range s.People {
		people[i] = record.Person(person)
	}
	rules, err := record.NewRules(record.Person(s.Owner), people)
	if err != nil {
		return Project{}, fmt.Errorf("%s: %w", settings.File, err)
	}
	p.Settings, p.rules = s, rules
	return p, nil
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

// Files are the files in .ledger/ that the record names. It reads only
// inside .ledger/, a link that leads out included.
func (p Project) Files() Files {
	return NewFiles(folder(filepath.Join(p.Root, Dir)), p.Settings)
}

// WorkingTree is the checkout's files, from its root. It reads only inside
// the checkout, a link that leads out included.
func (p Project) WorkingTree() fs.FS {
	return folder(p.Root)
}

// Git is git run at the checkout's root, so every path it reads and prints
// is from there.
func (p Project) Git(r git.Runner) git.Repo {
	return git.Repo{Runner: r, Dir: p.Root}
}

// PlanPage is the plan, from the repository's root.
const PlanPage = Dir + "/plan.md"

// CurrentPicture are the pages every project has, by their paths from the
// repository's root: .ledger/product.md, plan.md and glossary.md.
func CurrentPicture() []string {
	return []string{Dir + "/product.md", PlanPage, Dir + "/glossary.md"}
}

// Pages are the files whose citations a check holds to the record:
// .ledger/product.md, plan.md and glossary.md, then the settings' pages, each
// once, by its path from the repository's root.
func (p Project) Pages() []string {
	pages := CurrentPicture()
	for _, page := range p.Settings.Pages {
		if page = path.Clean(page); !slices.Contains(pages, page) {
			pages = append(pages, page)
		}
	}
	return pages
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
