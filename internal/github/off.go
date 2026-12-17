package github

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"filippo.io/age"

	"github.com/leeovery/ledger/internal/gh"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/people"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// serviceRemover takes a service out, as ledger service remove does.
type serviceRemover interface {
	Remove(ctx context.Context, p project.Project, in people.RemoveService) (people.ServiceChanged, error)
}

// Disabler takes the check on GitHub away (D6863s).
type Disabler struct {
	Git     git.Runner
	GitHub  secrets
	Service serviceRemover
}

// Off is the machine's keys, which open an encrypted record's ring, and the
// repository on GitHub, as owner/name, where it's named rather than read
// from origin.
type Off struct {
	Held []age.Identity
	Repo string
}

// Disabled is what taking the check away did.
type Disabled struct {
	// Workflow is whether it took the workflow out.
	Workflow bool
	// Removed is the service removed; zero where none was listed.
	Removed people.ServiceChanged
	// Repo is the repository on GitHub, as owner/name, holding the
	// service's secret, and Branch its default branch, whose rules may
	// require the check; each "" where it isn't known, as where no service
	// was listed and origin isn't on GitHub. Origin is as Enabled's.
	Repo, Branch, Origin string
	// Deleted is whether it deleted the secret.
	Deleted bool
	// Staged is as Enabled's: what the next commit changes of the record
	// and the workflow.
	Staged []string
}

// Disable takes the workflow out of p, staging its removal; and where the
// people file lists the service by ServiceName, not removed, removes it,
// as ledger service remove does, its line kept and marked, then deletes
// the repository's secret, SecretName, on GitHub. Where the secret can't
// be deleted, it says what it did as well as why. It refuses, before
// writing anything, a record of another format than the one this Ledger
// writes; a project with neither the workflow nor the service; and, where
// it removes the service, a repository whose origin isn't on GitHub, gh
// missing or signed out, and as ledger service remove refuses, as where
// the record is locked on this machine.
func (d Disabler) Disable(ctx context.Context, p project.Project, in Off) (Disabled, error) {
	if err := p.Writable(); err != nil {
		return Disabled{}, err
	}
	at := filepath.Join(p.Root, filepath.FromSlash(WorkflowPath))
	_, err := os.Lstat(at)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Disabled{}, err
	}
	written := err == nil
	service, serves := p.Rules().People.ServiceOf(ServiceName)
	serves = serves && !service.HasLeft()
	if !written && !serves {
		return Disabled{}, &refusedError{why: fmt.Sprintf("the check on GitHub is off already: there's no %s, and no service %s", WorkflowPath, ServiceName)}
	}
	repo := p.Git(d.Git)
	done, err := d.where(ctx, repo, in, serves)
	if err != nil {
		return Disabled{}, err
	}
	if serves {
		if done.Removed, err = d.remove(ctx, p, in, service); err != nil {
			return Disabled{}, err
		}
	}
	if written {
		if err := takeWorkflow(ctx, repo, at); err != nil {
			return done, err
		}
		done.Workflow = true
	}
	if done.Staged, err = repo.Staged(ctx, []string{project.Dir, WorkflowPath}); err != nil {
		return done, fmt.Errorf("can't read what is staged: %w", err)
	}
	if serves {
		if err := d.deleteSecret(ctx, done.Repo); err != nil {
			return done, err
		}
		done.Deleted = true
	}
	return done, nil
}

// deleteSecret deletes the secret of repo. GitHub answers a secret that
// isn't there as it answers a repository gh can't see, so a secret gone
// counts as deleted only where gh can list the repository's secrets.
func (d Disabler) deleteSecret(ctx context.Context, repo string) error {
	err := d.GitHub.DeleteSecret(ctx, repo, SecretName)
	if !errors.Is(err, gh.ErrNoSecret) {
		if err != nil {
			return &undeletedError{repo: repo, err: err}
		}
		return nil
	}
	if listErr := d.GitHub.ListSecrets(ctx, repo); listErr != nil {
		return &undeletedError{repo: repo, err: err, unseen: listErr}
	}
	return nil
}

// where is the repository on GitHub, and its default branch, that off
// names. Where it removes the service, it needs the repository, to delete
// the secret, and refuses as on does where it isn't known; else, taking
// the workflow out alone, it needs neither, and names them only where they
// are known. The branch only words the line on the required check, so
// where it can't be read, as offline, that line names none.
func (d Disabler) where(ctx context.Context, repo git.Repo, in Off, serves bool) (Disabled, error) {
	name, origin, err := onGitHub(ctx, repo, in.Repo)
	if _, refused := errors.AsType[*refusedError](err); refused && !serves {
		return Disabled{}, nil
	}
	if err != nil {
		return Disabled{}, err
	}
	done := Disabled{Repo: name, Origin: origin}
	if branch, named, err := repo.RemoteDefault(ctx, "origin"); err == nil && named {
		done.Branch = branch
	}
	return done, nil
}

// remove removes service from p, as ledger service remove does, once it
// knows the secret can be deleted after: where gh is signed in.
func (d Disabler) remove(ctx context.Context, p project.Project, in Off, service record.Named[record.Service]) (people.ServiceChanged, error) {
	if err := signedIn(ctx, d.GitHub); err != nil {
		return people.ServiceChanged{}, err
	}
	removed, err := d.Service.Remove(ctx, p, people.RemoveService{Name: string(service.ID), Held: in.Held})
	if err != nil {
		return people.ServiceChanged{}, needsAccess("off", err)
	}
	return removed, nil
}

// takeWorkflow removes the workflow, at at on disk, and the folders it
// leaves empty, .github/workflows/ then .github/, and stages its removal.
func takeWorkflow(ctx context.Context, repo git.Repo, at string) error {
	if err := os.Remove(at); err != nil {
		return err
	}
	if err := repo.StageRemoved(ctx, []string{WorkflowPath}); err != nil {
		return fmt.Errorf("stage the removal of %s: %w", WorkflowPath, err)
	}
	workflows := path.Dir(WorkflowPath)
	for _, dir := range []string{workflows, path.Dir(workflows)} {
		removed, err := removeIfEmpty(filepath.Join(repo.Dir, filepath.FromSlash(dir)))
		if err != nil || !removed {
			return err
		}
	}
	return nil
}

// undeletedError is the repository's secret that couldn't be deleted, once
// the service was removed.
type undeletedError struct {
	repo   string
	err    error
	unseen error // where GitHub answered no such secret, gh's failure to list the repository's
}

func (e *undeletedError) Error() string {
	if e.unseen != nil {
		return fmt.Sprintf("can't delete the %s secret of %s: GitHub answers it has no such secret, and gh can't list its secrets, so the repository can't be seen as gh is signed in: %v; "+
			"its key opens nothing recorded after, as %s is removed", SecretName, e.repo, e.unseen, ServiceName)
	}
	return fmt.Sprintf("can't delete the %s secret of %s: %v; its key opens nothing recorded after, as %s is removed",
		SecretName, e.repo, e.err, ServiceName)
}

func (e *undeletedError) Unwrap() []error {
	if e.unseen == nil {
		return []error{e.err}
	}
	return []error{e.err, e.unseen}
}

// Fix is how to delete the secret: where the repository can't be seen,
// how to name it, or sign gh in as someone who sees it, first.
func (e *undeletedError) Fix() string {
	deleteIt := "delete it with gh secret delete " + SecretName + " --repo " + e.repo + ", or in the repository's settings on GitHub, under Secrets and variables, then Actions"
	if e.unseen != nil {
		return "check the repository on GitHub is " + e.repo + ", naming it with --repo OWNER/NAME where origin doesn't, and that gh is signed in as someone who can see it, as gh auth status shows; then " + deleteIt
	}
	return deleteIt
}

// removeIfEmpty removes the folder dir where it holds nothing, and reports
// whether it did.
func removeIfEmpty(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) > 0 {
		return false, err
	}
	return true, os.Remove(dir)
}
