package cli_test

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/ledger/internal/check"
	"github.com/leeovery/ledger/internal/claudehooks"
	"github.com/leeovery/ledger/internal/cli"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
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
// yet, no conflict and no rebase under way, and its hooks turned on. Its
// Ledger writes the format this one does, with the migrations it ships,
// unless a test sets its own.
type ledger struct {
	t        *testing.T
	root     string
	git      *gittest.Runner
	writes   int
	migrator migrate.Migrator
}

func newLedger(t *testing.T) *ledger {
	t.Helper()
	root := t.TempDir()
	write(t, filepath.Join(root, ".ledger.toml"), "format = 1\nowner = \"Lee\"\npeople = [\"Dalia\"]\n")
	write(t, filepath.Join(root, ".ledger", "record.jsonl"), "")
	write(t, filepath.Join(root, ".ledger", "sessions", "2026-12-01.md"), "# 1 Dec 2026\n\n## The iPad key\n")
	write(t, filepath.Join(root, ".ledger", "research", "06-willow.md"), "report\n")
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	fake := gittest.New().
		Stdout(unmerged, "").
		Exit("rev-parse --verify --quiet --end-of-options HEAD^{commit}", 1).
		Stdout(hooksPath, ".githooks\n").
		Stdout(hooksDir, filepath.Join(root, ".git", "hooks")+"\n").
		Stdout("rev-parse --git-path rebase-merge --git-path rebase-apply", ".git/rebase-merge\n.git/rebase-apply\n")
	return &ledger{t: t, root: root, git: fake, writes: record.Format, migrator: migrate.Migrator{Migrations: migrate.Migrations()}}
}

const (
	unmerged  = "ls-files --unmerged --full-name -z -- :/"
	hooksPath = "config --get core.hooksPath"
	hooksDir  = "rev-parse --path-format=absolute --git-path hooks"
)

// run runs ledger with args and stdin in the project, as run does once its
// setup is done.
func (l *ledger) run(ctx context.Context, stdin string, args ...string) (code int, stdout, stderr string) {
	l.t.Helper()
	var out, errOut bytes.Buffer
	repo := fakeRepo{checkout: git.Checkout{TopLevel: l.root, CommonDir: filepath.Join(l.root, ".git")}}
	deps := cli.Deps{
		Open:        func(ctx context.Context) (project.Project, error) { return project.Open(ctx, repo, l.writes) },
		Locate:      func(ctx context.Context) (project.Project, error) { return project.Locate(ctx, repo, l.writes) },
		Now:         func() time.Time { return time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC) },
		Out:         &out,
		ReadFile:    func(name string) ([]byte, error) { return fs.ReadFile(os.DirFS(l.root), name) },
		Checker:     check.Checker{Git: l.git},
		Renumberer:  renumber.Renumberer{Git: l.git},
		Initialiser: setup.Initialiser{Git: l.git, Format: l.writes},
		Guard:       claudehooks.Guard{Git: l.git, Format: l.writes},
		Git:         l.git,
		Migrator:    l.migrator,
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

// fakeRepo is git finding the checkout, or failing to.
type fakeRepo struct {
	checkout git.Checkout
	err      error
}

func (f fakeRepo) Locate(context.Context) (git.Checkout, error) { return f.checkout, f.err }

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
