package cli_test

import (
	"maps"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/access"
)

// githubChecks is the id of GitHub checks, the service a serving ledger
// lists.
const githubChecks = "s4abcd"

// checksRemoved is the people file of a serving ledger once GitHub checks
// is removed, on the day the tests' ledger runs, written whole as every
// write of it is: its line kept, and marked (D3kx4v).
const checksRemoved = "people = [\n" +
	"  { id = \"" + lee + "\", name = \"Lee\" },\n\n" +
	"  { id = \"" + dalia + "\", name = \"Dalia\" },\n\n" +
	"]\n\ncontacts = [\n" +
	"  { id = \"" + counsel + "\", name = \"counsel\" },\n\n" +
	"]\n\nservices = [\n" +
	"  { id = \"" + githubChecks + "\", name = \"GitHub checks\", removed = 2026-12-11 },\n\n" +
	"]\n"

// encryptedAndServing is an encrypted ledger, the machine set up for it,
// listing GitHub checks among its services.
func encryptedAndServing(t *testing.T) *ledger {
	t.Helper()
	return encryptedAndSetUp(t).serving()
}

// serving lists GitHub checks among l's services.
func (l *ledger) serving() *ledger {
	l.t.Helper()
	write(l.t, filepath.Join(l.root, filepath.FromSlash(peopleFile)),
		read(l.t, l.root, peopleFile)+"\nservices = [\n  { id = \""+githubChecks+"\", name = \"GitHub checks\" },\n]\n")
	return l
}

func TestServiceWithoutItsArgumentsIsAUsageError(t *testing.T) {
	for _, args := range [][]string{{"service", "add"}, {"service", "add", "GitHub checks"}, {"service", "remove"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			l := encryptedAndSetUp(t)

			code, stdout, stderr := l.run(t.Context(), "", args...)

			if code != 2 || stdout != "" || !strings.HasPrefix(stderr, "ledger: accepts") {
				t.Errorf("ledger %q = %d, stdout %q, stderr %q; want 2, nothing, and the usage refused", args, code, stdout, stderr)
			}
		})
	}
}

func TestServiceAddRefusesAndWritesNothing(t *testing.T) {
	tests := []struct {
		name  string
		setUp func(t *testing.T) *ledger
		args  []string
		want  string
	}{
		{
			"a record that isn't encrypted", newLedger, []string{"GitHub checks", "age1pq1x"},
			"ledger: the record isn't encrypted: .ledger.toml doesn't set encrypt = true\nfix: turn encryption on first, with ledger encrypt on\n",
		},
		{
			"Claude's name", encryptedAndSetUp, []string{"claude", "age1pq1x"},
			"ledger: no one but Claude goes by the name Claude\nfix: give the service a name of its own, such as the system it runs in and what it does\n",
		},
		{
			"a person's name", encryptedAndSetUp, []string{"dalia", "age1pq1x"},
			"ledger: Dalia is the name of one of the people, as " + dalia + ", and a person, a contact and a service never share a name\n" +
				"fix: give the service a name of its own, such as the system it runs in and what it does\n",
		},
		{
			"a contact's name", encryptedAndSetUp, []string{"Counsel", "age1pq1x"},
			"ledger: counsel is a contact's name, as " + counsel + ", and a person, a contact and a service never share a name\n" +
				"fix: give the service a name of its own, such as the system it runs in and what it does\n",
		},
		{
			"a service's name", encryptedAndServing, []string{"github checks", "age1pq1x"},
			"ledger: GitHub checks is a service's name, as " + githubChecks + ", and no two services share one\nfix: give the service a name of its own, such as the system it runs in and what it does\n",
		},
		{
			"a name shaped as a service's id", encryptedAndSetUp, []string{"s5bcde", "age1pq1x"},
			"ledger: s5bcde is shaped as a service's id, and an id is never a name\nfix: give the service a name of its own, such as the system it runs in and what it does\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := tt.setUp(t)
			before := snapshot(t, l.root)

			code, stdout, stderr := l.run(t.Context(), "", append([]string{"service", "add"}, tt.args...)...)

			if code != 1 || stdout != "" || stderr != tt.want {
				t.Errorf("ledger service add %q = %d, stdout %q, stderr %q; want 1, nothing and %q", tt.args, code, stdout, stderr, tt.want)
			}
			if after := snapshot(t, l.root); !maps.Equal(after, before) {
				t.Errorf("ledger service add %q, refused, changed the files", tt.args)
			}
		})
	}
}

func TestServiceRemoveRefusesWhatIsntAServiceAndWritesNothing(t *testing.T) {
	tests := []struct {
		name string
		word string
		want string
	}{
		{"Claude", "Claude", "ledger: Claude is no service, and never holds access\n"},
		{
			"one of the people", "Dalia",
			"ledger: Dalia is one of the people, not a service\n",
		},
		{"a contact", "counsel", "ledger: counsel is a contact, outside Ledger, not a service\n"},
		{
			"no one", "Nightly build",
			"ledger: Nightly build isn't a service\nfix: name a service, by its name or its id, as .ledger/people.toml lists the services\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLedger(t).serving()
			before := snapshot(t, l.root)

			code, stdout, stderr := l.run(t.Context(), "", "service", "remove", tt.word)

			if code != 1 || stdout != "" || stderr != tt.want {
				t.Errorf("ledger service remove %q = %d, stdout %q, stderr %q; want 1, nothing and %q", tt.word, code, stdout, stderr, tt.want)
			}
			if after := snapshot(t, l.root); !maps.Equal(after, before) {
				t.Errorf("ledger service remove %q, refused, changed the files", tt.word)
			}
		})
	}
}

// On a record kept plain, removing a service takes the access file
// encryption turned off kept, and marks its line, making no key.
func TestServiceRemoveOnAPlainRecordTakesItsKeptFileAndMarksItsLine(t *testing.T) {
	l := newLedger(t).serving()
	kept := map[string]string{".ledger/access/" + githubChecks: "recipient: " + publicKey(t) + "\n"}
	write(t, filepath.Join(l.root, ".ledger", "access", githubChecks), kept[".ledger/access/"+githubChecks])
	l.git.Stdout("add -- :(top,literal).ledger/access", "").Stdout("add -- :(top,literal).ledger/people.toml", "").Index(kept)

	code, stdout, stderr := l.run(t.Context(), "", "service", "remove", "GitHub checks")

	want := "removed .ledger/access/" + githubChecks + ", the access file of GitHub checks\n" +
		"staged .ledger/access/\n" +
		"marked GitHub checks as removed, on 2026-12-11, in .ledger/people.toml, and staged it\n" +
		"next: commit .ledger/people.toml and .ledger/access/, and push\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("ledger service remove GitHub checks = %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, want)
	}
	if got := read(t, l.root, peopleFile); got != checksRemoved {
		t.Errorf("the people file after ledger service remove reads %q, want GitHub checks' line marked removed, as %q", got, checksRemoved)
	}
}

func TestServiceRemoveOfAServiceHoldingNothingMarksItsLineAlone(t *testing.T) {
	l := newLedger(t).serving()
	l.git.Stdout("add -- :(top,literal).ledger/people.toml", "")

	code, stdout, stderr := l.run(t.Context(), "", "service", "remove", githubChecks)

	want := "marked GitHub checks as removed, on 2026-12-11, in .ledger/people.toml, and staged it\nnext: commit .ledger/people.toml, and push\n"
	if code != 0 || stdout != want || stderr != "" || read(t, l.root, peopleFile) != checksRemoved {
		t.Errorf("ledger service remove %s = %d, stdout %q, stderr %q, the people file %q; want 0, %q, nothing and %q", githubChecks, code, stdout, stderr, read(t, l.root, peopleFile), want, checksRemoved)
	}
}

func TestAccessListMarksAServicesAccessFile(t *testing.T) {
	l := encryptedAndSetUp(t).serving()
	key := publicKey(t)
	locked, err := access.Lock(ringOf(t), key)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(l.root, ".ledger", "access", lee), string(locked.Encode()))
	write(t, filepath.Join(l.root, ".ledger", "access", githubChecks), string(locked.Encode()))

	code, stdout, stderr := l.run(t.Context(), "", "access", "list")

	if want := "Lee " + key + "\nGitHub checks (service) " + key + "\n"; code != 0 || stdout != want || stderr != "" {
		t.Errorf("ledger access list = %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, want)
	}
}

func TestTheSummaryNeverOffersAServiceWhenOnboarding(t *testing.T) {
	l := newLedger(t).serving()
	l.git.Exit(personRead, 1)

	_, stdout, _ := l.run(t.Context(), "", "agent")

	if want := "ask their name, offering Lee or Dalia, or someone new"; !strings.Contains(stdout, want) || strings.Contains(summaryOf(stdout), "GitHub checks") {
		t.Errorf("ledger agent on a machine with no person, a service listed:\n%s\nwant it offering Lee or Dalia alone, as %q", stdout, want)
	}
}

// A removed service's access file, as a merge may bring back, shows in the
// list, marked, until taken out, as the check refuses it, as a departed
// person's does (D3kx4v).
func TestAccessListMarksARemovedServicesAccessFile(t *testing.T) {
	l := encryptedAndSetUp(t)
	write(t, filepath.Join(l.root, filepath.FromSlash(peopleFile)), checksRemoved)
	key := publicKey(t)
	locked, err := access.Lock(ringOf(t), key)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(l.root, ".ledger", "access", lee), string(locked.Encode()))
	write(t, filepath.Join(l.root, ".ledger", "access", githubChecks), string(locked.Encode()))

	code, stdout, stderr := l.run(t.Context(), "", "access", "list")

	if want := "Lee " + key + "\nGitHub checks (service, removed) " + key + "\n"; code != 0 || stdout != want || stderr != "" {
		t.Errorf("ledger access list, GitHub checks removed = %d, stdout %q, stderr %q; want 0, %q and nothing", code, stdout, stderr, want)
	}
}
