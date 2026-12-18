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

// said is where the tests' entries were said, as JSON: a heading of Lee's
// session file of 1 Dec, at sessionPath.
const said = `{"day":"2026-12-01","person":"p4tq8n","heading":"the-ipad-key"}`

// newProject is a project with these settings, Lee and Dalia its people,
// its files on disk beside the trees the tests judge.
func newProject(t *testing.T, toml string) project.Project {
	t.Helper()
	return newProjectListing(t, toml, leeAndDalia)
}

// newProjectListing is a project of toml, its settings, whose people file is
// people.
func newProjectListing(t *testing.T, toml, people string) project.Project {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".ledger.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".ledger"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(peopleFile)), []byte(people), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := project.Open(t.Context(), locator{root: root}, record.Format)
	if err != nil {
		t.Fatalf("project.Open() error = %v", err)
	}
	return p
}

// The people of the projects the tests check, by id.
const (
	lee   = "p4tq8n"
	dalia = "p7dxw2"
)

// plainSettings are the settings of a project of this Ledger's format, its
// record kept plain.
var plainSettings = settingsWith("")

// settingsWith are the settings of a project of this Ledger's format, with
// these settings beside the format.
func settingsWith(settings string) string {
	return fmt.Sprintf("format = %d\n%s", record.Format, settings)
}

// peopleFile is where a project of this Ledger's format lists its people.
const peopleFile = ".ledger/people.toml"

// leeAndDalia lists Lee and Dalia as the people, as the projects the tests
// check do; leeAlone, Lee alone.
const (
	leeAndDalia = "people = [\n  { id = \"" + lee + "\", name = \"Lee\" },\n  { id = \"" + dalia + "\", name = \"Dalia\" },\n]\n"
	leeAlone    = "people = [\n  { id = \"" + lee + "\", name = \"Lee\" },\n]\n"
	// withNatashaLeft lists Lee and Dalia, and Natasha, who has left.
	withNatashaLeft = "people = [\n  { id = \"" + lee + "\", name = \"Lee\" },\n  { id = \"" + dalia + "\", name = \"Dalia\" },\n" +
		"  { id = \"" + natasha + "\", name = \"Natasha\", left = 2026-12-05 },\n]\n"
)

// natasha is one of the people who has left, where a project lists her.
const natasha = "p2ntsh"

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

// inCommit is what judge reads of tree, held as a commit of the project p,
// at p's format, holds it.
func inCommit(p project.Project, tree fstest.MapFS) subjectView {
	return inCommitOf(p, tree, gittest.New())
}

// inCommitOf is inCommit, in a repository git answers as fake does.
func inCommitOf(p project.Project, tree fstest.MapFS, fake *gittest.Runner) subjectView {
	return subjectView{tree: mapTree{tree}, holdings: p.CommitHoldings(fake, mapTree{tree}), p: p, format: p.Settings.Format}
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
	return append([]string{"id", q(id), "date", q("2026-12-01"), "by", q(lee), "said", said, "area", q("a")}, fields...)
}

func dec(id string, fields ...string) string {
	return entry("decision", append(made(id, "title", q("t"), "text", q("x")), fields...)...)
}

func question(id string, fields ...string) string {
	return entry("question", append(made(id, "text", q("t")), fields...)...)
}

func finding(id string, fields ...string) string {
	return entry("finding", append(made(id, "by", q("Claude"), "with", q(lee), "text", q("t"), "known", q("read")), fields...)...)
}

func exp(id string, fields ...string) string {
	return entry("experiment", append(made(id, "by", q("Claude"), "with", q(lee), "title", q("t"), "question", q("q"), "method", q("m"), "status", q("planned")), fields...)...)
}

func change(kind string, fields ...string) string {
	return entry(kind, append([]string{"date", q("2026-12-01"), "by", q(lee), "said", said}, fields...)...)
}
