package renumber

import (
	"reflect"
	"testing"

	"github.com/leeovery/ledger/internal/record"
)

func TestReportAsksAboutTheBranchsOwnLinesOfEachPageAndSessionFile(t *testing.T) {
	moved := []record.Renumbered{{From: "D2", To: "D3"}, {From: "D3", To: "D4"}}
	head := Texts{
		productPath: []byte("- Main's point (D2).\n- No ids.\n- The branch's point (D2, D3).\n- Main's D2 and the branch's D2.\n"),
		"CLAUDE.md": []byte("Read D9 first.\n"),
		sessionPath: []byte("# 1 Dec\n\nMain chose D2.\n\nMain chose D2.\nThe branch chose D3.\n"),
	}
	base := Texts{
		productPath: []byte("- Main's point (D2).\n"),
		sessionPath: []byte("# 1 Dec\n\nMain chose D2.\n"),
	}

	got := Report(moved, record.DefaultKinds().Scanner(), head, base)

	want := []Change{
		{File: productPath, Line: 3, Moved: moved},
		{File: productPath, Line: 4, Moved: moved[:1], Many: []record.ID{"D2"}},
		{File: sessionPath, Line: 5, Moved: moved[:1]},
		{File: sessionPath, Line: 6, Moved: moved[1:]},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Report() =\n%+v\nwant\n%+v", got, want)
	}
}

func TestQuestionAsksWhetherEachMentionMeansTheBranchsEntryAndSaysWhatToDo(t *testing.T) {
	moved := []record.Renumbered{{From: "D2", To: "D3"}, {From: "Q3", To: "Q4"}}
	tests := []struct {
		name   string
		change Change
		want   string
	}{
		{
			name:   "a page's line",
			change: Change{File: productPath, Line: 2, Moved: moved},
			want: "does D2 here mean the branch's entry, now D3? does Q3 here mean the branch's entry, now Q4? " +
				"if so, fix the line by hand",
		},
		{
			name:   "a session file's line, which stays as it was said",
			change: Change{File: sessionPath, Line: 7, Moved: moved[:1]},
			want: "does D2 here mean the branch's entry, now D3? " +
				"if so, the line stays as it is, and the move goes in a note at the end of today's session file",
		},
		{
			name:   "a line mentioning an id more than once",
			change: Change{File: productPath, Line: 2, Moved: moved, Many: []record.ID{"Q3"}},
			want: "does D2 here mean the branch's entry, now D3? it mentions Q3 more than once: does any of them mean the branch's entry, now Q4? " +
				"if so, fix the line by hand",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.change.Question(); got != tt.want {
				t.Errorf("Question() = %q,\nwant %q", got, tt.want)
			}
		})
	}
}

func TestMoves(t *testing.T) {
	got := Moves([]record.Renumbered{{From: "D2", To: "D3"}, {From: "D3", To: "D4"}})

	if want := "D2 is now D3, D3 is now D4"; got != want {
		t.Errorf("Moves() = %q, want %q", got, want)
	}
}
