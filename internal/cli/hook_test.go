package cli_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/githooks"
)

func TestHookSessionStartPrintsWhatAgentPrints(t *testing.T) {
	l := newLedger(t)
	history(l)
	_, agent, _ := l.run(t.Context(), "", "agent")

	code, stdout, stderr := l.run(t.Context(), "", "hook", "session-start")

	if code != 0 || stdout != agent || stderr != "" {
		t.Errorf("ledger hook session-start = %d, stderr %q, stdout as agent's %v; want 0 and agent's text", code, stderr, stdout == agent)
	}
}

func TestHookSessionStartOnARecordThatWontReadSaysSoThenGivesThePractice(t *testing.T) {
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger", "record.jsonl"), "{not json\n")

	code, stdout, stderr := l.run(t.Context(), "", "hook", "session-start")

	if code != 0 || stderr != "" {
		t.Fatalf("ledger hook session-start on a broken record = %d, stderr %q; want 0", code, stderr)
	}
	checkGolden(t, "session-start-broken", stdout)
}

func TestAgentOnARecordThatWontReadPrintsWhatTheHookPrints(t *testing.T) {
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger", "record.jsonl"), "{not json\n")
	_, hook, _ := l.run(t.Context(), "", "hook", "session-start")

	code, stdout, stderr := l.run(t.Context(), "", "agent")

	if code != 0 || stdout != hook || stderr != "" {
		t.Errorf("ledger agent on a broken record = %d, stderr %q, stdout as the hook's %v; want 0 and the hook's text\n%s", code, stderr, stdout == hook, stdout)
	}
}

func TestABrokenRecordMidRebasePointsToBranches(t *testing.T) {
	const rebasing = "a rebase is under way: mend the log as Branches, in the practice below, says, then go on with the rebase\n"
	tests := []struct {
		name string
		log  string
		want bool
	}{
		{"a log in conflict", "<<<<<<< HEAD\n", true},
		{"a log that loads", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			write(t, filepath.Join(l.root, ".ledger", "record.jsonl"), tt.log)
			write(t, filepath.Join(l.root, ".git", "rebase-merge", "head-name"), "refs/heads/feature\n")

			code, stdout, _ := l.run(t.Context(), "", "agent")

			if got := strings.Contains(stdout, rebasing); code != 0 || got != tt.want {
				t.Errorf("ledger agent mid-rebase on %s = %d, says the rebase is under way: %v; want 0 and %v\n%s", tt.name, code, got, tt.want, stdout)
			}
		})
	}
}

func TestHookSessionStartOnSettingsThatWontReadSaysSo(t *testing.T) {
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 1\n")

	code, stdout, stderr := l.run(t.Context(), "", "hook", "session-start")

	want := "# Where the record stands\n" +
		"Ledger can't read the record or one of its pages, so mend what this names before anything else:\n" +
		".ledger.toml: owner is missing: whose agreement Claude's calls wait on\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("ledger hook session-start on settings without an owner = %d, stdout %q, stderr %q; want 0 and %q", code, stdout, stderr, want)
	}
}

func TestHookSessionStartOutsideAProjectPrintsNothing(t *testing.T) {
	l := newLedger(t)
	l.root = t.TempDir()

	code, stdout, stderr := l.run(t.Context(), "", "hook", "session-start")

	if code != 0 || stdout != "" || stderr != "" {
		t.Errorf("ledger hook session-start outside a project = %d, stdout %q, stderr %q; want 0 and nothing", code, stdout, stderr)
	}
}

func TestHookGuard(t *testing.T) {
	tests := []struct {
		name       string
		stdin      string
		wantCode   int
		wantStderr string
	}{
		{
			name:       "refuses a write to the log, saying to use ledger add",
			stdin:      `{"cwd":"ROOT","tool_name":"Write","tool_input":{"file_path":".ledger/record.jsonl","content":""}}`,
			wantCode:   2,
			wantStderr: "ledger: the record is written only by ledger add: pipe the entry to it as one JSON object, and never edit .ledger/record.jsonl\n",
		},
		{
			name:     "lets any other file through, silently",
			stdin:    `{"cwd":"/work/shop","tool_name":"Edit","tool_input":{"file_path":".ledger/product.md"}}`,
			wantCode: 0,
		},
		{
			name:     "lets a tool through on input it can't read",
			stdin:    `not json`,
			wantCode: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			l.git.Stdout("rev-parse --path-format=absolute --show-toplevel --git-common-dir", l.root+"\n"+filepath.Join(l.root, ".git")+"\n").
				Stdout("rev-parse --git-path rebase-merge --git-path rebase-apply", ".git/rebase-merge\n.git/rebase-apply\n").
				Exit("rev-parse --verify --quiet --end-of-options MERGE_HEAD^{commit}", 1).
				Exit("rev-parse --verify --quiet --end-of-options CHERRY_PICK_HEAD^{commit}", 1).
				Exit("rev-parse --verify --quiet --end-of-options REVERT_HEAD^{commit}", 1)

			code, stdout, stderr := l.run(t.Context(), strings.ReplaceAll(tt.stdin, "ROOT", l.root), "hook", "guard")

			if code != tt.wantCode || stdout != "" || stderr != tt.wantStderr {
				t.Errorf("ledger hook guard <<< %s = %d, stdout %q, stderr %q; want %d and %q", tt.stdin, code, stdout, stderr, tt.wantCode, tt.wantStderr)
			}
		})
	}
}

// notAnID is what check adds to a citation of an id that doesn't exist.
const notAnID = "; a word that only looks like an id, such as a quarter or a product's name, goes in a code span with what goes with it, " +
	"such as `Q4 2027`, or in a fenced block, so it isn't read as one"

func TestHookCommitHooksCheckWhatTheNextCommitHolds(t *testing.T) {
	for _, hook := range []string{"pre-commit", "pre-merge-commit"} {
		t.Run(hook, func(t *testing.T) {
			l := newLedger(t)
			noDefaultBranch(l.git.Index(map[string]string{
				".ledger.toml":         "format = 4\nowner = \"Lee\"\n",
				".ledger/record.jsonl": "",
				".ledger/product.md":   "- A point (D8).\n",
			}))

			code, stdout, stderr := l.run(t.Context(), "", "hook", hook)

			want := ".ledger/product.md:1: cites D8, which does not exist" + notAnID + "\n"
			if code != 1 || stdout != "" || stderr != want {
				t.Errorf("ledger hook %s = %d, stdout %q, stderr %q; want 1, nothing and %q", hook, code, stdout, stderr, want)
			}
		})
	}
}

func TestGitHooksSaySilentlyThereIsNothingToCheck(t *testing.T) {
	const before = "2222222222222222222222222222222222222222"
	tests := []struct {
		name  string
		args  []string
		stdin string
	}{
		{"pre-commit", []string{"hook", "pre-commit"}, ""},
		{"pre-merge-commit", []string{"hook", "pre-merge-commit"}, ""},
		{"pre-push", []string{"hook", "pre-push", "origin", "https://example.com/shop.git"},
			"refs/heads/old " + before + " refs/heads/old 0000000000000000000000000000000000000000\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			noDefaultBranch(l.git.Index(map[string]string{"README.md": "# Old\n"}).
				Stdout("rev-parse --verify --quiet --end-of-options "+before+"^{commit}", before+"\n").
				Tree(before, map[string]string{"README.md": "# Old\n"}))

			code, stdout, stderr := l.run(t.Context(), tt.stdin, tt.args...)

			if code != 0 || stdout != "" || stderr != "" {
				t.Errorf("ledger %q, holding no .ledger.toml = %d, stdout %q, stderr %q; want 0 and nothing", tt.args, code, stdout, stderr)
			}
		})
	}
}

// pushed is a project whose commits good and bad git can read, bad's page
// citing an entry that doesn't exist, with no default branch.
func pushed(t *testing.T) (l *ledger, good, bad string) {
	t.Helper()
	good, bad = "1111111111111111111111111111111111111111", "bad0000000000000000000000000000000000000"
	tree := func(cites string) map[string]string {
		return map[string]string{
			".ledger.toml":         "format = 4\nowner = \"Lee\"\n",
			".ledger/record.jsonl": line("D1"),
			sessionPath:            session,
			".ledger/product.md":   "- A point (" + cites + ").\n",
		}
	}
	l = newLedger(t)
	noDefaultBranch(l.git.
		Stdout("rev-parse --verify --quiet --end-of-options "+good+"^{commit}", good+"\n").Tree(good, tree("D1")).
		Stdout("rev-parse --verify --quiet --end-of-options "+bad+"^{commit}", bad+"\n").Tree(bad, tree("D9")))
	return l, good, bad
}

func TestHookPrePushChecksEachTipAndNamesTheOneThatFails(t *testing.T) {
	l, good, bad := pushed(t)
	const none = "0000000000000000000000000000000000000000"
	stdin := "refs/heads/main " + good + " refs/heads/main " + none + "\n" +
		"(delete) " + none + " refs/heads/gone " + good + "\n" +
		"refs/heads/old " + bad + " refs/heads/feature " + none + "\n"

	code, stdout, stderr := l.run(t.Context(), stdin, "hook", "pre-push", "--lfs", "origin", "https://example.com/shop.git")

	want := ".ledger/product.md:1: cites D9, which does not exist" + notAnID + "\n" +
		"pre-push: pushing refs/heads/old (" + bad + ") to refs/heads/feature fails ledger check\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger hook pre-push = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, want)
	}
	if len(l.lfs.ran) != 0 {
		t.Errorf("ledger hook pre-push --lfs, refused, ran git %q; want Git LFS's pre-push not run", l.lfs.ran[0].Args)
	}
}

func TestHookPrePushSkipsATagOfATreeOrABlob(t *testing.T) {
	l, good, _ := pushed(t)
	const tree = "4444444444444444444444444444444444444444"
	l.git.Exit("rev-parse --verify --quiet --end-of-options "+tree+"^{commit}", 1)
	stdin := "refs/tags/tree " + tree + " refs/tags/tree 0000000000000000000000000000000000000000\n" +
		"refs/heads/main " + good + " refs/heads/main 0000000000000000000000000000000000000000\n"

	code, stdout, stderr := l.run(t.Context(), stdin, "hook", "pre-push", "origin", "https://example.com/shop.git")

	if code != 0 || stdout != "" || stderr != "" {
		t.Errorf("ledger hook pre-push with a tag of a tree = %d, stdout %q, stderr %q; want 0 and nothing", code, stdout, stderr)
	}
}

func TestHookPrePushWithLFSRunsGitLFSsOnceEveryTipPasses(t *testing.T) {
	tests := []struct {
		name     string
		code     int
		wantCode int
	}{
		{"Git LFS's passing", 0, 0},
		{"Git LFS's failing, its exit passed on", 2, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, good, _ := pushed(t)
			l.lfs.code, l.lfs.stderr = tt.code, "Uploading LFS objects: 100% (1/1)\n"
			l.git.Stdout("lfs version", "git-lfs/3.8.1\n")
			stdin := "refs/heads/main " + good + " refs/heads/main 0000000000000000000000000000000000000000\n"

			code, stdout, stderr := l.run(t.Context(), stdin, "hook", "pre-push", "--lfs", "origin", "https://example.com/shop.git")

			if code != tt.wantCode || stdout != "" || stderr != l.lfs.stderr {
				t.Errorf("ledger hook pre-push --lfs = %d, stdout %q, stderr %q; want %d, nothing and Git LFS's %q", code, stdout, stderr, tt.wantCode, l.lfs.stderr)
			}
			want := git.Attached{Dir: l.root, Args: []string{"lfs", "pre-push", "origin", "https://example.com/shop.git"}, Stdin: []byte(stdin)}
			if len(l.lfs.ran) != 1 {
				t.Fatalf("ledger hook pre-push --lfs ran Git LFS's %d times, want once", len(l.lfs.ran))
			}
			if got := l.lfs.ran[0]; got.Dir != want.Dir || !slices.Equal(got.Args, want.Args) || string(got.Stdin) != stdin {
				t.Errorf("ledger hook pre-push --lfs ran git %q in %s, given %q; want %q in %s, given git's lines %q", got.Args, got.Dir, got.Stdin, want.Args, want.Dir, stdin)
			}
		})
	}
}

func TestHookPrePushPassesWhereEveryTipDoes(t *testing.T) {
	tests := []struct {
		name  string
		stdin func(good string) string
	}{
		{"a tip that passes", func(good string) string {
			return "refs/heads/main " + good + " refs/heads/main 0000000000000000000000000000000000000000\n"
		}},
		{"nothing pushed", func(string) string { return "" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, good, _ := pushed(t)

			code, stdout, stderr := l.run(t.Context(), tt.stdin(good), "hook", "pre-push", "origin", "https://example.com/shop.git")

			if code != 0 || stdout != "" || stderr != "" {
				t.Errorf("ledger hook pre-push, %s = %d, stdout %q, stderr %q; want 0 and nothing", tt.name, code, stdout, stderr)
			}
		})
	}
}

func TestHookPrePushRefusesWhatGitWouldNeverGiveIt(t *testing.T) {
	tests := []struct {
		name  string
		stdin string
		args  []string
		code  int
		want  string
	}{
		{"no remote", "", []string{"hook", "pre-push"}, 2, "ledger: accepts 2 arg(s), received 0\n"},
		{"a line that isn't four fields", "refs/heads/main\n", []string{"hook", "pre-push", "origin", "https://example.com/shop.git"}, 1,
			"ledger: git's pre-push line \"refs/heads/main\" isn't a local ref, its commit, a remote ref and its commit\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, _, _ := pushed(t)

			code, stdout, stderr := l.run(t.Context(), tt.stdin, tt.args...)

			if code != tt.code || stdout != "" || stderr != tt.want {
				t.Errorf("ledger %q <<< %q = %d, stdout %q, stderr %q; want %d, nothing and %q", tt.args, tt.stdin, code, stdout, stderr, tt.code, tt.want)
			}
		})
	}
}

func TestHookPrePushChecksACommitPushedToManyRefsOnce(t *testing.T) {
	l, _, bad := pushed(t)
	const none = "0000000000000000000000000000000000000000"
	var stdin strings.Builder
	for _, name := range []string{"a", "b", "c"} {
		stdin.WriteString("refs/heads/" + name + " " + bad + " refs/heads/" + name + " " + none + "\n")
	}

	code, _, stderr := l.run(t.Context(), stdin.String(), "hook", "pre-push", "origin", "https://example.com/shop.git")

	want := ".ledger/product.md:1: cites D9, which does not exist" + notAnID + "\n" +
		"pre-push: pushing refs/heads/a (" + bad + ") to refs/heads/a fails ledger check\n" +
		"pre-push: pushing refs/heads/b (" + bad + ") to refs/heads/b fails ledger check\n" +
		"pre-push: pushing refs/heads/c (" + bad + ") to refs/heads/c fails ledger check\n"
	if code != 1 || stderr != want {
		t.Errorf("ledger hook pre-push of one commit to three refs = %d, stderr %q; want 1 and %q", code, stderr, want)
	}
	listed := 0
	for _, c := range l.git.Ran() {
		if strings.HasPrefix(strings.Join(c.Args, " "), "ls-tree") && slices.Contains(c.Args, bad) {
			listed++
		}
	}
	if listed != 1 {
		t.Errorf("ledger hook pre-push read the commit's tree %d times, want once", listed)
	}
}

func TestHookPrePushWithLFSStopsWhereGitLFSIsntOnThePath(t *testing.T) {
	l, good, _ := pushed(t)
	l.git.Exit("lfs version", 1) // git: 'lfs' is not a git command
	stdin := "refs/heads/main " + good + " refs/heads/main 0000000000000000000000000000000000000000\n"

	code, stdout, stderr := l.run(t.Context(), stdin, "hook", "pre-push", "--lfs", "origin", "https://example.com/shop.git")

	want := "pre-push: this repository uses Git LFS, but git-lfs isn't installed, so the push stops rather than leave its objects behind; " +
		"install git-lfs, or, where the repository no longer uses Git LFS, remove git's pre-push hook, then ledger init\n"
	if code != 2 || stdout != "" || stderr != want || len(l.lfs.ran) != 0 {
		t.Errorf("ledger hook pre-push --lfs without git-lfs = %d, stdout %q, stderr %q, ran %d; want 2, nothing and %q", code, stdout, stderr, len(l.lfs.ran), want)
	}
}

const (
	// rewroteOlderHooks is what a git hook says, rewriting each of Ledger's
	// git hooks an older Ledger wrote.
	rewroteOlderHooks = "ledger: rewrote .git/hooks/pre-commit, .git/hooks/pre-merge-commit and .git/hooks/pre-push in the current form, " +
		"which passes with a warning once ledger is uninstalled\n"
	// olderHooksReport is the check's report of Ledger's git hooks an older
	// Ledger wrote.
	olderHooksReport = "report: Ledger's git hooks were written by an older Ledger, and stop every commit and push once ledger is uninstalled; " +
		"ledger init rewrites them\n"
)

// committing is a project whose next commit cites D8, which doesn't exist,
// so the check refuses it.
func committing(t *testing.T) (*ledger, string) {
	t.Helper()
	l := newLedger(t)
	noDefaultBranch(l.git.Index(map[string]string{
		".ledger.toml":         "format = 4\nowner = \"Lee\"\n",
		".ledger/record.jsonl": "",
		".ledger/product.md":   "- A point (D8).\n",
	}))
	return l, ""
}

// pushingBad is a push of a commit whose page cites an entry that doesn't
// exist, so the check refuses it.
func pushingBad(t *testing.T) (*ledger, string) {
	t.Helper()
	l, _, bad := pushed(t)
	return l, "refs/heads/old " + bad + " refs/heads/feature 0000000000000000000000000000000000000000\n"
}

// beforeLedger is a project on a branch from before Ledger: neither its
// next commit nor the one it pushes holds .ledger.toml.
func beforeLedger(t *testing.T) (*ledger, string) {
	t.Helper()
	const before = "2222222222222222222222222222222222222222"
	l := newLedger(t)
	noDefaultBranch(l.git.Index(map[string]string{"README.md": "# Old\n"}).
		Stdout(verify(before), before+"\n").
		Tree(before, map[string]string{"README.md": "# Old\n"}))
	return l, "refs/heads/old " + before + " refs/heads/old 0000000000000000000000000000000000000000\n"
}

// passing is a project whose next commit, and the commit it pushes, pass
// the check.
func passing(t *testing.T) (*ledger, string) {
	t.Helper()
	l, good, _ := pushed(t)
	l.git.Index(map[string]string{".ledger.toml": "format = 4\nowner = \"Lee\"\n", ".ledger/record.jsonl": ""})
	return l, "refs/heads/main " + good + " refs/heads/main 0000000000000000000000000000000000000000\n"
}

func TestGitHooksRewriteHooksAnOlderLedgerWroteThenCheckAsBefore(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		arrange func(t *testing.T) (l *ledger, stdin string) // the project, and git's lines to pre-push
		code    int                                          // as with Ledger's hooks in the current form
	}{
		{"pre-commit", []string{"hook", "pre-commit"}, committing, 1},
		{"pre-merge-commit", []string{"hook", "pre-merge-commit"}, committing, 1},
		{"pre-push", []string{"hook", "pre-push", "origin", "https://example.com/shop.git"}, pushingBad, 1},
		{"pre-commit on a branch from before Ledger", []string{"hook", "pre-commit"}, beforeLedger, 0},
		{"pre-push on a branch from before Ledger", []string{"hook", "pre-push", "origin", "https://example.com/shop.git"}, beforeLedger, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, stdin := tt.arrange(t)
			_, wantStdout, wantStderr := l.run(t.Context(), stdin, tt.args...)
			writeLedgersHooks(t, l.root, githooks.Call{Binary: l.binary, Older: true})

			code, stdout, stderr := l.run(t.Context(), stdin, tt.args...)

			if code != tt.code || stdout != wantStdout || stderr != rewroteOlderHooks+wantStderr {
				t.Errorf("ledger %q with an older Ledger's hooks = %d, stdout %q, stderr %q\nwant %d, %q and %q",
					tt.args, code, stdout, stderr, tt.code, wantStdout, rewroteOlderHooks+wantStderr)
			}
			for _, name := range githooks.Names() {
				want := githooks.Call{Binary: l.binary}.Script(name)
				if got := read(t, l.root, ".git/hooks/"+name); got != want {
					t.Errorf("after ledger %q, .git/hooks/%s holds %q, want the current form %q", tt.args, name, got, want)
				}
			}
		})
	}
}

func TestGitHooksGoOnWhereTheyCantRewriteHooksAnOlderLedgerWrote(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a folder's permissions don't hold root back")
	}
	tests := [][]string{
		{"hook", "pre-commit"},
		{"hook", "pre-merge-commit"},
		{"hook", "pre-push", "origin", "https://example.com/shop.git"},
	}
	for _, args := range tests {
		t.Run(args[1], func(t *testing.T) {
			l, stdin := passing(t)
			older := githooks.Call{Binary: l.binary, Older: true}
			writeLedgersHooks(t, l.root, older)
			hooks := filepath.Join(l.root, ".git", "hooks")
			if err := os.Chmod(hooks, 0o555); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(hooks, 0o755) })

			code, stdout, stderr := l.run(t.Context(), stdin, args...)

			if code != 0 || stdout != "" || stderr != olderHooksReport {
				t.Errorf("ledger %q, unable to rewrite an older Ledger's hooks = %d, stdout %q, stderr %q; want 0, nothing and %q",
					args, code, stdout, stderr, olderHooksReport)
			}
			for _, name := range githooks.Names() {
				if got, want := read(t, l.root, ".git/hooks/"+name), older.Script(name); got != want {
					t.Errorf("after ledger %q, .git/hooks/%s holds %q, want it left as %q", args, name, got, want)
				}
			}
		})
	}
}

// pushingBoth is a push of two commits, the first passing the check and the
// second refused.
func pushingBoth(t *testing.T) (*ledger, string) {
	t.Helper()
	l, good, bad := pushed(t)
	const none = "0000000000000000000000000000000000000000"
	return l, "refs/heads/main " + good + " refs/heads/main " + none + "\nrefs/heads/old " + bad + " refs/heads/feature " + none + "\n"
}

func TestGitHooksOfAnOlderRecordGoOnWithANoticeOnStderrOnce(t *testing.T) {
	prePush := []string{"hook", "pre-push", "origin", "https://example.com/shop.git"}
	// The hook's commit or push goes on, so there's no command to run again.
	const hookNotice = "ledger: the record is format 4, older than this Ledger, which writes format 5: run ledger migrate now, do the steps it prints, and commit\n"
	tests := []struct {
		name    string
		args    []string
		arrange func(t *testing.T) (l *ledger, stdin string) // the project, and git's lines to pre-push
		notice  string                                       // what the hook says, of format 4 to a Ledger writing format 5
	}{
		{"pre-commit, passing", []string{"hook", "pre-commit"}, passing, hookNotice},
		{"pre-commit, refused", []string{"hook", "pre-commit"}, committing, hookNotice},
		{"pre-merge-commit, refused", []string{"hook", "pre-merge-commit"}, committing, hookNotice},
		{"pre-push, passing", prePush, passing, hookNotice},
		{"pre-push, refused", prePush, pushingBad, hookNotice},
		{"pre-push of two commits", prePush, pushingBoth, hookNotice},
		{"pre-commit on a branch from before Ledger", []string{"hook", "pre-commit"}, beforeLedger, ""},
		{"pre-push on a branch from before Ledger", prePush, beforeLedger, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, stdin := tt.arrange(t)
			wantCode, wantStdout, wantStderr := l.run(t.Context(), stdin, tt.args...)
			l.writes = 5

			code, stdout, stderr := l.run(t.Context(), stdin, tt.args...)

			if code != wantCode || stdout != wantStdout || stderr != tt.notice+wantStderr {
				t.Errorf("ledger %q of an older record = %d, stdout %q, stderr %q\nwant %d, %q and %q",
					tt.args, code, stdout, stderr, wantCode, wantStdout, tt.notice+wantStderr)
			}
		})
	}
}

func TestGitHooksGoOnAsBeforeWhereGitCantSayWhereTheHooksAre(t *testing.T) {
	tests := [][]string{
		{"hook", "pre-commit"},
		{"hook", "pre-merge-commit"},
		{"hook", "pre-push", "origin", "https://example.com/shop.git"},
	}
	for _, args := range tests {
		t.Run(args[1], func(t *testing.T) {
			// The check asks git where the hooks are too, but not on a branch
			// from before Ledger, so there git's failure meets the rewrite alone.
			l, stdin := beforeLedger(t)
			older := githooks.Call{Binary: l.binary, Older: true}
			writeLedgersHooks(t, l.root, older)
			l.git.Exit(hooksDir, 128)

			code, stdout, stderr := l.run(t.Context(), stdin, args...)

			if code != 0 || stdout != "" || stderr != "" {
				t.Errorf("ledger %q, git failing to name the hooks folder = %d, stdout %q, stderr %q; want 0 and nothing, as without the rewrite",
					args, code, stdout, stderr)
			}
			asked := slices.ContainsFunc(l.git.Ran(), func(c git.Command) bool { return strings.Join(c.Args, " ") == hooksDir })
			if !asked {
				t.Errorf("ledger %q never asked git for the hooks folder, so the rewrite met no failure", args)
			}
			for _, name := range githooks.Names() {
				if got, want := read(t, l.root, ".git/hooks/"+name), older.Script(name); got != want {
					t.Errorf("after ledger %q, .git/hooks/%s holds %q, want it left as %q", args, name, got, want)
				}
			}
		})
	}
}

func TestAgentWhereGitHoldsTheSettingsTheWorkingTreeDoesnt(t *testing.T) {
	const (
		before = "# Where the record stands\n" +
			"this branch is from before Ledger was set up: origin/main holds .ledger.toml, and this checkout doesn't\n" +
			"fix: rebase onto origin/main, or merge it, rather than start a second record\n"
		rebasing = "a rebase is under way: finish it, or abort it with git rebase --abort, then follow the fix above\n"
		gone     = "# Where the record stands\n" +
			".ledger.toml is gone from the working tree, though HEAD holds it\n" +
			"fix: restore it with git restore .ledger.toml\n"
	)
	tests := []struct {
		name     string
		inHEAD   bool
		rebasing bool
		want     string
	}{
		{"on a branch from before Ledger", false, false, before},
		{"on a branch from before Ledger, mid-rebase", false, true, before + rebasing},
		{"with the settings deleted from the working tree", true, false, gone},
	}
	for _, tt := range tests {
		for _, args := range [][]string{{"agent"}, {"hook", "session-start"}} {
			t.Run(tt.name+", "+strings.Join(args, " "), func(t *testing.T) {
				l := newLedger(t)
				if err := os.Remove(filepath.Join(l.root, ".ledger.toml")); err != nil {
					t.Fatal(err)
				}
				l.held, l.inHEAD = "origin/main", tt.inHEAD
				if tt.rebasing {
					write(t, filepath.Join(l.root, ".git", "rebase-merge", "head-name"), "refs/heads/old\n")
				}

				code, stdout, stderr := l.run(t.Context(), "", args...)

				if code != 0 || stdout != tt.want || stderr != "" {
					t.Errorf("ledger %s = %d, stdout %q, stderr %q; want 0 and %q", args, code, stdout, stderr, tt.want)
				}
			})
		}
	}
}

func TestEveryCommandButInitWithTheSettingsGoneFromTheWorkingTreeSaysToRestoreThem(t *testing.T) {
	l := newLedger(t)
	if err := os.Remove(filepath.Join(l.root, ".ledger.toml")); err != nil {
		t.Fatal(err)
	}
	l.held, l.inHEAD = "origin/main", true

	code, stdout, stderr := l.run(t.Context(), "", "overview")

	want := "ledger: .ledger.toml is gone from the working tree, though HEAD holds it\nfix: restore it with git restore .ledger.toml\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger overview with .ledger.toml deleted = %d, stdout %q, stderr %q; want 1 and %q", code, stdout, stderr, want)
	}
}
