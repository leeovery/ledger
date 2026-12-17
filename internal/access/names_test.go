package access_test

import (
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// people are Lee and Sam, by id, and counsel among the contacts; serving
// are people with GitHub checks among the services; and sealed are the
// settings of an encrypted record.
var (
	people = record.NewPeople(
		[]record.Named[record.Person]{{ID: "p4tq8n", Name: "Lee"}, {ID: "p8nbdy", Name: "Sam"}},
		[]record.Named[record.Contact]{{ID: "c7hw2d", Name: "counsel"}},
	)
	serving = people.WithServices([]record.Named[record.Service]{{ID: "s4abcd", Name: "GitHub checks"}})
	sealed  = settings.Settings{Encrypt: true}
)

// A service holds access as one of the people does, in an access file
// named by its id (D7nsx4).
func TestEntriesReadsAServicesAccessFile(t *testing.T) {
	got := access.Entries([]string{"p4tq8n", "s4abcd"}, serving, sealed)

	want := []access.Entry{{Holder: "p4tq8n"}, {Holder: "s4abcd"}}
	if !slices.Equal(got.Entries, want) || len(got.Refused()) != 0 {
		t.Errorf("Entries(Lee's and GitHub checks') = %+v, refusing %+v; want %+v, and none refused", got, got.Refused(), want)
	}
}

// A service's line never goes, so an access file of a service the people
// file doesn't list is a line taken out by hand: the file is taken out, and
// the project key changed.
func TestEntriesRefusesTheAccessFileOfAServiceThePeopleDontList(t *testing.T) {
	got := access.Entries([]string{"p4tq8n", "s5bcde"}, serving, sealed)

	want := access.Fault{
		Path: ".ledger/access/s5bcde",
		Why:  "is the access file of s5bcde, a service's id .ledger/people.toml doesn't list",
		Fix:  "take it out with git rm .ledger/access/s5bcde, then make a new project key with ledger access rotate, so no key it locks the ring for opens what's recorded after",
	}
	if !slices.Equal(got.Entries, []access.Entry{{Holder: "p4tq8n"}}) || !slices.Equal(got.Unlisted, []access.Entry{{Holder: "s5bcde"}}) || !slices.Equal(got.Refused(), []access.Fault{want}) {
		t.Errorf("Entries(Lee's and s5bcde) = %+v, refusing %+v; want Lee's read, and s5bcde unlisted, refused as %+v", got, got.Refused(), want)
	}
}

func TestAPersonsAccessFileIsNamedByTheirIDAndTheirRequestByItAndRequest(t *testing.T) {
	if got, want := access.Path("p8nbdy"), ".ledger/access/p8nbdy"; got != want {
		t.Errorf("Path(p8nbdy) = %q, want %q", got, want)
	}
	if got, want := access.RequestPath("p8nbdy"), ".ledger/access/p8nbdy.request"; got != want {
		t.Errorf("RequestPath(p8nbdy) = %q, want %q", got, want)
	}
}

func TestEntriesReadsEachPersonsAccessFileAndRequestPassingOverDotfiles(t *testing.T) {
	got := access.Entries([]string{".DS_Store", "p4tq8n", "p8nbdy.request"}, people, sealed)

	want := []access.Entry{{Holder: "p4tq8n"}, {Holder: "p8nbdy", Request: true}}
	if !slices.Equal(got.Entries, want) || len(got.Misnamed) != 0 || len(got.Answered) != 0 {
		t.Errorf("Entries() = %+v; want %+v, and none misnamed or answered", got, want)
	}
}

func TestEntriesKeepsTheOrderOfTheNamesGiven(t *testing.T) {
	ria := record.NewPeople([]record.Named[record.Person]{{ID: "p4tq8n", Name: "Lee"}, {ID: "p6gc8z", Name: "Ria"}, {ID: "p8nbdy", Name: "Sam"}}, nil)

	got := access.Entries([]string{"p4tq8n", "p6gc8z.request", "p8nbdy"}, ria, sealed)

	want := []access.Entry{{Holder: "p4tq8n"}, {Holder: "p6gc8z", Request: true}, {Holder: "p8nbdy"}}
	if !slices.Equal(got.Entries, want) {
		t.Errorf("Entries() = %+v, want %+v, in the order given", got.Entries, want)
	}
}

func TestEntriesNamesEachFileNamedByNoPersonsID(t *testing.T) {
	for _, name := range []string{"lee", "laptop", "P4TQ8N", "c7hw2d", "c7hw2d.request", "p4tq8n.req", "p4tq8n.request.request", "s4abcd.request"} {
		t.Run(name, func(t *testing.T) {
			got := access.Entries([]string{name}, serving, sealed)

			want := access.Fault{
				Path: ".ledger/access/" + name,
				Why:  "names no one: an access file is named by the id of one of the people or a service, and a request by a person's id and .request",
				Fix:  "take it out with git rm .ledger/access/" + name + ", then make a new project key with ledger access rotate, so no key it locks the ring for opens what's recorded after; whoever it was for joins with ledger join, for someone with access to grant them",
			}
			if len(got.Entries) != 0 || len(got.Unlisted) != 0 || !slices.Equal(got.Misnamed, []access.Fault{want}) || !slices.Equal(got.Refused(), []access.Fault{want}) {
				t.Errorf("Entries(%q) = %+v; want none read, and it misnamed: %+v", name, got, want)
			}
		})
	}
}

func TestEntriesRefusesTheAccessFileOrRequestOfAnIDThePeopleDontListSayingToPutTheLineBack(t *testing.T) {
	tests := []struct {
		name string
		file access.Entry
		kind string
	}{
		{"an access file", access.Entry{Holder: "p9zzzz"}, "an access file"},
		{"a request", access.Entry{Holder: "p9zzzz", Request: true}, "a request for access"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := access.Entries([]string{"p4tq8n", tt.file.Name()}, people, sealed)

			want := access.Fault{
				Path: tt.file.Path(),
				Why:  "is " + tt.kind + " of p9zzzz, whom .ledger/people.toml doesn't list, and a person's line never leaves it",
				Fix:  "put their line back in .ledger/people.toml as it was, as a commit before it was taken out holds it, with left if they had left; then, if they hadn't, run ledger leave p9zzzz",
			}
			if !slices.Equal(got.Entries, []access.Entry{{Holder: "p4tq8n"}}) || !slices.Equal(got.Unlisted, []access.Entry{tt.file}) ||
				len(got.Misnamed) != 0 || !slices.Equal(got.Refused(), []access.Fault{want}) {
				t.Errorf("Entries(Lee's and %s) = %+v, refusing %+v; want Lee's read, and %s unlisted, refused as %+v", tt.file.Name(), got, got.Refused(), tt.file.Name(), want)
			}
		})
	}
}

func TestEntriesRefusesEachAccessFileAndRequestOfOneWhoHasLeftSayingToRemoveThem(t *testing.T) {
	dana := record.Named[record.Person]{ID: "p3t6h5", Name: "Dana", Left: "2026-12-05"}
	got := access.Entries([]string{"p3t6h5", "p3t6h5.request", "p4tq8n"}, people.With(dana), sealed)

	fault := func(path, kind string) access.Fault {
		return access.Fault{
			Path: path,
			Why:  "is " + kind + ": Dana left the project on 2026-12-05, and only the people still on it join or hold access",
			Fix:  "take it out with ledger access remove Dana, which makes a new project key on an encrypted record, which their key doesn't open",
		}
	}
	want := []access.Fault{fault(".ledger/access/p3t6h5", "an access file"), fault(".ledger/access/p3t6h5.request", "a request for access")}
	theirs := []access.Entry{{Holder: "p3t6h5"}, {Holder: "p3t6h5", Request: true}}
	if !slices.Equal(got.Entries, []access.Entry{{Holder: "p4tq8n"}}) || !slices.Equal(got.Refused(), want) || !slices.Equal(got.DepartedOf("p3t6h5"), theirs) {
		t.Errorf("Entries(Dana's, Dana having left, and Lee's) = %+v, refusing %+v; want Lee's alone read, and Dana's refused as %+v", got, got.Refused(), want)
	}
	if refused := got.RefusedBut("p3t6h5"); len(refused) != 0 {
		t.Errorf("RefusedBut(Dana) = %+v, want none: taking Dana's away reads them", refused)
	}
}

func TestEntriesPassesOverARequestBesideItsPersonsAccessFileAsAnswered(t *testing.T) {
	got := access.Entries([]string{"p8nbdy.request", "p8nbdy"}, people, sealed)

	want := access.Fault{
		Path: ".ledger/access/p8nbdy.request",
		Why:  "asks for access for Sam, who has it in .ledger/access/p8nbdy, so it asks for nothing, and is passed over",
		Fix:  "take the request out with git rm .ledger/access/p8nbdy.request",
	}
	if !slices.Equal(got.Entries, []access.Entry{{Holder: "p8nbdy"}}) || len(got.Misnamed) != 0 || !slices.Equal(got.Answered, []access.Fault{want}) {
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

func TestReadRefusesAFileThatIsntWhatItsNameSays(t *testing.T) {
	locked := lock(t, newRing(t), newIdentity(t).Recipient().String()).Encode()
	asked, err := access.Request(newIdentity(t).Recipient().String())
	if err != nil {
		t.Fatal(err)
	}
	request, file := access.Entry{Holder: "p8nbdy", Request: true}, access.Entry{Holder: "p8nbdy"}

	tests := []struct {
		name string
		e    access.Entry
		data []byte
		want access.Fault
	}{
		{
			name: "a request holding a ring", e: request, data: locked,
			want: access.Fault{
				Path: ".ledger/access/p8nbdy.request",
				Why:  "holds a ring, and a request holds only a public key, as nothing locks the ring for a request",
				Fix:  "take it out with git rm .ledger/access/p8nbdy.request, then make a new project key with ledger access rotate, so no key it locks the ring for opens what's recorded after; whoever it is for asks again with ledger join, for someone with access to grant them",
			},
		},
		{
			name: "an access file that doesn't parse", e: file, data: []byte("a note\n"),
			want: access.Fault{
				Path: ".ledger/access/p8nbdy",
				Why:  `isn't an access file: the first line isn't "recipient: " and a public key`,
				Fix:  "move it out of .ledger/access",
			},
		},
		{
			name: "a request that doesn't parse", e: request, data: []byte("recipient: age1xyz\n"),
			want: access.Fault{
				Path: ".ledger/access/p8nbdy.request",
				Why:  "isn't a request for access: the public key isn't an age post-quantum key, which starts age1pq1",
				Fix:  "move it out of .ledger/access",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, got, ok := access.Read(tt.e, tt.data, sealed)
			if ok || got != tt.want {
				t.Errorf("Read() = %+v, %v; want %+v", got, ok, tt.want)
			}
		})
	}
	for name, pair := range map[string]struct {
		e    access.Entry
		data []byte
	}{"a request holding its public key alone": {request, asked.Encode()}, "an access file holding a ring": {file, locked}} {
		if _, fault, ok := access.Read(pair.e, pair.data, sealed); !ok {
			t.Errorf("Read(%s) refused it, %+v; want it fit", name, fault)
		}
	}
}

// A service removed holds no access, as one of the people who has left
// holds none: its access file is departed, refused with the fix of taking
// it out by hand, as no command names a service removed (D3kx4v).
func TestEntriesRefusesTheAccessFileOfAServiceRemoved(t *testing.T) {
	removed := people.WithServices([]record.Named[record.Service]{{ID: "s4abcd", Name: "Nightly audit", Left: "2026-12-17"}})

	got := access.Entries([]string{"p4tq8n", "s4abcd"}, removed, sealed)

	want := access.Fault{
		Path: ".ledger/access/s4abcd",
		Why:  "is an access file: Nightly audit was removed from the project on 2026-12-17, and a service removed holds no access",
		Fix:  "take it out with git rm .ledger/access/s4abcd, then make a new project key with ledger access rotate, so no key it locks the ring for opens what's recorded after",
	}
	if !slices.Equal(got.Entries, []access.Entry{{Holder: "p4tq8n"}}) || !slices.Equal(got.DepartedOf("s4abcd"), []access.Entry{{Holder: "s4abcd"}}) || !slices.Equal(got.Refused(), []access.Fault{want}) {
		t.Errorf("Entries(Lee's and Nightly audit's, removed) = %+v, refusing %+v; want Lee's read, and Nightly audit's departed, refused as %+v", got, got.Refused(), want)
	}
}

// On a record kept plain no ring locks anything, so taking a stray file
// out is all its mend: there is no project key to change.
func TestOnAPlainRecordAStrayFilesMendIsTakingItOutAlone(t *testing.T) {
	removed := serving.WithServices([]record.Named[record.Service]{{ID: "s4abcd", Name: "Nightly audit", Left: "2026-12-17"}})

	got := access.Entries([]string{"build", "p4tq8n", "s4abcd", "s5bcde"}, removed, settings.Settings{})

	want := map[string]string{
		".ledger/access/build":  "take it out with git rm .ledger/access/build; whoever it was for joins with ledger join, for someone with access to grant them",
		".ledger/access/s4abcd": "take it out with git rm .ledger/access/s4abcd",
		".ledger/access/s5bcde": "take it out with git rm .ledger/access/s5bcde",
	}
	refused := got.Refused()
	for _, f := range refused {
		if f.Fix != want[f.Path] {
			t.Errorf("Entries(), plain, mends %s as %q, want %q", f.Path, f.Fix, want[f.Path])
		}
	}
	if len(refused) != len(want) {
		t.Errorf("Entries(), plain, refuses %+v, want %d files", refused, len(want))
	}
	if _, fault, ok := access.Read(access.Entry{Holder: "p8nbdy", Request: true}, lock(t, newRing(t), newIdentity(t).Recipient().String()).Encode(), settings.Settings{}); ok ||
		fault.Fix != "take it out with git rm .ledger/access/p8nbdy.request; whoever it is for asks again with ledger join, for someone with access to grant them" {
		t.Errorf("Read() of a request holding a ring, plain = %+v, %v; want it refused, taken out alone", fault, ok)
	}
}
