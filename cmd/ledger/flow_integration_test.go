//go:build integration

package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/attributes"
	"github.com/leeovery/ledger/internal/claudehooks"
	"github.com/leeovery/ledger/internal/claudesetup"
	"github.com/leeovery/ledger/internal/githooks"
)

// TestMain runs this test binary as ledger where it is run by that name,
// through the link a machine puts on the PATH, as the tests and git's
// hooks run it.
// released is the version each ledger the tests run goes by, as a
// release's build stamps one, so ledger github on can name it.
const released = "1.4.1"

func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) == "ledger" {
		version = released
		os.Exit(run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

const (
	sessionFile = ".ledger/sessions/2026/12/01-" + lee + ".md"
	logFile     = ".ledger/record.jsonl"
)

// flow is a repository with its git hooks turned on, Ledger's entries in
// its git config, the ledger they run this test binary, Ledger's Claude
// Code setup, and a remote it pushes to.
type flow struct {
	*machine
	root   string
	remote string
}

func newFlow(t *testing.T) *flow {
	t.Helper()
	return newFlowOn(t, "main", "origin")
}

// newFlowOn is a flow whose default branch is branch, its remote by the
// name remote, its record as ledger init sets one up: merged by union.
func newFlowOn(t *testing.T, branch, remote string) *flow {
	t.Helper()
	m := newMachine(t)
	root := resolvedTemp(t)
	f := &flow{machine: m, root: root, remote: filepath.Join(t.TempDir(), "origin.git")}
	f.git("init", "-q", "--bare", f.remote)
	f.git("init", "-q", "-b", branch)
	for _, kv := range [][2]string{{"user.name", "t"}, {"user.email", "t@t"}} {
		f.git("config", kv[0], kv[1])
	}
	f.git("remote", "add", remote, f.remote)
	m.setEntries(root, m.ledgerAt)
	writeLeeAlone(t, root)
	write(t, filepath.Join(root, attributes.File), string(attributes.Union()))
	write(t, filepath.Join(root, sessionFile), "# 1 Dec 2026\n\n## The iPad key\n\nTalk.\n")
	settings, _, err := claudehooks.Merge(nil)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, filepath.FromSlash(claudehooks.SettingsFile)), string(settings))
	write(t, filepath.Join(root, claudesetup.File), claudesetup.Section)
	m.cd(root)
	return f
}

// setEntries writes Ledger's entries into the git config of the repository
// at dir, as ledger init writes them, each calling the ledger at binary.
func (m *machine) setEntries(dir, binary string) {
	m.t.Helper()
	for _, hook := range githooks.Names() {
		m.gitAt(dir, "config", "--local", githooks.Entry(hook)+".command", githooks.Command(binary, hook))
		m.gitAt(dir, "config", "--local", githooks.Entry(hook)+".event", hook)
	}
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
	out, err := f.command(f.root, "git", args...).CombinedOutput()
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
// the fields given after, as JSON, and gives the id it took.
func (f *flow) decide(title, slug, more string) string {
	f.t.Helper()
	input := `{"type":"decision","by":"Lee","said":{"day":"2026-12-01","heading":"` + slug + `"},"area":"a","title":"` + title + `","text":"x"` + more + `}`
	code, stdout, stderr := f.ledger(input, "add")
	if code != 0 {
		f.t.Fatalf("ledger add %s = %d, stdout %q, stderr %q", input, code, stdout, stderr)
	}
	return strings.TrimSpace(stdout)
}

// decideAs writes a decision taking id into the log by hand, as two
// branches that drew one id would: ledger add gives only an id the log
// doesn't hold.
func (f *flow) decideAs(id, title, slug, more string) {
	f.t.Helper()
	log := filepath.Join(f.root, logFile)
	held, err := os.ReadFile(log)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		f.t.Fatal(err)
	}
	write(f.t, log, string(held)+`{"type":"decision","id":"`+id+`","date":"2026-12-11","by":"p4tq8n","said":{"day":"2026-12-01","person":"p4tq8n","heading":"`+slug+`"},"area":"a","title":"`+title+`","text":"x"`+more+`}`+"\n")
}

// commit commits everything, with the hooks turned on.
func (f *flow) commit(message string) {
	f.t.Helper()
	f.git("add", "-A")
	f.git("commit", "-q", "-m", message)
}

// commitID is the id of the commit rev names.
func (f *flow) commitID(rev string) string {
	f.t.Helper()
	return strings.TrimSpace(f.git("rev-parse", rev))
}

// pushedLog is the log main holds on the remote.
func (f *flow) pushedLog() string {
	f.t.Helper()
	return f.git("-C", f.remote, "show", "main:"+logFile)
}

func TestTheHooksBlockACommitTheCheckRefuses(t *testing.T) {
	t.Parallel()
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

func TestTheHooksPassWithAWarningWhereLedgerIsGone(t *testing.T) {
	t.Parallel()
	f := newFlow(t)
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	gone := filepath.Join(t.TempDir(), "uninstalled", "ledger")
	f.setEntries(f.root, gone)
	write(t, filepath.Join(f.root, logFile), strings.Replace(f.read(logFile), "first", "changed", 1))
	f.git("add", "-A")
	warning := "ledger: not installed at " + gone + ", so the record isn't checked\n"

	if out, err := f.gitMay("commit", "-q", "-m", "rewrite D1"); err != nil || out != warning {
		t.Errorf("git commit with ledger gone = %v, %q; want it through, with %q", err, out, warning)
	}
	if out, err := f.gitMay("push", "-q", "origin", "main"); err != nil || out != warning {
		t.Errorf("git push with ledger gone = %v, %q; want it through, with %q", err, out, warning)
	}
}

func TestTheFirstPushOfMainPassesEntriesBySomeoneWhoHasSinceLeft(t *testing.T) {
	t.Parallel()
	f := newFlow(t)
	write(t, filepath.Join(f.root, filepath.FromSlash(peopleFile)), leeAndDalia)
	input := `{"type":"decision","by":"Dalia","said":{"day":"2026-12-01","heading":"the-ipad-key"},"area":"a","title":"first","text":"x"}`
	if code, stdout, stderr := f.ledger(input, "add"); code != 0 {
		t.Fatalf("ledger add by Dalia = %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	f.commit("D1")
	write(t, filepath.Join(f.root, filepath.FromSlash(peopleFile)), strings.Replace(leeAndDalia, `name = "Dalia" }`, `name = "Dalia", left = 2026-12-05 }`, 1))
	f.decide("second", "the-ipad-key", "")
	f.commit("D2")

	if out, err := f.gitMay("push", "-q", "origin", "main"); err != nil {
		t.Errorf("git push of main to an empty remote = %v, %q; want it through", err, out)
	}
}

func TestAPushedLineEditedOnMainWithNoHooksIsRefusedByThePush(t *testing.T) {
	t.Parallel()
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

func TestPushingABranchAndATagFromBeforeLedgerPasses(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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

func TestForcePushingRewrittenHistoryOfMainIsRefused(t *testing.T) {
	t.Parallel()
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

func TestForcePushingADesignBranchPasses(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
	f := newFlowOn(t, "master", "upstream")
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	f.git("push", "-q", "upstream", "master")
	write(t, filepath.Join(f.root, logFile), strings.Replace(f.read(logFile), "first", "changed", 1))
	f.git("commit", "-qam", "rewrite D1", "--no-verify")

	code, stdout, _ := f.ledger("", "check")
	if code != 1 || !strings.Contains(stdout, "changes what upstream/master holds") {
		t.Errorf("ledger check = %d, stdout %q; want upstream/master held", code, stdout)
	}
	if out, err := f.gitMay("push", "-q", "upstream", "master"); err == nil || !strings.Contains(out, "changes what upstream/master holds") {
		t.Errorf("git push = %v, %q; want the pre-push hook to refuse it", err, out)
	}
}

func TestForcePushingMainBackToBeforeLedgerIsRefused(t *testing.T) {
	t.Parallel()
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
