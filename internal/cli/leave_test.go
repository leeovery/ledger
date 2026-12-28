package cli_test

import (
	"encoding/json/v2"
	"path/filepath"
	"strings"
	"testing"
)

// stagePeople is how git is asked to stage the people file.
const stagePeople = "add -- :(top,literal).ledger/people.toml"

// daliaLeft is the people file newLedger writes with Dalia marked as having
// left on day.
func daliaLeft(day string) string {
	return strings.Replace(thePeople, `name = "Dalia" }`, `name = "Dalia", left = `+day+` }`, 1)
}

// markDaliaLeft marks Dalia, in l's people file, as having left on 5 Dec.
func (l *ledger) markDaliaLeft() {
	l.t.Helper()
	write(l.t, filepath.Join(l.root, filepath.FromSlash(peopleFile)), daliaLeft("2026-12-05"))
}

func TestLeaveMarksTheirLineAndSaysWhatIsLeftToCommit(t *testing.T) {
	l := newLedger(t)
	l.git.Stdout(stagePeople, "")

	code, stdout, stderr := l.run(t.Context(), "", "leave", "Dalia")

	want := "marked Dalia as having left, on 2026-12-11, in .ledger/people.toml, and staged it\nnext: commit .ledger/people.toml, and push\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("ledger leave Dalia = %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, want)
	}
	if got, want := read(t, l.root, peopleFile), "people = [\n"+
		"  { id = \""+lee+"\", name = \"Lee\" },\n\n"+
		"  { id = \""+dalia+"\", name = \"Dalia\", left = 2026-12-11 },\n\n"+
		"]\n\ncontacts = [\n"+
		"  { id = \""+counsel+"\", name = \"counsel\" },\n\n"+
		"]\n\nservices = [\n]\n"; got != want {
		t.Errorf("people file after ledger leave Dalia = %q, want %q", got, want)
	}
}

// Encryption turned off keeps each access file cut to its public key, and
// each request; leaving takes them, so turning it on again locks nothing for
// them (D3nyz2).
func TestLeaveOfAPlainRecordTakesTheAccessFileAndRequestKept(t *testing.T) {
	l := newLedger(t)
	kept := map[string]string{".ledger/access/" + dalia: "recipient: " + publicKey(t) + "\n", ".ledger/access/" + dalia + ".request": "recipient: " + publicKey(t) + "\n"}
	for path, text := range kept {
		write(t, filepath.Join(l.root, filepath.FromSlash(path)), text)
	}
	l.git.Stdout(stagePeople, "").Stdout("add -- :(top,literal).ledger/access", "").Index(kept)

	code, stdout, stderr := l.run(t.Context(), "", "leave", "Dalia")

	want := "marked Dalia as having left, on 2026-12-11, in .ledger/people.toml, and staged it\n" +
		"removed .ledger/access/" + dalia + ", Dalia's access file, and .ledger/access/" + dalia + ".request, the request beside it, answered\n" +
		"staged .ledger/access/\n" +
		"next: commit .ledger/people.toml and .ledger/access/, and push\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("ledger leave Dalia, her files kept = %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, want)
	}
}

// The check's fix for the access file of one who has left, as a grant
// merged after they left leaves it, is ledger access remove, on a plain
// record too.
func TestAccessRemoveTakesTheKeptFilesOfOneWhoHasLeftFromAPlainRecord(t *testing.T) {
	l := newLedger(t)
	l.markDaliaLeft()
	kept := map[string]string{".ledger/access/" + dalia: "recipient: " + publicKey(t) + "\n"}
	write(t, filepath.Join(l.root, ".ledger", "access", dalia), kept[".ledger/access/"+dalia])
	l.git.Stdout("add -- :(top,literal).ledger/access", "").Index(kept)

	code, stdout, stderr := l.run(t.Context(), "", "access", "remove", "Dalia")

	want := "removed .ledger/access/" + dalia + ", Dalia's access file\nstaged .ledger/access/\nnext: commit .ledger/access/, and push\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("ledger access remove Dalia, Dalia having left = %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, want)
	}
}

func TestLeaveWithNoNameIsAUsageError(t *testing.T) {
	l := newLedger(t)

	code, stdout, stderr := l.run(t.Context(), "", "leave")

	if code != 2 || stdout != "" || !strings.HasPrefix(stderr, "ledger: accepts 1 arg(s), received 0") {
		t.Errorf("ledger leave = %d, stdout %q, stderr %q; want 2, nothing, and the usage refused", code, stdout, stderr)
	}
}

func TestLeaveRefusesThePersonAtTheKeyboard(t *testing.T) {
	l := newLedger(t)

	code, stdout, stderr := l.run(t.Context(), "", "leave", "Lee")

	want := "ledger: Lee is the person at the keyboard, and someone else marks them as having left\nfix: another of the people runs ledger leave Lee, on their own machine\n"
	if code != 1 || stdout != "" || stderr != want || read(t, l.root, peopleFile) != thePeople {
		t.Errorf("ledger leave Lee, at Lee's keyboard = %d, stdout %q, stderr %q; want 1, nothing, %q, and the people file as it was", code, stdout, stderr, want)
	}
}

func TestReadersPrintOneWhoHasLeftWithTheMarkAndJSONKeepsTheirID(t *testing.T) {
	l := newLedger(t)
	l.add(dec("by", q("Dalia")), entry("question", "by", q("Lee"), "said", said, "area", q("ipad"), "text", q("Which key?"), "for", q("Dalia")))
	l.markDaliaLeft()

	_, show, _ := l.run(t.Context(), "", "show", "D1")
	_, list, _ := l.run(t.Context(), "", "list", "--for", "Dalia")
	_, asJSON, _ := l.run(t.Context(), "", "show", "D1", "--json")
	l.git.Stdout(personRead, "global\t"+dalia+"\n")
	_, overview, _ := l.run(t.Context(), "", "overview")

	if !strings.HasPrefix(show, "D1 decision, 2026-12-11, by Dalia (left), in ipad\n") {
		t.Errorf("ledger show D1, Dalia having left:\n%s\nwant it by Dalia (left)", show)
	}
	if !strings.Contains(list, "Q1 ") || !strings.Contains(list, "for Dalia (left)") {
		t.Errorf("ledger list --for Dalia, Dalia having left:\n%s\nwant Q1, for Dalia (left)", list)
	}
	if !strings.Contains(overview, "waiting on Dalia:\nopen questions for Dalia: Q1\n") {
		t.Errorf("ledger overview at Dalia's keyboard, Dalia having left:\n%s\nwant what waits on Dalia, named as the person at the keyboard is, by their bare name", overview)
	}
	var shown struct {
		Entry struct {
			By string `json:"by"`
		} `json:"entry"`
	}
	if err := json.Unmarshal([]byte(asJSON), &shown); err != nil || shown.Entry.By != dalia {
		t.Errorf("ledger show D1 --json, Dalia having left:\n%s\nwant by her id, %s (%v)", asJSON, dalia, err)
	}
}

func TestTheSummaryListsWhatWaitsOnEachWhoHasLeftByID(t *testing.T) {
	l := newLedger(t)
	l.add(entry("question", "by", q("Lee"), "said", said, "area", q("ipad"), "text", q("Which key?"), "for", q("Dalia")))
	l.git.Stdout(personRead, "global\t"+dalia+"\n")
	write(t, filepath.Join(l.root, ".ledger", "sessions", "2026", "12", "01-"+dalia+".md"), session)
	l.add(dec("by", q("Claude"), "said", `{"day":"2026-12-01","heading":"the-ipad-key"}`, "title", q("Dalia's call")))
	l.git.Stdout(personRead, "global\t"+lee+"\n")
	l.markDaliaLeft()

	_, summary, _ := l.run(t.Context(), "", "agent")

	if want := "\nDalia has left: open questions for them: Q1; Claude's calls from their sessions, not agreed: D1; assign each question; agree, replace or withdraw each call, as ledger agent people says\n"; !strings.Contains(summary, want) {
		t.Errorf("ledger agent, Dalia having left with Q1 and D1 waiting on her:\n%s\nwant it to hold %q", summary, want)
	}
	if want := ".ledger/sessions/2026/12/01-" + dalia + ".md (Dalia, left)"; !strings.Contains(summary, want) {
		t.Errorf("ledger agent, Dalia having left:\n%s\nwant her session file named %q", summary, want)
	}
}

func TestTheSummaryListsCallsAloneOfOneWhoHasLeftWithNoQuestions(t *testing.T) {
	l := newLedger(t)
	l.git.Stdout(personRead, "global\t"+dalia+"\n")
	write(t, filepath.Join(l.root, ".ledger", "sessions", "2026", "12", "01-"+dalia+".md"), session)
	l.add(dec("by", q("Claude"), "said", `{"day":"2026-12-01","heading":"the-ipad-key"}`))
	l.git.Stdout(personRead, "global\t"+lee+"\n")
	l.markDaliaLeft()

	_, summary, _ := l.run(t.Context(), "", "agent")

	if want := "\nDalia has left: Claude's calls from their sessions, not agreed: D1; agree, replace or withdraw each call, as ledger agent people says\n"; !strings.Contains(summary, want) {
		t.Errorf("ledger agent, Dalia having left with D1 waiting on her:\n%s\nwant it to hold %q", summary, want)
	}
}

func TestTheSummarySaysNothingOfOneWhoHasLeftWithNothingWaiting(t *testing.T) {
	l := newLedger(t)
	l.markDaliaLeft()

	_, summary, _ := l.run(t.Context(), "", "agent")

	if strings.Contains(summary, "has left") {
		t.Errorf("ledger agent, Dalia having left with nothing waiting:\n%s\nwant no line for her", summary)
	}
}

// leftHere is what the summary and add say at the keyboard of Dalia, who
// has left: no fix, as her coming back is for the people still on the
// project, never her own word.
const leftHere = "Dalia has left this project, so record nothing on this machine; whether Dalia comes back is for the people still on it, one of whom takes left off their line"

func TestTheSummaryAtTheKeyboardOfOneWhoHasLeftSaysSoWithNoFix(t *testing.T) {
	l := newLedger(t)
	l.markDaliaLeft()
	l.git.Stdout(personRead, "global\t"+dalia+"\n")

	_, summary, _ := l.run(t.Context(), "", "agent")
	code, _, added := l.run(t.Context(), dec(), "add")

	if want := "# Where the record stands\nat the keyboard: Dalia\n" + leftHere + "\nread first:"; !strings.HasPrefix(summary, want) {
		t.Errorf("ledger agent at the keyboard of Dalia, who has left:\n%s\nwant it opening %q, with no fix", summary, want)
	}
	if want := "speak to Dalia by name"; !strings.Contains(summary, want) || strings.Contains(summary, "Dalia (left) by name") {
		t.Errorf("ledger agent at the keyboard of Dalia, who has left:\n%s\nwant the practice to %q, by the bare name", summary, want)
	}
	if want := "ledger: " + leftHere + "\n"; code != 1 || added != want {
		t.Errorf("ledger add at Dalia's keyboard, Dalia having left = %d, stderr %q; want 1 and %q", code, added, want)
	}
}

// Nothing is recorded at Dalia's keyboard, so the summary there lists
// nothing waiting: what waited on her the others hand on, from theirs.
func TestTheSummaryAtTheKeyboardOfOneWhoHasLeftListsNothingWaiting(t *testing.T) {
	l := newLedger(t)
	l.add(entry("question", "by", q("Lee"), "said", said, "area", q("ipad"), "text", q("Which key?"), "for", q("Dalia")))
	l.markDaliaLeft()
	l.git.Stdout(personRead, "global\t"+dalia+"\n")

	_, summary, _ := l.run(t.Context(), "", "agent")

	for _, line := range []string{"today's session file:", "waiting on Dalia:", "open questions for Dalia:", "Claude's calls from their sessions", "Dalia has left:"} {
		if strings.Contains(summary, line) {
			t.Errorf("ledger agent at the keyboard of Dalia, who has left:\n%s\nwant no %q", summary, line)
		}
	}
}

// Nothing is recorded on their machine, so no closing read is due there: its
// read entry would be refused. The pages past their limits are still named.
func TestTheSummaryAtTheKeyboardOfOneWhoHasLeftSaysNothingOfAClosingRead(t *testing.T) {
	l := newLedger(t)
	write(t, filepath.Join(l.root, ".ledger", "record.jsonl"), loggedDecisions(1, 100))
	write(t, filepath.Join(l.root, ".ledger", "product.md"), strings.Repeat("- A point.\n", 301))
	l.markDaliaLeft()
	l.git.Stdout(personRead, "global\t"+dalia+"\n")

	code, stdout, stderr := l.run(t.Context(), "", "agent")

	if code != 0 || stderr != "" || !strings.Contains(stdout, "\npages past their limit: ") || strings.Contains(stdout, "closing read due") {
		t.Errorf("ledger agent at Dalia's keyboard, Dalia having left, with 100 decisions = %d, stderr %q:\n%s\nwant the page past its limit, and no closing read due",
			code, stderr, stdout)
	}
}

func TestTheOnboardingOffersOnlyThePeopleStillOnTheProject(t *testing.T) {
	l := newLedger(t)
	l.markDaliaLeft()
	l.git.Exit(personRead, 1)

	_, summary, _ := l.run(t.Context(), "", "agent")

	if !strings.Contains(summary, "ask their name, offering Lee, or someone new") {
		t.Errorf("ledger agent on a machine with no person, Dalia having left:\n%s\nwant Lee alone offered", summary)
	}
}

func TestAddRefusesANewEntryNamingOneWhoHasLeft(t *testing.T) {
	l := newLedger(t)
	l.markDaliaLeft()

	code, _, stderr := l.run(t.Context(), entry("question", "by", q("Lee"), "said", said, "area", q("ipad"), "text", q("Which key?"), "for", q("Dalia")), "add")

	want := "ledger: new entry: for names Dalia, who left the project on 2026-12-05: a new entry names only Claude and the people still on it\n" +
		"fix: name one of the people still on the project, or Claude; if Dalia is back on the project, take left = 2026-12-05 off their line in .ledger/people.toml, commit it and push; then they join again with ledger join --name Dalia\n"
	if code != 1 || stderr != want || read(t, l.root, ".ledger/record.jsonl") != "" {
		t.Errorf("ledger add of a question for Dalia, who has left = %d, stderr %q; want 1, %q, and nothing written", code, stderr, want)
	}
}

// leeLeft marks Lee, the machine's person, in l's people file, as having
// left on 5 Dec.
func (l *ledger) leeLeft() {
	l.t.Helper()
	write(l.t, filepath.Join(l.root, filepath.FromSlash(peopleFile)), strings.Replace(thePeople, `name = "Lee" }`, `name = "Lee", left = 2026-12-05 }`, 1))
}

// One who has left reads nothing recorded after, so asking for access, the
// lock's fix, would be refused: the summary and add say only that they've
// left, with its fix.
func TestALockedRecordAtTheKeyboardOfOneWhoHasLeftSaysOnlyThatTheyHaveLeft(t *testing.T) {
	l, key := lockedLedger(t)
	l.leeLeft()

	_, summary, _ := l.run(t.Context(), "", "agent")
	code, _, added := l.run(t.Context(), dec(), "add")

	const why = "Lee has left this project, so record nothing on this machine; whether Lee comes back is for the people still on it, one of whom takes left off their line"
	want := "# Where the record stands\nat the keyboard: Lee\n" + why + "\n" +
		"the record is locked on this machine, so the summary leaves out what the record holds until it opens here: " + lockedAt(key) + "\nread first:"
	if !strings.HasPrefix(summary, want) {
		t.Errorf("ledger agent, locked, at the keyboard of Lee, who has left:\n%s\nwant it opening %q, with no fix asking for access", summary, want)
	}
	if want := "ledger: " + why + "\n"; code != 1 || added != want {
		t.Errorf("ledger add, locked, at Lee's keyboard, Lee having left = %d, stderr %q; want 1 and %q", code, added, want)
	}
}

func TestShowOfACallFromTheSessionOfOneWhoHasLeftSaysItWaitsOnNoOne(t *testing.T) {
	l := newLedger(t)
	l.git.Stdout(personRead, "global\t"+dalia+"\n")
	write(t, filepath.Join(l.root, ".ledger", "sessions", "2026", "12", "01-"+dalia+".md"), session)
	l.add(dec("by", q("Claude"), "said", `{"day":"2026-12-01","heading":"the-ipad-key"}`))
	l.git.Stdout(personRead, "global\t"+lee+"\n")
	l.markDaliaLeft()

	_, shown, _ := l.run(t.Context(), "", "show", "D1")

	if want := "Claude's call, not yet agreed: Dalia, whose session made it, has left, so it waits on no one, and any of the people may agree it\n"; !strings.Contains(shown, want) {
		t.Errorf("ledger show D1, a call from Dalia's session, Dalia having left:\n%s\nwant it to hold %q", shown, want)
	}
}

// A contact is recorded in people.toml, so contact add refuses at Dalia's
// keyboard as add does.
func TestContactAddRefusesAtTheKeyboardOfOneWhoHasLeft(t *testing.T) {
	l := newLedger(t)
	l.markDaliaLeft()
	l.git.Stdout(personRead, "global\t"+dalia+"\n")
	before := read(t, l.root, peopleFile)

	code, _, stderr := l.run(t.Context(), "", "contact", "add", "the accountant")

	if want := "ledger: " + leftHere + "\n"; code != 1 || stderr != want || read(t, l.root, peopleFile) != before {
		t.Errorf("ledger contact add at Dalia's keyboard, Dalia having left = %d, stderr %q; want 1, %q, and people.toml as it was", code, stderr, want)
	}
}

// A machine whose person has left grants no one access, so its summary
// names no one waiting for it.
func TestTheSummaryAtTheKeyboardOfOneWhoHasLeftNamesNoOneWaitingForAccess(t *testing.T) {
	ours := ringOf(t)
	l := sealedLedger(t, ours, ours)
	l.leeLeft()
	write(t, filepath.Join(l.root, ".ledger", "access", dalia+".request"), "recipient: "+publicKey(t)+"\n")

	_, summary, _ := l.run(t.Context(), "", "agent")

	if !strings.Contains(summary, "Lee has left this project") || strings.Contains(summary, "Dalia is waiting for access") {
		t.Errorf("ledger agent at the keyboard of Lee, who has left, Dalia asking for access:\n%s\nwant Lee's leaving said, and no one named waiting", summary)
	}
}
