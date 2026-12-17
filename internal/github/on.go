package github

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"filippo.io/age"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/atomicfile"
	"github.com/leeovery/ledger/internal/encryption"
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
	ListSecrets(ctx context.Context, repo string) error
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

// On is the machine's keys, which open an encrypted record's ring, and the
// repository on GitHub, as owner/name, where it's named rather than read
// from origin.
type On struct {
	Held []age.Identity
	Repo string
}

// Enabled is what setting up the check did.
type Enabled struct {
	// Repo is the repository on GitHub, as owner/name, and Branch its
	// default branch, whose pushes the workflow checks.
	Repo, Branch string
	// Origin is the repository on GitHub origin names, where --repo names
	// another as Repo; "" where it names the same, or origin names none.
	Origin string
	// Granted is the service listed, or brought back, and given access,
	// its private key set as the repository's secret; zero where none was.
	Granted people.ServiceChanged
	// Kept is the service listed already, left as it is, with its secret.
	Kept record.Named[record.Service]
	// Staged are the files of the record and the workflow that the index
	// holds otherwise than HEAD, which the next commit changes: those this
	// run wrote, with any staged before it, as by ledger github off.
	Staged []string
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
	name, origin, err := onGitHub(ctx, repo, in.Repo)
	if err != nil {
		return Enabled{}, err
	}
	branch, err := defaultBranch(ctx, repo)
	if err != nil {
		return Enabled{}, err
	}
	done := Enabled{Repo: name, Branch: branch, Origin: origin}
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
	if done.Staged, err = repo.Staged(ctx, []string{project.Dir, WorkflowPath}); err != nil {
		return Enabled{}, fmt.Errorf("wrote %s and staged it, but can't read what is staged: %w", WorkflowPath, err)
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
// service, and sets the secret of repo, on GitHub, to it. Where giving it
// access fails having written anything, or the secret can't be set, it
// takes the grant back, whatever ended ctx: so no access file is left
// locked for a key no one holds.
func (e Enabler) grant(ctx context.Context, p project.Project, in On, repo string) (people.ServiceChanged, error) {
	key, err := age.GenerateHybridIdentity()
	if err != nil {
		return people.ServiceChanged{}, fmt.Errorf("make the key of %s: %w", ServiceName, err)
	}
	before, err := saveGrant(ctx, p, e.Git)
	if err != nil {
		return people.ServiceChanged{}, err
	}
	undo := func(cause error, fix string) error {
		changed, err := before.restore(context.WithoutCancel(ctx))
		if !changed && err == nil {
			return cause
		}
		return &takenBackError{err: cause, undo: err, fix: fix, interrupted: ctx.Err() != nil}
	}
	granted, err := e.Service.Add(ctx, p, people.AddService{Name: ServiceName, Key: key.Recipient().String(), Held: in.Held})
	if err != nil {
		return people.ServiceChanged{}, undo(needsAccess("on", err), "")
	}
	if err := e.GitHub.SetSecret(ctx, repo, SecretName, []byte(key.String()+"\n")); err != nil {
		unset := fmt.Errorf("can't set the %s secret of %s: %w", SecretName, repo, err)
		return people.ServiceChanged{}, undo(unset, "check gh can set the repository's secrets, as gh secret list --repo "+repo+" shows, then run ledger github on again")
	}
	return granted, nil
}

// takenBackError is a grant that failed, and was taken back, or whatever
// stopped it being taken back.
type takenBackError struct {
	err  error
	undo error
	fix  string // how to go on once the grant is taken back; "" for the failure's own
	// interrupted is a grant the person stopped, as with Ctrl-C, whatever
	// it failed with as it stopped.
	interrupted bool
}

func (e *takenBackError) Error() string {
	cause := e.err.Error()
	if e.interrupted {
		cause = "interrupted while giving " + ServiceName + " access and setting its secret"
	}
	if e.undo != nil {
		return fmt.Sprintf("%s; and can't take the access given to %s back: %v", cause, ServiceName, e.undo)
	}
	return fmt.Sprintf("%s; so took the access given to %s back, and nothing is written", cause, ServiceName)
}

// SaysInterrupt reports whether the error words the interrupt that ended
// the grant itself, and what it left.
func (e *takenBackError) SaysInterrupt() bool { return e.interrupted }

func (e *takenBackError) Unwrap() []error {
	if e.undo == nil {
		return []error{e.err}
	}
	return []error{e.err, e.undo}
}

// Fix is how to put the files back by hand, where the grant couldn't be
// taken back, else how to go on.
func (e *takenBackError) Fix() string {
	if e.undo != nil {
		return "put " + settings.PeopleFile + " and " + access.Dir + "/ back as they were, as git restore --staged --worktree does, then run ledger github on again"
	}
	if e.interrupted {
		return "run ledger github on again"
	}
	if f, ok := errors.AsType[interface {
		error
		Fix() string
	}](e.err); ok && e.fix == "" {
		return f.Fix()
	}
	return e.fix
}

// needsAccess is err, giving or taking GitHub checks' access for ledger
// github and command, worded for this command where it is that no key
// here opens the record: what gives this machine access is no matter to
// it, as its person may have joined and asked already.
func needsAccess(command string, err error) error {
	if !errors.Is(err, encryption.ErrLockedHere) {
		return err
	}
	return &refusedError{
		why: fmt.Sprintf("ledger github %s changes the access of %s, so needs a machine whose key opens the record, and no key here opens an access file in %s",
			command, ServiceName, access.Dir),
		fix: "run it on a machine whose key opens the record; where you've asked for access from this one, run it here once your request is granted and you've pulled the grant",
	}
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
		return "install GitHub's command line, gh, from cli.github.com, sign in with gh auth login, then run the command again"
	}
	return "sign gh in to GitHub with gh auth login, then run the command again"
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

// savedGrant is the people file and the access files, and the index
// under them, as they were before a service was given access.
type savedGrant struct {
	root  string
	repo  git.Repo
	files map[string]savedFile // each by its path from the repository's root
	index git.SavedIndex
}

// savedFile is a file's text and permissions.
type savedFile struct {
	data []byte
	perm fs.FileMode
}

// saveGrant is p's people file, access files and index as they are, for
// restore to put back.
func saveGrant(ctx context.Context, p project.Project, r git.Runner) (savedGrant, error) {
	repo := p.Git(r)
	files, err := accessFilesIn(p.Root)
	if err != nil {
		return savedGrant{}, err
	}
	s := savedGrant{root: p.Root, repo: repo, files: make(map[string]savedFile)}
	for _, f := range append(files, settings.PeopleFile) {
		at := s.onDisk(f)
		data, err := os.ReadFile(at)
		if err != nil {
			return savedGrant{}, err
		}
		s.files[f] = savedFile{data: data, perm: atomicfile.PermOf(at)}
	}
	if s.index, err = repo.SaveIndex(ctx, []string{settings.PeopleFile, access.Dir}); err != nil {
		return savedGrant{}, err
	}
	return s, nil
}

// restore puts the people file and the access files back as they were,
// removing each access file made since, then the index under them, and
// reports whether it changed a file.
func (s savedGrant) restore(ctx context.Context) (bool, error) {
	now, err := accessFilesIn(s.root)
	if err != nil {
		return false, err
	}
	changed := false
	for _, f := range now {
		if _, saved := s.files[f]; !saved {
			if err := os.Remove(s.onDisk(f)); err != nil {
				return changed, err
			}
			changed = true
		}
	}
	for f, was := range s.files {
		data, err := os.ReadFile(s.onDisk(f))
		if err == nil && bytes.Equal(data, was.data) {
			continue
		}
		if err := atomicfile.Write(s.onDisk(f), was.data, was.perm); err != nil {
			return changed, err
		}
		changed = true
	}
	return changed, s.repo.RestoreIndex(ctx, s.index)
}

// onDisk is where f, a path from the repository's root, is.
func (s savedGrant) onDisk(f string) string {
	return filepath.Join(s.root, filepath.FromSlash(f))
}

// accessFilesIn are the files in the access folder of the repository at
// root, by their paths from its root; none where there's no folder.
func accessFilesIn(root string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(access.Dir)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		if e.Type().IsRegular() {
			files = append(files, access.Dir+"/"+e.Name())
		}
	}
	return files, nil
}
