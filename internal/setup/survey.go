package setup

import (
	"context"
	"errors"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/settings"
)

// OwnerToAsk stands for the owner's name where git gives none init can
// take: setup previews init given it, as the guide's ledger init --owner
// NAME is.
const OwnerToAsk = "NAME"

// Location is where the folder setup runs in sits.
type Location int

// Where a folder can sit.
const (
	LocationUnknown      Location = iota
	LocationNoRepository          // in no git repository
	LocationGitFolder             // inside a repository's git folder, or a bare repository: no working tree
	LocationWorkingTree           // in a repository's working tree
)

// Survey is what ledger setup sees from the folder it runs in.
type Survey struct {
	Location Location
	// Root is the checkout's root, in a working tree. Linked is a linked
	// worktree, and Main the repository's main checkout, where it is one.
	Root   string
	Linked bool
	Main   git.Main
	// Branch is the branch checked out, "" where HEAD names a commit
	// alone, and DefaultBranch the default branch's name, "" where git
	// names none; NoDefault is then why. DefaultWorktree is, where the
	// repository is bare, the worktree on the default branch, its path ""
	// where none is.
	Branch          string
	DefaultBranch   string
	NoDefault       *git.NoDefaultBranchError
	DefaultWorktree git.Worktree
	// SetUp is the root holding .ledger.toml; Owner, the record's owner it
	// names, read alone, so a newer format still gives it, "" where it can't
	// be read; and Newer, where the record is at a format newer than this
	// Ledger knows, says so. Unreadable is why .ledger.toml, there at the
	// root, can't be read, where it can't, so it must be mended first.
	SetUp      bool
	Owner      string
	Newer      error
	Unreadable error
	// SetUpOn is the branch holding .ledger.toml, where this checkout's
	// branch is from before Ledger was set up.
	SetUpOn string
	// GitOwner is the owner init would take from git's user.name, where the
	// repository isn't set up. AsksOwner is git giving none init can take,
	// so Claude must ask, and init's preview is given OwnerToAsk; NoOwner
	// is why, as init alone would refuse.
	GitOwner  string
	AsksOwner bool
	NoOwner   error
	// OnPath is the ledger first on the PATH, as the PATH gives it, "" where
	// none is; Callable, whether it is this ledger, so Ledger's git hooks can
	// call it.
	OnPath   string
	Callable bool
	// Init is what ledger init would report here, as planned by its own
	// code without writing; where init would refuse, Refusal is why, saying
	// what to do, and Init is empty.
	Init    Report
	Refusal error
}

// SetUpInGit reports whether git holds settings this working tree doesn't,
// as on a branch from before Ledger was set up: the repository is set up,
// though this checkout isn't.
func (s Survey) SetUpInGit() bool {
	return errors.Is(s.Refusal, project.ErrSettingsElsewhere)
}

// NotSetUp reports whether the repository is still to be set up: its root
// holds no .ledger.toml, not even one that can't be read, and git holds
// none on any branch. Only then do
// the directions for setting a repository up apply.
func (s Survey) NotSetUp() bool {
	return !s.SetUp && !s.SetUpInGit() && s.Unreadable == nil
}

// WhereInitRuns words where init runs in a linked worktree of a bare
// repository, as init's refusal elsewhere does, and, where that worktree
// isn't there to run in, the steps that put it there.
func (s Survey) WhereInitRuns() string {
	b := bareDefault{def: s.DefaultBranch, tree: s.DefaultWorktree, none: s.NoDefault}
	if steps := b.steps(); steps != "" {
		return b.where() + "; " + steps
	}
	return b.where()
}

// fixer is an error that says what to do about it: a refusal, as opposed
// to a failure to ask git or read a file.
type fixer interface {
	error
	Fix() string
}

// refusal reports whether err is a refusal, saying what to do.
func refusal(err error) bool {
	_, ok := errors.AsType[fixer](err)
	return ok
}

// Survey is what ledger setup sees from the working folder: where it sits,
// and which checkout on which branch; whether it is set up already, by
// whom, and at which format; the owner init would take; the ledger first on
// the PATH; and what init would do here, or why it would refuse. It writes
// nothing. Its error is a failure to ask git or read a file.
func (in Initialiser) Survey(ctx context.Context) (Survey, error) {
	s := Survey{OnPath: in.Binary, Callable: hookLedger(in.Binary, in.Self).unusable == nil}
	proj, err := project.Locate(ctx, git.Repo{Runner: in.Git}, in.Format)
	if err != nil {
		return s.outside(err)
	}
	s.Location, s.Root = LocationWorkingTree, proj.Root
	repo := proj.Git(in.Git)
	if err := s.seeCheckout(ctx, repo); err != nil {
		return Survey{}, err
	}
	if err := s.seeRecord(ctx, repo, proj); err != nil {
		return Survey{}, err
	}
	owner := s.GitOwner
	if s.AsksOwner {
		owner = OwnerToAsk
	}
	p, err := in.planAt(ctx, proj, owner)
	switch {
	case refusal(err):
		s.Refusal = err
		s.SetUpOn, _ = project.SetUpOn(err)
	case err != nil:
		return Survey{}, err
	default:
		s.Init = p.previewed()
	}
	return s, nil
}

// outside is the survey of a folder in no working tree, where locating
// the checkout failed with err: in no repository, or inside a git folder.
func (s Survey) outside(err error) (Survey, error) {
	switch {
	case errors.Is(err, git.ErrNoWorkTree):
		s.Location = LocationGitFolder
	case errors.Is(err, project.ErrNotSetUp):
		s.Location = LocationNoRepository
	default:
		return Survey{}, err
	}
	s.Refusal = err
	return s, nil
}

// seeCheckout fills in which checkout of the repository this is, and the
// branch it's on.
func (s *Survey) seeCheckout(ctx context.Context, repo git.Repo) error {
	var err error
	if s.Linked, err = repo.Linked(ctx); err != nil {
		return err
	}
	if s.Linked {
		if s.Main, err = repo.MainCheckout(ctx); err != nil {
			return err
		}
	}
	if s.Branch, err = repo.Branch(ctx); err != nil {
		return err
	}
	if s.DefaultBranch, s.NoDefault, err = repo.DefaultNameOrWhy(ctx); err != nil || s.NoDefault != nil || !s.Main.Bare {
		return err
	}
	s.DefaultWorktree, _, err = repo.WorktreeOn(ctx, s.DefaultBranch)
	return err
}

// seeRecord fills in whether the checkout is set up, and whose the record
// is or would be, or why .ledger.toml can't be read.
func (s *Survey) seeRecord(ctx context.Context, repo git.Repo, proj project.Project) error {
	var err error
	if s.SetUp, err = proj.SetUp(); err != nil {
		if !refusal(err) {
			return err
		}
		s.Unreadable = err
		return nil
	}
	if s.SetUp {
		s.seeSettings(proj)
		return nil
	}
	s.GitOwner, err = ownerOf(ctx, repo, "")
	if refusal(err) {
		s.AsksOwner, s.NoOwner = true, err
		return nil
	}
	return err
}

// seeSettings fills in the owner proj's settings name, read alone, and
// whether the record is at a format newer than this Ledger knows, or why
// the settings can't be read. All are only shown, so a file that can't be
// read stops nothing here; init itself never reads the settings.
func (s *Survey) seeSettings(proj project.Project) {
	text, _, err := proj.CurrentSettings()
	s.Owner = settings.OwnerOf(text)
	if newer, ok := errors.AsType[*project.NewerFormatError](err); ok {
		s.Newer = newer
		return
	}
	s.Unreadable = err
}
