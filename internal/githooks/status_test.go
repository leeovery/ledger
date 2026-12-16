package githooks_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/githooks"
	"github.com/leeovery/ledger/internal/githooks/githookstest"
)

const (
	off = "git hooks are off, so nothing checks the record before "
	// bin stands for the folder of the ledger Ledger's hooks call, made in
	// each test.
	bin = "BIN"
)

func writeFile(t *testing.T, path, text string, perm os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), perm); err != nil {
		t.Fatal(err)
	}
}

// binLedger stands for the ledger in bin, made in each test.
const binLedger = bin + "/ledger"

func TestRead(t *testing.T) {
	const (
		unset = "unset it with git config --unset "
		path  = "; run ledger init as the ledger on the PATH"
	)
	tests := []struct {
		name    string
		entries string // what git prints of Ledger's entries in its config; "" for none
		want    []string
	}{
		{name: "Ledger's githookstest.Entries, as it writes them", entries: githookstest.Ledgers(binLedger, githooks.Names()...)},
		{
			name: "Ledger's githookstest.Entries, enabled said in so many words", entries: githookstest.Ledgers(binLedger, githooks.Names()...) + githookstest.Setting("hook.ledger-pre-commit.enabled", "true"),
		},
		{
			name: "none, as before ledger init",
			want: []string{off + "a commit or a push: hook.ledger-pre-commit isn't in git's config, hook.ledger-pre-merge-commit isn't in git's config " +
				"and hook.ledger-pre-push isn't in git's config; run ledger init"},
		},
		{
			name: "pre-push's missing", entries: githookstest.Ledgers(binLedger, "pre-commit", "pre-merge-commit"),
			want: []string{off + "a push: hook.ledger-pre-push isn't in git's config; run ledger init"},
		},
		{
			name: "pre-merge-commit's missing", entries: githookstest.Ledgers(binLedger, "pre-commit", "pre-push"),
			want: []string{off + "a merge: hook.ledger-pre-merge-commit isn't in git's config; run ledger init"},
		},
		{
			name: "pre-commit's out of date", entries: githookstest.Ledgers(binLedger, "pre-merge-commit", "pre-push") +
				githookstest.Setting("hook.ledger-pre-commit.event", "pre-commit") + githookstest.Setting("hook.ledger-pre-commit.command", "exec '"+binLedger+"' hook pre-commit"),
			want: []string{off + "a commit: hook.ledger-pre-commit isn't as Ledger writes it now; run ledger init"},
		},
		{
			name: "someone else's command under pre-push's name", entries: githookstest.Ledgers(binLedger, "pre-commit", "pre-merge-commit") +
				githookstest.Setting("hook.ledger-pre-push.event", "pre-push") + githookstest.Setting("hook.ledger-pre-push.command", "npx lint-staged"),
			want: []string{off + "a push: hook.ledger-pre-push isn't as Ledger writes it now; run ledger init"},
		},
		{
			name: "pre-push's for another event", entries: githookstest.Ledgers(binLedger, "pre-commit", "pre-merge-commit") +
				githookstest.Setting("hook.ledger-pre-push.event", "pre-commit") + githookstest.Setting("hook.ledger-pre-push.command", githooks.Command(binLedger, "pre-push")),
			want: []string{off + "a push: hook.ledger-pre-push isn't as Ledger writes it now; run ledger init"},
		},
		{
			name: "pre-commit's with its command alone", entries: githookstest.Ledgers(binLedger, "pre-merge-commit", "pre-push") +
				githookstest.Setting("hook.ledger-pre-commit.command", githooks.Command(binLedger, "pre-commit")),
			want: []string{off + "a commit: hook.ledger-pre-commit isn't as Ledger writes it now; run ledger init"},
		},
		{
			name: "one missing and one out of date, in one line", entries: githookstest.Ledgers(binLedger, "pre-merge-commit") +
				githookstest.Setting("hook.ledger-pre-push.event", "pre-push") + githookstest.Setting("hook.ledger-pre-push.command", "true"),
			want: []string{off + "a commit or a push: hook.ledger-pre-commit isn't in git's config and hook.ledger-pre-push isn't as Ledger writes it now; run ledger init"},
		},
		{
			name: "pre-push's disabled", entries: githookstest.Ledgers(binLedger, githooks.Names()...) + githookstest.Setting("hook.ledger-pre-push.enabled", "false"),
			want: []string{off + "a push: hook.ledger-pre-push.enabled is false; " + unset + "hook.ledger-pre-push.enabled"},
		},
		{
			name: "two disabled, as git reads a boolean", entries: githookstest.Ledgers(binLedger, githooks.Names()...) + githookstest.Setting("hook.ledger-pre-commit.enabled", "Off") + githookstest.Setting("hook.ledger-pre-push.enabled", "0"),
			want: []string{off + "a commit or a push: hook.ledger-pre-commit.enabled and hook.ledger-pre-push.enabled are false; " +
				"unset them with git config --unset hook.ledger-pre-commit.enabled and git config --unset hook.ledger-pre-push.enabled"},
		},
		{
			name: "disabled and missing, a line each", entries: githookstest.Setting("hook.ledger-pre-commit.enabled", "no") + githookstest.Ledgers(binLedger, "pre-merge-commit", "pre-push"),
			want: []string{
				off + "a commit: hook.ledger-pre-commit isn't in git's config; run ledger init",
				off + "a commit: hook.ledger-pre-commit.enabled is false; " + unset + "hook.ledger-pre-commit.enabled",
			},
		},
		{
			name: "pre-commit's calling a ledger that isn't there", entries: githookstest.Entry("pre-commit", "/nowhere/ledger") + githookstest.Ledgers(binLedger, "pre-merge-commit", "pre-push"),
			want: []string{"hook.ledger-pre-commit calls /nowhere/ledger, which isn't there or can't run, so every commit goes unchecked" + path},
		},
		{
			name: "pre-push's calling a ledger that can't run", entries: githookstest.Entry("pre-push", bin+"/plain/ledger") + githookstest.Ledgers(binLedger, "pre-commit", "pre-merge-commit"),
			want: []string{"hook.ledger-pre-push calls " + bin + "/plain/ledger, which isn't there or can't run, so every push goes unchecked" + path},
		},
		{
			name: "each calling a ledger that isn't there, named once", entries: githookstest.Entry("pre-commit", "/nowhere/ledger") + githookstest.Entry("pre-merge-commit", "/nowhere/ledger") + githookstest.Entry("pre-push", "/nowhere/ledger"),
			want: []string{"hook.ledger-pre-commit, hook.ledger-pre-merge-commit and hook.ledger-pre-push call /nowhere/ledger, which isn't there or can't run, so every commit and push goes unchecked" + path},
		},
		{
			name: "calling two ledgers that aren't there, a line each", entries: githookstest.Entry("pre-commit", "/nowhere/ledger") + githookstest.Entry("pre-merge-commit", binLedger) + githookstest.Entry("pre-push", "/gone/ledger"),
			want: []string{
				"hook.ledger-pre-commit calls /nowhere/ledger, which isn't there or can't run, so every commit goes unchecked" + path,
				"hook.ledger-pre-push calls /gone/ledger, which isn't there or can't run, so every push goes unchecked" + path,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ledgerDir := t.TempDir()
			writeFile(t, filepath.Join(ledgerDir, "ledger"), "#!/bin/sh\n", 0o755)
			writeFile(t, filepath.Join(ledgerDir, "plain", "ledger"), "#!/bin/sh\n", 0o644)
			fake := gittest.New().Stdout(githookstest.Probe, "ledger-probe\n").Stdout(githookstest.Entries, strings.ReplaceAll(tt.entries, bin, ledgerDir))
			if tt.entries == "" {
				fake.Exit(githookstest.Entries, 1)
			}

			got, err := githooks.Read(t.Context(), git.Repo{Runner: fake, Dir: t.TempDir()})

			var want []string
			for _, line := range tt.want {
				want = append(want, strings.ReplaceAll(line, bin, ledgerDir))
			}
			if err != nil || !slices.Equal(got.Reports(), want) || got.On() != (len(want) == 0) {
				t.Errorf("Read() = on %v, %q, %v\nwant on %v, %q", got.On(), got.Reports(), err, len(want) == 0, want)
			}
			var wantInit []string
			for _, line := range want {
				wantInit = append(wantInit, "report: "+line)
			}
			if len(want) == 0 {
				wantInit = []string{"git hooks: on, so ledger hook checks the record before each commit, merge and push"}
			}
			if lines := got.InitLines(); !slices.Equal(lines, wantInit) {
				t.Errorf("InitLines() = %q\nwant %q", lines, wantInit)
			}
		})
	}
}

func TestReadSaysTheGitOnThePathRunsNoConfigHooks(t *testing.T) {
	tests := []struct {
		name string
		fake *gittest.Runner // answering the probe alone, as Ledger's entries go unread
	}{
		{"a git without git hook", gittest.New().Exit(githookstest.Probe, 1)},
		{"a git without git hook list", gittest.New().Exit(githookstest.Probe, 129)},
		{"a git that lists no config hook", gittest.New().Stdout(githookstest.Probe, "")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := githooks.Read(t.Context(), git.Repo{Runner: tt.fake, Dir: t.TempDir()})

			want := []string{off + "a commit or a push: the git on the PATH runs no config hooks; upgrade git, then run ledger init"}
			if err != nil || got.On() || !slices.Equal(got.Reports(), want) {
				t.Errorf("Read() = on %v, %q, %v; want off, %q", got.On(), got.Reports(), err, want)
			}
		})
	}
}

func TestReadReadsNothingButLedgersEntries(t *testing.T) {
	fake := gittest.New().Stdout(githookstest.Probe, "ledger-probe\n").Stdout(githookstest.Entries, "")
	if _, err := githooks.Read(t.Context(), git.Repo{Runner: fake, Dir: t.TempDir()}); err != nil {
		t.Fatal(err)
	}

	var ran []string
	for _, c := range fake.Ran() {
		ran = append(ran, strings.Join(c.Args, " "))
	}
	if want := []string{githookstest.Probe, githookstest.Entries}; !slices.Equal(ran, want) {
		t.Errorf("Read() ran git %q, want %q", ran, want)
	}
}

func TestReadFailsWhereGitDoes(t *testing.T) {
	tests := []struct {
		name string
		fake *gittest.Runner
	}{
		{"asked whether it runs config hooks", gittest.New().Exit(githookstest.Probe, 128)},
		{"reading its config", gittest.New().Stdout(githookstest.Probe, "ledger-probe\n").Exit(githookstest.Entries, 128)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := githooks.Read(t.Context(), git.Repo{Runner: tt.fake, Dir: t.TempDir()}); err == nil {
				t.Errorf("Read() with git failing %s = nil error, want git's", tt.name)
			}
		})
	}
}
