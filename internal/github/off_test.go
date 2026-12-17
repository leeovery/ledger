package github_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/gh"
	"github.com/leeovery/ledger/internal/github"
	"github.com/leeovery/ledger/internal/people"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// removing is a fake of taking a service out, as ledger service remove
// does: it notes what it was given, and gives done, or refuses with
// refusal.
type removing struct {
	refusal error
	in      []people.RemoveService
}

func (r *removing) Remove(_ context.Context, p project.Project, in people.RemoveService) (people.ServiceChanged, error) {
	r.in = append(r.in, in)
	if r.refusal != nil {
		return people.ServiceChanged{}, r.refusal
	}
	s, _ := p.Rules().People.ServiceOf(in.Name)
	s.Left = "2026-12-17"
	return people.ServiceChanged{Service: s, Access: encryption.Changed{Key: "0c3869a7", Locked: []record.Holder{lee}}}, nil
}

func (w *world) disabler(gh *fakeGitHub, service *removing) github.Disabler {
	return github.Disabler{Git: w.git, GitHub: gh, Service: service}
}

// withWorkflow writes the workflow Ledger 1.4.1 writes into the world.
func (w *world) withWorkflow(t *testing.T) *world {
	t.Helper()
	write(t, filepath.Join(w.root, github.WorkflowPath), string(github.Workflow("1.4.1", "main")))
	return w
}

func TestOffOnAPlainRecordTakesTheWorkflowOutAlone(t *testing.T) {
	w := newWorld(t, "").withWorkflow(t)
	gh, service := &fakeGitHub{signedOut: errors.New("never asked")}, &removing{}

	done, err := w.disabler(gh, service).Disable(t.Context(), w.project(t), github.Off{})

	if err != nil || !done.Workflow || done.Removed.Service.ID != "" || done.Deleted {
		t.Fatalf("Disable() of a plain record = %+v, %v; want the workflow taken out alone", done, err)
	}
	if _, ok := w.workflow(t); ok || !slices.Contains(w.ran(), stageTakenFlow) {
		t.Errorf("Disable() left the workflow there, or ran %q; want it gone and its removal staged", w.ran())
	}
	if len(gh.calls) != 0 || len(service.in) != 0 {
		t.Errorf("Disable() of a plain record asked gh %q and removed %+v; want neither", gh.calls, service.in)
	}
}

func TestOffRemovesTheServiceThenDeletesItsSecret(t *testing.T) {
	w := newWorld(t, encrypted).listing(t, serving("")).withWorkflow(t)
	gh, service := &fakeGitHub{}, &removing{}

	done, err := w.disabler(gh, service).Disable(t.Context(), w.project(t), github.Off{})

	if err != nil || !done.Workflow || done.Removed.Service.ID != githubChecks || !done.Deleted || done.Repo != "acme/shop" {
		t.Fatalf("Disable() = %+v, %v; want the workflow out, GitHub checks removed and its secret deleted from acme/shop", done, err)
	}
	if len(service.in) != 1 || service.in[0].Name != githubChecks {
		t.Errorf("Disable() removed %+v, want GitHub checks alone, by its id", service.in)
	}
	if want := []string{"signed in", "delete LEDGER_KEY of acme/shop"}; !slices.Equal(gh.calls, want) {
		t.Errorf("Disable() asked gh %q, want %q", gh.calls, want)
	}
}

// A service removed already is no longer the check's, and its secret was
// deleted when it was removed by github off.
func TestOffLeavesAServiceRemovedAlreadyAlone(t *testing.T) {
	w := newWorld(t, encrypted).listing(t, serving(", removed = 2026-12-17")).withWorkflow(t)
	gh, service := &fakeGitHub{}, &removing{}

	done, err := w.disabler(gh, service).Disable(t.Context(), w.project(t), github.Off{})

	if err != nil || !done.Workflow || len(service.in) != 0 || len(gh.calls) != 0 {
		t.Errorf("Disable() with GitHub checks removed = %+v, %v, removed %+v, asked gh %q; want the workflow out alone", done, err, service.in, gh.calls)
	}
}

func TestOffSaysWhatItDidWhereTheSecretCantBeDeleted(t *testing.T) {
	w := newWorld(t, encrypted).listing(t, serving("")).withWorkflow(t)
	gh := &fakeGitHub{deleteErr: errors.New("gh secret delete: HTTP 403: Resource not accessible by integration")}

	done, err := w.disabler(gh, &removing{}).Disable(t.Context(), w.project(t), github.Off{})

	want := "can't delete the LEDGER_KEY secret of acme/shop: gh secret delete: HTTP 403: Resource not accessible by integration; its key opens nothing recorded after, as GitHub checks is removed"
	if err == nil || err.Error() != want || !done.Workflow || done.Removed.Service.ID != githubChecks || done.Deleted {
		t.Errorf("Disable() with the secret undeleted = %+v, %v; want the workflow out and GitHub checks removed, then %q", done, err, want)
	}
}

// A secret someone deleted already, on GitHub, is as off would leave it.
func TestOffCountsASecretAlreadyGoneAsDeleted(t *testing.T) {
	w := servingWithWorkflow(t)
	hub := &fakeGitHub{deleteErr: fmt.Errorf("gh secret delete: %w", gh.ErrNoSecret)}

	done, err := w.disabler(hub, &removing{}).Disable(t.Context(), w.project(t), github.Off{})

	if err != nil || !done.Deleted || !done.Workflow || done.Removed.Service.ID != githubChecks || !slices.Contains(hub.calls, "list secrets of acme/shop") {
		t.Errorf("Disable() with the secret gone already = %+v, %v, asking gh %q; want all done, the secret counted deleted once its secrets list", done, err, hub.calls)
	}
}

// servingWithWorkflow is a world of an encrypted record, listing GitHub
// checks, with Ledger's workflow.
func servingWithWorkflow(t *testing.T) *world {
	t.Helper()
	return newWorld(t, encrypted).listing(t, serving("")).withWorkflow(t)
}

func TestOffRefusesAndWritesNothing(t *testing.T) {
	tests := []struct {
		name    string
		world   func(t *testing.T) *world
		gh      *fakeGitHub
		service *removing
		want    string
	}{
		{
			name: "neither the workflow nor the service",
			world: func(t *testing.T) *world {
				t.Helper()
				return newWorld(t, encrypted)
			},
			gh: &fakeGitHub{}, service: &removing{},
			want: "the check on GitHub is off already: there's no .github/workflows/ledger.yml, and no service GitHub checks",
		},
		{
			name:  "gh signed out, with the service listed",
			world: servingWithWorkflow,
			gh:    &fakeGitHub{signedOut: errors.New("gh is not signed in to GitHub")}, service: &removing{},
			want: "the check on an encrypted record keeps its key as the repository's LEDGER_KEY secret, which needs gh signed in to GitHub: gh is not signed in to GitHub",
		},
		{
			name:  "a machine with no access, with the service listed",
			world: servingWithWorkflow,
			gh:    &fakeGitHub{}, service: &removing{refusal: encryption.ErrLockedHere},
			want: "ledger github off changes the access of GitHub checks, so needs a machine whose key opens the record, and no key here opens an access file in .ledger/access",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := tt.world(t)
			before := w.files(t)

			_, err := w.disabler(tt.gh, tt.service).Disable(t.Context(), w.project(t), github.Off{})

			if err == nil || err.Error() != tt.want {
				t.Errorf("Disable() = %v, want it refused, saying %q", err, tt.want)
			}
			sameFiles(t, w, before, "Disable(), refused,")
			if slices.Contains(tt.gh.calls, "delete LEDGER_KEY of acme/shop") {
				t.Errorf("Disable(), refused, asked gh %q; want no secret deleted", tt.gh.calls)
			}
		})
	}
}

// off leaves no empty folder of its own behind, and leaves alone a folder
// holding anything else, staging the workflow's removal all the same.
func TestOffTakesOutTheFoldersItLeavesEmpty(t *testing.T) {
	w := newWorld(t, "").withWorkflow(t)
	other := filepath.Join(w.root, ".github", "dependabot.yml")
	write(t, other, "version: 2\n")

	if _, err := w.disabler(&fakeGitHub{}, &removing{}).Disable(t.Context(), w.project(t), github.Off{}); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(w.root, ".github", "workflows")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Disable() left .github/workflows/, empty: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Errorf("Disable() took %s with it: %v", other, err)
	}
	if !slices.Contains(w.ran(), stageTakenFlow) {
		t.Errorf("Disable() with .github/ holding more ran %q; want the workflow's removal staged", w.ran())
	}
}

// GitHub answers a repository gh can't see as it answers a secret that
// isn't there: where gh can't list the repository's secrets, off says the
// repository can't be seen, rather than counting the secret deleted.
func TestOffRefusesASecretGoneWhereTheRepositoryCantBeSeen(t *testing.T) {
	w := servingWithWorkflow(t)
	hub := &fakeGitHub{deleteErr: fmt.Errorf("gh secret delete: %w", gh.ErrNoSecret), listErr: errors.New("gh secret list: HTTP 404: Not Found")}

	done, err := w.disabler(hub, &removing{}).Disable(t.Context(), w.project(t), github.Off{})

	want := "can't delete the LEDGER_KEY secret of acme/shop: GitHub answers it has no such secret, and gh can't list its secrets, so the repository can't be seen as gh is signed in: " +
		"gh secret list: HTTP 404: Not Found; its key opens nothing recorded after, as GitHub checks is removed"
	if err == nil || err.Error() != want || done.Deleted || !done.Workflow {
		t.Errorf("Disable() with the repository unseen = %+v, %v; want the workflow out, then %q", done, err, want)
	}
	if !slices.Contains(hub.calls, "list secrets of acme/shop") {
		t.Errorf("Disable() asked gh %q; want the secrets listed", hub.calls)
	}
}
