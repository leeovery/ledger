package cli_test

import (
	"path/filepath"
	"testing"

	"github.com/leeovery/ledger/internal/git/gittest"
)

const (
	session     = "# 1 Dec 2026\n\n## The iPad key\n"
	sessionPath = ".ledger/sessions/2026/12/01-" + lee + ".md"
	headCommit  = "rev-parse --verify --quiet --end-of-options HEAD^{commit}"
)

// verify is how git is asked whether ref names a commit.
func verify(ref string) string {
	return "rev-parse --verify --quiet --end-of-options " + ref + "^{commit}"
}

// noDefaultBranch seeds a clone with no remote, and neither main nor master.
func noDefaultBranch(fake *gittest.Runner) *gittest.Runner {
	return fake.Stdout("remote", "").Exit(verify("refs/heads/main"), 1).Exit(verify("refs/heads/master"), 1)
}

// line is a decision's line in the log, its fields in the order add writes
// them.
func line(id string, fields ...string) string {
	return entry("decision", append([]string{"id", q(id), "date", q("2026-12-11"), "by", q(lee), "said", saidLine,
		"area", q("ipad"), "title", q("t"), "text", q("x")}, fields...)...) + "\n"
}

// troubled is a project whose record has a problem in the log and one in a
// page, with a page past its limit and its git hooks not turned on.
func troubled(t *testing.T) *ledger {
	t.Helper()
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger.toml"), settingsWith("page_limits = { \".ledger/product.md\" = 2 }\n"))
	write(t, filepath.Join(l.root, ".ledger", "record.jsonl"),
		line("D1")+line("D2", "said", `{"day":"2026-12-01","person":"`+lee+`","heading":"nowhere"}`))
	write(t, filepath.Join(l.root, ".ledger", "product.md"), "- A point (D9).\n- Another (D1).\n- A third.\n")
	l.removeHooks()
	return l
}

func TestCheckShowsEachProblemThenEachReport(t *testing.T) {
	tests := []struct {
		golden string
		args   []string
	}{
		{"check", []string{"check"}},
		{"check.json", []string{"check", "--json"}},
	}
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			l := troubled(t)

			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if code != 1 || stderr != "" {
				t.Fatalf("ledger %q = %d, stderr %q; want 1 and nothing", tt.args, code, stderr)
			}
			checkGolden(t, tt.golden, stdout)
		})
	}
}

func TestCheckPassesASoundRecordSilently(t *testing.T) {
	l := newLedger(t)
	l.add(dec())

	code, stdout, stderr := l.run(t.Context(), "", "check")

	if code != 0 || stdout != "" || stderr != "" {
		t.Errorf("ledger check = %d, stdout %q, stderr %q; want 0 and nothing", code, stdout, stderr)
	}
}

func TestCheckReportsWithoutFailing(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "as text",
			args: []string{"check"},
			want: "report: git hooks are off, so nothing checks the record before a commit or a push: hook.ledger-pre-commit isn't in git's config, hook.ledger-pre-merge-commit isn't in git's config and hook.ledger-pre-push isn't in git's config; run ledger init\n",
		},
		{
			name: "as JSON",
			args: []string{"check", "--json"},
			want: `{"problems":[],"reports":[{"message":"git hooks are off, so nothing checks the record before a commit or a push: hook.ledger-pre-commit isn't in git's config, hook.ledger-pre-merge-commit isn't in git's config and hook.ledger-pre-push isn't in git's config; run ledger init"}]}` + "\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			l.removeHooks()

			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if code != 0 || stdout != tt.want || stderr != "" {
				t.Errorf("ledger %q = %d, stdout %q, stderr %q; want 0, %q and nothing", tt.args, code, stdout, stderr, tt.want)
			}
		})
	}
}

// ignoresTheFolder has git ignore .ledger/ by a rule in .git/info/exclude,
// as old Ledger's line did in Fumi.
func ignoresTheFolder(l *ledger) {
	l.git.Stdout(folderIgnored, ".git/info/exclude\x003\x00/.ledger/\x00.ledger/\x00")
}

// folderIgnoredReport is how a check, and migrate, report git ignoring
// .ledger/ as ignoresTheFolder has it.
const folderIgnoredReport = "report: git ignores .ledger/ by the rule /.ledger/ at .git/info/exclude:3, so no commit holds a file added there; " +
	"remove that rule, or narrow it so it ignores nothing in .ledger/ or .ledger.toml\n"

func TestCheckReportsWhatOfTheRecordGitIgnoresAndPasses(t *testing.T) {
	l := newLedger(t)
	ignoresTheFolder(l)

	code, stdout, stderr := l.run(t.Context(), "", "check")

	if code != 0 || stdout != folderIgnoredReport || stderr != "" {
		t.Errorf("ledger check where git ignores .ledger/ = %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, folderIgnoredReport)
	}
}

func TestThePreCommitHookReportsWhatOfTheRecordGitIgnores(t *testing.T) {
	l := newLedger(t)
	ignoresTheFolder(l)
	noDefaultBranch(l.git.Index(map[string]string{".ledger.toml": settingsWith(""), peopleFile: thePeople, ".ledger/record.jsonl": ""}))

	code, stdout, stderr := l.run(t.Context(), "", "hook", "pre-commit")

	if code != 0 || stdout != "" || stderr != folderIgnoredReport {
		t.Errorf("ledger hook pre-commit where git ignores .ledger/ = %d, stdout %q, stderr %q; want 0, nothing and %q", code, stdout, stderr, folderIgnoredReport)
	}
}

func TestCheckJudgesWhatItsFlagsName(t *testing.T) {
	const commit = "c0ffeec0ffeec0ffeec0ffeec0ffeec0ffeec0ff"
	tree := func(cites string) map[string]string {
		return map[string]string{
			".ledger.toml":         settingsWith(""),
			peopleFile:             thePeople,
			".ledger/record.jsonl": line("D1"),
			sessionPath:            session,
			".ledger/product.md":   "- A point (" + cites + ").\n",
		}
	}
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"the working tree", []string{"check"}, "D7"},
		{"what the next commit holds", []string{"check", "--staged"}, "D8"},
		{"a commit", []string{"check", "--commit", "v1"}, "D9"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			l.add(dec())
			write(t, filepath.Join(l.root, ".ledger", "product.md"), "- A point (D7).\n")
			noDefaultBranch(l.git.Index(tree("D8")).
				Stdout("rev-parse --verify --quiet --end-of-options v1^{commit}", commit+"\n").
				Tree(commit, tree("D9")))

			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			want := ".ledger/product.md:1: cites " + tt.want + ", which does not exist; a word that only looks like an id, " +
				"such as a quarter or a product's name, goes in a code span with what goes with it, such as `Q4 2027`, or in a fenced block, so it isn't read as one\n"
			if code != 1 || stdout != want || stderr != "" {
				t.Errorf("ledger %q = %d, stdout %q, stderr %q; want 1, %q and nothing", tt.args, code, stdout, stderr, want)
			}
		})
	}
}

func TestCheckOfTheIndexOrACommitReadsTheSettingsItHoldsAlone(t *testing.T) {
	const (
		commit = "c0ffeec0ffeec0ffeec0ffeec0ffeec0ffeec0ff"
		v0     = "rev-parse --verify --quiet --end-of-options v0^{commit}"
	)
	setUp := map[string]string{
		".ledger.toml":         settingsWith(""),
		peopleFile:             thePeople,
		".ledger/record.jsonl": "",
		".ledger/product.md":   "- A point (D8).\n",
	}
	tests := []struct {
		name  string
		args  []string
		index map[string]string
		code  int
		want  string
	}{
		{"the index, by its own settings", []string{"check", "--staged"}, setUp, 1, ".ledger/product.md:1: cites D8, which does not exist; " +
			"a word that only looks like an id, such as a quarter or a product's name, goes in a code span with what goes with it, such as `Q4 2027`, or in a fenced block, so it isn't read as one\n"},
		{"an index holding none", []string{"check", "--staged"}, map[string]string{"README.md": "# Old\n"}, 0,
			"report: nothing to check: the index holds no .ledger.toml\n"},
		{"a commit holding none", []string{"check", "--commit", "v0"}, setUp, 0, "report: nothing to check: commit v0 holds no .ledger.toml\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			write(t, filepath.Join(l.root, ".ledger.toml"), "not = [toml\n")
			noDefaultBranch(l.git.Index(tt.index).
				Stdout(v0, commit+"\n").
				Tree(commit, map[string]string{"README.md": "# Old\n"}))

			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if code != tt.code || stdout != tt.want || stderr != "" {
				t.Errorf("ledger %q, the working tree's settings unreadable = %d, stdout %q, stderr %q; want %d, %q and nothing",
					tt.args, code, stdout, stderr, tt.code, tt.want)
			}
		})
	}
}

func TestCheckSaysWhatItCannotCheck(t *testing.T) {
	tests := []struct {
		name string
		args []string
		code int
		want string
	}{
		{"both flags", []string{"check", "--staged", "--commit", "HEAD"}, 2, "ledger: check takes --staged or --commit, not both\n"},
		{"a commit not named", []string{"check", "--commit="}, 2, "ledger: --commit takes a revision, such as HEAD\n"},
		{"a commit that doesn't exist", []string{"check", "--commit", "nowhere"}, 1, "ledger: --commit nowhere names no commit\n"},
		{"an argument", []string{"check", "HEAD"}, 2, "ledger: unknown command \"HEAD\" for \"ledger check\"\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t)
			l.git.Exit("rev-parse --verify --quiet --end-of-options nowhere^{commit}", 1)

			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if code != tt.code || stdout != "" || stderr != tt.want {
				t.Errorf("ledger %q = %d, stdout %q, stderr %q; want %d, nothing and %q", tt.args, code, stdout, stderr, tt.code, tt.want)
			}
		})
	}
}

func TestCheckReportsAConflictAlone(t *testing.T) {
	l := troubled(t)
	l.git.Stdout(unmerged, "100644 b37cc2ff11fba8dc077a10ebbc0aaca38093e9ab 2\t.ledger/record.jsonl\x00"+
		"100644 d368bb5bcfaf7f9529f5dc0751fce526efdf93b6 3\t.ledger/record.jsonl\x00")

	code, stdout, stderr := l.run(t.Context(), "", "check", "--staged")

	want := "the index has unmerged entries, a conflict in .ledger/record.jsonl: resolve it, then check again\n"
	if code != 1 || stdout != want || stderr != "" {
		t.Errorf("ledger check --staged in a conflict = %d, stdout %q, stderr %q; want 1, %q and nothing", code, stdout, stderr, want)
	}
}
