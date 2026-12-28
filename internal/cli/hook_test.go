package cli_test

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/agent"
)

// hookBudget is the most bytes the session-start hook prints, under the
// 10,000 characters of Claude Code's cap on a hook's output (D7h2ug).
const hookBudget = 8000

// cutSummaryLine ends a summary the session-start hook cut to fit.
const cutSummaryLine = "ledger agent prints the rest of the summary, cut here to fit this hook\n"

// startOf is what the session-start hook prints after the summary, spoken
// to person: the practice's opening and the line sending Claude to ledger
// agent, after a blank line.
func startOf(person string) string {
	return "\n" + agent.Opening(person)
}

// withHistory is a ledger holding the history record.
func withHistory(t *testing.T) *ledger {
	t.Helper()
	l := newLedger(t)
	history(l)
	return l
}

// withBrokenLog is a ledger whose log doesn't load.
func withBrokenLog(t *testing.T) *ledger {
	t.Helper()
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger", "record.jsonl"), "{not json\n")
	return l
}

// atNewerFormat is a ledger whose record is at a format newer than its
// Ledger knows.
func atNewerFormat(t *testing.T) *ledger {
	t.Helper()
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger.toml"), "format = 11\n")
	return l
}

// atOlderFormat is a ledger whose record is at a format older than its
// Ledger writes.
func atOlderFormat(t *testing.T) *ledger {
	t.Helper()
	l := newLedger(t)
	l.writes = 11
	return l
}

// lockedHere is a ledger whose record is locked on its machine.
func lockedHere(t *testing.T) *ledger {
	t.Helper()
	l, _ := lockedLedger(t)
	return l
}

// olderLockedHere is a ledger whose record is locked on its machine and at
// a format older than its Ledger writes.
func olderLockedHere(t *testing.T) *ledger {
	t.Helper()
	l := lockedHere(t)
	l.writes = 11
	return l
}

func TestHookSessionStartPrintsAgentsSummaryThenOnlyThePracticesOpening(t *testing.T) {
	tests := []struct {
		name    string
		person  string
		arrange func(t *testing.T) *ledger
	}{
		{"an ordinary record", "Lee", withHistory},
		{"a record that won't read", "Lee", withBrokenLog},
		{"a record at a newer format", "", atNewerFormat},
		{"a record at an older format", "", atOlderFormat},
		{"a record locked here", "Lee", lockedHere},
		{"an older record locked here", "Lee", olderLockedHere},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := tt.arrange(t)
			_, briefing, _ := l.run(t.Context(), "", "agent")

			code, stdout, stderr := l.run(t.Context(), "", "hook", "session-start")

			if want := summaryOf(briefing) + startOf(tt.person); code != 0 || stdout != want || stderr != "" {
				t.Errorf("ledger hook session-start on %s = %d, stderr %q:\n%s\nwant 0 and agent's summary, then the opening and the pointer:\n%s", tt.name, code, stderr, stdout, want)
			}
		})
	}
}

// The format note, the opening and the pointer are never cut, so the
// summary gets only what they leave of the budget. The older record locked
// here gives the longest format note.
func TestWhatTheHookNeverCutsTakesUnderHalfItsBudget(t *testing.T) {
	l := olderLockedHere(t)

	_, stdout, _ := l.run(t.Context(), "", "hook", "session-start")

	at := strings.Index(stdout, "\n.ledger.toml: the record is format ")
	if at < 0 || !strings.HasSuffix(stdout, startOf("Lee")) {
		t.Fatalf("ledger hook session-start of an older record locked here:\n%s\nwant the format note, then the opening and the pointer", stdout)
	}
	if uncut := len(stdout) - at - 1; uncut >= hookBudget/2 {
		t.Errorf("ledger hook session-start never cuts %d bytes, the format note, the opening and the pointer; want under %d, half its budget, "+
			"so the summary keeps room: shorten the practice's opening", uncut, hookBudget/2)
	}
}

func TestHookSessionStartLeavesOutThePracticePastItsOpening(t *testing.T) {
	l := newLedger(t)
	history(l)

	_, stdout, _ := l.run(t.Context(), "", "hook", "session-start")

	for _, rest := range []string{"## When the record needs migrating", "## When to record", "## Entries"} {
		if strings.Contains(stdout, rest) {
			t.Errorf("ledger hook session-start says %q:\n%s\nwant the practice's opening only", rest, stdout)
		}
	}
}

func TestAgentPrintsTheSummaryThenTheWholePractice(t *testing.T) {
	l := newLedger(t)
	history(l)

	code, stdout, stderr := l.run(t.Context(), "", "agent")

	if want := summaryOf(stdout) + "\n" + agent.Practice("Lee"); code != 0 || stdout != want || stderr != "" {
		t.Errorf("ledger agent = %d, stderr %q:\n%s\nwant 0 and the summary, then the whole practice", code, stderr, stdout)
	}
}

// overflowing is a record whose summary, at its usual lists, runs the
// session-start hook past its budget: 40 open questions for Lee with long
// texts, 12 of Claude's calls, each affected, and 3 live specs.
func overflowing(l *ledger) {
	claudesCallsOnD1(l, 12)
	for i := range 40 {
		l.add(entry("question", "by", q("Claude"), "said", said, "area", q("keys"),
			"text", q(fmt.Sprintf("Key %d? %s", i+1, strings.Repeat("Which key does a person reach for first? ", 15)))))
	}
	for _, name := range []string{"billing", "keys", "pedal"} {
		write(l.t, filepath.Join(l.root, ".ledger", "specs", name+".md"), "# Spec\n")
	}
}

func TestHookSessionStartListsFewerToStayWithinItsBudget(t *testing.T) {
	l := newLedger(t)
	overflowing(l)

	code, stdout, stderr := l.run(t.Context(), "", "hook", "session-start")

	if code != 0 || stderr != "" || len(stdout) > hookBudget || !strings.HasSuffix(stdout, startOf("Lee")) {
		t.Fatalf("ledger hook session-start on an overflowing record = %d, stderr %q, %d bytes:\n%s\nwant 0, %d bytes at most, ending with the opening and the pointer",
			code, stderr, len(stdout), stdout, hookBudget)
	}
	for _, said := range []*regexp.Regexp{
		regexp.MustCompile(`\nopen questions for Lee: 40(, the first \d* ?below|; ledger list question --open --for Lee lists them all)\n`),
		regexp.MustCompile(`\nClaude's calls from their sessions, not agreed: 12[,;].*ledger list --unagreed lists them all\n`),
		regexp.MustCompile(`\naffected: 12[,;].*ledger affected lists them all\n`),
		regexp.MustCompile(`\nlive specs: 3, all below\n`),
	} {
		if !said.MatchString(stdout) {
			t.Errorf("ledger hook session-start on an overflowing record:\n%s\nwant a line matching %s, saying how many it left out", stdout, said)
		}
	}
	if strings.Contains(stdout, cutSummaryLine) {
		t.Errorf("ledger hook session-start on an overflowing record cut its summary:\n%s\nwant fewer listed, and nothing cut", stdout)
	}
}

func TestAgentListsItsUsualTenWhereTheHookListsFewer(t *testing.T) {
	l := newLedger(t)
	overflowing(l)

	_, stdout, _ := l.run(t.Context(), "", "agent")

	if want := "\nopen questions for Lee: 40, the first 10 below\n"; len(stdout) <= hookBudget || !strings.Contains(stdout, want) ||
		!strings.HasSuffix(stdout, agent.Practice("Lee")) {
		t.Errorf("ledger agent on an overflowing record, %d bytes:\n%s\nwant it untrimmed, saying %q, and the whole practice", len(stdout), stdout, want)
	}
}

func TestHookSessionStartCutsASummaryThatListsCantShortenAtALine(t *testing.T) {
	l := newLedger(t)
	for i := range 150 {
		write(t, filepath.Join(l.root, ".ledger", "specs", fmt.Sprintf("spec-%03d-of-the-keyboard-and-its-many-keys.md", i+1)), "# Spec\n")
	}

	code, stdout, stderr := l.run(t.Context(), "", "hook", "session-start")

	if want := "\n" + cutSummaryLine + startOf("Lee"); code != 0 || stderr != "" || len(stdout) > hookBudget || !strings.HasSuffix(stdout, want) ||
		!strings.HasPrefix(stdout, "# Where the record stands\n") {
		t.Errorf("ledger hook session-start with 150 live specs = %d, stderr %q, %d bytes:\n%s\nwant 0, %d bytes at most, the summary cut at a line, ending %q",
			code, stderr, len(stdout), stdout, hookBudget, want)
	}
}

func TestHookSessionStartNeverCutsThePagesPastTheirLimitOrAClosingReadDue(t *testing.T) {
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger", "record.jsonl"), loggedDecisions(1, 100))
	write(t, filepath.Join(l.root, ".ledger", "product.md"), strings.Repeat("- A point.\n", 301))
	for i := range 150 {
		write(t, filepath.Join(l.root, ".ledger", "specs", fmt.Sprintf("spec-%03d-of-the-keyboard-and-its-many-keys.md", i+1)), "# Spec\n")
	}

	code, stdout, stderr := l.run(t.Context(), "", "hook", "session-start")

	want := "\n" + cutSummaryLine + "pages past their limit: .ledger/product.md (301 lines, limit 300)\n" + firstReadDue + startOf("Lee")
	if code != 0 || stderr != "" || len(stdout) > hookBudget || !strings.HasSuffix(stdout, want) {
		t.Errorf("ledger hook session-start with 150 live specs and a closing read due = %d, stderr %q, %d bytes:\n%s\nwant 0, %d bytes at most, the summary cut, ending %q",
			code, stderr, len(stdout), stdout, hookBudget, want)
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

func TestABrokenRecordMidRebasePointsToTheMergeTopic(t *testing.T) {
	const rebasing = "a rebase is under way: finish it, then mend the log as ledger agent merge says\n"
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
				".ledger.toml":         settingsWith(""),
				peopleFile:             thePeople,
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

// pushed is a project whose commits good and bad git can read, each with no
// parent, bad's page citing an entry that doesn't exist, with no default
// branch.
func pushed(t *testing.T) (l *ledger, good, bad string) {
	t.Helper()
	good, bad = "1111111111111111111111111111111111111111", "bad0000000000000000000000000000000000000"
	tree := func(cites string) map[string]string {
		return map[string]string{
			".ledger.toml":         settingsWith(""),
			peopleFile:             thePeople,
			".ledger/record.jsonl": line("D1"),
			sessionPath:            session,
			".ledger/product.md":   "- A point (" + cites + ").\n",
		}
	}
	l = newLedger(t)
	noDefaultBranch(l.git.
		Stdout("rev-parse --verify --quiet --end-of-options "+good+"^{commit}", good+"\n").Tree(good, tree("D1")).
		Stdout("rev-list --parents --max-count=1 --end-of-options "+good, good+"\n").
		Stdout("rev-parse --verify --quiet --end-of-options "+bad+"^{commit}", bad+"\n").Tree(bad, tree("D9")).
		Stdout("rev-list --parents --max-count=1 --end-of-options "+bad, bad+"\n"))
	return l, good, bad
}

func TestHookPrePushChecksEachTipAndNamesTheOneThatFails(t *testing.T) {
	l, good, bad := pushed(t)
	const none = "0000000000000000000000000000000000000000"
	stdin := "refs/heads/main " + good + " refs/heads/main " + none + "\n" +
		"(delete) " + none + " refs/heads/gone " + good + "\n" +
		"refs/heads/old " + bad + " refs/heads/feature " + none + "\n"

	code, stdout, stderr := l.run(t.Context(), stdin, "hook", "pre-push", "origin", "https://example.com/shop.git")

	want := ".ledger/product.md:1: cites D9, which does not exist" + notAnID + "\n" +
		"pre-push: pushing refs/heads/old (" + bad + ") to refs/heads/feature fails ledger check\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger hook pre-push = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, want)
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

// committing is a project whose next commit cites D8, which doesn't exist,
// so the check refuses it.
func committing(t *testing.T) (*ledger, string) {
	t.Helper()
	l := newLedger(t)
	noDefaultBranch(l.git.Index(map[string]string{
		".ledger.toml":         settingsWith(""),
		peopleFile:             thePeople,
		".ledger/record.jsonl": "",
		".ledger/product.md":   "- A point (D8).\n",
	}))
	return l, ""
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
	l.git.Index(map[string]string{".ledger.toml": settingsWith(""), peopleFile: thePeople, ".ledger/record.jsonl": ""})
	return l, "refs/heads/main " + good + " refs/heads/main 0000000000000000000000000000000000000000\n"
}

// olderCommitRefused is what a git hook says of the commit of a format 10 record,
// to a Ledger writing format 11.
const olderCommitRefused = ".ledger.toml: the record is format 10, older than this Ledger, which writes format 11, so the commit is refused: " +
	"run ledger migrate now, do the steps it prints, and commit\n"

func TestGitHooksRefuseACommitWhileTheRecordIsOlder(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		arrange func(t *testing.T) (l *ledger, stdin string)
		want    string
	}{
		{"pre-commit of a record that passes", []string{"hook", "pre-commit"}, passing, olderCommitRefused},
		{"pre-commit of a record that doesn't", []string{"hook", "pre-commit"}, committing, olderCommitRefused},
		{"pre-merge-commit", []string{"hook", "pre-merge-commit"}, passing, olderCommitRefused},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, stdin := tt.arrange(t)
			writingFormat11(l)

			code, stdout, stderr := l.run(t.Context(), stdin, tt.args...)

			if code != 1 || stdout != "" || stderr != tt.want {
				t.Errorf("ledger %q of a format 10 record, by a Ledger writing format 11 = %d, stdout %q, stderr %q; want 1, nothing, and %q",
					tt.args, code, stdout, stderr, tt.want)
			}
		})
	}
}

func TestPrePushRefusesABranchAtAnOlderFormatOnlyWhereTheRemoteLacksIt(t *testing.T) {
	prePush := []string{"hook", "pre-push", "origin", "https://example.com/shop.git"}
	const none = "0000000000000000000000000000000000000000"
	_, good, bad := pushed(t)
	older := func(branch string) string {
		return ".ledger.toml: the branch " + branch + " is at format 10, older than this Ledger, which writes format 11: check it out, run ledger migrate and commit, then push it\n"
	}
	fetch := func(notice string) string {
		return strings.TrimSuffix(notice, "\n") + "; or, where origin may hold it since you last fetched, run git fetch origin first\n"
	}
	fails := func(local, commit, remote string) string {
		return "pre-push: pushing " + local + " (" + commit + ") to " + remote + " fails ledger check\n"
	}
	cites := ".ledger/product.md:1: cites D9, which does not exist; a word that only looks like an id, such as a quarter or a product's name, " +
		"goes in a code span with what goes with it, such as `Q4 2027`, or in a fenced block, so it isn't read as one\n"
	tests := []struct {
		name    string
		stdin   string
		held    map[string]bool // whether origin holds each commit, by its id, where the hook asks
		fetched bool            // whether the clone holds refs fetched from origin
		code    int
		want    string
	}{
		{"a branch the remote lacks, as last fetched", "refs/heads/main " + good + " refs/heads/main " + none + "\n", map[string]bool{good: false}, true,
			1, fetch(older("main")) + fails("refs/heads/main", good, "refs/heads/main")},
		{"a branch the remote lacks, nothing fetched from it", "refs/heads/main " + good + " refs/heads/main " + none + "\n", map[string]bool{good: false}, false,
			1, older("main") + fails("refs/heads/main", good, "refs/heads/main")},
		{"a branch the remote lacks, whose check fails", "refs/heads/old " + bad + " refs/heads/feature " + none + "\n", map[string]bool{bad: false}, false,
			1, cites + older("old") + fails("refs/heads/old", bad, "refs/heads/feature")},
		{"a branch the remote holds", "refs/heads/main " + good + " refs/heads/main " + none + "\n", map[string]bool{good: true}, true, 0, ""},
		{"a tag", "refs/tags/v1 " + good + " refs/tags/v1 " + none + "\n", nil, true, 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, _, _ := pushed(t)
			for commit, held := range tt.held {
				lacks := commit + "\n"
				if held {
					lacks = ""
				}
				l.git.Stdout("rev-list --max-count=1 "+commit+" --not --remotes=origin", lacks)
			}
			fetched := ""
			if tt.fetched {
				fetched = "refs/remotes/origin/main\n"
			}
			l.git.Stdout("for-each-ref --count=1 --format=%(refname) refs/remotes/origin/", fetched)
			writingFormat11(l)

			code, stdout, stderr := l.run(t.Context(), tt.stdin, prePush...)

			if code != tt.code || stdout != "" || stderr != tt.want {
				t.Errorf("ledger hook pre-push of %s at format 10, by a Ledger writing format 11 = %d, stdout %q, stderr %q; want %d, nothing, and %q",
					tt.name, code, stdout, stderr, tt.code, tt.want)
			}
		})
	}
}

func TestGitHooksOnABranchFromBeforeLedgerSayNothingOfTheFormat(t *testing.T) {
	for _, args := range [][]string{{"hook", "pre-commit"}, {"hook", "pre-push", "origin", "https://example.com/shop.git"}} {
		t.Run(args[1], func(t *testing.T) {
			l, stdin := beforeLedger(t)
			writingFormat11(l)

			code, stdout, stderr := l.run(t.Context(), stdin, args...)

			if code != 0 || stdout != "" || stderr != "" {
				t.Errorf("ledger %q on a branch from before Ledger, by a Ledger writing format 11 = %d, stdout %q, stderr %q; want 0 and nothing", args, code, stdout, stderr)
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

func TestHookPreMergeCommitHoldsHEADsLinesWhereverGitsMergePutsThem(t *testing.T) {
	const head = "c0ffeec0ffeec0ffeec0ffeec0ffeec0ffeec0ff"
	tests := []struct {
		name, hook string
		squashing  bool // git merge --squash left its message waiting
		code       int
		want       string
	}{
		{"pre-commit", "pre-commit", false, 1, ".ledger/record.jsonl:2: changes what HEAD holds: the log is only ever added to, at its end; put HEAD's text back\n"},
		{"pre-commit of a squash", "pre-commit", true, 0, ""},
		{"pre-merge-commit", "pre-merge-commit", false, 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			committed := map[string]string{
				".ledger.toml":         settingsWith(""),
				peopleFile:             thePeople,
				".ledger/record.jsonl": line("D1") + line("D7k2mx"),
				sessionPath:            session,
			}
			merged := maps.Clone(committed)
			merged[".ledger/record.jsonl"] = line("D1") + line("D8abcd") + line("D7k2mx")
			squashMessage := filepath.Join(t.TempDir(), "SQUASH_MSG")
			if tt.squashing {
				write(t, squashMessage, "Squashed commit\n")
			}
			noDefaultBranch(l.git.Index(merged).
				Stdout(headCommit, head+"\n").
				Tree(head, committed).
				Exit(verify("MERGE_HEAD"), 1).
				Stdout("rev-parse --git-path SQUASH_MSG", squashMessage+"\n"))

			code, stdout, stderr := l.run(t.Context(), "", "hook", tt.hook)

			if code != tt.code || stdout != "" || stderr != tt.want {
				t.Errorf("ledger hook %s of a merge that put the merged branch's line before HEAD's = %d, stdout %q, stderr %q; want %d, nothing and %q",
					tt.name, code, stdout, stderr, tt.code, tt.want)
			}
		})
	}
}
