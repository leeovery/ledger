// Package setup sets a repository up for Ledger: the files ledger init
// writes, the git and Claude Code hooks it installs, and what it leaves as
// it found it.
package setup

import (
	"cmp"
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

// Report is what init did: each file it wrote or left, in order, and git's
// hooks as they are now, which say why it wrote none where it wrote none.
type Report struct {
	// AlreadySetUp is a repository whose root already holds .ledger.toml:
	// init wrote no file but Ledger's git hooks that were missing or out of
	// date, made only the record's folders git dropped as empty, and the
	// owner is empty.
	AlreadySetUp bool
	Owner        string
	Steps        []Step
	Hooks        githooks.Status // whether git's hooks check the record once init is done
	// Binary is the ledger Ledger's git hooks call, as the PATH gives it;
	// "" where it can't be this one.
	Binary string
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
	ActionUnknown   Action = iota
	ActionCreated          // it wasn't there
	ActionMerged           // Ledger's part added to what was there
	ActionAppended         // Ledger's part added at its end
	ActionSkipped          // left as it was
	ActionReplaced         // another's put aside for Ledger's, which runs it
	ActionRewritten        // Ledger's, written again to call the ledger on the PATH now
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
// Ledger that writes the record's format Format, whose git hooks call the
// ledger at Binary, the first on the PATH, as the PATH gives it; "" where
// none is on it. Self is this ledger's own path: the hooks are written only
// where Binary is it.
type Initialiser struct {
	Git    git.Runner
	Format int
	Binary string
	Self   string
}

// Init sets the repository up for Ledger, owned by owner, or where owner is
// "" by the first word of git's user.name. It refuses a linked worktree, a
// .ledger/ that isn't Ledger's, and a repository with no owner to name, and
// writes nothing where it refuses or fails before its writes. Where git
// holds settings the working tree doesn't, as on a branch from before
// Ledger was set up, it refuses rather than start a second record. Every
// file is planned before the first is written, then all are written
// together, so a file it can't merge into leaves nothing written. A repository already set
// up, as a fresh clone is, is reported so, and gets only its git hooks
// mended, as mendHooks says.
func (in Initialiser) Init(ctx context.Context, owner string) (Report, error) {
	p, err := in.plan(ctx, owner)
	if err != nil {
		return Report{}, err
	}
	if err := p.write(); err != nil {
		return Report{}, err
	}
	return p.written(), nil
}

// plan is every write Init makes here for owner, decided before the
// first, or why it refuses.
func (in Initialiser) plan(ctx context.Context, owner string) (plan, error) {
	proj, err := project.Locate(ctx, git.Repo{Runner: in.Git}, in.Format)
	if err != nil {
		return plan{}, err
	}
	return in.planAt(ctx, proj, owner)
}

// planAt is plan, in the checkout proj, already located.
func (in Initialiser) planAt(ctx context.Context, proj project.Project, owner string) (plan, error) {
	repo := proj.Git(in.Git)
	ledger := hookLedger(in.Binary, in.Self)
	p, err := in.planWrites(ctx, repo, proj, owner, ledger)
	if err != nil {
		return plan{}, err
	}
	if err := p.ensureWritable(); err != nil {
		return plan{}, err
	}
	return p, nil
}

// planWrites is every write init makes in proj, before the folders it
// writes into are checked: in a repository set up already, its git hooks
// mended, else the whole of init.
func (in Initialiser) planWrites(ctx context.Context, repo git.Repo, proj project.Project, owner string, ledger binary) (plan, error) {
	set, err := setUp(ctx, repo, proj)
	if err != nil {
		return plan{}, err
	}
	if set {
		return mendHooks(ctx, repo, proj.Root, ledger)
	}
	if err := ensureMainCheckout(ctx, repo); err != nil {
		return plan{}, err
	}
	owner, err = ownerOf(ctx, repo, owner)
	if err != nil {
		return plan{}, err
	}
	return planFor(ctx, repo, proj, owner, ledger)
}

// mendHooks plans Ledger's git hooks that are missing or out of date, as a
// fresh init does, in a repository already set up, such as a fresh clone,
// calling ledger, and the record's folders git dropped as empty. It plans
// no other file.
func mendHooks(ctx context.Context, repo git.Repo, root string, ledger binary) (plan, error) {
	p := plan{root: root, hooksCall: ledger, report: Report{AlreadySetUp: true, Binary: ledger.path}}
	if err := p.missingFolders(); err != nil {
		return plan{}, err
	}
	if err := p.gitHooks(ctx, repo); err != nil {
		return plan{}, err
	}
	return p, nil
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
		return false, faultAt(project.Dir, err)
	}
	return false, &refusedError{
		why: fmt.Sprintf("%s/ is already at %s, with no %s beside it, so it isn't Ledger's, and init writes nothing over it", project.Dir, p.Root, settings.File),
		fix: fmt.Sprintf("move %s/ aside, then ledger setup again", project.Dir),
	}
}

// ensureMainCheckout refuses a linked worktree: the settings and the git
// hooks belong to the repository, so init runs where it lives, its main
// checkout. A bare repository has none, so there it runs in the linked
// worktree on the default branch.
func ensureMainCheckout(ctx context.Context, repo git.Repo) error {
	linked, err := repo.Linked(ctx)
	if err != nil || !linked {
		return err
	}
	main, err := repo.MainCheckout(ctx)
	if err != nil {
		return err
	}
	if !main.Bare {
		return &refusedError{
			why: "this is a linked worktree, and ledger init sets up the repository from its main checkout",
			fix: "run ledger setup again in the repository's main checkout",
		}
	}
	return ensureOnDefaultBranch(ctx, repo)
}

// BareWorktree is what setup and init say of a linked worktree whose
// repository is bare.
const BareWorktree = "of a bare repository, which has no main checkout"

// ensureOnDefaultBranch refuses a linked worktree of a bare repository
// that isn't on the default branch: the record starts there, so every
// branch comes to it. Where git names none, it says why, as git does.
func ensureOnDefaultBranch(ctx context.Context, repo git.Repo) error {
	branch, err := repo.Branch(ctx)
	if err != nil {
		return err
	}
	b := bareDefault{}
	if b.def, b.none, err = repo.DefaultNameOrWhy(ctx); err != nil || (b.none == nil && branch == b.def) {
		return err
	}
	if b.none == nil {
		if b.tree, _, err = repo.WorktreeOn(ctx, b.def); err != nil {
			return err
		}
	}
	return &refusedError{why: "this is a linked worktree " + BareWorktree + ", so ledger init sets the repository up from " + b.where(), fix: b.fix()}
}

// bareDefault is where init runs in a linked worktree of a bare
// repository: the worktree tree on the default branch, def, tree's path ""
// where none is; or, where git names no default branch, none, why.
type bareDefault struct {
	def  string
	tree git.Worktree
	none *git.NoDefaultBranchError
}

// where words it. A worktree whose folder is gone is no checkout.
func (b bareDefault) where() string {
	const lead = "the worktree on the default branch, "
	switch {
	case b.none != nil:
		return lead + "but " + b.none.Error()
	case b.tree.Path == "":
		return lead + b.def + ", which no worktree has checked out"
	case b.tree.Prunable:
		return lead + b.def + ", checked out at " + b.tree.Path + ", a folder that's gone"
	}
	return lead + b.def + ", checked out at " + b.tree.Path
}

// steps are what puts the default branch in a worktree init can run in;
// "" where one has it.
func (b bareDefault) steps() string {
	switch {
	case b.none != nil:
		return b.none.Fix()
	case b.tree.Path == "":
		return "add a worktree on it with git worktree add <path> " + b.def
	case b.tree.Prunable:
		return "run git worktree prune, then git worktree add <path> " + b.def
	}
	return ""
}

// fix is what lets init run there: the steps, where any are needed, then
// setup again in that worktree.
func (b bareDefault) fix() string {
	again := "ledger setup again in the worktree on " + cmp.Or(b.def, "the default branch")
	if steps := b.steps(); steps != "" {
		return steps + ", then " + again
	}
	return "run " + again
}

// ownerOf is the owner given, or else the first word of git's user.name. It
// refuses where neither names one, or the name can't own a record.
func ownerOf(ctx context.Context, repo git.Repo, given string) (string, error) {
	owner := strings.TrimSpace(given)
	if owner == "" {
		var err error
		if owner, err = gitOwner(ctx, repo); err != nil {
			return "", err
		}
	}
	const fix = "ledger init --owner " + OwnerToAsk + ", " + OwnerToAsk + " being whose agreement Claude's calls wait on"
	if owner == "" {
		return "", &refusedError{why: "no owner: --owner isn't given, and git's user.name is unset", fix: fix}
	}
	if _, err := record.NewRules(record.Person(owner), nil); err != nil {
		return "", &refusedError{why: err.Error(), fix: fix}
	}
	return owner, nil
}

// gitOwner is the owner init takes where none is given: the first word of
// git's user.name, or "" where it is unset.
func gitOwner(ctx context.Context, repo git.Repo) (string, error) {
	name, _, err := repo.UserName(ctx)
	if err != nil {
		return "", err
	}
	if words := strings.Fields(name); len(words) > 0 {
		return words[0], nil
	}
	return "", nil
}
