package cli_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/gh"
	"github.com/leeovery/ledger/internal/github"
)

// fakeGitHub is a fake of gh: signed in, unless signedOut says why not;
// keeping secrets, and noting each call.
type fakeGitHub struct {
	signedOut error
	calls     []string
}

func (f *fakeGitHub) ListSecrets(_ context.Context, repo string) error {
	f.calls = append(f.calls, "list secrets of "+repo)
	return nil
}

func (f *fakeGitHub) SignedIn(context.Context) error {
	f.calls = append(f.calls, "signed in")
	return f.signedOut
}

func (f *fakeGitHub) SetSecret(_ context.Context, repo, name string, _ []byte) error {
	f.calls = append(f.calls, "set "+name+" of "+repo)
	return nil
}

func (f *fakeGitHub) DeleteSecret(_ context.Context, repo, name string) error {
	f.calls = append(f.calls, "delete "+name+" of "+repo)
	return nil
}

// How git is asked for origin's URL, and to stage the workflow and its
// removal.
const (
	originRead       = "config --show-scope --get remote.origin.url"
	stageWorkflow    = "add -- :(top,literal)" + github.WorkflowPath
	stageWorkflowOut = "rm --cached --quiet --ignore-unmatch -- :(top,literal)" + github.WorkflowPath
	stagedRead       = "diff --cached --name-only --no-renames -z -- :(top,literal).ledger :(top,literal)" + github.WorkflowPath
)

// onGitHub gives l's repository a remote, origin, on GitHub as acme/shop,
// whose HEAD names main.
func (l *ledger) onGitHub() *ledger {
	l.git.Stdout(originRead, "local\tgit@github.com:acme/shop.git\n").
		Stdout("symbolic-ref --quiet --short refs/remotes/origin/HEAD", "origin/main\n").
		Stdout("rev-parse --verify --quiet --end-of-options refs/remotes/origin/main^{commit}", "0123456789abcdef0123456789abcdef01234567\n").
		Stdout(stageWorkflow, "").
		Stdout(stageWorkflowOut, "").
		Stdout(stagedRead, github.WorkflowPath+"\x00")
	return l
}

// withWorkflow writes the workflow Ledger version wrote into l.
func (l *ledger) withWorkflow(version string) *ledger {
	l.t.Helper()
	write(l.t, filepath.Join(l.root, filepath.FromSlash(github.WorkflowPath)), string(github.Workflow(version, "main")))
	return l
}

// requiredLine is what github on says, last, of making the check required,
// after its commit line.
const requiredLine = "then, " + requiredAlone

// requiredAlone is that line where there's nothing to commit.
const requiredAlone = "if it isn't required yet, make the check required: on GitHub, in the settings of acme/shop, under Rules, add a branch ruleset for main " +
	"that requires the status check ledger to pass, with branches up to date before merging\n"

// unrequiredLine is what github off says, last, of the required check,
// after its commit line.
const unrequiredLine = "then, if it is required, take the check out: on GitHub, in the settings of acme/shop, under Rules, take the status check ledger out of the ruleset for main, " +
	"or every pull request after waits on a check that never reports\n"

func TestGitHubOnOnAPlainRecordWritesTheWorkflowAlone(t *testing.T) {
	l := newLedger(t).onGitHub()

	code, stdout, stderr := l.run(t.Context(), "", "github", "on")

	want := "wrote .github/workflows/ledger.yml, which checks each pull request, and each push to main, with Ledger 1.4.1, and staged it\n" +
		"next: commit .github/workflows/ledger.yml, and push\n" + requiredLine
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("ledger github on = %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, want)
	}
	if got := read(t, l.root, github.WorkflowPath); got != string(github.Workflow("1.4.1", "main")) {
		t.Errorf("ledger github on wrote the workflow %q, want Ledger 1.4.1's, for main", got)
	}
	if len(l.github.calls) != 0 {
		t.Errorf("ledger github on of a plain record asked gh %q, want nothing", l.github.calls)
	}
}

func TestGitHubOnAgainLeavesTheServiceAndItsSecretAlone(t *testing.T) {
	l := encryptedAndServing(t).onGitHub().withWorkflow("1.0.0")

	code, stdout, stderr := l.run(t.Context(), "", "github", "on")

	want := "wrote .github/workflows/ledger.yml, which checks each pull request, and each push to main, with Ledger 1.4.1, and staged it\n" +
		"left GitHub checks and the LEDGER_KEY secret of acme/shop as they are; to give it a new key, run ledger github off, then ledger github on\n" +
		"next: commit .github/workflows/ledger.yml, and push\n" + requiredLine
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("ledger github on again = %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, want)
	}
	if len(l.github.calls) != 0 {
		t.Errorf("ledger github on again asked gh %q, want nothing", l.github.calls)
	}
}

// With nothing staged, as when github on runs again with nothing changed,
// there's nothing to commit, and github on says none.
func TestGitHubOnWithNothingStagedGivesNoCommitLine(t *testing.T) {
	l := encryptedAndServing(t).onGitHub().withWorkflow("1.4.1")
	l.git.Stdout(stagedRead, "")

	code, stdout, stderr := l.run(t.Context(), "", "github", "on")

	if code != 0 || stderr != "" || strings.Contains(stdout, "next: commit") || !strings.HasSuffix(stdout, "\n"+requiredAlone) {
		t.Errorf("ledger github on with nothing staged = %d, stdout %q, stderr %q; want 0, no commit line", code, stdout, stderr)
	}
}

// The commit line names what is staged under .ledger/ and the workflow, as
// git lists it: after github off, then on, the people's rings rotated by
// off, uncommitted, are among it.
func TestGitHubOnNamesWhatIsStaged(t *testing.T) {
	l := newLedger(t).onGitHub()
	l.git.Stdout(stagedRead, ".github/workflows/ledger.yml\x00.ledger/access/"+lee+"\x00.ledger/people.toml\x00")

	_, stdout, _ := l.run(t.Context(), "", "github", "on")

	if want := "next: commit .github/workflows/ledger.yml, .ledger/access/" + lee + " and .ledger/people.toml, and push\n"; !strings.Contains(stdout, want) {
		t.Errorf("ledger github on = %q, want it to say %q", stdout, want)
	}
}

// --repo names the repository on GitHub where origin reaches it by an ssh
// host alias.
func TestGitHubOnTakesTheRepositoryFromRepo(t *testing.T) {
	l := newLedger(t).onGitHub()
	l.git.Stdout(originRead, "local\tgit@github-work:acme/stock.git\n").Stdout("remote get-url origin", "git@github-work:acme/stock.git\n")

	code, stdout, stderr := l.run(t.Context(), "", "github", "on", "--repo", "acme/shop")

	if code != 0 || stderr != "" || !strings.HasSuffix(stdout, requiredLine) {
		t.Errorf("ledger github on --repo acme/shop = %d, stdout %q, stderr %q; want 0, naming acme/shop", code, stdout, stderr)
	}
}

func TestGitHubOnRefusesAndWritesNothing(t *testing.T) {
	tests := []struct {
		name  string
		setUp func(t *testing.T) *ledger
		want  string
	}{
		{
			"a development build",
			func(t *testing.T) *ledger {
				t.Helper()
				l := newLedger(t).onGitHub()
				l.version = "dev"
				return l
			},
			"ledger: this Ledger is a development build, version dev, which the check on GitHub can't install\nfix: run ledger github on with a released Ledger, as Homebrew installs\n",
		},
		{
			"an origin not on GitHub",
			func(t *testing.T) *ledger {
				t.Helper()
				l := newLedger(t).onGitHub()
				l.git.Stdout(originRead, "local\t/srv/git/shop.git\n").Stdout("remote get-url origin", "/srv/git/shop.git\n")
				return l
			},
			"ledger: this repository's remote, origin, /srv/git/shop.git, isn't on GitHub\n" +
				"fix: point origin at GitHub with git remote set-url origin git@github.com:OWNER/NAME.git, or, where origin reaches GitHub through an ssh host alias, name the repository there with --repo OWNER/NAME\n",
		},
		{
			"gh signed out, on an encrypted record",
			func(t *testing.T) *ledger {
				t.Helper()
				l := encryptedAndSetUp(t).onGitHub()
				l.github.signedOut = errors.New("gh auth status: You are not logged into any GitHub hosts. To log in, run: gh auth login")
				return l
			},
			"ledger: the check on an encrypted record keeps its key as the repository's LEDGER_KEY secret, which needs gh signed in to GitHub: " +
				"gh auth status: You are not logged into any GitHub hosts. To log in, run: gh auth login\n" +
				"fix: sign gh in to GitHub with gh auth login, then run the command again\n",
		},
		{
			"no gh, on an encrypted record",
			func(t *testing.T) *ledger {
				t.Helper()
				l := encryptedAndSetUp(t).onGitHub()
				l.github.signedOut = fmt.Errorf("gh auth status: exec: \"gh\": executable file not found in $PATH: %w", gh.ErrMissing)
				return l
			},
			"ledger: the check on an encrypted record keeps its key as the repository's LEDGER_KEY secret, which needs gh signed in to GitHub: " +
				"gh auth status: exec: \"gh\": executable file not found in $PATH: gh, GitHub's command line, is not installed, or not on the PATH\n" +
				"fix: install GitHub's command line, gh, from cli.github.com, sign in with gh auth login, then run the command again\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := tt.setUp(t)
			before := snapshot(t, l.root)

			code, stdout, stderr := l.run(t.Context(), "", "github", "on")

			if code != 1 || stdout != "" || stderr != tt.want {
				t.Errorf("ledger github on = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, tt.want)
			}
			if after := snapshot(t, l.root); !maps.Equal(after, before) {
				t.Errorf("ledger github on, refused, changed the files")
			}
		})
	}
}

func TestGitHubOffOnAPlainRecordTakesTheWorkflowOut(t *testing.T) {
	l := newLedger(t).onGitHub().withWorkflow("1.4.1")

	code, stdout, stderr := l.run(t.Context(), "", "github", "off")

	want := "took .github/workflows/ledger.yml out, and staged it\nnext: commit .github/workflows/ledger.yml, and push\n" + unrequiredLine
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("ledger github off = %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, want)
	}
	if _, err := os.Stat(filepath.Join(l.root, filepath.FromSlash(github.WorkflowPath))); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("ledger github off left the workflow: %v", err)
	}
}

// On a plain record, off needs no origin on GitHub: it takes the workflow
// out, and its last line names no repository or branch it can't know.
func TestGitHubOffOnAPlainRecordNeedsNoOriginOnGitHub(t *testing.T) {
	l := newLedger(t).onGitHub().withWorkflow("1.4.1")
	l.git.Stdout(originRead, "local\tgit@gitlab.com:acme/shop.git\n").Stdout("remote get-url origin", "git@gitlab.com:acme/shop.git\n")

	code, stdout, stderr := l.run(t.Context(), "", "github", "off")

	want := "then, if it is required, take the check out: on GitHub, in the repository's settings, under Rules, take the status check ledger out of the default branch's ruleset, " +
		"or every pull request after waits on a check that never reports\n"
	if code != 0 || stderr != "" || !strings.HasSuffix(stdout, want) {
		t.Errorf("ledger github off, origin on GitLab = %d, stdout %q, stderr %q; want 0, ending %q", code, stdout, stderr, want)
	}
}

// With nothing staged, off gives no commit line, and its last line no
// "then".
func TestGitHubOffWithNothingStagedGivesNoCommitLine(t *testing.T) {
	l := newLedger(t).onGitHub().withWorkflow("1.4.1")
	l.git.Stdout(stagedRead, "")

	code, stdout, stderr := l.run(t.Context(), "", "github", "off")

	if code != 0 || stderr != "" || strings.Contains(stdout, "next: commit") || !strings.HasSuffix(stdout, "\n"+strings.TrimPrefix(unrequiredLine, "then, ")) {
		t.Errorf("ledger github off with nothing staged = %d, stdout %q, stderr %q; want 0, no commit line", code, stdout, stderr)
	}
}

// --repo naming a repository on GitHub other than origin's is said, first,
// by on and off alike.
func TestGitHubOnAndOffSayWhereRepoNamesAnotherThanOrigin(t *testing.T) {
	for _, command := range []string{"on", "off"} {
		t.Run(command, func(t *testing.T) {
			l := newLedger(t).onGitHub().withWorkflow("1.4.1")

			code, stdout, stderr := l.run(t.Context(), "", "github", command, "--repo", "acme/stock")

			want := "--repo names acme/stock, not acme/shop, the repository origin names on GitHub\n"
			if code != 0 || stderr != "" || !strings.HasPrefix(stdout, want) {
				t.Errorf("ledger github %s --repo acme/stock = %d, stdout %q, stderr %q; want 0, starting %q", command, code, stdout, stderr, want)
			}
		})
	}
}

func TestGitHubOffWhenItIsOffAlreadyIsRefused(t *testing.T) {
	l := newLedger(t).onGitHub()

	code, stdout, stderr := l.run(t.Context(), "", "github", "off")

	want := "ledger: the check on GitHub is off already: there's no .github/workflows/ledger.yml, and no service GitHub checks\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger github off = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, want)
	}
}

func TestMigrateRewritesTheVersionLedgersWorkflowInstallsAndSaysSo(t *testing.T) {
	l := olderRecord(t).onGitHub().withWorkflow("1.0.0")

	code, stdout, stderr := l.run(t.Context(), "", "migrate")

	want := "rewrote .github/workflows/ledger.yml to install this Ledger, so the check on GitHub reads format 3, and staged it\n" +
		staged(".ledger/record.jsonl, .ledger.toml and .github/workflows/ledger.yml") + reread
	if code != 0 || stderr != "" || !strings.HasSuffix(stdout, want) {
		t.Errorf("ledger migrate with Ledger's workflow = %d, stderr %q:\n%s\nwant it to end %q", code, stderr, stdout, want)
	}
	if got := read(t, l.root, github.WorkflowPath); got != string(github.Workflow("1.4.1", "main")) {
		t.Errorf("ledger migrate left the workflow %q, want it installing 1.4.1", got)
	}
}

func TestMigrateJSONNamesTheWorkflowItRewrote(t *testing.T) {
	l := olderRecord(t).onGitHub().withWorkflow("1.0.0")

	_, stdout, _ := l.run(t.Context(), "", "migrate", "--json")

	if want := `,"workflow":".github/workflows/ledger.yml"}` + "\n"; !strings.HasSuffix(stdout, want) {
		t.Errorf("ledger migrate --json with Ledger's workflow = %s\nwant it to end %s", stdout, want)
	}
}

func TestMigrateByADevelopmentBuildLeavesTheWorkflowSayingWhy(t *testing.T) {
	l := olderRecord(t).withWorkflow("1.0.0")
	l.version = "dev"

	code, stdout, stderr := l.run(t.Context(), "", "migrate")

	notice := "ledger: the record is migrated, but the workflow of the check on GitHub isn't: this Ledger is a development build, version dev, " +
		"which the check on GitHub can't install, so .github/workflows/ledger.yml is left as it is\n"
	if code != 0 || stderr != notice || !strings.HasSuffix(stdout, staged(".ledger/record.jsonl and .ledger.toml")+reread) {
		t.Errorf("ledger migrate by a development build = %d, stdout %q, stderr %q; want 0, the record migrated, and %q", code, stdout, stderr, notice)
	}
	if got := read(t, l.root, github.WorkflowPath); got != string(github.Workflow("1.0.0", "main")) {
		t.Errorf("ledger migrate by a development build left the workflow %q, want it as it was", got)
	}
}

func TestCheckSinceIsAUsageErrorWithoutCommit(t *testing.T) {
	for _, args := range [][]string{{"check", "--since", "main"}, {"check", "--commit", "HEAD", "--since", ""}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			l := newLedger(t)

			code, stdout, stderr := l.run(t.Context(), "", args...)

			if code != 2 || stdout != "" || !strings.HasPrefix(stderr, "ledger: --since takes") {
				t.Errorf("ledger %q = %d, stdout %q, stderr %q; want 2, the usage refused", args, code, stdout, stderr)
			}
		})
	}
}
