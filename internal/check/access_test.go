package check

import (
	"slices"
	"testing"
	"time"

	"filippo.io/age"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/crypt"
)

// requestText is a request for access as join writes it: a public key alone.
func requestText(t *testing.T) string {
	t.Helper()
	return "recipient: " + newRecipient(t) + "\n"
}

func newRecipient(t *testing.T) string {
	t.Helper()
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	return id.Recipient().String()
}

// lockedText is an access file locking a ring of its own for a new key.
func lockedText(t *testing.T) string {
	t.Helper()
	k, err := crypt.NewKey(time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	ring, err := crypt.NewRing(k)
	if err != nil {
		t.Fatal(err)
	}
	f, err := access.Lock(ring, newRecipient(t))
	if err != nil {
		t.Fatal(err)
	}
	return string(f.Encode())
}

func TestAccessFindingsPassEachPersonsAccessFileAndRequestAndDotfiles(t *testing.T) {
	for _, settings := range []string{plainSettings, settingsWith("encrypt = true\n")} {
		p := newProject(t, settings)
		v := inCommit(p, files(".ledger/access/"+lee, lockedText(t), ".ledger/access/"+dalia+".request", requestText(t), ".ledger/access/.DS_Store", "x\n"))

		problems, reports, err := accessFindings(v)

		if err != nil || len(problems) != 0 || len(reports) != 0 {
			t.Errorf("accessFindings() with %q = %+v, %+v, %v; want none", settings, problems, reports, err)
		}
	}
}

func TestAccessFindingsRefuseEachFileThatIsntAnAccessFileOrARequest(t *testing.T) {
	p := newProject(t, plainSettings)
	v := inCommit(p, files(
		".ledger/access/build", "a\n",
		".ledger/access/"+lee, lockedText(t),
		".ledger/access/"+dalia+".request", lockedText(t),
		".ledger/access/sub/"+lee, "a\n",
		".ledger/access/sub/"+dalia, "a\n",
		".ledger/access/.hidden/"+lee, "a\n",
	))

	problems, _, err := accessFindings(v)

	want := []Finding{
		{File: ".ledger/access/build", Text: "names no one: an access file is named by the id of one of the people or a service, and a request by a person's id and .request; " +
			"take it out with git rm .ledger/access/build, then make a new project key with ledger access rotate, so no key it locks the ring for opens what's recorded after; whoever it was for joins with ledger join, for someone with access to grant them"},
		{File: ".ledger/access/sub", Text: "is a folder, and .ledger/access holds only access files and requests; take it out with git rm -r .ledger/access/sub"},
		{File: ".ledger/access/" + dalia + ".request", Text: "holds a ring, and a request holds only a public key, as nothing locks the ring for a request; " +
			"take it out with git rm .ledger/access/" + dalia + ".request, then make a new project key with ledger access rotate, so no key it locks the ring for opens what's recorded after; whoever it is for asks again with ledger join, for someone with access to grant them"},
	}
	if err != nil || !slices.Equal(problems, want) {
		t.Errorf("accessFindings() = %+v, %v;\nwant %+v", problems, err, want)
	}
}

func TestAccessFindingsRefuseTheAccessFileOrRequestOfAnIDThePeopleDontListNamingLeave(t *testing.T) {
	p := newProject(t, settingsWith("encrypt = true\n"))
	v := inCommit(p, files(".ledger/access/"+lee, lockedText(t), ".ledger/access/p9zzzz", lockedText(t), ".ledger/access/p8zzzz.request", requestText(t)))

	problems, _, err := accessFindings(v)

	const fix = "put their line back in .ledger/people.toml as it was, as a commit before it was taken out holds it, with left if they had left; then, if they hadn't, run ledger leave "
	want := []Finding{
		{File: ".ledger/access/p8zzzz.request", Text: "is a request for access of p8zzzz, whom .ledger/people.toml doesn't list, and a person's line never leaves it; " + fix + "p8zzzz"},
		{File: ".ledger/access/p9zzzz", Text: "is an access file of p9zzzz, whom .ledger/people.toml doesn't list, and a person's line never leaves it; " + fix + "p9zzzz"},
	}
	if err != nil || !slices.Equal(problems, want) {
		t.Errorf("accessFindings() = %+v, %v;\nwant %+v", problems, err, want)
	}
}

// Someone who has left holds no access file and no request, on a record
// encrypted or plain, so a grant from a branch cut before they left is
// refused once it merges (D3nyz2).
func TestAccessFindingsRefuseTheAccessFileOrRequestOfOneWhoHasLeftNamingAccessRemove(t *testing.T) {
	for _, toml := range []string{settingsWith("encrypt = true\n"), plainSettings} {
		p := newProjectListing(t, toml, withNatashaLeft)
		v := inCommit(p, files(".ledger/access/"+lee, lockedText(t), ".ledger/access/"+natasha, lockedText(t), ".ledger/access/"+natasha+".request", requestText(t)))

		problems, _, err := accessFindings(v)

		const why = ": Natasha left the project on 2026-12-05, and only the people still on it join or hold access; " +
			"take it out with ledger access remove Natasha, which makes a new project key on an encrypted record, which their key doesn't open"
		want := []Finding{
			{File: ".ledger/access/" + natasha, Text: "is an access file" + why},
			{File: ".ledger/access/" + natasha + ".request", Text: "is a request for access" + why},
		}
		if err != nil || !slices.Equal(problems, want) {
			t.Errorf("accessFindings() = %+v, %v;\nwant %+v", problems, err, want)
		}
	}
}

func TestAccessFindingsRefuseAnAccessFileOrARequestThatDoesntParse(t *testing.T) {
	p := newProject(t, settingsWith("encrypt = true\n"))
	v := inCommit(p, files(".ledger/access/"+lee, "a note\n", ".ledger/access/"+dalia+".request", "recipient: age1xyz\n"))

	problems, _, err := accessFindings(v)

	want := []Finding{
		{File: ".ledger/access/" + lee, Text: `isn't an access file: the first line isn't "recipient: " and a public key; move it out of .ledger/access`},
		{File: ".ledger/access/" + dalia + ".request", Text: "isn't a request for access: the public key isn't an age post-quantum key, which starts age1pq1; move it out of .ledger/access"},
	}
	if err != nil || !slices.Equal(problems, want) {
		t.Errorf("accessFindings() = %+v, %v;\nwant %+v", problems, err, want)
	}
}

func TestAccessFindingsReportARequestBesideItsPersonsAccessFileAndRefuseNothing(t *testing.T) {
	p := newProject(t, settingsWith("encrypt = true\n"))
	v := inCommit(p, files(".ledger/access/"+lee, lockedText(t), ".ledger/access/"+lee+".request", requestText(t)))

	problems, reports, err := accessFindings(v)

	want := []Finding{{File: ".ledger/access/" + lee + ".request", Text: "asks for access for Lee, who has it in .ledger/access/" + lee +
		", so it asks for nothing, and is passed over; take the request out with git rm .ledger/access/" + lee + ".request"}}
	if err != nil || len(problems) != 0 || !slices.Equal(reports, want) {
		t.Errorf("accessFindings() = problems %+v, reports %+v, %v; want none refused, and %+v reported", problems, reports, err, want)
	}
}

func TestAccessFindingsRefuseAnEncryptedRecordWithNoAccessFileARequestNotCounting(t *testing.T) {
	want := []Finding{{File: ".ledger/access", Text: "holds no access file, and the record is encrypted, so no key would open what is sealed from now on, a request opening nothing; " +
		"where an access file is here but not staged, stage it with git add .ledger/access; otherwise bring one back from a commit that holds it, as git checkout COMMIT -- .ledger/access/ID does"}}
	for name, tree := range map[string][]string{
		"no file":        {},
		"a request only": {".ledger/access/" + dalia + ".request", requestText(t)},
	} {
		t.Run(name, func(t *testing.T) {
			v := inCommit(newProject(t, settingsWith("encrypt = true\n")), files(tree...))

			problems, _, err := accessFindings(v)

			if err != nil || !slices.Equal(problems, want) {
				t.Errorf("accessFindings() = %+v, %v; want %+v", problems, err, want)
			}
		})
	}
	if problems, _, _ := accessFindings(inCommit(newProject(t, plainSettings), files())); len(problems) != 0 {
		t.Errorf("accessFindings() of a plain record with no access file = %+v, want none", problems)
	}
}

func TestAccessFindingsLeaveARecordBeforeFormat7ItsFilesNamedForKeys(t *testing.T) {
	p := newProject(t, "format = 6\nowner = \"Lee\"\nencrypt = true\n")
	v := inCommit(p, files(".ledger/access/laptop", "a\n", ".ledger/access/sub/x", "a\n"))

	if problems, reports, err := accessFindings(v); len(problems) != 0 || len(reports) != 0 || err != nil {
		t.Errorf("accessFindings() of a format 6 record = %+v, %+v, %v; want none", problems, reports, err)
	}
}

func TestAccessFindingsLeaveACommitBeforeFormat7ReadThroughTheMigrationsItsFilesNamedForKeys(t *testing.T) {
	v := inCommit(newProject(t, settingsWith("encrypt = true\n")), files(".ledger/access/lee", lockedText(t)))
	v.format = 6

	if problems, reports, err := accessFindings(v); len(problems) != 0 || len(reports) != 0 || err != nil {
		t.Errorf("accessFindings() of a format 6 commit, read as format 7 = %+v, %+v, %v; want none: the migrations never rename an access file in memory", problems, reports, err)
	}
}

// A service holds access in an access file named by its id, as one of the
// people does; one whose line people.toml doesn't list is refused, as a
// person's is, its fix to take the file out, as a service's line goes when
// it is removed (D7nsx4).
func TestAccessFindingsPassAServicesAccessFileAndRefuseOneThePeopleDontList(t *testing.T) {
	p := newProjectListing(t, settingsWith("encrypt = true\n"), leeAndDalia+"\nservices = [\n  { id = \"s4abcd\", name = \"GitHub checks\" },\n]\n")
	v := inCommit(p, files(".ledger/access/"+lee, lockedText(t), ".ledger/access/s4abcd", lockedText(t), ".ledger/access/s5bcde", lockedText(t)))

	problems, _, err := accessFindings(v)

	want := []Finding{{
		File: ".ledger/access/s5bcde",
		Text: "is the access file of s5bcde, a service's id .ledger/people.toml doesn't list; " +
			"take it out with git rm .ledger/access/s5bcde, then make a new project key with ledger access rotate, so no key it locks the ring for opens what's recorded after",
	}}
	if err != nil || !slices.Equal(problems, want) {
		t.Errorf("accessFindings() = %+v, %v;\nwant %+v", problems, err, want)
	}
}

// A service removed holds no access, as one of the people who has left
// holds none, so the check refuses its access file, as a merge may bring
// it back (D3kx4v).
func TestAccessFindingsRefuseTheAccessFileOfAServiceRemoved(t *testing.T) {
	p := newProjectListing(t, settingsWith("encrypt = true\n"), leeAndDalia+"\nservices = [\n  { id = \"s4abcd\", name = \"Nightly audit\", removed = 2026-12-17 },\n]\n")
	v := inCommit(p, files(".ledger/access/"+lee, lockedText(t), ".ledger/access/s4abcd", lockedText(t)))

	problems, _, err := accessFindings(v)

	want := []Finding{{
		File: ".ledger/access/s4abcd",
		Text: "is an access file: Nightly audit was removed from the project on 2026-12-17, and a service removed holds no access; " +
			"take it out with git rm .ledger/access/s4abcd, then make a new project key with ledger access rotate, so no key it locks the ring for opens what's recorded after",
	}}
	if err != nil || !slices.Equal(problems, want) {
		t.Errorf("accessFindings() = %+v, %v;\nwant %+v", problems, err, want)
	}
}
