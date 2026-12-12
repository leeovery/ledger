package agent_test

import (
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/agent"
)

func TestPracticeNamesTheOwnerGiven(t *testing.T) {
	got := agent.Practice("Sam")

	if strings.Contains(got, "{owner}") || strings.Contains(got, "Lee") || !strings.Contains(got, "Sam is the owner") {
		t.Errorf("Practice(Sam) leaves a placeholder, or names Lee, or not Sam the owner:\n%s", got)
	}
}

func TestBriefListsEachSessionFileToRead(t *testing.T) {
	got := agent.Brief(agent.Close{Owner: "Sam", Files: []string{".ledger/sessions/2026-12-01.md", ".ledger/sessions/2026-12-02.md"}})

	want := "Each session file, whole:\n- .ledger/sessions/2026-12-01.md\n- .ledger/sessions/2026-12-02.md\n"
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
