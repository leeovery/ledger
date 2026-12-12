package check

import (
	"context"
	"errors"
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
	"github.com/leeovery/ledger/internal/githooks"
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

func (locator) BranchHolding(context.Context, string) (git.Holder, bool, error) {
	return git.Holder{}, false, nil
}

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
	mainHere := gittest.New().Stdout("remote", "").GitFolder("/work/shop/.git").
		Stdout("for-each-ref --format=%(refname) refs/heads", "refs/heads/feature\nrefs/heads/main\n").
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

func TestPushesHoldTheDefaultBranchElseMainOrMasterThePushShowsTheRemoteHolds(t *testing.T) {
	const (
		tip   = "1111111111111111111111111111111111111111"
		zeros = "0000000000000000000000000000000000000000"
	)
	// narrow is a clone of origin holding feature alone, so git names no
	// default branch.
	narrow := func() *gittest.Runner {
		return gittest.New().Stdout("remote", "origin\n").Exit("symbolic-ref --quiet refs/remotes/origin/HEAD", 1).GitFolder("/work/shop/.git").
			Stdout("for-each-ref --format=%(refname) refs/heads refs/remotes/origin", "refs/heads/feature\nrefs/remotes/origin/feature\n")
	}
	// to is an update of the ref named on origin, which holds tip there.
	to := func(name, tip string) githooks.RefUpdate {
		return githooks.RefUpdate{LocalRef: "refs/heads/feature", LocalSHA: "2222222222222222222222222222222222222222", RemoteRef: "refs/heads/" + name, RemoteSHA: tip}
	}
	tests := []struct {
		name    string
		fake    *gittest.Runner
		updates []githooks.RefUpdate
		held    []bool // whether each update's push is held
	}{
		{
			name: "the default branch git names, not main",
			fake: gittest.New().Stdout("remote", "origin\n").Stdout("symbolic-ref --quiet refs/remotes/origin/HEAD", "refs/remotes/origin/trunk\n").
				Stdout("rev-parse --verify --quiet --end-of-options refs/heads/trunk^{commit}", tip+"\n"),
			updates: []githooks.RefUpdate{to("main", tip), to("trunk", tip)},
			held:    []bool{false, true},
		},
		{
			name: "main, where origin's HEAD names a branch neither origin nor this clone holds",
			fake: narrow().Stdout("symbolic-ref --quiet refs/remotes/origin/HEAD", "refs/remotes/origin/master\n").
				Exit("rev-parse --verify --quiet --end-of-options refs/heads/master^{commit}", 1).
				Exit("rev-parse --verify --quiet --end-of-options refs/remotes/origin/master^{commit}", 1),
			updates: []githooks.RefUpdate{to("main", tip)},
			held:    []bool{true},
		},
		{name: "main, where git names none and the push shows origin holds it", fake: narrow(), updates: []githooks.RefUpdate{to("main", tip)}, held: []bool{true}},
		{name: "master, where git names none and the push shows origin holds it", fake: narrow(), updates: []githooks.RefUpdate{to("master", tip)}, held: []bool{true}},
		{
			name:    "main before master, where the push shows origin holds both",
			fake:    narrow(),
			updates: []githooks.RefUpdate{to("master", tip), to("main", tip)},
			held:    []bool{false, true},
		},
		{name: "none, where the push makes main on origin", fake: narrow(), updates: []githooks.RefUpdate{to("main", zeros)}, held: []bool{false}},
		{name: "none, where the push shows neither main nor master", fake: narrow(), updates: []githooks.RefUpdate{to("feature", tip)}, held: []bool{false}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pushes, err := Pushes(t.Context(), git.Repo{Runner: tt.fake}, "origin", tt.updates)

			held := make([]bool, len(pushes))
			for i, p := range pushes {
				held[i] = p.Held()
			}
			if err != nil || !slices.Equal(held, tt.held) {
				t.Errorf("Pushes(%+v) held %v, %v; want %v", tt.updates, held, err, tt.held)
			}
		})
	}
}

func TestAPushHeldIsCheckedAgainstTheRemoteAndAnyOtherAsItsCommitAlone(t *testing.T) {
	fake := gittest.New().Stdout("remote", "origin\n").Stdout("symbolic-ref --quiet refs/remotes/origin/HEAD", "refs/remotes/origin/main\n").
		Stdout("rev-parse --verify --quiet --end-of-options refs/heads/main^{commit}", "1111111111111111111111111111111111111111\n")
	updates := []githooks.RefUpdate{
		{LocalSHA: "aaaa", RemoteRef: "refs/heads/main", RemoteSHA: "bbbb"},
		{LocalSHA: "cccc", RemoteRef: "refs/heads/feature", RemoteSHA: "dddd"},
	}

	pushes, err := Pushes(t.Context(), git.Repo{Runner: fake}, "origin", updates)

	if err != nil || len(pushes) != 2 {
		t.Fatalf("Pushes() = %+v, %v; want two", pushes, err)
	}
	if got := pushes[0].Subject(); got.rev != "aaaa" || got.push == nil || got.push.heldAt != "refs/heads/main" {
		t.Errorf("Subject() of a push to main = %+v; want aaaa held to origin's main", got)
	}
	if got := pushes[1].Subject(); got.rev != "cccc" || got.push == nil || got.push.Held() || pushes[1].Local() != "cccc" {
		t.Errorf("Subject() of a push to feature = %+v; want cccc, judged alone", got)
	}
}

func TestCheckRefusesAPushPushesDidntMake(t *testing.T) {
	_, err := Checker{Git: gittest.New()}.Check(t.Context(), newProject(t, leeOwns), Push{}.Subject())

	if !errors.Is(err, errUnmadePush) {
		t.Errorf("Check() of a push Pushes didn't make = %v; want %v, never the working tree checked", err, errUnmadePush)
	}
}
