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

	"github.com/leeovery/ledger/internal/access"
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
const SessionsDir = Dir + "/" + record.SessionsDir

// IsSession reports whether f, a path from the repository's root, is a
// session file: sessions/<year>/<month>/<day>-<person id>.md (D2ye9r).
func IsSession(f string) bool {
	_, ok := sessionAt(f)
	return ok
}

// sessionAt is the session file at f, a path from the repository's root,
// and whether f is one.
func sessionAt(f string) (record.Session, bool) {
	rest, ok := strings.CutPrefix(f, Dir+"/")
	if !ok {
		return record.Session{}, false
	}
	return record.ParseSession(rest)
}

// SessionFile is the session file's path from the repository's root.
func SessionFile(s record.Session) string {
	return path.Join(Dir, s.Path())
}

// SessionFolder is what the session files' folder holds: the session files,
// by day, then person; and each other file under it, outside the layout,
// by its path from the repository's root, in order.
type SessionFolder struct {
	Sessions record.Sessions
	Outside  []string
}

// SessionFiles sorts files, each a path from the repository's root, in
// order, as a tree lists what git would track, into what the session files'
// folder holds. A dotfile, such as .DS_Store or an editor's swap file, is
// no file of the record, so it is passed over, as is each file outside the
// folder.
func SessionFiles(files []string) SessionFolder {
	var folder SessionFolder
	for _, f := range files {
		rest, under := strings.CutPrefix(f, SessionsDir+"/")
		if !under || dotted(rest) {
			continue
		}
		if s, ok := sessionAt(f); ok {
			folder.Sessions = append(folder.Sessions, s)
		} else {
			folder.Outside = append(folder.Outside, f)
		}
	}
	folder.Sessions = record.SortSessions(folder.Sessions)
	return folder
}

// dotted reports whether p, a path, lies in a dotfile or a dot folder.
func dotted(p string) bool {
	return slices.ContainsFunc(strings.Split(p, "/"), func(e string) bool { return strings.HasPrefix(e, ".") })
}

// WorkingSessions are what the session files' folder holds in the working
// tree, as SessionFiles sorts what git sees there: a file git ignores is
// none of it.
func (p Project) WorkingSessions(ctx context.Context, r git.Runner) (SessionFolder, error) {
	seen, err := p.SeenWorkingTree(ctx, r, []string{SessionsDir}, func(string) bool { return true })
	if err != nil {
		return SessionFolder{}, fmt.Errorf("list the session files: %w", err)
	}
	return SessionFiles(seen.Files()), nil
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
// one checkout never write the log at once. Each worktree has its own log,
// and a new id is drawn at random (D120), so one clashes with another's
// only by chance, which the check refuses and a person mends.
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

// opener finds the checkout the working folder is in, and what git holds
// of the settings.
type opener interface {
	locator
	settingsHolder
}

// settingsHolder says which commits hold a file.
type settingsHolder interface {
	Holds(ctx context.Context, rev, path string) (bool, error)
	BranchHolding(ctx context.Context, path string) (string, bool, error)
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
// up, on the branch named.
type beforeLedgerError struct {
	branch string
}

func (e beforeLedgerError) Error() string {
	return fmt.Sprintf("this branch is from before Ledger was set up: %s holds %s, and this checkout doesn't", e.branch, settings.File)
}

func (beforeLedgerError) Unwrap() error { return ErrSettingsElsewhere }

// Fix is what brings the branch up to the record.
func (e beforeLedgerError) Fix() string {
	return fmt.Sprintf("rebase onto %s, or merge it, rather than start a second record", e.branch)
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
	branch, held, err := repo.BranchHolding(ctx, settings.File)
	if err != nil {
		return err
	}
	if held {
		return beforeLedgerError{branch: branch}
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
	writes   int    // the record's format this Ledger writes
	keys     Opener // the machine's keys, which its Loader reads the log with; nil reads it as it is on disk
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

// Locate is the checkout the working folder is in, for a Ledger that writes
// the record's format writes, as a project whose settings are still to be
// read, by As, from what a check judges. Where it is in no git repository,
// its error matches ErrNotSetUp.
func Locate(ctx context.Context, repo locator, writes int) (Project, error) {
	checkout, err := repo.Locate(ctx)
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
	s, err := p.parse(text, func(name string) ([]byte, error) { return fs.ReadFile(tree, name) })
	if err != nil {
		return Project{}, false, fmt.Errorf("%s: %w", what, err)
	}
	p, err = p.withSettings(s)
	return p, err == nil, err
}

// CurrentSettings are the settings .ledger.toml holds now, read again from
// the working tree, as its text and as read, with the people and the
// contacts the people file lists. Where there is no settings file, the
// error matches fs.ErrNotExist.
func (p Project) CurrentSettings() ([]byte, settings.Settings, error) {
	text, err := os.ReadFile(filepath.Join(p.Root, settings.File))
	if err != nil {
		return nil, settings.Settings{}, fmt.Errorf("read settings: %w", err)
	}
	s, err := p.parse(text, func(name string) ([]byte, error) { return os.ReadFile(filepath.Join(p.Root, filepath.FromSlash(name))) })
	return text, s, err
}

// parse reads settings from the text of .ledger.toml, and from format 7 the
// people, the contacts and the services from the people file, as read reads it from where
// the settings are. It judges the format first, alone, and refuses one
// newer than this Ledger's before any other setting, as a newer Ledger may
// know a setting, or an entry, this one doesn't. A people file that isn't
// there lists no one.
func (p Project) parse(text []byte, read func(name string) ([]byte, error)) (settings.Settings, error) {
	if format, ok := settings.FormatOf(text); ok && format > p.writes {
		return settings.Settings{}, &NewerFormatError{Format: format, Knows: p.writes}
	}
	s, err := settings.Parse(text)
	if err != nil || s.Format < settings.PeopleFormat {
		return s, err
	}
	listed, err := read(settings.PeopleFile)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return settings.Settings{}, fmt.Errorf("read %s: %w", settings.PeopleFile, err)
	}
	who, err := settings.ParsePeople(listed)
	if err != nil {
		return settings.Settings{}, err
	}
	s.People, s.Contacts, s.Services = who.People, who.Contacts, who.Services
	return s, nil
}

// withSettings is p with the settings s, and the rules they give: from
// format 7, each of Claude's entries names whose session made it. The
// settings, the log and the built specs are no page.
func (p Project) withSettings(s settings.Settings) (Project, error) {
	for _, page := range s.Pages {
		if e := pageEntry(page); notPage(e) {
			return Project{}, fmt.Errorf("%s: pages entry %q names %s, which is no page", settings.File, page, e)
		}
	}
	p.Settings, p.rules = s, record.NewRules(record.NewPeople(s.People, s.Contacts).WithServices(s.Services))
	p.rules.WithRequired = s.Format >= settings.PeopleFormat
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

// Adder is the project's record's writer, dating entries by now, giving new
// ones ids newID draws, and naming keyboard, the machine's person, as whose
// session made Claude's. It refuses, under the log's lock, where the
// record's format isn't the one this Ledger writes.
func (p Project) Adder(r git.Runner, now func() time.Time, newID func(record.Prefix) record.ID, keyboard record.Person) record.Adder {
	files := p.Files(r)
	return record.Adder{Log: p.Writer(), Files: files, Commits: files, Rules: p.rules, Now: now, NewID: newID, Keyboard: keyboard}
}

// Writes is the record's format this Ledger writes.
func (p Project) Writes() int { return p.writes }

// GitDir is the git folder every worktree of the repository shares.
func (p Project) GitDir() string { return p.gitDir }

// NewerFormatError is a record at a format newer than this Ledger knows:
// every command refuses it, as this Ledger can't tell whether it reads it
// right.
type NewerFormatError struct {
	Format int // the record's, from the settings
	Knows  int // the newest this Ledger reads and writes
}

func (e *NewerFormatError) Error() string {
	return fmt.Sprintf("%s: the record is format %d, newer than this Ledger, which knows format %d at most and can't tell whether it reads a newer record right, so it neither reads nor writes it",
		settings.File, e.Format, e.Knows)
}

// Fix is what lets Ledger read the record.
func (e *NewerFormatError) Fix() string { return "upgrade Ledger" }

// MigrateNow is what heals a record at an older format, said by every
// command that meets one, so a session heals at its next command.
const MigrateNow = "run ledger migrate now, do the steps it prints, and commit"

// migrationSteps is how a record at an older format moves on, on a machine
// where it is locked, and how that machine then gets access.
const migrationSteps = "once they run ledger migrate, commit and push it, and you pull it, ledger join asks for access"

// migrationWaits is what heals a record at an older format on a machine
// where it is locked: that machine can't open it, so can't migrate it, and
// joining, which asks for access, waits on the migration too.
const migrationWaits = "its migration waits on someone with access: " + migrationSteps

// PeopleWait is what heals a name that isn't one of the people or the
// contacts of a record at an older format, locked on the machine: they come
// with its migration, by id.
const PeopleWait = "the people and the contacts come with the record's migration, which waits on someone with access: " + migrationSteps

// JoinWaits is what a command says of joining a record at an older format,
// locked on the machine, which ledger join refuses until it's migrated.
const JoinWaits = "ledger join waits on the record's migration, which waits on someone with access"

// olderFormatError is a record at a format older than the one this Ledger
// writes, which waits on its migration to be read or written (D6ujs8).
type olderFormatError struct {
	format int // the record's, from the settings
	writes int // this Ledger's
}

func (e *olderFormatError) Error() string {
	return settings.File + ": the record is " + olderAt(e.format, e.writes) + ", so it neither reads nor writes it until it's migrated"
}

// Fix moves the record to the format this Ledger writes, then runs the
// command again.
func (e *olderFormatError) Fix() string { return MigrateNow + ", then run this command again" }

// olderLockedError is a record at a format older than the one this Ledger
// writes, locked on this machine, which can't migrate it.
type olderLockedError struct {
	format int // the record's, from the settings
	writes int // this Ledger's
}

func (e *olderLockedError) Error() string {
	return settings.File + ": the record is " + olderAt(e.format, e.writes) + ", and locked on this machine, which can't migrate it"
}

// Fix is how the record moves on, and the machine then gets access.
func (*olderLockedError) Fix() string { return migrationWaits }

// olderAt words a format, older than the format writes, as each refusal and
// notice of an older record names it.
func olderAt(format, writes int) string {
	return fmt.Sprintf("format %d, older than this Ledger, which writes format %d", format, writes)
}

// OlderLockedNotice is what a command says beside what it read, or the
// check it passed, of a record of format, to a Ledger that writes the
// format writes, where the record is older and locked on this machine, so
// read as far as it opens; "" where it isn't older, or where format is 0,
// as no settings were read: a record's format is 1 or more.
func OlderLockedNotice(format, writes int) string {
	if !Older(format, writes) {
		return ""
	}
	return "the record is " + olderAt(format, writes) + ", and locked on this machine, so " + migrationWaits
}

// OlderHookNotice is what a check finds of a record of format, to a Ledger
// that writes the format writes, where it is older and waits on its
// migration: with nothing to run again, as the commit the check judges is
// refused; "" where it isn't older, or where format is 0.
func OlderHookNotice(format, writes int) string {
	if !Older(format, writes) {
		return ""
	}
	return "the record is " + olderAt(format, writes) + ": " + MigrateNow
}

// OlderCommitNotice is OlderHookNotice as a git hook says it, of the commit
// it refuses.
func OlderCommitNotice(format, writes int) string {
	if !Older(format, writes) {
		return ""
	}
	return "the record is " + olderAt(format, writes) + ", so the commit is refused: " + MigrateNow
}

// OlderBranchNotice is what a push of branch, whose record is at format,
// to a Ledger that writes the format writes, finds where it is older: the
// branch migrates before it is pushed; or, where fetched names the remote
// whose refs, as last fetched, say it lacks the branch's commit, fetching
// may show it holds it already. It is "" where the record isn't older, or
// where format is 0.
func OlderBranchNotice(branch, fetched string, format, writes int) string {
	if !Older(format, writes) {
		return ""
	}
	notice := "the branch " + branch + " is at " + olderAt(format, writes) + ": check it out, run ledger migrate and commit, then push it"
	if fetched != "" {
		notice += fmt.Sprintf("; or, where %s may hold it since you last fetched, run git fetch %s first", fetched, fetched)
	}
	return notice
}

// Older reports whether a record of format is older than the format writes,
// as a Ledger that writes it finds it: format 0, where no settings name
// one, is none.
func Older(format, writes int) bool { return format > 0 && format < writes }

// Older reports whether p's record, as its settings stood when the project
// was opened, is at a format older than the one this Ledger writes.
func (p Project) Older() bool { return Older(p.Settings.Format, p.writes) }

// MigratesHere reports whether a record of format, to a Ledger that writes
// the format writes, is older and open on this machine, as lock says, so
// waits on its migration here: a machine on which it is locked can't
// migrate it, so reads it as far as it opens.
func MigratesHere(format, writes int, lock Lock) bool { return Older(format, writes) && !lock.Locked() }

// WorkingFormat is the format the working tree's settings name, where p is
// located, its settings unread; 0 where they name none.
func (p Project) WorkingFormat() int {
	format, _ := FormatIn(p.WorkingTree())
	return format
}

// AccessFix is how a machine on which a record is locked gets a key that
// opens it: ledger join asks for access; but a record at an older format,
// as Older says, gets access only once someone with access migrates it, as
// join refuses it until then. The zero AccessFix is a record at the format
// its Ledger writes.
type AccessFix struct {
	Older bool
}

// Fix is how the machine gets access.
func (a AccessFix) Fix() string {
	if a.Older {
		return migrationWaits
	}
	return access.GetAccess
}

// AccessFix is how a machine on which p's record is locked gets access, as
// p's settings stood when it was opened.
func (p Project) AccessFix() AccessFix { return AccessFix{Older: p.Older()} }

// WorkingAccessFix is AccessFix where p is located, its settings unread: as
// the working tree's settings name the record's format.
func (p Project) WorkingAccessFix() AccessFix {
	return AccessFix{Older: Older(p.WorkingFormat(), p.writes)}
}

// Writable is the problem with writing the record, as its settings stood when
// the project was opened, where its format is older than the one this Ledger
// writes. A writer of the log is refused through Writer, under the lock.
func (p Project) Writable() error {
	return FormatWritable(p.Settings.Format, p.writes)
}

// Readable is the problem with reading the record, as its settings stood
// when the project was opened, where its format is older than the one this
// Ledger writes: it waits on its migration to be read, as to be written
// (D6ujs8). Where lock says the record is locked on this machine, which
// can't migrate what it can't open, it is read as far as it opens.
func (p Project) Readable(lock Lock) error {
	if lock.Locked() {
		return nil
	}
	return p.Writable()
}

// WritableHere is Writable, on a machine where lock says whether the record
// is locked: a locked record at an older format waits on someone with
// access to migrate it, as this machine can't.
func (p Project) WritableHere(lock Lock) error {
	if lock.Locked() && p.Older() {
		return &olderLockedError{format: p.Settings.Format, writes: p.writes}
	}
	return p.Writable()
}

// FormatIn is the format the settings tree holds name, and whether it
// holds settings naming one.
func FormatIn(tree fs.FS) (int, bool) {
	text, err := fs.ReadFile(tree, settings.File)
	if err != nil {
		return 0, false
	}
	return settings.FormatOf(text)
}

// FormatWritable is the problem with writing a record of format to a Ledger
// that writes the format writes, if there is one: the one guard on the
// record's writers. A newer format never gets this far, as reading the
// settings refuses it, but it is refused here too.
func FormatWritable(format, writes int) error {
	switch {
	case format > writes:
		return &NewerFormatError{Format: format, Knows: writes}
	case Older(format, writes):
		return &olderFormatError{format: format, writes: writes}
	}
	return nil
}

// Loader reads the project's record: where WithKeys gave it the machine's
// keys and the record is kept encrypted, as far as they open it.
func (p Project) Loader() record.Loader {
	if p.keys != nil && p.Settings.Encrypt {
		return record.Loader{Log: openedLog{log: p.Log(), keys: p.keys}, Rules: p.rules}
	}
	return record.Loader{Log: p.Log(), Rules: p.rules}
}
