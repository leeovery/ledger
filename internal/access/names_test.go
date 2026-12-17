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
	got := access.Entries([]string{".DS_Store", "p4tq8n", "p8nbdy.request"}, people)

	want := []access.Entry{{Person: "p4tq8n"}, {Person: "p8nbdy", Request: true}}
	if !slices.Equal(got.Entries, want) || len(got.Misnamed) != 0 || len(got.Answered) != 0 {
		t.Errorf("Entries() = %+v; want %+v, and none misnamed or answered", got, want)
	}
}

func TestEntriesNamesEachFileNamedByNoPersonsID(t *testing.T) {
	for _, name := range []string{"lee", "laptop", "P4TQ8N", "p9zzzz", "c7hw2d", "c7hw2d.request", "p4tq8n.req", "p4tq8n.request.request"} {
		t.Run(name, func(t *testing.T) {
			got := access.Entries([]string{name}, people)

			want := access.Fault{
				Path: ".ledger/access/" + name,
				Why:  "names no one: an access file is named by the id of one of the people, and a request by their id and .request",
				Fix:  "take it out with git rm .ledger/access/" + name + "; whoever it was for joins with ledger join, for someone with access to grant them",
			}
			if len(got.Entries) != 0 || !slices.Equal(got.Misnamed, []access.Fault{want}) {
				t.Errorf("Entries(%q) = %+v; want none read, and it misnamed: %+v", name, got, want)
			}
		})
	}
}

func TestEntriesPassesOverARequestBesideItsPersonsAccessFileAsAnswered(t *testing.T) {
	got := access.Entries([]string{"p8nbdy.request", "p8nbdy"}, people)

	want := access.Fault{
		Path: ".ledger/access/p8nbdy.request",
		Why:  "asks for access for Sam, who has it in .ledger/access/p8nbdy, so it asks for nothing, and is passed over",
		Fix:  "take the request out with git rm .ledger/access/p8nbdy.request",
	}
	if !slices.Equal(got.Entries, []access.Entry{{Person: "p8nbdy"}}) || len(got.Misnamed) != 0 || !slices.Equal(got.Answered, []access.Fault{want}) {
		t.Errorf("Entries(Sam's access file and request) = %+v; want Sam's access file alone, and the request answered: %+v", got, want)
	}
}

func TestOpensIsAFileDirectlyInTheFolderNeitherADotfileNorARequest(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{".ledger/access/p8nbdy", true},
		{".ledger/access/lee", true},
		{".ledger/access/p8nbdy.request", false},
		{".ledger/access/.hidden", false},
		{".ledger/access/sub/p8nbdy", false},
		{".ledger/now.md", false},
	}
	for _, tt := range tests {
		if got := access.Opens(tt.path); got != tt.want {
			t.Errorf("Opens(%s) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestRingInRequestRefusesARequestHoldingARingAlone(t *testing.T) {
	locked := lock(t, newRing(t), newIdentity(t).Recipient().String())
	asked, err := access.Request(newIdentity(t).Recipient().String())
	if err != nil {
		t.Fatal(err)
	}
	request, file := access.Entry{Person: "p8nbdy", Request: true}, access.Entry{Person: "p8nbdy"}

	got, refused := access.RingInRequest(request, locked)

	want := access.Fault{
		Path: ".ledger/access/p8nbdy.request",
		Why:  "holds a ring, and a request holds only a public key, as nothing locks the ring for a request",
		Fix:  "take it out with git rm .ledger/access/p8nbdy.request; whoever it is for asks again with ledger join, for someone with access to grant them",
	}
	if !refused || got != want {
		t.Errorf("RingInRequest(a request holding a ring) = %+v, %v; want %+v", got, refused, want)
	}
	for name, pair := range map[string]struct {
		e access.Entry
		f access.File
	}{"a request holding its public key alone": {request, asked}, "an access file holding a ring": {file, locked}} {
		if _, refused := access.RingInRequest(pair.e, pair.f); refused {
			t.Errorf("RingInRequest(%s) refused it, want it fit", name)
		}
	}
}
