//go:build integration

package main

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// joined is what join prints first of someone new, and the id it gave them.
var joined = regexp.MustCompile(`^added Sam to the people in \.ledger\.toml, as (p[2-9][2-9a-hjkmnp-z]{4}), and staged it\n`)

// samsMachine is Sam's own machine, with a home, a keys folder and a global
// git config of its own, and no person yet, and on it a clone of what f
// pushed, set up as f's: a git user, and Ledger's hooks. Sam works in it.
func samsMachine(t *testing.T, f *flow) (*machine, string) {
	t.Helper()
	sam := newMachine(t)
	sam.unseat()
	clone := filepath.Join(t.TempDir(), "sam")
	sam.gitAt(sam.dir, "clone", "-q", "-b", "main", f.remote, clone)
	for _, kv := range [][2]string{{"user.name", "s"}, {"user.email", "s@s"}} {
		sam.gitAt(clone, "config", kv[0], kv[1])
	}
	sam.setEntries(clone, sam.ledgerAt)
	sam.cd(clone)
	return sam, clone
}

// add adds the entry input, failing the test where add refuses it, and
// gives the id it took.
func (m *machine) add(input string) string {
	m.t.Helper()
	code, stdout, stderr := m.ledger(input, "add")
	if code != 0 {
		m.t.Fatalf("ledger add %s = %d, stdout %q, stderr %q", input, code, stdout, stderr)
	}
	return strings.TrimSpace(stdout)
}

// join joins Sam, on m, and gives the id join gave them.
func join(t *testing.T, m *machine) string {
	t.Helper()
	code, stdout, stderr := m.ledger("", "join", "--name", "Sam")
	found := joined.FindStringSubmatch(stdout)
	if code != 0 || found == nil {
		t.Fatalf("ledger join --name Sam = %d, stdout %q, stderr %q; want Sam added with a new id", code, stdout, stderr)
	}
	return found[1]
}

func TestTwoPeopleOnTwoMachinesEachJoinAndRecord(t *testing.T) {
	t.Parallel()
	lee := newFlow(t)
	lee.decide("first", "the-ipad-key", "")
	lee.commit("D1")
	lee.git("push", "-q", "origin", "main")
	sam, clone := samsMachine(t, lee)

	if code, _, stderr := sam.ledger(`{"type":"decision","by":"Claude","said":"sessions/2026-12-01.md#the-ipad-key","area":"a","title":"t","text":"x"}`, "add"); code != 1 || !strings.HasSuffix(stderr, "ledger join --name NAME\n") {
		t.Fatalf("ledger add on Sam's machine before joining = %d, stderr %q; want 1, naming ledger join", code, stderr)
	}
	_, onboarding, _ := sam.ledger("", "agent")
	if want := "# Where the record stands\nonboard first: this machine's person isn't one of the project's people, as git's config names no ledger.person; ask their name, offering Lee, or someone new"; !strings.HasPrefix(onboarding, want) {
		t.Fatalf("ledger agent on Sam's machine before joining:\n%s\nwant it opening %q", onboarding, want)
	}
	id := join(t, sam)
	if got := strings.TrimSpace(sam.gitAt(clone, "config", "--global", "--get", "ledger.person")); got != id {
		t.Errorf("Sam's global ledger.person = %q, want %s", got, id)
	}
	call := sam.add(`{"type":"decision","by":"Claude","said":"sessions/2026-12-01.md#the-ipad-key","area":"a","title":"Sam's call","text":"x"}`)
	question := sam.add(`{"type":"question","by":"Sam","said":"sessions/2026-12-01.md#the-ipad-key","area":"a","text":"Which key?"}`)
	sam.gitAt(clone, "add", "-A")
	sam.gitAt(clone, "commit", "-q", "-m", "Sam joins")
	sam.gitAt(clone, "push", "-q", "origin", "main")

	lee.git("pull", "-q", "--ff-only", "origin", "main")
	leeCall := lee.add(`{"type":"decision","by":"Claude","said":"sessions/2026-12-01.md#the-ipad-key","area":"a","title":"Lee's call","text":"x"}`)
	_, leeSees, _ := lee.ledger("", "agent")
	_, samSees, _ := sam.ledger("", "agent")
	_, shown, _ := lee.ledger("", "show", call)

	if !strings.Contains(leeSees, "at the keyboard: Lee\n") || !strings.Contains(leeSees, "Claude's calls from their sessions, not agreed: "+leeCall+"\n") ||
		!strings.Contains(leeSees, "open questions for Lee: none\n") {
		t.Errorf("Lee's summary:\n%s\nwant Lee at the keyboard, Lee's call %s alone waiting, and none of Sam's questions", leeSees, leeCall)
	}
	if !strings.Contains(samSees, "at the keyboard: Sam\n") || !strings.Contains(samSees, "Claude's calls from their sessions, not agreed: "+call+"\n") ||
		!strings.Contains(samSees, "- "+question+": Which key?\n") {
		t.Errorf("Sam's summary:\n%s\nwant Sam at the keyboard, with Sam's call %s and question %s", samSees, call, question)
	}
	if !strings.Contains(shown, "with: Sam\n") || !strings.Contains(shown, "it waits on Sam, whose session made it") {
		t.Errorf("ledger show %s on Lee's machine:\n%s\nwant it made in Sam's session, and waiting on Sam", call, shown)
	}
	if log := lee.read(logFile); !strings.Contains(log, `"by":"Claude","with":"`+id+`"`) || strings.Contains(log, `"Sam"`) {
		t.Errorf("the log reads\n%s\nwant Sam named by id alone", log)
	}
}

func TestJoiningAnEncryptedRecordAsksForAccessWhichTheSummaryNamesAndTheGrantOpens(t *testing.T) {
	t.Parallel()
	lee := encryptedAndPushed(t)
	sam, clone := samsMachine(t, lee)

	id := join(t, sam)
	sam.gitAt(clone, "add", "-A")
	sam.gitAt(clone, "commit", "-q", "-m", "Sam joins")
	sam.gitAt(clone, "push", "-q", "origin", "main")
	if request := read(t, filepath.Join(clone, ".ledger", "access", id)); !strings.HasPrefix(request, "recipient: age1pq1") || strings.Count(request, "\n") != 1 {
		t.Fatalf(".ledger/access/%s reads %q, want only Sam's public key", id, request)
	}

	lee.git("pull", "-q", "--ff-only", "origin", "main")
	_, summary, _ := lee.ledger("", "agent")
	if want := "\nSam is waiting for access: ledger access add Sam\n"; !strings.Contains(summary, want) {
		t.Fatalf("Lee's summary after the pull:\n%s\nwant it to hold %q", summary, want)
	}
	if granted := lee.mustLedger("access", "add", "Sam"); !strings.HasPrefix(granted, "locked the ring for Sam, in .ledger/access/"+id+", and staged it\n") {
		t.Errorf("ledger access add Sam = %q, want Sam's request locked", granted)
	}
	lee.commit("Sam given access")
	lee.git("push", "-q", "origin", "main")
	_, after, _ := lee.ledger("", "agent")
	if strings.Contains(after, "waiting for access") {
		t.Errorf("Lee's summary once Sam has access:\n%s\nwant no one waiting", after)
	}

	sam.gitAt(clone, "pull", "-q", "--ff-only")
	code, listed, _ := sam.ledger("", "list")
	if code != 0 || !strings.Contains(listed, "first") {
		t.Errorf("ledger list on Sam's machine once granted = %d, %q; want D1 read", code, listed)
	}
	if got, want := read(t, filepath.Join(clone, logFile)), lee.read(logFile); got != want {
		t.Errorf("Sam's log reads %q, want it plain, %q", got, want)
	}
}
