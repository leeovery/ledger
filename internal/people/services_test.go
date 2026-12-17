package people_test

import (
	"context"
	"errors"
	"path/filepath"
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

// githubChecks is the id of GitHub checks, the service a serving world
// lists, and newService the id the tests draw for a new one.
const (
	githubChecks = "s4abcd"
	newService   = "s9new2"
)

// servingPeople is a world's people file with GitHub checks among the
// services.
var servingPeople = strings.Replace(theirPeople, "services = [\n]", "services = [\n  { id = \""+githubChecks+"\", name = \"GitHub checks\" },\n\n]", 1)

// serving lists GitHub checks among w's services.
func (w *world) serving(t *testing.T) *world {
	t.Helper()
	write(t, filepath.Join(w.root, ".ledger", "people.toml"), servingPeople)
	return w
}

// granting is a fake of giving a service access: it notes the service and
// the key it was given, and gives done, or refuses with refusal.
type granting struct {
	service record.Named[record.Service]
	key     string
	done    encryption.Changed
	refusal error
}

func (g *granting) AddService(_ context.Context, _ project.Project, _ []age.Identity, service record.Named[record.Service], recipient string) (encryption.Changed, error) {
	g.service, g.key = service, recipient
	return g.done, g.refusal
}

func (w *world) serviceAdder(access *granting) people.ServiceAdder {
	return people.ServiceAdder{Git: w.git, NewService: func() record.Service { return newService }, Access: access}
}

// revokingService is a fake of taking a service's access away: it notes
// the service, and gives done, or refuses with refusal.
type revokingService struct {
	took    []record.Service
	done    encryption.Changed
	refusal error
}

func (r *revokingService) RemoveService(_ context.Context, _ project.Project, _ []age.Identity, service record.Named[record.Service]) (encryption.Changed, error) {
	r.took = append(r.took, service.ID)
	return r.done, r.refusal
}

func (w *world) serviceRemover(access *revokingService) people.ServiceRemover {
	return people.ServiceRemover{Git: w.git, Now: func() time.Time { return today }, Access: access}
}

// checksRemoved is a world's people file with GitHub checks marked removed
// on day.
func checksRemoved(day string) string {
	return strings.Replace(servingPeople, `name = "GitHub checks" }`, `name = "GitHub checks", removed = `+day+` }`, 1)
}

func TestServiceAddGivesItAccessThenListsItLastAndStagesThePeopleFile(t *testing.T) {
	w := newWorld(t, encrypted).serving(t)
	access := &granting{done: encryption.Changed{Locked: []record.Holder{newService}}}

	got, err := w.serviceAdder(access).Add(t.Context(), w.project(t), people.AddService{Name: " Nightly build ", Key: "age1pq1key"})

	nightly := record.Named[record.Service]{ID: newService, Name: "Nightly build"}
	if err != nil || got.Service != nightly || !slices.Equal(got.Access.Locked, []record.Holder{newService}) {
		t.Fatalf("Add(Nightly build) = %+v, %v; want %+v, its access file locked", got, err, nightly)
	}
	if access.service != nightly || access.key != "age1pq1key" {
		t.Errorf("Add(Nightly build) gave %+v access for %q, want %+v for age1pq1key", access.service, access.key, nightly)
	}
	want := strings.Replace(servingPeople, "GitHub checks\" },\n\n]", "GitHub checks\" },\n\n  { id = \""+newService+"\", name = \"Nightly build\" },\n\n]", 1)
	if got := w.people(t); got != want || !slices.Contains(w.ran(), stagePeople) {
		t.Errorf("people file after Add(Nightly build) = %q, ran %q; want %q, staged", got, w.ran(), want)
	}
}

func TestServiceAddRefusesAndWritesNothing(t *testing.T) {
	fix := "give the service a name of its own, such as the system it runs in and what it does"
	tests := []struct {
		name  string
		adds  string
		want  string
		fixed string
	}{
		{name: "no name", adds: " ", want: "no name is given", fixed: fix},
		{name: "Claude's name", adds: "claude", want: "no one but Claude goes by the name Claude", fixed: fix},
		{name: "a person's name", adds: "LEE", want: "Lee is the name of one of the people, as " + lee + ", and a person, a contact and a service never share a name", fixed: fix},
		{name: "a contact's name", adds: "counsel", want: "counsel is a contact's name, as " + counsel + ", and a person, a contact and a service never share a name", fixed: fix},
		{name: "a service's name", adds: "github checks", want: "GitHub checks is a service's name, as " + githubChecks + ", and no two services share one", fixed: fix},
		{name: "a name shaped as a person's id", adds: "p8nbdy", want: "p8nbdy is shaped as a person's id, and an id is never a name", fixed: fix},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, encrypted).serving(t)
			access := &granting{}

			_, err := w.serviceAdder(access).Add(t.Context(), w.project(t), people.AddService{Name: tt.adds, Key: "age1pq1key"})

			if err == nil || err.Error() != tt.want || fixOf(err) != tt.fixed {
				t.Errorf("Add(%q) = %v, fix %q; want %q, fix %q", tt.adds, err, fixOf(err), tt.want, tt.fixed)
			}
			if w.people(t) != servingPeople || slices.Contains(w.ran(), stagePeople) || access.service.ID != "" {
				t.Errorf("Add(%q), refused, left the people file %q, ran %q, gave %+v access; want nothing changed", tt.adds, w.people(t), w.ran(), access.service)
			}
		})
	}
}

// Access comes first, so a refusal to give it, a record kept plain or
// locked here among them, lists nothing.
func TestServiceAddRefusedAccessListsNothing(t *testing.T) {
	w := newWorld(t, "").serving(t)
	plain := errors.New("the record isn't encrypted")

	_, err := w.serviceAdder(&granting{refusal: plain}).Add(t.Context(), w.project(t), people.AddService{Name: "Nightly build", Key: "age1pq1key"})

	if !errors.Is(err, plain) || w.people(t) != servingPeople || slices.Contains(w.ran(), stagePeople) {
		t.Errorf("Add(Nightly build), access refused = %v, people file %q, ran %q; want the refusal, and the people file as it was", err, w.people(t), w.ran())
	}
}

func TestServiceAddRefusesARecordOfAnOlderFormat(t *testing.T) {
	w := newWorld(t, "")
	write(t, filepath.Join(w.root, ".ledger.toml"), "format = 6\nowner = \"Lee\"\n")
	access := &granting{}

	_, err := w.serviceAdder(access).Add(t.Context(), w.project(t), people.AddService{Name: "Nightly build", Key: "age1pq1key"})

	if err == nil || err.Error() != olderFormat || access.service.ID != "" {
		t.Errorf("Add() of a format 6 record = %v, giving %+v access; want %q, and none given", err, access.service, olderFormat)
	}
}

// A removed service keeps its line, marked removed, as a line taken out
// comes back in a merge by union (D3kx4v).
func TestServiceRemoveTakesItsAccessThenMarksItsLineRemoved(t *testing.T) {
	for _, name := range []string{"GitHub checks", "github CHECKS", githubChecks} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, encrypted).serving(t)
			access := &revokingService{done: encryption.Changed{Key: "K2", Removed: githubChecks, Locked: []record.Holder{lee}}}

			got, err := w.serviceRemover(access).Remove(t.Context(), w.project(t), people.RemoveService{Name: name})

			github := record.Named[record.Service]{ID: githubChecks, Name: "GitHub checks", Left: "2026-12-17"}
			if err != nil || got.Service != github || got.Access.Key != "K2" || !slices.Equal(access.took, []record.Service{githubChecks}) {
				t.Fatalf("Remove(%q) = %+v, %v, taking access from %v; want GitHub checks' access taken, and what that did", name, got, err, access.took)
			}
			if got, want := w.people(t), checksRemoved("2026-12-17"); got != want || !slices.Contains(w.ran(), stagePeople) {
				t.Errorf("people file after Remove(%q) = %q, ran %q; want GitHub checks' line marked removed, %q, staged", name, got, w.ran(), want)
			}
		})
	}
}

func TestServiceRemoveRefusesAServiceRemovedAlready(t *testing.T) {
	w := newWorld(t, encrypted)
	write(t, filepath.Join(w.root, ".ledger", "people.toml"), checksRemoved("2026-12-01"))
	access := &revokingService{}

	_, err := w.serviceRemover(access).Remove(t.Context(), w.project(t), people.RemoveService{Name: "GitHub checks"})

	want, fix := "GitHub checks was removed already, on 2026-12-01", "to bring it back, give it a key again with ledger service add 'GitHub checks' KEY"
	if err == nil || err.Error() != want || fixOf(err) != fix || len(access.took) != 0 {
		t.Errorf("Remove(GitHub checks), removed already = %v, fix %q, taking access from %v; want %q, fix %q, and none taken", err, fixOf(err), access.took, want, fix)
	}
}

// Adding a service under the name of one removed brings that one back,
// its id kept, rather than listing a second of one name (D3kx4v).
func TestServiceAddOfARemovedServicesNameBringsItBack(t *testing.T) {
	w := newWorld(t, encrypted)
	write(t, filepath.Join(w.root, ".ledger", "people.toml"), checksRemoved("2026-12-01"))
	access := &granting{done: encryption.Changed{Locked: []record.Holder{githubChecks}}}

	got, err := w.serviceAdder(access).Add(t.Context(), w.project(t), people.AddService{Name: "github checks", Key: "age1pq1key"})

	github := record.Named[record.Service]{ID: githubChecks, Name: "GitHub checks"}
	if err != nil || got.Service != github || !got.Back || access.service != github || access.key != "age1pq1key" {
		t.Fatalf("Add(github checks), removed = %+v, %v, giving %+v access; want GitHub checks brought back, its id kept", got, err, access.service)
	}
	if got := w.people(t); got != servingPeople || !slices.Contains(w.ran(), stagePeople) {
		t.Errorf("people file after bringing GitHub checks back = %q, ran %q; want its mark taken off, %q, staged", got, w.ran(), servingPeople)
	}
}

func TestServiceRemoveRefusingToTakeAccessKeepsItsLine(t *testing.T) {
	w := newWorld(t, encrypted).serving(t)
	locked := errors.New("the record is locked on this machine")

	_, err := w.serviceRemover(&revokingService{refusal: locked}).Remove(t.Context(), w.project(t), people.RemoveService{Name: "GitHub checks"})

	if !errors.Is(err, locked) || w.people(t) != servingPeople || slices.Contains(w.ran(), stagePeople) {
		t.Errorf("Remove(GitHub checks), access refused = %v, people file %q, ran %q; want the refusal, and its line as it was", err, w.people(t), w.ran())
	}
}

func TestServiceRemoveRefusesWhatIsntAServiceAndWritesNothing(t *testing.T) {
	tests := []struct {
		removes string
		want    string
		fix     string
	}{
		{"claude", "Claude is no service, and never holds access", ""},
		{"Dalia", "Dalia is one of the people, not a service", ""},
		{dalia, dalia + " is one of the people, not a service", ""},
		{"counsel", "counsel is a contact, outside Ledger, not a service", ""},
		{"s5bcde", "s5bcde isn't a service", "name a service, by its name or its id, as .ledger/people.toml lists the services"},
	}
	for _, tt := range tests {
		t.Run(tt.removes, func(t *testing.T) {
			w := newWorld(t, encrypted).serving(t)
			access := &revokingService{}

			_, err := w.serviceRemover(access).Remove(t.Context(), w.project(t), people.RemoveService{Name: tt.removes})

			if err == nil || err.Error() != tt.want || fixOf(err) != tt.fix {
				t.Errorf("Remove(%q) = %v, fix %q; want %q, fix %q", tt.removes, err, fixOf(err), tt.want, tt.fix)
			}
			if w.people(t) != servingPeople || len(access.took) != 0 {
				t.Errorf("Remove(%q), refused, left the people file %q, took access from %v; want nothing changed", tt.removes, w.people(t), access.took)
			}
		})
	}
}

// A machine whose person has left records nothing, so changes no service,
// as it adds no contact (D3nyz2).
func TestTheServiceCommandsRefuseAMachineWhosePersonHasLeft(t *testing.T) {
	w := newWorld(t, encrypted)
	write(t, filepath.Join(w.root, ".ledger", "people.toml"), strings.Replace(servingPeople, `name = "Dalia" }`, `name = "Dalia", left = 2026-12-01 }`, 1))
	w.machine(dalia)
	adding, removing := &granting{}, &revokingService{}

	_, addErr := w.serviceAdder(adding).Add(t.Context(), w.project(t), people.AddService{Name: "Nightly build", Key: "age1pq1key"})
	_, removeErr := w.serviceRemover(removing).Remove(t.Context(), w.project(t), people.RemoveService{Name: "GitHub checks"})

	want := "Dalia has left this project, so record nothing on this machine; whether Dalia comes back is for the people still on it, one of whom takes left off their line"
	for _, err := range []error{addErr, removeErr} {
		if err == nil || err.Error() != want {
			t.Errorf("a service command on Dalia's machine, Dalia having left = %v, want %q", err, want)
		}
	}
	if adding.service.ID != "" || len(removing.took) != 0 {
		t.Errorf("the service commands, refused, gave %+v access and took it from %v; want neither", adding.service, removing.took)
	}
}

// A service is never the person at the keyboard: joining under its name or
// its id is refused (D7nsx4).
func TestJoinRefusesAServicesNameOrID(t *testing.T) {
	for _, name := range []string{"GitHub checks", githubChecks} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, "").serving(t)

			_, err := w.joiner(&asking{}).Join(t.Context(), w.project(t), people.Join{Name: name})

			want, fix := "GitHub checks is a service, which holds access and never joins: a service is never the person at the keyboard", "join under a name of your own, such as your full name"
			if err == nil || err.Error() != want || fixOf(err) != fix {
				t.Errorf("Join(%q) = %v, fix %q; want %q, fix %q", name, err, fixOf(err), want, fix)
			}
			if w.people(t) != servingPeople || slices.ContainsFunc(w.ran(), isWrite) {
				t.Errorf("Join(%q), refused, wrote %q, ran %q; want nothing written", name, w.people(t), w.ran())
			}
		})
	}
}

func TestLeaveRefusesAServiceSayingToRemoveIt(t *testing.T) {
	for _, name := range []string{"GitHub checks", githubChecks} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, encrypted).serving(t)
			w.machine(lee)
			access := &revoking{}

			_, err := w.leaver(access).Leave(t.Context(), w.project(t), people.Leave{Name: name})

			want, fix := "GitHub checks is a service, and only the people leave", "take it out with ledger service remove 'GitHub checks', which takes its access too"
			if err == nil || err.Error() != want || fixOf(err) != fix {
				t.Errorf("Leave(%q) = %v, fix %q; want %q, fix %q", name, err, fixOf(err), want, fix)
			}
			if w.people(t) != servingPeople || len(access.took) != 0 {
				t.Errorf("Leave(%q), refused, left the people file %q, took access from %v; want nothing changed", name, w.people(t), access.took)
			}
		})
	}
}

func TestLeaveRefusesAServiceRemovedSayingSo(t *testing.T) {
	w := newWorld(t, encrypted)
	write(t, filepath.Join(w.root, ".ledger", "people.toml"), checksRemoved("2026-12-01"))
	w.machine(lee)

	_, err := w.leaver(&revoking{}).Leave(t.Context(), w.project(t), people.Leave{Name: "GitHub checks"})

	if want := "GitHub checks is a service, removed on 2026-12-01, and only the people leave"; err == nil || err.Error() != want || fixOf(err) != "" {
		t.Errorf("Leave(GitHub checks), removed = %v, fix %q; want %q, and no fix", err, fixOf(err), want)
	}
}

// A service's id in ledger.person is refused as any setting that isn't a
// person's id is, so a service is never the person at the keyboard.
func TestAMachinesPersonHoldingAServicesIDIsRefused(t *testing.T) {
	w := newWorld(t, "").serving(t)
	w.machine(githubChecks)

	_, err := project.MachinePerson(t.Context(), w.project(t).Git(w.git))

	if _, ok := errors.AsType[*project.PersonSettingError](err); !ok {
		t.Errorf("MachinePerson() with ledger.person = %s = %v, want a *PersonSettingError", githubChecks, err)
	}
}
