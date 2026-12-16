package cli_test

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/ledger/internal/check"
	"github.com/leeovery/ledger/internal/claudehooks"
	"github.com/leeovery/ledger/internal/claudesetup"
	"github.com/leeovery/ledger/internal/cli"
	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/githooks"
	"github.com/leeovery/ledger/internal/keys"
	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/renumber"
	"github.com/leeovery/ledger/internal/setup"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

const said = "sessions/2026-12-01.md#the-ipad-key"

// ledger is a project set up for Ledger in a folder of its own, its owner
// Lee, with a session file and research report R6. Its git has no commit
// yet, no conflict and no rebase under way, and Ledger's hooks turned on,
// calling the ledger at binary, the one on the PATH, and its Claude Code
// hooks and section of CLAUDE.md there. Its Ledger writes the
// format this one does, with the migrations it ships, unless a test sets
// its own. Where held is set, the branch of that name holds settings, and
// where inHEAD is, HEAD does. Git LFS is lfs.
type ledger struct {
	t        *testing.T
	root     string
	git      *gittest.Runner
	binary   string
	held     string
	inHEAD   bool
	lfs      *fakeLFS
	writes   int
	migrator migrate.Migrator
	keys     keys.Folder // the keys folder: one of the test's own
	given    keys.Given  // the key LEDGER_KEY gives
}

func newLedger(t *testing.T) *ledger {
	t.Helper()
	root := t.TempDir()
	write(t, filepath.Join(root, ".ledger.toml"), "format = 4\nowner = \"Lee\"\npeople = [\"Dalia\"]\n")
	write(t, filepath.Join(root, ".ledger", "record.jsonl"), "")
	write(t, filepath.Join(root, ".ledger", "sessions", "2026-12-01.md"), "# 1 Dec 2026\n\n## The iPad key\n")
	write(t, filepath.Join(root, ".ledger", "research", "06-willow.md"), "report\n")
	binary := fakeLedger(t)
	writeLedgersHooks(t, root, githooks.Call{Binary: binary})
	writeClaudeSetup(t, root)
	fake := gittest.New().
		Stdout(unmerged, "").
		Exit("rev-parse --verify --quiet --end-of-options HEAD^{commit}", 1).
		Stdout(hooksProbe, "ledger-probe\n").
		Stdout(hookEntries, ledgersEntries(binary)).
		Exit(hooksPath, 1).
		Stdout(hooksDir, filepath.Join(root, ".git", "hooks")+"\n").
		Stdout("rev-parse --path-format=absolute --show-toplevel --git-common-dir", root+"\n"+filepath.Join(root, ".git")+"\n").
		Exit(folderIgnored, 1).
		Exit(filesIgnored, 1).
		Stdout(ignoredUnder, "").
		Stdout("remote", "").
		Exit("rev-parse --verify --quiet --end-of-options refs/heads/main^{commit}", 1).
		Exit("rev-parse --verify --quiet --end-of-options refs/heads/master^{commit}", 1).
		Stdout("rev-parse --git-path rebase-merge --git-path rebase-apply", ".git/rebase-merge\n.git/rebase-apply\n")
	return &ledger{
		t: t, root: root, git: fake, binary: binary, lfs: &fakeLFS{}, writes: record.Format,
		migrator: migrate.Migrator{Git: fake, Migrations: migrate.Migrations()},
		keys:     keys.Folder(filepath.Join(t.TempDir(), "keys")),
	}
}

// globalRead is how git is asked for the filter's settings in the global
// git config.
const globalRead = `config --global --null --get-regexp ^(filter\.ledger\.process|filter\.ledger\.required|diff\.ledger\.textconv)$`

const (
	unmerged  = "ls-files --unmerged --full-name -z -- :/"
	hooksPath = "config --get core.hooksPath"
	// hooksProbe asks git whether it runs hooks set in its config, and
	// hookEntries reads Ledger's entries there.
	hooksProbe  = "-c hook.ledger-probe.event=pre-commit -c hook.ledger-probe.command=true hook list pre-commit"
	hookEntries = `config --local --null --get-regexp ^hook\.ledger-`
	hooksDir    = "rev-parse --path-format=absolute --git-path hooks"
	// folderIgnored, filesIgnored and ignoredUnder are how git is asked
	// what of the record it ignores: the folder, the files named, and the
	// files under the folder it doesn't track.
	folderIgnored = "check-ignore --verbose --stdin -z --no-index"
	filesIgnored  = "check-ignore --verbose --stdin -z"
	ignoredUnder  = "ls-files --others --ignored --exclude-standard --full-name -z -- :(top,literal).ledger"
)

// run runs ledger with args and stdin in the project, as run does once its
// setup is done.
func (l *ledger) run(ctx context.Context, stdin string, args ...string) (code int, stdout, stderr string) {
	l.t.Helper()
	var out, errOut bytes.Buffer
	repo := fakeRepo{checkout: git.Checkout{TopLevel: l.root, CommonDir: filepath.Join(l.root, ".git")}, held: l.held, inHEAD: l.inHEAD}
	deps := cli.Deps{
		Open:        func(ctx context.Context) (project.Project, error) { return project.Open(ctx, repo, l.writes) },
		Locate:      func(ctx context.Context) (project.Project, error) { return project.Locate(ctx, repo, l.writes) },
		Now:         func() time.Time { return time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC) },
		Out:         &out,
		Err:         &errOut,
		ReadFile:    func(name string) ([]byte, error) { return fs.ReadFile(os.DirFS(l.root), name) },
		Checker:     check.Checker{Git: l.git},
		Renumberer:  renumber.Renumberer{Git: l.git},
		Initialiser: setup.Initialiser{Git: l.git, Format: l.writes, Binary: l.binary, Self: l.binary},
		Guard:       claudehooks.Guard{Git: l.git, Format: l.writes},
		Git:         l.git,
		GitLFS:      l.lfs,
		Migrator:    l.migrator,
		Keys:        l.keys,
		LedgerKey:   l.given,
		Machine:     setup.Machine{Git: l.git, Binary: l.binary, Self: l.binary},
		Disabler:    encryption.Disabler{Git: l.git, Reopener: encryption.Reopener{Git: l.git}},
		Reopener:    encryption.Reopener{Git: l.git},
	}
	root := cli.NewRootCommand(deps) //nolint:contextcheck // NewRootCommand takes no context; the command gets ctx from ExecuteContext
	root.SetIn(strings.NewReader(stdin))
	root.SetOut(&out)
	root.SetErr(&errOut)
	code = cli.Execute(ctx, root, args, &out, &errOut)
	return code, out.String(), errOut.String()
}

// add adds each entry, failing the test if any is refused.
func (l *ledger) add(entries ...string) {
	l.t.Helper()
	for _, e := range entries {
		if code, _, stderr := l.run(l.t.Context(), e, "add"); code != 0 {
			l.t.Fatalf("ledger add %s = %d: %s", e, code, stderr)
		}
	}
}

// entry is add's input: a JSON object of these fields, each a name, then its
// value written as JSON. A name given again takes the later value, in the
// earlier place.
func entry(kind string, fields ...string) string {
	names := []string{"type"}
	values := map[string]string{"type": q(kind)}
	for i := 0; i+1 < len(fields); i += 2 {
		if _, ok := values[fields[i]]; !ok {
			names = append(names, fields[i])
		}
		values[fields[i]] = fields[i+1]
	}
	parts := make([]string, len(names))
	for i, name := range names {
		parts[i] = fmt.Sprintf("%q:%s", name, values[name])
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func q(s string) string { return fmt.Sprintf("%q", s) }

func dec(fields ...string) string {
	return entry("decision", append([]string{"by", q("Lee"), "said", q(said), "area", q("ipad"), "title", q("t"), "text", q("x")}, fields...)...)
}

// fakeRepo is git finding the checkout, or failing to; and HEAD holding
// settings where inHEAD is set, and the branch held, where set.
type fakeRepo struct {
	checkout git.Checkout
	err      error
	held     string
	inHEAD   bool
}

func (f fakeRepo) Locate(context.Context) (git.Checkout, error) { return f.checkout, f.err }

func (f fakeRepo) Holds(context.Context, string, string) (bool, error) { return f.inHEAD, nil }

func (f fakeRepo) BranchHolding(context.Context, string) (string, bool, error) {
	return f.held, f.held != "", nil
}

// fakeLFS is git lfs pre-push, noting what it was run with and read, then
// printing on stderr and exiting as told.
type fakeLFS struct {
	ran    []git.Attached
	stderr string
	code   int
}

func (f *fakeLFS) RunAttached(_ context.Context, a git.Attached) (int, error) {
	f.ran = append(f.ran, a)
	if _, err := io.WriteString(a.Stderr, f.stderr); err != nil {
		return 0, err
	}
	return f.code, nil
}

// fakeLedger is a ledger, executable, in a folder of its own.
func fakeLedger(t *testing.T) string {
	t.Helper()
	at := filepath.Join(t.TempDir(), "ledger")
	write(t, at, "#!/bin/sh\n")
	if err := os.Chmod(at, githooks.Perm); err != nil {
		t.Fatal(err)
	}
	return at
}

// removeHooks takes Ledger's git hooks away, as in a fresh clone: its
// entries in git's config, and its hook files, which init reads until it
// writes the entries.
func (l *ledger) removeHooks() {
	l.t.Helper()
	l.git.Exit(hookEntries, 1)
	if err := os.RemoveAll(filepath.Join(l.root, ".git", "hooks")); err != nil {
		l.t.Fatal(err)
	}
}

// writeClaudeSetup writes Ledger's Claude Code setup at root, as init
// does: its hooks in .claude/settings.json, and its section in CLAUDE.md.
func writeClaudeSetup(t *testing.T, root string) {
	t.Helper()
	settings, _, err := claudehooks.Merge(nil)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, filepath.FromSlash(claudehooks.SettingsFile)), string(settings))
	write(t, filepath.Join(root, claudesetup.File), claudesetup.Section)
}

// removeClaudeSetup takes Ledger's Claude Code setup away, as in a
// repository seeded by copying its record across.
func (l *ledger) removeClaudeSetup() {
	l.t.Helper()
	for _, name := range []string{claudehooks.SettingsFile, claudesetup.File} {
		if err := os.Remove(filepath.Join(l.root, filepath.FromSlash(name))); err != nil {
			l.t.Fatal(err)
		}
	}
}

// ledgersEntries is what git config --null --get-regexp prints of Ledger's
// entries in git's config, each calling the ledger at binary.
func ledgersEntries(binary string) string {
	var out strings.Builder
	for _, name := range githooks.Names() {
		fmt.Fprintf(&out, "%s.event\n%s\x00%s.command\n%s\x00", githooks.Entry(name), name, githooks.Entry(name), githooks.Command(binary, name))
	}
	return out.String()
}

// writeLedgersHooks writes Ledger's git hooks, each making call, into git's
// own hooks folder, .git/hooks at root.
func writeLedgersHooks(t *testing.T, root string, call githooks.Call) {
	t.Helper()
	for _, name := range githooks.Names() {
		path := filepath.Join(root, ".git", "hooks", name)
		write(t, path, call.Script(name))
		if err := os.Chmod(path, githooks.Perm); err != nil {
			t.Fatal(err)
		}
	}
}

// write puts text in the file at path, making its folders.
func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// checkGolden compares got with testdata/name.golden, rewriting the file
// first when -update is set.
func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden")
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatalf("update %s: %v", path, err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v (go test -update writes it)", path, err)
	}
	if got != string(want) {
		t.Errorf("%s differs (-want +got):\n%s", path, diffLines(string(want), got))
	}
}

// diffLines lists the lines that differ, position by position.
func diffLines(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	var b strings.Builder
	for i := range max(len(w), len(g)) {
		switch {
		case i >= len(w):
			fmt.Fprintf(&b, "+%d: %q\n", i+1, g[i])
		case i >= len(g):
			fmt.Fprintf(&b, "-%d: %q\n", i+1, w[i])
		case w[i] != g[i]:
			fmt.Fprintf(&b, "-%d: %q\n+%d: %q\n", i+1, w[i], i+1, g[i])
		}
	}
	return b.String()
}
