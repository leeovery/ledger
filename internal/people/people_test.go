package people_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/git/gittest"
	"github.com/leeovery/ledger/internal/keys"
	"github.com/leeovery/ledger/internal/people"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// The people and the contact of the project a world holds, by id, and the
// ids the tests draw for someone new.
const (
	lee       = "p4tq8n"
	dalia     = "p7dxw2"
	counsel   = "c7hw2d"
	newPerson = "p9new2"
	newCounts = "c9new2"
)

// How git is asked for the machine's person, as git reads it and in the
// global git config alone, and how the people file is staged.
const (
	personRead       = "config --show-scope --get ledger.person"
	globalPersonRead = "config --global --get ledger.person"
	stagePeople      = "add -- :(top,literal).ledger/people.toml"
)

// encrypted is the setting of a record kept encrypted.
const encrypted = "encrypt = true\n"

// world is a project of this Ledger's format in a folder of its own, its
// people Lee and Dalia, its contact counsel, with git faked: no machine's
// person unless a test sets one.
type world struct {
	root string
	git  *gittest.Runner
	keys keys.Folder
}

// theirPeople are a world's people and contacts, as its people file lists
// them.
const theirPeople = "people = [\n" +
	"  { id = \"" + lee + "\", name = \"Lee\" },\n\n" +
	"  { id = \"" + dalia + "\", name = \"Dalia\" },\n\n" +
	"]\n\ncontacts = [\n" +
	"  { id = \"" + counsel + "\", name = \"counsel\" },\n\n" +
	"]\n\nservices = [\n]\n"

func newWorld(t *testing.T, beside string) *world {
	t.Helper()
	root := t.TempDir()
	write(t, filepath.Join(root, ".ledger.toml"), fmt.Sprintf("format = %d\n%s", record.Format, beside))
	write(t, filepath.Join(root, ".ledger", "people.toml"), theirPeople)
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	fake := gittest.New().
		Stdout("rev-parse --path-format=absolute --show-toplevel --git-common-dir", root+"\n"+filepath.Join(root, ".git")+"\n").
		Exit(personRead, 1).
		Exit(globalPersonRead, 1).
		Stdout(seat(newPerson), "").
		Stdout(seat(lee), "").
		Stdout(stagePeople, "")
	return &world{root: root, git: fake, keys: keys.Folder(filepath.Join(t.TempDir(), "keys"))}
}

// seat is how the machine's person is set in the global git config.
func seat(id string) string { return "config --global --replace-all ledger.person " + id }

// machine sets the machine's person, in the global git config too.
func (w *world) machine(id string) {
	w.git.Stdout(personRead, "global\t"+id+"\n").Stdout(globalPersonRead, id+"\n")
}

func (w *world) project(t *testing.T) project.Project {
	t.Helper()
	p, err := project.Open(t.Context(), git.Repo{Runner: w.git}, record.Format)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	return p
}

// people is what the world's people file reads.
func (w *world) people(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(w.root, ".ledger", "people.toml"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// ran is each git command the world's git ran.
func (w *world) ran() []string {
	var out []string
	for _, c := range w.git.Ran() {
		out = append(out, strings.Join(c.Args, " "))
	}
	return out
}

// asking is a fake of asking for access: Asking finds found, or refuses
// with refusal, and Request notes who asked, with which key.
type asking struct {
	found   encryption.Requested
	refusal error
	person  record.Person
	key     string
}

func (a *asking) Asking(context.Context, project.Project, keys.Held, record.Named[record.Person]) (encryption.Requested, error) {
	return a.found, a.refusal
}

func (a *asking) Request(_ context.Context, _ project.Project, person record.Person, recipient string) error {
	a.person, a.key = person, recipient
	return nil
}

// needed is asking for access that finds a request needed.
func needed() *asking { return &asking{found: encryption.RequestedNeeded} }

func (w *world) joiner(access *asking) people.Joiner {
	return people.Joiner{Git: w.git, NewPerson: func() record.Person { return newPerson }, Keys: w.keys, Access: access}
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// listed is a world's people file with a person added at the end of the
// people.
func listed(id, name string) string {
	return strings.Replace(theirPeople, "]\n\ncontacts", "  { id = \""+id+"\", name = \""+name+"\" },\n\n]\n\ncontacts", 1)
}

func TestJoinFindsThePersonAtTheKeyboard(t *testing.T) {
	tests := []struct {
		name     string
		machine  string // the machine's person; "" for none
		joins    string
		want     people.Joined
		settings string
	}{
		{
			name:     "no machine's person, joining as one of the people",
			joins:    "lee",
			want:     people.Joined{Person: record.Named[record.Person]{ID: lee, Name: "Lee"}, Seated: true},
			settings: theirPeople,
		},
		{
			name:     "no machine's person, joining as someone new",
			joins:    "Sam",
			want:     people.Joined{Person: record.Named[record.Person]{ID: newPerson, Name: "Sam"}, Listed: true, Seated: true},
			settings: listed(newPerson, "Sam"),
		},
		{
			name:     "a machine's person the project doesn't know, joining as someone new",
			machine:  "p8nbdy",
			joins:    " Sam ",
			want:     people.Joined{Person: record.Named[record.Person]{ID: "p8nbdy", Name: "Sam"}, Listed: true},
			settings: listed("p8nbdy", "Sam"),
		},
		{
			name:     "no machine's person, joining by a person's id",
			joins:    lee,
			want:     people.Joined{Person: record.Named[record.Person]{ID: lee, Name: "Lee"}, Seated: true},
			settings: theirPeople,
		},
		{
			name:     "a machine's person the project knows",
			machine:  dalia,
			joins:    "anyone",
			want:     people.Joined{Person: record.Named[record.Person]{ID: dalia, Name: "Dalia"}, Known: true},
			settings: theirPeople,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, "")
			if tt.machine != "" {
				w.machine(tt.machine)
			}

			got, err := w.joiner(&asking{}).Join(t.Context(), w.project(t), people.Join{Name: tt.joins})

			if err != nil || got != tt.want {
				t.Fatalf("Join(%q) = %+v, %v; want %+v", tt.joins, got, err, tt.want)
			}
			if s := w.people(t); s != tt.settings {
				t.Errorf(".ledger/people.toml after Join(%q) reads %q, want %q", tt.joins, s, tt.settings)
			}
			if staged := slices.Contains(w.ran(), stagePeople); staged != tt.want.Listed {
				t.Errorf("Join(%q) staged .ledger/people.toml: %v, want %v", tt.joins, staged, tt.want.Listed)
			}
			if seated := slices.Contains(w.ran(), seat(string(got.Person.ID))); seated != tt.want.Seated {
				t.Errorf("Join(%q) set ledger.person in the global git config: %v, want %v", tt.joins, seated, tt.want.Seated)
			}
		})
	}
}

func TestJoinSetsTheGlobalPersonWhereOnlyTheRepositorysConfigNamesThem(t *testing.T) {
	w := newWorld(t, "")
	w.git.Stdout(personRead, "local\t"+dalia+"\n").Stdout(seat(dalia), "")

	got, err := w.joiner(&asking{}).Join(t.Context(), w.project(t), people.Join{Name: "Dalia"})

	want := people.Joined{Person: record.Named[record.Person]{ID: dalia, Name: "Dalia"}, Known: true, Seated: true}
	if err != nil || got != want || !slices.Contains(w.ran(), seat(dalia)) {
		t.Errorf("Join(Dalia) = %+v, %v, ran %q; want %+v, ledger.person set in the global git config", got, err, w.ran(), want)
	}
}

func TestJoinAsSomeoneWhoseKeyIsElsewhereSetsTheMachinesPersonThenRefuses(t *testing.T) {
	w := newWorld(t, encrypted)
	w.git.Stdout(seat(dalia), "")
	elsewhere := &encryption.KeyElsewhereError{Person: "Dalia", Path: ".ledger/access/" + dalia}

	_, err := w.joiner(&asking{refusal: elsewhere}).Join(t.Context(), w.project(t), people.Join{Name: "Dalia"})

	if !errors.Is(err, elsewhere) || !strings.HasSuffix(fixOf(err), "; this machine knows you as Dalia, by ledger.person = "+dalia+" in git's config, so once the key is here, carry on: the record opens") {
		t.Errorf("Join(Dalia) error = %v, fix %q; want the key elsewhere, and to carry on once it is here", err, fixOf(err))
	}
	if !slices.Contains(w.ran(), seat(dalia)) || w.people(t) != theirPeople || slices.Contains(w.ran(), stagePeople) {
		t.Errorf("Join(Dalia) ran %q, people %q; want ledger.person set in the global git config, and nothing else written", w.ran(), w.people(t))
	}
}

func TestJoinRefusesAndWritesNothing(t *testing.T) {
	tests := []struct {
		name    string
		machine string
		joins   string
		want    string
		fix     string
	}{
		{
			name:    "one of the people, under another id",
			machine: "p8nbdy",
			joins:   "Lee",
			want:    "Lee is one of the people already, as " + lee + ", and this machine's person is p8nbdy, whom the project doesn't know",
			fix:     "where you're Lee, run git config ledger.person " + lee + " in this repository, so this project knows you by that id; else join under a name of your own",
		},
		{
			name:    "a machine's person that isn't a person's id",
			machine: "Lee",
			joins:   "Sam",
			want:    "git's config holds ledger.person = Lee, which isn't a person's id, such as p4tq8n",
			fix:     "take it out with git config --global --unset ledger.person, then run the command again",
		},
		{
			name:  "a contact's name",
			joins: "Counsel",
			want:  "counsel is a contact's name, as " + counsel + ", and a person, a contact and a service never share a name",
			fix:   "join under a name of your own, such as your full name",
		},
		{name: "no name", joins: " ", want: "no name is given", fix: "join under a name of your own, such as your full name"},
		{name: "Claude's name", joins: "claude", want: "no one but Claude goes by the name Claude", fix: "join under a name of your own, such as your full name"},
		{
			name:  "a person's id the project doesn't know",
			joins: "p8nbdy",
			want:  "p8nbdy is a person's id, and no one of the project's people has it",
			fix:   "join with the name you go by, or with your id as .ledger/people.toml lists it",
		},
		{
			name:  "a name shaped as a contact's id",
			joins: counsel,
			want:  counsel + " is shaped as a contact's id, and no one goes by an id as their name",
			fix:   "join under a name of your own, such as your full name",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, "")
			if tt.machine != "" {
				w.machine(tt.machine)
			}

			_, err := w.joiner(&asking{}).Join(t.Context(), w.project(t), people.Join{Name: tt.joins})

			if err == nil || err.Error() != tt.want || fixOf(err) != tt.fix {
				t.Errorf("Join(%q) error = %v, fix %q; want %q, fix %q", tt.joins, err, fixOf(err), tt.want, tt.fix)
			}
			w.wroteNothing(t)
		})
	}
}

// wroteNothing fails t where the world's people file changed, or git was
// asked to stage anything or set the machine's person.
func (w *world) wroteNothing(t *testing.T) {
	t.Helper()
	if s := w.people(t); s != theirPeople || slices.ContainsFunc(w.ran(), isWrite) {
		t.Errorf("a refusal wrote %q, ran %q; want nothing written", s, w.ran())
	}
}

func TestJoinRefusesANameTwoPeopleShareNamingEachID(t *testing.T) {
	tests := []struct {
		name    string
		machine string
		want    string
		fix     string
	}{
		{
			name: "no machine's person",
			want: "Lee names " + lee + " and p8nbdy, who share the name",
			fix:  "join with the id of the one you are: ledger join --name ID",
		},
		{
			name:    "a machine's person the project doesn't know",
			machine: "p9mach",
			want:    "Lee is one of the people already, as " + lee + " and p8nbdy, and this machine's person is p9mach, whom the project doesn't know",
			fix:     "where you're one of them, run git config ledger.person ID in this repository, ID being yours of " + lee + " and p8nbdy, so this project knows you by it; else join under a name of your own",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, "")
			write(t, filepath.Join(w.root, ".ledger", "people.toml"), listed("p8nbdy", "Lee"))
			if tt.machine != "" {
				w.machine(tt.machine)
			}

			_, err := w.joiner(&asking{}).Join(t.Context(), w.project(t), people.Join{Name: "Lee"})

			if err == nil || err.Error() != tt.want || fixOf(err) != tt.fix {
				t.Errorf("Join(Lee) error = %v, fix %q; want %q, fix %q", err, fixOf(err), tt.want, tt.fix)
			}
		})
	}
}

// olderFormat is the refusal of a record of format 6 by this Ledger.
var olderFormat = fmt.Sprintf(".ledger.toml: the record is format 6, older than this Ledger, which writes format %d, so it neither reads nor writes it until it's migrated", record.Format)

func TestJoinRefusesARecordOfAnOlderFormatAndSetsNoPerson(t *testing.T) {
	w := newWorld(t, "")
	write(t, filepath.Join(w.root, ".ledger.toml"), "format = 6\nowner = \"Lee\"\n")

	_, err := w.joiner(&asking{}).Join(t.Context(), w.project(t), people.Join{Name: "Sam"})

	if want := olderFormat; err == nil || err.Error() != want {
		t.Errorf("Join(Sam) on a record of format 6 error = %v, want %q", err, want)
	}
	w.wroteNothing(t)
}

// isWrite reports whether a git command changes anything.
func isWrite(c string) bool {
	return strings.HasPrefix(c, "add ") || strings.HasPrefix(c, "config --global --replace-all")
}

func fixOf(err error) string {
	if f, ok := err.(interface{ Fix() string }); ok {
		return f.Fix()
	}
	return ""
}

// heldKeys makes keys of these names in the world's keys folder, and reads
// them as the machine holds them.
func (w *world) heldKeys(t *testing.T, names ...string) keys.Held {
	t.Helper()
	for _, k := range names {
		if _, err := w.keys.New(k); err != nil {
			t.Fatal(err)
		}
	}
	held, err := w.keys.Read("")
	if err != nil {
		t.Fatal(err)
	}
	return held
}

func TestJoinAsksForAccessToAnEncryptedRecordWithTheKeyHere(t *testing.T) {
	tests := []struct {
		name    string
		machine string
		joins   string
		keys    []string // the keys the machine holds, by name
		given   string   // the key join names, if any
		want    string   // the name of the key asked with
		asker   record.Person
	}{
		{name: "the only key here", joins: "Sam", keys: []string{"laptop"}, want: "laptop", asker: newPerson},
		{name: "the key named among several", joins: "Sam", keys: []string{"laptop", "desktop"}, given: "desktop", want: "desktop", asker: newPerson},
		{name: "no key here: one made, named for the person", joins: "Sam", want: "Sam", asker: newPerson},
		{name: "one of the people already, on a new machine", joins: "Dalia", keys: []string{"laptop"}, want: "laptop", asker: dalia},
		{name: "a machine's person the project knows", machine: dalia, joins: "Dalia", keys: []string{"laptop"}, want: "laptop", asker: dalia},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, encrypted)
			if tt.machine != "" {
				w.machine(tt.machine)
			}
			w.git.Stdout(seat(dalia), "")
			held := w.heldKeys(t, tt.keys...)
			access := needed()

			got, err := w.joiner(access).Join(t.Context(), w.project(t), people.Join{Name: tt.joins, Held: held, Key: tt.given})
			if err != nil {
				t.Fatalf("Join(%s) error = %v", tt.joins, err)
			}

			after := w.heldKeys(t)
			i := slices.IndexFunc(after.Keys, func(k keys.Key) bool { return k.Name() == tt.want })
			if i < 0 || access.person != tt.asker || access.key != after.Keys[i].Recipient() || got.Access != encryption.RequestedMade {
				t.Errorf("Join(%s) asked for %s with %q, access %v; want %s asking with the key %s", tt.joins, access.person, access.key, got.Access, tt.asker, tt.want)
			}
			if made := got.Made != nil; made != (len(tt.keys) == 0) {
				t.Errorf("Join(%s) made a key: %v, want %v", tt.joins, made, len(tt.keys) == 0)
			}
		})
	}
}

func TestJoinRefusingToAskForAccessWritesNothing(t *testing.T) {
	tests := []struct {
		name   string
		keys   []string
		given  string
		access *asking
		want   string
	}{
		{
			name:   "several keys, none named",
			keys:   []string{"laptop", "desktop"},
			access: needed(),
			want:   "this machine holds several keys, so join can't tell which to ask for access with",
		},
		{
			name:   "a key named that isn't here",
			keys:   []string{"laptop"},
			given:  "desktop",
			access: needed(),
			want:   "the keys folder holds no key named desktop",
		},
		{
			name:   "a key named where a key here opens the record",
			keys:   []string{"laptop"},
			given:  "laptop",
			access: &asking{found: encryption.RequestedHeld},
			want:   "--key names the key to ask for access with, and join asks for none: a key here opens the record",
		},
		{
			name:   "a key named where the person asks already",
			keys:   []string{"laptop"},
			given:  "laptop",
			access: &asking{found: encryption.RequestedAlready},
			want:   "--key names the key to ask for access with, and join asks for none: .ledger/access/" + newPerson + ".request asks for it already",
		},
		{
			name:   "the person's access file locks the ring for a key elsewhere",
			access: &asking{refusal: errors.New("Sam has access already")},
			want:   "Sam has access already",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, encrypted)
			held := w.heldKeys(t, tt.keys...)

			_, err := w.joiner(tt.access).Join(t.Context(), w.project(t), people.Join{Name: "Sam", Held: held, Key: tt.given})

			if err == nil || err.Error() != tt.want {
				t.Errorf("Join(Sam) error = %v, want %q", err, tt.want)
			}
			if after := w.heldKeys(t); len(after.Keys) != len(tt.keys) || tt.access.person != "" {
				t.Errorf("Join(Sam) that was refused made %d keys, want %d, and asked for %q", len(after.Keys), len(tt.keys), tt.access.person)
			}
			w.wroteNothing(t)
		})
	}
}

func TestJoinRefusesAKeyNamedOfARecordKeptPlain(t *testing.T) {
	w := newWorld(t, "")
	held := w.heldKeys(t, "laptop")

	_, err := w.joiner(needed()).Join(t.Context(), w.project(t), people.Join{Name: "Sam", Held: held, Key: "laptop"})

	if want := "--key names the key to ask for access with, and join asks for none: the record isn't encrypted"; err == nil || err.Error() != want {
		t.Errorf("Join(Sam --key laptop) of a plain record error = %v, want %q", err, want)
	}
	w.wroteNothing(t)
}

func TestJoinAgainNamingTheKeyAfterARefusalAsks(t *testing.T) {
	w := newWorld(t, encrypted)
	held := w.heldKeys(t, "laptop", "desktop")
	if _, err := w.joiner(needed()).Join(t.Context(), w.project(t), people.Join{Name: "Sam", Held: held}); err == nil {
		t.Fatal("Join(Sam) with two keys, none named, was not refused")
	}
	access := needed()

	got, err := w.joiner(access).Join(t.Context(), w.project(t), people.Join{Name: "Sam", Held: held, Key: "desktop"})

	if err != nil || !got.Listed || got.Access != encryption.RequestedMade || access.person != newPerson {
		t.Errorf("Join(Sam --key desktop) = %+v, %v, asked for %q; want Sam listed and access asked for", got, err, access.person)
	}
}

func TestJoinAsksNothingWhereNoRequestIsNeeded(t *testing.T) {
	tests := []struct {
		name   string
		beside string
		access *asking
		want   encryption.Requested
	}{
		{"a record kept plain", "", needed(), encryption.RequestedUnknown},
		{"a key here opens the record", encrypted, &asking{found: encryption.RequestedHeld}, encryption.RequestedHeld},
		{"the person has asked already", encrypted, &asking{found: encryption.RequestedAlready}, encryption.RequestedAlready},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, tt.beside)

			got, err := w.joiner(tt.access).Join(t.Context(), w.project(t), people.Join{Name: "Sam"})

			if err != nil || got.Access != tt.want || tt.access.person != "" || got.Made != nil {
				t.Errorf("Join(Sam) = %+v, %v, asked for %q; want access %v, nothing asked for, no key made", got, err, tt.access.person, tt.want)
			}
		})
	}
}

func TestAddContactAddsALineAtTheEndAndStagesThePeopleFile(t *testing.T) {
	w := newWorld(t, "")

	got, err := people.AddContact(t.Context(), w.project(t), w.git, " the accountant ", func() record.Contact { return newCounts })

	want := record.Named[record.Contact]{ID: newCounts, Name: "the accountant"}
	if err != nil || got != want {
		t.Fatalf("AddContact() = %+v, %v; want %+v", got, err, want)
	}
	if s, want := w.people(t), strings.Replace(theirPeople, "counsel\" },\n\n", "counsel\" },\n\n  { id = \""+newCounts+"\", name = \"the accountant\" },\n\n", 1); s != want {
		t.Errorf(".ledger/people.toml reads %q, want %q", s, want)
	}
	if !slices.Contains(w.ran(), stagePeople) {
		t.Errorf("AddContact() ran %q, want .ledger/people.toml staged", w.ran())
	}
}

func TestAddContactRefusesAndWritesNothing(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{"Counsel", "counsel is a contact already, as " + counsel},
		{"dalia", "Dalia is the name of one of the people, as " + dalia + ", and a person, a contact and a service never share a name"},
		{dalia, dalia + " is shaped as a person's id, and no one goes by an id as their name"},
		{counsel, counsel + " is shaped as a contact's id, and no one goes by an id as their name"},
		{"", "no name is given"},
		{"Claude", "no one but Claude goes by the name Claude"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			w := newWorld(t, "")

			_, err := people.AddContact(t.Context(), w.project(t), w.git, tt.name, func() record.Contact { return newCounts })

			if err == nil || err.Error() != tt.want {
				t.Errorf("AddContact(%q) error = %v, want %q", tt.name, err, tt.want)
			}
			w.wroteNothing(t)
		})
	}
}

func TestAddContactRefusesARecordOfAnOlderFormat(t *testing.T) {
	w := newWorld(t, "")
	write(t, filepath.Join(w.root, ".ledger.toml"), "format = 6\nowner = \"Lee\"\n")

	_, err := people.AddContact(t.Context(), w.project(t), w.git, "the accountant", func() record.Contact { return newCounts })

	if want := olderFormat; err == nil || err.Error() != want {
		t.Errorf("AddContact() on a record of format 6 error = %v, want %q", err, want)
	}
	w.wroteNothing(t)
}
