package people_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"filippo.io/age"

	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/people"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// today is the day the leaving tests' clock gives.
var today = time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)

// revoking is a fake of taking access away: it notes whom it took, and
// gives done, or refuses with refusal.
type revoking struct {
	took    []record.Person
	done    encryption.Changed
	refusal error
}

func (r *revoking) Revoke(_ context.Context, _ project.Project, _ []age.Identity, person record.Named[record.Person]) (encryption.Changed, error) {
	r.took = append(r.took, person.ID)
	return r.done, r.refusal
}

func (w *world) leaver(access *revoking) people.Leaver {
	return people.Leaver{Git: w.git, Now: func() time.Time { return today }, Access: access}
}

// daliaLeft is a world's people file with Dalia marked as having left on
// day.
func daliaLeft(day string) string {
	return strings.Replace(theirPeople, `name = "Dalia" }`, `name = "Dalia", left = `+day+` }`, 1)
}

func TestLeaveMarksTheLineWithTheDayKeepingItsIDAndNameAndStagesIt(t *testing.T) {
	for _, name := range []string{"Dalia", dalia, " dalia "} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, "")
			w.machine(lee)
			access := &revoking{}

			gone, err := w.leaver(access).Leave(t.Context(), w.project(t), people.Leave{Name: name})

			if want := (record.Named[record.Person]{ID: dalia, Name: "Dalia", Left: "2026-12-17"}); err != nil || gone.Person != want {
				t.Fatalf("Leave(%q) = %+v, %v; want %+v", name, gone, err, want)
			}
			if got, want := w.people(t), daliaLeft("2026-12-17"); got != want {
				t.Errorf("people file after Leave(%q) = %q, want %q", name, got, want)
			}
			if !slices.Contains(w.ran(), stagePeople) || !slices.Equal(access.took, []record.Person{dalia}) {
				t.Errorf("Leave(%q) of a record kept plain ran %q and took access from %v; want the people file staged, and Dalia's access taken, as encryption turned off keeps it", name, w.ran(), access.took)
			}
		})
	}
}

func TestLeaveOfAnEncryptedRecordTakesTheirAccessFirst(t *testing.T) {
	w := newWorld(t, encrypted)
	w.machine(lee)
	access := &revoking{done: encryption.Changed{Key: "K2", Removed: dalia, Locked: []record.Holder{lee}}}

	gone, err := w.leaver(access).Leave(t.Context(), w.project(t), people.Leave{Name: "Dalia"})

	if err != nil || !slices.Equal(access.took, []record.Person{dalia}) || gone.Access.Key != "K2" || gone.Access.Removed != dalia {
		t.Errorf("Leave(Dalia) of an encrypted record = %+v, %v, taking access from %v; want Dalia's access taken, and what that did", gone, err, access.took)
	}
	if got := w.people(t); got != daliaLeft("2026-12-17") {
		t.Errorf("people file after Leave(Dalia) = %q, want Dalia marked", got)
	}
}

func TestLeaveRefusingToTakeAccessMarksNoOne(t *testing.T) {
	w := newWorld(t, encrypted)
	w.machine(lee)
	locked := errors.New("the record is locked on this machine")

	_, err := w.leaver(&revoking{refusal: locked}).Leave(t.Context(), w.project(t), people.Leave{Name: "Dalia"})

	if !errors.Is(err, locked) || w.people(t) != theirPeople || slices.Contains(w.ran(), stagePeople) {
		t.Errorf("Leave(Dalia), access refused = %v, people file %q, ran %q; want the refusal, and Dalia's line as it was", err, w.people(t), w.ran())
	}
}

func TestLeaveRefusesAndWritesNothing(t *testing.T) {
	tests := []struct {
		name    string
		people  string
		machine string
		leaves  string
		want    string
		wantFix string
	}{
		{name: "Claude", leaves: "claude", want: "Claude is never one of the people, so never leaves"},
		{name: "a contact", leaves: "counsel", want: "counsel is a contact, outside Ledger, and only the people leave: a contact's line stays as it is"},
		{
			name: "a name no one goes by", leaves: "Sam",
			want: "Sam isn't one of the people", wantFix: "name one of the people, by their name or their id, as .ledger/people.toml lists them",
		},
		{name: "someone who has left already", people: daliaLeft("2026-12-01"), leaves: "Dalia", want: "Dalia left the project already, on 2026-12-01"},
		{
			name: "the person at the keyboard", leaves: "Lee",
			want: "Lee is the person at the keyboard, and someone else marks them as having left", wantFix: "another of the people runs ledger leave Lee, on their own machine",
		},
		{
			name: "from a machine whose person isn't one of the people", machine: newPerson, leaves: "Dalia",
			want:    "this machine's person, " + newPerson + " in git's config, isn't one of the project's people, so nothing says whose session this is",
			wantFix: "join the project, as the person at the keyboard: ledger join --name NAME",
		},
		{
			name: "from a machine whose person has left", people: daliaLeft("2026-12-01"), machine: dalia, leaves: "Lee",
			want: "Dalia has left this project, so record nothing on this machine; whether Dalia comes back is for the people still on it, one of whom takes left off their line",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, encrypted)
			if tt.people != "" {
				write(t, w.root+"/.ledger/people.toml", tt.people)
			}
			w.machine(lee)
			if tt.machine != "" {
				w.machine(tt.machine)
			}
			before := w.people(t)
			access := &revoking{}

			_, err := w.leaver(access).Leave(t.Context(), w.project(t), people.Leave{Name: tt.leaves})

			if err == nil || err.Error() != tt.want || fixOf(err) != tt.wantFix {
				t.Errorf("Leave(%s) = %v, fix %q; want %q, fix %q", tt.leaves, err, fixOf(err), tt.want, tt.wantFix)
			}
			if w.people(t) != before || slices.Contains(w.ran(), stagePeople) || len(access.took) != 0 {
				t.Errorf("Leave(%s), refused, left the people file %q, ran %q and took access from %v; want nothing changed", tt.leaves, w.people(t), w.ran(), access.took)
			}
		})
	}
}

func TestJoinRefusesOneWhoHasLeftSayingHowTheyComeBack(t *testing.T) {
	const (
		elsewhere = "Dalia left the project on 2026-12-01, and only the people still on it join or hold access"
		back      = "if Dalia is back on the project, take left = 2026-12-01 off their line in .ledger/people.toml, commit it and push; then they join again with ledger join --name Dalia"
	)
	tests := []struct {
		name    string
		machine string
		joins   string
		want    string
		wantFix string // none on their own machine: their coming back is for the people still on the project
	}{
		{"by name, on a machine with no person", "", "Dalia", elsewhere, back},
		{"by id, on a machine with no person", "", dalia, elsewhere, back},
		{"on their own machine", dalia, "Dalia", "Dalia has left this project, so record nothing on this machine; whether Dalia comes back is for the people still on it, one of whom takes left off their line", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, "")
			write(t, w.root+"/.ledger/people.toml", daliaLeft("2026-12-01"))
			if tt.machine != "" {
				w.machine(tt.machine)
			}

			_, err := w.joiner(needed()).Join(t.Context(), w.project(t), people.Join{Name: tt.joins})

			if err == nil || err.Error() != tt.want || fixOf(err) != tt.wantFix {
				t.Errorf("Join(%s) = %v, fix %q; want %q, fix %q", tt.joins, err, fixOf(err), tt.want, tt.wantFix)
			}
			if slices.ContainsFunc(w.ran(), func(c string) bool { return strings.HasPrefix(c, "config --global --replace-all") || c == stagePeople }) {
				t.Errorf("Join(%s), refused, ran %q; want nothing set or staged", tt.joins, w.ran())
			}
		})
	}
}
