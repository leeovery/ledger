package encryption_test

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"filippo.io/age"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/encryption"
	"github.com/leeovery/ledger/internal/keys"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

const (
	// githubID is the id of GitHub checks, the service a serving world
	// lists.
	githubID = "s4abcd"
	// stageGitHub stages GitHub checks' access file.
	stageGitHub = "add -- :(top,literal).ledger/access/" + githubID
)

// github is GitHub checks as the people file lists it.
var github = record.Named[record.Service]{ID: githubID, Name: "GitHub checks"}

// serving lists GitHub checks among w's services, after the people and the
// contacts w's people file lists now.
func (w *world) serving(t *testing.T) {
	t.Helper()
	writeFile(t, filepath.Join(w.root, ".ledger", "people.toml"),
		w.read(t, ".ledger/people.toml")+"\nservices = [\n  { id = \""+githubID+"\", name = \"GitHub checks\" },\n]\n")
	w.git.Stdout(stageGitHub, "")
}

// servingRemoved lists GitHub checks among w's services, removed on 17
// Dec.
func (w *world) servingRemoved(t *testing.T) {
	t.Helper()
	writeFile(t, filepath.Join(w.root, ".ledger", "people.toml"),
		w.read(t, ".ledger/people.toml")+"\nservices = [\n  { id = \""+githubID+"\", name = \"GitHub checks\", removed = 2026-12-17 },\n]\n")
}

// relocks are the changes of access that lock the ring again for each
// access file, by what runs them.
func relocks(t *testing.T) map[string]func(encryption.Access, *encryptedWorld) (encryption.Changed, error) {
	t.Helper()
	return map[string]func(encryption.Access, *encryptedWorld) (encryption.Changed, error){
		"access rotate": func(a encryption.Access, e *encryptedWorld) (encryption.Changed, error) {
			return a.Rotate(t.Context(), e.project(t), e.held())
		},
		"access remove": func(a encryption.Access, e *encryptedWorld) (encryption.Changed, error) {
			return a.Remove(t.Context(), e.project(t), e.held(), "Sam")
		},
		"leave": func(a encryption.Access, e *encryptedWorld) (encryption.Changed, error) {
			return a.Revoke(t.Context(), e.project(t), e.held(), sam)
		},
	}
}

func TestAddServiceLocksTheRingForItsKeyInItsAccessFileAndStagesItAlone(t *testing.T) {
	e := newEncryptedWorld(t)
	e.serving(t)
	checks := newIdentity(t)

	got, err := e.access().AddService(t.Context(), e.project(t), e.held(), github, checks.Recipient().String())
	if err != nil {
		t.Fatalf("AddService(GitHub checks) error = %v", err)
	}

	if ring := e.opens(t, githubID, checks); !slices.Equal(keyIDs(ring), keyIDs(e.ring)) {
		t.Errorf("GitHub checks' key opens %v, want the ring as it was, %v", keyIDs(ring), keyIDs(e.ring))
	}
	if got.Key != "" || !slices.Equal(got.Locked, []record.Holder{githubID}) || got.Removed != "" {
		t.Errorf("AddService(GitHub checks) = %+v, want its access file locked alone", got)
	}
	if staged := staged(e); !slices.Equal(staged, []string{stageGitHub}) {
		t.Errorf("AddService(GitHub checks) staged with %q, want %q alone", staged, stageGitHub)
	}
}

func TestAddServiceRefusesAndWritesNothing(t *testing.T) {
	other := newIdentity(t)
	tests := []struct {
		name      string
		settings  string // .ledger.toml, where it isn't the encrypted world's
		stranger  bool   // whether the machine holds another's key, not lee's
		recipient string
		want      string
		wantFix   string
	}{
		{
			name:      "a record that isn't encrypted",
			settings:  settingsText,
			recipient: other.Recipient().String(),
			want:      "the record isn't encrypted: .ledger.toml doesn't set encrypt = true",
			wantFix:   "turn encryption on first, with ledger encrypt on",
		},
		{
			name:      "a record locked on this machine",
			stranger:  true,
			recipient: other.Recipient().String(),
			want:      "the record is locked on this machine: no key here opens an access file in .ledger/access",
			wantFix:   access.GetAccess,
		},
		{
			name:      "a key that isn't post-quantum",
			recipient: classicRecipient,
			want:      "can't give that key access: the public key isn't an age post-quantum key, which starts age1pq1",
			wantFix:   "give the public key ledger key new or ledger key list printed, whole",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEncryptedWorld(t)
			e.serving(t)
			if tt.settings != "" {
				writeFile(t, filepath.Join(e.root, ".ledger.toml"), tt.settings)
			}
			held := e.held()
			if tt.stranger {
				held = []age.Identity{other}
			}
			before := e.accessFiles(t)

			_, err := e.access().AddService(t.Context(), e.project(t), held, github, tt.recipient)

			if err == nil || err.Error() != tt.want || fixOf(err) != tt.wantFix {
				t.Errorf("AddService() on %s = %v, fix %q; want %q, fix %q", tt.name, err, fixOf(err), tt.want, tt.wantFix)
			}
			if got := e.accessFiles(t); !maps.Equal(got, before) || adds(e.git) {
				t.Errorf("AddService() on %s, refused, changed .ledger/access or ran %q; want nothing changed", tt.name, ran(e.git))
			}
		})
	}
}

// A service holds access as one of the people does, so every change that
// makes a new project key locks the ring for it too (D7nsx4).
func TestEveryRelockLocksTheRingForAService(t *testing.T) {
	for name, relock := range relocks(t) {
		t.Run(name, func(t *testing.T) {
			e := newEncryptedWorld(t)
			e.serving(t)
			checks := newIdentity(t)
			e.lock(t, githubID, checks.Recipient().String())
			e.lock(t, samID, newIdentity(t).Recipient().String())

			got, err := relock(e.access(), e)
			if err != nil {
				t.Fatalf("%s error = %v", name, err)
			}

			if want := append(keyIDs(e.ring), got.Key); !slices.Equal(keyIDs(e.opens(t, githubID, checks)), want) {
				t.Errorf("GitHub checks' key opens %v after %s, want the old ring and the new key, %v", keyIDs(e.opens(t, githubID, checks)), name, want)
			}
			if !slices.Contains(got.Locked, githubID) {
				t.Errorf("%s = %+v, want GitHub checks among those locked", name, got)
			}
		})
	}
}

func TestEnableAgainLocksTheNewRingForAServicesKeptAccessFile(t *testing.T) {
	w := newWorld(t)
	w.serving(t)
	w.turnedOff(t)
	lee, checks := w.newKey(t, "lee"), newIdentity(t)
	w.keep(t, leeID, lee.Recipient())
	w.keep(t, githubID, checks.Recipient().String())

	got, err := w.enabler(t).Enable(t.Context(), w.project(t), w.on(t, ""))
	if err != nil {
		t.Fatalf("Enable() with GitHub checks' access file kept = %v, want encryption on", err)
	}

	file, err := access.Parse([]byte(w.read(t, ".ledger/access/"+githubID)))
	if err != nil {
		t.Fatalf("access/%s after Enable(): %v", githubID, err)
	}
	if ring, err := file.Open(checks); err != nil || keyID(ring) != got.Key {
		t.Errorf("GitHub checks' key opens %v, %v; want the ring of the project key made, %s", ring, err, got.Key)
	}
	if !slices.Equal(got.Kept, []record.Holder{githubID}) {
		t.Errorf("Enable() kept %v, want GitHub checks", got.Kept)
	}
}

// A service added on one side of a merge, the other side having rotated,
// is an access change: the rotate the merge then needs locks the ring of
// both sides for it (D3vqfn).
func TestRotateInAMergeLocksBothSidesRingsForAServiceOneSideAdded(t *testing.T) {
	e := newEncryptedWorld(t)
	e.serving(t)
	checks := newIdentity(t)
	lee := e.lee.Recipient()
	ours := e.newer(t, made.Add(-time.Hour))
	base := map[string]string{leeID: string(lockFor(t, e.ring, lee))}
	theirs := map[string]string{leeID: base[leeID], githubID: string(lockFor(t, e.ring, checks.Recipient().String()))}
	e.merging(t, base, map[string]string{leeID: string(lockFor(t, ours, lee))}, theirs)
	writeFile(t, filepath.Join(e.root, ".ledger", "access", leeID), string(lockFor(t, ours, lee)))
	writeFile(t, filepath.Join(e.root, ".ledger", "access", githubID), theirs[githubID])

	got, err := e.access().Rotate(t.Context(), e.project(t), e.held())
	if err != nil {
		t.Fatalf("Rotate() in a merge error = %v", err)
	}

	want := slices.Concat(keyIDs(ours), []crypt.KeyID{got.Key})
	if ring := e.opens(t, githubID, checks); !slices.Equal(keyIDs(ring), want) {
		t.Errorf("GitHub checks' key opens %v after a rotate in the merge, want both sides' rings and the new key, %v", keyIDs(ring), want)
	}
	if !got.Merged || !slices.Equal(got.Locked, []record.Holder{leeID, githubID}) {
		t.Errorf("Rotate() in a merge = %+v, want it merged, and locked for Lee and GitHub checks", got)
	}
}

func TestRemoveServiceTakesItsAccessFileAwayAndLocksANewRingForEveryoneLeft(t *testing.T) {
	e := newEncryptedWorld(t)
	e.serving(t)
	e.lock(t, githubID, newIdentity(t).Recipient().String())

	got, err := e.access().RemoveService(t.Context(), e.project(t), e.held(), github)
	if err != nil {
		t.Fatalf("RemoveService(GitHub checks) error = %v", err)
	}

	if _, err := os.Stat(filepath.Join(e.root, ".ledger", "access", githubID)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("GitHub checks' access file after RemoveService(): %v, want it gone", err)
	}
	if want := append(keyIDs(e.ring), got.Key); !slices.Equal(keyIDs(e.opens(t, leeID, e.lee.Identity())), want) {
		t.Errorf("Lee's key opens %v after RemoveService(), want the old ring and the new key, %v", keyIDs(e.opens(t, leeID, e.lee.Identity())), want)
	}
	if !slices.Equal(got.Locked, []record.Holder{leeID}) || got.Removed != githubID {
		t.Errorf("RemoveService(GitHub checks) = %+v, want Lee locked again, GitHub checks removed", got)
	}
	if staged := staged(e); !slices.Equal(staged, []string{stageAccess}) {
		t.Errorf("RemoveService() staged with %q, want %q", staged, stageAccess)
	}
}

func TestRemoveServiceOnAPlainRecordTakesItsKeptAccessFileMakingNoKey(t *testing.T) {
	w := newWorld(t)
	w.serving(t)
	w.turnedOff(t)
	w.git.Stdout(stageAccess, "")
	w.keep(t, leeID, newIdentity(t).Recipient().String())
	w.keep(t, githubID, newIdentity(t).Recipient().String())

	got, err := encryption.Access{Git: staging{w}, Now: func() time.Time { return made }}.RemoveService(t.Context(), w.project(t), nil, github)

	if err != nil || got.Removed != githubID || got.Key != "" || len(got.Locked) != 0 {
		t.Errorf("RemoveService(GitHub checks) on a plain record = %+v, %v; want its access file removed, and no key made", got, err)
	}
	if _, err := os.Stat(filepath.Join(w.root, ".ledger", "access", githubID)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("GitHub checks' access file after RemoveService(): %v, want it gone", err)
	}
}

func TestRemoveServiceRefusesTheLastAccessFile(t *testing.T) {
	e := newEncryptedWorld(t)
	e.serving(t)
	removeFile(t, filepath.Join(e.root, ".ledger", "access", leeID))
	checks := newIdentity(t)
	e.lock(t, githubID, checks.Recipient().String())

	_, err := e.access().RemoveService(t.Context(), e.project(t), []age.Identity{checks}, github)

	if want := "GitHub checks holds the only access file, and taking it away would lock everyone out of the record"; err == nil || err.Error() != want {
		t.Errorf("RemoveService() of the last access file = %v, want %q", err, want)
	}
}

// A service's access comes and goes with it, through ledger service add
// and remove, never through the access commands (D7nsx4).
func TestTheAccessCommandsRefuseAService(t *testing.T) {
	grant := func(ctx context.Context, a encryption.Access, p project.Project, held []age.Identity) error {
		_, err := a.Grant(ctx, p, held, "GitHub checks")
		return err
	}
	changes := map[string]act{"add": add("github checks", newIdentity(t).Recipient().String()), "grant": grant, "remove": remove(githubID)}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			e := newEncryptedWorld(t)
			e.serving(t)
			e.lock(t, githubID, newIdentity(t).Recipient().String())
			before := e.accessFiles(t)

			err := change(t.Context(), e.access(), e.project(t), e.held())

			want, wantFix := "GitHub checks is a service, whose access comes and goes with it",
				"ledger service add NAME KEY lists a service and gives it access, and ledger service remove 'GitHub checks' takes it out, access and all"
			if err == nil || err.Error() != want || fixOf(err) != wantFix {
				t.Errorf("access %s of GitHub checks = %v, fix %q; want %q, fix %q", name, err, fixOf(err), want, wantFix)
			}
			if got := e.accessFiles(t); !maps.Equal(got, before) || adds(e.git) {
				t.Errorf("access %s of GitHub checks, refused, changed .ledger/access or ran %q; want nothing changed", name, ran(e.git))
			}
		})
	}
}

// A service removed is named as one, with the day: giving it access is
// bringing it back, and taking its access away has nothing to say beyond
// it (D3kx4v).
func TestTheAccessCommandsRefuseAServiceRemovedSayingSo(t *testing.T) {
	grant := func(ctx context.Context, a encryption.Access, p project.Project, held []age.Identity) error {
		_, err := a.Grant(ctx, p, held, "GitHub checks")
		return err
	}
	tests := []struct {
		name   string
		change act
		fix    string
	}{
		{"add", add("github checks", newIdentity(t).Recipient().String()), "to bring it back, give it a key again with ledger service add 'GitHub checks' KEY"},
		{"grant", grant, "to bring it back, give it a key again with ledger service add 'GitHub checks' KEY"},
		{"remove", remove(githubID), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEncryptedWorld(t)
			e.servingRemoved(t)

			err := tt.change(t.Context(), e.access(), e.project(t), e.held())

			want := "GitHub checks is a service, removed on 2026-12-17, whose access comes and goes with it"
			if err == nil || err.Error() != want || fixOf(err) != tt.fix {
				t.Errorf("access %s of GitHub checks, removed = %v, fix %q; want %q, fix %q", tt.name, err, fixOf(err), want, tt.fix)
			}
		})
	}
}

func TestListNamesAServicesAccessFile(t *testing.T) {
	e := newEncryptedWorld(t)
	e.serving(t)
	checks := newIdentity(t).Recipient().String()
	e.lock(t, githubID, checks)

	got, err := e.access().List(t.Context(), e.project(t))

	i := slices.IndexFunc(got, func(h encryption.Holder) bool { return h.ID == githubID })
	if err != nil || i < 0 || got[i].Request || got[i].Recipient != checks {
		t.Errorf("List() = %+v, %v; want GitHub checks' access file, for its key", got, err)
	}
}

// staged are the git adds e ran.
func staged(e *encryptedWorld) []string {
	return slices.DeleteFunc(ran(e.git), func(c string) bool { return len(c) < 4 || c[:4] != "add " })
}

// The access reviewer's case: a branch rotates while main removes a
// service. Merged, the service's line marked removed, the rotate in the
// merge takes its access file out, rather than refusing a merge base whose
// access file no line lists (D3kx4v).
func TestRotateInAMergeTakesOutTheAccessFileOfAServiceRemovedOnOneSide(t *testing.T) {
	e := newEncryptedWorld(t)
	e.servingRemoved(t)
	checks := newIdentity(t)
	lee := e.lee.Recipient()
	ours, theirs := e.newer(t, made.Add(-2*time.Hour)), e.newer(t, made.Add(-time.Hour))
	base := map[string]string{leeID: string(lockFor(t, e.ring, lee)), githubID: string(lockFor(t, e.ring, checks.Recipient().String()))}
	branch := map[string]string{leeID: string(lockFor(t, theirs, lee)), githubID: string(lockFor(t, theirs, checks.Recipient().String()))}
	e.merging(t, base, map[string]string{leeID: string(lockFor(t, ours, lee))}, branch)
	writeFile(t, filepath.Join(e.root, ".ledger", "access", leeID), "<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> theirs\n")
	writeFile(t, filepath.Join(e.root, ".ledger", "access", githubID), branch[githubID])

	got, err := e.access().Rotate(t.Context(), e.project(t), e.held())
	if err != nil {
		t.Fatalf("Rotate() in a merge, GitHub checks removed on HEAD's side = %v, want it through", err)
	}

	if _, err := os.Stat(filepath.Join(e.root, ".ledger", "access", githubID)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("GitHub checks' access file after a rotate in the merge: %v, want it taken out", err)
	}
	if !got.Merged || !slices.Equal(got.Locked, []record.Holder{leeID}) || !slices.Equal(got.Dropped, []access.Entry{{Holder: githubID}}) {
		t.Errorf("Rotate() in a merge = %+v, want it merged, locked for Lee alone, and GitHub checks' access file dropped", got)
	}
}

func TestEveryChangeOfAccessRefusesTheAccessFileOfAServiceRemoved(t *testing.T) {
	e := newEncryptedWorld(t)
	e.servingRemoved(t)
	e.lock(t, githubID, newIdentity(t).Recipient().String())

	_, err := e.access().Rotate(t.Context(), e.project(t), e.held())

	why := ".ledger/access/" + githubID + " is an access file: GitHub checks was removed from the project on 2026-12-17, and a service removed holds no access"
	if err == nil || err.Error() != why || !strings.HasPrefix(fixOf(err), "take it out with git rm .ledger/access/"+githubID+", then make a new project key with ledger access rotate") {
		t.Errorf("Rotate() beside a removed service's access file = %v, fix %q; want %q, taken out by hand", err, fixOf(err), why)
	}
}

// A service still holding access never counts as the last access file, as
// its key may live only where no one can read it back: taking away the
// last of the people's is refused (D9ns72).
func TestTakingAwayThePeoplesLastAccessFileIsRefusedThoughAServiceHoldsAccess(t *testing.T) {
	tests := []struct {
		name string
		take act
	}{
		{"access remove", remove("Lee")},
		{"leave", func(ctx context.Context, a encryption.Access, p project.Project, held []age.Identity) error {
			_, err := a.Revoke(ctx, p, held, record.Named[record.Person]{ID: leeID, Name: "Lee"})
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEncryptedWorld(t)
			e.serving(t)
			e.lock(t, githubID, newIdentity(t).Recipient().String())
			before := e.accessFiles(t)

			err := tt.take(t.Context(), e.access(), e.project(t), e.held())

			want := "taking away the access file of Lee would leave none of the people's, and lock every person out of the record: " +
				"a service still holding access is no help, as its key may live only where no one can read it back, such as a repository's secret"
			fix := "give another of the people access first, with ledger access add NAME, which grants their request, or ledger access add NAME KEY"
			if err == nil || err.Error() != want || fixOf(err) != fix {
				t.Errorf("%s of Lee, beside GitHub checks = %v, fix %q; want %q, fix %q", tt.name, err, fixOf(err), want, fix)
			}
			if got := e.accessFiles(t); !maps.Equal(got, before) || adds(e.git) {
				t.Errorf("%s of Lee, refused, changed .ledger/access or staged it: ran %q", tt.name, ran(e.git))
			}
		})
	}
}

// A rotate in a merge keeping a service's access file alone, of the people
// none, is refused, as keeping none at all is (D9ns72).
func TestRotateInAMergeKeepingAServicesAccessFileAloneIsRefused(t *testing.T) {
	e := newEncryptedWorld(t)
	e.serving(t)
	sam := newIdentity(t)
	lee, checks := string(lockFor(t, e.ring, e.lee.Recipient())), string(lockFor(t, e.ring, newIdentity(t).Recipient().String()))
	sams := string(lockFor(t, e.ring, sam.Recipient().String()))
	e.merging(t, map[string]string{leeID: lee, samID: sams, githubID: checks}, map[string]string{leeID: lee, githubID: checks}, map[string]string{samID: sams, githubID: checks})
	before := e.accessFiles(t)

	_, err := e.access().Rotate(t.Context(), e.project(t), []age.Identity{e.lee.Identity(), sam})

	want := "the merge keeps none of the people's access files, as each side took away access the other kept, and writing the services' alone would lock every person out of the record: " +
		"a service still holding access is no help, as its key may live only where no one can read it back, such as a repository's secret"
	if err == nil || err.Error() != want {
		t.Errorf("Rotate() in a merge keeping GitHub checks' access file alone = %v, want %q", err, want)
	}
	if got := e.accessFiles(t); !maps.Equal(got, before) || adds(e.git) {
		t.Errorf("Rotate() in a merge, refused, changed .ledger/access or staged it: ran %q", ran(e.git))
	}
}

// A key that opens a service's access file alone is the service's, as
// LEDGER_KEY gives it to a service, and never a person's to join with
// (D7nsx4). The fix names where the key is, to take it away. One that opens
// a person's too is theirs, as before.
func TestAskingRefusesAKeyOpeningAServicesAccessAlone(t *testing.T) {
	tests := []struct {
		name string
		held func(t *testing.T, e *encryptedWorld, checks keys.Key) keys.Held
		move string
	}{
		{
			name: "in LEDGER_KEY",
			held: func(t *testing.T, e *encryptedWorld, _ keys.Key) keys.Held {
				t.Helper()
				text, err := os.ReadFile(filepath.Join(string(e.world.keys), "checks"))
				if err != nil {
					t.Fatal(err)
				}
				held, err := keys.Folder(t.TempDir()).Read(keys.Given(text))
				if err != nil {
					t.Fatal(err)
				}
				return held
			},
			move: "unset LEDGER_KEY, which holds the service's key",
		},
		{
			name: "in the keys folder",
			held: func(_ *testing.T, _ *encryptedWorld, checks keys.Key) keys.Held {
				return keys.Held{Keys: []keys.Key{checks}}
			},
			move: "move the service's key, the file checks, out of your keys folder",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEncryptedWorld(t)
			e.serving(t)
			checks := e.newKey(t, "checks")
			e.lock(t, githubID, checks.Recipient())
			before := e.accessFiles(t)

			got, err := e.access().Asking(t.Context(), e.project(t), tt.held(t, e, checks), sam)

			want := "the keys here open no person's access file, only that of the service GitHub checks, and a service's key is never a person's"
			fix := "join with a key of your own: " + tt.move + "; then run ledger join again, which asks for access with your key, or one it makes"
			if got != encryption.RequestedUnknown || err == nil || err.Error() != want || fixOf(err) != fix {
				t.Errorf("Asking(Sam) with GitHub checks' key %s = %v, %v, fix %q; want nothing found, %q, fix %q", tt.name, got, err, fixOf(err), want, fix)
			}
			if after := e.accessFiles(t); !maps.Equal(after, before) || adds(e.git) {
				t.Errorf("Asking(Sam), refused, changed .ledger/access, or staged it")
			}
		})
	}
}

func TestAskingTakesAKeyOpeningAPersonsAccessBesideAServices(t *testing.T) {
	e := newEncryptedWorld(t)
	e.serving(t)
	checks := e.newKey(t, "checks")
	e.lock(t, githubID, checks.Recipient())

	if got, err := e.access().Asking(t.Context(), e.project(t), keys.Held{Keys: []keys.Key{checks, e.lee}}, sam); err != nil || got != encryption.RequestedHeld {
		t.Errorf("Asking(Sam) with GitHub checks' key and Lee's = %v, %v; want it held, as Lee's key opens a person's access file", got, err)
	}
}
