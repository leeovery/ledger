//go:build integration

package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// withDaliasEntry is a flow listing Lee and Dalia, with a decision by Dalia,
// said in her session file, daliasFile, committed and pushed. It gives the
// decision's id.
func withDaliasEntry(t *testing.T) (*flow, string) {
	t.Helper()
	f := newFlow(t)
	write(t, filepath.Join(f.root, filepath.FromSlash(peopleFile)), leeAndDalia)
	write(t, filepath.Join(f.root, daliasFile), "# 2 Dec 2026\n\n## Pedals\n\nDalia's talk.\n")
	id := f.add(`{"type":"decision","by":"Dalia","said":{"day":"2026-12-02","person":"Dalia","heading":"pedals"},"area":"a","title":"first","text":"x"}`)
	f.commit(id)
	f.git("push", "-q", "origin", "main")
	return f, id
}

// today is the day a ledger this test runs marks someone as having left.
func today() string { return time.Now().Format(time.DateOnly) }

func TestLeaveMarksDaliaHerEntriesStillPrintHerNameAndNoNewOneNamesHer(t *testing.T) {
	t.Parallel()
	f, id := withDaliasEntry(t)

	stdout := f.mustLedger("leave", "Dalia")
	if want := "marked Dalia as having left, on " + today() + ", in .ledger/people.toml, and staged it\nnext: commit .ledger/people.toml, and push\n"; stdout != want {
		t.Errorf("ledger leave Dalia = %q, want %q", stdout, want)
	}
	if status := f.git("status", "--porcelain"); status != "M  "+peopleFile+"\n" {
		t.Errorf("git status after ledger leave Dalia = %q, want the people file staged alone", status)
	}
	f.commit("Dalia leaves")
	if out, err := f.gitMay("push", "-q", "origin", "main"); err != nil {
		t.Fatalf("git push of Dalia leaving = %v, %q; want it through", err, out)
	}

	if shown := f.mustLedger("show", id); !strings.Contains(shown, "by Dalia (left)") {
		t.Errorf("ledger show %s, Dalia having left:\n%s\nwant it by Dalia (left)", id, shown)
	}
	code, _, stderr := f.ledger(`{"type":"question","by":"Lee","said":{"day":"2026-12-01","heading":"the-ipad-key"},"area":"a","text":"Which key?","for":"Dalia"}`, "add")
	if code != 1 || !strings.HasPrefix(stderr, "ledger: new entry: for names Dalia, who left the project on "+today()) {
		t.Errorf("ledger add of a question for Dalia, who has left = %d, stderr %q; want it refused", code, stderr)
	}
	if code, stdout, stderr := f.ledger("", "check"); code != 0 {
		t.Errorf("ledger check, Dalia having left = %d, stdout %q, stderr %q; want her entries and session file to pass", code, stdout, stderr)
	}
}

func TestALineTakenOutByHandIsRefusedUntilPutBackAndMarkedLeft(t *testing.T) {
	t.Parallel()
	f, _ := withDaliasEntry(t)
	write(t, filepath.Join(f.root, filepath.FromSlash(peopleFile)), leeAlone)
	f.git("add", peopleFile)

	out, err := f.gitMay("commit", "-q", "-m", "Dalia taken out")
	const fix = "put their line back in .ledger/people.toml, as a commit before it was taken out holds it, then mark them as having left with ledger leave " + dalia
	if err == nil || !strings.Contains(out, "by names "+dalia+", whom .ledger/people.toml doesn't list, and a person's line never leaves it") ||
		!strings.Contains(out, daliasFile+": is the session file of "+dalia) || !strings.Contains(out, fix) {
		t.Fatalf("git commit of Dalia's line taken out = %v, %q; want the hooks to refuse D1 and her session file, saying %q", err, out, fix)
	}

	f.git("checkout", "HEAD", "--", peopleFile)
	f.mustLedger("leave", "Dalia")
	f.commit("Dalia leaves")
	if code, stdout, stderr := f.ledger("", "check"); code != 0 {
		t.Errorf("ledger check once Dalia's line is back and marked = %d, stdout %q, stderr %q; want it to pass", code, stdout, stderr)
	}
}

func TestSamLeavingHasTheirAccessTakenAndCantOpenWhatsWrittenAfter(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.giveSam()
	clone := p.samsClone()

	stdout := p.mustLedger("leave", "Sam")
	key := newestKey(t, stdout)
	want := "marked Sam as having left, on " + today() + ", in .ledger/people.toml, and staged it\n" +
		"removed .ledger/access/" + samID + ", Sam's access file\nmade the project key " + key + ", and locked the ring again for Lee\nstaged .ledger/access/\n" +
		"next: commit .ledger/people.toml and .ledger/access/, and push\n" +
		"new lines seal with " + key + " here at once, and on other machines once it reaches the default branch\n"
	if stdout != want {
		t.Errorf("ledger leave Sam = %q, want %q", stdout, want)
	}
	p.commit("Sam leaves")
	p.decide("second", "the-ipad-key", "")
	p.commit("D2")
	p.git("push", "-q", "origin", "main")
	p.asSam(func() { p.gitAt(clone, "pull", "-q", "--ff-only") })

	if last := lastLine(read(t, filepath.Join(clone, logFile))); !strings.HasPrefix(last, "L1:"+key+":") {
		t.Errorf("Sam's clone reads the line Lee added after Sam left as %q, want it sealed with %s", last, key)
	}
	if got := read(t, filepath.Join(clone, filepath.FromSlash(peopleFile))); !strings.Contains(got, `name = "Sam", left = `+today()) {
		t.Errorf("Sam's clone reads the people file as %q, want Sam marked as having left", got)
	}
}

func TestSamsLineTakenOutByHandRefusesTheirAccessFileUntilPutBackAndLeaveTakesIt(t *testing.T) {
	t.Parallel()
	p := newPair(t)
	p.giveSam()
	write(t, filepath.Join(p.root, filepath.FromSlash(peopleFile)), strings.Replace(leeAndSam, "  { id = \""+samID+"\", name = \"Sam\" },\n\n", "", 1))

	code, stdout, stderr := p.ledger("", "check")
	const fix = "put their line back in .ledger/people.toml, as a commit before it was taken out holds it, then mark them as having left with ledger leave " + samID
	if code == 0 || !strings.Contains(stdout+stderr, ".ledger/access/"+samID+": is an access file of "+samID) || !strings.Contains(stdout+stderr, fix) {
		t.Fatalf("ledger check with Sam's line taken out = %d, stdout %q, stderr %q; want Sam's access file refused, saying %q", code, stdout, stderr, fix)
	}
	if code, _, stderr := p.ledger("", "access", "remove", samID); code != 1 || !strings.Contains(stderr, fix) {
		t.Errorf("ledger access remove %s, Sam's line taken out = %d, stderr %q; want it refused, saying %q", samID, code, stderr, fix)
	}

	p.git("checkout", "HEAD", "--", peopleFile)
	p.mustLedger("leave", samID)
	p.commit("Sam leaves")
	if code, stdout, stderr := p.ledger("", "check"); code != 0 {
		t.Errorf("ledger check once Sam's line is back and Sam has left = %d, stdout %q, stderr %q; want it to pass", code, stdout, stderr)
	}
}
