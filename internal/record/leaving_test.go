package record

import (
	"errors"
	"testing"
)

// dana is one of the world's people who has left.
const dana Person = "p3t6h5"

// danaLeft is Dana's line, marked as having left.
var danaLeft = Named[Person]{ID: dana, Name: "Dana", Left: "2026-12-05"}

// withDana is the world's people, with Dana, who has left.
func withDana() People {
	return people().With(danaLeft)
}

func TestNamePrintsOneWhoHasLeftWithTheMarkAndHandleTheirNameAlone(t *testing.T) {
	p := withDana()

	if got := p.Name(string(dana)); got != "Dana (left)" {
		t.Errorf("Name(%s) = %q, want Dana (left)", dana, got)
	}
	if got := p.Handle(string(dana)); got != "Dana" {
		t.Errorf("Handle(%s) = %q, want Dana, the word a command takes", dana, got)
	}
	if got := p.Name(string(lee)); got != "Lee" {
		t.Errorf("Name(%s) = %q, want Lee, still on the project", lee, got)
	}
}

func TestNameInMarksOneWhoHasLeftInsideBracketsOfItsOwn(t *testing.T) {
	p := withDana()

	for id, want := range map[Person]string{dana: "Dana, left", lee: "Lee"} {
		if got := p.NameIn(string(id)); got != want {
			t.Errorf("NameIn(%s) = %q, want %q", id, got, want)
		}
	}
}

func TestHasLeftIsOnlyOneOfThePeopleMarkedAsHavingLeft(t *testing.T) {
	p := withDana()
	for id, want := range map[Person]bool{dana: true, lee: false, "p9gxne": false, Claude: false} {
		if got := p.HasLeft(id); got != want {
			t.Errorf("HasLeft(%s) = %v, want %v", id, got, want)
		}
	}
}

// Their coming back is for the people still on the project, so the
// refusal at their keyboard gives no fix to act on.
func TestJoinedRefusesAMachinesPersonWhoHasLeftWithNoFix(t *testing.T) {
	err := withDana().Joined(dana)

	left, ok := errors.AsType[*LeftError](err)
	if !ok {
		t.Fatalf("Joined(%s) = %v, want a *LeftError", dana, err)
	}
	if want := "Dana has left this project, so record nothing on this machine; whether Dana comes back is for the people still on it, one of whom takes left off their line"; left.Error() != want {
		t.Errorf("Joined(%s) = %q, want %q", dana, left.Error(), want)
	}
	if left.Fix() != "" {
		t.Errorf("Joined(%s) fix = %q, want none", dana, left.Fix())
	}
}

func TestEnsureStayingRefusesANewLineNamingOneWhoHasLeft(t *testing.T) {
	tests := []struct {
		name  string
		entry Entry
		field string
	}{
		{"in by", Entry{By: dana}, "by"},
		{"in for", Entry{By: lee, For: dana}, "for"},
		{"in agreed", Entry{By: lee, Agreed: []Person{dana}}, "agreed"},
		{"in with", Entry{By: Claude, With: dana}, "with"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := NewRules(withDana()).EnsureStaying(tt.entry)

			want := tt.field + " names Dana, who left the project on 2026-12-05: a new entry names only Claude and the people still on it"
			if left, ok := errors.AsType[*LeftError](err); !ok || left.Error() != want {
				t.Errorf("EnsureStaying(%+v) = %v, want a *LeftError: %q", tt.entry, err, want)
			}
		})
	}
}

// A line made while they were on the project merges in after they leave:
// the check holds it to their being listed, never to their staying (D90).
func TestEnsurePeoplePassesALineNamingOneWhoHasLeft(t *testing.T) {
	e := Entry{By: dana, For: dana, With: dana, Agreed: []Person{dana}}

	if err := NewRules(withDana()).EnsurePeople(e); err != nil {
		t.Errorf("EnsurePeople(%+v) = %v, want it passed: Dana is still one of the people", e, err)
	}
}

func TestStayingRefusesOnlyOneWhoHasLeftSayingHowTheyComeBack(t *testing.T) {
	p := withDana()
	for _, id := range []Person{lee, "p9gxne", Claude} {
		if err := p.Staying(id); err != nil {
			t.Errorf("Staying(%s) = %v, want nil", id, err)
		}
	}
	err := p.Staying(dana)
	if want := "Dana left the project on 2026-12-05, and only the people still on it join or hold access"; errText(err) != want {
		t.Errorf("Staying(%s) = %v, want %q", dana, err, want)
	}
}

func TestEnsureListedRefusesAPersonsIDThePeopleDontList(t *testing.T) {
	gone := SectionAt(Session{Day: "2026-12-01", Person: "p9gxne"}, "billing")
	tests := []struct {
		name  string
		entry Entry
		want  string // "" where it passes
	}{
		{"the people listed, those who have left among them", Entry{By: Claude, With: dana, For: lee, Agreed: []Person{dana}, Said: SectionAt(Session{Day: "2026-12-01", Person: dana}, "billing")}, ""},
		{"a frozen file's place", Entry{By: lee, Said: Place{Frozen: "specs/built/first.md#scope"}}, ""},
		{"in by", Entry{By: "p9gxne"}, "by names p9gxne, whom .ledger/people.toml doesn't list, and a person's line never leaves it"},
		{"in for", Entry{By: lee, For: "p9gxne"}, "for names p9gxne, whom .ledger/people.toml doesn't list, and a person's line never leaves it"},
		{"in agreed", Entry{By: lee, Agreed: []Person{"p9gxne"}}, "agreed names p9gxne, whom .ledger/people.toml doesn't list, and a person's line never leaves it"},
		{"in with", Entry{By: Claude, With: "p9gxne"}, "with names p9gxne, whom .ledger/people.toml doesn't list, and a person's line never leaves it"},
		{"in said", Entry{By: lee, Said: gone}, "said names p9gxne, whom .ledger/people.toml doesn't list, and a person's line never leaves it"},
		{"in cites", Entry{By: lee, Cites: []Place{gone}}, "cites names p9gxne, whom .ledger/people.toml doesn't list, and a person's line never leaves it"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := NewRules(withDana()).EnsureListed(tt.entry)

			if got := errText(err); got != tt.want {
				t.Errorf("EnsureListed(%+v) = %q, want %q", tt.entry, got, tt.want)
			}
		})
	}
}

func TestUnlistedErrorSaysToPutTheLineBackAsItWasOrElseLeave(t *testing.T) {
	err := &UnlistedError{Field: "by", ID: "p9gxne"}

	if want := "put their line back in .ledger/people.toml as it was, as a commit before it was taken out holds it, with left if they had left; then, if they hadn't, run ledger leave p9gxne"; err.Fix() != want {
		t.Errorf("Fix() = %q, want %q", err.Fix(), want)
	}
}

func TestAddRefusesANewEntryNamingOneWhoHasLeftAndWritesNothing(t *testing.T) {
	tests := []struct {
		name  string
		entry obj
		field string
	}{
		{"by name, in by", dec("by", "Dana"), "by"},
		{"by id, in by", dec("by", string(dana)), "by"},
		{"in for", question("for", "Dana"), "for"},
		{"in agreed", dec("by", "Claude", "agreed", ids("Dana")), "agreed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.rules.People = withDana()

			_, err := w.add(tt.entry)

			want := "new entry: " + tt.field + " names Dana, who left the project on 2026-12-05: a new entry names only Claude and the people still on it"
			if err == nil || err.Error() != want || len(w.log.text) != 0 {
				t.Errorf("add(%s) = %v, writing %q; want %q, and nothing written", tt.entry.json(t), err, w.log.text, want)
			}
		})
	}
}

func TestAddRefusesWhileTheMachinesPersonHasLeft(t *testing.T) {
	w := newWorld(t)
	w.rules.People = withDana()
	w.keyboard = dana

	_, err := w.add(dec("by", "Claude"))

	if _, ok := errors.AsType[*LeftError](err); !ok || len(w.log.text) != 0 {
		t.Errorf("add() at Dana's keyboard, Dana having left = %v, writing %q; want a *LeftError, and nothing written", err, w.log.text)
	}
}

func TestEntriesNamingOneWhoHasLeftStayValid(t *testing.T) {
	w := newWorld(t)
	w.rules.People = people().With(Named[Person]{ID: dana, Name: "Dana"})
	w.must(question("by", "Dana", "for", "Dana"), dec("by", "Claude", "agreed", ids("Dana")))
	w.rules.People = withDana()

	s := w.state()

	if s.For("Q1") != dana || !s.Agreed("D1") {
		t.Errorf("replayed with Dana left: For(Q1) = %s, Agreed(D1) = %v; want Dana's question, and the decision she agreed, as they were (D90)", s.For("Q1"), s.Agreed("D1"))
	}
}
