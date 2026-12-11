package renumber

import (
	"reflect"
	"testing"

	"github.com/leeovery/ledger/internal/record"
)

func TestReportNamesEachLineOfAPageAndTheBranchsOwnLinesOfASessionFile(t *testing.T) {
	moved := []record.Renumbered{{From: "D2", To: "D3"}, {From: "D3", To: "D4"}}
	pages := Texts{
		productPath: []byte("- Main's point (D2).\n- No ids.\n- The branch's point (D2, D3).\n"),
		"CLAUDE.md": []byte("Read D9 first.\n"),
	}
	sessions := Texts{sessionPath: []byte("# 1 Dec\n\nMain chose D2.\n\nMain chose D2.\nThe branch chose D3.\n")}
	base := Texts{sessionPath: []byte("# 1 Dec\n\nMain chose D2.\n")}

	got := Report(moved, record.DefaultKinds().Scanner(), pages, sessions, base)

	want := []Change{
		{File: productPath, Line: 1, Moved: moved[:1]},
		{File: productPath, Line: 3, Moved: moved},
		{File: sessionPath, Line: 5, Moved: moved[:1]},
		{File: sessionPath, Line: 6, Moved: moved[1:]},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Report() =\n%+v\nwant\n%+v", got, want)
	}
}
