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
		"]\n"; got != want {
		t.Errorf("people file after ledger leave Dalia = %q, want %q", got, want)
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
	if !strings.Contains(overview, "waiting on Dalia (left):\nopen questions for Dalia (left): Q1\n") {
		t.Errorf("ledger overview at Dalia's keyboard, Dalia having left:\n%s\nwant what waits on Dalia (left)", overview)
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

	if want := "\nleft, with open questions for Dalia (left): Q1; Claude's calls from their sessions, not agreed: D1\n"; !strings.Contains(summary, want) {
		t.Errorf("ledger agent, Dalia having left with Q1 and D1 waiting on her:\n%s\nwant it to hold %q", summary, want)
	}
	if want := ".ledger/sessions/2026/12/01-" + dalia + ".md (Dalia (left))"; !strings.Contains(summary, want) {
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

	if want := "\nleft, with Claude's calls from the sessions of Dalia (left), not agreed: D1\n"; !strings.Contains(summary, want) {
		t.Errorf("ledger agent, Dalia having left with D1 waiting on her:\n%s\nwant it to hold %q", summary, want)
	}
}

func TestTheSummarySaysNothingOfOneWhoHasLeftWithNothingWaiting(t *testing.T) {
	l := newLedger(t)
	l.markDaliaLeft()

	_, summary, _ := l.run(t.Context(), "", "agent")

	if strings.Contains(summary, "\nleft, ") {
		t.Errorf("ledger agent, Dalia having left with nothing waiting:\n%s\nwant no line for her", summary)
	}
}

func TestTheSummaryAtTheKeyboardOfOneWhoHasLeftSaysSoAndHowTheyComeBack(t *testing.T) {
	l := newLedger(t)
	l.markDaliaLeft()
	l.git.Stdout(personRead, "global\t"+dalia+"\n")

	_, summary, _ := l.run(t.Context(), "", "agent")
	code, _, added := l.run(t.Context(), dec(), "add")

	const why = "this machine's person, Dalia, left the project on 2026-12-05, so nothing new is recorded in their name"
	const fix = "if Dalia is back on the project, take left = 2026-12-05 off their line in .ledger/people.toml, commit it and push, then join with ledger join --name Dalia"
	if want := "# Where the record stands\nat the keyboard: Dalia (left)\n" + why + "\nfix: " + fix + "\n"; !strings.HasPrefix(summary, want) {
		t.Errorf("ledger agent at the keyboard of Dalia, who has left:\n%s\nwant it opening %q", summary, want)
	}
	if want := "ledger: " + why + "\nfix: " + fix + "\n"; code != 1 || added != want {
		t.Errorf("ledger add at Dalia's keyboard, Dalia having left = %d, stderr %q; want 1 and %q", code, added, want)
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
		"fix: name one of the people still on the project, or Claude; if Dalia is back on the project, take left = 2026-12-05 off their line in .ledger/people.toml, commit it and push\n"
	if code != 1 || stderr != want || read(t, l.root, ".ledger/record.jsonl") != "" {
		t.Errorf("ledger add of a question for Dalia, who has left = %d, stderr %q; want 1, %q, and nothing written", code, stderr, want)
	}
}
