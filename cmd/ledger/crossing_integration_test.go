//go:build integration

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// danaID is Dana's id, and leeSamAndDana lists Lee, Sam and Dana as the
// people of a trio.
const (
	danaID        = "p3t6h5"
	leeSamAndDana = "people = [\n  { id = \"" + lee + "\", name = \"Lee\" },\n\n  { id = \"" + samID + "\", name = \"Sam\" },\n\n" +
		"  { id = \"" + danaID + "\", name = \"Dana\" },\n\n]\n"
)

// crossingRefused is what the hooks say of a merge where both sides changed
// access and no rotate has run in it.
const crossingRefused = "both sides of this merge changed the access files in .ledger/access since they parted"

// trio is a pair whose people are Lee, Sam and Dana, Sam given access, and
// Dana with a keys folder and a key of her own, given access only where a
// test says.
type trio struct {
	*pair
	dana    string // the folder XDG_CONFIG_HOME names for Dana, holding ledger/keys
	danaKey string // Dana's public key, as ledger key new printed it
}

func newTrio(t *testing.T) *trio {
	t.Helper()
	tr := &trio{pair: newPair(t), dana: t.TempDir()}
	write(t, filepath.Join(tr.root, filepath.FromSlash(peopleFile)), leeSamAndDana)
	tr.asDana(func() { tr.danaKey = strings.Split(tr.mustLedger("key", "new", "dana"), "\n")[2] })
	tr.mustLedger("access", "add", "Sam", tr.samKey)
	tr.commit("Sam given access, and Dana one of the people")
	tr.git("push", "-q", "origin", "main")
	return tr
}

// asDana runs do on Dana's machine: with Dana's keys folder.
func (tr *trio) asDana(do func()) {
	tr.t.Helper()
	tr.setenv("XDG_CONFIG_HOME", tr.dana)
	defer tr.setenv("XDG_CONFIG_HOME", tr.lee)
	do()
}

// giveDana gives Dana's key access, commits it and pushes it.
func (tr *trio) giveDana() {
	tr.t.Helper()
	tr.mustLedger("access", "add", "Dana", tr.danaKey)
	tr.commit("Dana given access")
	tr.git("push", "-q", "origin", "main")
}

// danasClone is Dana's clone of what Lee pushed, made on Dana's machine,
// with Ledger's hooks.
func (tr *trio) danasClone() string {
	tr.t.Helper()
	clone := filepath.Join(tr.t.TempDir(), "dana")
	tr.asDana(func() { tr.gitAt(tr.root, "clone", "-q", "-b", "main", tr.remote, clone) })
	tr.setUp(clone)
	return clone
}

// mergeRefused commits the merge under way, settled, and fails the test
// unless the hooks refuse it for access changed on both sides.
func (tr *trio) mergeRefused() {
	tr.t.Helper()
	out, err := tr.gitMay("commit", "-q", "--no-edit")
	if err == nil || !strings.Contains(out, crossingRefused) || !strings.Contains(out, "run ledger access rotate") {
		tr.t.Fatalf("git commit of a merge where both sides changed access, no rotate run = %v, %q; want the hooks to refuse it, saying to run ledger access rotate", err, out)
	}
}

// rotateAndCommit runs ledger access rotate in the merge under way, then
// commits the merge, failing the test where the hooks refuse it. It gives
// the project key the rotate made.
func (tr *trio) rotateAndCommit() string {
	tr.t.Helper()
	key := newestKey(tr.t, tr.mustLedger("access", "rotate"))
	if out, err := tr.gitMay("commit", "-q", "--no-edit"); err != nil {
		tr.t.Fatalf("git commit of the merge once rotated = %v, %q; want it through", err, out)
	}
	return key
}

// recordAfter adds a line after the merge on main, commits it and pushes
// main and branch, and gives the line's title.
func (tr *trio) recordAfter(branch string) string {
	tr.t.Helper()
	tr.decide("after the merge", "the-ipad-key", "")
	tr.commit("after the merge")
	tr.git("push", "-q", "origin", "main", branch)
	return "after the merge"
}

// cantOpen fails the test unless the clone, on the machine as runs it,
// with every branch fetched and main pulled, holds the line recorded after
// the merge sealed with key, which no file of its person's locks.
func (tr *trio) cantOpen(clone string, as func(func()), key string) {
	tr.t.Helper()
	as(func() {
		tr.gitAt(clone, "fetch", "-q", "origin")
		tr.gitAt(clone, "merge", "-q", "--ff-only", "origin/main")
	})
	if last := lastLine(read(tr.t, filepath.Join(clone, logFile))); !strings.HasPrefix(last, "L1:"+key+":") {
		tr.t.Errorf("the clone, every branch fetched, reads the line recorded after the merge as %q, want it sealed with %s", last, key)
	}
}

// opensAll fails the test unless the clone, pulled on the machine as do
// runs it, reads every line of the log plain, each of titles among them.
func (tr *trio) opensAll(clone string, as func(func()), titles ...string) {
	tr.t.Helper()
	as(func() { tr.gitAt(clone, "pull", "-q", "--ff-only") })
	log := read(tr.t, filepath.Join(clone, logFile))
	if strings.Contains(log, "L1:") {
		tr.t.Errorf("the clone reads the log as %q, want every line plain", log)
	}
	for _, title := range titles {
		if !strings.Contains(log, `"title":"`+title+`"`) {
			tr.t.Errorf("the clone reads the log as %q, want it to hold %q", log, title)
		}
	}
}

// Run 1: encryption is off when Dana leaves on a branch, and turned on on
// main, locking the ring for her kept file. The merge, settled by taking
// her file out, is refused until a rotate, so she opens nothing recorded
// after (D3vqfn).
func TestEncryptionTurnedOnCrossingALeaveMergesOnlyOnceRotated(t *testing.T) {
	t.Parallel()
	tr := newTrio(t)
	tr.giveDana()
	dana, sam := tr.danasClone(), tr.samsClone()
	tr.turnEncryptionOff()
	tr.commit("encryption off")
	tr.git("checkout", "-q", "-b", "leave")
	tr.mustLedger("leave", "Dana")
	tr.commit("Dana leaves")
	tr.git("checkout", "-q", "main")
	tr.mustLedger("encrypt", "on")
	tr.commit("encryption on")
	tr.decide("sealed on main", "the-ipad-key", "")
	tr.commit("a line on main")

	if out, err := tr.gitMay("merge", "-q", "--no-edit", "leave"); err == nil {
		t.Fatalf("git merge of Dana leaving into encryption turned on = %q; want git to stop on her access file, deleted and changed", out)
	}
	tr.git("rm", "-q", ".ledger/access/"+danaID)
	tr.mergeRefused()
	key := tr.rotateAndCommit()

	title := tr.recordAfter("leave")
	tr.cantOpen(dana, tr.asDana, key)
	tr.opensAll(sam, tr.asSam, "sealed on main", title)
}

// Run 2: Dana leaves on main while a branch rotates. The merge, settled by
// keeping main's access files, is refused until a rotate, so she opens
// nothing recorded after, and Sam opens what each side sealed.
func TestALeaveCrossingARotateMergesOnlyOnceRotatedAgain(t *testing.T) {
	t.Parallel()
	tr := newTrio(t)
	tr.giveDana()
	dana, sam := tr.danasClone(), tr.samsClone()
	tr.git("checkout", "-q", "-b", "rotate")
	tr.mustLedger("access", "rotate")
	tr.commit("rotated")
	tr.decide("sealed on the branch", "the-ipad-key", "")
	tr.commit("a line on the branch")
	tr.git("checkout", "-q", "main")
	tr.mustLedger("leave", "Dana")
	tr.commit("Dana leaves")
	tr.decide("sealed on main", "the-ipad-key", "")
	tr.commit("a line on main")

	if out, err := tr.gitMay("merge", "-q", "--no-edit", "rotate"); err == nil {
		t.Fatalf("git merge of a rotate into Dana leaving = %q; want git to stop on the access files", out)
	}
	tr.git("checkout", "--ours", "--", ".ledger/access/"+lee, ".ledger/access/"+samID)
	tr.git("rm", "-q", ".ledger/access/"+danaID)
	tr.git("add", ".ledger/access")
	tr.mergeRefused()
	key := tr.rotateAndCommit()

	title := tr.recordAfter("rotate")
	tr.cantOpen(dana, tr.asDana, key)
	tr.opensAll(sam, tr.asSam, "sealed on the branch", "sealed on main", title)
}

// t8: as run 2, the rotate run straight on the merge git stopped in
// conflict, which it settles itself, reading each side from git.
func TestARotateInAMergeInConflictSettlesTheAccessFilesFromBothSides(t *testing.T) {
	t.Parallel()
	tr := newTrio(t)
	tr.giveDana()
	dana, sam := tr.danasClone(), tr.samsClone()
	tr.git("checkout", "-q", "-b", "rot")
	tr.mustLedger("access", "rotate")
	tr.commit("rotated")
	tr.decide("sealed on the branch", "the-ipad-key", "")
	tr.commit("a line on the branch")
	tr.git("checkout", "-q", "main")
	tr.mustLedger("leave", "Dana")
	tr.commit("Dana leaves")

	if out, err := tr.gitMay("merge", "-q", "--no-edit", "rot"); err == nil {
		t.Fatalf("git merge of a rotate into Dana leaving = %q; want git to stop on the access files", out)
	}
	conflicted := "ledger: the merge under way left .ledger/access/" + danaID + ", .ledger/access/" + lee + ", .ledger/access/" + samID + " in conflict, as both sides changed who holds access\n" +
		"fix: run ledger access rotate, which writes every access file afresh from both sides of the merge, then run the command again\n"
	if code, _, stderr := tr.ledger("", "access", "list"); code != 1 || stderr != conflicted {
		t.Errorf("ledger access list in the merge in conflict = %d, stderr %q; want 1, %q", code, stderr, conflicted)
	}
	checked := "the index has unmerged entries, a conflict in .ledger/access/" + danaID + ", .ledger/access/" + lee + ", .ledger/access/" + samID +
		": run ledger access rotate, which writes every access file afresh from both sides of the merge, then commit the merge\n"
	if code, stdout, _ := tr.ledger("", "check"); code != 1 || stdout != checked {
		t.Errorf("ledger check in the merge in conflict = %d, stdout %q; want 1, %q", code, stdout, checked)
	}
	stdout := tr.mustLedger("access", "rotate")
	key := newestKey(t, stdout)
	want := "removed .ledger/access/" + danaID + ", Dana's access file\n" +
		"made the project key " + key + ", and locked it, with both sides' rings, for Lee, Sam\nstaged .ledger/access/\n" +
		"next: commit the merge, and push\n" +
		"new lines seal with " + key + " here at once, and on other machines once it reaches the default branch\n"
	if stdout != want {
		t.Errorf("ledger access rotate in the merge = %q, want %q", stdout, want)
	}
	if unmerged := tr.git("ls-files", "--unmerged"); unmerged != "" {
		t.Errorf("git ls-files --unmerged once rotated = %q, want the access files settled", unmerged)
	}
	if out, err := tr.gitMay("commit", "-q", "--no-edit"); err != nil {
		t.Fatalf("git commit of the merge once rotated = %v, %q; want it through", err, out)
	}
	if out, err := tr.gitMay("push", "-q", "origin", "main"); err != nil {
		t.Fatalf("git push of the merge once rotated = %v, %q; want pre-push to pass it", err, out)
	}

	title := tr.recordAfter("rot")
	tr.cantOpen(dana, tr.asDana, key)
	tr.opensAll(sam, tr.asSam, "sealed on the branch", title)
}

// Sam's access is taken away on main, as for a lost key, while a branch
// rotates, locking the ring for Sam's key still. The rotate in the merge
// keeps Sam's access taken, though Sam stays one of the people, so his key
// opens nothing recorded after.
func TestAccessTakenAwayCrossingARotateStaysTakenOnceRotatedInTheMerge(t *testing.T) {
	t.Parallel()
	tr := newTrio(t)
	tr.giveDana()
	sam := tr.samsClone()
	tr.git("checkout", "-q", "-b", "rotate")
	tr.mustLedger("access", "rotate")
	tr.commit("rotated")
	tr.git("checkout", "-q", "main")
	tr.mustLedger("access", "remove", "Sam")
	tr.commit("Sam's lost key taken away")

	if out, err := tr.gitMay("merge", "-q", "--no-edit", "rotate"); err == nil {
		t.Fatalf("git merge of a rotate into Sam's access taken away = %q; want git to stop on the access files", out)
	}
	key := tr.rotateAndCommit()
	if _, err := tr.gitMay("cat-file", "-e", "HEAD:.ledger/access/"+samID); err == nil {
		t.Errorf("the merge, rotated, holds Sam's access file; want it taken out, as main took it away")
	}

	tr.recordAfter("rotate")
	tr.cantOpen(sam, tr.asSam, key)
}

// A merge keeping the record plain, both sides having changed access,
// passes: no ring locks anything for a rotate to change (D3vqfn).
func TestAPlainMergeWhereBothSidesChangedAccessPasses(t *testing.T) {
	t.Parallel()
	tr := newTrio(t)
	tr.giveDana()
	tr.turnEncryptionOff()
	tr.commit("encryption off")
	tr.git("checkout", "-q", "-b", "leave")
	tr.mustLedger("leave", "Dana")
	tr.commit("Dana leaves")
	tr.git("checkout", "-q", "main")
	tr.mustLedger("leave", "Sam")
	tr.commit("Sam leaves")

	if out, err := tr.gitMay("merge", "-q", "--no-edit", "leave"); err != nil {
		t.Errorf("git merge of two leavings on a plain record = %v, %q; want it through", err, out)
	}
}

// A branch turning encryption off, merged into a rotate, leaves the access
// files in conflict in a merge kept plain, where a rotate is refused: the
// check says to settle them by hand, and, so settled, the merge commits.
func TestAccessFilesInConflictInAPlainMergeAreSettledByHand(t *testing.T) {
	t.Parallel()
	tr := newTrio(t)
	tr.git("checkout", "-q", "-b", "plain")
	tr.turnEncryptionOff()
	tr.commit("encryption off")
	tr.git("checkout", "-q", "main")
	tr.mustLedger("access", "rotate")
	tr.commit("rotated")
	if _, err := tr.gitMay("merge", "-q", "--no-edit", "plain"); err == nil {
		t.Fatal("git merge of encryption off into a rotate went through; want it stopped on the access files in conflict")
	}

	code, stdout, _ := tr.ledger("", "check")

	conflict := "the index has unmerged entries, a conflict in .ledger/access/" + lee + ", .ledger/access/" + samID + ": " +
		"settle each by hand, as the record is kept plain: where a side took the file out, as for someone who has left, take it out with git rm; " +
		"otherwise keep the side holding the person's public key now, with git checkout --ours or --theirs, and git add it, then commit the merge\n"
	if code != 1 || stdout != conflict {
		t.Errorf("ledger check of the plain merge, access files in conflict = %d, %q; want %q", code, stdout, conflict)
	}
	tr.git("checkout", "--theirs", ".ledger/access")
	tr.git("add", ".ledger/access")
	if out, err := tr.gitMay("commit", "-q", "--no-edit"); err != nil {
		t.Errorf("git commit of the plain merge, settled by hand = %v, %q; want it through", err, out)
	}
}

// F3xyxk: Dana is given access on one branch while main rotates. The
// merge git makes is refused by pre-merge-commit until a rotate, so Dana's
// ring holds main's key, and she opens what each side sealed.
func TestAGrantCrossingARotateMergesOnlyOnceRotatedSoTheRingHoldsBothKeys(t *testing.T) {
	t.Parallel()
	tr := newTrio(t)
	dana := tr.danasClone()
	tr.git("checkout", "-q", "-b", "grant")
	tr.mustLedger("access", "add", "Dana", tr.danaKey)
	tr.commit("Dana given access")
	tr.decide("sealed on the branch", "the-ipad-key", "")
	tr.commit("a line on the branch")
	tr.git("checkout", "-q", "main")
	tr.mustLedger("access", "rotate")
	tr.commit("rotated")
	tr.decide("sealed on main", "the-ipad-key", "")
	tr.commit("a line on main")

	out, err := tr.gitMay("merge", "-q", "--no-edit", "grant")
	if err == nil || !strings.Contains(out, crossingRefused) {
		t.Fatalf("git merge of a grant into a rotate = %v, %q; want pre-merge-commit to refuse it", err, out)
	}
	tr.rotateAndCommit()

	title := tr.recordAfter("grant")
	tr.opensAll(dana, tr.asDana, "sealed on the branch", "sealed on main", title)
}

// A merge commit made past the hooks, both sides having changed access
// and no rotate run in it, is refused by pre-push, judged against its
// parents.
func TestPrePushRefusesAMergeCommitWhoseSidesBothChangedAccessUnrotated(t *testing.T) {
	t.Parallel()
	tr := newTrio(t)
	tr.git("checkout", "-q", "-b", "grant")
	tr.mustLedger("access", "add", "Dana", tr.danaKey)
	tr.commit("Dana given access")
	tr.git("checkout", "-q", "main")
	tr.mustLedger("access", "rotate")
	tr.commit("rotated")
	tr.git("merge", "-q", "--no-verify", "--no-edit", "grant")

	out, err := tr.gitMay("push", "-q", "origin", "main")
	if err == nil || !strings.Contains(out, crossingRefused) || !strings.Contains(out, "git reset --keep 'HEAD^'") {
		t.Errorf("git push of a merge commit whose sides both changed access, unrotated = %v, %q; want pre-push to refuse it, saying to undo and merge again", err, out)
	}
	if code, stdout, _ := tr.ledger("", "check", "--commit", "HEAD"); code != 1 || !strings.Contains(stdout, crossingRefused) {
		t.Errorf("ledger check --commit HEAD of that merge = %d, %q; want it refused", code, stdout)
	}
}

// A merge where only one side changed access passes, as before (D3vqfn).
func TestAMergeWhereOneSideChangedAccessPasses(t *testing.T) {
	t.Parallel()
	tr := newTrio(t)
	tr.git("checkout", "-q", "-b", "grant")
	tr.mustLedger("access", "add", "Dana", tr.danaKey)
	tr.commit("Dana given access")
	tr.git("checkout", "-q", "main")
	tr.decide("sealed on main", "the-ipad-key", "")
	tr.commit("a line on main")

	if out, err := tr.gitMay("merge", "-q", "--no-edit", "grant"); err != nil {
		t.Errorf("git merge of a grant into main, which changed no access = %v, %q; want it through", err, out)
	}
}

// mergesUnrotated pulls main into clone, on m, with a merge, and fails the
// test unless the hooks let the merge through, with no rotate, and then
// the push of it: a request holds no ring, so carries no key to anyone.
func mergesUnrotated(t *testing.T, m *machine, clone string) {
	t.Helper()
	if out, stderr, err := m.gitMayAt(clone, "pull", "-q", "--no-rebase", "--no-edit", "origin", "main"); err != nil {
		t.Fatalf("git pull, merging main into %s = %v, %q, %q; want the merge through with no rotate", clone, err, out, stderr)
	}
	if parents := strings.Fields(m.gitAt(clone, "rev-list", "--parents", "-n", "1", "HEAD")); len(parents) != 3 {
		t.Fatalf("HEAD after git pull is %q, want a merge commit", parents)
	}
	if out, stderr, err := m.gitMayAt(clone, "push", "-q", "origin", "main"); err != nil {
		t.Errorf("git push of the merge = %v, %q, %q; want the pre-push check to pass", err, out, stderr)
	}
}

// Kim and Sam join an encrypted record on two machines at once. Sam, who
// has no access and so can't rotate, pulls Kim's request with a merge.
func TestTwoJoinsOnTwoBranchesOfAnEncryptedRecordMergeWithNoRotate(t *testing.T) {
	t.Parallel()
	f := encryptedAndPushed(t)
	kim, kimsClone := samsMachine(t, f)
	sam, samsClone := samsMachine(t, f)
	joinAs(t, kim, "Kim")
	pushJoin(kim, kimsClone)
	joinAs(t, sam, "Sam")
	sam.gitAt(samsClone, "commit", "-q", "-m", "Sam joins")

	mergesUnrotated(t, sam, samsClone)
}

// Lee grants Kim's request on main while Sam, on a clone made before,
// asks for access; Sam pulls the grant with a merge.
func TestAGrantOnOneSideAndAJoinOnTheOtherMergeWithNoRotate(t *testing.T) {
	t.Parallel()
	f := encryptedAndPushed(t)
	kim, kimsClone := samsMachine(t, f)
	joinAs(t, kim, "Kim")
	pushJoin(kim, kimsClone)
	sam, samsClone := samsMachine(t, f)
	joinAs(t, sam, "Sam")
	sam.gitAt(samsClone, "commit", "-q", "-m", "Sam joins")
	f.git("pull", "-q", "--ff-only", "origin", "main")
	f.mustLedger("access", "add", "Kim")
	f.commit("Kim given access")
	f.git("push", "-q", "origin", "main")

	mergesUnrotated(t, sam, samsClone)
}

// grantCrossingARotate has Dana given access on the branch grant while
// main rotates, and the two merged past the hooks, as a host's merge button
// merges them, on the branch checked out; it gives the merge commit.
func (tr *trio) grantCrossingARotate() string {
	tr.t.Helper()
	tr.git("checkout", "-q", "-b", "grant")
	tr.mustLedger("access", "add", "Dana", tr.danaKey)
	tr.commit("Dana given access")
	tr.git("checkout", "-q", "main")
	tr.mustLedger("access", "rotate")
	tr.commit("rotated")
	tr.git("merge", "-q", "--no-verify", "--no-edit", "grant")
	return strings.TrimSpace(tr.git("rev-parse", "HEAD"))
}

// An unrotated merge made past the hooks, with a commit on top, is refused
// by pre-push, which judges every merge it sends, not only its tip; the fix
// undoes the merge itself, and says how the commit after it comes back.
// Followed, it leaves the commit on top of a rotated merge, and the push
// through.
func TestPrePushRefusesAnUnrotatedMergeUnderACommitOnTop(t *testing.T) {
	t.Parallel()
	tr := newTrio(t)
	merge := tr.grantCrossingARotate()
	tr.decide("after the merge", "the-ipad-key", "")
	tr.commit("after the merge")
	tip := strings.TrimSpace(tr.git("rev-parse", "HEAD"))

	out, err := tr.gitMay("push", "-q", "origin", "main")

	undo := "undo the merge before it's pushed, keeping what isn't committed, with git reset --keep '" + merge +
		"^', which takes the commits after it, up to " + tip + ", off the branch too; then merge again, run ledger access rotate in the merge, and commit it; " +
		"then put the commits after it back with git cherry-pick " + merge + ".." + tip
	if err == nil || !strings.Contains(out, crossingRefused) || !strings.Contains(out, undo) {
		t.Errorf("git push of an unrotated merge with a commit on top = %v, %q; want pre-push to refuse it, saying %q", err, out, undo)
	}
	if code, stdout, _ := tr.ledger("", "check", "--commit", merge); code != 1 || !strings.Contains(stdout, undo) {
		t.Errorf("ledger check --commit of that merge, HEAD^ = %d, %q; want it refused, saying %q", code, stdout, undo)
	}

	tr.git("reset", "-q", "--keep", merge+"^")
	if _, err := tr.gitMay("merge", "-q", "--no-edit", "grant"); err == nil {
		t.Fatal("git merge again of the grant into the rotate went through; want it refused until a rotate")
	}
	tr.rotateAndCommit()
	tr.git("cherry-pick", merge+".."+tip)
	if out, err := tr.gitMay("push", "-q", "origin", "main"); err != nil {
		t.Errorf("git push after the fix = %v, %q; want it through", err, out)
	}
	if log := tr.git("log", "-1", "--format=%s"); log != "after the merge\n" {
		t.Errorf("the last commit after the fix is %q, want the commit on top picked back", log)
	}
}

// A merge with no rotate that a remote holds already, as one pushed past
// the hooks, is published: a push of it to another remote, as a fork,
// passes.
func TestPrePushPassesAnUnrotatedMergeAnotherRemoteHolds(t *testing.T) {
	t.Parallel()
	tr := newTrio(t)
	tr.grantCrossingARotate()
	tr.git("push", "-q", "--no-verify", "origin", "main")
	fork := filepath.Join(t.TempDir(), "fork.git")
	tr.git("init", "-q", "--bare", fork)
	tr.git("remote", "add", "fork", fork)

	if out, err := tr.gitMay("push", "-q", "fork", "main"); err != nil {
		t.Errorf("git push to a fork of a merge origin holds = %v, %q; want it through", err, out)
	}
}

// A merge naming three commits, one of which holds HEAD, makes a commit of
// two parents, as git drops HEAD from them: its sides are the two left,
// which both changed access, so it is refused for no rotate, never for
// joining three, as the check of its commit says too.
func TestAMergeOfCommitsOneHoldingHEADIsJudgedByTheParentsItWillHave(t *testing.T) {
	t.Parallel()
	tr := newTrio(t)
	tr.git("checkout", "-q", "-b", "grant")
	tr.mustLedger("access", "add", "Dana", tr.danaKey)
	tr.commit("Dana given access")
	tr.git("checkout", "-q", "-b", "rotated", "main")
	tr.mustLedger("access", "rotate")
	tr.commit("rotated")
	tr.git("checkout", "-q", "main")

	out, err := tr.gitMay("merge", "-q", "--no-edit", "grant", "rotated")
	if err == nil || !strings.Contains(out, crossingRefused) || strings.Contains(out, "joins 3 commits") {
		t.Fatalf("git merge of a grant and a rotate, both ahead of HEAD = %v, %q; want it refused for no rotate, as a merge of two", err, out)
	}
	tr.git("merge", "--abort")
	tr.git("merge", "-q", "--no-verify", "--no-edit", "grant", "rotated")
	if parents := strings.Fields(tr.git("rev-list", "--parents", "-n", "1", "HEAD")); len(parents) != 3 {
		t.Fatalf("HEAD after the merge is %q, want a merge of two parents", parents)
	}
	if code, stdout, _ := tr.ledger("", "check", "--commit", "HEAD"); code != 1 || !strings.Contains(stdout, crossingRefused) {
		t.Errorf("ledger check --commit HEAD of that merge = %d, %q; want it refused for no rotate", code, stdout)
	}
}

// Pre-push of a branch not checked out, whose last commit is an unrotated
// merge, says to check it out, and names the merge, not HEAD^.
func TestPrePushOfAnotherBranchNamesItAndTheMergeInTheFix(t *testing.T) {
	t.Parallel()
	tr := newTrio(t)
	merge := tr.grantCrossingARotate()
	tr.git("branch", "-q", "m")
	tr.git("reset", "-q", "--hard", "HEAD^")

	out, err := tr.gitMay("push", "-q", "origin", "m")

	undo := "check out m; then undo the merge before it's pushed, keeping what isn't committed, with git reset --keep '" + merge +
		"^'; then merge again, run ledger access rotate in the merge, and commit it"
	if err == nil || !strings.Contains(out, crossingRefused) || !strings.Contains(out, undo) {
		t.Errorf("git push of m, an unrotated merge, from main = %v, %q; want pre-push to refuse it, saying %q", err, out, undo)
	}
}

// A merge of more than one branch at once, as git's octopus merge makes, is
// refused by pre-merge-commit whatever it holds, as Ledger's check follows
// a merge's two sides, never more; merged one at a time, they pass.
func TestAMergeOfMoreThanOneBranchAtOnceIsRefusedByTheHooks(t *testing.T) {
	t.Parallel()
	f := newFlow(t)
	f.decide("Keys at start", "the-ipad-key", "")
	f.commit("the record")
	for _, branch := range []string{"two", "three"} {
		f.git("checkout", "-q", "-b", branch, "main")
		write(t, filepath.Join(f.root, branch+".md"), "# "+branch+"\n")
		f.commit("the " + branch + " page")
	}
	f.git("checkout", "-q", "main")
	write(t, filepath.Join(f.root, "README.md"), "# Shop\n")
	f.commit("a readme")
	const refused = "this merge joins 3 commits, and Ledger's check follows a merge's two sides, never more, so a line only another side holds " +
		"could change unseen; undo it with git merge --abort, then merge one branch at a time"

	out, err := f.gitMay("merge", "-q", "--no-edit", "two", "three")

	if err == nil || !strings.Contains(out, refused) {
		t.Fatalf("git merge of two branches at once = %v, %q; want pre-merge-commit to refuse it, saying %q", err, out, refused)
	}
	f.git("merge", "--abort")
	f.git("merge", "-q", "--no-edit", "two")
	f.git("merge", "-q", "--no-edit", "three")
}

// A merge of three commits, one of them a grant, crossing a rotate on
// main, is refused by pre-merge-commit, and by pre-push where it was made
// past the hooks: a rotate locks two sides' rings, so they merge one at a
// time.
func TestAMergeOfThreeCommitsOneChangingAccessIsRefused(t *testing.T) {
	t.Parallel()
	tr := newTrio(t)
	tr.git("checkout", "-q", "-b", "grant")
	tr.mustLedger("access", "add", "Dana", tr.danaKey)
	tr.commit("Dana given access")
	tr.git("checkout", "-q", "-b", "other", "main")
	write(t, filepath.Join(tr.root, "README.md"), "# Shop\n")
	tr.commit("a readme")
	tr.git("checkout", "-q", "main")
	tr.mustLedger("access", "rotate")
	tr.commit("rotated")
	const joins = "this merge joins 3 commits, and a rotate locks the rings of a merge's two sides, never more"

	out, err := tr.gitMay("merge", "-q", "--no-edit", "grant", "other")
	if err == nil || !strings.Contains(out, joins) || !strings.Contains(out, "undo it with git merge --abort, then merge one branch at a time") {
		t.Fatalf("git merge of a grant and a readme into a rotate = %v, %q; want pre-merge-commit to refuse it, saying to merge one at a time", err, out)
	}
	tr.git("merge", "--abort")
	tr.git("merge", "-q", "--no-verify", "--no-edit", "grant", "other")
	if out, err := tr.gitMay("push", "-q", "origin", "main"); err == nil || !strings.Contains(out, joins) || !strings.Contains(out, "git reset --keep 'HEAD^'") {
		t.Errorf("git push of that merge, made past the hooks = %v, %q; want pre-push to refuse it", err, out)
	}
}

// Dana's request is turned down on main while a branch grants it: the
// grant is the only change of access files, so the merge passes with no
// rotate, and Dana has access.
func TestARequestTurnedDownOnOneSideAndGrantedOnTheOtherEndsWithAccess(t *testing.T) {
	t.Parallel()
	tr := newTrio(t)
	request := ".ledger/access/" + danaID + ".request"
	write(t, filepath.Join(tr.root, filepath.FromSlash(request)), "recipient: "+tr.danaKey+"\n")
	tr.commit("Dana asks")
	tr.git("push", "-q", "origin", "main")
	dana := tr.danasClone()
	tr.git("checkout", "-q", "-b", "grant")
	tr.mustLedger("access", "add", "Dana")
	tr.commit("Dana's request granted")
	tr.git("checkout", "-q", "main")
	tr.git("rm", "-q", request)
	tr.commit("Dana's request turned down")

	if out, err := tr.gitMay("merge", "-q", "--no-edit", "grant"); err != nil {
		t.Fatalf("git merge of a grant into the request turned down = %v, %q; want it through", err, out)
	}
	if _, err := tr.gitMay("cat-file", "-e", "HEAD:.ledger/access/"+danaID); err != nil {
		t.Errorf("the merge holds no access file for Dana; want her granted")
	}

	title := tr.recordAfter("grant")
	tr.opensAll(dana, tr.asDana, title)
}
