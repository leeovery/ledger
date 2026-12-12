package refs_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/refs"
)

const said = "sessions/2026-12-01.md#the-ipad-key"

func TestFindGivesEachIDOnceWithWhereItStands(t *testing.T) {
	s := replayed(t,
		`{"type":"decision","id":"D1","date":"2026-12-01","by":"Lee","said":"`+said+`","area":"a","title":"t","text":"x"}`,
		`{"type":"question","id":"Q1","date":"2026-12-01","by":"Lee","said":"`+said+`","area":"a","text":"t"}`,
	)

	got := refs.Find("D1 and Q1, then D1 again, R6, R7 and D9.", s.Rules().Kinds, s, record.NewReports(6))

	var stands []string
	for _, r := range got {
		stands = append(stands, fmt.Sprintf("%s found %v, history %v", r.ID, r.Found(), r.History != nil))
	}
	want := []string{
		"D1 found true, history true",
		"Q1 found true, history true",
		"R6 found true, history false",
		"R7 found false, history false",
		"D9 found false, history false",
	}
	if !slices.Equal(stands, want) {
		t.Errorf("Find() = %q, want %q", stands, want)
	}
}

func TestFindReadsWhatACheckOfAPageReads(t *testing.T) {
	s := replayed(t,
		`{"type":"decision","id":"D1","date":"2026-12-01","by":"Lee","said":"`+said+`","area":"a","title":"t","text":"x"}`,
	)

	got := refs.Find("Ship in `Q4 2027`, as D1 says.\n```\nD9\n```\n", s.Rules().Kinds, s, record.NewReports())

	if len(got) != 1 || got[0].ID != "D1" {
		t.Errorf("Find() = %+v, want D1 alone", got)
	}
}

func TestFindGivesTheEntrysHistory(t *testing.T) {
	s := replayed(t,
		`{"type":"decision","id":"D1","date":"2026-12-01","by":"Lee","said":"`+said+`","area":"a","title":"t","text":"x"}`,
		`{"type":"decision","id":"D2","date":"2026-12-01","by":"Lee","said":"`+said+`","area":"a","title":"t","text":"x","replaces":["D1"],"reason":"new-fact"}`,
	)

	got := refs.Find("D1", s.Rules().Kinds, s, record.NewReports())

	if len(got) != 1 || got[0].History.Force == nil || got[0].History.Force.Head != "D2" {
		t.Errorf("Find(D1) = %+v, want D1's history, replaced by D2", got)
	}
}

func replayed(t *testing.T, lines ...string) *record.State {
	t.Helper()
	rules, err := record.NewRules("Lee", nil)
	if err != nil {
		t.Fatal(err)
	}
	var text []byte
	for _, l := range lines {
		text = fmt.Appendf(text, "%s\n", l)
	}
	parsed, err := record.ParseLog(text, rules.Kinds)
	if err != nil {
		t.Fatal(err)
	}
	s, err := record.Replay(parsed, rules)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
