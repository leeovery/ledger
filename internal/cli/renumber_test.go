package cli_test

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	mainTip    = "bb3bce3357bc55e7968c8a9bfea672264f410c28"
	branchTip  = "d368bb5bcfaf7f9529f5dc0751fce526efdf93b6"
	mainsPoint = "- Main's point (D2).\n"
)

// rebased is a project rebased onto origin/main, which added D2 and a point
// on the product page; the branch added its own D2 and D3, the second
// relying on the first, and a point citing them, all committed. It gives
// the log origin/main holds.
func rebased(t *testing.T) (*ledger, string) {
	t.Helper()
	l := newLedger(t)
	mainLog := line("D1") + line("D2", "title", q("main's"))
	log := mainLog + line("D2", "title", q("the branch's"), "relies_on", `["D1"]`) + line("D3", "title", q("after it"), "relies_on", `["D2"]`)
	write(t, filepath.Join(l.root, ".ledger", "record.jsonl"), log)
	page := mainsPoint + "- The branch's point (D2, D3).\n"
	write(t, filepath.Join(l.root, ".ledger", "product.md"), page)
	l.git.Stdout(headCommit, branchTip+"\n").
		Stdout("remote", "origin\n").
		Stdout("symbolic-ref --quiet refs/remotes/origin/HEAD", "refs/remotes/origin/main\n").
		Stdout(verify("refs/remotes/origin/main"), mainTip+"\n").
		Exit(verify("refs/heads/main"), 1).
		Stdout("merge-base --end-of-options "+branchTip+" "+mainTip, mainTip+"\n").
		Tree(mainTip, map[string]string{".ledger/record.jsonl": mainLog, ".ledger/product.md": mainsPoint, sessionPath: session}).
		Tree(branchTip, map[string]string{".ledger/record.jsonl": log, ".ledger/product.md": page, sessionPath: session})
	return l, mainLog
}

func TestRenumberAsksAboutNoLineWrittenSinceHEAD(t *testing.T) {
	l, _ := rebased(t)
	sessionFile := filepath.Join(l.root, filepath.FromSlash(sessionPath))
	write(t, sessionFile, session+"\nD2 from the branch is now D3.\n")

	code, stdout, stderr := l.run(t.Context(), "", "renumber")

	if code != 0 || stderr != "" || strings.Contains(stdout, sessionPath) {
		t.Errorf("ledger renumber, a note of the moves written since HEAD = %d, stdout %q, stderr %q; want 0 and no question about the note", code, stdout, stderr)
	}
}

func TestRenumberPrintsEachIDMovedThenEachLineRewritten(t *testing.T) {
	tests := []struct {
		golden string
		args   []string
	}{
		{"renumber", []string{"renumber"}},
		{"renumber.json", []string{"renumber", "--json"}},
	}
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			l, _ := rebased(t)

			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if code != 0 || stderr != "" {
				t.Fatalf("ledger %q = %d, stderr %q; want 0 and nothing", tt.args, code, stderr)
			}
			checkGolden(t, tt.golden, stdout)
		})
	}
}

func TestRenumberRewritesTheLogAndLeavesThePagesAlone(t *testing.T) {
	l, mainLog := rebased(t)
	page := read(t, l.root, ".ledger/product.md")

	if code, _, stderr := l.run(t.Context(), "", "renumber"); code != 0 {
		t.Fatalf("ledger renumber = %d, stderr %q", code, stderr)
	}

	wantLog := mainLog + line("D3", "title", q("the branch's"), "relies_on", `["D1"]`) + line("D4", "title", q("after it"), "relies_on", `["D3"]`)
	if got := read(t, l.root, ".ledger/record.jsonl"); got != wantLog {
		t.Errorf("the log reads\n%s\nwant\n%s", got, wantLog)
	}
	if got := read(t, l.root, ".ledger/product.md"); got != page {
		t.Errorf("the product page reads %q, want it left as %q", got, page)
	}
}

func TestRenumberRepeatsItsMovesAndQuestionsUntilTheLogIsCommitted(t *testing.T) {
	l, _ := rebased(t)
	_, first, _ := l.run(t.Context(), "", "renumber")
	log := read(t, l.root, ".ledger/record.jsonl")

	code, again, stderr := l.run(t.Context(), "", "renumber")

	want := "renumbered already, not yet committed, so nothing was written; until the log is committed, renumber repeats its moves and questions:\n" + first
	if code != 0 || again != want || stderr != "" {
		t.Errorf("ledger renumber again = %d, stdout %q, stderr %q; want 0 and %q", code, again, stderr, want)
	}
	if got := read(t, l.root, ".ledger/record.jsonl"); got != log {
		t.Errorf("ledger renumber again left the log\n%s\nwant it as the first run left it\n%s", got, log)
	}
}

func TestRenumberSaysWhenThereIsNothingToRenumber(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"as text", []string{"renumber"}, "nothing to renumber: each of the branch's own entries takes the next free id already\n"},
		{"as JSON", []string{"renumber", "--json"}, `{"moved":[],"changes":[],"mentions":[],"repeated":false}` + "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, mainLog := rebased(t)
			write(t, filepath.Join(l.root, ".ledger", "record.jsonl"), mainLog+line("D3"))

			code, stdout, stderr := l.run(t.Context(), "", tt.args...)

			if code != 0 || stdout != tt.want || stderr != "" {
				t.Errorf("ledger %q = %d, stdout %q, stderr %q; want 0, %q and nothing", tt.args, code, stdout, stderr, tt.want)
			}
		})
	}
}

// snapshot is every file under root but git's, by its path, with its text.
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	files := make(map[string]string)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			if d != nil && d.Name() == ".git" {
				return filepath.SkipDir
			}
			return err
		}
		data, err := os.ReadFile(p)
		files[p] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestRenumberRefusesWhileARebaseIsUnderWay(t *testing.T) {
	l, _ := rebased(t)
	if err := os.Mkdir(filepath.Join(l.root, ".git", "rebase-merge"), 0o755); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, l.root)

	code, stdout, stderr := l.run(t.Context(), "", "renumber")

	want := "ledger: a rebase is under way: resolve a conflict in the log by keeping the default branch's lines first, then the branch's, " +
		"and one in a session file both sides started the same way, leaving out the branch's copy of a heading the default branch's text already has; " +
		"once the rebase has finished, renumber once, over the whole branch\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger renumber mid-rebase = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, want)
	}
	if after := snapshot(t, l.root); !maps.Equal(after, before) {
		t.Errorf("ledger renumber mid-rebase changed the files")
	}
}

func TestRenumberOnTheDefaultBranchWithNoRemoteHasNothingToRenumber(t *testing.T) {
	l := newLedger(t)
	l.add(dec(), dec())
	l.git.Stdout(headCommit, branchTip+"\n").
		Stdout("remote", "").
		Stdout(verify("refs/heads/main"), branchTip+"\n").
		Stdout("symbolic-ref --quiet HEAD", "refs/heads/main\n")
	before := snapshot(t, l.root)

	code, stdout, stderr := l.run(t.Context(), "", "renumber")

	want := "nothing to renumber: each of the branch's own entries takes the next free id already\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("ledger renumber on main with no remote = %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, want)
	}
	if after := snapshot(t, l.root); !maps.Equal(after, before) {
		t.Errorf("ledger renumber on main with no remote changed the files")
	}
}

func TestRenumberFailsWhereHEADSharesNoHistoryWithTheDefaultBranch(t *testing.T) {
	l := newLedger(t)
	l.git.Stdout(headCommit, branchTip+"\n").
		Stdout("remote", "origin\n").
		Stdout("symbolic-ref --quiet refs/remotes/origin/HEAD", "refs/remotes/origin/main\n").
		Stdout(verify("refs/remotes/origin/main"), mainTip+"\n").
		Exit(verify("refs/heads/main"), 1).
		Exit("merge-base --end-of-options "+branchTip+" "+mainTip, 1)

	code, stdout, stderr := l.run(t.Context(), "", "renumber")

	want := "ledger: HEAD shares no history with the default branch, origin/main, so there is nothing to renumber against\n"
	if code != 1 || stdout != "" || stderr != want {
		t.Errorf("ledger renumber = %d, stdout %q, stderr %q; want 1, nothing and %q", code, stdout, stderr, want)
	}
}

func read(t *testing.T, root, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
