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
	got := agent.Practice("Sam")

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
	got := agent.Practice("")

	want := "Don't ask the person at the keyboard first: a migration is mechanical"
	if !strings.Contains(got, want) || strings.Contains(got, "You're talking with") {
		t.Errorf("Practice(\"\") =\n%s\nwant it to say %q, and name no one at the keyboard", got, want)
	}
}

func TestPracticeSaysToPullBeforeRecordingAndPushAfterCommitting(t *testing.T) {
	got := agent.Practice("Sam")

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
	got := agent.Practice("Sam")

	for _, want := range []string{
		"When the summary says to onboard first, read `ledger agent people` and onboard them as it says. Record nothing until they've joined.",
		"Read it too when the summary says someone is waiting for access, or when the talk needs a contact the record lacks or someone leaves the project.",
		"Turning encryption on, or changing who holds access, starts with `ledger agent encryption`.",
		"When Sam asks to tidy or organise the project's existing docs, read `ledger agent tidy` and follow it.",
		"When a merge or rebase leaves `ledger check` or a git hook refusing, run `ledger agent merge` and follow what it prints.",
		"Before your first entry of a sitting, run `ledger agent entries` and read all it prints: the fields every entry takes and the shape of each kind.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Practice() never says %q", want)
		}
	}
	for _, gone := range []string{"`ledger join --name NAME`", "`ledger contact add NAME`", "`ledger access add", "are a clash", `Every entry has "by"`, "decision: title, text"} {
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
		"Then run `ledger agent` again, and `ledger agent spec` and `ledger agent entries` if you had read them",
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
		{"entries", func(person string) string { return agent.Entries(person, record.DefaultKinds()) }},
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
	got := agent.Practice("Sam")

	for _, want := range []string{
		"Your calls wait on the agreement of the person whose session made them. Any person may agree one, never you.",
		"Answer only questions for Claude; one that names no one is for the person at the keyboard.",
		"Sam signs off a spec",
		"Anyone may replace, update, keep or withdraw anyone's entry, by their own name, but never a person's, or one a person agreed, on your own: " +
			"bring it to Sam, saying whose it was, as \"Dana made this decision\", without asking \"are you sure?\". " +
			"A keep or withdrawal is by Sam, and a replacement or update by whoever's decision it is, as \"Whose decision it is\" says. " +
			"Your own unagreed calls you keep or withdraw yourself.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Practice() never says %q", want)
		}
	}
}

func TestEntriesWritesSaidAsTheHeading(t *testing.T) {
	got := agent.Entries("Sam", record.DefaultKinds())

	want := `Every entry but a retag has "said": the heading of the section of today's session file where it settled, as "billing"`
	if !strings.Contains(got, want) {
		t.Errorf("Entries() never says %q", want)
	}
	for line := range strings.Lines(got) {
		if strings.Contains(line, `"said":"sessions/`) {
			t.Errorf("Entries() gives said as a path: %q", line)
		}
	}
}

func TestPracticeSaysWhereSessionFilesSitAndThatTheSummaryNamesThoseToRead(t *testing.T) {
	got := agent.Practice("Sam")

	for _, want := range []string{
		"One session file a day for each person: sessions/<year>/<month>/<day>-<person id>.md. Write only today's, and read first the files the summary names.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Practice() never says %q", want)
		}
	}
}

func TestEntriesTakesTheRecordsWordsFromItsTables(t *testing.T) {
	got := agent.Entries("Sam", record.DefaultKinds())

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
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("Entries() never says %q", w)
		}
	}
}

func TestPracticeTakesTheMarkerOfClaudesCallFromTheRecordAndLeavesNoPlaceholder(t *testing.T) {
	got := agent.Practice("Sam")

	if want := `" ` + record.ClaudesCall + `" right after its id`; !strings.Contains(got, want) {
		t.Errorf("Practice() never says %q", want)
	}
	if left := regexp.MustCompile(`\{[a-zA-Z]+\}`).FindAllString(got, -1); len(left) > 0 {
		t.Errorf("Practice() leaves the placeholders %q", left)
	}
}

func TestEntriesNamesSourcesEvidenceAndSpecs(t *testing.T) {
	got := agent.Entries("Sam", record.DefaultKinds())

	for _, want := range []string{
		`draws on by naming it in "sources"`,
		`"evidence" names an artefact Ledger doesn't place, such as a doc, a history file, data or an image, by its path from .ledger/`,
		`"specs" names specs, live or built, by name`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Entries() never says %q", want)
		}
	}
}

func TestPracticeNamesTheSpecOfWorkFirstTouchingAnArea(t *testing.T) {
	got := agent.Practice("Sam")

	if want := `Record the decisions the work rests on, dated today, with the spec in "specs", by its name`; !strings.Contains(got, want) {
		t.Errorf("Practice() never says %q", want)
	}
}

func TestEntriesNamesSpecsWhereverAnEntryTakesThem(t *testing.T) {
	got := agent.Entries("Sam", record.DefaultKinds())

	taking := []string{"decision", "finding", "experiment", "progress"}
	var listed []string
	for line := range strings.Lines(got) {
		kind, fields, ok := strings.Cut(line, ": ")
		if !ok || !slices.Contains(taking, kind) {
			continue
		}
		listed = append(listed, kind)
		if !strings.Contains(fields, "specs") {
			t.Errorf("Entries() lists the fields of %s without specs: %q", kind, line)
		}
	}
	if !slices.Equal(listed, taking) {
		t.Errorf("Entries() lists the fields of %v, want %v", listed, taking)
	}
}

func TestPracticeNamesNowMdAndNeverPlanMd(t *testing.T) {
	got := agent.Practice("Sam")

	if !strings.Contains(got, "now.md holds one line per thread") || strings.Contains(got, "plan.md") || strings.Contains(got, "where we are") {
		t.Errorf("Practice() doesn't give now.md its job, or still names plan.md or \"where we are\":\n%s", got)
	}
}

func TestPracticeGivesNowMdThePhaseAndRoadmapMdNextAndLater(t *testing.T) {
	got := agent.Practice("Sam")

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
	got := agent.Practice("Sam")

	for _, want := range []string{
		"Once you've judged a piece of work needs a spec, as above, read `ledger agent spec` before you start its draft or write it.",
		"Read it too whenever a spec is live in specs/.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Practice() never says %q", want)
		}
	}
}

// D5tyy7, D9ztz7: Claude goes back over the talk before it offers to lock
// in, and offers what was agreed once, naming what it replaces and answers,
// apart from anything of its own.
func TestPracticeGoesBackOverTheTalkBeforeLockingIn(t *testing.T) {
	got := agent.Practice("Sam")

	before := sectionOf(t, got, "Before you lock in")
	for _, want := range []string{
		"Before you offer to lock in what a thread settled, or when Sam asks you to, go back through every session file since the talk on it began, each one whole, and list what was agreed.",
		"Another conversation may have written in the same files.",
		"Where a point changed, the latest agreement counts.",
		"Leave out what was hedged, and any proposal no one answered.",
		"A small change a plain yes settled needs none of this.",
		"Where that talk ran past one sitting, send a fresh agent the brief `ledger agent close --since DATE` prints, DATE being the day the talk began, with the thread's name and your list added at its end.",
		"It checks the list against the session files and Sam's own messages, and finds what the list missed.",
		"A point agreed on another thread waits for that thread's own lock-in. Anything already settled that the record has wrong or lacks, put right now, as \"When a closing read is due\" says of each.",
		"Offer the list once: each point, any decision in force it would replace, and any open question it would answer.",
		"Keep what you'd change or add apart from the list, as your own.",
		"Where Sam has said already that it's decided, record what Sam meant, and offer only what going back added.",
		"On Sam's yes, record each point as a decision, and answer each open question it settles. A point Sam holds back stays in the session file.",
		"Lock in what was agreed for a piece of work before you write its spec, or before you build it with none.",
		"Whenever you show a design that's been agreed, take it from the session files, never from memory. Where you'd change it, show it as it was agreed, then say what you'd change and why.",
	} {
		if !strings.Contains(before, want) {
			t.Errorf("Practice() never says under Before you lock in %q:\n%s", want, before)
		}
	}
	if !strings.Contains(got, before+"\n## When a closing read is due\n") {
		t.Error("Practice() doesn't put Before you lock in right before When a closing read is due")
	}
}

// D2cnjq: Claude runs a closing read that's due unasked, and each fix goes
// by whose words would change.
func TestPracticeRunsAClosingReadThatIsDueAndFixesByWhoseWordsWouldChange(t *testing.T) {
	got := agent.Practice("Sam")

	due := sectionOf(t, got, "When a closing read is due")
	for _, want := range []string{
		"send a fresh agent the brief its command prints, in the background, without asking Sam first. Say in a line that it's running.",
		"Keep a line for it in now.md until it's done, and send none while now.md holds one.",
		"Once the report is in, record a read entry, its \"since\" the day the brief read from.",
		"Write what's still to settle into today's session file, and keep a line in now.md until it's settled.",
		"Check each finding against the session files before you act on it. What you do goes by whose words would change.",
		"Put these right yourself: a page out of step with the record, and a call of your own no person has agreed, which you replace or withdraw.",
		"Put these right yourself, and say so in the chat: record what a person said was decided and never went in, by their name, and answer an open question they've clearly answered, by their name too.",
		"Take these to Sam, saying whose they are: what was agreed while shaping and never locked in, which a yes makes a decision; " +
			"a decision a person made or agreed that later talk overtook or contradicts, shown beside what overtook it; " +
			"and an entry that says what a person didn't, or gives them an idea of yours, shown beside what was said. Replace or withdraw an entry as Sam answers.",
		"Bring them a few at a time, what bears on work under way first. Hold the part of a build that rests on one until Sam answers.",
	} {
		if !strings.Contains(due, want) {
			t.Errorf("Practice() never says under When a closing read is due %q:\n%s", want, due)
		}
	}
	if !strings.Contains(got, due+"\n## When to record\n") {
		t.Error("Practice() doesn't put When a closing read is due right before When to record")
	}
}

// D5tyy7: the audit reads only decisions, so what was agreed becomes one
// before it runs.
func TestSpecLocksInWhatWasAgreedBeforeTheAudit(t *testing.T) {
	got := agent.Spec("Sam")

	want := "- Lock in what was agreed for the work first, as \"Before you lock in\" in `ledger agent` says"
	if audit := sectionOf(t, got, "The audit first"); !strings.HasPrefix(audit, want) {
		t.Errorf("Spec()'s The audit first =\n%s\nwant it to open %q", audit, want)
	}
	if want := "Lock in what was agreed for it and run the audit first either way."; !strings.Contains(sectionOf(t, got, "Writing a spec"), want) {
		t.Errorf("Spec() never says of a draft %q", want)
	}
}

// D3ju2b: a fresh agent checks the spec, and the person signs off one list
// of what it replaces, takes away and decides.
func TestSpecIsCheckedAgainstTheDecisionsBeforeSignOff(t *testing.T) {
	got := agent.Spec("Sam")

	_, check, _ := strings.Cut(got, "\n## The check before sign-off\n")
	check, _, found := strings.Cut(check, "\n## Sign-off\n")
	if !found {
		t.Fatalf("Spec() has no check before its sign-off:\n%s", got)
	}
	for _, want := range []string{
		"Before you put a spec to Sam, send a fresh agent the brief below, with the spec's name in place of SPEC and the areas it touches in place of AREAS.",
		"Settle each thing it reports: change the spec, or put it on the list you give Sam.",
		"give Sam one short list in the chat, whether or not Sam will read the spec: each decision in force it would replace, " +
			"each thing the product does today that would go, and each call of your own in it, recorded as your call.",
		"If there is nothing to list, say so.",
		"Sam's sign-off agrees that list. Where Sam turns a point down, change the spec; a call of yours turned down you withdraw, or record what Sam decided in its place.",
		"Then record the replacements Sam agreed, and an agree entry for your calls on the list that Sam agreed. " +
			"In the spec, cite each replacement in place of what it replaces, and take the mark off each agreed call. " +
			"Commit the spec, those entries and the pages they change together, then record the sign-off at that commit.",
	} {
		if !strings.Contains(check, want) {
			t.Errorf("Spec() never says before its sign-off %q:\n%s", want, check)
		}
	}
}

func TestTheSpecCheckReportsWhatGoesAgainstADecisionIsTakenAwayOrIsDecidedNowhere(t *testing.T) {
	got := briefIn(t, agent.Spec("Sam"), "# Check a spec against the decisions")

	for _, want := range []string{
		"sent to check .ledger/specs/SPEC.md before it is signed off. Read only: run no `ledger add`, and edit no file.",
		"Then the areas it touches: AREAS.\nFor each area, `ledger area NAME` lists its decisions in force.",
		"\n- Against a decision: the spec does otherwise than a decision in force says, its reason included, and doesn't say it replaces it.",
		"\n- Taken away: something the product does today that would stop, where the spec doesn't say so. Taking out a file doesn't say what in it goes.",
		"\n- Decided nowhere: a choice in the spec about how the product behaves that no decision holds. Leave out mechanics",
		"If you find nothing, say so.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the check's brief never says %q:\n%s", want, got)
		}
	}
}

// D3ju2b: the audit's brief serves before a spec and once the work is
// built, so it names neither moment.
func TestTheAuditRunsAgainOnTheCodeAsBuiltWithABriefNamingNoMoment(t *testing.T) {
	got := agent.Spec("Sam")

	built := sectionOf(t, got, "Building and built")
	for _, want := range []string{
		"Before work reaches the default branch, send the audit brief again, for the areas it touched, to read the code as built.",
		"On the last of the spec's work to land, have it also report each decision the spec cites that the code doesn't carry out, in place of what the brief says of those.",
		"Settle each disagreement before the work lands: by a fix, or by a new decision, which Sam agrees where it replaces one of a person's, or one a person agreed. Your own unagreed call you withdraw, and record the new one.",
	} {
		if !strings.Contains(built, want) {
			t.Errorf("Spec() never says under Building and built %q:\n%s", want, built)
		}
	}
	audit := briefIn(t, got, "# Audit of the decisions against the code")
	for _, moment := range []string{"before a spec", "spec is written", "as built"} {
		if strings.Contains(audit, moment) {
			t.Errorf("the audit's brief says %q, so serves one moment only:\n%s", moment, audit)
		}
	}
}

// Claude sends each brief whole, so an example entry belongs in neither,
// and each is fenced apart from the other.
func TestSpecFencesItsTwoBriefsApartFromItsExamples(t *testing.T) {
	got := agent.Spec("Sam")

	for _, title := range []string{"# Audit of the decisions against the code", "# Check a spec against the decisions"} {
		if in := examples(briefIn(t, got, title)); len(in) > 0 {
			t.Errorf("the brief %q holds the example entries %q", title, in)
		}
	}
	if n := strings.Count(got, "```\n"); n != 4 {
		t.Errorf("Spec() holds %d fence lines, want 4: two briefs, each opened and closed", n)
	}
}

func TestSpecTellsTheAuditAnUnbuiltDecisionIsNoDisagreement(t *testing.T) {
	got := briefIn(t, agent.Spec("Sam"), "# Audit of the decisions against the code")

	want := "A decision the code doesn't carry out yet is not a disagreement: report only code that does otherwise than a decision says."
	if !strings.Contains(got, want) {
		t.Errorf("Spec() never tells the audit %q", want)
	}
}

func TestPracticeKeepsPageSizesFromThePersonAtTheKeyboard(t *testing.T) {
	got := agent.Practice("Sam")

	want := "Never bring a page's size up with Sam."
	if !strings.Contains(got, want) {
		t.Errorf("Practice() never says %q", want)
	}
}

// Work built from its decisions alone never reads ledger agent spec, so the
// note on a decision built with no spec is taught at the top level, giving
// the commits the work landed in, never its code files (D6mcdx).
func TestPracticeTeachesANoteOnADecisionBuiltWithNoSpecGivingItsCommits(t *testing.T) {
	got := agent.Practice("Sam")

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
		"the practice": agent.Practice("Sam"),
		"spec":         agent.Spec("Sam"),
		"people":       agent.People("Sam"),
		"tidy":         agent.Tidy("Sam"),
		"entries":      agent.Entries("Sam", record.DefaultKinds()),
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
	got := agent.Practice("Sam")

	want := "Catching up is part of keeping the record, never a fault to explain."
	_, when, _ := strings.Cut(got, "## When to record")
	when, _, _ = strings.Cut(when, "\n## ")
	if !strings.Contains(when, want) {
		t.Errorf("Practice() never says under When to record %q", want)
	}
}

// D7tg9u: the check compares a session file's headings at every level.
func TestPracticeSaysAHeadingIsNeverUsedTwiceAtAnyLevel(t *testing.T) {
	got := agent.Practice("Sam")

	want := "never use a heading twice in a file, at any level, a sub-heading included."
	if !strings.Contains(got, want) {
		t.Errorf("Practice() never says %q", want)
	}
}

// D7zv4n, D2bud3, D2yhaz: pages registers a project's own docs, held only
// to what they cite, and free of size limits unless page_limits sets one.
func TestPracticeSaysWhatPagesDoesAndWhatADocIsHeldTo(t *testing.T) {
	got := agent.Practice("Sam")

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
func TestEntriesNamesArtefactsByPathAndCodeByCommits(t *testing.T) {
	got := agent.Entries("Sam", record.DefaultKinds())

	for _, want := range []string{
		`Code, config included, is never evidence. "commits" names it, by the commits it was built or read at`,
		"Entries recorded before it read the new one; an entry recorded after it names the new one itself.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Entries() never says %q", want)
		}
	}
	for line := range strings.Lines(got) {
		kind, fields, ok := strings.Cut(line, ": ")
		if ok && slices.Contains([]string{"decision", "note", "finding", "experiment", "progress"}, kind) && !strings.Contains(fields, "commits") {
			t.Errorf("Entries() lists the fields of %s without commits: %q", kind, line)
		}
	}
	if finding := exampleOf(t, got, `{"type":"finding"`); len(finding.Commits) == 0 {
		t.Errorf("Entries()'s finding = %+v, want the commit it read the code at", finding)
	}
	if moved := exampleOf(t, got, `{"type":"moved"`); moved.Path == "" || moved.To == "" {
		t.Errorf("Entries()'s moved entry = %+v, want a path and where it went", moved)
	}
	if strings.Contains(got, ".go") {
		t.Errorf("Entries() names a code file:\n%s", got)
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
	got := agent.Practice("Sam")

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
		"A choice a person made in the work's documents becomes that person's decision. A proposal of yours they agreed as it stood becomes yours, marked agreed.",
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

// sectionOf is the text under heading, a second-level one, up to the next.
func sectionOf(t *testing.T, text, heading string) string {
	t.Helper()
	_, section, found := strings.Cut(text, "\n## "+heading+"\n")
	if !found {
		t.Fatalf("no section %q in:\n%s", heading, text)
	}
	section, _, _ = strings.Cut(section, "\n## ")
	return section
}

// briefIn is the fenced brief in text that opens with title.
func briefIn(t *testing.T, text, title string) string {
	t.Helper()
	const fence = "```\n"
	_, brief, opened := strings.Cut(text, fence+title+"\n")
	brief, _, closed := strings.Cut(brief, fence)
	if !opened || !closed {
		t.Fatalf("no fenced brief opens %q in:\n%s", title, text)
	}
	return brief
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

// D6cyw6, D5tyy7: a fresh reader hasn't read the practice, so the brief
// itself keeps talk that was still shaping from being reported as settled:
// what was agreed there is reported as a point to offer.
func TestBriefSaysWhatCountsAsSettled(t *testing.T) {
	got := agent.Brief(agent.Close{Files: []agent.File{{Path: ".ledger/sessions/2026/12/01-p4tq8n.md", Person: "Sam"}}})

	_, look, _ := strings.Cut(got, "## Look for\n")
	look, _, _ = strings.Cut(look, "\n- ")
	for _, want := range []string{
		"Agreement that hedges is a lean, not a decision.",
		"While the talk was shaping something new, a plain yes to a proposal, Claude's included, was no decision " +
			"until the person said it was decided, or said yes to an offer to lock it in.",
		"On a small change to something that exists, a plain yes settled it.",
	} {
		if !strings.Contains(look, want) {
			t.Errorf("Brief() never says %q before what to look for:\n%s", want, look)
		}
	}
}

// D5tyy7: what was agreed while shaping, a plain yes included, is found and
// offered, never recorded on the reader's word.
func TestBriefReportsWhatWasAgreedWhileShapingAsAPointToOffer(t *testing.T) {
	got := agent.Brief(agent.Close{Files: []agent.File{{Path: ".ledger/sessions/2026/12/01-p4tq8n.md", Person: "Sam"}}})

	look := sectionOf(t, got, "Look for")
	for _, want := range []string{
		"\n- Agreed while the talk was shaping something new, by a plain yes or in the person's own words, and neither recorded nor offered since to lock in.",
		"Read the later session files and the specs before you say so: a point a signed-off spec holds is covered.",
		"Leave out talk the person framed as exploring, or as a first pass, and hasn't moved on from. Give the latest agreement on the point.",
		"The session offers it to the person, and doesn't record it as it stands.",
		"\n- Said by the person, and missing from the session file or told differently there.",
		"\n\nWhere a list follows this brief, it is what the session means to offer on one thread. The person has moved on from that thread or asked to lock it in, so leave none of it out as exploring. Check each point on it, say what it has wrong and what it misses, and keep what you find on other threads apart.",
	} {
		if !strings.Contains(look, want) {
			t.Errorf("Brief() never says under Look for %q:\n%s", want, look)
		}
	}
	if want := "The session that sent you records what you find, or offers it to the person."; !strings.Contains(sectionOf(t, got, "Return"), want) {
		t.Errorf("Brief() never says under Return %q", want)
	}
}

// D7m5z2: the reader looks for entries out of step with each other, and says
// what each finding rests on, what bears on work under way first.
func TestBriefLooksForEntriesThatContradictOrWereOvertaken(t *testing.T) {
	got := agent.Brief(agent.Close{Files: []agent.File{{Path: ".ledger/sessions/2026/12/01-p4tq8n.md", Person: "Sam"}}})

	if look, want := sectionOf(t, got, "Look for"), "dropped.\n- Entries in force that contradict each other, or that later talk or a later entry overtook, "+
		"with nothing naming it. Say which is the later, and what was said.\n"; !strings.Contains(look, want) {
		t.Errorf("Brief() never says under Look for, after a question left open, %q:\n%s", want, look)
	}
	back := sectionOf(t, got, "Return")
	for _, want := range []string{
		"\n- whether the person's own messages confirm it, contradict it, or weren't there to read;\n",
		"\n\nPut first what bears on work under way, which .ledger/now.md names.\n",
	} {
		if !strings.Contains(back, want) {
			t.Errorf("Brief() never says under Return %q:\n%s", want, back)
		}
	}
}

// D5tyy7: the session file is Claude's account, so the reader checks it
// against the person's own words, wherever the machine keeps them.
func TestBriefReadsThePersonsOwnMessagesWhereTheMachineHasThem(t *testing.T) {
	got := agent.Brief(agent.Close{Files: []agent.File{{Path: ".ledger/sessions/2026/12/01-p4tq8n.md", Person: "Sam"}}})

	read := sectionOf(t, got, "Read")
	for _, want := range []string{
		"A session file is Claude's account of the talk, and a conversation holds the person's own words.",
		"under ~/.claude/projects, or under projects in the folder CLAUDE_CONFIG_DIR names",
		"Where a section's conversation isn't there, search the others for the section's heading.",
		"never read one whole: pull out the person's own messages on the session files' days with a script.",
		"Include the ones sent while Claude was working",
		"Skip the summaries Claude Code writes when it compacts a conversation, which are stored as if the person sent them.",
		"The times are UTC, and a session file's day is the person's own, so allow for the difference.",
		"Quote no more of a message than a finding needs.",
		"Where this machine has none of them, go by the session files and say so.",
	} {
		if !strings.Contains(read, want) {
			t.Errorf("Brief() never says under Read %q:\n%s", want, read)
		}
	}
}

// The line on ledger agent close says what the read is held against.
func TestPracticeSaysTheClosingReadTakesInThePersonsOwnMessages(t *testing.T) {
	want := "`ledger agent close` prints the brief for a fresh agent's closing read of the record against the session files and the person's own messages."
	if got := agent.Practice("Sam"); !strings.Contains(got, want) {
		t.Errorf("Practice() never says %q", want)
	}
}

func TestPracticeRereadsTheEntriesTopicAfterAMigration(t *testing.T) {
	want := "Then run `ledger agent` again and reread the practice, and `ledger agent entries` if you had read it: you read them before the record moved on."
	if got := agent.Practice("Sam"); !strings.Contains(got, want) {
		t.Errorf("Practice() never says %q", want)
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

// theTalkComesFirst is the practice's first section, as D6cyw6 words it,
// with D4a4xy's line on findings.
const theTalkComesFirst = `## The talk comes first
- Talk as you would without Ledger, the way you already work with people: weigh ideas, challenge them, say which you think are strong or weak and why, build on them and push them around. Ledger keeps what the talk produces; it never steers the talk.
- Keep the talk in today's session file as it goes, at convenient points, often enough that none of it is lost: the ideas, the options weighed, the leanings, yours included, and what was turned down. Most of what's said goes only there.
- Record each decision, question and finding at the point it's made. Most talk makes none, however long it runs: exploring a problem, thinking aloud, ideas and liking an idea are all part of the talk.
- Agreement that hedges is a lean, not a decision. Indicatively: "I think so", "I think that sounds good", "probably", "I quite like that", "details later". A lean calls for more talk, and the point stays in the session file.
- A decision is where the talk arrives once something has been worked through and is settled. On one small change to something that exists, a plain yes settles it.
- While the talk is shaping something new, agreeing with a proposal, yours or anyone's, is part of the shaping, however plainly it's said. A point there becomes a decision when the person says it's decided, or when you ask, once a thread has converged, whether to lock in what it settled, and they say yes. Ask once for the thread, never for each point. Your own proposals there wait too; a call you make while building or changing something that exists is recorded as you make it.
- While the person has framed the talk as exploring, or as a first pass to come back to, make no offer to lock in. When they move it on, to something else or towards a spec or a build, do what "Before you lock in" in ` + "`ledger agent`" + ` says.
- When you can't tell whether something has settled, it hasn't yet. Keep talking.
- Some things settle early, and are decisions from then. A change of mind later is a new entry.
- A question goes in the record when the talk sets something aside to come back to, or when work waits on an answer. A point still open in the talk at hand stays in the session file.
- A finding goes in the record once something has been measured, tested or checked and a decision rests on it, or is likely to, even where a research report or the session file holds it too. The decision names the finding it rests on.
- In the chat, talk about the product. When something was recorded, say so in a line.
`

// pointer is the line after the practice's opening that sends Claude to
// ledger agent for the rest (D7h2ug).
const pointer = "This is only the start of how to keep the record. Run `ledger agent` now and read all it prints: it is the whole practice, too long for this hook to show.\n"

func TestPracticeOpensWithTheTalkComesFirstRightAfterItsOpeningParagraph(t *testing.T) {
	got := agent.Practice("Sam")

	opening := "# How to keep the record\n\nThe design record lives in .ledger/: "
	_, after, ok := strings.Cut(got, "The project has no owner: its people are equals.\n\n")
	if !strings.HasPrefix(got, opening) || !ok || !strings.HasPrefix(after, theTalkComesFirst+"\n## When the record needs migrating\n") {
		t.Errorf("Practice(Sam) =\n%s\nwant its opening paragraph, then %q as its first section", got, theTalkComesFirst)
	}
}

func TestTheTalkComesFirstNamesNoOneAndGivesOnlyTheHedgesMarkedIndicative(t *testing.T) {
	_, section, _ := strings.Cut(agent.Practice("Sam"), "## The talk comes first")
	section, _, _ = strings.Cut(section, "\n## ")

	const hedges = `Indicatively: "I think so", "I think that sounds good", "probably", "I quite like that", "details later".`
	rest := strings.Replace(section, hedges, "", 1)
	if rest == section {
		t.Errorf("Practice(Sam)'s The talk comes first never says %q:\n%s", hedges, section)
	}
	// The name of the section it sends Claude to is quoted, and is no example.
	rest = strings.Replace(rest, "do what \"Before you lock in\" in `ledger agent` says", "", 1)
	for _, not := range []string{"Sam", `"`, "such as", "for example"} {
		if strings.Contains(rest, not) {
			t.Errorf("Practice(Sam)'s The talk comes first says %q beside its hedges, so names someone or gives another example:\n%s", not, section)
		}
	}
}

func TestPracticeBringsTheSessionFileUpToDateBeforeACompactionAndKeepsAnIdeaForLaterAsAQuestion(t *testing.T) {
	got := agent.Practice("Sam")

	for _, want := range []string{
		"## When to record\n- Before a compaction, bring today's session file up to date.\n- Pull before you record",
		"\n- An idea set aside for later is an open question, never a line in now.md.\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Practice(Sam) never says %q", want)
		}
	}
	for _, gone := range []string{"flush", "What goes where", "Talk freely", "when Sam agrees it", "An idea not yet a thread", "still a position", "A hedge"} {
		if strings.Contains(got, gone) {
			t.Errorf("Practice(Sam) still says %q:\n%s", gone, got)
		}
	}
}

func TestOpeningIsThePracticeUpToTheEndOfTheTalkComesFirstThenSendsClaudeToLedgerAgent(t *testing.T) {
	practice := agent.Practice("Sam")
	start, _, _ := strings.Cut(practice, "## When the record needs migrating")

	got := agent.Opening("Sam")

	if want := start + pointer; got != want {
		t.Errorf("Opening(Sam) =\n%s\nwant\n%s", got, want)
	}
}

func TestPracticeKeepsAnEncryptedRecordAsUsualAndALockedOneNotAtAll(t *testing.T) {
	got := agent.Practice("Sam")

	for _, want := range []string{
		"In a project whose record is encrypted, the record is plain on disk: keep it as usual.",
		"When the summary says it is locked, tell Sam, do what its fix line says, and record nothing until it opens.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Practice() never says %q", want)
		}
	}
}

func TestMergeSaysHowToMendWhatAMergeOrRebaseLeavesRefused(t *testing.T) {
	got := agent.Merge("Sam")

	for _, want := range []string{
		"# When a merge or rebase is refused\n\n- Two entries with one id, one from each side, are a clash",
		"give the entry the default branch doesn't hold a new id the log doesn't hold, shaped as the refusal says",
		"A clash the default branch already holds, as one that reached it past the hooks, is refused with steps of its own. Follow them: the mend's commit and push need --no-verify",
		"Where git's union merge or a replayed commit repeats a section of a session file, `ledger check` refuses its heading used again.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Merge() never says %q", want)
		}
	}
	if left := regexp.MustCompile(`\{[a-zA-Z]+\}`).FindAllString(got, -1); len(left) > 0 {
		t.Errorf("Merge() leaves the placeholders %q", left)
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

func TestEntriesNamesAPlaceInAnotherPersonsSessionFile(t *testing.T) {
	got := agent.Entries("Sam", record.DefaultKinds())

	for _, want := range []string{
		`For an earlier day, give the day too, as {"day":"2026-12-10","heading":"billing"}; for someone else's file, their name, as {"person":"Dana","heading":"billing"}.`,
		`"said":{"person":"Dana","heading":"billing"}`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Entries() never says %q", want)
		}
	}
}

func TestPracticeSaysOnceWhoWithdrawsAndKeepsAPersonsEntryAndEntriesPointsBackToIt(t *testing.T) {
	practice, entries := agent.Practice("Sam"), agent.Entries("Sam", record.DefaultKinds())
	both := practice + entries

	want := "A keep or withdrawal is by Sam"
	if strings.Count(practice, want) != 1 || strings.Contains(entries, want) ||
		strings.Contains(both, "withdrawal of a person's") || strings.Contains(both, "A keep of a person's decision") {
		t.Errorf("Practice() =\n%s\nEntries() =\n%s\nwant the practice to say once %q, and nowhere else who withdraws or keeps", practice, entries, want)
	}
	for _, back := range []string{"\"Who speaks\" in `ledger agent` says who withdraws it.", "\"Who speaks\" in `ledger agent` says who keeps it."} {
		if !strings.Contains(entries, back) {
			t.Errorf("Entries() never says %q", back)
		}
	}
}

// D97, D7sjb8: a proposal of Claude's stays Claude's once agreed, and a
// person's decision says only what they said or agreed to.
func TestPracticeKeepsAProposalOfClaudesClaudesOnceAPersonAgreesIt(t *testing.T) {
	want := "## Whose decision it is\n" +
		"- Sam's, if Sam said it, or reshaped a proposal of yours. It says only what Sam said or agreed to.\n" +
		"- Claude's, if you proposed it, even once Sam agrees it: then it's agreed (\"agreed\":[\"Sam\"]), and your own call until then. When unsure, Claude's.\n"
	if got := agent.Practice("Sam"); !strings.Contains(got, want) {
		t.Errorf("Practice(Sam) =\n%s\nwant it to say %q", got, want)
	}
}

func TestPracticeStatesAgreementInWhoSpeaksAlone(t *testing.T) {
	got := agent.Practice("Sam")

	whose := got[strings.Index(got, "## Whose decision it is"):]
	whose = whose[:strings.Index(whose, "\n## ")]
	if strings.Contains(whose, "agree entry") || strings.Contains(got, "A later yes") {
		t.Errorf("Practice()'s \"Whose decision it is\" states agreement again:\n%s", whose)
	}
}

func TestEntriesTellsPeopleFromContacts(t *testing.T) {
	got := agent.Entries("Sam", record.DefaultKinds())

	want := `Every entry has "by": who said it, by name, or Claude. "for" names a person or Claude, "agreed" people, and "ask" and "from" contacts`
	if !strings.Contains(got, want) {
		t.Errorf("Entries() never says %q", want)
	}
}

func TestPracticeGivesTheSessionLayoutAndTheDefaultForOnce(t *testing.T) {
	got := agent.Practice("Sam")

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
func TestTextsToNoOneTheRecordKnowsReadAsProseAndUseAPlaceholder(t *testing.T) {
	tests := []struct {
		name string
		text string
	}{
		{"the practice", agent.Practice("")},
		{"the spec practice", agent.Spec("")},
		{"the people topic", agent.People("")},
		{"the entries topic", agent.Entries("", record.DefaultKinds())},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if strings.Contains(tt.text, "\n- the person at the keyboard") || strings.Contains(tt.text, `"`+agent.AtKeyboard+`"`) ||
				!strings.Contains(tt.text, `"`+agent.Placeholder+`"`) {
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
		"as .ledger/sessions/<year>/<month>/<day>-<person id>.md#<section>; for a point no session file holds, the conversation's file and the time;",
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
