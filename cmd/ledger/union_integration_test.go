//go:build integration

package main

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// plainAndPushed is a flow whose record, D1 and a session file, is
// committed plain and pushed.
func plainAndPushed(t *testing.T) *flow {
	t.Helper()
	f := newFlow(t)
	f.decide("first", "the-ipad-key", "")
	f.commit("D1")
	f.git("push", "-q", "origin", "main")
	return f
}

// talk adds a section of talk headed for who to today's session file, of
// paragraphs each who's own, and a decision said under it, and commits
// both. It gives the decision's id.
func (f *flow) talk(who string, paragraphs int) string {
	f.t.Helper()
	section := "\n## " + who + " talk\n"
	for i := range paragraphs {
		section += "\n" + who + " said " + strconv.Itoa(i+1) + ".\n"
	}
	f.append(sessionFile, section)
	id := f.decide(who+"'s choice", strings.ToLower(who)+"-talk", "")
	f.commit(who + "'s choice")
	return id
}

// replaysWith checks the record passes ledger check, in the working tree
// and at HEAD, and replays as n entries, each of ids among them once.
func (f *flow) replaysWith(n int, ids ...string) {
	f.t.Helper()
	for _, args := range [][]string{{"check"}, {"check", "--commit", "HEAD"}} {
		if code, stdout, stderr := f.ledger("", args...); code != 0 || stdout != "" || stderr != "" {
			f.t.Errorf("ledger %s = %d, stdout %q, stderr %q; want 0 and nothing", strings.Join(args, " "), code, stdout, stderr)
		}
	}
	listed := f.mustLedger("list")
	if got := strings.Count(listed, "\n"); got != n {
		f.t.Errorf("ledger list = %q, %d entries; want %d", listed, got, n)
	}
	for _, id := range ids {
		if got := strings.Count(listed, id+" "); got != 1 {
			f.t.Errorf("ledger list = %q, listing %s %d times; want once", listed, id, got)
		}
	}
}

// heldOnce checks today's session file holds each heading once.
func (f *flow) heldOnce(headings ...string) {
	f.t.Helper()
	talk := f.read(sessionFile)
	for _, h := range headings {
		if got := strings.Count(talk, "\n## "+h+"\n"); got != 1 {
			f.t.Errorf("%s reads %q, heading %q %d times; want once", sessionFile, talk, h, got)
		}
	}
}

// together are the ways a branch comes together with what main pushed.
var together = []struct {
	name string
	args []string
}{
	{"merged", []string{"merge", "-q", "--no-edit", "origin/main"}},
	{"rebased", []string{"rebase", "-q", "origin/main"}},
}

func TestTwoBranchesAddingOnOneDayComeTogetherWithNoConflict(t *testing.T) {
	t.Parallel()
	records := []struct {
		name   string
		made   func(*testing.T) *flow
		sealed bool
	}{
		{"plain", plainAndPushed, false},
		{"encrypted", encryptedAndPushed, true},
	}
	for _, r := range records {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			for _, w := range together {
				t.Run(w.name, func(t *testing.T) {
					t.Parallel()
					f := r.made(t)
					f.git("checkout", "-q", "-b", "feature")
					ours := f.talk("Feature", 1)
					f.git("checkout", "-q", "main")
					theirs := f.talk("Main", 1)
					f.git("push", "-q", "origin", "main")
					f.git("checkout", "-q", "feature")

					out, err := f.gitMay(w.args...)

					if err != nil {
						t.Fatalf("git %s = %v, %q; want no conflict, and the hooks to pass", strings.Join(w.args, " "), err, out)
					}
					f.replaysWith(3, ours, theirs)
					f.heldOnce("Feature talk", "Main talk")
					for _, p := range []string{logFile, sessionFile} {
						if blob := f.git("cat-file", "blob", "HEAD:"+p); allStored(blob) != r.sealed {
							t.Errorf("git stores %s as %q, want it sealed %v", p, blob, r.sealed)
						}
					}
					if out, err := f.gitMay("push", "-q", "origin", "feature"); err != nil {
						t.Errorf("git push of the branch = %v, %q; want the pre-push check to pass", err, out)
					}
				})
			}
		})
	}
}

// stacked is a branch, second, stacked on another, first, that landed on
// main first by a squash, as a pull request often lands: second still holds
// first's own commit, beside main's copy of it. Each adds a section of talk
// of paragraphs, and a decision, as main does before first lands. Second
// is checked out, and the decisions' ids given, first's, second's, main's.
func stacked(t *testing.T, paragraphs int) (f *flow, ids []string) {
	t.Helper()
	f = plainAndPushed(t)
	f.git("checkout", "-q", "-b", "first")
	ids = append(ids, f.talk("First", paragraphs))
	f.git("checkout", "-q", "-b", "second")
	ids = append(ids, f.talk("Second", paragraphs))
	f.git("checkout", "-q", "main")
	ids = append(ids, f.talk("Main", paragraphs))
	f.git("merge", "-q", "--squash", "first")
	f.commit("first, squashed")
	f.git("push", "-q", "origin", "main")
	f.git("checkout", "-q", "second")
	return f, ids
}

func TestABranchStackedOnOneThatLandedFirstLeavesEachEntryOnce(t *testing.T) {
	t.Parallel()
	for _, w := range together {
		t.Run(w.name, func(t *testing.T) {
			t.Parallel()
			f, ids := stacked(t, 2)

			out, err := f.gitMay(w.args...)

			if err != nil {
				t.Fatalf("git %s = %v, %q; want no conflict, and the hooks to pass", strings.Join(w.args, " "), err, out)
			}
			f.replaysWith(4, ids...)
			f.heldOnce("First talk", "Second talk", "Main talk")
			if out, err := f.gitMay("push", "-q", "origin", "second"); err != nil {
				t.Errorf("git push of the stacked branch = %v, %q; want the pre-push check to pass", err, out)
			}
		})
	}
}

// TestAMergeWhoseUnionRepeatsASessionHeadingIsRefusedAndMendedByHand is the
// stacked merge again, each section of one paragraph: the squash runs main's
// sections together, so union finds too few lines between the sides' new
// text to keep first's section once. Mended, the file keeps each side's
// lines in order: main's text, then the branch's own section.
func TestAMergeWhoseUnionRepeatsASessionHeadingIsRefusedAndMendedByHand(t *testing.T) {
	t.Parallel()
	f, ids := stacked(t, 1)

	out, err := f.gitMay("merge", "-q", "--no-edit", "origin/main")

	refused := `heading "first-talk" is used again`
	if err == nil || !strings.Contains(out, refused) {
		t.Fatalf("git merge of the stacked branch = %v, %q; want the pre-merge-commit check to refuse it, %q", err, out, refused)
	}
	write(t, filepath.Join(f.root, sessionFile), f.git("show", "origin/main:"+sessionFile)+"\n## Second talk\n\nSecond said 1.\n")
	f.git("add", sessionFile)
	if out, err := f.gitMay("commit", "-q", "--no-edit"); err != nil {
		t.Fatalf("git commit of the merge, mended = %v, %q; want the pre-commit check to pass", err, out)
	}
	f.replaysWith(4, ids...)
	f.heldOnce("First talk", "Second talk", "Main talk")
}

func TestTwoEntriesWithOneIDAreRefusedAtTheMergeCommitAndPassOnceMendedByHand(t *testing.T) {
	t.Parallel()
	f := plainAndPushed(t)
	f.git("checkout", "-q", "-b", "feature")
	f.decideAs("D7k2mx", "the branch's", "the-ipad-key", "")
	page := filepath.Join(f.root, ".ledger", "product.md")
	write(t, page, "- The branch's point (D7k2mx).\n")
	f.commit("the branch's D7k2mx")
	f.git("checkout", "-q", "main")
	f.decideAs("D7k2mx", "main's", "the-ipad-key", "")
	f.commit("main's D7k2mx")
	f.git("push", "-q", "origin", "main")
	f.git("checkout", "-q", "feature")
	edit := `{"cwd":"` + f.root + `","tool_name":"Edit","tool_input":{"file_path":"` + logFile + `"}}`

	out, err := f.gitMay("merge", "-q", "--no-edit", "origin/main")

	refused := ".ledger/record.jsonl:3: D7k2mx is already the id of line 2: two entries have one id; mend the log by hand: " +
		"give one of the two entries an id the log doesn't hold, its kind's letter, a digit from 2 to 9, then four of 23456789abcdefghjkmnpqrstuvwxyz, " +
		"and change each mention of it that its branch wrote to match\n"
	if err == nil || !strings.Contains(out, refused) {
		t.Fatalf("git merge of a branch whose entry takes the id of one of main's = %v, %q; want the pre-merge-commit check to refuse it, %q", err, out, refused)
	}
	if code, _, stderr := f.ledger(edit, "hook", "guard"); code != 0 {
		t.Errorf("ledger hook guard on an edit of the log holding the clash = %d, stderr %q; want 0: it is mended by hand", code, stderr)
	}
	write(t, filepath.Join(f.root, logFile), strings.Replace(f.read(logFile), `"id":"D7k2mx"`, `"id":"D9mnpq"`, 1))
	write(t, page, "- The branch's point (D9mnpq).\n")
	f.git("add", "-A")
	if out, err := f.gitMay("commit", "-q", "--no-edit"); err != nil {
		t.Fatalf("git commit of the merge, mended = %v, %q; want the pre-commit check to pass", err, out)
	}
	if code, stdout, stderr := f.ledger("", "show", "D9mnpq"); code != 0 || !strings.Contains(stdout, "the branch's") {
		t.Errorf("ledger show D9mnpq = %d, stdout %q, stderr %q; want the branch's entry", code, stdout, stderr)
	}
	f.replaysWith(3)
	if code, _, _ := f.ledger(edit, "hook", "guard"); code != 2 {
		t.Errorf("ledger hook guard on an edit of the log once mended = %d, want 2", code)
	}
	if out, err := f.gitMay("push", "-q", "origin", "feature"); err != nil {
		t.Errorf("git push of the mended merge = %v, %q; want the pre-push check to pass", err, out)
	}
}
