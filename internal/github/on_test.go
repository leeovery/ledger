package github_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/github"
	"github.com/leeovery/ledger/internal/people"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// adding is a fake of listing a service and giving it access: it writes
// the service's access file and lists it in the people file, as
// ledger service add does, and notes what it was given; or refuses with
// refusal, writing nothing.
type adding struct {
	refusal error
	// failing is what it fails with once it has written the files, as a
	// people file that can't be written after the access file was.
	failing error
	in      []people.AddService
}

func (a *adding) Add(_ context.Context, p project.Project, in people.AddService) (people.ServiceChanged, error) {
	a.in = append(a.in, in)
	if a.refusal != nil {
		return people.ServiceChanged{}, a.refusal
	}
	listed, back := p.Rules().People.ServiceOf(in.Name)
	added := people.ServiceChanged{Service: record.Named[record.Service]{ID: githubChecks, Name: in.Name}, Back: back}
	if back {
		added.Service = listed
		added.Service.Left = ""
	}
	dir := filepath.Join(p.Root, ".ledger", "access")
	err := errors.Join(
		os.MkdirAll(dir, 0o755),
		os.WriteFile(filepath.Join(dir, githubChecks), []byte("recipient: "+in.Key+"\n"), 0o644),
		os.WriteFile(filepath.Join(p.Root, ".ledger", "people.toml"), []byte(serving("")), 0o644),
	)
	if a.failing != nil {
		return people.ServiceChanged{}, errors.Join(err, a.failing)
	}
	return added, err
}

// enabler is an Enabler of the world's project at release 1.4.1, through
// gh and service.
func (w *world) enabler(gh *fakeGitHub, service *adding) github.Enabler {
	return github.Enabler{Git: w.git, GitHub: gh, Service: service, Version: "1.4.1"}
}

func TestOnAPlainRecordOnWritesTheWorkflowAloneAndStagesIt(t *testing.T) {
	w := newWorld(t, "")
	gh, service := &fakeGitHub{signedOut: errors.New("never asked")}, &adding{}

	done, err := w.enabler(gh, service).Enable(t.Context(), w.project(t), github.On{})

	if err != nil || done.Repo != "acme/shop" || done.Branch != "main" || done.Granted.Service.ID != "" || done.Kept.ID != "" {
		t.Fatalf("Enable() of a plain record = %+v, %v; want acme/shop, its branch main, and no service", done, err)
	}
	if got, _ := w.workflow(t); got != string(github.Workflow("1.4.1", "main")) || !slices.Contains(w.ran(), stageWorkflow) {
		t.Errorf("Enable() wrote the workflow %q, ran %q; want the workflow at 1.4.1 for main, staged", got, w.ran())
	}
	if len(gh.calls) != 0 || len(service.in) != 0 {
		t.Errorf("Enable() of a plain record asked gh %q and listed %+v; want neither", gh.calls, service.in)
	}
}

func TestOnAnEncryptedRecordOnGrantsAKeyInMemoryThenSetsItAsTheSecret(t *testing.T) {
	w := newWorld(t, encrypted)
	gh, service := &fakeGitHub{}, &adding{}
	held := []age.Identity{mustIdentity(t)}

	done, err := w.enabler(gh, service).Enable(t.Context(), w.project(t), github.On{Held: held})

	if err != nil || done.Granted.Service.ID != githubChecks || done.Kept.ID != "" || done.Repo != "acme/shop" {
		t.Fatalf("Enable() of an encrypted record = %+v, %v; want GitHub checks granted, for acme/shop", done, err)
	}
	if want := []string{"signed in", "set LEDGER_KEY of acme/shop"}; !slices.Equal(gh.calls, want) {
		t.Errorf("Enable() asked gh %q, want %q", gh.calls, want)
	}
	if len(service.in) != 1 || service.in[0].Name != "GitHub checks" || len(service.in[0].Held) != 1 {
		t.Fatalf("Enable() listed %+v, want GitHub checks alone, opened with the machine's key", service.in)
	}
	secret, err := age.ParseIdentities(strings.NewReader(string(gh.values["acme/shop LEDGER_KEY"])))
	if err != nil || len(secret) != 1 {
		t.Fatalf("the secret set reads as %d keys, %v; want one key", len(secret), err)
	}
	if hybrid, ok := secret[0].(*age.HybridIdentity); !ok || hybrid.Recipient().String() != service.in[0].Key {
		t.Errorf("the secret set is the private key of %v, want the one whose public key, %q, was given access", secret[0], service.in[0].Key)
	}
	if _, ok := w.workflow(t); !ok {
		t.Errorf("Enable() of an encrypted record wrote no workflow")
	}
}

// D3kx4v: a service removed keeps its line, and github on brings it back
// with a new key, as ledger service add does.
func TestOnBringsARemovedServiceBackWithANewKey(t *testing.T) {
	w := newWorld(t, encrypted).listing(t, serving(", removed = 2026-12-17"))
	gh, service := &fakeGitHub{}, &adding{}

	done, err := w.enabler(gh, service).Enable(t.Context(), w.project(t), github.On{})

	if err != nil || !done.Granted.Back || done.Granted.Service.ID != githubChecks || len(service.in) != 1 {
		t.Fatalf("Enable() with GitHub checks removed = %+v, %v, listed %+v; want it brought back, once", done, err, service.in)
	}
	if !slices.Contains(gh.calls, "set LEDGER_KEY of acme/shop") {
		t.Errorf("Enable() with GitHub checks removed asked gh %q, want the secret set", gh.calls)
	}
}

func TestOnAgainWithTheServiceListedRewritesTheWorkflowAlone(t *testing.T) {
	w := newWorld(t, encrypted).listing(t, serving(""))
	write(t, filepath.Join(w.root, github.WorkflowPath), string(github.Workflow("1.0.0", "main")))
	gh, service := &fakeGitHub{signedOut: errors.New("never asked")}, &adding{}

	done, err := w.enabler(gh, service).Enable(t.Context(), w.project(t), github.On{})

	if err != nil || done.Kept.ID != githubChecks || done.Granted.Service.ID != "" {
		t.Fatalf("Enable() again = %+v, %v; want GitHub checks kept, nothing granted", done, err)
	}
	if len(gh.calls) != 0 || len(service.in) != 0 {
		t.Errorf("Enable() again asked gh %q and listed %+v; want neither", gh.calls, service.in)
	}
	if got, _ := w.workflow(t); got != string(github.Workflow("1.4.1", "main")) {
		t.Errorf("Enable() again left the workflow %q, want it at 1.4.1", got)
	}
}

func TestOnRefusesAndWritesNothing(t *testing.T) {
	locked := fmt.Errorf("give GitHub checks access: %w", encryption.ErrLockedHere)
	tests := []struct {
		name    string
		beside  string
		version string
		repo    string
		git     func(g *gittest.Runner)
		gh      *fakeGitHub
		service *adding
		want    string
	}{
		{
			name: "a development build", version: "dev", gh: &fakeGitHub{}, service: &adding{},
			want: "this Ledger is a development build, version dev, which the check on GitHub can't install",
		},
		{
			name: "an origin not on GitHub, read either way", gh: &fakeGitHub{}, service: &adding{},
			git: func(g *gittest.Runner) {
				g.Stdout(originRead, "local\tgit@gitlab.com:acme/shop.git\n").Stdout(originURL, "git@gitlab.com:acme/shop.git\n")
			},
			want: "this repository's remote, origin, git@gitlab.com:acme/shop.git, isn't on GitHub",
		},
		{
			name: "no origin", gh: &fakeGitHub{}, service: &adding{},
			git:  func(g *gittest.Runner) { g.Exit(originRead, 1).Exit(originURL, 2) },
			want: "this repository has no remote named origin, so isn't on GitHub",
		},
		{
			name: "a repository named otherwise than OWNER/NAME", repo: "shop", gh: &fakeGitHub{}, service: &adding{},
			want: "--repo shop names no repository on GitHub",
		},
		{
			name: "origin's default branch unknown", gh: &fakeGitHub{}, service: &adding{},
			git:  func(g *gittest.Runner) { g.Exit(originHead, 1).Stdout(askOriginHead, "") },
			want: "origin's default branch isn't known: this clone has no origin/HEAD, and origin named none when asked",
		},
		{
			name: "origin/HEAD naming a branch gone, and origin unreachable", gh: &fakeGitHub{}, service: &adding{},
			git: func(g *gittest.Runner) {
				g.Stdout(originHead, "origin/master\n").
					Exit("rev-parse --verify --quiet --end-of-options refs/remotes/origin/master^{commit}", 1).
					Exit(askOriginHead, 128)
			},
			want: "origin's default branch isn't known: this clone's origin/HEAD names no branch it holds, and origin can't be asked, as when offline",
		},
		{
			name: "gh signed out, on an encrypted record", beside: encrypted, gh: &fakeGitHub{signedOut: errors.New("gh is not signed in to GitHub")}, service: &adding{},
			want: "the check on an encrypted record keeps its key as the repository's LEDGER_KEY secret, which needs gh signed in to GitHub: gh is not signed in to GitHub",
		},
		{
			name: "a machine with no access, on an encrypted record", beside: encrypted, gh: &fakeGitHub{}, service: &adding{refusal: locked},
			want: "ledger github on changes the access of GitHub checks, so needs a machine whose key opens the record, and no key here opens an access file in .ledger/access",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, tt.beside)
			if tt.git != nil {
				tt.git(w.git)
			}
			e := w.enabler(tt.gh, tt.service)
			if tt.version != "" {
				e.Version = tt.version
			}
			before := w.files(t)

			_, err := e.Enable(t.Context(), w.project(t), github.On{Repo: tt.repo})

			if err == nil || err.Error() != tt.want {
				t.Errorf("Enable() = %v, want it refused, saying %q", err, tt.want)
			}
			sameFiles(t, w, before, "Enable(), refused,")
			if slices.ContainsFunc(tt.gh.calls, func(c string) bool { return strings.HasPrefix(c, "set") }) || slices.Contains(w.ran(), stageWorkflow) {
				t.Errorf("Enable(), refused, asked gh %q and ran %q; want no secret set and nothing staged", tt.gh.calls, w.ran())
			}
		})
	}
}

func TestOnFindsTheRepositoryOnGitHub(t *testing.T) {
	tests := []struct {
		name   string
		repo   string
		git    func(g *gittest.Runner)
		want   string
		origin string // origin's repository on GitHub, where --repo names another
	}{
		{
			name: "origin set to a host alias that insteadOf reads as GitHub",
			git: func(g *gittest.Runner) {
				g.Stdout(originRead, "local\twork:acme/shop.git\n").Stdout(originURL, "git@github.com:acme/shop.git\n")
			},
			want: "acme/shop",
		},
		{
			name: "origin through ssh.github.com, port 443",
			git:  func(g *gittest.Runner) { g.Stdout(originRead, "local\tssh://git@ssh.github.com:443/acme/shop.git\n") },
			want: "acme/shop",
		},
		{
			name: "named with --repo, origin an ssh host alias",
			repo: "acme/stock",
			git: func(g *gittest.Runner) {
				g.Stdout(originRead, "local\tgit@github-work:acme/shop.git\n").Stdout(originURL, "git@github-work:acme/shop.git\n")
			},
			want: "acme/stock",
		},
		{
			name: "named with --repo, origin another repository on GitHub",
			repo: "acme/stock", origin: "acme/shop",
			want: "acme/stock",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, "")
			if tt.git != nil {
				tt.git(w.git)
			}

			done, err := w.enabler(&fakeGitHub{}, &adding{}).Enable(t.Context(), w.project(t), github.On{Repo: tt.repo})

			if err != nil || done.Repo != tt.want || done.Origin != tt.origin {
				t.Errorf("Enable() = %+v, %v; want the repository %s, origin's other %q", done, err, tt.want, tt.origin)
			}
		})
	}
}

// With no origin/HEAD, as after git init -b trunk and a push, origin is
// asked which branch its HEAD names, and the workflow checks pushes there.
func TestOnAsksOriginForItsDefaultBranchWhereThisCloneDoesntKnow(t *testing.T) {
	w := newWorld(t, "")
	w.git.Exit(originHead, 1).Stdout(askOriginHead, "ref: refs/heads/trunk\tHEAD\n0123456789abcdef0123456789abcdef01234567\tHEAD\n")

	done, err := w.enabler(&fakeGitHub{}, &adding{}).Enable(t.Context(), w.project(t), github.On{})

	if got, _ := w.workflow(t); err != nil || done.Branch != "trunk" || got != string(github.Workflow("1.4.1", "trunk")) {
		t.Errorf("Enable() = %+v, %v, the workflow %q; want pushes to trunk checked", done, err, got)
	}
}

func TestOnTakesTheGrantBackWhereTheSecretCantBeSet(t *testing.T) {
	w := newWorld(t, encrypted)
	gh, service := &fakeGitHub{setErr: errors.New("gh secret set: HTTP 403: Resource not accessible")}, &adding{}
	before := w.files(t)

	_, err := w.enabler(gh, service).Enable(t.Context(), w.project(t), github.On{})

	want := "can't set the LEDGER_KEY secret of acme/shop: gh secret set: HTTP 403: Resource not accessible; so took the access given to GitHub checks back, and nothing is written"
	if err == nil || err.Error() != want || len(service.in) != 1 {
		t.Fatalf("Enable() with the secret refused = %v, listed %+v; want GitHub checks listed, then %q", err, service.in, want)
	}
	sameFiles(t, w, before, "Enable(), the secret refused,")
	if fix, ok := errors.AsType[interface {
		error
		Fix() string
	}](err); !ok || !strings.Contains(fix.Fix(), "gh secret list --repo acme/shop") {
		t.Errorf("Enable() with the secret refused gave no fix naming gh secret list: %v", err)
	}
}

// mustIdentity is a new age post-quantum key, as a machine holds one.
func mustIdentity(t *testing.T) age.Identity {
	t.Helper()
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestOnTakesTheGrantBackWhereGivingAccessFailsHavingWrittenIt(t *testing.T) {
	w := newWorld(t, encrypted)
	gh, service := &fakeGitHub{}, &adding{failing: errors.New("can't list it as a service in .ledger/people.toml")}
	before := w.files(t)

	_, err := w.enabler(gh, service).Enable(t.Context(), w.project(t), github.On{})

	want := "can't list it as a service in .ledger/people.toml; so took the access given to GitHub checks back, and nothing is written"
	if err == nil || err.Error() != want {
		t.Fatalf("Enable() with giving access failing = %v, want %q", err, want)
	}
	sameFiles(t, w, before, "Enable(), giving access failing,")
	if slices.ContainsFunc(gh.calls, func(c string) bool { return strings.HasPrefix(c, "set") }) {
		t.Errorf("Enable() with giving access failing asked gh %q; want no secret set", gh.calls)
	}
}

// cancelling is a fake of gh, signed in, whose secret set is interrupted,
// as by Ctrl-C while it runs: it ends the context, and fails with it.
type cancelling struct {
	fakeGitHub
	cancel context.CancelFunc
}

func (c *cancelling) SetSecret(ctx context.Context, _, _ string, _ []byte) error {
	c.cancel()
	return ctx.Err()
}

// Ctrl-C during gh secret set ends the command's context: the grant is
// taken back all the same, the index with it.
func TestOnTakesTheGrantBackWhenInterruptedSettingTheSecret(t *testing.T) {
	w := newWorld(t, encrypted)
	ctx, cancel := context.WithCancel(t.Context())
	gh := &cancelling{cancel: cancel}
	before := w.files(t)
	p := w.project(t)

	_, err := github.Enabler{Git: w.git, GitHub: gh, Service: &adding{}, Version: "1.4.1"}.Enable(ctx, p, github.On{})

	if !errors.Is(err, context.Canceled) || !strings.HasSuffix(err.Error(), "so took the access given to GitHub checks back, and nothing is written") {
		t.Fatalf("Enable() interrupted setting the secret = %v; want context.Canceled, the grant taken back", err)
	}
	sameFiles(t, w, before, "Enable(), interrupted,")
	if ran := w.ran(); ran[len(ran)-1] != "ls-files --stage --full-name -z -- :(top,literal).ledger/people.toml :(top,literal).ledger/access" {
		t.Errorf("Enable(), interrupted, last ran %q; want the index under the people file and the access files read again, to put it back", ran[len(ran)-1])
	}
}
