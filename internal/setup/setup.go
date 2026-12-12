// Package setup sets a repository up for Ledger: the files ledger init
// writes, the git and Claude Code hooks it installs, and what it leaves as
// it found it.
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
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// Report is what init did: each file it wrote or left, in order, and what
// became of core.hooksPath.
type Report struct {
	// AlreadySetUp is a repository whose root already holds .ledger.toml:
	// init wrote nothing, and the rest of the report is empty.
	AlreadySetUp bool
	Owner        string
	Steps        []Step
	HooksPath    HooksPathChange
	HooksPathWas string // core.hooksPath before init, where it was set
	// GitHooks are the hooks git's own hooks folder holds, which setting
	// core.hooksPath would stop: in GitHooksDir, from the repository's root
	// where it is inside it.
	GitHooks    []string
	GitHooksDir string
}

// Step is one file or folder init wrote, or left as it was.
type Step struct {
	Path   string // from the repository's root; a folder's ends in /
	Action Action
	Detail string // what a merge added, or why init left the file
}

// Action is what init did with a file.
type Action int

// What init does with a file.
const (
	ActionUnknown  Action = iota
	ActionCreated         // it wasn't there
	ActionMerged          // Ledger's part added to what was there
	ActionAppended        // Ledger's part added at its end
	ActionSkipped         // left as it was
)

// HooksPathChange is what init did with core.hooksPath.
type HooksPathChange int

// What init does with core.hooksPath.
const (
	HooksPathUnknown   HooksPathChange = iota
	HooksPathSet                       // it was unset, and init set it to .githooks
	HooksPathKept                      // it was .githooks already
	HooksPathElsewhere                 // it names another folder, which init left, so Ledger's git hooks don't run
	HooksPathLeftUnset                 // it was unset, with hooks in git's own folder that setting it would stop, so init left it
)

// refusedError is a repository init won't set up, and what to do about it.
type refusedError struct {
	why string
	fix string
}

func (e *refusedError) Error() string { return e.why }

// Fix is what lets init set the repository up.
func (e *refusedError) Fix() string { return e.fix }

// Initialiser sets up the repository the working folder is in, for a
// Ledger that writes the record's format Format.
type Initialiser struct {
	Git    git.Runner
	Format int
}

// Init sets the repository up for Ledger, owned by owner, or where owner is
// "" by the first word of git's user.name. It refuses a linked worktree, a
// .ledger/ that isn't Ledger's, and a repository with no owner to name, and
// writes nothing where it refuses or fails before its writes. Every file is
// planned before the first is written, then all are written together, so a
// file it can't merge into leaves nothing written. A repository already set
// up, as a fresh clone is, is reported so, and gets only its git hooks
// turned on where they're off.
func (in Initialiser) Init(ctx context.Context, owner string) (Report, error) {
	proj, err := project.Locate(ctx, git.Repo{Runner: in.Git}, in.Format)
	if err != nil {
		return Report{}, err
	}
	repo := proj.Git(in.Git)
	set, err := setUp(proj)
	if err != nil {
		return Report{}, err
	}
	if set {
		p := plan{root: proj.Root, gitDir: proj.GitDir(), report: Report{AlreadySetUp: true}}
		if err := p.hooksPath(ctx, repo); err != nil {
			return Report{}, err
		}
		return p.report, turnHooksOn(ctx, repo, p.report)
	}
	if err := ensureMainCheckout(ctx, repo); err != nil {
		return Report{}, err
	}
	owner, err = ownerOf(ctx, repo, owner)
	if err != nil {
		return Report{}, err
	}
	p, err := planFor(ctx, repo, proj, owner)
	if err != nil {
		return Report{}, err
	}
	if err := p.write(); err != nil {
		return Report{}, err
	}
	if err := turnHooksOn(ctx, repo, p.report); err != nil {
		return Report{}, fmt.Errorf("every file is written, but %w", err)
	}
	return p.report, nil
}

// turnHooksOn sets core.hooksPath to .githooks, where the report says to.
func turnHooksOn(ctx context.Context, repo git.Repo, r Report) error {
	if r.HooksPath != HooksPathSet {
		return nil
	}
	if err := repo.SetHooksPath(ctx, githooks.Dir); err != nil {
		return fmt.Errorf("core.hooksPath isn't set, so the git hooks don't run: %w", err)
	}
	return nil
}

// setUp reports whether the repository is set up already. It refuses a
// .ledger/ with no settings beside it, which isn't Ledger's.
func setUp(p project.Project) (bool, error) {
	set, err := p.SetUp()
	if set || err != nil {
		return set, err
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

// ensureMainCheckout refuses a linked worktree: the settings, the hooks and
// core.hooksPath belong to the repository, so init runs where it lives.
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

// ownerOf is the owner given, or else the first word of git's user.name. It
// refuses where neither names one, or the name can't own a record.
func ownerOf(ctx context.Context, repo git.Repo, given string) (string, error) {
	owner := strings.TrimSpace(given)
	if owner == "" {
		name, _, err := repo.UserName(ctx)
		if err != nil {
			return "", err
		}
		if words := strings.Fields(name); len(words) > 0 {
			owner = words[0]
		}
	}
	const fix = "ledger init --owner NAME, NAME being whose agreement Claude's calls wait on"
	if owner == "" {
		return "", &refusedError{why: "no owner: --owner isn't given, and git's user.name is unset", fix: fix}
	}
	if _, err := record.NewRules(record.Person(owner), nil); err != nil {
		return "", &refusedError{why: err.Error(), fix: fix}
	}
	return owner, nil
}
