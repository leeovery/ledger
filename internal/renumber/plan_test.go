package renumber

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

const (
	said        = "sessions/2026-12-01.md#the-ipad-key"
	sessionPath = ".ledger/sessions/2026-12-01.md"
	productPath = ".ledger/product.md"
)

func rules(t *testing.T) record.Rules {
	t.Helper()
	r, err := record.NewRules("Lee", nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// line is a line of the log: an entry of this type and id, by Lee, with
// these fields after, each a name then its value as JSON, in the order the
// log keeps them. A name given again takes the later value, in the earlier
// place.
func line(kind, id string, fields ...string) string {
	fields = append([]string{"id", fmt.Sprintf("%q", id), "date", `"2026-12-01"`, "by", `"Lee"`, "said", fmt.Sprintf("%q", said)}, fields...)
	names := []string{"type"}
	values := map[string]string{"type": fmt.Sprintf("%q", kind)}
	for i := 0; i+1 < len(fields); i += 2 {
		if _, ok := values[fields[i]]; !ok {
			names = append(names, fields[i])
		}
		values[fields[i]] = fields[i+1]
	}
	parts := make([]string, len(names))
	for i, name := range names {
		parts[i] = fmt.Sprintf("%q:%s", name, values[name])
	}
	return "{" + strings.Join(parts, ",") + "}\n"
}

func dec(id string, fields ...string) string {
	return line("decision", id, append([]string{"area", `"a"`, "title", `"t"`, "text", `"x"`}, fields...)...)
}

func question(id string, fields ...string) string {
	return line("question", id, append([]string{"area", `"a"`, "text", `"t"`}, fields...)...)
}

// mainLog is what the default branch holds: D1, D2 and Q1.
var mainLog = dec("D1") + dec("D2", "title", `"main's"`) + question("Q1")

// plan renumbers log against base, the default branch's log, with Lee the
// owner.
func plan(t *testing.T, base, log string) (Result, error) {
	t.Helper()
	return Plan(Input{Rules: rules(t), Branch: "origin/main", BaseLog: []byte(base), Log: []byte(log)})
}

func TestPlanGivesTheBranchsEntriesTheNextFreeIDsAndRewritesEachMention(t *testing.T) {
	branch := dec("D2", "title", `"The branch's, after D1"`, "relies_on", `["D1"]`) +
		dec("D3", "why", `"D2 says so."`, "relies_on", `["D2"]`) +
		question("Q1", "related", `["D3","D2"]`) +
		line("answer", "Q1", "decision", `"D3"`) +
		line("note", "Q1", "text", `"Not main's D2 or Q1, which this branch never saw."`)

	got, err := plan(t, mainLog, mainLog+branch)
	if err != nil {
		t.Fatalf("Plan() error = %v", err)
	}

	moved := []record.Renumbered{{From: "D2", To: "D3"}, {From: "D3", To: "D4"}, {From: "Q1", To: "Q2"}}
	wantLog := mainLog +
		dec("D3", "title", `"The branch's, after D1"`, "relies_on", `["D1"]`) +
		dec("D4", "why", `"D3 says so."`, "relies_on", `["D3"]`) +
		question("Q2", "related", `["D4","D3"]`) +
		line("answer", "Q2", "decision", `"D4"`) +
		line("note", "Q2", "text", `"Not main's D3 or Q2, which this branch never saw."`)
	want := Result{
		Moved: moved,
		Changes: []Change{
			{File: project.LogPath, Line: 4, Moved: moved[:1]},
			{File: project.LogPath, Line: 5, Moved: moved[:2]},
			{File: project.LogPath, Line: 6, Moved: moved},
			{File: project.LogPath, Line: 7, Moved: moved[1:]},
			{File: project.LogPath, Line: 8, Moved: []record.Renumbered{moved[0], moved[2]}},
		},
		Log: []byte(wantLog),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Plan() =\n%+v\nwant\n%+v\nthe log reads\n%s", got, want, got.Log)
	}
}

func TestPlanRenumbersWhatAKeepKeepsAndWhatItReliesOn(t *testing.T) {
	branch := dec("D2", "title", `"The branch's"`) +
		dec("D3", "title", `"The branch's next"`) +
		line("keep", "D2", "relies_on", `["D3","D1"]`) +
		line("keep", "D1", "relies_on", `["D3"]`)

	got, err := plan(t, mainLog, mainLog+branch)
	if err != nil {
		t.Fatalf("Plan() error = %v", err)
	}

	wantLog := mainLog +
		dec("D3", "title", `"The branch's"`) +
		dec("D4", "title", `"The branch's next"`) +
		line("keep", "D3", "relies_on", `["D4","D1"]`) +
		line("keep", "D1", "relies_on", `["D4"]`)
	if string(got.Log) != wantLog {
		t.Errorf("Plan() gives the log\n%s\nwant\n%s", got.Log, wantLog)
	}
}

func TestPlanRenumbersWhatAWithdrawWithdraws(t *testing.T) {
	branch := dec("D2", "title", `"The branch's"`) +
		dec("D3", "title", `"The branch's next"`) +
		line("withdraw", "D3", "why", `"Recorded before D2 settled."`) +
		line("withdraw", "D1", "why", `"Never said."`)

	got, err := plan(t, mainLog, mainLog+branch)
	if err != nil {
		t.Fatalf("Plan() error = %v", err)
	}

	wantLog := mainLog +
		dec("D3", "title", `"The branch's"`) +
		dec("D4", "title", `"The branch's next"`) +
		line("withdraw", "D4", "why", `"Recorded before D3 settled."`) +
		line("withdraw", "D1", "why", `"Never said."`)
	if string(got.Log) != wantLog {
		t.Errorf("Plan() gives the log\n%s\nwant\n%s", got.Log, wantLog)
	}
}

func TestPlanLeavesAnEntryAlreadyNextItsID(t *testing.T) {
	got, err := plan(t, mainLog, mainLog+dec("D3", "title", `"one"`)+dec("D5", "title", `"two"`)+question("Q2"))

	want := []record.Renumbered{{From: "D5", To: "D4"}}
	if err != nil || !reflect.DeepEqual(got.Moved, want) {
		t.Errorf("Plan() moved %v, %v; want %v", got.Moved, err, want)
	}
}

func TestPlanAgainOnWhatItMadeChangesNothing(t *testing.T) {
	first, err := plan(t, mainLog, mainLog+dec("D2", "title", `"one"`)+dec("D3", "title", `"two"`, "relies_on", `["D2"]`))
	if err != nil || len(first.Moved) == 0 {
		t.Fatalf("Plan() = %+v, %v; want ids moved", first, err)
	}

	again, err := plan(t, mainLog, string(first.Log))

	if err != nil || !reflect.DeepEqual(again, Result{}) {
		t.Errorf("Plan() of what it made = %+v, %v; want nothing", again, err)
	}
}

func TestPlanMovesNothingWhereTheBranchTakesTheNextIDsAlready(t *testing.T) {
	got, err := plan(t, mainLog, mainLog+dec("D3")+question("Q2"))

	if err != nil || !reflect.DeepEqual(got, Result{}) {
		t.Errorf("Plan() = %+v, %v; want nothing", got, err)
	}
}

func TestPlanRefuses(t *testing.T) {
	const replayed = "lines 4 and 6 of the log are one entry but for their ids, so a rebase replayed an earlier renumbering: " +
		"go back to before that rebase (git reset --hard ORIG_HEAD, if it was the last thing done), squash the branch into one commit, " +
		"then rebase again; renumber changed nothing"
	tests := []struct {
		name string
		log  string
		want string
	}{
		{
			"a log that doesn't open with the default branch's",
			dec("D1") + dec("D2", "title", `"the branch's"`),
			"line 2 of the log isn't origin/main's line 2, though the log must open with every line origin/main holds: " +
				"put origin/main's text back from there, the branch's own lines after it, then renumber",
		},
		{
			"two of the branch's own entries with one id",
			mainLog + dec("D3", "title", `"one"`) + dec("D4", "title", `"two"`) + dec("D3", "title", `"three"`),
			"lines 4 and 6 of the log are each the branch's own D3: renumber can't tell which one a mention names, so it changed nothing",
		},
		{
			"a renumbering replayed: the stale entries, then the renumbered ones",
			mainLog + dec("D2", "title", `"one"`) + dec("D3", "title", `"two"`, "relies_on", `["D2"]`) +
				dec("D3", "title", `"one"`) + dec("D4", "title", `"two"`, "relies_on", `["D3"]`),
			replayed,
		},
		{
			"a renumbering replayed with new ids each",
			mainLog + dec("D3", "title", `"one"`) + dec("D4", "title", `"two"`) + dec("D5", "title", `"one"`),
			replayed,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := plan(t, mainLog, tt.log)

			if err == nil || err.Error() != tt.want {
				t.Errorf("Plan() error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestPlanTellsApartTwoEntriesThatNameDifferentDefaultBranchIDs(t *testing.T) {
	log := mainLog + question("Q1", "text", `"Does D1 still hold?"`) + question("Q2", "text", `"Does D2 still hold?"`)

	got, err := plan(t, mainLog, log)

	want := []record.Renumbered{{From: "Q1", To: "Q2"}, {From: "Q2", To: "Q3"}}
	if err != nil || !reflect.DeepEqual(got.Moved, want) {
		t.Errorf("Plan() of two questions naming D1 and D2, main's = %+v, %v; want each moved, as two entries", got.Moved, err)
	}
}

func TestPlanRefusesAReplayWhoseEntriesNameTheirOwnIDsRenamed(t *testing.T) {
	log := mainLog + dec("D2", "title", `"one"`) + question("Q1", "text", `"Does D2 still hold, given D1?"`) +
		dec("D3", "title", `"one"`) + question("Q2", "text", `"Does D3 still hold, given D1?"`)

	_, err := plan(t, mainLog, log)

	want := "lines 4 and 6 of the log are one entry but for their ids"
	if err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Errorf("Plan() of a replay = %v, want it refused: %q", err, want)
	}
}

func TestPlanLetsTwoAgreesAlikeStand(t *testing.T) {
	agree := line("agree", "", "ids", `["D2"]`)
	agree = strings.Replace(agree, `"id":"",`, "", 1)

	got, err := plan(t, mainLog, mainLog+dec("D2", "title", `"one"`)+agree+dec("D4", "title", `"two"`)+agree)

	want := []record.Renumbered{{From: "D2", To: "D3"}}
	if err != nil || !reflect.DeepEqual(got.Moved, want) {
		t.Errorf("Plan() = %+v, %v; want D2 moved and the agrees let stand", got.Moved, err)
	}
}

func FuzzPlan(f *testing.F) {
	f.Add(mainLog, mainLog+dec("D2", "title", `"the branch's"`)+dec("D3", "relies_on", `["D2"]`))
	f.Add(mainLog, dec("D1"))
	f.Add("", "{\"type\":\"decision\"\n")
	f.Fuzz(func(t *testing.T, base, log string) {
		in := Input{Rules: rules(t), Branch: "origin/main", BaseLog: []byte(base), Log: []byte(log)}
		got, err := Plan(in)
		if err != nil || len(got.Moved) == 0 {
			return
		}
		if !strings.HasPrefix(string(got.Log), base) {
			t.Fatalf("Plan(%q, %q) made %q, which doesn't open with the base", base, log, got.Log)
		}
		in.Log = got.Log
		again, err := Plan(in)
		if err != nil || len(again.Moved) != 0 {
			t.Errorf("Plan of its own %q = %v, %v; want nothing moved", got.Log, again.Moved, err)
		}
	})
}

func TestPendingFindsARenumberingOfHEADsLogNotYetCommitted(t *testing.T) {
	headLog := mainLog + dec("D2", "title", `"one"`) + dec("D3", "title", `"two"`, "relies_on", `["D2"]`)
	renumbered, err := plan(t, mainLog, headLog)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		log  string
		want bool
	}{
		{"the log renumbered", string(renumbered.Log), true},
		{"the log renumbered, then added to", string(renumbered.Log) + dec("D5", "title", `"three"`), true},
		{"the log as HEAD holds it", headLog, false},
		{"another log", mainLog + dec("D3", "title", `"one"`), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Pending(Input{Rules: rules(t), Branch: "origin/main", BaseLog: []byte(mainLog), Log: []byte(tt.log)}, []byte(headLog))

			if found := len(got.Moved) > 0; found != tt.want || got.Repeated != tt.want {
				t.Fatalf("Pending(%s) moved %v, repeated %v; want a renumbering found: %v", tt.name, got.Moved, got.Repeated, tt.want)
			}
			if tt.want && !reflect.DeepEqual(got.Moved, renumbered.Moved) {
				t.Errorf("Pending(%s) moved %v, want %v as renumbering did", tt.name, got.Moved, renumbered.Moved)
			}
		})
	}
}

func TestPendingFindsNothingWhereHEADsLogIsRefused(t *testing.T) {
	headLog := dec("D1") + dec("D2", "title", `"the branch's"`)

	got := Pending(Input{Rules: rules(t), Branch: "origin/main", BaseLog: []byte(mainLog), Log: []byte(headLog)}, []byte(headLog))

	if len(got.Moved) != 0 {
		t.Errorf("Pending(a HEAD log not opening with the default branch's) moved %v, want nothing", got.Moved)
	}
}
