package gh_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/gh"
)

// fakeRunner answers each gh command with what was seeded for its
// arguments, joined by spaces, and records each it was asked to run.
type fakeRunner struct {
	answers map[string]answer
	ran     []gh.Command
}

type answer struct {
	res gh.Result
	err error
}

func newFake() *fakeRunner { return &fakeRunner{answers: make(map[string]answer)} }

func (f *fakeRunner) seed(args string, res gh.Result, err error) *fakeRunner {
	f.answers[args] = answer{res: res, err: err}
	return f
}

func (f *fakeRunner) Run(ctx context.Context, cmd gh.Command) (gh.Result, error) {
	if err := ctx.Err(); err != nil {
		return gh.Result{}, err
	}
	f.ran = append(f.ran, cmd)
	a, ok := f.answers[strings.Join(cmd.Args, " ")]
	if !ok {
		return gh.Result{}, fmt.Errorf("fake gh: nothing seeded for %q", cmd.Args)
	}
	return a.res, a.err
}

// exitError is a run that exited with code, as exec's ExitError gives it.
type exitError struct{ code int }

func (e *exitError) Error() string { return "exit status " + strconv.Itoa(e.code) }

func (e *exitError) ExitCode() int { return e.code }

// sample is a file in testdata, captured from a real run of gh.
func sample(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

const authStatus = "auth status --hostname github.com"

func TestSignedInAsksGhAboutGitHubAlone(t *testing.T) {
	fake := newFake().seed(authStatus, gh.Result{Stderr: []byte("github.com\n  ✓ Logged in to github.com account sam\n")}, nil)

	err := gh.CLI{Runner: fake}.SignedIn(t.Context())

	if err != nil || len(fake.ran) != 1 || strings.Join(fake.ran[0].Args, " ") != authStatus {
		t.Errorf("SignedIn() = %v, ran %q; want nil, having run gh %s", err, fake.ran, authStatus)
	}
}

func TestSignedInRefusesWhereGhIsSignedOut(t *testing.T) {
	fake := newFake().seed(authStatus, gh.Result{Stderr: sample(t, "auth-status-signed-out.stderr")}, &exitError{code: 1})

	err := gh.CLI{Runner: fake}.SignedIn(t.Context())

	want := "gh auth status: You are not logged into any GitHub hosts. To log in, run: gh auth login"
	if !errors.Is(err, gh.ErrSignedOut) || err.Error() != want {
		t.Errorf("SignedIn() = %v, want gh.ErrSignedOut saying %q", err, want)
	}
}

func TestSignedInRefusesWhereThereIsNoGh(t *testing.T) {
	fake := newFake().seed(authStatus, gh.Result{}, &exec.Error{Name: "gh", Err: exec.ErrNotFound})

	err := gh.CLI{Runner: fake}.SignedIn(t.Context())

	if !errors.Is(err, gh.ErrMissing) || errors.Is(err, gh.ErrSignedOut) {
		t.Errorf("SignedIn() = %v, want gh.ErrMissing alone", err)
	}
}

// A failure other than exit 1, such as gh's own error, is no sign of being
// signed out.
func TestSignedInPassesOnAnyOtherFailure(t *testing.T) {
	fake := newFake().seed(authStatus, gh.Result{Stderr: []byte("unknown flag: --hostname\n")}, &exitError{code: 2})

	err := gh.CLI{Runner: fake}.SignedIn(t.Context())

	if err == nil || errors.Is(err, gh.ErrSignedOut) || errors.Is(err, gh.ErrMissing) || err.Error() != "gh auth status: unknown flag: --hostname" {
		t.Errorf("SignedIn() = %v, want gh's own error, of no class", err)
	}
}

func TestSetSecretFeedsTheValueOnStdinAndNeverOnTheCommandLine(t *testing.T) {
	fake := newFake().seed("secret set LEDGER_KEY --repo acme/shop", gh.Result{}, nil)
	value := []byte("AGE-SECRET-KEY-PQ-1EXAMPLE")

	err := gh.CLI{Runner: fake}.SetSecret(t.Context(), "acme/shop", "LEDGER_KEY", value)

	if err != nil || len(fake.ran) != 1 || string(fake.ran[0].Stdin) != string(value) {
		t.Fatalf("SetSecret() = %v, ran %q; want nil, having piped the value", err, fake.ran)
	}
	if slices.ContainsFunc(fake.ran[0].Args, func(a string) bool { return strings.Contains(a, "AGE-SECRET") }) {
		t.Errorf("SetSecret() ran gh %q, want the value nowhere on its command line", fake.ran[0].Args)
	}
}

func TestSetSecretSaysWhatGhSaid(t *testing.T) {
	fake := newFake().seed("secret set LEDGER_KEY --repo acme/shop", gh.Result{Stderr: []byte("HTTP 403: Resource not accessible\n")}, &exitError{code: 1})

	err := gh.CLI{Runner: fake}.SetSecret(t.Context(), "acme/shop", "LEDGER_KEY", []byte("key"))

	if err == nil || err.Error() != "gh secret set: HTTP 403: Resource not accessible" {
		t.Errorf("SetSecret() = %v, want gh's words", err)
	}
}

func TestDeleteSecretNamesTheRepository(t *testing.T) {
	fake := newFake().seed("secret delete LEDGER_KEY --repo acme/shop", gh.Result{}, nil)

	err := gh.CLI{Runner: fake}.DeleteSecret(t.Context(), "acme/shop", "LEDGER_KEY")

	if err != nil || len(fake.ran) != 1 || fake.ran[0].Stdin != nil {
		t.Errorf("DeleteSecret() = %v, ran %q; want nil, one run piped nothing", err, fake.ran)
	}
}

func TestListSecretsNamesTheRepository(t *testing.T) {
	fake := newFake().seed("secret list --repo acme/shop", gh.Result{}, nil)

	if err := (gh.CLI{Runner: fake}).ListSecrets(t.Context(), "acme/shop"); err != nil || len(fake.ran) != 1 {
		t.Errorf("ListSecrets() = %v, ran %q; want nil, one run", err, fake.ran)
	}
}

func TestDeleteSecretReadsASecretAlreadyGoneAsErrNoSecret(t *testing.T) {
	fake := newFake().seed("secret delete LEDGER_KEY --repo acme/shop", gh.Result{Stderr: sample(t, "secret-delete-not-found.stderr")}, &exitError{code: 1})

	err := gh.CLI{Runner: fake}.DeleteSecret(t.Context(), "acme/shop", "LEDGER_KEY")

	if !errors.Is(err, gh.ErrNoSecret) {
		t.Errorf("DeleteSecret() of a secret already gone = %v, want ErrNoSecret", err)
	}
}

func TestDeleteSecretReadsAnyOtherFailureAsItself(t *testing.T) {
	fake := newFake().seed("secret delete LEDGER_KEY --repo acme/shop", gh.Result{Stderr: []byte("failed to delete secret LEDGER_KEY: HTTP 403: Resource not accessible by integration\n")}, &exitError{code: 1})

	err := gh.CLI{Runner: fake}.DeleteSecret(t.Context(), "acme/shop", "LEDGER_KEY")

	if err == nil || errors.Is(err, gh.ErrNoSecret) {
		t.Errorf("DeleteSecret() refused = %v, want an error that isn't ErrNoSecret", err)
	}
}

func TestACallMadeOnceTheContextHasEndedSaysSo(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := gh.CLI{Runner: newFake()}.DeleteSecret(ctx, "acme/shop", "LEDGER_KEY")

	if !errors.Is(err, context.Canceled) {
		t.Errorf("DeleteSecret() after cancelling = %v, want context.Canceled", err)
	}
}
