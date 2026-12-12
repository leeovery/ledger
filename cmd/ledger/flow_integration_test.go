//go:build integration

package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/githooks"
)

// TestMain runs this test binary as ledger where it is run by that name,
// through the link isolate puts on the PATH, as git's hooks run it.
func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) == "ledger" {
		os.Exit(run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

const (
	sessionFile = ".ledger/sessions/2026-12-01.md"
	logFile     = ".ledger/record.jsonl"
)

// flow is a repository with its git hooks turned on, the ledger they run
// this test binary, and a remote it pushes to.
type flow struct {
	t      *testing.T
	root   string
	remote string
}

func newFlow(t *testing.T) *flow {
	t.Helper()
	return newFlowOn(t, "main", "origin")
}

// newFlowOn is a flow whose default branch is branch, its remote by the
// name remote.
func newFlowOn(t *testing.T, branch, remote string) *flow {
	t.Helper()
	call := githooks.Call{Binary: isolate(t)}
	t.Setenv("GIT_EDITOR", "true")
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := &flow{t: t, root: root, remote: filepath.Join(t.TempDir(), "origin.git")}
	f.git("init", "-q", "--bare", f.remote)
	f.git("init", "-q", "-b", branch)
	for _, kv := range [][2]string{{"user.name", "t"}, {"user.email", "t@t"}} {
		f.git("config", kv[0], kv[1])
	}
	f.git("remote", "add", remote, f.remote)
	for _, name := range githooks.Names() {
		write(t, filepath.Join(root, ".git", "hooks", name), call.Script(name))
		if err := os.Chmod(filepath.Join(root, ".git", "hooks", name), githooks.Perm); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(root, ".ledger.toml"), "format = 1\nowner = \"Lee\"\n")
	write(t, filepath.Join(root, sessionFile), "# 1 Dec 2026\n\n## The iPad key\n\nTalk.\n")
	t.Chdir(root)
	return f
}

func (f *flow) git(args ...string) string {
	f.t.Helper()
	out, err := f.gitMay(args...)
	if err != nil {
		f.t.Fatalf("git %q: %v\n%s", args, err, out)
	}
	return out
}

func (f *flow) gitMay(args ...string) (string, error) {
	cmd := exec.CommandContext(f.t.Context(), "git", args...)
	cmd.Dir = f.root
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (f *flow) read(name string) string {
	f.t.Helper()
	data, err := os.ReadFile(filepath.Join(f.root, name))
	if err != nil {
		f.t.Fatal(err)
	}
	return string(data)
}

func (f *flow) append(name, text string) {
	f.t.Helper()
	write(f.t, filepath.Join(f.root, name), f.read(name)+text)
}

// decide adds a decision titled title, said under the heading slug, with
// the fields given after, as JSON.
func (f *flow) decide(title, slug, more string) {
	f.t.Helper()
	input := `{"type":"decision","by":"Lee","said":"sessions/2026-12-01.md#` + slug + `","area":"a","title":"` + title + `","text":"x"` + more + `}`
	if code, stdout, stderr := ledger(f.t, input, "add"); code != 0 {
		f.t.Fatalf("ledger add %s = %d, stdout %q, stderr %q", input, code, stdout, stderr)
	}
}

// commit commits everything, with the hooks turned on.
func (f *flow) commit(message string) {
	f.t.Helper()
	f.git("add", "-A")
	f.git("commit", "-q", "-m", message)
}

// rebasing reports whether a rebase is under way.
func (f *flow) rebasing() bool {
	f.t.Helper()
	for _, state := range []string{"rebase-merge", "rebase-apply"} {
		p := strings.TrimSpace(f.git("rev-parse", "--git-path", state))
		if !filepath.IsAbs(p) {
			p = filepath.Join(f.root, p)
		}
		_, err := os.Stat(p)
		if err == nil {
			return true
		}
		if !errors.Is(err, fs.ErrNotExist) {
			f.t.Fatal(err)
		}
	}
	return false
}

// keepBothSides resolves each conflict as Ledger's practice does: the
// default branch's lines first, then the branch's, those the commit being
// replayed holds after the lines it shares with the text it was made on.
func (f *flow) keepBothSides() {
	f.t.Helper()
	for p := range strings.SplitSeq(strings.Trim(f.git("diff", "--name-only", "--diff-filter=U"), "\n"), "\n") {
		if p == "" {
			continue
		}
		base, ours, theirs := f.git("show", ":1:"+p), f.git("show", ":2:"+p), f.git("show", ":3:"+p)
		write(f.t, filepath.Join(f.root, p), ours+afterShared(base, theirs))
		f.git("add", p)
	}
}

// afterShared are the lines of theirs after those it opens with that base
// opens with too.
func afterShared(base, theirs string) string {
	b, t := strings.SplitAfter(base, "\n"), strings.SplitAfter(theirs, "\n")
	n := 0
	for n < len(b) && n < len(t) && b[n] == t[n] && b[n] != "" {
		n++
	}
	return strings.Join(t[n:], "")
}

// rebaseKeepingBothSides rebases the branch onto onto, resolving each
// conflict as the practice does.
func (f *flow) rebaseKeepingBothSides(onto string) {
	f.t.Helper()
	_, _ = f.gitMay("rebase", "-q", onto) // may stop on a conflict, as it means to
	f.continueKeepingBothSides()
}

// continueKeepingBothSides finishes a rebase, resolving each conflict as the
// practice does.
func (f *flow) continueKeepingBothSides() {
	f.t.Helper()
	for f.rebasing() {
		f.keepBothSides()
		if out, err := f.gitMay("rebase", "--continue"); err != nil && !f.rebasing() {
			f.t.Fatalf("git rebase --continue: %v\n%s", err, out)
		}
	}
}

// otherPushes has someone else push a decision to main, with this id and
// title, then fetches it.
func (f *flow) otherPushes(id, title string) {
	f.t.Helper()
	other := filepath.Join(f.t.TempDir(), "other")
	f.git("clone", "-q", "-b", "main", f.remote, other)
	for _, kv := range [][2]string{{"user.name", "t"}, {"user.email", "t@t"}} {
		f.git("-C", other, "config", kv[0], kv[1])
	}
	log := filepath.Join(other, logFile)
	data, err := os.ReadFile(log)
	if err != nil {
		f.t.Fatal(err)
	}
	write(f.t, log, string(data)+`{"type":"decision","id":"`+id+`","date":"2026-12-11","by":"Lee","said":"sessions/2026-12-01.md#the-ipad-key","area":"a","title":"`+title+`","text":"x"}`+"\n")
	f.git("-C", other, "commit", "-qam", title)
	f.git("-C", other, "push", "-q", "origin", "main")
	f.git("fetch", "-q", "origin")
}

// pushedLog is the log main holds on the remote.
func (f *flow) pushedLog() string {
	f.t.Helper()
	return f.git("-C", f.remote, "show", "main:"+logFile)
}

// keepBothSidesBranchFirst resolves each conflict against the practice: the
// branch's lines first, then the default branch's.
func (f *flow) keepBothSidesBranchFirst() {
	f.t.Helper()
	for p := range strings.SplitSeq(strings.Trim(f.git("diff", "--name-only", "--diff-filter=U"), "\n"), "\n") {
		base, ours, theirs := f.git("show", ":1:"+p), f.git("show", ":2:"+p), f.git("show", ":3:"+p)
		write(f.t, filepath.Join(f.root, p), theirs+afterShared(base, ours))
		f.git("add", p)
	}
}

// branchOfCommits sets up main with D1, then a branch, feature, of n
// commits: the first adds its own D2 under a heading naming it, each after
// adds a decision relying on the one before, and the last a point on the
// product page citing the first and the last. Main then adds its own D2
// under a heading of its own, and pushes.
func branchOfCommits(t *testing.T, n int) *flow {
	t.Helper()
	f := newFlow(t)
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	f.git("push", "-q", "origin", "main")
	f.git("checkout", "-q", "-b", "feature")
	f.append(sessionFile, "\n## Why D2 won\n\nThe branch chose D2.\n")
	for i := 1; i <= n; i++ {
		id := "D" + strconv.Itoa(i+1)
		if i == 1 {
			f.decide("the branch's", "why-d2-won", "")
		} else {
			f.decide("step "+strconv.Itoa(i), "why-d2-won", `,"relies_on":["D`+strconv.Itoa(i)+`"]`)
		}
		if i == n {
			write(t, filepath.Join(f.root, ".ledger", "product.md"), "- The branch's point (D2, "+id+").\n")
		}
		f.commit("the branch's " + id)
	}
	f.git("checkout", "-q", "main")
	f.append(sessionFile, "\n## Main's choice\n\nMain chose D2.\n")
	f.decide("main's", "mains-choice", "")
	f.commit("main's D2")
	f.git("push", "-q", "origin", "main")
	f.git("checkout", "-q", "feature")
	return f
}

func TestTheHooksBlockACommitTheCheckRefuses(t *testing.T) {
	f := newFlow(t)
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	write(t, filepath.Join(f.root, logFile), strings.Replace(f.read(logFile), "first", "changed", 1))
	f.git("add", "-A")

	out, err := f.gitMay("commit", "-q", "-m", "rewrite D1")

	if err == nil || !strings.Contains(out, "changes what HEAD holds") {
		t.Errorf("git commit of a rewritten log line = %v, %q; want the pre-commit hook to refuse it", err, out)
	}
}

func TestARebasedBranchRenumbersOnceAndCommitsThroughTheHooks(t *testing.T) {
	for _, n := range []int{1, 3} {
		t.Run(map[int]string{1: "a branch of one commit", 3: "a branch of three commits"}[n], func(t *testing.T) {
			f := branchOfCommits(t, n)
			page := f.read(".ledger/product.md")
			id := "D" + strconv.Itoa(n+1) // the branch's last, which its page line cites beside D2

			_, _ = f.gitMay("rebase", "-q", "origin/main") // stops on the log's conflict, as it means to
			if !f.rebasing() {
				t.Fatal("the rebase didn't stop on a conflict")
			}
			if code, _, stderr := ledger(t, "", "renumber"); code != 1 || !strings.Contains(stderr, "a rebase is under way") {
				t.Errorf("ledger renumber mid-rebase = %d, stderr %q; want it refused", code, stderr)
			}
			f.keepBothSides()
			f.git("commit", "-q", "--no-edit") // a person may finish a step so, which runs the pre-commit hook mid-rebase
			f.continueKeepingBothSides()
			if code, _, _ := ledger(t, "", "check"); code != 1 {
				t.Errorf("ledger check after the rebase = %d, want 1: the branch's D2 clashes", code)
			}

			code, stdout, stderr := ledger(t, "", "renumber")
			if code != 0 || !strings.HasPrefix(stdout, "D2 is now D3\n") || !strings.Contains(stdout, ".ledger/product.md:1: "+askD2(id)) {
				t.Fatalf("ledger renumber = %d, stdout %q, stderr %q; want D2 moved to D3, and the branch's page line asked about", code, stdout, stderr)
			}
			if got := f.read(".ledger/product.md"); got != page {
				t.Errorf("renumber rewrote the product page to %q", got)
			}
			repeated := "renumbered already, not yet committed, so nothing was written; until the log is committed, renumber repeats its moves and questions:\n"
			if code, again, _ := ledger(t, "", "renumber"); code != 0 || again != repeated+stdout {
				t.Errorf("ledger renumber again, not committed = %d, stdout %q; want 0 and %q", code, again, repeated+stdout)
			}
			code, stdout, _ = ledger(t, "", "check")
			if code != 0 || !strings.Contains(stdout, ".ledger/record.jsonl: renumbered, not yet committed: D2 is now D3") ||
				!strings.Contains(stdout, ".ledger/product.md:1: renumbered: "+askD2(id)) {
				t.Errorf("ledger check, the renumbering not committed = %d, stdout %q; want 0, reporting the move and the question", code, stdout)
			}
			f.otherPushes("D3", "main's next")
			f.git("add", "-A")
			if code, stdout, stderr := ledger(t, "", "check", "--staged"); code != 0 || strings.Contains(stdout, "renumbered") {
				t.Errorf("ledger check --staged of the renumbering, main moved on = %d, stdout %q, stderr %q; want 0, "+
					"and nothing said of the renumbering the commit ends", code, stdout, stderr)
			}
			f.commit("renumber")
			if code, stdout, stderr := ledger(t, "", "check", "--commit", "HEAD"); code != 0 {
				t.Errorf("ledger check --commit HEAD = %d, stdout %q, stderr %q; want 0", code, stdout, stderr)
			}
			if _, stdout, _ := ledger(t, "", "check"); strings.Contains(stdout, "renumbered") {
				t.Errorf("ledger check once the renumbering is committed = %q, want nothing said of it", stdout)
			}
			f.git("push", "-q", "origin", "feature")
			want := "nothing to renumber: each of the branch's own entries takes the next free id already\n"
			if code, stdout, _ := ledger(t, "", "renumber"); code != 0 || stdout != want {
				t.Errorf("ledger renumber again = %d, stdout %q; want 0 and %q", code, stdout, want)
			}
		})
	}
}

// askD2 is how renumber asks about the branch's page line citing D2 and id,
// once D2 has moved to D3.
func askD2(id string) string {
	if id == "D2" {
		return "it mentions D2 more than once: does any of them mean the branch's entry, now D3?"
	}
	return "does D2 here mean the branch's entry, now D3?"
}

func TestARebaseThatReplaysARenumberingIsRefusedUntilTheBranchIsSquashed(t *testing.T) {
	f := branchOfCommits(t, 2)
	f.rebaseKeepingBothSides("origin/main")
	if code, stdout, stderr := ledger(t, "", "renumber"); code != 0 {
		t.Fatalf("ledger renumber = %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	f.commit("renumber")
	f.otherPushes("D3", "main's next")

	f.rebaseKeepingBothSides("origin/main")
	code, _, stderr := ledger(t, "", "renumber")
	if code != 1 || !strings.Contains(stderr, "squash the branch into one commit") {
		t.Fatalf("ledger renumber of a rebase that replayed the renumbering = %d, stderr %q; want the squash advice", code, stderr)
	}

	f.git("reset", "-q", "--hard", "ORIG_HEAD")
	f.git("reset", "-q", "--soft", strings.TrimSpace(f.git("merge-base", "HEAD", "origin/main")))
	f.commit("the branch, squashed")
	f.rebaseKeepingBothSides("origin/main")
	if code, stdout, stderr := ledger(t, "", "renumber"); code != 0 || !strings.HasPrefix(stdout, "D3 is now D4\nD4 is now D5\n") {
		t.Fatalf("ledger renumber of the squashed branch = %d, stdout %q, stderr %q; want its D3 and D4 moved on past main's D3", code, stdout, stderr)
	}
	f.commit("renumber")
	if code, stdout, stderr := ledger(t, "", "check", "--commit", "HEAD"); code != 0 {
		t.Errorf("ledger check --commit HEAD = %d, stdout %q, stderr %q; want 0", code, stdout, stderr)
	}
}

// onMainBehindWhatWasPushed is main with D1 pushed, then the remote's D2,
// pushed by someone else, and this clone's own D2, committed, not pushed.
func onMainBehindWhatWasPushed(t *testing.T) *flow {
	t.Helper()
	f := newFlow(t)
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	f.git("push", "-q", "origin", "main")
	f.otherPushes("D2", "pushed")
	f.decide("mine", "the-ipad-key", "")
	f.commit("my D2")
	return f
}

func TestAPullRebaseOnMainThatPutsItsOwnLineFirstIsRefusedAndNeverPushed(t *testing.T) {
	f := onMainBehindWhatWasPushed(t)
	pushed := f.pushedLog()

	_, _ = f.gitMay("pull", "-q", "--rebase", "origin", "main") // stops on the log's conflict, as it means to
	f.keepBothSidesBranchFirst()
	if out, err := f.gitMay("rebase", "--continue"); err != nil || f.rebasing() {
		t.Fatalf("git rebase --continue = %v, %q", err, out)
	}

	code, stdout, _ := ledger(t, "", "check")
	if code != 1 || !strings.Contains(stdout, "changes what origin/main holds") {
		t.Errorf("ledger check = %d, stdout %q; want what was pushed held", code, stdout)
	}
	if out, err := f.gitMay("push", "-q", "origin", "main"); err == nil || !strings.Contains(out, "changes what origin/main holds") {
		t.Errorf("git push = %v, %q; want the pre-push hook to refuse it", err, out)
	}
	if got := f.pushedLog(); got != pushed {
		t.Errorf("the remote's log reads\n%s\nwant it as pushed\n%s", got, pushed)
	}
}

func TestAPullRebaseOnMainRenumbersAgainstWhatWasPushed(t *testing.T) {
	f := onMainBehindWhatWasPushed(t)

	_, _ = f.gitMay("pull", "-q", "--rebase", "origin", "main") // stops on the log's conflict, as it means to
	f.continueKeepingBothSides()
	if code, _, _ := ledger(t, "", "check"); code != 1 {
		t.Errorf("ledger check after the pull = %d, want 1: the two D2s clash", code)
	}
	if code, stdout, stderr := ledger(t, "", "renumber"); code != 0 || stdout != "D2 is now D3\n.ledger/record.jsonl:3: rewritten: D2 is now D3\n" {
		t.Fatalf("ledger renumber = %d, stdout %q, stderr %q; want this clone's D2 moved to D3", code, stdout, stderr)
	}
	f.commit("renumber")

	if out, err := f.gitMay("push", "-q", "origin", "main"); err != nil {
		t.Fatalf("git push = %v, %q", err, out)
	}
	if got := f.pushedLog(); !strings.Contains(got, `"id":"D3"`) || !strings.Contains(got, `"title":"mine"`) {
		t.Errorf("the remote's log reads\n%s\nwant this clone's decision as D3", got)
	}
}

func TestAPushedLineEditedOnMainWithNoHooksIsRefusedByThePush(t *testing.T) {
	f := newFlow(t)
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	f.git("push", "-q", "origin", "main")
	pushed := f.pushedLog()
	write(t, filepath.Join(f.root, logFile), strings.Replace(pushed, "first", "changed", 1))
	f.git("commit", "-qam", "rewrite D1", "--no-verify")

	out, err := f.gitMay("push", "-q", "origin", "main")

	if err == nil || !strings.Contains(out, "changes what origin/main holds") {
		t.Errorf("git push of a rewritten pushed line = %v, %q; want the pre-push hook to refuse it", err, out)
	}
	if got := f.pushedLog(); got != pushed {
		t.Errorf("the remote's log reads\n%s\nwant it as pushed\n%s", got, pushed)
	}
}

func TestABranchRebasedOntoALocalMainAheadCommitsThroughAFetch(t *testing.T) {
	f := newFlow(t)
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	f.git("push", "-q", "origin", "main")
	f.git("checkout", "-q", "-b", "feature")
	f.decide("the branch's", "the-ipad-key", "")
	f.commit("the branch's D2")
	f.git("checkout", "-q", "main")
	f.decide("main's, not yet pushed", "the-ipad-key", "")
	f.commit("main's D2")
	f.git("checkout", "-q", "feature")
	f.rebaseKeepingBothSides("main")

	if code, stdout, stderr := ledger(t, "", "renumber"); code != 0 || !strings.HasPrefix(stdout, "D2 is now D3\n") {
		t.Fatalf("ledger renumber = %d, stdout %q, stderr %q; want the branch's D2 moved past main's", code, stdout, stderr)
	}
	f.otherPushes("D2", "someone else's")
	f.commit("renumber")

	if code, stdout, stderr := ledger(t, "", "check", "--commit", "HEAD"); code != 0 {
		t.Errorf("ledger check --commit HEAD = %d, stdout %q, stderr %q; want 0", code, stdout, stderr)
	}
	if out, err := f.gitMay("push", "-q", "origin", "feature"); err != nil {
		t.Errorf("git push of the branch = %v, %q", err, out)
	}
}

func TestPushingABranchAndATagFromBeforeLedgerPasses(t *testing.T) {
	f := newFlow(t)
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	f.git("push", "-q", "origin", "main")
	old := strings.TrimSpace(f.git("commit-tree", "-m", "code from before Ledger", strings.TrimSpace(f.git("mktree"))))
	f.git("branch", "code", old)
	f.git("tag", "v0", old)

	if out, err := f.gitMay("push", "-q", "origin", "code", "--tags"); err != nil {
		t.Errorf("git push of a branch and a tag holding no .ledger.toml = %v, %q; want them passed", err, out)
	}
}

func TestPushingATagOfATreeOrABlobPasses(t *testing.T) {
	f := newFlow(t)
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	f.git("push", "-q", "origin", "main")
	f.git("tag", "-a", "-m", "the tree", "tree", "HEAD^{tree}")
	f.git("tag", "-a", "-m", "the settings", "blob", "HEAD:.ledger.toml")

	if out, err := f.gitMay("push", "-q", "origin", "tree", "blob"); err != nil {
		t.Errorf("git push of tags of a tree and a blob = %v, %q; want them passed", err, out)
	}
}

func TestOnMainAFetchBetweenRenumberingAndCommittingChangesNothing(t *testing.T) {
	f := onMainBehindWhatWasPushed(t)
	_, _ = f.gitMay("pull", "-q", "--rebase", "origin", "main") // stops on the log's conflict, as it means to
	f.continueKeepingBothSides()
	if code, stdout, stderr := ledger(t, "", "renumber"); code != 0 || !strings.HasPrefix(stdout, "D2 is now D3\n") {
		t.Fatalf("ledger renumber = %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	f.otherPushes("D3", "pushed again")
	f.git("add", "-A")

	if code, stdout, stderr := ledger(t, "", "check", "--staged"); code != 0 {
		t.Errorf("ledger check --staged after origin/main moved on = %d, stdout %q, stderr %q; want 0", code, stdout, stderr)
	}
	f.commit("renumber")
}

func TestAWorktreeBranchRenumbersAfterAFetchWithAStaleLocalMain(t *testing.T) {
	f := newFlow(t)
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	f.git("push", "-q", "origin", "main")
	wt := filepath.Join(t.TempDir(), "feature")
	f.git("worktree", "add", "-q", "-b", "feature", wt, "main")
	f.otherPushes("D2", "someone's")
	t.Chdir(wt)
	w := &flow{t: t, root: wt, remote: f.remote}
	w.decide("mine", "the-ipad-key", "")
	w.commit("my D2")
	w.rebaseKeepingBothSides("origin/main")

	w.otherPushes("D3", "someone's next")

	if code, stdout, stderr := ledger(t, "", "renumber"); code != 0 || stdout != "D2 is now D3\n.ledger/record.jsonl:3: rewritten: D2 is now D3\n" {
		t.Fatalf("ledger renumber, main stale and origin/main moved on = %d, stdout %q, stderr %q; want my D2 moved to D3", code, stdout, stderr)
	}
	w.commit("renumber")
	if code, stdout, stderr := ledger(t, "", "check", "--commit", "HEAD"); code != 0 {
		t.Errorf("ledger check --commit HEAD = %d, stdout %q, stderr %q; want 0", code, stdout, stderr)
	}
}

func TestForcePushingRewrittenHistoryOfMainIsRefused(t *testing.T) {
	f := newFlow(t)
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	f.decide("second", "the-ipad-key", "")
	f.commit("D2")
	if out, err := f.gitMay("push", "-q", "origin", "main"); err != nil {
		t.Fatalf("an ordinary push of main = %v, %q; want it passed", err, out)
	}
	pushed := f.pushedLog()
	f.git("reset", "-q", "--soft", "HEAD~1")
	write(t, filepath.Join(f.root, logFile), strings.Replace(pushed, "second", "rewritten", 1))
	f.commit("D2, rewritten")

	out, err := f.gitMay("push", "-q", "--force", "origin", "main")

	named := "pre-push: pushing refs/heads/main (" + strings.TrimSpace(f.git("rev-parse", "HEAD")) + ") to refs/heads/main fails ledger check"
	if err == nil || !strings.Contains(out, "changes what origin/main holds") || !strings.Contains(out, named) {
		t.Errorf("git push --force of main's rewritten history = %v, %q; want the pre-push hook to refuse it, saying %q", err, out, named)
	}
	if got := f.pushedLog(); got != pushed {
		t.Errorf("the remote's log reads\n%s\nwant it as pushed\n%s", got, pushed)
	}
}

func TestForcePushingRewrittenHistoryOfMainFromANarrowCloneIsRefused(t *testing.T) {
	tests := []struct {
		name string
		args []string // git clone's, narrowing it to feature
	}{
		{name: "a single-branch clone", args: []string{"--single-branch"}},
		{name: "a shallow clone", args: []string{"--depth", "1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFlow(t)
			f.decide("first", "the-ipad-key", "")
			f.commit("D1")
			f.decide("second", "the-ipad-key", "")
			f.commit("D2")
			f.git("push", "-q", "origin", "main", "main:feature")
			pushed := f.pushedLog()
			clone := f.narrowClone("feature", tt.args...)
			write(t, filepath.Join(clone, logFile), strings.Replace(pushed, "second", "rewritten", 1))
			f.git("-C", clone, "commit", "-q", "--amend", "-am", "D2, rewritten", "--no-verify")

			out, err := f.gitMay("-C", clone, "push", "-q", "--force", "origin", "HEAD:main")

			if err == nil || !strings.Contains(out, "changes what origin/main holds") {
				t.Errorf("git push --force of main's rewritten history from %s = %v, %q; want the pre-push hook to refuse it", tt.name, err, out)
			}
			if got := f.pushedLog(); got != pushed {
				t.Errorf("the remote's log reads\n%s\nwant it as pushed\n%s", got, pushed)
			}
		})
	}
}

// narrowClone is a clone of the remote holding branch alone, made with git
// clone given args, Ledger's git hooks on in it as in this checkout.
func (f *flow) narrowClone(branch string, args ...string) string {
	f.t.Helper()
	clone := filepath.Join(f.t.TempDir(), "narrow")
	f.git(append(append([]string{"clone", "-q", "--branch", branch}, args...), "file://"+f.remote, clone)...)
	for _, kv := range [][2]string{{"user.name", "t"}, {"user.email", "t@t"}} {
		f.git("-C", clone, "config", kv[0], kv[1])
	}
	for _, name := range githooks.Names() {
		hook := filepath.Join(clone, ".git", "hooks", name)
		write(f.t, hook, f.read(filepath.Join(".git", "hooks", name)))
		if err := os.Chmod(hook, githooks.Perm); err != nil {
			f.t.Fatal(err)
		}
	}
	return clone
}

func TestABareRepositoryNamedDotGitIsSetUpAndHoldsWhatWasPushed(t *testing.T) {
	isolate(t)
	t.Setenv("GIT_EDITOR", "true")
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	origin, src, bare := filepath.Join(dir, "origin.git"), filepath.Join(dir, "src"), filepath.Join(dir, "proj", ".git")
	gitIn(t, dir, "init", "-q", "--bare", "-b", "main", origin)
	gitIn(t, dir, "init", "-q", "-b", "main", src)
	gitIn(t, src, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "start")
	gitIn(t, src, "push", "-q", origin, "main")
	gitIn(t, dir, "clone", "-q", "--bare", origin, bare)
	for _, kv := range [][2]string{{"user.name", "t"}, {"user.email", "t@t"}} {
		gitIn(t, bare, "config", kv[0], kv[1])
	}
	main := filepath.Join(dir, "proj", "main")
	gitIn(t, bare, "worktree", "add", "-q", main, "main")
	t.Chdir(main)

	code, stdout, stderr := ledger(t, "", "setup")
	where := "of a bare repository, which has no main checkout; init runs in the worktree on the default branch, main, checked out at " + main
	if code != 0 || !strings.Contains(stdout, where) {
		t.Fatalf("ledger setup = %d, stderr %q:\n%s\nwant it to say %q", code, stderr, stdout, where)
	}
	if code, stdout, stderr := ledger(t, "", "init", "--owner", "Lee"); code != 0 {
		t.Fatalf("ledger init = %d, stdout %q, stderr %q; want it set up", code, stdout, stderr)
	}
	f := &flow{t: t, root: main, remote: origin}
	write(t, filepath.Join(main, sessionFile), "# 1 Dec 2026\n\n## The iPad key\n\nTalk.\n")
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	f.decide("second", "the-ipad-key", "")
	f.commit("D2")
	f.git("push", "-q", "origin", "main")
	if code, stdout, stderr := ledger(t, "", "check"); code != 0 {
		t.Errorf("ledger check = %d, stdout %q, stderr %q; want it passed", code, stdout, stderr)
	}
	pushed := f.pushedLog()
	write(t, filepath.Join(main, logFile), strings.Replace(pushed, "second", "rewritten", 1))
	f.git("commit", "-q", "--amend", "-am", "D2, rewritten", "--no-verify")

	out, err := f.gitMay("push", "-q", "--force", "origin", "main")

	if err == nil || !strings.Contains(out, "changes what origin/main holds") {
		t.Errorf("git push --force of main's rewritten history = %v, %q; want the pre-push hook to refuse it", err, out)
	}
	if got := f.pushedLog(); got != pushed {
		t.Errorf("the remote's log reads\n%s\nwant it as pushed\n%s", got, pushed)
	}
}

func TestForcePushingRewrittenMainIsRefusedWhereOriginsHEADStillNamesARenamedMaster(t *testing.T) {
	f := newFlowOn(t, "master", "origin")
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	f.decide("second", "the-ipad-key", "")
	f.commit("D2")
	f.git("push", "-q", "-u", "origin", "master")
	f.git("remote", "set-head", "origin", "master")
	f.git("-C", f.remote, "branch", "-m", "master", "main")
	f.git("-C", f.remote, "symbolic-ref", "HEAD", "refs/heads/main")
	f.git("branch", "-m", "master", "main")
	f.git("fetch", "-q", "--prune", "origin")
	f.git("branch", "-q", "-u", "origin/main", "main")
	if head := strings.TrimSpace(f.git("symbolic-ref", "refs/remotes/origin/HEAD")); head != "refs/remotes/origin/master" {
		t.Fatalf("origin/HEAD = %q; want it left naming the renamed master", head)
	}
	pushed := f.pushedLog()
	write(t, filepath.Join(f.root, logFile), strings.Replace(pushed, "second", "rewritten", 1))
	f.git("commit", "-q", "--amend", "-am", "D2, rewritten", "--no-verify")

	out, err := f.gitMay("push", "-q", "--force", "origin", "main")

	if err == nil || !strings.Contains(out, "changes what origin/main holds") {
		t.Errorf("git push --force of main's rewritten history, origin/HEAD stale = %v, %q; want the pre-push hook to refuse it", err, out)
	}
	if got := f.pushedLog(); got != pushed {
		t.Errorf("the remote's log reads\n%s\nwant it as pushed\n%s", got, pushed)
	}
}

func TestForcePushingADesignBranchPasses(t *testing.T) {
	f := newFlow(t)
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	f.git("push", "-q", "origin", "main")
	f.git("checkout", "-q", "-b", "feature")
	f.decide("the branch's", "the-ipad-key", "")
	f.commit("the branch's D2")
	f.git("push", "-q", "origin", "feature")
	log := f.read(logFile)
	f.git("reset", "-q", "--soft", "HEAD~1")
	write(t, filepath.Join(f.root, logFile), strings.Replace(log, "the branch's", "the branch's, reworded", 1))
	f.commit("the branch's D2, reworded")

	if out, err := f.gitMay("push", "-q", "--force", "origin", "feature"); err != nil {
		t.Errorf("git push --force of a design branch = %v, %q; want it passed", err, out)
	}
}

func TestDroppingTheSettingsIsRefusedByEachHook(t *testing.T) {
	f := newFlow(t)
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	f.git("push", "-q", "origin", "main")
	f.git("rm", "-q", "--cached", ".ledger.toml")
	write(t, filepath.Join(f.root, logFile), strings.Replace(f.read(logFile), "first", "changed", 1))
	f.git("add", logFile)

	if out, err := f.gitMay("commit", "-q", "-m", "drop the settings"); err == nil || !strings.Contains(out, ".ledger.toml: removed, though HEAD holds it") {
		t.Errorf("git commit dropping .ledger.toml = %v, %q; want the pre-commit hook to refuse it", err, out)
	}
	f.git("commit", "-q", "-m", "drop the settings", "--no-verify")
	if out, err := f.gitMay("push", "-q", "origin", "main"); err == nil || !strings.Contains(out, ".ledger.toml: removed, though origin/main holds it") {
		t.Errorf("git push dropping .ledger.toml = %v, %q; want the pre-push hook to refuse it", err, out)
	}
}

func TestOnMasterWithARemoteNamedUpstreamWhatWasPushedIsHeld(t *testing.T) {
	f := newFlowOn(t, "master", "upstream")
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	f.git("push", "-q", "upstream", "master")
	write(t, filepath.Join(f.root, logFile), strings.Replace(f.read(logFile), "first", "changed", 1))
	f.git("commit", "-qam", "rewrite D1", "--no-verify")

	code, stdout, _ := ledger(t, "", "check")
	if code != 1 || !strings.Contains(stdout, "changes what upstream/master holds") {
		t.Errorf("ledger check = %d, stdout %q; want upstream/master held", code, stdout)
	}
	if out, err := f.gitMay("push", "-q", "upstream", "master"); err == nil || !strings.Contains(out, "changes what upstream/master holds") {
		t.Errorf("git push = %v, %q; want the pre-push hook to refuse it", err, out)
	}
}

func TestForcePushingMainBackToBeforeLedgerIsRefused(t *testing.T) {
	f := newFlow(t)
	write(t, filepath.Join(f.root, "README.md"), "# Shop\n")
	f.git("add", "README.md")
	f.git("commit", "-q", "-m", "code from before Ledger", "--no-verify")
	before := strings.TrimSpace(f.git("rev-parse", "HEAD"))
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	f.git("push", "-q", "origin", "main")
	pushed := f.pushedLog()
	f.git("reset", "-q", "--hard", before)

	out, err := f.gitMay("push", "-q", "--force", "origin", "main")

	if err == nil || !strings.Contains(out, ".ledger.toml: removed, though origin/main holds it") {
		t.Errorf("git push --force of main back to before Ledger = %v, %q; want the pre-push hook to refuse it", err, out)
	}
	if got := f.pushedLog(); got != pushed {
		t.Errorf("the remote's log reads\n%s\nwant it as pushed\n%s", got, pushed)
	}
}
