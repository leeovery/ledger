package check

import (
	"slices"
	"testing"
)

func TestAccessNamesPassesEachPersonsAccessFileAndRequestAndDotfiles(t *testing.T) {
	p := newProject(t, plainSettings)
	v := inCommit(p, files(".ledger/access/"+lee, "a\n", ".ledger/access/"+dalia+".request", "r\n", ".ledger/access/.DS_Store", "x\n"))

	if got := accessNames(v); len(got) != 0 {
		t.Errorf("accessNames() = %+v, want none", got)
	}
}

func TestAccessNamesRefusesEachFileNamedAsNoOnesAccessFileOrRequest(t *testing.T) {
	p := newProject(t, plainSettings)
	v := inCommit(p, files(
		".ledger/access/build", "a\n",
		".ledger/access/"+lee, "a\n",
		".ledger/access/"+lee+".request", "r\n",
	))

	got := accessNames(v)

	want := []Finding{
		{File: ".ledger/access/build", Text: "names no one: an access file is named by the id of one of the people, and a request by their id and .request; " +
			"take it out with git rm .ledger/access/build; whoever it was for joins with ledger join, for someone with access to grant them"},
		{File: ".ledger/access/" + lee + ".request", Text: "asks for access for Lee, who has it in .ledger/access/" + lee +
			", and a person keeps an access file or a request, never both; take the request out with git rm .ledger/access/" + lee + ".request"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("accessNames() = %+v,\nwant %+v", got, want)
	}
}

func TestAccessNamesLeavesARecordBeforeFormat7ItsFilesNamedForKeys(t *testing.T) {
	p := newProject(t, "format = 6\nowner = \"Lee\"\n")
	v := inCommit(p, files(".ledger/access/laptop", "a\n"))

	if got := accessNames(v); len(got) != 0 {
		t.Errorf("accessNames() of a format 6 record = %+v, want none", got)
	}
}
