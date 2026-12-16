// Package setup sets a repository up for Ledger: the files ledger init
// writes, Ledger's entries in git's config and its Claude Code hooks, and
// what it leaves as it found it.
package setup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/githooks"
	"github.com/leeovery/ledger/internal/ignores"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// Report is what init did: each file and git config entry it wrote or
// left, in order, and git's hooks as they are now.
type Report struct {
	// AlreadySetUp is a repository whose root already holds .ledger.toml:
	// init wrote only what was missing of Ledger's own, as mendSetup says,
	// and Person is empty.
	AlreadySetUp bool
	// Person is the first person init listed, the machine's (D2pdsm).
	Person record.Named[record.Person]
	// Seated is whether init set the machine's person in the global git
	// config, as it held none.
	Seated bool
	Steps  []Step
	Hooks  githooks.Status // whether git's hooks check the record once init is done
}

// Step is one file or folder init wrote, or left as it was, or one of
// Ledger's entries in git's config.
type Step struct {
	// Path is a file's or folder's from the repository's root, a folder's
	// ending in /, or an entry's, as git config hook.ledger-pre-commit.
	Path   string
	Action Action
	Detail string // what a merge added, or why init left it
}

// Action is what init did with a file or an entry.
type Action int

// What init does with a file or an entry.
const (
	ActionUnknown  Action = iota
	ActionCreated         // it wasn't there
	ActionMerged          // Ledger's part added to what was there
	ActionAppended        // Ledger's part added at its end
	ActionSkipped         // left as it was
	ActionWritten         // an entry in git's config, set as Ledger writes it
)

// unhookedError is a write to git's config that failed once the record was
// set up, so Ledger's git hooks aren't.
type unhookedError struct {
	err error
}

func (e *unhookedError) Error() string {
	return "the record is set up, but Ledger's git hooks aren't: " + e.err.Error()
}

// Fix is what sets the hooks up.
func (e *unhookedError) Fix() string { return "run ledger init again" }

func (e *unhookedError) Unwrap() error { return e.err }

// refusedError is a repository init won't set up, and what to do about it.
type refusedError struct {
	why string
	fix string
}

func (e *refusedError) Error() string { return e.why }

// Fix is what lets init set the repository up.
func (e *refusedError) Fix() string { return e.fix }

// Initialiser sets up the repository the working folder is in, for a
// Ledger that writes the record's format Format, whose git hooks call the
// ledger at Binary, the first on the PATH, as the PATH gives it; "" where
// none is on it. Self is this ledger's own path: the hooks' entries are
// written only where Binary is it.
type Initialiser struct {
	Git    git.Runner
	Format int
	Binary string
	Self   string
	// NewPerson draws a new person's id, for a machine whose git config
	// names none: record.RandomPerson, or a source a test fixes.
	NewPerson func() record.Person
}

// Init sets the repository up for Ledger, its first person the machine's,
// by the id ledger.person in git's config gives, or a new one where it gives
// none, named name, or where name is "" by the first word of git's
// user.name; and sets ledger.person in the global git config where it
// holds none (D2pdsm). It refuses a linked worktree, a .ledger/ that isn't
// Ledger's, a repository where git ignores the record, a person with no name
// to give, and a git that runs no config hooks,
// and writes nothing where it refuses or fails before its writes. Where git
// holds settings the working tree doesn't, as on a branch from before
// Ledger was set up, it refuses rather than start a second record. Every
// file is planned before the first is written, then all are written
// together, so a file it can't merge into leaves nothing written; Ledger's
// entries in git's config are written after them, and a failure there says
// the record is set up and its git hooks aren't. A repository already set
// up, as a fresh clone is, is reported so, and gets only what is missing of
// Ledger's own, as mendSetup says.
func (in Initialiser) Init(ctx context.Context, name string) (Report, error) {
	proj, err := project.Locate(ctx, git.Repo{Runner: in.Git}, in.Format)
	if err != nil {
		return Report{}, err
	}
	repo := proj.Git(in.Git)
	ledger := hookLedger(in.Binary, in.Self)
	set, err := setUp(ctx, repo, proj)
	if err != nil {
		return Report{}, err
	}
	if set {
		return mendSetup(ctx, repo, proj.Root, ledger)
	}
	if err := ensureMainCheckout(ctx, repo); err != nil {
		return Report{}, err
	}
	first, err := in.firstPerson(ctx, repo, name)
	if err != nil {
		return Report{}, err
	}
	p, err := planFor(ctx, repo, proj, first, ledger)
	if err != nil {
		return Report{}, err
	}
	if err := ensureNoneIgnored(ctx, repo, p.recordPaths()); err != nil {
		return Report{}, err
	}
	if err := p.write(); err != nil {
		return Report{}, err
	}
	if err := p.writeConfig(ctx, repo); err != nil {
		return Report{}, &unhookedError{err: err}
	}
	if p.report.Seated, err = project.Seat(ctx, repo, first.ID); err != nil {
		return Report{}, err
	}
	return p.withHooks(ctx, repo)
}

// withHooks is p's report, with git's hooks as githooks reads them now.
func (p *plan) withHooks(ctx context.Context, repo git.Repo) (Report, error) {
	hooks, err := githooks.Read(ctx, repo)
	if err != nil {
		return Report{}, err
	}
	p.report.Hooks = hooks
	return p.report, nil
}

// mendSetup writes what is missing of Ledger's own in a repository already
// set up, such as a fresh clone, as a fresh init does, in two stages. First
// the record's folders git dropped as empty, then Ledger's entries in git's
// config that are missing or out of date, calling ledger: a failure there
// fails init. Then its Claude Code hooks and its section of CLAUDE.md, as
// mendClaude says: one that can't be planned or written is left, saying
// why, never failing init or undoing the first stage, so git's hooks are
// mended whatever state the Claude Code files are in. It writes nothing
// else of the record.
func mendSetup(ctx context.Context, repo git.Repo, root string, ledger binary) (Report, error) {
	p := plan{root: root, hooksCall: ledger, mending: true, report: Report{AlreadySetUp: true}}
	err := p.missingFolders()
	if err == nil {
		err = p.gitHooks(ctx, repo)
	}
	if err == nil {
		err = ensureNoneIgnored(ctx, repo, p.recordPaths())
	}
	if err == nil {
		err = p.write()
	}
	if err == nil {
		err = p.writeConfig(ctx, repo)
	}
	if err != nil {
		return Report{}, err
	}
	p.report.Steps = append(p.report.Steps, mendClaude(root)...)
	return p.withHooks(ctx, repo)
}

// setUp reports whether the repository is set up already. It refuses a
// working tree without settings where git holds them, as on a branch from
// before Ledger was set up, and then a .ledger/ with no settings beside it,
// which isn't Ledger's.
func setUp(ctx context.Context, repo git.Repo, p project.Project) (bool, error) {
	set, err := p.SetUp()
	if set || err != nil {
		return set, err
	}
	if err := project.EnsureSettingsHere(ctx, repo); err != nil {
		return false, err
	}
	_, err = os.Lstat(filepath.Join(p.Root, project.Dir))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, err
	}
	return false, &refusedError{
		why: fmt.Sprintf("%s/ is already at %s, with no %s beside it, so it isn't Ledger's, and init writes nothing over it", project.Dir, p.Root, settings.File),
		fix: fmt.Sprintf("move %s/ aside, then ledger init", project.Dir),
	}
}

// ensureNoneIgnored refuses a repository where git ignores the record's
// folder, a file of the record it doesn't track, or one of planned, the
// paths of the record init is about to write, as ignores finds them: no
// commit would hold them.
func ensureNoneIgnored(ctx context.Context, repo git.Repo, planned []string) error {
	found, err := ignores.Find(ctx, repo, planned...)
	if err != nil || len(found) == 0 {
		return err
	}
	return &refusedError{why: ignores.Why(found), fix: ignores.Fix(found) + ", then ledger init"}
}

// ensureMainCheckout refuses a linked worktree: the settings and the git
// hooks belong to the repository, so init runs where it lives.
func ensureMainCheckout(ctx context.Context, repo git.Repo) error {
	linked, err := repo.Linked(ctx)
	if err != nil {
		return err
	}
	if linked {
		return &refusedError{
			why: "this is a linked worktree, and ledger init sets up the repository from its main checkout",
			fix: "run ledger init in the repository's main checkout",
		}
	}
	return nil
}

// firstPerson is the machine's person, as ledger.person in git's config
// names them, or a new one NewPerson draws where it names none; named name,
// or else the first word of git's user.name. It refuses where neither names
// them, a name Claude goes by, and a ledger.person that isn't a person's id.
func (in Initialiser) firstPerson(ctx context.Context, repo git.Repo, name string) (record.Named[record.Person], error) {
	name, err := nameOf(ctx, repo, name)
	if err != nil {
		return record.Named[record.Person]{}, err
	}
	id, set, err := repo.Setting(ctx, project.PersonSetting)
	if err != nil || !set {
		return record.Named[record.Person]{ID: in.NewPerson(), Name: name}, err
	}
	person, err := record.ParsePersonID(id)
	if err != nil {
		return record.Named[record.Person]{}, &refusedError{
			why: fmt.Sprintf("git's config holds %s = %s, which isn't a person's id", project.PersonSetting, id),
			fix: fmt.Sprintf("take it out with git config --unset %s, where it is set, then ledger init", project.PersonSetting),
		}
	}
	return record.Named[record.Person]{ID: person, Name: name}, nil
}

// nameOf is the name given, or else the first word of git's user.name. It
// refuses where neither names one, and the name Claude goes by.
func nameOf(ctx context.Context, repo git.Repo, given string) (string, error) {
	name := strings.TrimSpace(given)
	if name == "" {
		user, _, err := repo.UserName(ctx)
		if err != nil {
			return "", err
		}
		if words := strings.Fields(user); len(words) > 0 {
			name = words[0]
		}
	}
	const fix = "ledger init --name NAME, NAME being the name of whoever is setting the project up"
	if name == "" {
		return "", &refusedError{why: "no name: --name isn't given, and git's user.name is unset", fix: fix}
	}
	if strings.EqualFold(name, string(record.Claude)) {
		return "", &refusedError{why: "a person can't be named Claude, the name Claude goes by", fix: fix}
	}
	return name, nil
}
