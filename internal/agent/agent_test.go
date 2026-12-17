package agent_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/agent"
	"github.com/leeovery/ledger/internal/record"
)

func TestPracticeSpeaksToThePersonAtTheKeyboardByNameAndNamesNoOwner(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	for _, want := range []string{
		"You're talking with Sam, the person at the keyboard: speak to Sam by name.",
		"The project has no owner: its people are equals, each with sessions of their own.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Practice(Sam) never says %q", want)
		}
	}
	if strings.Contains(got, "Lee") || strings.Contains(got, "is the owner") || strings.Contains(got, "The owner") {
		t.Errorf("Practice(Sam) names Lee, or an owner:\n%s", got)
	}
}

// The summary, not the practice, says when to onboard: a record of another
// format than this Ledger's is read as no one's, and no one joins it.
func TestPracticeToNoOneTheRecordKnowsCallsThemThePersonAtTheKeyboard(t *testing.T) {
	got := agent.Practice("", record.DefaultKinds())

	want := "Don't ask the person at the keyboard first: a migration is mechanical"
	if !strings.Contains(got, want) || strings.Contains(got, "You're talking with") {
		t.Errorf("Practice(\"\") =\n%s\nwant it to say %q, and name no one at the keyboard", got, want)
	}
}

func TestPracticeSaysToPullBeforeRecordingAndPushAfterCommitting(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	for _, want := range []string{
		"Pull before you record, so you build on what others have pushed.",
		"Commit each change to the record as soon as it's made, naming its files and never staging everything, then push",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Practice() never says %q", want)
		}
	}
	if strings.Index(got, "Pull before you record") > strings.Index(got, "In the same sitting: add the entry") {
		t.Errorf("Practice() says to pull only after saying to record:\n%s", got)
	}
}

func TestPracticeOnboardsAPersonAndAddsAContact(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	for _, want := range []string{
		"When the summary above says to onboard first, do it before anything else, as setup does: ask their name, offering the people it lists, run `ledger join --name NAME`, commit and push what it staged, then run `ledger agent` again. They type no command.",
		"Until they've joined, record nothing: `ledger add` refuses. Running `ledger agent` again once they have makes the practice speak to them, and its examples theirs. Run `ledger agent spec` again too, if you had read it.",
		"When the talk needs someone the record doesn't know, confirm their name with Sam, run `ledger contact add NAME`, commit, and carry on. People are added only by joining.",
		"When the summary above says someone is waiting for access, tell Sam, and grant it with the command it gives once Sam says to.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Practice() never says %q", want)
		}
	}
}

func TestPracticeSaysWhoSpeaks(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	for _, want := range []string{
		"Your calls wait on the agreement of the person whose session made them: the summary lists each call to them. Any person may agree one, never you.",
		"Answer only the questions for Claude. A question that names no one is for the person at the keyboard.",
		"Sam signs off a spec",
		"Anyone may replace, update, keep or withdraw anyone's entry, by their own name.",
		"Never replace or update a person's decision on your own. Bring the change to Sam, and say whose decision it was, as \"Dana made this decision\", without asking \"are you sure?\". The new entry is by whoever's decision it is, as \"Whose decision it is\" says.",
		"agree: ids, your decisions a person agrees, by that person, never Claude",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Practice() never says %q", want)
		}
	}
}

func TestPracticeWritesSaidAsTheHeading(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	want := `Every entry but a retag has "said": the heading of the section of today's session file where it settled, as "billing"`
	if !strings.Contains(got, want) {
		t.Errorf("Practice() never says %q", want)
	}
	for line := range strings.Lines(got) {
		if strings.Contains(line, `"said":"sessions/`) {
			t.Errorf("Practice() gives said as a path: %q", line)
		}
	}
}

func TestPracticeSaysWhereSessionFilesSitAndThatTheSummaryNamesThoseToRead(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	for _, want := range []string{
		"One session file a day for each person: sessions/<year>/<month>/<day>-<person id>.md. Write only the file of the person at the keyboard, which the summary names as today's session file.",
		"At a session's start, read what the summary names to read first: now.md, then the latest session file of the person at the keyboard, then those others wrote since, each with its person's name.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Practice() never says %q", want)
		}
	}
}

func TestPracticeTakesTheRecordsWordsFromItsTables(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	if left := regexp.MustCompile(`\{[a-z]+\}`).FindAllString(got, -1); len(left) > 0 {
		t.Errorf("Practice() leaves the placeholders %q", left)
	}
	var want []string
	for _, k := range record.DefaultKinds().All() {
		want = append(want, string(k.Prefix)+" "+k.Name+"s")
	}
	for _, r := range record.Reasons() {
		want = append(want, string(r))
	}
	for _, k := range record.Knowns() {
		want = append(want, string(k))
	}
	for _, st := range record.Statuses() {
		want = append(want, string(st))
	}
	want = append(want, `" `+record.ClaudesCall+`" right after its id`)
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("Practice() never says %q", w)
		}
	}
}

func TestPracticeNamesSourcesEvidenceAndSpecs(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	for _, want := range []string{
		`draws on by naming it in "sources"`,
		`"evidence" names files Ledger doesn't place, such as code, each a path from .ledger/`,
		`"specs" names specs, live or built, by name`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Practice() never says %q", want)
		}
	}
}

func TestPracticeNamesSpecsWhereverAnEntryTakesThem(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	if want := `Record the decisions the work rests on, dated today, with the spec in "specs", by its name`; !strings.Contains(got, want) {
		t.Errorf("Practice() never says %q", want)
	}
	for line := range strings.Lines(got) {
		kind, fields, ok := strings.Cut(line, ": ")
		if ok && slices.Contains([]string{"decision", "finding", "experiment", "progress"}, kind) && !strings.Contains(fields, "specs") {
			t.Errorf("Practice() lists the fields of %s without specs: %q", kind, line)
		}
	}
}

func TestPracticeNamesNowMdAndNeverPlanMd(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	if !strings.Contains(got, "now.md holds one line per thread") || strings.Contains(got, "plan.md") || strings.Contains(got, "where we are") {
		t.Errorf("Practice() doesn't give now.md its job, or still names plan.md or \"where we are\":\n%s", got)
	}
}

func TestPracticeGivesNowMdThePhaseAndRoadmapMdNextAndLater(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	for _, want := range []string{
		"roadmap.md if there is one",
		"now.md's first line under its heading is the project's phase",
		"Next is the decided work queued, piece by piece in the order it is to be built. Later is what's possible: open questions, and decisions not yet scheduled.",
		"Each line in roadmap.md cites its decision or question.",
		"When work on an item starts, the item leaves roadmap.md for now.md. An item dropped from Later leaves roadmap.md too. Nothing is on both pages.",
		"The order of one piece of work's own steps belongs in its spec. No page lists what's done",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Practice() never says %q", want)
		}
	}
}

func TestPracticeSendsClaudeToTheSpecPracticeOnceWorkNeedsASpec(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	for _, want := range []string{
		"Once you've judged a piece of work needs a spec, as above, read `ledger agent spec` before you start its draft or write it.",
		"Read it too whenever a spec is live in specs/.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Practice() never says %q", want)
		}
	}
}

func TestSpecTellsTheAuditAnUnbuiltDecisionIsNoDisagreement(t *testing.T) {
	got := agent.Spec("Sam")

	want := "A decision the code doesn't carry out yet is not a disagreement: report only code that does otherwise than a decision says."
	if !strings.Contains(got, want) {
		t.Errorf("Spec() never tells the audit %q", want)
	}
}

func TestPracticeKeepsPageSizesFromThePersonAtTheKeyboard(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	want := "Never bring a page's size up with Sam."
	if !strings.Contains(got, want) {
		t.Errorf("Practice() never says %q", want)
	}
}

// Work built from its decisions alone never reads ledger agent spec, so the
// note on a decision built with no spec is taught at the top level.
func TestPracticeTeachesANoteOnADecisionBuiltWithNoSpec(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	want := "A decision you find built but cited by no spec gets a note naming where it was built"
	if !strings.Contains(got, want) {
		t.Errorf("Practice() never says %q", want)
	}
}

func TestSpecHasThePersonAtTheKeyboardSignOffAndLeavesNoPlaceholder(t *testing.T) {
	got := agent.Spec("Sam")

	want := "The person at the keyboard signs a spec off. The sign-off is Sam's decision whenever Sam says to go ahead"
	if strings.Contains(got, "Lee") || strings.Contains(got, "owner") || !strings.Contains(got, want) {
		t.Errorf("Spec(Sam) names Lee or an owner, or never says %q:\n%s", want, got)
	}
	if left := regexp.MustCompile(`\{[a-z]+\}`).FindAllString(got, -1); len(left) > 0 {
		t.Errorf("Spec() leaves the placeholders %q", left)
	}
}

func TestSpecHasTheScrappingDecisionNameTheSpecsLastCommit(t *testing.T) {
	got := agent.Spec("Sam")

	for _, want := range []string{
		"git log -1 --format=%h -- .ledger/specs/<name>.md",
		`"specs/<name>.md was last at <commit>"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Spec() never says %q", want)
		}
	}
}

func TestBriefListsEachSessionFileToRead(t *testing.T) {
	got := agent.Brief(agent.Close{Files: []agent.File{
		{Path: ".ledger/sessions/2026/12/01-p4tq8n.md", Person: "Sam"},
		{Path: ".ledger/sessions/2026/12/02-p7dxw2.md", Person: "Dana"},
	}})

	want := "Each session file, whole, with the person whose talk it holds:\n- .ledger/sessions/2026/12/01-p4tq8n.md (Sam)\n- .ledger/sessions/2026/12/02-p7dxw2.md (Dana)\n"
	if !strings.Contains(got, want) || strings.Contains(got, "{") {
		t.Errorf("Brief(two files) =\n%s\nwant it to hold %q, and no placeholder", got, want)
	}
}

func TestBriefNamesNoOwner(t *testing.T) {
	got := agent.Brief(agent.Close{Files: []agent.File{{Path: ".ledger/sessions/2026/12/01-p4tq8n.md", Person: "Sam"}}})

	want := "The project has no owner: its people are equals."
	if !strings.Contains(got, want) || strings.Contains(got, "is the owner") {
		t.Errorf("Brief() =\n%s\nwant it to say %q, and name no owner", got, want)
	}
}

func TestBriefWithNoSessionFileSaysThereIsNothingToRead(t *testing.T) {
	tests := []struct {
		name string
		c    agent.Close
		want string
	}{
		{"every file", agent.Close{}, "no session files: there is nothing to read\n"},
		{"since a day", agent.Close{Since: "2026-12-12"}, "no session files dated 2026-12-12 or later: there is nothing to read\n"},
		{"of an area", agent.Close{Area: "keys"}, "no session files where an entry of the area keys was said, or that one cites: there is nothing to read\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := agent.Brief(tt.c); got != tt.want {
				t.Errorf("Brief(%+v) = %q, want %q", tt.c, got, tt.want)
			}
		})
	}
}

func TestPracticeRecordsOnAgreementOnly(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	for _, want := range []string{
		"when Sam agrees it, not while it's being thought through. Leanings and open doubts go in today's session file.",
		"It says only what Sam said or agreed to.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Practice() never says %q", want)
		}
	}
	if strings.Contains(got, "still a position") || strings.Contains(got, "A hedge") {
		t.Errorf("Practice() still lets a hedge or an \"I think\" count as a position:\n%s", got)
	}
}

func TestPracticeKeepsAnEncryptedRecordAsUsualAndALockedOneNotAtAll(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	for _, want := range []string{
		"In a project whose record is encrypted, the record is plain on disk: keep it as usual.",
		"When the summary above says the record is locked, tell Sam so, and do what its fix line says: join, which asks for access; bring the key from another machine; or wait for a request already made to be granted. Record nothing until the record opens here.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Practice() never says %q", want)
		}
	}
}

func TestPracticeSendsAClashTheDefaultBranchHoldsPastTheHooks(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	want := "A clash the default branch already holds, as one that reached it past the hooks, is refused with steps of its own. Follow them: the mend's commit and push need --no-verify"
	if !strings.Contains(got, want) {
		t.Errorf("Practice() never says %q", want)
	}
}

func TestSetupAsksWhoIsSettingTheProjectUpAndNamesNoOwner(t *testing.T) {
	for _, want := range []string{
		"Ask who is setting the project up",
		"Run ledger init --name NAME",
	} {
		if !strings.Contains(agent.Setup, want) {
			t.Errorf("Setup never says %q", want)
		}
	}
	if strings.Contains(agent.Setup, "owner is") || strings.Contains(agent.Setup, "--owner") {
		t.Errorf("Setup still asks for an owner:\n%s", agent.Setup)
	}
}

func TestPracticeNamesAPlaceInAnotherPersonsSessionFile(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	for _, want := range []string{
		`To name a place in someone else's session file, give their name too, as {"person":"Dana","heading":"billing"}, with the day for an earlier day's talk.`,
		`"said":{"person":"Dana","heading":"billing"}`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Practice() never says %q", want)
		}
	}
}

func TestPracticeSaysOnceWhoWithdrawsAPersonsEntryOfAnyKind(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	want := "Never withdraw an entry of a person's, of any kind, or one a person agreed, on your own: only on the word of Sam, saying whose it was. The withdrawal is by Sam."
	if !strings.Contains(got, want) || strings.Count(got, "withdrawal of a person's") != 0 || strings.Count(got, "only on the word of") != 1 {
		t.Errorf("Practice() =\n%s\nwant it to say once %q, and nowhere else who withdraws", got, want)
	}
}

func TestPracticeTellsPeopleFromContacts(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	want := `"by", "for" and "agreed" take one of the people in people.toml, Claude aside in "by" and "for"; "ask" and "from" take one of its contacts.`
	if !strings.Contains(got, want) {
		t.Errorf("Practice() never says %q", want)
	}
}

func TestPracticeGivesTheSessionLayoutAndTheDefaultForOnce(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	if n := strings.Count(got, "sessions/<year>/<month>/<day>-<person id>.md"); n != 1 {
		t.Errorf("Practice() gives the session layout %d times, want once", n)
	}
	if n := strings.Count(got, "for the person at the keyboard") + strings.Count(got, "the person at the keyboard unless given"); n != 1 {
		t.Errorf("Practice() says whom a question that names no one is for %d times, want once", n)
	}
}

// With no one the record knows at the keyboard, the prose calls them the
// person at the keyboard, starting a sentence with a capital, and every
// example names them by a placeholder ledger add takes for no one.
func TestPracticeAndSpecToNoOneTheRecordKnowsReadAsProseAndUseAPlaceholder(t *testing.T) {
	tests := []struct {
		name string
		text string
	}{
		{"the practice", agent.Practice("", record.DefaultKinds())},
		{"the spec practice", agent.Spec("")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if strings.Contains(tt.text, "\n- the person at the keyboard") || strings.Contains(tt.text, `"`+agent.AtKeyboard+`"`) ||
				!strings.Contains(tt.text, `"by":"`+agent.Placeholder+`"`) {
				t.Errorf("%s =\n%s\nwant no sentence starting lower-case, no example naming %q, and %s in its examples",
					tt.name, tt.text, agent.AtKeyboard, agent.Placeholder)
			}
		})
	}
}

func TestBriefSaysAnEntryMaySettleInAnotherPersonsFileAndGivesPathsFromTheRoot(t *testing.T) {
	got := agent.Brief(agent.Close{Files: []agent.File{{Path: ".ledger/sessions/2026/12/01-p4tq8n.md", Person: "Sam"}}})

	for _, want := range []string{
		"An entry may say it settled in another person's file",
		"as .ledger/sessions/<year>/<month>/<day>-<person id>.md#<section>;",
		"An entry by someone other than the person who said it in the talk, Claude's entries aside.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Brief() never says %q", want)
		}
	}
}

func TestSetupSaysInitOnAProjectSetUpJoinsNoOne(t *testing.T) {
	want := "If .ledger.toml was already there, it adds only what is missing of Ledger's own, and joins no one."
	if !strings.Contains(agent.Setup, want) {
		t.Errorf("Setup never says %q", want)
	}
}
