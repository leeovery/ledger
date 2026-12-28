//go:build integration

package check

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/ledger/internal/attributes"
	"github.com/leeovery/ledger/internal/claudehooks"
	"github.com/leeovery/ledger/internal/claudesetup"
	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/githooks"
	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// These run the real git, in repositories of their own with no config but
// their own: go test -tags integration ./internal/check/

const (
	headBroke = "changes what HEAD holds: the log is only ever added to, at its end; put HEAD's text back"
	// logKept is what a check says the log keeps of what a ref other than
	// HEAD with no merge under way holds.
	logKept   = "the log is only ever added to: a line committed never changes or goes"
	mainBroke = "changes what origin/main holds: " + logKept + "; put origin/main's text back"
)

// repo is a repository set up for Ledger, owned by Lee, with a session
// file, its git hooks turned on, and Ledger's Claude Code setup, its section
// in .claude/CLAUDE.md, so a test may write CLAUDE.md as a page of its own.
type repo struct {
	t    *testing.T
	root string
}

func newRepo(t *testing.T, toml string) *repo {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	// Else a commit or push starts git maintenance detached, which on git
	// 2.54 deletes loose files another git may still be reading.
	global := filepath.Join(t.TempDir(), "gitconfig")
	writeFile(t, global, "[maintenance]\n\tauto = false\n")
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &repo{t: t, root: root}
	r.git("init", "-q", "-b", "main")
	r.git("remote", "add", "origin", t.TempDir()) // its refs are set by hand, as a fetch would
	for _, kv := range [][2]string{{"user.name", "t"}, {"user.email", "t@t"}, {"commit.gpgsign", "false"}} {
		r.git("config", kv[0], kv[1])
	}
	// The hooks' ledger passes everything: these tests judge each commit by
	// calling Check themselves.
	writeLedgersEntries(t, root)
	writeClaudeSetup(t, root)
	if err := os.Rename(filepath.Join(root, claudesetup.File), filepath.Join(root, filepath.FromSlash(claudesetup.DirFile))); err != nil {
		t.Fatal(err)
	}
	r.write(".ledger.toml", toml)
	r.write(peopleFile, leeAndDalia)
	r.write(attributes.File, string(attributes.Union()))
	r.write(sessionPath, session)
	r.write(logPath, "")
	return r
}

// writeLedgersEntries writes Ledger's entries into the git config of the
// repository at root, calling a ledger that passes everything.
func writeLedgersEntries(t *testing.T, root string) {
	t.Helper()
	binary := passingLedger(t)
	r := git.Repo{Runner: git.Exec{}, Dir: root}
	for _, hook := range githooks.Names() {
		for _, s := range [][2]string{{".command", githooks.Command(binary, hook)}, {".event", hook}} {
			if err := r.SetLocal(t.Context(), githooks.Entry(hook)+s[0], s[1]); err != nil {
				t.Fatal(err)
			}
		}
	}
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
	got, err := Checker{Git: git.Exec{}, Migrations: migrate.Migrations()}.Check(r.t.Context(), p, s)
	if err != nil {
		r.t.Fatalf("Check() error = %v", err)
	}
	return got
}

func (r *repo) problems(s Subject) []Finding {
	r.t.Helper()
	return r.check(s).Problems
}

// settingsReports are what the check of s reports of the settings.
func (r *repo) settingsReports(s Subject) []Finding {
	r.t.Helper()
	return slices.DeleteFunc(r.check(s).Reports, func(f Finding) bool { return f.File != ".ledger.toml" })
}

func TestCheckRefusesCommittedLogTextChangedOrRemoved(t *testing.T) {
	r := newRepo(t, plainSettings)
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
	r := newRepo(t, plainSettings)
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

func TestStagedCheckJudgesWhatIsStagedAlone(t *testing.T) {
	r := newRepo(t, plainSettings)
	r.write(logPath, dec("D1"))
	r.commit()
	r.write(".ledger/sessions/2026/12/02-p4tq8n.md", "# 2 Dec\n\n## Gold\n")
	r.stage(logPath, r.read(logPath)+dec("D2", "said", `{"day":"2026-12-02","person":"p4tq8n","heading":"gold"}`))
	gone := Finding{File: logPath, Line: 2, Text: "said .ledger/sessions/2026/12/02-p4tq8n.md#gold, but .ledger/sessions/2026/12/02-p4tq8n.md does not exist"}

	if got := r.check(WorkingTree()); got.Refused() || slices.Contains(got.Reports, gone) {
		t.Errorf("Check(working tree) = problems %+v, reports %+v; want neither naming the session file", got.Problems, got.Reports)
	}
	if got := r.check(Index()); got.Refused() || !slices.Contains(got.Reports, gone) {
		t.Errorf("Check(index) with the session file unstaged = problems %+v, reports %+v; want %+v reported", got.Problems, got.Reports, gone)
	}
}

func TestACommitThatSkippedTheHookIsCaughtAgainstTheDefaultBranch(t *testing.T) {
	for _, branch := range []string{"main", "feature"} {
		t.Run("on "+branch, func(t *testing.T) {
			r := newRepo(t, plainSettings)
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

// pulled is main with D1 and then D7k2mx pushed, by someone else, and this
// clone's own D8abcd put together with them, as a pull does, the log's lines
// in the order given, and committed.
func pulled(r *repo, order func(d1, pushed, mine string) string) {
	r.t.Helper()
	d1, pushed, mine := dec("D1"), dec("D7k2mx", "title", q("pushed")), dec("D8abcd", "title", q("mine"))
	r.write(logPath, d1)
	r.commit()
	r.write(logPath, d1+pushed)
	r.commit()
	r.shareAsMain()
	r.write(logPath, order(d1, pushed, mine))
	r.git("commit", "-qam", "pulled", "--no-verify")
}

func TestOnMainAfterAPullTheLogKeepsWhatWasPushedInEitherOrder(t *testing.T) {
	tests := []struct {
		name  string
		order func(d1, pushed, mine string) string
	}{
		{"what was pushed first, as a rebase leaves it", func(d1, pushed, mine string) string { return d1 + pushed + mine }},
		{"its own line first, as a merge's union rule may leave it", func(d1, pushed, mine string) string { return d1 + mine + pushed }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRepo(t, plainSettings)
			pulled(r, tt.order)

			if got := r.problems(WorkingTree()); len(got) != 0 {
				t.Errorf("Check() on main after a pull = %+v, want no problems", got)
			}
		})
	}
}

func TestOnMainAfterAPullALineThatWasPushedCantGo(t *testing.T) {
	r := newRepo(t, plainSettings)
	pulled(r, func(d1, _, mine string) string { return d1 + mine })

	got := r.problems(WorkingTree())

	if want := []Finding{{File: logPath, Line: 2, Text: mainBroke}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Check() on main having dropped the line pushed = %+v, want %+v", got, want)
	}
}

func TestOnABranchTheLocalMainAheadOfWhatWasPushedIsHeldToo(t *testing.T) {
	r := newRepo(t, plainSettings)
	r.write(logPath, dec("D1"))
	r.commit()
	r.shareAsMain()
	r.write(logPath, r.read(logPath)+dec("D2", "title", q("not yet pushed")))
	r.commit()
	r.git("checkout", "-q", "-b", "feature")
	r.write(logPath, strings.Replace(r.read(logPath), "not yet pushed", "changed", 1))
	r.git("commit", "-qam", "x", "--no-verify")

	got := r.problems(WorkingTree())

	want := []Finding{{File: logPath, Line: 2, Text: "changes what main holds: " + logKept + "; put main's text back"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Check() = %+v, want %+v", got, want)
	}
}

func TestABadCommitIsRecoveredByPuttingTheDefaultBranchsTextBack(t *testing.T) {
	r := newRepo(t, plainSettings)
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
	r := newRepo(t, plainSettings)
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
		{File: product, Line: 1, Text: "cites D9, which does not exist; a word that only looks like an id, such as a quarter or a product's name, " +
			"goes in a code span with what goes with it, such as `Q4 2027`, or in a fenced block, so it isn't read as one"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Check(commit HEAD) = %+v, want %+v", got, want)
	}
}

func TestCheckOfACommitThatDoesNotExistFails(t *testing.T) {
	r := newRepo(t, plainSettings)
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

// daliaLeft lists Lee, and Dalia, who has left.
const daliaLeft = "people = [\n  { id = \"" + lee + "\", name = \"Lee\" },\n  { id = \"" + dalia + "\", name = \"Dalia\", left = 2026-12-05 },\n]\n"

func TestTheIndexAndACommitAreJudgedByThePeopleTheyHold(t *testing.T) {
	r := newRepo(t, plainSettings)
	r.write(peopleFile, "people = [\n  { id = \""+lee+"\", name = \"Lee\" },\n]\n")
	r.commit()
	r.git("checkout", "-q", "-b", "feature")
	r.stage(logPath, dec("D1", "by", q(dalia)))
	r.write(peopleFile, leeAndDalia)
	unlisted := []Finding{{File: logPath, Line: 1, Text: "by names " + dalia + ", whom .ledger/people.toml doesn't list, and a person's line never leaves it; " +
		"put their line back in .ledger/people.toml as it was, as a commit before it was taken out holds it, with left if they had left; then, if they hadn't, run ledger leave " + dalia}}

	if got := r.problems(WorkingTree()); len(got) != 0 {
		t.Errorf("Check(working tree), its people file naming Dalia = %+v, want no problems", got)
	}
	if got := r.problems(Index()); !reflect.DeepEqual(got, unlisted) {
		t.Errorf("Check(index), its people file not listing Dalia = %+v, want %+v", got, unlisted)
	}
	r.git("commit", "-q", "--no-verify", "-m", "Dalia's decision")
	if got := r.problems(Commit("HEAD")); !reflect.DeepEqual(got, unlisted) {
		t.Errorf("Check(commit HEAD), its people file not listing Dalia = %+v, want %+v", got, unlisted)
	}
}

func TestASubjectHoldingNoSettingsHasNothingToCheck(t *testing.T) {
	r := newRepo(t, plainSettings)
	r.git("commit", "-q", "--allow-empty", "-m", "before Ledger", "--no-verify")
	r.write(".ledger.toml", "not = [toml\n")
	p, err := project.Locate(t.Context(), git.Repo{Runner: git.Exec{}, Dir: r.root}, record.Format)
	if err != nil {
		t.Fatal(err)
	}

	for s, what := range map[Subject]string{Index(): "the index", Commit("HEAD"): "commit HEAD"} {
		got, err := Checker{Git: git.Exec{}}.Check(t.Context(), p, s)

		want := Result{Reports: []Finding{{Text: "nothing to check: " + what + " holds no .ledger.toml"}}, Nothing: true}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("Check(%s), holding no settings, the working tree's unreadable = %+v, %v; want %+v", what, got, err, want)
		}
	}
}

func TestRemovingTheSettingsIsRefusedWhereWhatIsKeptHoldsThem(t *testing.T) {
	r := newRepo(t, plainSettings)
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
	r := newRepo(t, plainSettings)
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

// A line naming someone who has left, new to a branch, passes: it may have
// been made while they were on the project, and only ledger add holds a
// new entry to the people still on it (D90, D3nyz2).
func TestEntriesBySomeoneWhoHasLeftStayValidAndSoDoLinesNewToABranch(t *testing.T) {
	r := newRepo(t, plainSettings)
	r.write(logPath, dec("D1", "by", q(dalia))+question("Q1", "for", q(dalia)))
	r.commit()
	r.branchOff()
	r.write(peopleFile, daliaLeft)
	r.write(logPath, r.read(logPath)+dec("D2", "by", q("Claude"), "with", q(lee)))
	r.git("add", "-A")

	eachSubject(t, r, Result{Format: record.Format})

	r.write(logPath, r.read(logPath)+dec("D3", "by", q(dalia)))
	if got := r.problems(WorkingTree()); len(got) != 0 {
		t.Errorf("Check(working tree) of a line by Dalia new to the branch = %+v, want none", got)
	}
	r.git("commit", "-qam", "x", "--no-verify")
	if got := r.problems(Commit("HEAD")); len(got) != 0 {
		t.Errorf("Check(commit HEAD) of a line by Dalia new to the branch = %+v, want none", got)
	}
	r.git("checkout", "-q", "main")
	r.git("merge", "-q", "--ff-only", "feature")
	r.shareAsMain()
	if got := r.problems(Commit("HEAD")); len(got) != 0 {
		t.Errorf("Check(commit HEAD) on main once pushed = %+v, want none: main holds every line it has", got)
	}
}

func TestEntriesBySomeoneWhoHasLeftStayValidOnAMainNeverPushed(t *testing.T) {
	const zeros = "0000000000000000000000000000000000000000"
	for _, tt := range []struct {
		name    string
		remote  bool // origin is there, holding nothing yet
		subject Subject
	}{
		{"with no remote", false, Commit("HEAD")},
		{"pushed first to an empty remote", true, Pushed("HEAD", Push{Remote: "origin", Ref: "refs/heads/main", Tip: zeros})},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRepo(t, plainSettings)
			if !tt.remote {
				r.git("remote", "remove", "origin")
			}
			r.write(logPath, dec("D1", "by", q(dalia)))
			r.commit()
			r.write(peopleFile, daliaLeft)
			r.write(logPath, r.read(logPath)+dec("D2", "by", q("Claude"), "with", q(lee)))
			r.commit()

			if got := r.problems(tt.subject); len(got) != 0 {
				t.Errorf("Check(%+v) of main with Dalia having left = %+v, want none: main holds every line it has", tt.subject, got)
			}
		})
	}
}

func TestSessionFilesAreOnlyAddedToAtTheirEnd(t *testing.T) {
	r := newRepo(t, plainSettings)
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
	r := newRepo(t, plainSettings)
	r.commit()
	r.stage(".ledger/sessions/2026/12/02-p4tq8n.md", "# 2 Dec\n\n## Gold\n\nDraft.\n")
	r.stage(".ledger/sessions/2026/12/02-p4tq8n.md", "# 2 Dec\n\n## Gold\n\nRedrafted.\n")

	if got := r.problems(Index()); len(got) != 0 {
		t.Errorf("Check(index) = %+v, want no problems", got)
	}
}

// diverge has main and a branch, feature, each add an entry after a shared
// one, feature D7k2mx and main D8abcd, origin/main pointing at main, and
// feature checked out. It gives the log as each holds it.
func diverge(r *repo) (main, feature string) {
	r.t.Helper()
	return divergeAs(r, "D7k2mx", "D8abcd")
}

// divergeAs is diverge, feature's entry taking the id ours, and main's the
// id theirs.
func divergeAs(r *repo, ours, theirs string) (main, feature string) {
	r.t.Helper()
	r.write(logPath, dec("D1", "title", q("shared")))
	r.commit()
	r.git("checkout", "-q", "-b", "feature")
	r.write(logPath, r.read(logPath)+dec(ours, "title", q("feature")))
	r.commit()
	feature = r.read(logPath)
	r.git("checkout", "-q", "main")
	r.write(logPath, r.read(logPath)+dec(theirs, "title", q("main")))
	r.commit()
	main = r.read(logPath)
	r.shareAsMain()
	r.git("checkout", "-q", "feature")
	return main, feature
}

func TestABranchBehindTheDefaultBranchPasses(t *testing.T) {
	r := newRepo(t, plainSettings)
	diverge(r)

	if got := r.problems(WorkingTree()); len(got) != 0 {
		t.Errorf("Check() = %+v, want no problems", got)
	}
}

func TestARepositoryWithNoDefaultBranchKeepsHEADAlone(t *testing.T) {
	r := newRepo(t, plainSettings)
	r.git("checkout", "-q", "-b", "trunk")
	r.write(logPath, dec("D1"))
	r.commit()

	r.stage(logPath, r.read(logPath)+dec("D2"))
	if got := r.check(Index()); len(got.Problems) != 0 || len(got.Reports) != 0 {
		t.Errorf("Check(index) = %+v; want nothing found, and nothing said of the default branch", got)
	}
}

func TestARebaseWithTheDefaultBranchsTextFirstPasses(t *testing.T) {
	r := newRepo(t, plainSettings)
	main, feature := diverge(r)
	r.git("reset", "-q", "--hard", "main")
	r.write(logPath, main+strings.SplitAfter(feature, "\n")[1])
	r.commit()

	if got := r.problems(WorkingTree()); len(got) != 0 {
		t.Errorf("Check() = %+v, want no problems", got)
	}
}

// mergeTo has feature, checked out, merge main, its log written as log
// and staged, the merge not yet committed.
func (r *repo) mergeTo(log string) {
	r.t.Helper()
	r.git("merge", "-q", "-s", "ours", "--no-commit", "main")
	r.stage(logPath, log)
}

func TestAMergeKeepingEachSidesLinesInEitherOrderPasses(t *testing.T) {
	tests := []struct {
		name string
		log  func(main, feature string) string
	}{
		{"HEAD's lines first, as git's union rule puts them", func(main, feature string) string { return feature + strings.SplitAfter(main, "\n")[1] }},
		{"the merged branch's lines first", func(main, feature string) string { return main + strings.SplitAfter(feature, "\n")[1] }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRepo(t, plainSettings)
			main, feature := diverge(r)
			r.mergeTo(tt.log(main, feature))

			if got := r.problems(Index()); len(got) != 0 {
				t.Errorf("Check(index) = %+v, want no problems", got)
			}
			r.git("commit", "-q", "--no-verify", "-m", "merge")
			if got := r.problems(Commit("HEAD")); len(got) != 0 {
				t.Errorf("Check(commit HEAD) of the merge = %+v, want no problems", got)
			}
		})
	}
}

func TestAMergeThatDropsASidesLinesIsRefused(t *testing.T) {
	tests := []struct {
		name string
		log  func(main, feature string) string
		want Finding
	}{
		{"the merged branch's", func(_, feature string) string { return feature }, Finding{File: logPath, Line: 2,
			Text: "changes what the branch being merged holds: " + logKept + "; put the merged branch's text back"}},
		{"HEAD's", func(main, _ string) string { return main }, Finding{File: logPath, Line: 2,
			Text: "changes what HEAD holds: " + logKept + "; put HEAD's text back"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRepo(t, plainSettings)
			main, feature := diverge(r)
			r.mergeTo(tt.log(main, feature))

			if got := r.problems(Index()); !reflect.DeepEqual(got, []Finding{tt.want}) {
				t.Errorf("Check(index) with %s lines dropped = %+v, want %+v", tt.name, got, tt.want)
			}
		})
	}
}

// TestTheIndexOfAMergeGitMadeKeepsHEADsLinesWhereverTheMergePutThem stages
// the merge as git does before its pre-merge-commit hook, with no
// MERGE_HEAD yet.
func TestTheIndexOfAMergeGitMadeKeepsHEADsLinesWhereverTheMergePutThem(t *testing.T) {
	tests := []struct {
		name    string
		subject Subject
		log     func(main, feature string) string
		want    []Finding
	}{
		{"a merge, the merged branch's lines first", Merge(), func(main, feature string) string { return main + strings.SplitAfter(feature, "\n")[1] }, nil},
		{"a merge dropping HEAD's lines", Merge(), func(main, _ string) string { return main },
			[]Finding{{File: logPath, Line: 2, Text: "changes what HEAD holds: " + logKept + "; put HEAD's text back"}}},
		{"a commit, the default branch's lines first", Index(), func(main, feature string) string { return main + strings.SplitAfter(feature, "\n")[1] },
			[]Finding{{File: logPath, Line: 2, Text: headBroke}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRepo(t, plainSettings)
			main, feature := diverge(r)
			r.stage(logPath, tt.log(main, feature))

			if got := r.problems(tt.subject); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Check(%+v) = %+v, want %+v", tt.subject, got, tt.want)
			}
		})
	}
}

func TestAMergeOfTwoEntriesWithOneIDIsRefusedNamingBothAndPassesOnceMendedByHand(t *testing.T) {
	r := newRepo(t, plainSettings)
	main, feature := divergeAs(r, "D7k2mx", "D7k2mx")
	r.mergeTo(feature + strings.SplitAfter(main, "\n")[1])

	got := r.problems(Index())

	refused := "D7k2mx is the id of line 3 too, which the default branch holds: two entries have one id; mend the log by hand"
	if len(got) != 1 || got[0].Line != 2 || !strings.HasPrefix(got[0].Text, refused) {
		t.Errorf("Check(index) of a merge whose sides each made D7k2mx = %+v, want the branch's line 2 refused, %q", got, refused)
	}
	r.stage(logPath, strings.Replace(r.read(logPath), `"id":"D7k2mx","date":"2026-12-01","by":"p4tq8n","said":`+said+`,"area":"a","title":"feature"`,
		`"id":"D9mnpq","date":"2026-12-01","by":"p4tq8n","said":`+said+`,"area":"a","title":"feature"`, 1))
	if got := r.problems(Index()); len(got) != 0 {
		t.Errorf("Check(index) once the branch's entry takes a new id = %+v, want no problems", got)
	}
	r.stage(logPath, strings.Replace(r.read(logPath), `"title":"shared"`, `"title":"rewritten"`, 1))
	want := []Finding{{File: logPath, Line: 1, Text: "changes what HEAD holds: " + logKept + "; put HEAD's text back"}}
	if got := r.problems(Index()); !reflect.DeepEqual(got, want) {
		t.Errorf("Check(index) of a mend that rewrites the default branch's line too = %+v, want %+v", got, want)
	}
}

// TestALineMentioningAnotherIDIsHeldWhereNoIDClashes rewrites or drops a
// note on D1, which another line makes, with no two entries having one id:
// with no clash, no line is free to change, wherever HEAD is.
func TestALineMentioningAnotherIDIsHeldWhereNoIDClashes(t *testing.T) {
	note := entry("note", "date", q("2026-12-01"), "by", q(lee), "said", said, "id", q("D1"), "text", q("Sam says refunds pro-rate."))
	rewritten := func(log string) string { return strings.Replace(log, "refunds pro-rate", "refunds never pro-rate", 1) }
	noted := func(r *repo) {
		r.write(logPath, r.read(logPath)+note)
		r.commit()
	}
	mainMovesOn := func(r *repo) string {
		r.git("checkout", "-q", "main")
		r.write(logPath, r.read(logPath)+dec("D8abcd"))
		r.commit()
		return dec("D8abcd")
	}
	tests := []struct {
		name string
		log  func(r *repo) string // the log staged, once the repository is set up
		want []Finding
	}{
		{"rewritten on a pushed branch", func(r *repo) string {
			r.shareAsMain()
			r.git("checkout", "-q", "-b", "feature")
			noted(r)
			r.git("update-ref", "refs/remotes/origin/feature", "HEAD")
			return rewritten(r.read(logPath))
		}, []Finding{{File: logPath, Line: 2, Text: headBroke}}},
		{"rewritten on main with no remote", func(r *repo) string {
			noted(r)
			return rewritten(r.read(logPath))
		}, []Finding{{File: logPath, Line: 2, Text: headBroke}}},
		{"rewritten on main in sync with its remote", func(r *repo) string {
			noted(r)
			r.shareAsMain()
			return rewritten(r.read(logPath))
		}, []Finding{{File: logPath, Line: 2, Text: headBroke}}},
		{"rewritten in a merge of main into the branch", func(r *repo) string {
			r.git("checkout", "-q", "-b", "feature")
			noted(r)
			mains := mainMovesOn(r)
			r.shareAsMain()
			r.git("checkout", "-q", "feature")
			r.git("merge", "-q", "-s", "ours", "--no-commit", "main")
			return rewritten(r.read(logPath)) + mains
		}, []Finding{{File: logPath, Line: 2, Text: "changes what HEAD holds: " + logKept + "; put HEAD's text back"}}},
		{"dropped in a merge of the branch into main", func(r *repo) string {
			r.git("checkout", "-q", "-b", "feature")
			noted(r)
			mainMovesOn(r)
			r.git("merge", "-q", "-s", "ours", "--no-commit", "feature")
			return r.read(logPath)
		}, []Finding{{File: logPath, Line: 2, Text: "changes what the branch being merged holds: " + logKept + "; put the merged branch's text back"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRepo(t, plainSettings)
			r.write(logPath, dec("D1"))
			r.commit()
			r.stage(logPath, tt.log(r))

			if got := r.problems(Index()); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Check(index) = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestAMergingPullOnMainNamesAndFreesTheLocalLine has local main make
// D7k2mx, unpushed, while origin/main makes it by another line, then merges
// origin/main, as git pull with no rebase does: with a remote, the remote
// is the default branch, so main's own line is the one to rename.
func TestAMergingPullOnMainNamesAndFreesTheLocalLine(t *testing.T) {
	r := newRepo(t, plainSettings)
	r.write(logPath, dec("D1"))
	r.commit()
	r.git("checkout", "-q", "-b", "upstream")
	r.write(logPath, r.read(logPath)+dec("D7k2mx", "title", q("theirs")))
	r.commit()
	r.git("update-ref", "refs/remotes/origin/main", "HEAD")
	r.git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	r.git("checkout", "-q", "main")
	r.git("branch", "-q", "-D", "upstream")
	mine := dec("D7k2mx", "title", q("mine"))
	r.write(logPath, r.read(logPath)+mine)
	r.commit()
	r.git("merge", "-q", "-s", "ours", "--no-commit", "origin/main")
	merged := r.read(logPath) + dec("D7k2mx", "title", q("theirs"))
	r.stage(logPath, merged)

	got := r.problems(Index())

	refused := "D7k2mx is the id of line 3 too, which the default branch holds: two entries have one id; mend the log by hand"
	if len(got) != 1 || got[0].Line != 2 || !strings.HasPrefix(got[0].Text, refused) {
		t.Errorf("Check(index) of the pull = %+v, want main's own line 2 refused, %q", got, refused)
	}
	r.stage(logPath, strings.Replace(merged, mine, dec("D9mnpq", "title", q("mine")), 1))
	if got := r.problems(Index()); len(got) != 0 {
		t.Errorf("Check(index) once main's own line is renamed = %+v, want no problems", got)
	}
	r.stage(logPath, strings.Replace(merged, dec("D7k2mx", "title", q("theirs")), dec("D9mnpq", "title", q("theirs")), 1))
	want := []Finding{{File: logPath, Line: 3, Text: "changes what the branch being merged holds: " + logKept + "; put the merged branch's text back"}}
	if got := r.problems(Index()); !reflect.DeepEqual(got, want) {
		t.Errorf("Check(index) once origin's line is renamed instead = %+v, want %+v", got, want)
	}
}

// TestAClashTheDefaultBranchHoldsIsHeldAtCommit has main make D7k2mx twice
// and push it, as only a commit past the hooks can: HEAD is at origin/main,
// which holds both lines, so neither is free, and the refusal says the mend
// skips the hooks too.
func TestAClashTheDefaultBranchHoldsIsHeldAtCommit(t *testing.T) {
	r := newRepo(t, plainSettings)
	first, second := dec("D7k2mx", "title", q("first")), dec("D7k2mx", "title", q("second"))
	r.write(logPath, dec("D1")+first+second)
	r.commit()
	r.shareAsMain()

	got := r.problems(WorkingTree())

	refused := "D7k2mx is already the id of line 2: two entries have one id, and the default branch holds both; mend the log by hand: give one of the two"
	if len(got) != 1 || got[0].Line != 3 || !strings.HasPrefix(got[0].Text, refused) || !strings.Contains(got[0].Text, "--no-verify") {
		t.Errorf("Check() of the pushed clash = %+v, want line 3 refused, %q, saying to skip the hooks", got, refused)
	}
	r.stage(logPath, dec("D1")+dec("D9mnpq", "title", q("first"))+second)
	if got := r.problems(Index()); len(got) == 0 || got[0].Line != 2 || got[0].Text != headBroke {
		t.Errorf("Check(index) renaming the pushed first line = %+v, want line 2 refused, %q", got, headBroke)
	}
}

// TestAMendOnMainHoldsEveryOtherLine merges into main, whose own D2abcd and
// D7k2mx aren't pushed, a branch whose entry takes D7k2mx too.
func TestAMendOnMainHoldsEveryOtherLine(t *testing.T) {
	mended := func(log string) string {
		return strings.Replace(log, `"id":"D7k2mx","date":"2026-12-01","by":"p4tq8n","said":`+said+`,"area":"a","title":"feature"`,
			`"id":"D9mnpq","date":"2026-12-01","by":"p4tq8n","said":`+said+`,"area":"a","title":"feature"`, 1)
	}
	older := dec("D2abcd", "title", q("older"))
	mendings := []struct {
		name string
		log  func(merged string) string
		want []Finding
	}{
		{"the branch's entry alone", mended, nil},
		{"and main's older line taken out", func(merged string) string { return mended(strings.Replace(merged, older, "", 1)) },
			[]Finding{{File: logPath, Line: 2, Text: "changes what HEAD holds: " + logKept + "; put HEAD's text back"}}},
		{"and main's older line rewritten", func(merged string) string { return mended(strings.Replace(merged, `"older"`, `"rewritten"`, 1)) },
			[]Finding{{File: logPath, Line: 2, Text: "changes what HEAD holds: " + logKept + "; put HEAD's text back"}}},
	}
	for _, pushed := range []bool{true, false} {
		for _, tt := range mendings {
			t.Run(map[bool]string{true: "D1 pushed", false: "no remote branch"}[pushed]+"/"+tt.name, func(t *testing.T) {
				r := newRepo(t, plainSettings)
				r.write(logPath, dec("D1"))
				r.commit()
				if pushed {
					r.shareAsMain()
				}
				r.git("checkout", "-q", "-b", "feature")
				r.write(logPath, r.read(logPath)+dec("D7k2mx", "title", q("feature")))
				r.commit()
				r.git("checkout", "-q", "main")
				r.write(logPath, r.read(logPath)+older+dec("D7k2mx", "title", q("main")))
				r.commit()
				r.git("merge", "-q", "-s", "ours", "--no-commit", "feature")
				merged := r.read(logPath) + dec("D7k2mx", "title", q("feature"))

				r.stage(logPath, tt.log(merged))

				if got := r.problems(Index()); !reflect.DeepEqual(got, tt.want) {
					t.Errorf("Check(index) of the merge mended, %s = %+v, want %+v", tt.name, got, tt.want)
				}
			})
		}
	}
}

// TestASquashOfABranchThatMergedMainKeepsHEADsLinesInOrder squashes onto
// main a branch that merged main before main moved on: union put the
// branch's line among main's, each of HEAD's lines kept in order.
func TestASquashOfABranchThatMergedMainKeepsHEADsLinesInOrder(t *testing.T) {
	r := newRepo(t, plainSettings)
	r.write(logPath, dec("D1"))
	r.commit()
	r.git("checkout", "-q", "-b", "feature")
	r.write(logPath, r.read(logPath)+dec("D7k2mx", "title", q("feature")))
	r.commit()
	r.git("checkout", "-q", "main")
	r.write(logPath, r.read(logPath)+dec("D8abcd", "title", q("main")))
	r.commit()
	r.git("checkout", "-q", "feature")
	r.git("merge", "-q", "--no-edit", "--no-verify", "main")
	r.git("checkout", "-q", "main")
	r.write(logPath, r.read(logPath)+dec("D9mnpq", "title", q("main again")))
	r.commit()

	r.git("merge", "-q", "--squash", "feature")

	if got := r.problems(Index()); len(got) != 0 {
		t.Errorf("Check(index) of the squash = %+v, want no problems", got)
	}
	r.git("commit", "-q", "--no-verify", "--no-edit")
	r.stage(logPath, r.read(logPath))
	r.git("reset", "-q", "--soft", "HEAD~1")
	if got := r.problems(Index()); len(got) == 0 || got[0].Text != headBroke {
		t.Errorf("Check(index) of the same text, no squash under way = %+v, want HEAD held to its end", got)
	}
}

// TestAMergeByTheOursStrategyIsRefusedWhereItDropsTheDefaultBranchsLines
// merges main into a branch keeping the branch's text alone: the commit
// holds main's tip, so the default branch's lines are held to it.
func TestAMergeByTheOursStrategyIsRefusedWhereItDropsTheDefaultBranchsLines(t *testing.T) {
	r := newRepo(t, plainSettings)
	diverge(r)
	r.git("merge", "-q", "-s", "ours", "--no-verify", "-m", "merge", "main")

	if got := r.problems(Commit("HEAD")); !reflect.DeepEqual(got, []Finding{{File: logPath, Line: 2, Text: mainBroke}}) {
		t.Errorf("Check(commit HEAD) of a merge keeping the branch's log alone = %+v, want it refused against origin/main", got)
	}
}

func TestACommitMendingAClashARebaseBroughtInPasses(t *testing.T) {
	r := newRepo(t, plainSettings)
	main, feature := divergeAs(r, "D7k2mx", "D7k2mx")
	r.git("reset", "-q", "--hard", "main")
	r.write(logPath, main+strings.SplitAfter(feature, "\n")[1])
	r.git("commit", "-qam", "rebased", "--no-verify")

	r.stage(logPath, main+strings.Replace(strings.SplitAfter(feature, "\n")[1], "D7k2mx", "D9mnpq", 1))

	if got := r.problems(Index()); len(got) != 0 {
		t.Errorf("Check(index) mending HEAD's clash = %+v, want no problems", got)
	}
}

func TestAPushedCommitIsHeldToOriginMainWithNoOriginHEAD(t *testing.T) {
	r := newRepo(t, plainSettings)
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

	want := []Finding{{File: logPath, Line: 1, Text: mainBroke}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Check(commit HEAD) pushed with no origin/HEAD = %+v, want %+v", got, want)
	}
}

func TestABehindBranchThatRewritesTheMergeBasesTextIsRefused(t *testing.T) {
	r := newRepo(t, plainSettings)
	diverge(r)
	r.write(logPath, strings.Replace(r.read(logPath), "shared", "changed", 1))
	r.commit()

	got := r.problems(WorkingTree())

	if want := []Finding{{File: logPath, Line: 1, Text: mainBroke}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Check() = %+v, want %+v", got, want)
	}
}

// TestAConflictIsReportedAloneButNotWhenJudgingACommit has each side write
// the product page its own way: union merges the log, but not a page.
func TestAConflictIsReportedAloneButNotWhenJudgingACommit(t *testing.T) {
	r := newRepo(t, plainSettings)
	diverge(r)
	r.write(".ledger/product.md", "- The branch's point.\n")
	r.commit()
	r.git("checkout", "-q", "main")
	r.write(".ledger/product.md", "- Main's point.\n")
	r.commit()
	r.git("checkout", "-q", "feature")
	r.gitMay("merge", "-q", "main")

	want := Result{Problems: []Finding{{Text: "the index has unmerged entries, a conflict in .ledger/product.md: resolve it, then check again"}}}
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
	r := newRepo(t, settingsWith("frozen = [\".ledger/history/\", \"docs/old.md\"]\n"))
	r.write(historyPath, "# Old\n\nFirst.\n")
	r.write("docs/old.md", "# Old docs\n")
	r.commit()
	r.branchOff()
	const why = "a frozen file never changes once committed"

	r.stage(historyPath, "# Old\n\nFirst.\nMore.\n")
	r.stage("docs/old.md", "# New docs\n")
	r.stage(".ledger/history/new.md", "# New\n")
	want := []Finding{
		{File: ".ledger/history/old.md", Line: 4, Text: "changes what HEAD holds: " + why + "; put HEAD's text back" + onPurpose},
		{File: "docs/old.md", Line: 1, Text: "changes what HEAD holds: " + why + "; put HEAD's text back" + onPurpose},
	}
	if got := r.problems(Index()); !reflect.DeepEqual(got, want) {
		t.Errorf("Check(index) = %+v, want %+v", got, want)
	}

	r.commit()
	want = []Finding{
		{File: ".ledger/history/old.md", Line: 4, Text: "changes what origin/main holds: " + why + "; put origin/main's text back" + onPurpose},
		{File: "docs/old.md", Line: 1, Text: "changes what origin/main holds: " + why + "; put origin/main's text back" + onPurpose},
	}
	if got := r.problems(Commit("HEAD")); !reflect.DeepEqual(got, want) {
		t.Errorf("Check(commit HEAD) = %+v, want %+v", got, want)
	}
}

func TestABuiltSpecNeverChangesOnceCommittedWithNoSettingFreezingIt(t *testing.T) {
	const built = ".ledger/specs/built/first.md"
	r := newRepo(t, plainSettings)
	r.write(built, "# First\n")
	r.commit()
	r.branchOff()

	r.stage(built, "# First, rewritten\n")

	want := []Finding{{File: built, Line: 1, Text: "changes what HEAD holds: a built spec never changes once committed; put HEAD's text back; a later decision replaces its decisions"}}
	if got := r.problems(Index()); !reflect.DeepEqual(got, want) {
		t.Errorf("Check(index) = %+v, want %+v", got, want)
	}
}

func TestEvidenceIsJudgedAsTheSubjectHoldsIt(t *testing.T) {
	r := newRepo(t, plainSettings)
	r.write("pipeline/E1/data.json", "{}\n")
	r.commit()
	r.write(logPath, exp("E1", "evidence", `["../pipeline/E1/data.json","../pipeline/E1/"]`))
	r.git("add", "-A")
	r.git("rm", "-q", "--cached", "pipeline/E1/data.json")

	if got := r.check(WorkingTree()); slices.ContainsFunc(got.Reports, func(f Finding) bool { return f.File == logPath }) {
		t.Errorf("Check(working tree) = reports %+v, want none of the log", got.Reports)
	}
	want := []Finding{
		{File: logPath, Line: 1, Text: "evidence ../pipeline/E1/data.json is not in the index: git add pipeline/E1/data.json"},
		{File: logPath, Line: 1, Text: "evidence ../pipeline/E1/ is not in the index: git add pipeline/E1"},
	}
	got := r.check(Index())
	if got.Refused() || !slices.Contains(got.Reports, want[0]) || !slices.Contains(got.Reports, want[1]) {
		t.Errorf("Check(index) = problems %+v, reports %+v; want none, and %+v among the reports", got.Problems, got.Reports, want)
	}
}

func TestAFileTheLogNamesCanGoWithoutBlockingACommit(t *testing.T) {
	r := newRepo(t, plainSettings)
	r.write("src/a.go", "package a\n")
	committed := dec("D1", "evidence", `["../src/a.go"]`)
	r.write(logPath, committed)
	r.commit()
	r.shareAsMain()
	r.git("rm", "-q", "src/a.go")
	gone := func(line int, where string) Finding {
		return Finding{File: logPath, Line: line, Text: "evidence ../src/a.go is not in " + where}
	}

	for s, where := range map[Subject]string{WorkingTree(): "the working tree", Index(): "the index"} {
		if got := r.check(s); got.Refused() || !slices.Contains(got.Reports, gone(1, where)) {
			t.Errorf("Check(%+v) once src/a.go is gone = problems %+v, reports %+v; want it reported, not refused", s, got.Problems, got.Reports)
		}
	}
	r.commit()
	if got := r.check(Commit("HEAD")); got.Refused() || !slices.Contains(got.Reports, gone(1, "this commit")) {
		t.Errorf("Check(commit HEAD) deleting src/a.go = problems %+v, reports %+v; want it reported, not refused", got.Problems, got.Reports)
	}
	r.stage(logPath, committed+dec("D2", "evidence", `["../src/a.go"]`))
	if got := r.check(Index()); got.Refused() || !slices.Contains(got.Reports, gone(2, "the index")) {
		t.Errorf("Check(index) adding a line naming src/a.go, gone = problems %+v, reports %+v; want it reported, not refused", got.Problems, got.Reports)
	}
}

func TestTheIndexSaysWhyItLacksWhatTheLogNames(t *testing.T) {
	r := newRepo(t, plainSettings)
	r.write(".gitignore", "data/\n")
	r.write("notes/b2.txt", "b2\n")
	r.write("src/b.go", "package b\n")
	if err := os.Symlink("src/b.go", filepath.Join(r.root, "link")); err != nil {
		t.Fatal(err)
	}
	r.commit()
	r.stage(logPath, dec("D1", "evidence", `["../src/a.go","notes/b2.txt","../data/big.csv","../link","../.git/HEAD","/etc/hosts"]`, "sources", `["R7"]`))
	r.write("src/a.go", "package a\n")
	r.write("data/big.csv", "1,2\n")
	r.write(".ledger/research/07-survey.md", "# Survey\n")

	got := r.check(Index())

	reported := func(text string) Finding { return Finding{File: logPath, Line: 1, Text: text} }
	want := []Finding{
		reported("evidence ../src/a.go is not in the index: git add src/a.go"),
		reported("evidence notes/b2.txt is not in the index: a path in the record is read from .ledger/, so this names .ledger/notes/b2.txt; " +
			"the repository's notes/b2.txt is ../notes/b2.txt from there"),
		reported("evidence ../data/big.csv is ignored by git, so no commit holds it"),
		reported("evidence ../.git/HEAD is inside .git/, which no commit holds"),
		reported("evidence /etc/hosts is outside the repository, so no commit can hold it"),
		reported("sources R7, whose report research/07-survey.md is not in the index: git add .ledger/research/07-survey.md"),
	}
	var ofTheLog []Finding
	for _, f := range got.Reports {
		if f.File == logPath {
			ofTheLog = append(ofTheLog, f)
		}
	}
	if got.Refused() || !sameFindings(ofTheLog, want) {
		t.Errorf("Check(index) = problems %+v, reports of the log\n%+v\nwant none, and\n%+v: the link, in the index, is held", got.Problems, ofTheLog, want)
	}
}

func TestEvidenceInsideASubmoduleIsHeldWhereTheSubmoduleIs(t *testing.T) {
	r := newRepo(t, plainSettings)
	lib := t.TempDir()
	if err := os.MkdirAll(filepath.Join(lib, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lib, "docs", "README.md"), []byte("# Lib\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "-A"},
		{"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "lib"},
	} {
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = lib
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %q in the submodule's repository: %v\n%s", args, err, out)
		}
	}
	r.git("-c", "protocol.file.allow=always", "submodule", "add", "-q", lib, "vendor/lib")
	inside := `["../vendor/lib/docs/README.md"]`
	r.write(logPath, dec("D1", "evidence", inside))
	r.commit()
	r.shareAsMain()

	added, err := r.project().Adder(git.Exec{}, time.Now, record.RandomID, lee).Add(t.Context(),
		[]byte(`{"type":"decision","by":"p4tq8n","said":`+said+`,"area":"a","title":"t","text":"x","evidence":`+inside+`}`))
	if err != nil {
		t.Fatalf("Add(evidence inside a submodule) = %v, want it taken", err)
	}
	r.commit()
	for _, s := range []Subject{
		WorkingTree(), Index(), Commit("HEAD"), Pushed("HEAD", Push{Remote: "origin", Ref: "refs/heads/main", Tip: "0000000000000000000000000000000000000000"}),
	} {
		got, err := Checker{Git: git.Exec{}}.Check(t.Context(), r.project(), s)
		names := slices.ContainsFunc(got.Reports, func(f Finding) bool { return strings.Contains(f.Text, "vendor") })
		if err != nil || got.Refused() || names {
			t.Errorf("Check(%+v) with %s's evidence inside a submodule = problems %+v, reports %+v, %v; want nothing said of it",
				s, added.ID, got.Problems, got.Reports, err)
		}
	}
}

func TestAPlaceNotASessionFileNorFrozenIsRefused(t *testing.T) {
	r := newRepo(t, plainSettings)
	r.commit()
	r.stage(logPath, dec("D1", "said", q("product.md#product")))

	want := []Finding{{File: logPath, Line: 1, Text: "said product.md#product, but product.md is not frozen in .ledger.toml"}}
	if got := r.problems(Index()); !reflect.DeepEqual(got, want) {
		t.Errorf("Check(index) of a said in a page = %+v, want %+v", got, want)
	}
}

func TestAPagesEntryNamingAFileGitIgnoresSaysSo(t *testing.T) {
	r := newRepo(t, settingsWith("pages = [\"notes.md\"]\n"))
	r.write(".gitignore", "notes.md\n")
	r.write("notes.md", "- Nothing cited.\n")
	r.commit()

	want := []Finding{{File: ".ledger.toml", Text: `pages entry "notes.md" is ignored by git, so no commit holds it`}}
	for _, s := range []Subject{WorkingTree(), Index()} {
		if got := r.check(s); got.Refused() || !reflect.DeepEqual(r.settingsReports(s), want) {
			t.Errorf("Check(%+v) = problems %+v, reports %+v; want no problems, and %+v reported", s, got.Problems, got.Reports, want)
		}
	}
}

func TestPagesAreMatchedAgainstWhatTheSubjectHolds(t *testing.T) {
	r := newRepo(t, settingsWith("pages = [\"docs/*.md\", \"*.md\", \".ledger/spec.md\"]\n"))
	r.write("docs/a.md", "- (D9)\n")
	r.write("README.md", "- (D8)\n")
	r.write(".ledger/spec.md", "- (D7)\n")
	r.commit()
	r.write("docs/a.md", "- Nothing cited.\n")
	r.write("README.md", "")
	r.write(".ledger/spec.md", "")

	want := []Finding{
		{File: "docs/a.md", Line: 1, Text: "cites D9" + missingID},
		{File: "README.md", Line: 1, Text: "cites D8" + missingID},
		{File: ".ledger/spec.md", Line: 1, Text: "cites D7" + missingID},
	}
	for _, s := range []Subject{Index(), Commit("HEAD")} {
		if got := r.problems(s); !sameFindings(got, want) {
			t.Errorf("Check(%+v) = %+v, want %+v", s, got, want)
		}
	}
	if got := r.problems(WorkingTree()); len(got) != 0 {
		t.Errorf("Check(working tree) = %+v, want no problems", got)
	}
	r.git("rm", "-q", "-r", "--cached", "docs")
	want = want[1:]
	unstaged := []Finding{
		{File: ".ledger.toml", Text: `pages entry "docs/*.md" matches no file in the index, though it matches docs/a.md in the working tree: git add docs/a.md`},
	}
	if got := r.problems(Index()); !sameFindings(got, want) || !reflect.DeepEqual(r.settingsReports(Index()), unstaged) {
		t.Errorf("Check(index) with docs/ unstaged = problems %+v, reports %+v; want problems %+v, and %+v reported",
			got, r.settingsReports(Index()), want, unstaged)
	}
	if err := os.RemoveAll(filepath.Join(r.root, "docs")); err != nil {
		t.Fatal(err)
	}
	gone := []Finding{{File: ".ledger.toml", Text: `pages entry "docs/*.md" matches no file, so it checks nothing: name a file there is, or take the entry out`}}
	if got := r.problems(Index()); !sameFindings(got, want) || !reflect.DeepEqual(r.settingsReports(Index()), gone) {
		t.Errorf("Check(index) with docs/ gone = problems %+v, reports %+v; want problems %+v, and %+v reported",
			got, r.settingsReports(Index()), want, gone)
	}
}

func TestTheWorkingTreeAndTheIndexMatchPagesAgainstTheFilesGitSees(t *testing.T) {
	r := newRepo(t, settingsWith("pages = [\"docs/*.md\", \"*/notes.md\"]\n"))
	r.write(".gitignore", "docs/draft.md\n.cache/\n")
	r.write("docs/a.md", "- Nothing cited.\n")
	r.commit()
	r.write("docs/draft.md", "- (D9)\n")
	r.write(".cache/notes.md", "- (D8)\n")

	nothing := []Finding{{File: ".ledger.toml", Text: `pages entry "*/notes.md" matches no file, so it checks nothing: name a file there is, or take the entry out`}}
	for _, s := range []Subject{WorkingTree(), Index()} {
		if got := r.check(s); got.Refused() || !reflect.DeepEqual(r.settingsReports(s), nothing) {
			t.Errorf("Check(%+v) = problems %+v, reports %+v; want only */notes.md reported as matching nothing: ignored files are no pages",
				s, got.Problems, got.Reports)
		}
	}
	r.write("docs/b.md", "- (D7)\n")
	want := Finding{File: "docs/b.md", Line: 1, Text: "cites D7" + missingID}
	if got := r.problems(WorkingTree()); !slices.Contains(got, want) {
		t.Errorf("Check(working tree) with docs/b.md untracked = %+v, want %+v among them", got, want)
	}
}

// missingID is what a page citing an id that doesn't exist is told, after
// the id.
const missingID = ", which does not exist; a word that only looks like an id, such as a quarter or a product's name, " +
	"goes in a code span with what goes with it, such as `Q4 2027`, or in a fenced block, so it isn't read as one"

// sameFindings reports whether got holds the findings of want, in any order.
func sameFindings(got, want []Finding) bool {
	if len(got) != len(want) {
		return false
	}
	for _, w := range want {
		if !slices.Contains(got, w) {
			return false
		}
	}
	return true
}

func TestCheckReportsHooksNotTurnedOn(t *testing.T) {
	r := newRepo(t, plainSettings)
	r.git("config", "--local", "--remove-section", "hook.ledger-pre-push")

	got := r.check(WorkingTree())

	want := []Finding{{Text: "git hooks are off, so nothing checks the record before a push: hook.ledger-pre-push isn't in git's config; run ledger init"}}
	if len(got.Problems) != 0 || !reflect.DeepEqual(got.Reports, want) {
		t.Errorf("Check() = %+v, want only the report %+v", got, want)
	}
}

func TestCheckReportsLedgersClaudeCodeSetupMissingWhateverItJudges(t *testing.T) {
	r := newRepo(t, plainSettings)
	r.commit()
	for _, name := range []string{claudehooks.SettingsFile, claudesetup.DirFile} {
		if err := os.Remove(filepath.Join(r.root, filepath.FromSlash(name))); err != nil {
			t.Fatal(err)
		}
	}
	var want []Finding
	for _, text := range claudesetup.Read(r.root).Reports() {
		want = append(want, Finding{Text: text})
	}

	for _, s := range []Subject{WorkingTree(), Index(), Commit("HEAD")} {
		got := r.check(s)

		if len(want) != 2 || got.Refused() || !reflect.DeepEqual(got.Reports, want) {
			t.Errorf("Check(%+v) = %+v, want only the reports %+v, never refused", s, got, want)
		}
	}
}

// citesD9 is what a check says of a page's line citing D9, which doesn't
// exist.
const citesD9 = "cites D9, which does not exist; a word that only looks like an id, such as a quarter or a product's name, " +
	"goes in a code span with what goes with it, such as `Q4 2027`, or in a fenced block, so it isn't read as one"

// eachSubject checks r's working tree, its index, then, committing it,
// HEAD, each found as want says.
func eachSubject(t *testing.T, r *repo, want Result) {
	t.Helper()
	for name, s := range map[string]Subject{"the working tree": WorkingTree(), "the index": Index()} {
		if got := r.check(s); !reflect.DeepEqual(got, want) {
			t.Errorf("Check(%s) = %+v,\nwant %+v", name, got, want)
		}
	}
	r.git("commit", "-q", "--no-verify", "-m", "x")
	if got := r.check(Commit("HEAD")); !reflect.DeepEqual(got, want) {
		t.Errorf("Check(commit HEAD) = %+v,\nwant %+v", got, want)
	}
}

func (r *repo) link(link, target string) {
	r.t.Helper()
	if err := os.Symlink(target, filepath.Join(r.root, link)); err != nil {
		r.t.Fatal(err)
	}
}

func TestAPageThatIsALinkIsCheckedThroughItInEachSubject(t *testing.T) {
	r := newRepo(t, settingsWith("pages = [\"CLAUDE.md\"]\n"))
	r.write(logPath, dec("D1"))
	r.write("AGENTS.md", "# Agents\n\n- Rests on D9.\n")
	r.link("CLAUDE.md", "AGENTS.md")
	r.git("add", "-A")

	eachSubject(t, r, Result{Problems: []Finding{{File: "AGENTS.md", Line: 3, Through: "CLAUDE.md", Text: citesD9}}, Format: record.Format})
}

func TestAPageThatIsALinkIsHeldToTheLimitOfItsOwnPath(t *testing.T) {
	r := newRepo(t, settingsWith("pages = [\"CLAUDE.md\"]\npage_limits = { \"CLAUDE.md\" = 2 }\n"))
	r.write(logPath, dec("D1"))
	r.write("AGENTS.md", "# Agents\n\n- Rests on D1.\n")
	r.link("CLAUDE.md", "AGENTS.md")
	r.git("add", "-A")

	eachSubject(t, r, Result{Reports: []Finding{{File: "AGENTS.md", Through: "CLAUDE.md", Text: "3 lines, past its limit of 2"}}, Format: record.Format})
}

func TestAFileTwoPagesEntriesReachIsCheckedOnceUnderTheFirst(t *testing.T) {
	r := newRepo(t, settingsWith("pages = [\"CLAUDE.md\", \"*.md\"]\n"))
	r.write(logPath, dec("D1"))
	r.write("AGENTS.md", "# Agents\n\n- Rests on D9.\n")
	r.link("CLAUDE.md", "AGENTS.md")
	r.link("GEMINI.md", "CLAUDE.md")
	r.git("add", "-A")

	eachSubject(t, r, Result{Problems: []Finding{{File: "AGENTS.md", Line: 3, Through: "CLAUDE.md", Text: citesD9}}, Format: record.Format})
}

func TestAPageLinkingOutOfTheRepositoryToAFolderOrToNothingIsReportedOncePerTarget(t *testing.T) {
	r := newRepo(t, settingsWith("pages = [\"OUT.md\", \"DIR.md\", \"GONE.md\", \"ALSO.md\"]\n"))
	r.write(logPath, dec("D1"))
	r.link("OUT.md", "../outside.md")
	r.link("DIR.md", ".ledger")
	r.link("GONE.md", "nowhere.md")
	r.link("ALSO.md", "nowhere.md")
	r.git("add", "-A")

	eachSubject(t, r, Result{Reports: []Finding{
		{File: "OUT.md", Text: "links to ../outside.md, outside the repository, so it isn't checked"},
		{File: "DIR.md", Text: "links to .ledger, a folder, so it isn't checked"},
		{File: "GONE.md", Text: "links to nowhere.md, which isn't there, so it isn't checked"},
	}, Format: record.Format})
}

func TestAPageLinkingToAFileTheSubjectDoesntListIsReportedNeverRefused(t *testing.T) {
	r := newRepo(t, settingsWith("pages = [\"CLAUDE.md\", \"SHARED.md\", \"LINKED.md\"]\n"))
	r.write(logPath, dec("D1"))
	r.write("AGENTS.md", "# Agents\n")
	r.link("CLAUDE.md", "AGENTS.md")
	r.write("real/notes.md", "# Notes\n")
	r.link("docs", "real")
	r.link("LINKED.md", "docs/notes.md")
	r.write("shared/AGENTS.md", "# Shared\n")
	r.git("-C", "shared", "init", "-q")
	r.git("-C", "shared", "add", "-A")
	r.git("-C", "shared", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "shared")
	r.link("SHARED.md", "shared/AGENTS.md")
	r.git("add", "-A")
	r.git("rm", "-q", "--cached", "AGENTS.md")

	through := Finding{File: "LINKED.md", Text: "links to docs/notes.md, through a linked folder, so it isn't checked"}
	inside := Finding{File: "SHARED.md", Text: "links to shared/AGENTS.md, inside a submodule, so it isn't checked"}
	if got := r.check(WorkingTree()); !reflect.DeepEqual(got, Result{Reports: []Finding{inside, through}, Format: record.Format}) {
		t.Errorf("Check(the working tree) = %+v, want AGENTS.md read through the link, and the others reported", got)
	}
	want := Result{Reports: []Finding{{File: "CLAUDE.md", Text: "links to AGENTS.md, which isn't in the index, so it isn't checked"}, inside, through}, Format: record.Format}
	if got := r.check(Index()); !reflect.DeepEqual(got, want) {
		t.Errorf("Check(the index) = %+v,\nwant %+v", got, want)
	}
}

func TestABlankLineInTheLogIsRefusedUntilItIsCommitted(t *testing.T) {
	r := newRepo(t, plainSettings)
	r.write(logPath, dec("D1")+"\n"+dec("D2"))

	want := []Finding{{File: logPath, Line: 2, Text: "a blank line: the log is one JSON object a line, so take it out"}}
	for name, s := range map[string]Subject{"the working tree": WorkingTree(), "the index": Index()} {
		r.git("add", "-A")
		if got := r.problems(s); !reflect.DeepEqual(got, want) {
			t.Errorf("Check(%s) = %+v, want %+v", name, got, want)
		}
	}
	r.git("commit", "-q", "--no-verify", "-m", "x")
	r.write(logPath, r.read(logPath)+dec("D3"))
	if got := r.problems(WorkingTree()); len(got) != 0 {
		t.Errorf("Check(the working tree) once the blank line is committed = %+v, want it kept, as committed text is", got)
	}
}

func TestCheckReportsAFileOfTheRecordGitIgnoresAndDoesntTrack(t *testing.T) {
	r := newRepo(t, plainSettings)
	r.commit()
	r.write(".git/info/exclude", "# git's own lines\n/.ledger/now.md\n")
	r.write(".ledger/now.md", "# Now\n")

	for _, s := range []Subject{WorkingTree(), Index()} {
		got := r.check(s)

		want := []Finding{{Text: "git ignores .ledger/now.md by the rule /.ledger/now.md at .git/info/exclude:2, so no commit holds it; " +
			"remove that rule, or narrow it so it ignores nothing in .ledger/ or .ledger.toml"}}
		if got.Refused() || !reflect.DeepEqual(got.Reports, want) {
			t.Errorf("Check(%+v), now.md ignored = %+v, want it passed with %+v", s, got, want)
		}
	}
	r.write(".git/info/exclude", "/.ledger/\n")
	want := []Finding{{Text: "git ignores .ledger/ by the rule /.ledger/ at .git/info/exclude:1, so no commit holds a file added there; " +
		"remove that rule, or narrow it so it ignores nothing in .ledger/ or .ledger.toml"}}
	if got := r.check(WorkingTree()); got.Refused() || !reflect.DeepEqual(got.Reports, want) {
		t.Errorf("Check(working tree), .ledger/ ignored, its files tracked = %+v, want it passed with %+v", got, want)
	}
}

// newEncryptedRepo is a repository whose record is kept encrypted under the
// ring it gives, its session file in stored form, as Ledger's filter stores
// it, and Lee's access file beside it; the tests seal what they write with
// sealedWith.
func newEncryptedRepo(t *testing.T) (*repo, crypt.Ring) {
	t.Helper()
	r := newRepo(t, encryptedSettings)
	r.write(".ledger/access/"+lee, lockedText(t))
	ring := ringOf(t)
	r.write(sessionPath, sealedWith(t, ring, session))
	return r, ring
}

// ringOf is a ring of one new key.
func ringOf(t *testing.T) crypt.Ring {
	t.Helper()
	k, err := crypt.NewKey(time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	ring, err := crypt.NewRing(k)
	if err != nil {
		t.Fatal(err)
	}
	return ring
}

// sealedWith is text in stored form under ring.
func sealedWith(t *testing.T, ring crypt.Ring, text string) string {
	t.Helper()
	out, err := ring.Seal(crypt.File{Plain: []byte(text)})
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// keys opens what ring opens of the record, notes each tree it was asked
// to open, and names the first line it left sealed.
type keys struct {
	asked []asked
	ring  crypt.Ring
}

// asked is a tree keys were asked to open: the commit it was read at, and
// the session file it holds, opened, "" where it holds none.
type asked struct {
	commit, session string
}

func (k *keys) OpenTree(_ context.Context, commit string, t git.Tree) (git.Tree, project.Lock, error) {
	var first project.Lock
	opened, err := t.Map(func(p string, data []byte) ([]byte, error) {
		if !strings.HasPrefix(p, project.Dir+"/") {
			return data, nil
		}
		plain, left, sealed := k.ring.Opened(data)
		if sealed && !first.Locked() {
			first = project.Lock{File: p, Left: left}
		}
		return plain, nil
	})
	text, _ := fs.ReadFile(opened, sessionPath) // a tree holding none notes none
	k.asked = append(k.asked, asked{commit: commit, session: string(text)})
	return opened, first, err
}

func (k *keys) OpenFile(_ context.Context, path string, stored []byte) ([]byte, project.Lock, error) {
	opened, left, _ := k.ring.Opened(stored)
	return opened, project.Lock{File: path, Left: left}, nil
}

// checkWith checks s with keys.
func (r *repo) checkWith(k *keys, s Subject) Result {
	r.t.Helper()
	got, err := Checker{Git: git.Exec{}, Keys: k, Migrations: migrate.Migrations()}.Check(r.t.Context(), r.project(), s)
	if err != nil {
		r.t.Fatalf("Check() error = %v", err)
	}
	return got
}

func (r *repo) commitID(rev string) string {
	r.t.Helper()
	return strings.TrimSpace(r.git("rev-parse", rev))
}

func TestACheckOpensEachTreeOfAnEncryptedRecordWithTheKeysOfItsOwnCommit(t *testing.T) {
	r, ring := newEncryptedRepo(t)
	r.commit()
	r.branchOff()
	r.write(sessionPath, sealedWith(t, ring, session+"\n## More\n"))
	r.commit()
	r.stage(sessionPath, sealedWith(t, ring, session+"\n## More\n\nAnd more.\n"))
	k := &keys{ring: ring}

	r.checkWith(k, Index())

	want := map[string]string{
		"":                        session + "\n## More\n\nAnd more.\n",
		r.commitID("HEAD"):        session + "\n## More\n",
		r.commitID("origin/main"): session,
	}
	opened := make(map[string]bool)
	for _, a := range k.asked {
		if a.session == "" {
			continue
		}
		opened[a.commit] = true
		if a.session != want[a.commit] {
			t.Errorf("Check(index) asked the keys of %q for a tree holding the session file %q; want only %q's own, %q", a.commit, a.session, a.commit, want[a.commit])
		}
	}
	if len(opened) != len(want) {
		t.Errorf("Check(index) asked the keys of %+v; want the index, HEAD and origin/main each opened, by its own", k.asked)
	}
}

func TestALockedRecordsContentIsNotCheckedAndTheCheckNamesTheFirstLineLeftSealed(t *testing.T) {
	r, ring := newEncryptedRepo(t)
	r.write(logPath, sealedWith(t, ring, dec("D1", "title", q("first"))))
	r.commit()
	r.stage(logPath, sealedWith(t, ring, "not JSON\n"))
	if got := r.checkWith(&keys{ring: ring}, Index()); !got.Refused() || got.Lock.Locked() {
		t.Fatalf("Check(index) of a broken log the keys open = %+v; want it refused, and nothing locked", got)
	}

	got := r.checkWith(&keys{}, Index())

	key, _ := ring.Newest()
	want := project.Lock{File: logPath, Line: 1, Key: key.ID()}
	if got.Refused() || got.Lock != want {
		t.Errorf("Check(index) of a broken log the keys leave sealed = %+v; want no problem found, locked at %+v", got, want)
	}
}

// A check with no key, as a fork's pull request has on GitHub, reads no
// entries, but the names of the record's files stay plain, so it judges
// them as a check with the key does.
func TestALockedRecordsFileNamesAreStillJudged(t *testing.T) {
	r, ring := newEncryptedRepo(t)
	r.commit()
	notes := ".ledger/sessions/notes.md"
	r.stage(notes, sealedWith(t, ring, "# Notes\n"))
	if got := r.checkWith(&keys{ring: ring}, Index()); len(got.Problems) != 1 || got.Problems[0].File != notes {
		t.Fatalf("Check(index) of a note under sessions/ the keys open = %+v; want it refused, as no session file", got.Problems)
	}

	got := r.checkWith(&keys{}, Index())

	if len(got.Problems) != 1 || got.Problems[0].File != notes || !strings.HasPrefix(got.Problems[0].Text, "is no session file") || !got.Lock.Locked() {
		t.Errorf("Check(index) of a note under sessions/, with no key = %+v; want it locked, refusing %s as no session file", got, notes)
	}
}

func TestACheckOfTheWorkingTreeNamesTheFirstLockedLineInPathOrder(t *testing.T) {
	r, ring := newEncryptedRepo(t)
	r.write(logPath, sealedWith(t, ring, dec("D1", "title", q("first"))))
	r.commit()
	r.write(".ledger/now.md", sealedWith(t, ring, "# Now\n"))

	got := r.checkWith(&keys{}, WorkingTree())

	key, _ := ring.Newest()
	if want := (project.Lock{File: ".ledger/now.md", Line: 1, Key: key.ID()}); got.Lock != want {
		t.Errorf("Check(working tree) locked at %+v, want %+v: now.md on disk comes before HEAD's log", got.Lock, want)
	}
}

func TestACheckOfTheIndexRefusesAFileOfAnEncryptedRecordGitStoredWithAPlainLine(t *testing.T) {
	r, ring := newEncryptedRepo(t)
	r.commit()
	r.stage(sessionPath, sealedWith(t, ring, session)+"a plain line\n")

	got := r.checkWith(&keys{ring: ring}, Index())

	if want := []Finding{{File: sessionPath, Line: 6, Text: storedPlain}}; !reflect.DeepEqual(got.Problems, want) {
		t.Errorf("Check(index) of a session file holding a plain line = %+v; want %+v", got.Problems, want)
	}
}

func TestACheckOfACommitRefusesItsPlainLinesButByAHookLeavesThemToThePush(t *testing.T) {
	r, ring := newEncryptedRepo(t)
	r.commit()
	r.stage(sessionPath, sealedWith(t, ring, session)+"a plain line\n")
	r.commit()
	k := &keys{ring: ring}

	byHand := r.checkWith(k, Commit("HEAD"))
	byHook, err := Checker{Git: git.Exec{}, Keys: k, ByHook: true}.Check(t.Context(), r.project(), Commit("HEAD"))

	if want := []Finding{{File: sessionPath, Line: 6, Text: storedPlain}}; !reflect.DeepEqual(byHand.Problems, want) {
		t.Errorf("Check(HEAD) by hand of a session file holding a plain line = %+v; want %+v", byHand.Problems, want)
	}
	if err != nil || len(byHook.Problems) != 0 {
		t.Errorf("Check(HEAD) by pre-push of a session file holding a plain line = %+v, %v; want no problem: StoredPlainSent names it", byHook.Problems, err)
	}
}

func TestACheckRefusesAPlainLineThoughTheRecordIsLockedOnThisMachine(t *testing.T) {
	r, ring := newEncryptedRepo(t)
	r.commit()
	r.stage(sessionPath, sealedWith(t, ring, session)+"a plain line\n")

	got := r.checkWith(&keys{}, Index())

	want := []Finding{{File: sessionPath, Line: 6, Text: storedPlain}}
	if !reflect.DeepEqual(got.Problems, want) || !got.Lock.Locked() {
		t.Errorf("Check(index) of a plain line, with no key = %+v; want it locked, refusing %+v", got, want)
	}
}

func TestACheckJudgesPlainLinesByTheIndexsOwnSettings(t *testing.T) {
	r := newRepo(t, plainSettings)
	r.write(".ledger/access/"+lee, lockedText(t))
	r.commit()
	r.stage(".ledger.toml", encryptedSettings)
	r.write(".ledger.toml", plainSettings)

	encrypted := r.checkWith(&keys{}, Index())
	r.stage(".ledger.toml", plainSettings)
	r.write(".ledger.toml", encryptedSettings)
	plain := r.checkWith(&keys{}, Index())

	if want := []Finding{{File: sessionPath, Line: 1, Text: storedPlain}}; !reflect.DeepEqual(encrypted.Problems, want) {
		t.Errorf("Check(index) of a plain record, its staged settings encrypting it = %+v; want %+v", encrypted.Problems, want)
	}
	if len(plain.Problems) != 0 {
		t.Errorf("Check(index) of a plain record, the working tree's settings encrypting it = %+v; want no problem", plain.Problems)
	}
}

// storedPlainSent is what StoredPlainSent finds pushing main, at HEAD, to a
// ref the remote lacks.
func (r *repo) storedPlainSent() (Finding, bool) {
	r.t.Helper()
	const zeros = "0000000000000000000000000000000000000000"
	return r.storedPlainSending(Sent{Ref: "refs/heads/main", Tip: r.commitID("HEAD"), Held: zeros, Remote: "origin"})
}

// storedPlainSending is what StoredPlainSent finds pushing s.
func (r *repo) storedPlainSending(s Sent) (Finding, bool) {
	r.t.Helper()
	f, ok, err := StoredPlainSent(r.t.Context(), git.Repo{Runner: git.Exec{}, Dir: r.root}, s)
	if err != nil {
		r.t.Fatal(err)
	}
	return f, ok
}

// plainBy is the finding naming line 6 of the session file as stored plain
// by commit, fixed by fix.
func plainBy(commit, fix string) Finding {
	return Finding{File: sessionPath, Line: 6, Text: "stored plain by commit " + commit + ", " + keptEncrypted + fix}
}

func TestStoredPlainSentNamesTheFirstCommitThatStoredAPlainLineThoughALaterOneSealsIt(t *testing.T) {
	r, ring := newEncryptedRepo(t)
	r.commit()
	r.shareAsMain()
	r.stage(sessionPath, sealedWith(t, ring, session)+"a plain line\n")
	r.commit()
	plain := r.commitID("HEAD")
	r.stage(sessionPath, sealedWith(t, ring, session+"a plain line\n"))
	r.commit()

	got, ok := r.storedPlainSent()

	want := plainBy(plain, "rewrite it and the commits after it: git rebase -X renormalize --exec '"+renormalize+"' "+plain+"^ main")
	if !ok || got != want {
		t.Errorf("StoredPlainSent() of a plain line covered by a sealed one = %+v, %t; want %+v", got, ok, want)
	}
}

func TestStoredPlainSentRewritesTheTipByAmendingIt(t *testing.T) {
	r, ring := newEncryptedRepo(t)
	r.commit()
	r.stage(sessionPath, sealedWith(t, ring, session)+"a plain line\n")
	r.commit()

	got, ok := r.storedPlainSent()

	if want := plainBy(r.commitID("HEAD"), "rewrite it: "+renormalize); !ok || got != want {
		t.Errorf("StoredPlainSent() of a plain line in the tip = %+v, %t; want %+v", got, ok, want)
	}
}

func TestStoredPlainSentRebasesFromTheRootWhereTheCommitHasNoParent(t *testing.T) {
	r, ring := newEncryptedRepo(t)
	r.stage(sessionPath, sealedWith(t, ring, session)+"a plain line\n")
	r.commit()
	root := r.commitID("HEAD")
	r.stage(sessionPath, sealedWith(t, ring, session))
	r.commit()

	got, ok := r.storedPlainSent()

	if want := plainBy(root, "rewrite it and the commits after it: git rebase -X renormalize --exec '"+renormalize+"' --root main"); !ok || got != want {
		t.Errorf("StoredPlainSent() of a plain line in the root commit = %+v, %t; want %+v", got, ok, want)
	}
}

func TestStoredPlainSentReadsNoCommitTheRemoteHolds(t *testing.T) {
	r, ring := newEncryptedRepo(t)
	r.stage(sessionPath, sealedWith(t, ring, session)+"a plain line\n")
	r.commit()
	r.shareAsMain()
	r.stage(sessionPath, sealedWith(t, ring, session))
	r.commit()

	if got, ok := r.storedPlainSent(); ok {
		t.Errorf("StoredPlainSent() of a plain line the remote holds already = %+v; want none", got)
	}
}

// rewriteBranch is the fix that names the branch to rewrite and gives no
// command.
func rewriteBranch(branch string) string {
	return "rewrite " + branch + " from that commit, storing .ledger/ again through the filter, before pushing it"
}

func TestStoredPlainSentGivesNoCommandForABranchNotCheckedOut(t *testing.T) {
	r, ring := newEncryptedRepo(t)
	r.commit()
	r.git("checkout", "-q", "-b", "feature")
	r.stage(sessionPath, sealedWith(t, ring, session)+"a plain line\n")
	r.commit()
	plain := r.commitID("HEAD")
	r.git("checkout", "-q", "main")
	const zeros = "0000000000000000000000000000000000000000"

	got, ok := r.storedPlainSending(Sent{Ref: "refs/heads/feature", Tip: plain, Held: zeros, Remote: "origin"})

	if want := plainBy(plain, rewriteBranch("feature")); !ok || got != want {
		t.Errorf("StoredPlainSent() of a branch not checked out = %+v, %t; want %+v", got, ok, want)
	}
}

func TestStoredPlainSentGivesNoCommandWhereAMergeLiesBetweenTheCommitAndTheTip(t *testing.T) {
	r, ring := newEncryptedRepo(t)
	r.commit()
	r.git("checkout", "-q", "-b", "side")
	r.stage(".ledger/now.md", sealedWith(t, ring, "# Now\n"))
	r.commit()
	r.git("checkout", "-q", "main")
	r.stage(sessionPath, sealedWith(t, ring, session)+"a plain line\n")
	r.commit()
	plain := r.commitID("HEAD")
	r.git("merge", "-q", "--no-edit", "side")

	got, ok := r.storedPlainSent()

	if want := plainBy(plain, rewriteBranch("main")); !ok || got != want {
		t.Errorf("StoredPlainSent() of a plain commit under a merge = %+v, %t; want %+v", got, ok, want)
	}
}

// teammatesPlainCommit is an encrypted repository whose feature branch was
// pushed, at the commit it gives, before a teammate's commit storing now.md
// plain reached origin's main.
func teammatesPlainCommit(t *testing.T) (*repo, string) {
	t.Helper()
	r, ring := newEncryptedRepo(t)
	r.commit()
	r.shareAsMain()
	r.git("checkout", "-q", "-b", "feature")
	r.stage(sessionPath, sealedWith(t, ring, session+"## More\n"))
	r.commit()
	pushed := r.commitID("HEAD")
	r.git("update-ref", "refs/remotes/origin/feature", pushed)
	r.git("checkout", "-q", "main")
	r.stage(".ledger/now.md", "# Now\n")
	r.commit()
	r.shareAsMain()
	r.git("checkout", "-q", "feature")
	return r, pushed
}

func TestStoredPlainSentLeavesAPlainCommitTheRemoteHoldsToWhoeverPushedIt(t *testing.T) {
	for name, bringIn := range map[string][]string{
		"merging main":      {"merge", "-q", "--no-edit", "main"},
		"rebased onto main": {"rebase", "-q", "main"},
	} {
		t.Run(name, func(t *testing.T) {
			r, pushed := teammatesPlainCommit(t)
			r.git(bringIn...)

			got, ok := r.storedPlainSending(Sent{Ref: "refs/heads/feature", Tip: r.commitID("HEAD"), Held: pushed, Remote: "origin"})

			if ok {
				t.Errorf("StoredPlainSent() of feature, %s, which holds a teammate's plain commit already on origin = %+v; want none", name, got)
			}
		})
	}
}

func TestStoredPlainSentJudgesEachCommitByItsOwnSettings(t *testing.T) {
	r := newRepo(t, plainSettings)
	r.commit()
	ring := ringOf(t)
	r.write(".ledger.toml", encryptedSettings)
	r.stage(sessionPath, sealedWith(t, ring, session))
	r.commit()

	if got, ok := r.storedPlainSent(); ok {
		t.Errorf("StoredPlainSent() of a record kept plain until its last commit = %+v; want none", got)
	}
}

func TestAPlainRecordsCheckNeverAsksTheKeys(t *testing.T) {
	r := newRepo(t, plainSettings)
	r.write(logPath, dec("D1", "title", q("first")))
	r.commit()
	r.stage(logPath, r.read(logPath)+dec("D2", "title", q("second")))
	k := &keys{}

	for _, s := range []Subject{WorkingTree(), Index(), Commit("HEAD")} {
		if got := r.checkWith(k, s); got.Lock.Locked() {
			t.Errorf("Check(%+v) of a plain record = locked; want it never locked", s)
		}
	}
	if len(k.asked) != 0 {
		t.Errorf("checks of a plain record asked the keys of %+v, want none", k.asked)
	}
}

// encryptedSettings are the settings of a project of this Ledger's format,
// its record encrypted.
var encryptedSettings = settingsWith("encrypt = true\n")

// The format 6 record format6Repo makes: Lee its owner, his session file
// of 1 Dec at the path before format 7, and the lines of its log, each said
// there.
const (
	flatSession = ".ledger/sessions/2026-12-01.md"
	said6       = `"said":"sessions/2026-12-01.md#the-ipad-key"`
	// leesQuestion and leesOther are questions for Lee, Q1 and Q2, and
	// claudeAnswers Claude's answer to Q1, which format 7 refuses as new.
	leesQuestion  = `{"type":"question","id":"Q1","date":"2026-12-01","by":"Lee",` + said6 + `,"area":"ipad","text":"Which key?"}` + "\n"
	leesOther     = `{"type":"question","id":"Q2","date":"2026-12-01","by":"Lee",` + said6 + `,"area":"ipad","text":"A pedal too?"}` + "\n"
	claudeAnswers = `{"type":"answer","date":"2026-12-02","by":"Claude",` + said6 + `,"id":"Q1","dropped":"moot"}` + "\n"
)

// format6Repo is a repository whose record is format 6, its owner Lee, its
// log these lines: made at this Ledger's format, then taken back to format
// 6's shape by hand, as no command writes an older format.
func format6Repo(t *testing.T, log string) *repo {
	t.Helper()
	r := newRepo(t, "format = 6\nowner = \"Lee\"\n")
	for _, f := range []string{peopleFile, sessionPath} {
		if err := os.Remove(filepath.Join(r.root, filepath.FromSlash(f))); err != nil {
			t.Fatal(err)
		}
	}
	var attrs strings.Builder
	for line := range strings.Lines(string(attributes.Union())) {
		if !strings.HasPrefix(line, "people.toml ") {
			attrs.WriteString(line)
		}
	}
	r.write(attributes.File, attrs.String())
	r.write(flatSession, session)
	r.write(logPath, log)
	return r
}

// migrated runs ledger migrate's migrations on the working tree, staging
// what they write, as ledger migrate does.
func (r *repo) migrated() {
	r.t.Helper()
	if _, err := (migrate.Migrator{Git: git.Exec{}, Migrations: migrate.Migrations()}).Migrate(r.t.Context(), r.project()); err != nil {
		r.t.Fatalf("Migrate() error = %v", err)
	}
}

// olderFound is what a check finds of the working tree or the index of a
// format 6 record.
var olderFound = []Finding{{File: ".ledger.toml", Text: project.OlderHookNotice(6, record.Format)}}

func TestTheWorkingTreeAndTheIndexOfAnOlderRecordFindOnlyThatItWaitsOnItsMigration(t *testing.T) {
	r := format6Repo(t, leesQuestion)
	r.write(".ledger/product.md", "- A point (D9).\n")
	r.git("add", "-A")

	for _, s := range []Subject{WorkingTree(), Index()} {
		if got := r.check(s); !reflect.DeepEqual(got.Problems, olderFound) || got.Format != 6 || len(got.Reports) != 0 {
			t.Errorf("Check(%+v) of a format 6 record = %+v; want only %+v, at format 6", s, got, olderFound)
		}
	}
}

func TestAHookSaysTheCommitOfAnOlderRecordIsRefused(t *testing.T) {
	r := format6Repo(t, leesQuestion)
	r.git("add", "-A")

	got, err := Checker{Git: git.Exec{}, Migrations: migrate.Migrations(), ByHook: true}.Check(t.Context(), r.project(), Index())

	want := []Finding{{File: ".ledger.toml", Text: "the record is format 6, older than this Ledger, which writes format 10, so the commit is refused: " + project.MigrateNow}}
	if err != nil || !reflect.DeepEqual(got.Problems, want) {
		t.Errorf("Check(index) by a hook of a format 6 record = %+v, %v; want only %+v", got.Problems, err, want)
	}
}

func TestAnOlderIndexLockedHereIsCheckedAsFarAsItOpens(t *testing.T) {
	r, ring := newEncryptedRepo(t)
	r.write(".ledger.toml", "format = 6\nowner = \"Lee\"\nencrypt = true\n")
	r.write(logPath, sealedWith(t, ring, dec("D1", "title", q("first"))))
	r.git("add", "-A")

	got := r.checkWith(&keys{}, Index())

	if got.Refused() || !got.Lock.Locked() || got.Format != 6 {
		t.Errorf("Check(index) of a format 6 record no key here opens = %+v; want it locked at format 6, and nothing refused", got)
	}
}

func TestACommitAtAnOlderFormatIsJudgedAsTheMigrationsReadIt(t *testing.T) {
	r := format6Repo(t, leesQuestion)
	r.commit()
	r.branchOff()
	r.write(logPath, leesQuestion+claudeAnswers)
	r.write(".ledger/product.md", "- A point (D9).\n")
	r.commit()

	got := r.check(Commit("HEAD"))

	// Its session file is in the layout before format 7, which a check by
	// format 7's rules refuses unless the migrations read it; and Claude's
	// answer to Lee, its own, was made before format 7's rules.
	if len(got.Problems) != 1 || got.Problems[0].File != ".ledger/product.md" || !strings.HasPrefix(got.Problems[0].Text, "cites D9, which does not exist") || got.Format != 6 {
		t.Errorf("Check(HEAD) of a format 6 commit = %+v; want only D9 refused, the commit read as format 7 would hold it, at format 6", got)
	}
}

func TestACommitAtAnOlderFormatHoldingWhatItsFormatAllowedPasses(t *testing.T) {
	r := format6Repo(t, leesQuestion)
	r.write(".ledger/sessions/notes.md", "# Notes\n")
	r.write(".ledger/research/01-alder.md", "# Alder\n")
	r.write(".ledger/research/01-birch.md", "# Birch\n")
	r.commit()
	r.git("tag", "v1")

	if got := r.problems(Commit("v1")); len(got) != 0 {
		t.Errorf("Check(v1) of a format 6 commit with a note under sessions/ and two reports numbered 1 = %+v, want none: format 6 let it hold both", got)
	}
}

func TestTheMigrationsOwnCommitPassesTheChecksOfItsIndexItselfAndItsPush(t *testing.T) {
	r := format6Repo(t, leesQuestion+claudeAnswers)
	r.commit()
	r.shareAsMain()
	pushed := r.commitID("origin/main")

	r.migrated()
	if got := r.problems(Index()); len(got) != 0 {
		t.Fatalf("Check(index) of the migration staged = %+v, want none", got)
	}
	r.commit()

	for _, s := range []Subject{Commit("HEAD"), Pushed(r.commitID("HEAD"), Push{Remote: "origin", Ref: "refs/heads/main", Tip: pushed})} {
		if got := r.problems(s); len(got) != 0 {
			t.Errorf("Check(%+v) of the migration's commit = %+v, want none", s, got)
		}
	}
}

func TestALineNoLedgerWroteIsLeftByTheMigrationForTheCheckToRefuseByName(t *testing.T) {
	r := format6Repo(t, leesQuestion+`{"type":"decision","id":"D1","date":"2026-12-01","by":"Lee","said":{"day":"2026-12-01","person":"Lee","heading":"the-ipad-key"},"area":"ipad","title":"t","text":"x"}`+"\n")
	r.commit()
	r.migrated()

	want := []Finding{{File: logPath, Line: 2, Text: `said's person must be a person's id, such as p4tq8n, not "Lee"`}}
	if got := r.problems(Index()); !reflect.DeepEqual(got, want) {
		t.Errorf("Check(index) of the migration of a said naming its section's person by name = %+v, want only %+v", got, want)
	}
}

// mergedWithoutHooks is a format 6 record on main, branched as old, which
// adds Lee's Q2; main then migrated, and branch, checked out, merged into
// from, by git alone, as a merge with --no-verify makes it.
func mergedWithoutHooks(t *testing.T, branch, from string) *repo {
	t.Helper()
	r := format6Repo(t, leesQuestion)
	r.commit()
	r.git("branch", "old")
	r.git("checkout", "-q", "old")
	r.write(logPath, leesQuestion+leesOther)
	r.commit()
	r.git("checkout", "-q", "main")
	r.migrated()
	r.commit()
	r.git("checkout", "-q", branch)
	r.git("merge", "-q", "--no-verify", "--no-edit", from)
	return r
}

func TestAMergeOfAMigratedBranchMadeWithoutTheHooksIsUndoneByAResetAndMergedAgainOnceMigrated(t *testing.T) {
	r := mergedWithoutHooks(t, "old", "main")

	want := []Finding{hooklessMerge(6, "refs/heads/main").finding()}
	for _, s := range []Subject{WorkingTree(), Index()} {
		if got := r.problems(s); !reflect.DeepEqual(got, want) {
			t.Errorf("Check(%+v) once old, at format 6, merged main by git alone = %+v, want only %+v", s, got, want)
		}
	}

	commit := hooklessMerge(6, "refs/heads/main")
	commit.fix = "check out its branch, then " + commit.fix
	if got, want := r.problems(Commit("HEAD")), []Finding{commit.finding()}; !reflect.DeepEqual(got, want) {
		t.Errorf("Check(HEAD) of the merge, as a push checks it = %+v, want only %+v: what a check of the working tree says", got, want)
	}

	r.git("reset", "-q", "--keep", "HEAD^")
	r.migrated()
	r.commit()
	r.git("merge", "-q", "--no-edit", "main")

	if got := r.problems(Commit("HEAD")); len(got) != 0 {
		t.Errorf("Check(HEAD) of old migrated, then merging main again = %+v, want none", got)
	}
}

func TestAMergeOfABranchNotYetMigratedMadeWithoutTheHooksNamesTheBranchToMigrate(t *testing.T) {
	r := mergedWithoutHooks(t, "main", "old")

	if got, want := r.problems(WorkingTree()), []Finding{hooklessMerge(7, "refs/heads/old").finding()}; !reflect.DeepEqual(got, want) {
		t.Errorf("Check(working tree) once main, migrated, merged old by git alone = %+v, want only %+v", got, want)
	}
}

// selfMigrated is a format 6 record on main, branched as feature before it
// was migrated, and Claude answering Lee's Q1 on feature, at format 6; main
// then migrated and pushed, and feature migrated itself, its migration
// committed, checked out.
func selfMigrated(t *testing.T) *repo {
	t.Helper()
	r := format6Repo(t, leesQuestion+leesOther)
	r.commit()
	r.branchOff()
	r.write(logPath, r.read(logPath)+claudeAnswers)
	r.commit()
	r.git("checkout", "-q", "main")
	r.migrated()
	r.commit()
	r.shareAsMain()
	r.git("checkout", "-q", "feature")
	r.migrated()
	r.commit()
	return r
}

func TestABranchThatMigratedItselfKeepsWhatItSaidBeforeTheFormat(t *testing.T) {
	r := selfMigrated(t)

	if got := r.problems(Commit("HEAD")); len(got) != 0 {
		t.Fatalf("Check(HEAD) of a branch that migrated itself, holding Claude's answer to Lee from before format 7 = %+v, want none", got)
	}

	r.write(logPath, r.read(logPath)+`{"type":"answer","date":"2026-12-03","by":"Claude","with":"p938es","said":{"day":"2026-12-01","person":"p938es","heading":"the-ipad-key"},"id":"Q2","dropped":"moot"}`+"\n")
	r.commit()

	got := r.problems(Commit("HEAD"))
	if len(got) != 1 || got[0].Line != 4 || !strings.HasPrefix(got[0].Text, "an answer by Claude to Q2, which is for Lee") {
		t.Errorf("Check(HEAD) of Claude answering Lee's Q2 once migrated = %+v; want that answer alone refused", got)
	}
}

func TestABranchThatMigratedItselfMergesAsOneAndPushes(t *testing.T) {
	r := selfMigrated(t)
	r.git("checkout", "-q", "main")
	r.git("merge", "-q", "--no-edit", "--no-ff", "feature")

	if log, branchs := r.read(logPath), r.git("show", "feature:"+logPath); log != branchs {
		t.Errorf("the log merged reads\n%s\nwant the branch's, which holds main's lines and its answer, each once:\n%s", log, branchs)
	}
	pushed := r.commitID("origin/main")
	for _, s := range []Subject{Commit("HEAD"), Pushed(r.commitID("HEAD"), Push{Remote: "origin", Ref: "refs/heads/main", Tip: pushed})} {
		if got := r.problems(s); len(got) != 0 {
			t.Errorf("Check(%+v) of main merging a branch that migrated itself = %+v, want none", s, got)
		}
	}
}

func TestAMergeBringingLinesFromBeforeFormat7IsRefusedOnceNamingTheBranchAtMergeHead(t *testing.T) {
	r := format6Repo(t, leesQuestion)
	r.commit()
	r.git("branch", "old")
	r.git("checkout", "-q", "old")
	r.write(logPath, leesQuestion+leesOther)
	r.commit()
	r.git("checkout", "-q", "main")
	r.migrated()
	r.commit()
	r.git("checkout", "-q", "-b", "feature")
	r.write(".ledger/product.md", "- A point (D9).\n")
	r.commit()
	r.git("checkout", "-q", "main")

	r.gitMay("merge", "-q", "--no-commit", "--no-ff", "feature")
	if got := r.problems(Index()); len(got) != 1 || !strings.HasPrefix(got[0].Text, "cites D9") {
		t.Errorf("Check(index) of a merge of a migrated branch with a page citing D9 = %+v, want D9 alone refused, an older branch beside it passed over", got)
	}
	r.git("merge", "--abort")

	r.gitMay("merge", "-q", "--no-commit", "old")
	want := []Finding{{File: logPath, Text: "holds lines from before format 7, which came in from old, a branch that hadn't migrated: " +
		"undo the merge with git merge --abort; then run ledger migrate on old and commit, and merge it again"}}
	if got := r.problems(Index()); !reflect.DeepEqual(got, want) {
		t.Errorf("Check(index) of a merge of a branch that never migrated = %+v, want only %+v", got, want)
	}
}

// onPurpose ends the refusal of a change to a frozen file: where to read how
// to change one on purpose (D6ujxa).
const onPurpose = "; to change it on purpose, with the person's go, see ledger agent"
