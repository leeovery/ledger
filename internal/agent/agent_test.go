package agent_test

import (
	"encoding/json"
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
		"The project has no owner: its people are equals.",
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
		"Pull before you record, so you build on what others pushed.",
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

// What a session rarely needs lives in topics of ledger agent, and the
// practice keeps a line saying when to read each (D63r33).
func TestPracticeSendsClaudeToEachTopicWhenItIsNeeded(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	for _, want := range []string{
		"When the summary says to onboard first, read `ledger agent people` and onboard them as it says. Record nothing until they've joined.",
		"Read it too when the summary says someone is waiting for access, or when the talk needs a contact the record lacks or someone leaves the project.",
		"Turning encryption on, or changing who holds access, starts with `ledger agent encryption`.",
		"When Sam asks to tidy or organise the project's existing docs, read `ledger agent tidy` and follow it.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Practice() never says %q", want)
		}
	}
	for _, gone := range []string{"`ledger join --name NAME`", "`ledger contact add NAME`", "`ledger access add"} {
		if strings.Contains(got, gone) {
			t.Errorf("Practice() still teaches %s, which its topic holds", gone)
		}
	}
}

func TestPeopleOnboardsAPersonAndAddsAContactOnlyOnceConfirmed(t *testing.T) {
	got := agent.People("Sam")

	for _, want := range []string{
		"Run `ledger join --name NAME` yourself. They type no command",
		"record nothing until they've joined",
		"Then run `ledger agent` again, and `ledger agent spec` if you had read it",
		"confirm their name with Sam",
		"run `ledger contact add NAME`, commit .ledger/people.toml and push, and carry on",
		"People are added only by joining",
		"A contact never becomes a person.",
		`which shows as "by Sam, from counsel"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("People() never says %q", want)
		}
	}
}

func TestPeopleGrantsAccessOnlyOnTheWordOfThePersonAtTheKeyboard(t *testing.T) {
	got := agent.People("Sam")

	for _, want := range []string{
		"Run it only once Sam says to",
		"never make them another",
	} {
		if !strings.Contains(strings.ToLower(got), strings.ToLower(want)) {
			t.Errorf("People() never says %q", want)
		}
	}
}

func TestPeopleMarksSomeoneLeavingAndNeverTakesTheirLineOut(t *testing.T) {
	got := agent.People("Sam")

	for _, want := range []string{
		"run `ledger leave NAME` once Sam says to",
		"Never take a person's line out of people.toml",
		`{ id = "p3t6h5", name = "Dana", left = 2026-12-17 },`,
		"Each open question goes to whoever Sam says, with an assign entry.",
		"It takes their access file and their request too, on every record",
		"its fix is `ledger access remove NAME`",
		`Its fix is to put the line back as it was, with "left" if they had left; then, if they hadn't, to run ` + "`ledger leave NAME`",
		"a branch of theirs, made while they were on the project, merges as any other",
		"If the summary says Sam has left this project, it gives no fix. Record nothing on this machine: whether Sam comes back is for the people still on it",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("People() never says %q", want)
		}
	}
}

func TestPeopleChangesANameByHandKeepingTheLayout(t *testing.T) {
	got := agent.People("Sam")

	for _, want := range []string{
		"A name is changed by hand in .ledger/people.toml: there is no command for it.",
		"each person, contact and service on one line, with a blank line after it, and all three lists written even when empty",
		"Keep the line with the name they go by now",
		`keep one line holding both: the name they go by now, and "left" with the earlier day`,
		"Two leavings on different days get the same mend.",
		"renames of two people on two branches merge cleanly",
		"Two people added on two branches sit together, with no blank line between, until Ledger next writes the file",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("People() never says %q", want)
		}
	}
}

func TestEncryptionTurnsItOnAndChangesAccessOnlyOnTheWordOfThePersonAtTheKeyboard(t *testing.T) {
	got := agent.Encryption("Sam")

	for _, want := range []string{
		"## Turning it on\nOnly when Sam asks.",
		"Run `ledger encrypt on`",
		"Commit what it staged, .ledger.toml and .ledger/, as one commit, then push.",
		"Change it only when Sam says to.",
		"`ledger access rotate`",
		"LEDGER_KEY",
		`[filter "ledger"]`,
		"A key file, or what it holds: never committed",
		"Only a public key goes on a command line",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Encryption() never says %q", want)
		}
	}
}

func TestEncryptionHoldsNoAccessForSomeoneWhoHasLeft(t *testing.T) {
	got := agent.Encryption("Sam")

	for _, want := range []string{
		"A person who has left reads nothing recorded after, except lines on a branch cut before they left, until it merges.",
		"Someone who has left holds no access file and no request.",
		"The fix is `ledger access remove NAME`",
		"If the summary says this machine's person has left, it gives no fix for access",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Encryption() never says %q", want)
		}
	}
}

// Access changed on two branches is settled by a rotate in the merge,
// which locks both rings itself (D3vqfn): nothing is left to take by hand.
func TestEncryptionSettlesAccessChangedOnTwoBranchesWithARotateInTheMerge(t *testing.T) {
	got := agent.Encryption("Sam")

	for _, want := range []string{
		"When git stops a merge on a conflict in the access files, or Ledger refuses a merge for access changed on both sides, run `ledger access rotate`, then commit the merge.",
		"Merge a branch with access changes with git merge, on a machine with Ledger's hooks, one branch at a time. " +
			"Not caught: a rebase, a cherry-pick, a squash merge, and a merge made on a host, such as a pull request's merge button, unless the check on GitHub is on and required.",
		"A change of access committed here, behind the remote, is brought up to date with a merge, `git pull --no-rebase`, never a rebase. " +
			"A rebase most often locks someone out: a grant replayed onto a rotate locks the ring from before it, short of the new key. " +
			"More rarely, it leaves someone who has left holding the newest key.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Encryption() never says %q", want)
		}
	}
	for _, gone := range []string{"Take both rings", "git rm, since nothing locks a ring"} {
		if strings.Contains(got, gone) {
			t.Errorf("Encryption() says %q, which a rotate in the merge does itself", gone)
		}
	}
}

func TestEncryptionSaysWhatEachLockedFixLineMeans(t *testing.T) {
	got := agent.Encryption("Sam")

	for _, want := range []string{
		`"joining asks for access too"`,
		`"ledger join --name NAME asks for access"`,
		`"your request ... waits on someone with access"`,
		`"... is for a key on another machine: bring that key into ..."`,
		`"its migration waits on someone with access"`,
		`"your access opens here, but lacks key ..."`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Encryption() never explains the fix line %s", want)
		}
	}
}

func TestTopicsSpeakToThePersonAtTheKeyboardAndLeaveNoPlaceholder(t *testing.T) {
	tests := []struct {
		name string
		text func(string) string
	}{
		{"people", agent.People},
		{"encryption", agent.Encryption},
		{"tidy", agent.Tidy},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, person := range []string{"Sam", ""} {
				got := tt.text(person)
				if left := regexp.MustCompile(`\{[a-zA-Z]+\}`).FindAllString(got, -1); len(left) > 0 {
					t.Errorf("%s(%q) leaves the placeholders %q", tt.name, person, left)
				}
				if strings.Contains(got, "Lee") || strings.Contains(got, "owner") {
					t.Errorf("%s(%q) names Lee or an owner:\n%s", tt.name, person, got)
				}
			}
			if !strings.Contains(tt.text("Sam"), "Sam") {
				t.Errorf("%s(Sam) never names Sam", tt.name)
			}
		})
	}
}

func TestPracticeSaysWhoSpeaks(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	for _, want := range []string{
		"Your calls wait on the agreement of the person whose session made them. Any person may agree one, never you.",
		"Answer only questions for Claude; one that names no one is for the person at the keyboard.",
		"Sam signs off a spec",
		"Anyone may replace, update, keep or withdraw anyone's entry, by their own name, but never a person's, or one a person agreed, on your own: " +
			"bring it to Sam, saying whose it was, as \"Dana made this decision\", without asking \"are you sure?\". " +
			"A keep or withdrawal is by Sam, and a replacement or update by whoever's decision it is, as \"Whose decision it is\" says. " +
			"Your own unagreed calls you keep or withdraw yourself.",
		"agree: ids, your decisions a person agrees, by them",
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
		"One session file a day for each person: sessions/<year>/<month>/<day>-<person id>.md. Write only today's, and read first the files the summary names.",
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
		`"evidence" names an artefact Ledger doesn't place, such as a doc, a history file, data or an image, by its path from .ledger/`,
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
// note on a decision built with no spec is taught at the top level, giving
// the commits the work landed in, never its code files (D6mcdx).
func TestPracticeTeachesANoteOnADecisionBuiltWithNoSpecGivingItsCommits(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	want := "A decision you find built but cited by no spec gets a note naming where it was built: " +
		`the commit or commits on the default branch where the work landed, in "commits".`
	if !strings.Contains(got, want) {
		t.Errorf("Practice() never says %q", want)
	}
	note := exampleOf(t, got, `{"type":"note","by":"Claude","said":"billing","id":"D7k2mx"`)
	if len(note.Commits) == 0 || strings.Contains(note.Text, "/") {
		t.Errorf("Practice()'s note on a decision built = %+v, want its commits, and no path in its text", note)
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

// D9aa3p, D4cez8: a sign-off gives the commit its spec was agreed at, and
// a scrapping the last commit that held it, in commits, never in its text.
func TestSpecGivesTheSignOffsAndTheScrappingsCommitInCommits(t *testing.T) {
	got := agent.Spec("Sam")

	for _, want := range []string{
		`and whose "commits" gives the commit the spec was agreed at. Its text gives no hash.`,
		"git log -1 --format=%h -- .ledger/specs/<name>.md",
		`That decision's "commits" gives that commit, so git show <commit>:.ledger/specs/<name>.md brings the spec back.`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Spec() never says %q", want)
		}
	}
	for _, opening := range []string{
		`{"type":"decision","by":"Sam","said":"billing","area":"billing","title":"Sign off specs/billing.md"`,
		`{"type":"decision","by":"Sam","said":"billing","area":"billing","title":"No billing"`,
	} {
		if e := exampleOf(t, got, opening); len(e.Commits) != 1 {
			t.Errorf("Spec()'s example %s gives commits %v, want one", opening, e.Commits)
		}
	}
}

// Ledger reads a commit only in commits, or a moved entry, so an example
// keeps every hash there, in full, as ledger add stores it, and none in its
// text (D9aa3p).
func TestExamplesGiveCommitsInFullAndNoneInTheirText(t *testing.T) {
	texts := map[string]string{
		"the practice": agent.Practice("Sam", record.DefaultKinds()),
		"spec":         agent.Spec("Sam"),
		"people":       agent.People("Sam"),
		"tidy":         agent.Tidy("Sam"),
	}
	hash := regexp.MustCompile(`\b[0-9a-f]{7,}\b`)
	for name, text := range texts {
		t.Run(name, func(t *testing.T) {
			for _, line := range examples(text) {
				for _, h := range hash.FindAllString(line, -1) {
					if len(h) != 40 {
						t.Errorf("%s's example %s gives the hash %s, want a full one", name, line, h)
					}
				}
				e := decode(t, line)
				if hash.MatchString(e.Text) || hash.MatchString(e.Title) {
					t.Errorf("%s's example %s gives a hash in its text", name, line)
				}
			}
		})
	}
}

// D2jw85: catching the record up when a gap is noticed is ordinary.
func TestPracticeSaysCatchingTheRecordUpIsOrdinary(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	want := "Catching up is part of keeping the record, never a fault to explain."
	_, when, _ := strings.Cut(got, "## When to record")
	when, _, _ = strings.Cut(when, "\n## ")
	if !strings.Contains(when, want) {
		t.Errorf("Practice() never says under When to record %q", want)
	}
}

// D7tg9u: the check compares a session file's headings at every level.
func TestPracticeSaysAHeadingIsNeverUsedTwiceAtAnyLevel(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	want := "never use a heading twice in a file, at any level, a sub-heading included."
	if !strings.Contains(got, want) {
		t.Errorf("Practice() never says %q", want)
	}
}

// D7zv4n, D2bud3, D2yhaz: pages registers a project's own docs, held only
// to what they cite, and free of size limits unless page_limits sets one.
func TestPracticeSaysWhatPagesDoesAndWhatADocIsHeldTo(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	for _, want := range []string{
		`pages, in .ledger.toml, registers the project's own docs as pages, as pages = ["docs/*.md"].`,
		"The check holds such a doc only to the ids it cites, never to whether it is current. So a doc resting on decisions cites them",
		"Each of Ledger's own pages but a spec has a size limit in lines. A doc that pages registers has none unless page_limits sets one.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Practice() never says %q", want)
		}
	}
}

// D8c446: evidence names an artefact by its path, and code only by its
// commits; a moved entry keeps both accurate (D4rrfd, D9xyxn).
func TestPracticeNamesArtefactsByPathAndCodeByCommits(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	for _, want := range []string{
		`Code, config included, is never evidence. "commits" names it, by the commits it was built or read at`,
		"Entries recorded before it read the new one; an entry recorded after it names the new one itself.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Practice() never says %q", want)
		}
	}
	for line := range strings.Lines(got) {
		kind, fields, ok := strings.Cut(line, ": ")
		if ok && slices.Contains([]string{"decision", "note", "finding", "experiment", "progress"}, kind) && !strings.Contains(fields, "commits") {
			t.Errorf("Practice() lists the fields of %s without commits: %q", kind, line)
		}
	}
	if finding := exampleOf(t, got, `{"type":"finding"`); len(finding.Commits) == 0 {
		t.Errorf("Practice()'s finding = %+v, want the commit it read the code at", finding)
	}
	if moved := exampleOf(t, got, `{"type":"moved"`); moved.Path == "" || moved.To == "" {
		t.Errorf("Practice()'s moved entry = %+v, want a path and where it went", moved)
	}
	if strings.Contains(got, ".go") {
		t.Errorf("Practice() names a code file:\n%s", got)
	}
}

// D8wh8a: setting up a product already under way ends by offering a tidy.
func TestSetupOffersATidyForAProductAlreadyUnderWay(t *testing.T) {
	want := "If the product is already under way, tell them its existing docs stay where they are until work first reaches their area, " +
		"where a doc the code was built from moves into the record's built specs and the rest stay, " +
		"and that they can ask you, at any time, to tidy those docs in one pass instead."
	_, closing, _ := strings.Cut(agent.Setup, "\n9. ")
	if !strings.Contains(closing, want) {
		t.Errorf("Setup's closing step never says %q", want)
	}
}

// D8wh8a: the tidy is read when the person asks for one, never while
// installing.
func TestTidyIsReadWhenThePersonAsksAndNeverWhileInstalling(t *testing.T) {
	got := agent.Tidy("Sam")

	for _, want := range []string{
		"This is for when Sam asks you to tidy or organise the project's existing docs",
		"It is never a step of installing.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Tidy() never says %q", want)
		}
	}
	if strings.Contains(agent.Setup, "ledger agent tidy") {
		t.Errorf("Setup runs the tidy:\n%s", agent.Setup)
	}
}

// A doc registered in pages is held to its citations at once, so the tidy
// sets frozen as it moves the files, and registers each doc in pages once
// it cites the decisions it rests on, mending each citation the check
// names.
func TestTidyRegistersADocInPagesOnlyOnceItCitesItsDecisions(t *testing.T) {
	got := agent.Tidy("Sam")

	for _, want := range []string{
		"Set frozen in .ledger.toml, never pages yet, run `ledger check`, and commit.",
		"Each doc cites the decisions it rests on. Then register each doc in pages in .ledger.toml, run `ledger check`, and mend each citation it names: " +
			"one that no longer stands, as a finished experiment's, a decision's out of force or an answered question's. Then commit.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Tidy() never says %q", want)
		}
	}
	if strings.Contains(got, "Set pages and frozen") {
		t.Errorf("Tidy() sets pages as it moves the files:\n%s", got)
	}
}

// D6ujxa: where Ledger explains frozen, it says how to change a frozen file
// on purpose, as the check's refusal of one points to.
func TestThePracticeSaysHowToChangeAFrozenFileOnPurpose(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	for _, want := range []string{
		"A frozen file never changes once committed: a built spec, and each file or folder frozen lists in .ledger.toml.",
		"To change a file frozen lists on purpose, first get Sam's go. Drop its path from frozen in a commit that changes the file, and push it.",
		"put the path back in a commit of its own. Say why in today's session file.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the practice never says %q", want)
		}
	}
}

// D3rrs4, D539nk: each file is placed by the job it does today.
func TestTidyPlacesEachFileByTheJobItDoesToday(t *testing.T) {
	got := agent.Tidy("Sam")

	for _, want := range []string{
		"Ask of each file: what job does this file do today?",
		"It says what exists: the docs",
		"It weighs analysis or options: a research report",
		"It plans work in progress: that work's spec",
		"It gives the order of work: roadmap.md's Next, and now.md",
		"It holds open points: open questions",
		"It is what finished work was built from: specs/built/.",
		"A newer doc has replaced it: the history folder.",
		"It still does a job, such as a script the work needs: it stays, or moves where that job is done, never to history.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Tidy() never says %q", want)
		}
	}
}

// D4zefb: each doc is checked against the code before anything is placed,
// and nothing moves before the person's go; then the moves, the record,
// the pages and the references, in that order.
func TestTidyChecksEachDocAgainstTheCodeBeforeAnythingMoves(t *testing.T) {
	got := agent.Tidy("Sam")

	steps := []string{
		"1. List everything that holds the project's knowledge: files git doesn't track first",
		"2. Send a fresh agent to read each doc, section by section, against the code on the default branch",
		"3. Put a proposal to Sam",
		"Nothing moves until Sam's go.",
		"4. Move everything in one pass",
		"5. Record",
		"6. The pages follow",
		"7. Repoint references to the old paths",
		"Ask Sam at the proposal, and again before anything is deleted.",
	}
	at := 0
	for _, step := range steps {
		i := strings.Index(got[at:], step)
		if i < 0 {
			t.Fatalf("Tidy() never says %q after %q:\n%s", step, got[:at], got)
		}
		at += i + len(step)
	}
}

// D4zefb, D5pgvw: someone outside the project the docs name becomes a
// contact only where an entry draws on them, and their choice is recorded
// by the person at the keyboard, from them.
func TestTidyMakesAContactOnlyOfWhomAnEntryDrawsOn(t *testing.T) {
	got := agent.Tidy("Sam")

	for _, want := range []string{
		"anyone the docs name who isn't one of the people, whose word an entry records or whom a question asks, becomes a contact, as `ledger agent people` says",
		"a mention no entry draws on stays in the doc.",
		"choices one of the people settled in the docs become that person's decisions; " +
			`a choice someone outside the project settled is by Sam, "from" that contact; ` +
			"anything else the docs or the code do is your own call, waiting on Sam's agreement.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Tidy() never says %q", want)
		}
	}
}

// D3rrs4, D77f9p, D6ujxa: replaced docs move to a frozen history folder,
// never copied; only what can be made again, and exact copies, are deleted;
// and a frozen file changes on purpose only with the person's go.
func TestTidyMovesNeverCopiesAndChangesAFrozenFileOnlyOnPurpose(t *testing.T) {
	got := agent.Tidy("Sam")

	for _, want := range []string{
		"Move a file, never copy it",
		"Never save a copy of a tracked file before editing it: git keeps the old version.",
		"Delete only raw material that can be made again, and exact copies of files git holds.",
		`listed in frozen, as frozen = [".ledger/history/"]`,
		"the check and the git hooks refuse a change to one, or its deletion.",
		"first get Sam's go. Drop its path from frozen in a commit that changes the file, and push it. " +
			"Once the default branch, here and on the remote, holds that commit, put the path back in a commit of its own.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Tidy() never says %q", want)
		}
	}
}

// D4zefb, D2jw85: what the check against the code finds stale is
// corrected, or becomes a question, before anything is placed.
func TestTidyCorrectsAStaleSectionOrAsksAboutIt(t *testing.T) {
	got := agent.Tidy("Sam")

	want := "Then a stale section is corrected to what the code does, or, where the code is the one behind, becomes a question."
	_, checked, _ := strings.Cut(got, "\n2. ")
	checked, _, _ = strings.Cut(checked, "\n3. ")
	if !strings.Contains(checked, want) {
		t.Errorf("Tidy()'s check against the code never says %q", want)
	}
}

// D3rrs4, D77f9p: a doc that stays loses its replaced sections to git, and
// only a whole file goes to history.
func TestTidyCutsAReplacedSectionOfADocThatStays(t *testing.T) {
	got := agent.Tidy("Sam")

	want := "A replaced section of a doc that stays is cut, never moved to history: git keeps it. Only a whole file moves to history."
	if !strings.Contains(got, want) {
		t.Errorf("Tidy() never says %q", want)
	}
}

// D9xyxn, D3xkyg: a move never names a spec, so a file an entry cites goes
// to history, never to specs/built/; and it is never deleted.
func TestTidyNeverMovesACitedFileToASpecOrDeletesIt(t *testing.T) {
	got := agent.Tidy("Sam")

	for _, want := range []string{
		"A move never goes to a spec, a session file or a report's file",
		"So a file an entry cites as evidence goes to history, never to specs/built/.",
		"If an entry cites it as evidence, it goes to the history folder instead, since a move never names a spec.",
		"Never delete a file an entry cites as evidence.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Tidy() never says %q", want)
		}
	}
	for _, line := range examples(got) {
		if to := decode(t, line).To; strings.HasPrefix(to, "specs/") {
			t.Errorf("Tidy()'s example %s moves a file to a spec", line)
		}
	}
}

// D539nk: a spec stays one file, and a build's own plans stay outside
// .ledger/.
func TestTidyKeepsASpecOneFileAndABuildsPlansOutsideTheRecord(t *testing.T) {
	got := agent.Tidy("Sam")

	for _, want := range []string{
		"one file, the work's index",
		"Choices a person agreed in the work's documents become that person's decisions",
		"The build's own plans, such as phase plans, change lists and runbooks, stay outside .ledger/",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Tidy() never says %q", want)
		}
	}
}

// D4rrfd, D9aa3p, D9xyxn: a moved entry of each kind, a file, a folder, a
// report and a commit, applying to what was recorded before it.
func TestTidyGivesAMovedEntryOfEachKindAndWhatItAppliesTo(t *testing.T) {
	got := agent.Tidy("Sam")

	var moves []example
	for _, line := range examples(got) {
		moves = append(moves, decode(t, line))
	}
	kinds := map[string]bool{}
	for _, m := range moves {
		switch {
		case m.Type != "moved":
			t.Errorf("Tidy() gives a %s example, want only moved entries", m.Type)
		case m.Commit != "":
			kinds["commit"] = true
		case strings.HasSuffix(m.Path, "/"):
			kinds["folder"] = true
		case record.IsReport(m.To):
			kinds["report"] = true
		default:
			kinds["file"] = true
		}
	}
	if len(kinds) != 4 {
		t.Errorf("Tidy() moves %v, want a file, a folder, a report and a commit", kinds)
	}
	want := "A move applies to what was recorded before it."
	if !strings.Contains(got, want) {
		t.Errorf("Tidy() never says %q", want)
	}
}

// examples are the entries text gives as examples, a line each.
func examples(text string) []string {
	var out []string
	for line := range strings.Lines(text) {
		if strings.HasPrefix(line, `{"type":`) {
			out = append(out, strings.TrimSuffix(line, "\n"))
		}
	}
	return out
}

// example is what these tests read of an example entry. Whether ledger add
// takes it is the cli package's tests' to say.
type example struct {
	Type    string   `json:"type"`
	Title   string   `json:"title"`
	Text    string   `json:"text"`
	Path    string   `json:"path"`
	Commit  string   `json:"commit"`
	To      string   `json:"to"`
	Commits []string `json:"commits"`
}

// decode is the example line, read.
func decode(t *testing.T, line string) example {
	t.Helper()
	var e example
	if err := json.Unmarshal([]byte(line), &e); err != nil {
		t.Fatalf("example %s doesn't decode: %v", line, err)
	}
	return e
}

// exampleOf is the example in text opening with opening, decoded.
func exampleOf(t *testing.T, text, opening string) example {
	t.Helper()
	for _, line := range examples(text) {
		if strings.HasPrefix(line, opening) {
			return decode(t, line)
		}
	}
	t.Fatalf("no example opens with %s", opening)
	return example{}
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

// whatGoesWhere is the practice's first section, as D7p9df words it.
const whatGoesWhere = `## What goes where
- Today's session file keeps the talk, written as it goes, at convenient points rather than every turn: the ideas, the options weighed, the leanings, yours included, and what was turned down. Most of what's said goes only there.
- Having the tools to record decisions is no reason to record one as you go. Decisions lock in as the talk converges. Read its frame, not only its words: while something is still being shaped, what's said about it is part of the shaping, however firmly it's put. That holds for your own calls as much as anyone's.
- Some things settle early, and are decisions from then. A change of mind later doesn't make recording them wrong: it's a new entry.
- A question goes in the record when the talk sets something aside to come back to, or when work waits on an answer. A point still open in the talk at hand stays in the session file.
- In the chat, talk about the product, and say what was recorded in a line, never a list.
`

// pointer is the line after the practice's opening that sends Claude to
// ledger agent for the rest (D7h2ug).
const pointer = "This is only the start of how to keep the record. Run `ledger agent` now and read all it prints: it is the whole practice, too long for this hook to show.\n"

func TestPracticeOpensWithWhatGoesWhereRightAfterItsOpeningParagraph(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	opening := "# How to keep the record\n\nThe design record lives in .ledger/: "
	_, after, ok := strings.Cut(got, "The project has no owner: its people are equals.\n\n")
	if !strings.HasPrefix(got, opening) || !ok || !strings.HasPrefix(after, whatGoesWhere+"\n## When the record needs migrating\n") {
		t.Errorf("Practice(Sam) =\n%s\nwant its opening paragraph, then %q as its first section", got, whatGoesWhere)
	}
}

func TestWhatGoesWhereNamesNoOneAndGivesNoExample(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	section := got[strings.Index(got, "## What goes where"):strings.Index(got, "## When the record needs migrating")]
	if strings.Contains(section, "Sam") || strings.Contains(section, "such as") || strings.Contains(section, "for example") {
		t.Errorf("Practice(Sam)'s What goes where names someone or gives an example:\n%s", section)
	}
}

func TestPracticeFlushesBeforeACompactionAndKeepsAnIdeaForLaterAsAQuestion(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	for _, want := range []string{
		"## When to record\n- Before a compaction, flush whatever has settled.\n- Pull before you record",
		"\n- An idea set aside for later is an open question, never a line in now.md.\n",
		"It says only what Sam said or agreed to.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Practice(Sam) never says %q", want)
		}
	}
	for _, gone := range []string{"Talk freely", "when Sam agrees it", "An idea not yet a thread", "still a position", "A hedge"} {
		if strings.Contains(got, gone) {
			t.Errorf("Practice(Sam) still says %q:\n%s", gone, got)
		}
	}
}

func TestOpeningIsThePracticeUpToWhatGoesWhereThenSendsClaudeToLedgerAgent(t *testing.T) {
	practice := agent.Practice("Sam", record.DefaultKinds())
	start, _, _ := strings.Cut(practice, "## When the record needs migrating")

	got := agent.Opening("Sam", record.DefaultKinds())

	if want := start + pointer; got != want {
		t.Errorf("Opening(Sam) =\n%s\nwant\n%s", got, want)
	}
}

func TestPracticeKeepsAnEncryptedRecordAsUsualAndALockedOneNotAtAll(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	for _, want := range []string{
		"In a project whose record is encrypted, the record is plain on disk: keep it as usual.",
		"When the summary says it is locked, tell Sam, do what its fix line says, and record nothing until it opens.",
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
		`For an earlier day, give the day too, as {"day":"2026-12-10","heading":"billing"}; for someone else's file, their name, as {"person":"Dana","heading":"billing"}.`,
		`"said":{"person":"Dana","heading":"billing"}`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Practice() never says %q", want)
		}
	}
}

func TestPracticeSaysOnceWhoWithdrawsAndKeepsAPersonsEntryAndEntriesPointBackToIt(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	want := "A keep or withdrawal is by Sam"
	if strings.Count(got, want) != 1 || strings.Count(got, "withdrawal of a person's") != 0 || strings.Contains(got, "A keep of a person's decision") {
		t.Errorf("Practice() =\n%s\nwant it to say once %q, and nowhere else who withdraws or keeps", got, want)
	}
	for _, back := range []string{`"Who speaks" says who withdraws it.`, `"Who speaks" says who keeps it.`} {
		if !strings.Contains(got, back) {
			t.Errorf("Practice() never says %q", back)
		}
	}
}

func TestPracticeStatesAgreementInWhoSpeaksAlone(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	whose := got[strings.Index(got, "## Whose decision it is"):]
	whose = whose[:strings.Index(whose, "\n## ")]
	if strings.Contains(whose, "agree entry") || strings.Contains(got, "A later yes") {
		t.Errorf("Practice()'s \"Whose decision it is\" states agreement again:\n%s", whose)
	}
}

func TestPracticeTellsPeopleFromContacts(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	want := `Every entry has "by": who said it, by name, or Claude. "for" names a person or Claude, "agreed" people, and "ask" and "from" contacts`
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
		{"the people topic", agent.People("")},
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

// D6863s: once a second person joins, pull requests come, so the people
// topic offers the check on them: at the join, on a plain record; on an
// encrypted one, by whoever grants the second person access, as github on
// changes access and needs a machine whose key opens the record.
func TestPeopleOffersTheCheckOnGitHubWhenASecondPersonCanOpenTheRecord(t *testing.T) {
	got := agent.People("Sam")

	for _, want := range []string{
		"When a second person joins a project whose record isn't encrypted and whose remote, origin, is on GitHub, offer Sam `ledger github on`",
		"Once a grant gives a second person access, on a project whose remote, origin, is on GitHub, offer Sam `ledger github on`",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("People() never says %q", want)
		}
	}
	_, granted, _ := strings.Cut(got, "## Access asked for and granted")
	granted, _, _ = strings.Cut(granted, "\n## ")
	if !strings.Contains(granted, "Once a grant gives a second person access") {
		t.Error("People() offers github on after a grant outside the section on access asked for and granted")
	}
}

// D7nsx4, D6863s: the encryption topic covers services, and turning the
// check on GitHub on and off.
func TestEncryptionCoversServicesAndTheCheckOnGitHub(t *testing.T) {
	got := agent.Encryption("Sam")

	for _, want := range []string{
		"## Services", "`ledger service add NAME KEY`", "## The check on GitHub", "`ledger github on`", "`ledger github off`",
		"with branches up to date before merging", "comes out of the default branch's required checks",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Encryption() never says %q", want)
		}
	}
}
