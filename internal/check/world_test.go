package check

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

const said = "sessions/2026-12-01.md#the-ipad-key"

// newProject is a project with these settings, its files on disk beside the
// trees the tests judge.
func newProject(t *testing.T, toml string) project.Project {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".ledger.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := project.Open(t.Context(), locator{root: root}, record.Format)
	if err != nil {
		t.Fatalf("project.Open() error = %v", err)
	}
	return p
}

const leeOwns = "format = 1\nowner = \"Lee\"\npeople = [\"Dalia\"]\n"

// locator is git finding the checkout at root.
type locator struct{ root string }

func (l locator) Locate(context.Context) (git.Checkout, error) {
	return git.Checkout{TopLevel: l.root, CommonDir: filepath.Join(l.root, ".git")}, nil
}

func (locator) Holds(context.Context, string, string) (bool, error) { return false, nil }

func (locator) BranchHolding(context.Context, string) (string, bool, error) { return "", false, nil }

// mapTree is a map of files that lists every file it holds, as a tree a
// check judges does.
type mapTree struct{ fstest.MapFS }

func (m mapTree) Files() []string { return slices.Sorted(maps.Keys(m.MapFS)) }

func (m mapTree) Holds(p string) bool {
	return slices.ContainsFunc(m.Files(), func(f string) bool { return p == "." || f == p || strings.HasPrefix(f, p+"/") })
}

func (mapTree) Links() []git.Link { return nil }

func (mapTree) Target(p string) string { return p }

// inCommit is what judge reads of tree, held as a commit of the project p
// holds it.
func inCommit(p project.Project, tree fstest.MapFS) subjectView {
	mainHere := gittest.New().Stdout("remote", "").
		Stdout("rev-parse --verify --quiet --end-of-options HEAD^{commit}", "2222222222222222222222222222222222222222\n").
		Stdout("rev-parse --verify --quiet --end-of-options refs/heads/main^{commit}", "1111111111111111111111111111111111111111\n")
	return subjectView{repo: git.Repo{Runner: mainHere}, tree: mapTree{tree}, holdings: p.CommitHoldings(mapTree{tree}), p: p}
}

// midRebase is v with a rebase under way.
func midRebase(v subjectView) subjectView {
	v.rebasing = true
	return v
}

// ledgerTree is a tree holding the log of these lines, the session file and
// research report R6, then these files, each a path then its text.
func ledgerTree(log []string, kv ...string) fstest.MapFS {
	return files(append([]string{
		logPath, strings.Join(log, ""),
		sessionPath, session,
		".ledger/research/06-willow.md", "report\n",
	}, kv...)...)
}

// entry is a line of the log: these fields after its type, each a name, then
// its value as JSON. A name given again takes the later value, in the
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
	return "{" + strings.Join(parts, ",") + "}\n"
}

func q(s string) string { return fmt.Sprintf("%q", s) }

// made are an entry's fields that make an id: the id, the day and where it
// was said, by Lee in area a.
func made(id string, fields ...string) []string {
	return append([]string{"id", q(id), "date", q("2026-12-01"), "by", q("Lee"), "said", q(said), "area", q("a")}, fields...)
}

func dec(id string, fields ...string) string {
	return entry("decision", append(made(id, "title", q("t"), "text", q("x")), fields...)...)
}

func question(id string, fields ...string) string {
	return entry("question", append(made(id, "text", q("t")), fields...)...)
}

func finding(id string, fields ...string) string {
	return entry("finding", append(made(id, "by", q("Claude"), "text", q("t"), "known", q("read")), fields...)...)
}

func exp(id string, fields ...string) string {
	return entry("experiment", append(made(id, "by", q("Claude"), "title", q("t"), "question", q("q"), "method", q("m"), "status", q("planned")), fields...)...)
}

func change(kind string, fields ...string) string {
	return entry(kind, append([]string{"date", q("2026-12-01"), "by", q("Lee"), "said", q(said)}, fields...)...)
}
