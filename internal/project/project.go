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
	"syscall"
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

// noWorkTreeError is a folder inside a repository's git folder, or a bare
// repository: a repository, but no working tree for Ledger to work in,
// whether the repository is set up or not. It matches ErrNotSetUp, as
// there is no project here, and git's own error, cause.
type noWorkTreeError struct {
	cause error
}

func (e *noWorkTreeError) Error() string {
	return "the folder is inside a git folder or a bare repository, which has no working tree for Ledger to work in"
}

func (e *noWorkTreeError) Unwrap() []error { return []error{ErrNotSetUp, e.cause} }

// Fix is where Ledger works.
func (e *noWorkTreeError) Fix() string { return "run it from the repository's working tree" }

// locator finds the checkout the working folder is in.
type locator interface {
	Locate(ctx context.Context) (git.Checkout, error)
}

// opener finds the checkout the working folder is in, and what git holds
// of the settings.
type opener interface {
	locator
	settingsHolder
}

// settingsHolder says which commits hold a file.
type settingsHolder interface {
	Holds(ctx context.Context, rev, path string) (bool, error)
	BranchHolding(ctx context.Context, path string) (git.Holder, bool, error)
}

// ErrSettingsElsewhere is returned, wrapped, where the working tree holds
// no .ledger.toml but git does, in HEAD or on a branch: the project is set
// up, and this checkout has lost its settings or is from before them.
var ErrSettingsElsewhere = errors.New("the settings are in git, but not in this checkout")

// settingsGoneError is a working tree whose .ledger.toml is gone, though
// HEAD holds it.
type settingsGoneError struct{}

func (settingsGoneError) Error() string {
	return fmt.Sprintf("%s is gone from the working tree, though HEAD holds it", settings.File)
}

func (settingsGoneError) Unwrap() error { return ErrSettingsElsewhere }

// Fix is what brings the settings back.
func (settingsGoneError) Fix() string { return "restore it with git restore " + settings.File }

// beforeLedgerError is a checkout of a branch from before Ledger was set
// up, on the branch named: on the default branch, toMerge, where that
// branch is still to merge into it.
type beforeLedgerError struct {
	branch  string
	toMerge bool
}

func (e beforeLedgerError) Error() string {
	return fmt.Sprintf("this branch is from before Ledger was set up: %s holds %s, and this checkout doesn't", e.branch, settings.File)
}

func (beforeLedgerError) Unwrap() error { return ErrSettingsElsewhere }

// Fix is what brings the branch up to the record.
func (e beforeLedgerError) Fix() string {
	if e.toMerge {
		return fmt.Sprintf("merge %s once it's ready, rather than start a second record", e.branch)
	}
	return fmt.Sprintf("rebase onto %s, or merge it, rather than start a second record", e.branch)
}

// SetUpOn is the branch holding the settings, where err says this checkout
// is of a branch from before Ledger was set up.
func SetUpOn(err error) (string, bool) {
	e, ok := errors.AsType[beforeLedgerError](err)
	return e.branch, ok
}

// EnsureSettingsHere refuses a working tree holding no settings where git
// holds them: HEAD, as where they were deleted, or any branch's tip, local
// or remote, as on a branch from before Ledger was set up. Its error
// matches ErrSettingsElsewhere.
func EnsureSettingsHere(ctx context.Context, repo settingsHolder) error {
	inHEAD, err := repo.Holds(ctx, "HEAD", settings.File)
	if err != nil {
		return err
	}
	if inHEAD {
		return settingsGoneError{}
	}
	holder, held, err := repo.BranchHolding(ctx, settings.File)
	if err != nil {
		return err
	}
	if held {
		return beforeLedgerError{branch: holder.Branch, toMerge: holder.ToMerge}
	}
	return nil
}

// Project is a repository set up for Ledger: one whose root holds
// .ledger.toml.
type Project struct {
	Root     string // the checkout's top folder
	Settings settings.Settings
	gitDir   string // the git folder every worktree shares
	rules    record.Rules
	writes   int // the record's format this Ledger writes
}

// Open is the project the working folder is in, for a Ledger that writes
// the record's format writes. Where it is in none, its error matches
// ErrNotSetUp, but where git holds the settings the working tree doesn't,
// ErrSettingsElsewhere.
func Open(ctx context.Context, repo opener, writes int) (Project, error) {
	p, err := Locate(ctx, repo, writes)
	if err != nil {
		return Project{}, err
	}
	set, err := p.SetUp()
	if err != nil {
		return Project{}, err
	}
	if !set {
		if err := EnsureSettingsHere(ctx, repo); err != nil {
			return Project{}, err
		}
		return Project{}, &notSetUpError{why: fmt.Sprintf("there's no %s at %s", settings.File, p.Root), fix: "ledger setup"}
	}
	_, s, err := p.CurrentSettings()
	if err != nil {
		return Project{}, err
	}
	return p.withSettings(s)
}

// SetUp reports whether the repository is set up for Ledger: its root holds
// .ledger.toml, a file or a link to one, that Ledger may read. A link that
// leads nowhere is no settings; anything else there, or a path it can't
// follow or read, is refused, and any other fault in reading it returned
// as it is.
func (p Project) SetUp() (bool, error) {
	path := filepath.Join(p.Root, settings.File)
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, p.settingsFault(err)
	case !info.Mode().IsRegular():
		return false, &settingsFileError{root: p.Root, why: "isn't a file"}
	}
	f, err := os.Open(path)
	if err != nil {
		return false, p.settingsFault(err)
	}
	return true, f.Close()
}

// settingsFault is a fault in reading .ledger.toml: refused where the path
// can't be followed or read, else returned as it is.
func (p Project) settingsFault(err error) error {
	if pathFaulty(err) {
		return &settingsFileError{root: p.Root, why: "can't be read: " + pathFault(err), err: err}
	}
	return err
}

// settingsFileError is a .ledger.toml Ledger can't read as a file: a
// folder, a link that leads round to itself, or one it may not read.
type settingsFileError struct {
	root string
	why  string
	err  error // the fault in reading it, where there is one
}

func (e *settingsFileError) Unwrap() error { return e.err }

func (e *settingsFileError) Error() string {
	return fmt.Sprintf("%s at %s %s, so Ledger can't read its settings", settings.File, e.root, e.why)
}

// Fix is what lets Ledger read the settings.
func (e *settingsFileError) Fix() string {
	return fmt.Sprintf("mend or move %s, then ledger setup again", settings.File)
}

// pathFaulty reports whether err is a fault in a path the person can mend:
// one Ledger may not read, a link that leads round to itself, or a path
// through a file.
func pathFaulty(err error) bool {
	return errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.ELOOP) || errors.Is(err, syscall.ENOTDIR)
}

// pathFault is what went wrong with a path, as the system says it, without
// the path, which the message gives already.
func pathFault(err error) string {
	if e, ok := errors.AsType[*fs.PathError](err); ok {
		return e.Err.Error()
	}
	return err.Error()
}

// Locate is the checkout the working folder is in, for a Ledger that writes
// the record's format writes, as a project whose settings are still to be
// read, by As, from what a check judges. Where it is in no git repository,
// its error matches ErrNotSetUp; inside a git folder or a bare repository,
// git.ErrNoWorkTree too.
func Locate(ctx context.Context, repo locator, writes int) (Project, error) {
	checkout, err := repo.Locate(ctx)
	if errors.Is(err, git.ErrNoWorkTree) {
		return Project{}, &noWorkTreeError{cause: err}
	}
	if errors.Is(err, git.ErrNoCheckout) {
		return Project{}, &notSetUpError{why: "the folder is in no git repository", fix: "git init, then ledger setup"}
	}
	if err != nil {
		return Project{}, err
	}
	return Project{Root: checkout.TopLevel, gitDir: checkout.CommonDir, writes: writes}, nil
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
	s, err := p.parse(text)
	if err != nil {
		return Project{}, false, fmt.Errorf("%s: %w", what, err)
	}
	p, err = p.withSettings(s)
	return p, err == nil, err
}

// CurrentSettings are the settings .ledger.toml holds now, read again from
// the working tree, as its text and as read. Where there is no settings
// file, the error matches fs.ErrNotExist; where Ledger may not read it, or
// can't follow the path to it, it is refused, saying what to do.
func (p Project) CurrentSettings() ([]byte, settings.Settings, error) {
	text, err := os.ReadFile(filepath.Join(p.Root, settings.File))
	if pathFaulty(err) {
		return nil, settings.Settings{}, p.settingsFault(err)
	}
	if err != nil {
		return nil, settings.Settings{}, fmt.Errorf("read settings: %w", err)
	}
	s, err := p.parse(text)
	return text, s, err
}

// parse reads settings from the text of .ledger.toml. It judges the format
// first, alone, and refuses one newer than this Ledger's before any other
// setting, as a newer Ledger may know a setting, or an entry, this one
// doesn't.
func (p Project) parse(text []byte) (settings.Settings, error) {
	if format, ok := settings.FormatOf(text); ok && format > p.writes {
		return settings.Settings{}, &NewerFormatError{Format: format, Knows: p.writes, Owner: settings.OwnerOf(text)}
	}
	return settings.Parse(text)
}

// withSettings is p with the settings s, and the rules they give. The
// settings and the log are no page.
func (p Project) withSettings(s settings.Settings) (Project, error) {
	for _, page := range s.Pages {
		if e := pageEntry(page); notPage(e) {
			return Project{}, fmt.Errorf("%s: pages entry %q names %s, which is no page", settings.File, page, e)
		}
	}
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

// Writer is the project's log, with its lock, for a writer of the record:
// under the lock, it reads .ledger.toml again, and refuses a format other
// than the one this Ledger writes.
func (p Project) Writer() logstore.Store {
	log := p.Log()
	log.Guard = func() error {
		_, s, err := p.CurrentSettings()
		if err != nil {
			return err
		}
		return FormatWritable(s.Format, p.writes)
	}
	return log
}

// Log is the project's log, with its lock: to read, and for migrate, which
// moves the format on. Every other writer takes Writer.
func (p Project) Log() logstore.Store {
	return logstore.Store{
		Path: filepath.Join(p.Root, Dir, record.LogFile),
		Lock: filepath.Join(p.gitDir, lockFile),
	}
}

// Files are the files that the record names. It reads only inside the
// checkout, a link that leads out included.
func (p Project) Files(r git.Runner) Files {
	return NewFiles(p.WorkingTree(), p.Settings, p.WorkingHoldings(r, nil))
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

// Adder is the project's record's writer, dating entries by now. It refuses,
// under the log's lock, where the record's format isn't the one this Ledger
// writes.
func (p Project) Adder(r git.Runner, now func() time.Time) record.Adder {
	return record.Adder{Log: p.Writer(), Files: p.Files(r), Rules: p.rules, Now: now}
}

// Writes is the record's format this Ledger writes.
func (p Project) Writes() int { return p.writes }

// NewerFormatError is a record at a format newer than this Ledger knows:
// every command refuses it, as this Ledger can't tell whether it reads it
// right.
type NewerFormatError struct {
	Format int // the record's, from the settings
	Knows  int // the newest this Ledger reads and writes
	// Owner is the owner the settings name, read alone, so what Ledger
	// teaches Claude is still worded for them; "" where they name none.
	Owner string
}

func (e *NewerFormatError) Error() string {
	return fmt.Sprintf("%s: the record is format %d, newer than this Ledger, which knows format %d at most and can't tell whether it reads a newer record right, so it neither reads nor writes it",
		settings.File, e.Format, e.Knows)
}

// Fix is what lets Ledger read the record.
func (e *NewerFormatError) Fix() string { return "upgrade Ledger" }

// olderFormatError is a record at a format older than the one this Ledger
// writes.
type olderFormatError struct {
	format int // the record's, from the settings
	writes int // this Ledger's
}

func (e *olderFormatError) Error() string {
	return fmt.Sprintf("%s: the record is format %d, older than this Ledger, which writes format %d, so it can be read but not written until it's migrated",
		settings.File, e.format, e.writes)
}

// Fix moves the record to the format this Ledger writes.
func (e *olderFormatError) Fix() string { return "ledger migrate" }

// Writable is the problem with writing the record, as its settings stood when
// the project was opened, where its format is older than the one this Ledger
// writes. Reads go on; a writer is refused through Writer, under the lock.
func (p Project) Writable() error {
	return FormatWritable(p.Settings.Format, p.writes)
}

// FormatWritable is the problem with writing a record of format to a Ledger
// that writes the format writes, if there is one: the one guard on the
// record's writers. A newer format never gets this far, as reading the
// settings refuses it, but it is refused here too.
func FormatWritable(format, writes int) error {
	switch {
	case format > writes:
		return &NewerFormatError{Format: format, Knows: writes}
	case format < writes:
		return &olderFormatError{format: format, writes: writes}
	}
	return nil
}

// Loader reads the project's record.
func (p Project) Loader() record.Loader {
	return record.Loader{Log: p.Log(), Rules: p.rules}
}
