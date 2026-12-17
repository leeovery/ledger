package github

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"filippo.io/age"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/atomicfile"
	"github.com/leeovery/ledger/internal/gh"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/people"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// secrets keeps a repository's secrets on GitHub, signed in as the person
// at the keyboard.
type secrets interface {
	SignedIn(ctx context.Context) error
	SetSecret(ctx context.Context, repo, name string, value []byte) error
	DeleteSecret(ctx context.Context, repo, name string) error
}

// serviceAdder lists a service and gives it access to an encrypted record,
// as ledger service add does.
type serviceAdder interface {
	Add(ctx context.Context, p project.Project, in people.AddService) (people.ServiceChanged, error)
}

// refusedError is a change to the check on GitHub refused before anything
// was written, with what lets it be made.
type refusedError struct {
	why, fix string
}

func (e *refusedError) Error() string { return e.why }

// Fix is what lets the change be made.
func (e *refusedError) Fix() string { return e.fix }

// Enabler sets up the check on GitHub (D6863s).
type Enabler struct {
	Git     git.Runner
	GitHub  secrets
	Service serviceAdder
	// Version is this Ledger's, which the workflow installs: a release's.
	Version string
}

// On is the machine's keys, which open an encrypted record's ring.
type On struct {
	Held []age.Identity
}

// Enabled is what setting up the check did.
type Enabled struct {
	// Repo is the repository on GitHub, as owner/name, and Branch its
	// default branch, whose pushes the workflow checks.
	Repo, Branch string
	// Granted is the service listed, or brought back, and given access,
	// its private key set as the repository's secret; zero where none was.
	Granted people.ServiceChanged
	// Kept is the service listed already, left as it is, with its secret.
	Kept record.Named[record.Service]
}

// Enable writes the workflow, at this Ledger's version, and stages it. On
// an encrypted record whose people file lists no service by ServiceName
// that isn't removed, it first makes a key in memory, lists the service,
// or brings a removed one back, giving its key access, as ledger service
// add does, then sets the repository's secret, SecretName, to the private
// key, which no file ever holds; where the secret can't be set, it takes
// the grant back, putting the people file, the access files and the index
// under them back as they were. Where the service is listed, it rewrites
// only the workflow. It refuses, before writing anything, a record of
// another format than the one this Ledger writes; a development build of
// Ledger, which no workflow can install; a repository whose origin isn't
// on GitHub; and, where it grants access, gh missing or signed out, and as
// ledger service add refuses, as where the record is locked on this
// machine.
func (e Enabler) Enable(ctx context.Context, p project.Project, in On) (Enabled, error) {
	if err := p.Writable(); err != nil {
		return Enabled{}, err
	}
	if !Released(e.Version) {
		return Enabled{}, &refusedError{
			why: fmt.Sprintf("this Ledger is a development build, version %s, which the check on GitHub can't install", e.Version),
			fix: "run ledger github on with a released Ledger, as Homebrew installs",
		}
	}
	repo := p.Git(e.Git)
	name, err := onGitHub(ctx, repo)
	if err != nil {
		return Enabled{}, err
	}
	branch, err := repo.DefaultNameOn(ctx, "origin")
	if err != nil {
		return Enabled{}, err
	}
	done := Enabled{Repo: name, Branch: branch}
	if p.Settings.Encrypt {
		if done, err = e.serve(ctx, p, in, done); err != nil {
			return Enabled{}, err
		}
	}
	if err := writeWorkflow(ctx, p, repo, Workflow(e.Version, branch)); err != nil {
		if done.Granted.Service.ID != "" {
			return Enabled{}, fmt.Errorf("listed %s, gave it access and set the repository's %s secret, but can't write %s: %w; run ledger github on again to write it",
				ServiceName, SecretName, WorkflowPath, err)
		}
		return Enabled{}, err
	}
	return done, nil
}

// serve is done, with the service the check runs as on p's encrypted
// record: kept, where it is listed and not removed, or else granted.
func (e Enabler) serve(ctx context.Context, p project.Project, in On, done Enabled) (Enabled, error) {
	if s, ok := p.Rules().People.ServiceOf(ServiceName); ok && !s.HasLeft() {
		done.Kept = s
		return done, nil
	}
	if err := signedIn(ctx, e.GitHub); err != nil {
		return Enabled{}, err
	}
	var err error
	done.Granted, err = e.grant(ctx, p, in, done.Repo)
	return done, err
}

// grant makes a key in memory, gives it access to p's record as the
// service, and sets the secret of repo, on GitHub, to it. Where the secret
// can't be set, it takes the grant back.
func (e Enabler) grant(ctx context.Context, p project.Project, in On, repo string) (people.ServiceChanged, error) {
	key, err := age.GenerateHybridIdentity()
	if err != nil {
		return people.ServiceChanged{}, fmt.Errorf("make the key of %s: %w", ServiceName, err)
	}
	before, err := saveGrant(ctx, p, e.Git)
	if err != nil {
		return people.ServiceChanged{}, err
	}
	granted, err := e.Service.Add(ctx, p, people.AddService{Name: ServiceName, Key: key.Recipient().String(), Held: in.Held})
	if err != nil {
		return people.ServiceChanged{}, err
	}
	if err := e.GitHub.SetSecret(ctx, repo, SecretName, []byte(key.String()+"\n")); err != nil {
		return people.ServiceChanged{}, &unsetError{repo: repo, err: err, undo: before.restore(ctx, granted.Service.ID)}
	}
	return granted, nil
}

// unsetError is the repository's secret that couldn't be set, once the
// service was given access, and whatever stopped the grant being taken
// back.
type unsetError struct {
	repo string
	err  error
	undo error
}

func (e *unsetError) Error() string {
	if e.undo != nil {
		return fmt.Sprintf("can't set the %s secret of %s: %v; and can't take the access given to %s back: %v",
			SecretName, e.repo, e.err, ServiceName, e.undo)
	}
	return fmt.Sprintf("can't set the %s secret of %s: %v; so took the access given to %s back, and nothing is written",
		SecretName, e.repo, e.err, ServiceName)
}

func (e *unsetError) Unwrap() []error {
	if e.undo == nil {
		return []error{e.err}
	}
	return []error{e.err, e.undo}
}

// Fix is how to set the secret.
func (e *unsetError) Fix() string {
	if e.undo != nil {
		return "put " + settings.PeopleFile + " and " + access.Dir + "/ back as they were, as git restore --staged --worktree does, then run ledger github on again"
	}
	return "check gh can set the repository's secrets, as gh secret list --repo " + e.repo + " shows, then run ledger github on again"
}

// signedIn refuses where gh is missing or signed out, saying how to set it
// up.
func signedIn(ctx context.Context, github secrets) error {
	err := github.SignedIn(ctx)
	if err == nil {
		return nil
	}
	return &ghError{err: err}
}

// ghError is gh missing, signed out, or failing to say which.
type ghError struct {
	err error
}

func (e *ghError) Error() string {
	return fmt.Sprintf("the check on an encrypted record keeps its key as the repository's %s secret, which needs gh signed in to GitHub: %v", SecretName, e.err)
}

func (e *ghError) Unwrap() error { return e.err }

// Fix is how to set gh up.
func (e *ghError) Fix() string {
	if errors.Is(e.err, gh.ErrMissing) {
		return "install GitHub's command line, gh, from cli.github.com, then sign in with gh auth login"
	}
	return "sign gh in to GitHub with gh auth login, then run the command again"
}

// onGitHub is the repository on GitHub repo's origin names, as owner/name,
// refusing where it names none.
func onGitHub(ctx context.Context, repo git.Repo) (string, error) {
	origin, there, err := repo.Setting(ctx, "remote.origin.url")
	if err != nil {
		return "", err
	}
	name, ok := RepoOf(origin.Value)
	if !there || !ok {
		why := "this repository's remote, origin, isn't on GitHub"
		if !there {
			why = "this repository has no remote named origin, so isn't on GitHub"
		}
		return "", &refusedError{why: why, fix: "push it to GitHub, with origin naming it there, as git remote add origin git@github.com:OWNER/NAME.git does"}
	}
	return name, nil
}

// writeWorkflow writes text as the workflow in p, making its folders where
// they're missing, and stages it.
func writeWorkflow(ctx context.Context, p project.Project, repo git.Repo, text []byte) error {
	at := filepath.Join(p.Root, filepath.FromSlash(WorkflowPath))
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		return err
	}
	if err := atomicfile.Write(at, text, atomicfile.PermOf(at)); err != nil {
		return err
	}
	if err := repo.Stage(ctx, []string{WorkflowPath}); err != nil {
		return fmt.Errorf("stage %s: %w", WorkflowPath, err)
	}
	return nil
}

// savedGrant is the people file and the index under it and the access
// files, as they were before a service was given access.
type savedGrant struct {
	root   string
	repo   git.Repo
	people []byte
	perm   fs.FileMode
	index  git.SavedIndex
}

// saveGrant is p's people file and index as they are, for restore to put
// back.
func saveGrant(ctx context.Context, p project.Project, r git.Runner) (savedGrant, error) {
	repo := p.Git(r)
	at := filepath.Join(p.Root, filepath.FromSlash(settings.PeopleFile))
	text, err := os.ReadFile(at)
	if err != nil {
		return savedGrant{}, err
	}
	index, err := repo.SaveIndex(ctx, []string{settings.PeopleFile, access.Dir})
	if err != nil {
		return savedGrant{}, err
	}
	return savedGrant{root: p.Root, repo: repo, people: text, perm: atomicfile.PermOf(at), index: index}, nil
}

// restore takes back the access given to service: it removes its access
// file, which giving it access made, puts the people file back as it was,
// and the index under both.
func (s savedGrant) restore(ctx context.Context, service record.Service) error {
	file := filepath.Join(s.root, filepath.FromSlash(access.Path(record.Holder(service))))
	if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := atomicfile.Write(filepath.Join(s.root, filepath.FromSlash(settings.PeopleFile)), s.people, s.perm); err != nil {
		return err
	}
	return s.repo.RestoreIndex(ctx, s.index)
}
