package cli

import (
	"fmt"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/record"
)

func TestFirstIDsSaysHowManyItLeftOutAtEachLength(t *testing.T) {
	list := []record.ID{"D2", "D3", "D4"}
	tests := []struct {
		name  string
		first int
		want  string
	}{
		{"all of them", 3, "D2, D3, D4"},
		{"two", 2, "3, the first 2: D2, D3; ledger affected lists them all"},
		{"one", 1, "3, the first one: D2; ledger affected lists them all"},
		{"none", 0, "3; ledger affected lists them all"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := firstIDs(list, tt.first, "ledger affected"); got != tt.want {
				t.Errorf("firstIDs(%v, %d) = %q, want %q", list, tt.first, got, tt.want)
			}
		})
	}
}

func TestFirstQuestionsListedSaysHowManyItLeftOutAtEachLength(t *testing.T) {
	w := record.Waiting{On: "p4tq8n", Questions: []record.History{
		{Entry: record.Entry{ID: "Q1", Text: "Which key?"}},
		{Entry: record.Entry{ID: "Q2", Text: "And on a keyboard without one?"}},
	}}
	people := record.NewPeople([]record.Named[record.Person]{{ID: "p4tq8n", Name: "Sarah Collins"}}, nil)
	tests := []struct {
		name  string
		first int
		want  string
	}{
		{"all of them", 2, "open questions for Sarah Collins: 2, all below\n- Q1: Which key?\n- Q2: And on a keyboard without one?\n"},
		{"one", 1, "open questions for Sarah Collins: 2, the first one below\n- Q1: Which key?\n"},
		{"none", 0, "open questions for Sarah Collins: 2; ledger list question --open --for 'Sarah Collins' lists them all\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder

			firstQuestionsListed(&lines{w: &out, people: people}, w, tt.first)

			if out.String() != tt.want {
				t.Errorf("firstQuestionsListed(two questions, %d) wrote %q, want %q", tt.first, out.String(), tt.want)
			}
		})
	}
}

// listing writes a summary of a heading, then first lines of 20 bytes, then
// fixed lines of 20 bytes each.
func listing(fixed int) func(out *lines, first int) {
	return func(out *lines, first int) {
		out.say("# summary")
		for i := range first {
			out.say("listed line %07d", i)
		}
		for i := range fixed {
			out.say("fixed line  %07d", i)
		}
	}
}

func TestFitSummaryListsFewerUntilItFits(t *testing.T) {
	tests := []struct {
		room  int
		first int
	}{
		{10 + 20*firstListed, firstListed},
		{10 + 20*firstListed - 1, 5},
		{10 + 20*4, 3},
		{10 + 20*2, 1},
		{10 + 20*1 - 1, 0},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("in %d bytes", tt.room), func(t *testing.T) {
			got := fitSummary(listing(0), tt.room)

			if want := summaryText(listing(0), tt.first); got != want {
				t.Errorf("fitSummary(in %d bytes) =\n%s\nwant it listing %d:\n%s", tt.room, got, tt.first, want)
			}
		})
	}
}

func TestFitSummaryPastItsListsCutsAtALineAndSaysSo(t *testing.T) {
	room := 10 + 20*3 + len(cutSummary) + 5

	got := fitSummary(listing(10), room)

	want := "# summary\n" + "fixed line  0000000\n" + "fixed line  0000001\n" + "fixed line  0000002\n" + cutSummary
	if got != want {
		t.Errorf("fitSummary(10 fixed lines, in %d bytes) =\n%s\nwant\n%s", room, got, want)
	}
}

func TestFitSummaryWithNoRoomLeavesOnlyTheCut(t *testing.T) {
	if got := fitSummary(listing(1), -5); got != cutSummary {
		t.Errorf("fitSummary(in -5 bytes) = %q, want %q", got, cutSummary)
	}
}
