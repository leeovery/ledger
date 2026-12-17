package agent_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/agent"
	"github.com/leeovery/ledger/internal/record"
)

func TestPracticeNamesTheOwnerGiven(t *testing.T) {
	got := agent.Practice("Sam", record.DefaultKinds())

	if strings.Contains(got, "Lee") || !strings.Contains(got, "Sam is the owner") {
		t.Errorf("Practice(Sam) names Lee, or not Sam the owner:\n%s", got)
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

func TestPracticeKeepsPageSizesFromTheOwner(t *testing.T) {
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

func TestSpecNamesTheOwnerGivenAndLeavesNoPlaceholder(t *testing.T) {
	got := agent.Spec("Sam")

	if strings.Contains(got, "Lee") || !strings.Contains(got, "Sam is the owner") {
		t.Errorf("Spec(Sam) names Lee, or not Sam the owner:\n%s", got)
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
	got := agent.Brief(agent.Close{Owner: "Sam", Files: []string{".ledger/sessions/2026/12/01-p4tq8n.md", ".ledger/sessions/2026/12/02-p4tq8n.md"}})

	want := "Each session file, whole:\n- .ledger/sessions/2026/12/01-p4tq8n.md\n- .ledger/sessions/2026/12/02-p4tq8n.md\n"
	if !strings.Contains(got, want) || strings.Contains(got, "{") {
		t.Errorf("Brief(two files) =\n%s\nwant it to hold %q, and no placeholder", got, want)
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
		"When the summary above says the record is locked, tell Sam so, and record nothing until someone who can read it gives this machine's key access.",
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
