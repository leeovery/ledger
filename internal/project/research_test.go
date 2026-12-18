package project

import (
	"reflect"
	"testing"
	"testing/fstest"
)

func TestReadReportsAreEachReportInNumberOrderTitledByItsFirstHeading(t *testing.T) {
	tree := fstest.MapFS{
		".ledger/research/12-fonts.md":  {Data: []byte("```\n# Not a heading\n```\n\n## Fonts\n\n# Later\n")},
		".ledger/research/01-survey.md": {Data: []byte("Intro.\n\n# The survey of the five copies\n")},
		".ledger/research/03-bare.md":   {Data: []byte("No heading.\n")},
		".ledger/research/notes.md":     {Data: []byte("# Notes\n")},
		".ledger/research/2-short.md":   {Data: []byte("# Short\n")},
	}

	got, err := ReadReports(tree, asOnDisk)

	want := Reports{
		{ID: "R1", Title: "The survey of the five copies", Path: ".ledger/research/01-survey.md"},
		{ID: "R3", Path: ".ledger/research/03-bare.md"},
		{ID: "R12", Title: "Fonts", Path: ".ledger/research/12-fonts.md"},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("ReadReports() = %+v, %v; want %+v", got, err, want)
	}
}

func TestReadReportsOfARepositoryWithNoResearchIsNone(t *testing.T) {
	got, err := ReadReports(fstest.MapFS{".ledger/product.md": {Data: []byte("# Product\n")}}, asOnDisk)

	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("ReadReports() with no research folder = %#v, %v; want an empty list", got, err)
	}
}

func TestReportsOfFindsAReportByItsID(t *testing.T) {
	reports := Reports{{ID: "R1", Path: ".ledger/research/01-a.md"}, {ID: "R4", Path: ".ledger/research/04-b.md"}}

	if got, ok := reports.Of("R4"); !ok || got != reports[1] {
		t.Errorf("Reports.Of(R4) = %+v, %t; want %+v", got, ok, reports[1])
	}
	if got, ok := reports.Of("R2"); ok {
		t.Errorf("Reports.Of(R2) = %+v, true; want none", got)
	}
}
