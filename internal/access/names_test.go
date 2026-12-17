package access_test

import (
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/record"
)

// people are Lee and Sam, by id, and counsel among the contacts.
var people = record.NewPeople(
	[]record.Named[record.Person]{{ID: "p4tq8n", Name: "Lee"}, {ID: "p8nbdy", Name: "Sam"}},
	[]record.Named[record.Contact]{{ID: "c7hw2d", Name: "counsel"}},
)

func TestAPersonsAccessFileIsNamedByTheirIDAndTheirRequestByItAndRequest(t *testing.T) {
	if got, want := access.Path("p8nbdy"), ".ledger/access/p8nbdy"; got != want {
		t.Errorf("Path(p8nbdy) = %q, want %q", got, want)
	}
	if got, want := access.RequestPath("p8nbdy"), ".ledger/access/p8nbdy.request"; got != want {
		t.Errorf("RequestPath(p8nbdy) = %q, want %q", got, want)
	}
}

func TestEntriesReadsEachPersonsAccessFileAndRequestPassingOverDotfiles(t *testing.T) {
	got, wrong := access.Entries([]string{".DS_Store", "p4tq8n", "p8nbdy.request"}, people)

	want := []access.Entry{{Person: "p4tq8n"}, {Person: "p8nbdy", Request: true}}
	if !slices.Equal(got, want) || len(wrong) != 0 {
		t.Errorf("Entries() = %+v, misnamed %+v; want %+v, and none misnamed", got, wrong, want)
	}
}

func TestEntriesNamesEachFileNamedByNoPersonsID(t *testing.T) {
	for _, name := range []string{"lee", "laptop", "P4TQ8N", "p9zzzz", "c7hw2d", "c7hw2d.request", "p4tq8n.req", "p4tq8n.request.request"} {
		t.Run(name, func(t *testing.T) {
			got, wrong := access.Entries([]string{name}, people)

			want := access.Misnamed{
				Path: ".ledger/access/" + name,
				Why:  "names no one: an access file is named by the id of one of the people, and a request by their id and .request",
				Fix:  "take it out with git rm .ledger/access/" + name + "; whoever it was for joins with ledger join, for someone with access to grant them",
			}
			if len(got) != 0 || !slices.Equal(wrong, []access.Misnamed{want}) {
				t.Errorf("Entries(%q) = %+v, misnamed %+v; want none read, and it misnamed: %+v", name, got, wrong, want)
			}
		})
	}
}

func TestEntriesNamesARequestBesideItsPersonsAccessFile(t *testing.T) {
	_, wrong := access.Entries([]string{"p8nbdy", "p8nbdy.request"}, people)

	want := access.Misnamed{
		Path: ".ledger/access/p8nbdy.request",
		Why:  "asks for access for Sam, who has it in .ledger/access/p8nbdy, and a person keeps an access file or a request, never both",
		Fix:  "take the request out with git rm .ledger/access/p8nbdy.request",
	}
	if !slices.Equal(wrong, []access.Misnamed{want}) {
		t.Errorf("Entries(Sam's access file and request) misnamed %+v, want %+v", wrong, want)
	}
}
