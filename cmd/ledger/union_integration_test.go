//go:build integration

package main

import (
	"os"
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

// withoutLaterCopies is a session file's text with each later section under
// a heading used before taken out, from its heading to the next, as the
// refusal of a repeated heading says to mend it.
func withoutLaterCopies(text string) string {
	var out strings.Builder
	seen := make(map[string]bool)
	copying := false
	for line := range strings.Lines(text) {
		if strings.HasPrefix(line, "## ") {
			copying = seen[line]
			seen[line] = true
		}
		if !copying {
			out.WriteString(line)
		}
	}
	return out.String()
}

// mendsCopies checks ledger check refuses the session file's repeated
// heading, saying to delete the later copy, then takes each later copy out,
// and commits it, with message, through the hooks.
func (f *flow) mendsCopies(message string, args ...string) {
	f.t.Helper()
	want := `heading "first-talk" is used again, first on line `
	if code, stdout, _ := f.ledger("", "check"); code != 1 || !strings.Contains(stdout, want) || !strings.Contains(stdout, "delete this later copy, from line ") {
		f.t.Fatalf("ledger check = %d, stdout %q; want the repeated heading refused, saying to delete the later copy", code, stdout)
	}
	write(f.t, filepath.Join(f.root, sessionFile), withoutLaterCopies(f.read(sessionFile)))
	f.git("add", sessionFile)
	if out, err := f.gitMay(append([]string{"commit", "-q", "-m", message}, args...)...); err != nil {
		f.t.Fatalf("git commit taking the later copies out = %v, %q; want the pre-commit check to pass", err, out)
	}
}

// TestAMergeWhoseUnionRepeatsASessionHeadingIsMendedByTakingTheCopyOut is
// the stacked merge again, each section of one paragraph: the squash runs
// main's sections together, so union finds too few lines between the
// sides' new text to keep first's section once.
func TestAMergeWhoseUnionRepeatsASessionHeadingIsMendedByTakingTheCopyOut(t *testing.T) {
	t.Parallel()
	f, ids := stacked(t, 1)

	out, err := f.gitMay("merge", "-q", "--no-edit", "origin/main")

	if err == nil || !strings.Contains(out, `heading "first-talk" is used again`) {
		t.Fatalf("git merge of the stacked branch = %v, %q; want the pre-merge-commit check to refuse the repeated heading", err, out)
	}
	f.mendsCopies("merge, mended")
	f.replaysWith(4, ids...)
	f.heldOnce("First talk", "Second talk", "Main talk")
	if out, err := f.gitMay("push", "-q", "origin", "second"); err != nil {
		t.Errorf("git push of the mended merge = %v, %q; want the pre-push check to pass", err, out)
	}
}

// TestARebaseOfABranchSquashedOntoMainIsMendedByTakingTheCopiesOut lands a
// branch by a squash, as a pull request often lands, then keeps working on
// the old branch and rebases it: the rebase replays the commits the squash
// holds, union repeats their sections, and rebase runs no hook.
func TestARebaseOfABranchSquashedOntoMainIsMendedByTakingTheCopiesOut(t *testing.T) {
	t.Parallel()
	f := plainAndPushed(t)
	f.git("checkout", "-q", "-b", "work")
	ids := []string{f.talk("First", 1), f.talk("Second", 1)}
	f.git("checkout", "-q", "main")
	ids = append(ids, f.talk("Main", 1))
	f.git("merge", "-q", "--squash", "work")
	f.commit("work, squashed")
	f.git("push", "-q", "origin", "main")
	f.git("checkout", "-q", "work")
	ids = append(ids, f.talk("Third", 1))

	if out, err := f.gitMay("rebase", "-q", "origin/main"); err != nil || f.rebasing() {
		t.Fatalf("git rebase of the squashed branch = %v, %q; want no conflict", err, out)
	}

	f.mendsCopies("take out the copies the rebase made")
	f.replaysWith(5, ids...)
	f.heldOnce("First talk", "Second talk", "Main talk", "Third talk")
	if code, stdout, stderr := f.ledger("", "check", "--commit", "HEAD"); code != 0 || stdout != "" || stderr != "" {
		t.Errorf("ledger check --commit HEAD = %d, stdout %q, stderr %q; want 0 and nothing", code, stdout, stderr)
	}
	if out, err := f.gitMay("push", "-q", "origin", "work"); err != nil {
		t.Errorf("git push of the mended branch = %v, %q; want the pre-push check to pass", err, out)
	}
}

// rebasing reports whether a rebase is under way.
func (f *flow) rebasing() bool {
	f.t.Helper()
	p := strings.TrimSpace(f.git("rev-parse", "--git-path", "rebase-merge"))
	if !filepath.IsAbs(p) {
		p = filepath.Join(f.root, p)
	}
	_, err := os.Stat(p)
	return err == nil
}

// TestTwoEntriesWithOneIDAreRefusedAtTheMergeCommitAndPassOnceMendedByHand
// pushes the branch before main makes its id, so the remote holds the line
// the mend changes.
func TestTwoEntriesWithOneIDAreRefusedAtTheMergeCommitAndPassOnceMendedByHand(t *testing.T) {
	t.Parallel()
	f := plainAndPushed(t)
	f.git("checkout", "-q", "-b", "feature")
	f.decideAs("D7k2mx", "the branch's", "the-ipad-key", "")
	page := filepath.Join(f.root, ".ledger", "product.md")
	write(t, page, "- The branch's point (D7k2mx).\n")
	f.commit("the branch's D7k2mx")
	f.git("push", "-q", "origin", "feature")
	f.git("checkout", "-q", "main")
	f.decideAs("D7k2mx", "main's", "the-ipad-key", "")
	f.commit("main's D7k2mx")
	f.git("push", "-q", "origin", "main")
	f.git("checkout", "-q", "feature")
	edit := `{"cwd":"` + f.root + `","tool_name":"Edit","tool_input":{"file_path":"` + logFile + `"}}`

	out, err := f.gitMay("merge", "-q", "--no-edit", "origin/main")

	refused := ".ledger/record.jsonl:2: D7k2mx is the id of line 3 too, which the default branch holds: two entries have one id; mend the log by hand: " +
		"give the entry the default branch doesn't hold an id the log doesn't hold, its kind's letter, a digit from 2 to 9, then four of 23456789abcdefghjkmnpqrstuvwxyz, " +
		"and change its branch's mentions of it in the log and the pages to match, leaving each session file's lines as they are\n"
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

// TestANoteOnAPushedBranchIsHeldWithNoClash notes an id main made, on a
// branch pushed to its own remote branch, then rewrites the note: with no
// two entries having one id, no line is free to change, so the commit and
// the check refuse it, and the remote keeps the note as written.
func TestANoteOnAPushedBranchIsHeldWithNoClash(t *testing.T) {
	t.Parallel()
	f := newFlow(t)
	id := f.decide("first", "the-ipad-key", "")
	f.commit("first")
	f.git("push", "-q", "origin", "main")
	f.git("checkout", "-q", "-b", "f1")
	note := `{"type":"note","by":"Claude","said":{"day":"2026-12-01","heading":"the-ipad-key"},"id":"` + id + `","text":"Sam says refunds pro-rate."}`
	if code, stdout, stderr := f.ledger(note, "add"); code != 0 {
		t.Fatalf("ledger add of a note on %s = %d, stdout %q, stderr %q", id, code, stdout, stderr)
	}
	f.commit("the note")
	f.git("push", "-q", "-u", "origin", "f1")
	write(t, filepath.Join(f.root, logFile), strings.Replace(f.read(logFile), "refunds pro-rate", "refunds never pro-rate", 1))
	f.git("add", logFile)

	out, err := f.gitMay("commit", "-q", "-m", "rewrite the note")

	refused := ".ledger/record.jsonl:2: changes what HEAD holds: the log is only ever added to, at its end; put HEAD's text back"
	if err == nil || !strings.Contains(out, refused) {
		t.Errorf("git commit rewriting the pushed note = %v, %q; want the pre-commit check to refuse it, %q", err, out, refused)
	}
	if code, stdout, _ := f.ledger("", "check"); code != 1 || !strings.Contains(stdout, refused) {
		t.Errorf("ledger check of the rewritten note = %d, stdout %q; want 1 and %q", code, stdout, refused)
	}
	if out, err := f.gitMay("push", "-q", "origin", "f1"); err != nil {
		t.Fatalf("git push of f1 = %v, %q", err, out)
	}
	if got := f.git("-C", f.remote, "show", "f1:"+logFile); !strings.Contains(got, "Sam says refunds pro-rate.") {
		t.Errorf("origin's f1 holds the log %q; want the note as written", got)
	}
}

// TestAMergingPullOnMainIsMendedByRenamingTheLocalLine has local main make
// D7k2mx while the remote's main makes it by another line, then pulls with
// no rebase: the refusal names main's own, unpushed line, and renaming it
// mends the merge, which then pushes.
func TestAMergingPullOnMainIsMendedByRenamingTheLocalLine(t *testing.T) {
	t.Parallel()
	f := plainAndPushed(t)
	f.git("checkout", "-q", "-b", "other")
	f.decideAs("D7k2mx", "theirs", "the-ipad-key", "")
	f.commit("theirs")
	f.git("push", "-q", "origin", "other:main")
	f.git("checkout", "-q", "main")
	f.git("branch", "-q", "-D", "other")
	f.decideAs("D7k2mx", "mine", "the-ipad-key", "")
	f.commit("mine")

	out, err := f.gitMay("pull", "-q", "--no-rebase", "--no-edit", "origin", "main")

	refused := ".ledger/record.jsonl:2: D7k2mx is the id of line 3 too, which the default branch holds"
	if err == nil || !strings.Contains(out, refused) {
		t.Fatalf("git pull of a main making D7k2mx by another line = %v, %q; want the pre-merge-commit check to refuse it, %q", err, out, refused)
	}
	var mended strings.Builder
	for line := range strings.Lines(f.read(logFile)) {
		if strings.Contains(line, `"title":"mine"`) {
			line = strings.Replace(line, `"id":"D7k2mx"`, `"id":"D9mnpq"`, 1)
		}
		mended.WriteString(line)
	}
	write(t, filepath.Join(f.root, logFile), mended.String())
	f.git("add", logFile)
	if out, err := f.gitMay("commit", "-q", "--no-edit"); err != nil {
		t.Fatalf("git commit of the pull, main's line renamed = %v, %q; want the pre-commit check to pass", err, out)
	}
	if out, err := f.gitMay("push", "-q", "origin", "main"); err != nil {
		t.Errorf("git push of the mended main = %v, %q; want the pre-push check to pass", err, out)
	}
}

// TestAMendOnMainCantTakeOutAnotherLineOfMains merges into main a branch
// whose entry takes the id of main's own, unpushed: the mend may change the
// branch's entry alone, so an older line of main's taken out with it is
// refused, pushed history or none.
func TestAMendOnMainCantTakeOutAnotherLineOfMains(t *testing.T) {
	t.Parallel()
	for _, pushed := range []bool{true, false} {
		t.Run(map[bool]string{true: "D1 pushed", false: "nothing pushed"}[pushed], func(t *testing.T) {
			t.Parallel()
			f := newFlow(t)
			f.decide("first", "the-ipad-key", "")
			f.commit("D1")
			if pushed {
				f.git("push", "-q", "origin", "main")
			}
			f.git("checkout", "-q", "-b", "feature")
			f.decideAs("D7k2mx", "the branch's", "the-ipad-key", "")
			f.commit("the branch's D7k2mx")
			f.git("checkout", "-q", "main")
			older := f.decide("older", "the-ipad-key", "")
			f.decideAs("D7k2mx", "main's", "the-ipad-key", "")
			f.commit("main's")
			if _, err := f.gitMay("merge", "-q", "--no-edit", "feature"); err == nil {
				t.Fatal("git merge of the branch whose entry takes main's id passed; want the clash refused")
			}
			mended := strings.Replace(f.read(logFile), `"id":"D7k2mx","date":"2026-12-11","by":"p4tq8n","said":{"day":"2026-12-01","person":"p4tq8n","heading":"the-ipad-key"},"area":"a","title":"the branch's"`,
				`"id":"D9mnpq","date":"2026-12-11","by":"p4tq8n","said":{"day":"2026-12-01","person":"p4tq8n","heading":"the-ipad-key"},"area":"a","title":"the branch's"`, 1)
			var dropped strings.Builder
			for line := range strings.Lines(mended) {
				if !strings.Contains(line, `"id":"`+older+`"`) {
					dropped.WriteString(line)
				}
			}
			write(t, filepath.Join(f.root, logFile), dropped.String())
			f.git("add", logFile)

			out, err := f.gitMay("commit", "-q", "--no-edit")

			if err == nil || !strings.Contains(out, "changes what HEAD holds") {
				t.Errorf("git commit of a mend taking out main's %s too = %v, %q; want the pre-commit check to refuse it", older, err, out)
			}
			write(t, filepath.Join(f.root, logFile), mended)
			f.git("add", logFile)
			if out, err := f.gitMay("commit", "-q", "--no-edit"); err != nil {
				t.Fatalf("git commit of the mend alone = %v, %q; want the pre-commit check to pass", err, out)
			}
			if out, err := f.gitMay("push", "-q", "origin", "main"); err != nil || !strings.Contains(f.pushedLog(), `"id":"`+older+`"`) {
				t.Errorf("git push of the mended main = %v, %q; want it through, the remote holding %s", err, out, older)
			}
		})
	}
}
