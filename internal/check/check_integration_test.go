//go:build integration

package check

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// These run the real git, in repositories of their own with no config but
// their own: go test -tags integration ./internal/check/

const (
	headBroke = "changes what HEAD holds: the log is only ever added to, at its end; put HEAD's text back"
	mainBroke = "changes what origin/main holds: the log is only ever added to, at its end; put origin/main's text back"
	// rebase is what a check says of a merge that doesn't keep both sides.
	rebase = "a design branch rebases onto origin/main, never merges: git merge --abort, then rebase"
)

// repo is a repository set up for Ledger, owned by Lee, with a session
// file, its git hooks turned on.
type repo struct {
	t    *testing.T
	root string
}

func newRepo(t *testing.T, toml string) *repo {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &repo{t: t, root: root}
	r.git("init", "-q", "-b", "main")
	r.git("remote", "add", "origin", t.TempDir()) // its refs are set by hand, as a fetch would
	for _, kv := range [][2]string{{"user.name", "t"}, {"user.email", "t@t"}, {"commit.gpgsign", "false"}, {"core.hooksPath", ".githooks"}} {
		r.git("config", kv[0], kv[1])
	}
	r.write(".ledger.toml", toml)
	r.write(sessionPath, session)
	r.write(logPath, "")
	return r
}

func (r *repo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.CommandContext(r.t.Context(), "git", args...)
	cmd.Dir = r.root
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %q: %v\n%s", args, err, out)
	}
	return string(out)
}

// gitMay runs git where it may fail, as a merge with a conflict does.
func (r *repo) gitMay(args ...string) {
	r.t.Helper()
	cmd := exec.CommandContext(r.t.Context(), "git", args...)
	cmd.Dir = r.root
	_ = cmd.Run() // the failure is the point
}

func (r *repo) write(name, text string) {
	r.t.Helper()
	p := filepath.Join(r.root, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *repo) read(name string) string {
	r.t.Helper()
	data, err := os.ReadFile(filepath.Join(r.root, name))
	if err != nil {
		r.t.Fatal(err)
	}
	return string(data)
}

func (r *repo) stage(name, text string) {
	r.t.Helper()
	r.write(name, text)
	r.git("add", name)
}

func (r *repo) commit() {
	r.t.Helper()
	r.git("add", "-A")
	r.git("commit", "-q", "--allow-empty", "-m", "x")
}

// branchOff shares what main holds, as shareAsMain does, then starts the
// branch feature from it.
func (r *repo) branchOff() {
	r.t.Helper()
	r.shareAsMain()
	r.git("checkout", "-q", "-b", "feature")
}

// shareAsMain points origin/main, and origin/HEAD, at HEAD: what has been
// pushed.
func (r *repo) shareAsMain() {
	r.t.Helper()
	r.git("update-ref", "refs/remotes/origin/main", "HEAD")
	r.git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
}

func (r *repo) check(s Subject) Result {
	r.t.Helper()
	return r.checkAs(r.project(), s)
}

// project is the project the repository is, by its working tree's settings.
func (r *repo) project() project.Project {
	r.t.Helper()
	p, err := project.Open(r.t.Context(), git.Repo{Runner: git.Exec{}, Dir: r.root}, record.Format)
	if err != nil {
		r.t.Fatal(err)
	}
	return p
}

// checkAs checks s in the project p, as found.
func (r *repo) checkAs(p project.Project, s Subject) Result {
	r.t.Helper()
	got, err := Checker{Git: git.Exec{}}.Check(r.t.Context(), p, s)
	if err != nil {
		r.t.Fatalf("Check() error = %v", err)
	}
	return got
}

func (r *repo) problems(s Subject) []Finding {
	r.t.Helper()
	return r.check(s).Problems
}

func TestCheckRefusesCommittedLogTextChangedOrRemoved(t *testing.T) {
	r := newRepo(t, leeOwns)
	r.write(logPath, dec("D1", "title", q("first"))+dec("D2", "title", q("second")))
	r.commit()
	before := r.read(logPath)
	_, rest, _ := strings.Cut(before, "\n")

	for name, changed := range map[string]string{"changed": strings.Replace(before, "first", "changed", 1), "removed": rest} {
		r.stage(logPath, changed)
		for _, s := range []Subject{WorkingTree(), Index()} {
			got := r.problems(s)

			if want := []Finding{{File: logPath, Line: 1, Text: headBroke}}; !reflect.DeepEqual(got, want) {
				t.Errorf("a log line %s: Check(%+v) = %+v, want %+v", name, s, got, want)
			}
		}
	}
	r.stage(logPath, before)
	if got := r.problems(Index()); len(got) != 0 {
		t.Errorf("the log put back: Check(index) = %+v, want no problems", got)
	}
}

func TestStagedCheckReadsTheIndexNotTheWorkingTree(t *testing.T) {
	r := newRepo(t, leeOwns)
	r.write(logPath, dec("D1", "title", q("first")))
	r.commit()
	before := r.read(logPath)
	r.stage(logPath, strings.Replace(before, "first", "changed", 1))
	r.write(logPath, before)

	if got := r.problems(WorkingTree()); len(got) != 0 {
		t.Errorf("Check(working tree) = %+v, want no problems", got)
	}
	if got := r.problems(Index()); len(got) != 1 {
		t.Errorf("Check(index) = %+v, want the change staged refused", got)
	}
}

func TestStagedCheckRefusesWhatIsStagedAlone(t *testing.T) {
	r := newRepo(t, leeOwns)
	r.write(logPath, dec("D1"))
	r.commit()
	r.write(".ledger/sessions/2026-12-02.md", "# 2 Dec\n\n## Gold\n")
	r.stage(logPath, r.read(logPath)+dec("D2", "said", q("sessions/2026-12-02.md#gold")))

	if got := r.problems(WorkingTree()); len(got) != 0 {
		t.Errorf("Check(working tree) = %+v, want no problems", got)
	}
	want := []Finding{{File: logPath, Line: 2, Text: "said sessions/2026-12-02.md#gold, but sessions/2026-12-02.md does not exist"}}
	if got := r.problems(Index()); !reflect.DeepEqual(got, want) {
		t.Errorf("Check(index) with the session file unstaged = %+v, want %+v", got, want)
	}
}

func TestACommitThatSkippedTheHookIsCaughtAgainstTheDefaultBranch(t *testing.T) {
	for _, branch := range []string{"main", "feature"} {
		t.Run("on "+branch, func(t *testing.T) {
			r := newRepo(t, leeOwns)
			r.write(logPath, dec("D1", "title", q("first")))
			r.commit()
			r.shareAsMain()
			r.git("checkout", "-q", "-B", branch)
			r.write(logPath, strings.Replace(r.read(logPath), "first", "changed", 1))
			r.git("commit", "-qam", "x", "--no-verify")

			want := []Finding{{File: logPath, Line: 1, Text: mainBroke}}
			for _, s := range []Subject{WorkingTree(), Commit("HEAD")} {
				if got := r.problems(s); !reflect.DeepEqual(got, want) {
					t.Errorf("Check(%+v) = %+v, want %+v", s, got, want)
				}
			}
		})
	}
}

func TestOnMainAfterAPullTheLogMustOpenWithWhatWasPushed(t *testing.T) {
	r := newRepo(t, leeOwns)
	r.write(logPath, dec("D1"))
	r.commit()
	r.shareAsMain()
	pushed := r.read(logPath) + dec("D2", "title", q("pushed"))
	r.write(logPath, pushed)
	r.commit()
	r.git("update-ref", "refs/remotes/origin/main", "HEAD")
	r.git("reset", "-q", "--hard", "HEAD~1")
	r.write(logPath, r.read(logPath)+dec("D2", "title", q("mine")))
	r.commit()
	mine := strings.SplitAfter(r.read(logPath), "\n")[1]

	r.git("reset", "-q", "--soft", "origin/main")
	r.write(logPath, dec("D1")+mine+strings.SplitAfter(pushed, "\n")[1])
	r.git("commit", "-qam", "rebased, its own line first", "--no-verify")

	got := r.problems(WorkingTree())

	if len(got) == 0 || got[0] != (Finding{File: logPath, Line: 2, Text: mainBroke}) {
		t.Errorf("Check() on main with its own line before the pushed one = %+v, want it to change what origin/main holds first", got)
	}
}

func TestOnABranchTheLocalMainAheadOfWhatWasPushedIsHeldToo(t *testing.T) {
	r := newRepo(t, leeOwns)
	r.write(logPath, dec("D1"))
	r.commit()
	r.shareAsMain()
	r.write(logPath, r.read(logPath)+dec("D2", "title", q("not yet pushed")))
	r.commit()
	r.git("checkout", "-q", "-b", "feature")
	r.write(logPath, strings.Replace(r.read(logPath), "not yet pushed", "changed", 1))
	r.git("commit", "-qam", "x", "--no-verify")

	got := r.problems(WorkingTree())

	want := []Finding{{File: logPath, Line: 2, Text: "changes what main holds: the log is only ever added to, at its end; put main's text back"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Check() = %+v, want %+v", got, want)
	}
}

func TestABadCommitIsRecoveredByPuttingTheDefaultBranchsTextBack(t *testing.T) {
	r := newRepo(t, leeOwns)
	r.write(logPath, dec("D1", "title", q("first")))
	r.commit()
	r.branchOff()
	good := r.read(logPath)
	r.write(logPath, strings.Replace(good, "first", "changed", 1))
	r.commit()

	r.stage(logPath, good)
	if got := r.problems(Index()); len(got) != 0 {
		t.Errorf("main's text put back: Check(index) = %+v, want no problems", got)
	}
	r.stage(logPath, good+dec("D2"))
	if got := r.problems(Index()); len(got) != 0 {
		t.Errorf("main's text put back, then added to: Check(index) = %+v, want no problems", got)
	}
}

func TestACommitIsCheckedByItsOwnTree(t *testing.T) {
	r := newRepo(t, leeOwns)
	r.write(logPath, dec("D1", "title", q("first")))
	r.commit()
	r.branchOff()
	r.write(logPath, strings.Replace(r.read(logPath), "first", "changed", 1))
	r.write(product, "- A point (D9).\n")
	r.commit()
	r.git("checkout", "-q", "HEAD~1", "--", ".")
	r.write(product, "")

	got := r.problems(Commit("HEAD"))

	want := []Finding{
		{File: logPath, Line: 1, Text: mainBroke},
		{File: product, Line: 1, Text: "cites D9, which does not exist"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Check(commit HEAD) = %+v, want %+v", got, want)
	}
}

func TestCheckOfACommitThatDoesNotExistFails(t *testing.T) {
	r := newRepo(t, leeOwns)
	r.commit()
	p, err := project.Open(t.Context(), git.Repo{Runner: git.Exec{}, Dir: r.root}, record.Format)
	if err != nil {
		t.Fatal(err)
	}

	_, err = Checker{Git: git.Exec{}}.Check(t.Context(), p, Commit("nowhere"))

	if want := "--commit nowhere names no commit"; err == nil || err.Error() != want {
		t.Errorf("Check(commit nowhere) error = %v, want %q", err, want)
	}
}

func TestTheIndexAndACommitAreJudgedByTheSettingsTheyHold(t *testing.T) {
	const leeAlone = "format = 1\nowner = \"Lee\"\n"
	r := newRepo(t, leeAlone)
	r.commit()
	r.stage(logPath, dec("D1", "by", q("Dalia")))
	r.write(".ledger.toml", leeOwns)
	dalia := []Finding{{File: logPath, Line: 1, Text: `by must be Lee or Claude, not "Dalia"`}}

	if got := r.problems(WorkingTree()); len(got) != 0 {
		t.Errorf("Check(working tree), its settings naming Dalia = %+v, want no problems", got)
	}
	if got := r.problems(Index()); !reflect.DeepEqual(got, dalia) {
		t.Errorf("Check(index), its settings naming no Dalia = %+v, want %+v", got, dalia)
	}
	r.git("commit", "-q", "--no-verify", "-m", "Dalia's decision")
	if got := r.problems(Commit("HEAD")); !reflect.DeepEqual(got, dalia) {
		t.Errorf("Check(commit HEAD), its settings naming no Dalia = %+v, want %+v", got, dalia)
	}
}

func TestASubjectHoldingNoSettingsHasNothingToCheck(t *testing.T) {
	r := newRepo(t, leeOwns)
	r.git("commit", "-q", "--allow-empty", "-m", "before Ledger", "--no-verify")
	r.write(".ledger.toml", "not = [toml\n")
	p, err := project.Locate(t.Context(), git.Repo{Runner: git.Exec{}, Dir: r.root}, record.Format)
	if err != nil {
		t.Fatal(err)
	}

	for s, what := range map[Subject]string{Index(): "the index", Commit("HEAD"): "commit HEAD"} {
		got, err := Checker{Git: git.Exec{}}.Check(t.Context(), p, s)

		want := Result{Reports: []Finding{{Text: "nothing to check: " + what + " holds no .ledger.toml"}}}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("Check(%s), holding no settings, the working tree's unreadable = %+v, %v; want %+v", what, got, err, want)
		}
	}
}

func TestRemovingTheSettingsIsRefusedWhereWhatIsKeptHoldsThem(t *testing.T) {
	r := newRepo(t, leeOwns)
	r.write(logPath, dec("D1"))
	r.commit()
	r.shareAsMain()
	r.git("rm", "-q", "--cached", ".ledger.toml")
	r.stage(logPath, dec("D1", "title", q("changed")))
	p, err := project.Locate(t.Context(), git.Repo{Runner: git.Exec{}, Dir: r.root}, record.Format)
	if err != nil {
		t.Fatal(err)
	}
	const why = "a project set up for Ledger stays set up"

	got := r.checkAs(p, Index())
	if want := (Result{Problems: []Finding{{File: ".ledger.toml", Text: "removed, though HEAD holds it: " + why}}}); !reflect.DeepEqual(got, want) {
		t.Errorf("Check(index) with the settings removed = %+v, want %+v", got, want)
	}
	r.git("commit", "-q", "-m", "drop the settings", "--no-verify")
	got = r.checkAs(p, Commit("HEAD"))
	if want := (Result{Problems: []Finding{{File: ".ledger.toml", Text: "removed, though origin/main holds it: " + why}}}); !reflect.DeepEqual(got, want) {
		t.Errorf("Check(commit HEAD) with the settings removed = %+v, want %+v", got, want)
	}
}

func TestAPushedTipOfTheDefaultBranchKeepsWhatTheRemoteHeld(t *testing.T) {
	r := newRepo(t, leeOwns)
	r.write(logPath, dec("D1", "title", q("first")))
	r.commit()
	r.write(logPath, r.read(logPath)+dec("D2", "title", q("pushed")))
	r.commit()
	r.shareAsMain()
	pushed := strings.TrimSpace(r.git("rev-parse", "HEAD"))
	r.git("reset", "-q", "--soft", "HEAD~1")
	r.write(logPath, dec("D1", "title", q("first"))+dec("D2", "title", q("rewritten")))
	r.git("commit", "-qam", "rewrite D2", "--no-verify")
	want := []Finding{{File: logPath, Line: 2, Text: mainBroke}}

	if got := r.problems(Commit("HEAD")); len(got) != 0 {
		t.Errorf("Check(commit HEAD) not pushed = %+v, want none: where it meets origin/main is before D2", got)
	}
	if got := r.problems(Pushed("HEAD", Push{Remote: "origin", Ref: "refs/heads/main", Tip: pushed})); !reflect.DeepEqual(got, want) {
		t.Errorf("Check(commit HEAD) pushed over main = %+v, want %+v", got, want)
	}
	if got := r.problems(Pushed("HEAD", Push{Remote: "origin", Ref: "refs/heads/feature", Tip: pushed})); len(got) != 0 {
		t.Errorf("Check(commit HEAD) pushed over a design branch = %+v, want none", got)
	}
	_, err := Checker{Git: git.Exec{}}.Check(t.Context(), r.project(),
		Pushed("HEAD", Push{Remote: "origin", Ref: "refs/heads/main", Tip: "1234567890123456789012345678901234567890"}))
	if want := "origin holds main at 1234567890123456789012345678901234567890, which this clone hasn't fetched: fetch, then push again"; err == nil || err.Error() != want {
		t.Errorf("Check() pushed over a commit this clone lacks error = %v, want %q", err, want)
	}
}

func TestSessionFilesAreOnlyAddedToAtTheirEnd(t *testing.T) {
	r := newRepo(t, leeOwns)
	r.commit()
	tests := []struct {
		name string
		text string
		want []Finding
	}{
		{"added to at its end", session + "\n## Later\n\nMore.\n", nil},
		{"its text changed", strings.Replace(session, "Talk.", "Other talk.", 1), []Finding{{File: sessionPath, Line: 5,
			Text: "changes what HEAD holds: a session file is only ever added to, at its end; put HEAD's text back"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r.stage(sessionPath, tt.text)

			if got := r.problems(Index()); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Check(index) = %+v, want %+v", got, tt.want)
			}
		})
	}
	r.git("rm", "-qf", sessionPath)
	want := []Finding{{File: sessionPath, Text: "removed, though HEAD holds it: a session file is only ever added to, at its end"}}
	if got := r.problems(Index()); !reflect.DeepEqual(got, want) {
		t.Errorf("a session file removed: Check(index) = %+v, want %+v", got, want)
	}
}

func TestUncommittedSessionTextCanChange(t *testing.T) {
	r := newRepo(t, leeOwns)
	r.commit()
	r.stage(".ledger/sessions/2026-12-02.md", "# 2 Dec\n\n## Gold\n\nDraft.\n")
	r.stage(".ledger/sessions/2026-12-02.md", "# 2 Dec\n\n## Gold\n\nRedrafted.\n")

	if got := r.problems(Index()); len(got) != 0 {
		t.Errorf("Check(index) = %+v, want no problems", got)
	}
}

// diverge has main and a branch, feature, each add an entry after a shared
// one, origin/main pointing at main, and feature checked out. It gives the
// log as each holds it.
func diverge(r *repo) (main, feature string) {
	r.t.Helper()
	r.write(logPath, dec("D1", "title", q("shared")))
	r.commit()
	r.git("checkout", "-q", "-b", "feature")
	r.write(logPath, r.read(logPath)+dec("D2", "title", q("feature")))
	r.commit()
	feature = r.read(logPath)
	r.git("checkout", "-q", "main")
	r.write(logPath, r.read(logPath)+dec("D2", "title", q("main")))
	r.commit()
	main = r.read(logPath)
	r.shareAsMain()
	r.git("checkout", "-q", "feature")
	return main, feature
}

func TestABranchBehindTheDefaultBranchPasses(t *testing.T) {
	r := newRepo(t, leeOwns)
	diverge(r)

	if got := r.problems(WorkingTree()); len(got) != 0 {
		t.Errorf("Check() = %+v, want no problems", got)
	}
}

func TestARepositoryWithNoDefaultBranchKeepsHEADAlone(t *testing.T) {
	r := newRepo(t, leeOwns)
	r.git("checkout", "-q", "-b", "trunk")
	r.write(logPath, dec("D1"))
	r.commit()

	r.stage(logPath, r.read(logPath)+dec("D2"))
	if got := r.problems(Index()); len(got) != 0 {
		t.Errorf("Check(index) = %+v, want no problems", got)
	}
}

func TestARebaseWithTheDefaultBranchsTextFirstPasses(t *testing.T) {
	r := newRepo(t, leeOwns)
	main, feature := diverge(r)
	r.git("reset", "-q", "--hard", "main")
	own := strings.SplitAfter(feature, "\n")[1]
	r.write(logPath, main+strings.Replace(own, `"D2"`, `"D3"`, 1))
	r.commit()

	if got := r.problems(WorkingTree()); len(got) != 0 {
		t.Errorf("Check() = %+v, want no problems", got)
	}
}

// twoD2s is the problem with the second of two entries taking D2.
var twoD2s = Finding{File: logPath, Line: 3, Text: "D2 is already the id of line 2; after a rebase, ledger renumber gives the branch's own entries the next free ids"}

func TestAMergeThatPutsTheDefaultBranchFirstIsRefusedAgainstHEAD(t *testing.T) {
	r := newRepo(t, leeOwns)
	main, feature := diverge(r)
	r.git("merge", "-q", "-s", "ours", "--no-commit", "main")
	r.stage(logPath, main+strings.SplitAfter(feature, "\n")[1])

	got := r.problems(Index())

	want := []Finding{{File: logPath, Line: 2, Text: "changes what HEAD holds: the log is only ever added to, at its end; " + rebase}, twoD2s}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Check(index) = %+v, want %+v", got, want)
	}
}

func TestAMergeThatDropsTheMergedBranchsLinesIsRefused(t *testing.T) {
	r := newRepo(t, leeOwns)
	diverge(r)
	r.gitMay("merge", "-q", "main")
	r.git("checkout", "--ours", logPath)
	r.git("add", logPath)

	got := r.problems(Index())

	want := []Finding{{File: logPath, Line: 2, Text: "changes what the branch being merged holds: the log is only ever added to, at its end; " + rebase}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Check(index) with the merged branch's lines dropped = %+v, want %+v", got, want)
	}
}

func TestAMergeThatOnlyAddsTheMergedBranchsLinesPasses(t *testing.T) {
	r := newRepo(t, leeOwns)
	r.write(logPath, dec("D1"))
	r.commit()
	r.shareAsMain()
	r.git("checkout", "-q", "-b", "feature")
	r.write(logPath, r.read(logPath)+dec("D2"))
	r.commit()
	r.git("checkout", "-q", "main")
	r.git("merge", "-q", "--no-ff", "--no-commit", "feature")

	if got := r.problems(Index()); len(got) != 0 {
		t.Errorf("Check(index) of a merge the branch is ahead in = %+v, want no problems", got)
	}
}

func TestAPushedCommitIsHeldToOriginMainWithNoOriginHEAD(t *testing.T) {
	r := newRepo(t, leeOwns)
	remote := filepath.Join(t.TempDir(), "origin.git")
	r.git("init", "-q", "--bare", remote)
	r.git("remote", "set-url", "origin", remote)
	r.write(logPath, dec("D1", "title", q("first")))
	r.commit()
	r.git("push", "-q", "--no-verify", "origin", "main")
	r.git("checkout", "-q", "-b", "feature")
	r.git("branch", "-q", "-D", "main")
	r.write(logPath, strings.Replace(r.read(logPath), "first", "changed", 1))
	r.commit()

	got := r.problems(Commit("HEAD"))

	want := []Finding{{File: logPath, Line: 1, Text: "changes what origin/main holds: the log is only ever added to, at its end; put origin/main's text back"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Check(commit HEAD) pushed with no origin/HEAD = %+v, want %+v", got, want)
	}
}

func TestAMergeThatPutsTheBranchFirstIsRefusedAgainstTheDefaultBranchOnceMade(t *testing.T) {
	r := newRepo(t, leeOwns)
	main, feature := diverge(r)
	r.git("merge", "-q", "-s", "ours", "--no-commit", "main")
	r.stage(logPath, feature+strings.SplitAfter(main, "\n")[1])
	r.git("commit", "-q", "--no-verify", "-m", "merge")

	got := r.problems(Commit("HEAD"))

	if want := []Finding{{File: logPath, Line: 2, Text: mainBroke}, twoD2s}; !reflect.DeepEqual(got, want) {
		t.Errorf("Check(commit HEAD) = %+v, want %+v", got, want)
	}
}

func TestABehindBranchThatRewritesTheMergeBasesTextIsRefused(t *testing.T) {
	r := newRepo(t, leeOwns)
	diverge(r)
	r.write(logPath, strings.Replace(r.read(logPath), "shared", "changed", 1))
	r.commit()

	got := r.problems(WorkingTree())

	if want := []Finding{{File: logPath, Line: 1, Text: mainBroke}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Check() = %+v, want %+v", got, want)
	}
}

func TestAConflictIsReportedAloneButNotWhenJudgingACommit(t *testing.T) {
	r := newRepo(t, leeOwns)
	diverge(r)
	r.gitMay("merge", "-q", "main")

	want := Result{Problems: []Finding{{Text: "the index has unmerged entries, a conflict in .ledger/record.jsonl: resolve it, then check again"}}}
	for _, s := range []Subject{WorkingTree(), Index()} {
		if got := r.check(s); !reflect.DeepEqual(got, want) {
			t.Errorf("Check(%+v) in a conflict = %+v, want %+v", s, got, want)
		}
	}
	if got := r.problems(Commit("HEAD")); len(got) != 0 {
		t.Errorf("Check(commit HEAD) in a conflict = %+v, want no problems", got)
	}
}

func TestAFrozenFileNeverChangesOnceCommitted(t *testing.T) {
	r := newRepo(t, leeOwns+"frozen = [\".ledger/history/\", \"docs/old.md\"]\n")
	r.write(historyPath, "# Old\n\nFirst.\n")
	r.write("docs/old.md", "# Old docs\n")
	r.commit()
	r.branchOff()
	const why = "a frozen file never changes once committed"

	r.stage(historyPath, "# Old\n\nFirst.\nMore.\n")
	r.stage("docs/old.md", "# New docs\n")
	r.stage(".ledger/history/new.md", "# New\n")
	want := []Finding{
		{File: ".ledger/history/old.md", Line: 4, Text: "changes what HEAD holds: " + why + "; put HEAD's text back"},
		{File: "docs/old.md", Line: 1, Text: "changes what HEAD holds: " + why + "; put HEAD's text back"},
	}
	if got := r.problems(Index()); !reflect.DeepEqual(got, want) {
		t.Errorf("Check(index) = %+v, want %+v", got, want)
	}

	r.commit()
	want = []Finding{
		{File: ".ledger/history/old.md", Line: 4, Text: "changes what origin/main holds: " + why + "; put origin/main's text back"},
		{File: "docs/old.md", Line: 1, Text: "changes what origin/main holds: " + why + "; put origin/main's text back"},
	}
	if got := r.problems(Commit("HEAD")); !reflect.DeepEqual(got, want) {
		t.Errorf("Check(commit HEAD) = %+v, want %+v", got, want)
	}
}

func TestEvidenceIsJudgedAsTheSubjectHoldsIt(t *testing.T) {
	r := newRepo(t, leeOwns)
	r.write("pipeline/E1/data.json", "{}\n")
	r.commit()
	r.write(logPath, exp("E1", "evidence", `["../pipeline/E1/data.json","../pipeline/E1/"]`))
	r.git("add", "-A")
	r.git("rm", "-q", "--cached", "pipeline/E1/data.json")

	if got := r.problems(WorkingTree()); len(got) != 0 {
		t.Errorf("Check(working tree) = %+v, want no problems", got)
	}
	want := []Finding{
		{File: logPath, Line: 1, Text: "evidence ../pipeline/E1/data.json does not exist"},
		{File: logPath, Line: 1, Text: "evidence ../pipeline/E1/ does not exist"},
	}
	if got := r.problems(Index()); !reflect.DeepEqual(got, want) {
		t.Errorf("Check(index) = %+v, want %+v", got, want)
	}
}

func TestCheckReportsHooksNotTurnedOn(t *testing.T) {
	r := newRepo(t, leeOwns)
	r.git("config", "--unset", "core.hooksPath")

	got := r.check(WorkingTree())

	want := []Finding{{Text: "git hooks aren't turned on: core.hooksPath is unset, so the hooks in .githooks/ never run; git config core.hooksPath .githooks turns them on"}}
	if len(got.Problems) != 0 || !reflect.DeepEqual(got.Reports, want) {
		t.Errorf("Check() = %+v, want only the report %+v", got, want)
	}
}
