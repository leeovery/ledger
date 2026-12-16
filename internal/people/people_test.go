package people_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"filippo.io/age"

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
// global git config alone, and how the settings are staged.
const (
	personRead       = "config --get ledger.person"
	globalPersonRead = "config --global --get ledger.person"
	stageSettings    = "add -- :(top,literal).ledger.toml"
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

// settingsOf are the settings of a world, with these settings beside the
// format.
func settingsOf(beside string) string {
	return fmt.Sprintf("format = %d\n%s", record.Format, beside) + "\n[[people]]\nid = \"" + lee + "\"\nname = \"Lee\"\n\n[[people]]\nid = \"" + dalia + "\"\nname = \"Dalia\"\n\n" +
		"[[contacts]]\nid = \"" + counsel + "\"\nname = \"counsel\"\n"
}

func newWorld(t *testing.T, beside string) *world {
	t.Helper()
	root := t.TempDir()
	write(t, filepath.Join(root, ".ledger.toml"), settingsOf(beside))
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	fake := gittest.New().
		Stdout("rev-parse --path-format=absolute --show-toplevel --git-common-dir", root+"\n"+filepath.Join(root, ".git")+"\n").
		Exit(personRead, 1).
		Exit(globalPersonRead, 1).
		Stdout(seat(newPerson), "").
		Stdout(seat(lee), "").
		Stdout(stageSettings, "")
	return &world{root: root, git: fake, keys: keys.Folder(filepath.Join(t.TempDir(), "keys"))}
}

// seat is how the machine's person is set in the global git config.
func seat(id string) string { return "config --global --replace-all ledger.person " + id }

// machine sets the machine's person, in the global git config too.
func (w *world) machine(id string) {
	w.git.Stdout(personRead, id+"\n").Stdout(globalPersonRead, id+"\n")
}

func (w *world) project(t *testing.T) project.Project {
	t.Helper()
	p, err := project.Open(t.Context(), git.Repo{Runner: w.git}, record.Format)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	return p
}

func (w *world) settings(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(w.root, ".ledger.toml"))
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

// asking is a fake of asking for access: it notes who asked, with which
// key, and says it made the request.
type asking struct {
	person record.Person
	key    string
}

func (a *asking) Request(_ context.Context, _ project.Project, _ []age.Identity, person record.Person, recipient func() (string, error)) (encryption.Requested, error) {
	a.person = person
	key, err := recipient()
	a.key = key
	return encryption.RequestedMade, err
}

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

// listed are the settings of a world with a person added at their end.
func listed(id, name string) string {
	return settingsOf("") + "\n[[people]]\nid = \"" + id + "\"\nname = \"" + name + "\"\n"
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
			settings: settingsOf(""),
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
			name:     "a machine's person the project knows",
			machine:  dalia,
			joins:    "anyone",
			want:     people.Joined{Person: record.Named[record.Person]{ID: dalia, Name: "Dalia"}, Known: true},
			settings: settingsOf(""),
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
			if s := w.settings(t); s != tt.settings {
				t.Errorf(".ledger.toml after Join(%q) reads %q, want %q", tt.joins, s, tt.settings)
			}
			if staged := slices.Contains(w.ran(), stageSettings); staged != tt.want.Listed {
				t.Errorf("Join(%q) staged .ledger.toml: %v, want %v", tt.joins, staged, tt.want.Listed)
			}
			if seated := slices.Contains(w.ran(), seat(string(got.Person.ID))); seated != tt.want.Seated {
				t.Errorf("Join(%q) set ledger.person in the global git config: %v, want %v", tt.joins, seated, tt.want.Seated)
			}
		})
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
			want:    "git's config holds ledger.person = Lee, which isn't a person's id",
			fix:     "take it out with git config --unset ledger.person, where it is set, then join again",
		},
		{name: "no name", joins: " ", want: "a name is needed, and none was given"},
		{name: "Claude's name", joins: "claude", want: "no one but Claude goes by the name Claude", fix: "give another name"},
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
			if s := w.settings(t); s != settingsOf("") || slices.ContainsFunc(w.ran(), isWrite) {
				t.Errorf("Join(%q) that was refused wrote %q, ran %q", tt.joins, s, w.ran())
			}
		})
	}
}

func TestJoinRefusesANameTwoPeopleShare(t *testing.T) {
	w := newWorld(t, "")
	write(t, filepath.Join(w.root, ".ledger.toml"), listed("p8nbdy", "Lee"))

	_, err := w.joiner(&asking{}).Join(t.Context(), w.project(t), people.Join{Name: "Lee"})

	if want := "Lee names " + lee + " and p8nbdy, who share the name"; err == nil || err.Error() != want {
		t.Errorf("Join(Lee) error = %v, want %q", err, want)
	}
}

// isWrite reports whether a git command changes anything.
func isWrite(c string) bool {
	return c == stageSettings || strings.HasPrefix(c, "config --global --replace-all")
}

func fixOf(err error) string {
	if f, ok := err.(interface{ Fix() string }); ok {
		return f.Fix()
	}
	return ""
}

func TestJoinAsksForAccessToAnEncryptedRecordWithTheKeyHere(t *testing.T) {
	tests := []struct {
		name  string
		keys  []string // the keys the machine holds, by name
		given string   // the key join names, if any
		want  string   // the name of the key asked with
	}{
		{name: "the only key here", keys: []string{"laptop"}, want: "laptop"},
		{name: "the key named among several", keys: []string{"laptop", "desktop"}, given: "desktop", want: "desktop"},
		{name: "no key here: one made, named for the person", want: "Sam"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, encrypted)
			for _, k := range tt.keys {
				if _, err := w.keys.New(k); err != nil {
					t.Fatal(err)
				}
			}
			held, err := w.keys.Read("")
			if err != nil {
				t.Fatal(err)
			}
			access := &asking{}

			got, err := w.joiner(access).Join(t.Context(), w.project(t), people.Join{Name: "Sam", Held: held, Key: tt.given})
			if err != nil {
				t.Fatalf("Join(Sam) error = %v", err)
			}

			after, err := w.keys.Read("")
			if err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(after.Keys, func(k keys.Key) bool { return k.Name() == tt.want })
			if i < 0 || access.person != newPerson || access.key != after.Keys[i].Recipient() || got.Access != encryption.RequestedMade {
				t.Errorf("Join(Sam) asked for %s with %q, access %v; want %s asking with the key %s", access.person, access.key, got.Access, newPerson, tt.want)
			}
			if made := got.Made != nil; made != (len(tt.keys) == 0) {
				t.Errorf("Join(Sam) made a key: %v, want %v", made, len(tt.keys) == 0)
			}
		})
	}
}

func TestJoinRefusesToGuessWhichKeyToAskWith(t *testing.T) {
	w := newWorld(t, encrypted)
	for _, k := range []string{"laptop", "desktop"} {
		if _, err := w.keys.New(k); err != nil {
			t.Fatal(err)
		}
	}
	held, err := w.keys.Read("")
	if err != nil {
		t.Fatal(err)
	}

	_, err = w.joiner(&asking{}).Join(t.Context(), w.project(t), people.Join{Name: "Sam", Held: held})

	if want := "this machine holds several keys, so join can't tell which to ask for access with"; err == nil || err.Error() != want {
		t.Errorf("Join(Sam) with two keys error = %v, want %q", err, want)
	}
}

func TestJoinAsksNothingOfARecordKeptPlain(t *testing.T) {
	w := newWorld(t, "")
	access := &asking{}

	got, err := w.joiner(access).Join(t.Context(), w.project(t), people.Join{Name: "Sam"})

	if err != nil || got.Access != encryption.RequestedUnknown || access.person != "" {
		t.Errorf("Join(Sam) of a plain record = %+v, %v, asked for %q; want no access asked for", got, err, access.person)
	}
}

func TestAddContactAddsATableAtTheEndAndStagesTheSettings(t *testing.T) {
	w := newWorld(t, "")

	got, err := people.AddContact(t.Context(), w.project(t), w.git, " the accountant ", func() record.Contact { return newCounts })

	want := record.Named[record.Contact]{ID: newCounts, Name: "the accountant"}
	if err != nil || got != want {
		t.Fatalf("AddContact() = %+v, %v; want %+v", got, err, want)
	}
	if s, want := w.settings(t), settingsOf("")+"\n[[contacts]]\nid = \""+newCounts+"\"\nname = \"the accountant\"\n"; s != want {
		t.Errorf(".ledger.toml reads %q, want %q", s, want)
	}
	if !slices.Contains(w.ran(), stageSettings) {
		t.Errorf("AddContact() ran %q, want .ledger.toml staged", w.ran())
	}
}

func TestAddContactRefusesAndWritesNothing(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{"Counsel", "counsel is a contact already, as " + counsel},
		{"", "a name is needed, and none was given"},
		{"Claude", "no one but Claude goes by the name Claude"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			w := newWorld(t, "")

			_, err := people.AddContact(t.Context(), w.project(t), w.git, tt.name, func() record.Contact { return newCounts })

			if err == nil || err.Error() != tt.want {
				t.Errorf("AddContact(%q) error = %v, want %q", tt.name, err, tt.want)
			}
			if s := w.settings(t); s != settingsOf("") || slices.Contains(w.ran(), stageSettings) {
				t.Errorf("AddContact(%q) that was refused wrote %q", tt.name, s)
			}
		})
	}
}
