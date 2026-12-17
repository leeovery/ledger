package encryption_test

import (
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
	"github.com/leeovery/ledger/internal/record"
)

// joining has w in a merge under way of joins, the commits MERGE_HEAD
// lists.
func (w *world) joining(t *testing.T, joins ...string) {
	t.Helper()
	writeFile(t, filepath.Join(w.root, ".git", "MERGE_HEAD"), strings.Join(joins, "\n")+"\n")
}

// accessInConflict has e in a merge under way that left Lee's access file
// in conflict, as git leaves it.
func (e *encryptedWorld) accessInConflict(t *testing.T) {
	t.Helper()
	e.joining(t, "theirs")
	e.git.Stdout(listUnmerged, "100644 aaaa 2\t.ledger/access/"+leeID+"\x00100644 bbbb 3\t.ledger/access/"+leeID+"\x00")
	writeFile(t, filepath.Join(e.root, ".ledger", "access", leeID), "<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> theirs\n")
}

// merging has e in a merge under way of the commit theirs into HEAD,
// head, where they parted at base, each holding the files given in
// .ledger/access, by name, beside HEAD's now.md.
func (e *encryptedWorld) merging(t *testing.T, base, ours, theirs map[string]string) {
	t.Helper()
	under := func(files map[string]string) map[string]string {
		out := make(map[string]string)
		for name, text := range files {
			out[".ledger/access/"+name] = text
		}
		return out
	}
	head := under(ours)
	head[".ledger/now.md"] = sealed(t, e.ring, "# Now\n")
	e.joining(t, "theirs")
	e.git.Stdout("merge-base --independent --end-of-options head theirs", "head\ntheirs\n").
		Stdout("merge-base --octopus --end-of-options head theirs", "base\n").
		Tree("head", head).Tree("theirs", under(theirs)).Tree("base", under(base))
}

// newer is e's ring with one more project key, made at made.
func (e *encryptedWorld) newer(t *testing.T, made time.Time) crypt.Ring {
	t.Helper()
	key, err := crypt.NewKey(made)
	if err != nil {
		t.Fatal(err)
	}
	added, err := crypt.NewRing(key)
	if err != nil {
		t.Fatal(err)
	}
	ring, err := e.ring.Merge(added)
	if err != nil {
		t.Fatal(err)
	}
	return ring
}

func TestRotateInAMergeLocksBothSidesRingsAndANewKeyForThoseTheMergeKeeps(t *testing.T) {
	e := newEncryptedWorld(t)
	sam, kim := newIdentity(t), newIdentity(t)
	lee := e.lee.Recipient()
	ours, theirs := e.newer(t, made.Add(-2*time.Hour)), e.newer(t, made.Add(-time.Hour))
	kimsRequest := "recipient: " + kim.Recipient().String() + "\n"
	e.merging(t,
		map[string]string{leeID: string(lockFor(t, e.ring, lee)), samID: string(lockFor(t, e.ring, sam.Recipient().String()))},
		// HEAD's side took Sam's access away, as for a lost key.
		map[string]string{leeID: string(lockFor(t, ours, lee))},
		// The side the merge joins rotated, and Kim asked for access.
		map[string]string{leeID: string(lockFor(t, theirs, lee)), samID: string(lockFor(t, theirs, sam.Recipient().String())), kimID + ".request": kimsRequest})
	writeFile(t, filepath.Join(e.root, ".ledger", "access", leeID), "<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> theirs\n")
	writeFile(t, filepath.Join(e.root, ".ledger", "access", samID), string(lockFor(t, theirs, sam.Recipient().String())))
	writeFile(t, filepath.Join(e.root, ".ledger", "access", kimID+".request"), kimsRequest)

	got, err := e.access().Rotate(t.Context(), e.project(t), e.held())
	if err != nil {
		t.Fatalf("Rotate() in a merge error = %v", err)
	}

	want := slices.Concat(keyIDs(e.ring), keyIDs(ours)[1:], keyIDs(theirs)[1:], []crypt.KeyID{got.Key})
	if ring := e.opens(t, leeID, e.lee.Identity()); !slices.Equal(keyIDs(ring), want) {
		t.Errorf("Lee's key opens %v after a rotate in the merge, want both sides' rings and the new key, %v", keyIDs(ring), want)
	}
	if _, err := os.Stat(filepath.Join(e.root, ".ledger", "access", samID)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Sam's access file after a rotate in the merge: %v, want it taken out, as HEAD's side took it away", err)
	}
	if text := e.read(t, ".ledger/access/"+kimID+".request"); text != kimsRequest {
		t.Errorf("Kim's request after a rotate in the merge reads %q, want it kept, %q", text, kimsRequest)
	}
	if !got.Merged || !slices.Equal(got.Locked, []record.Holder{leeID}) || !slices.Equal(got.Dropped, []access.Entry{{Holder: samID}}) {
		t.Errorf("Rotate() in a merge = %+v, want it merged, locked for Lee, and Sam's access file dropped", got)
	}
	if !slices.Contains(ran(e.git), stageAccess) {
		t.Errorf("Rotate() in a merge ran %q, want %q, which settles the conflict", ran(e.git), stageAccess)
	}
}

func TestRotateInAMergeTakesOutTheFilesOfOneWhoHasLeft(t *testing.T) {
	e := newEncryptedWorld(t)
	e.kimLeft(t)
	lee, kim := e.lee.Recipient(), newIdentity(t).Recipient().String()
	both := map[string]string{leeID: string(lockFor(t, e.ring, lee)), kimID: string(lockFor(t, e.ring, kim))}
	e.merging(t, both, map[string]string{leeID: string(lockFor(t, e.newer(t, made.Add(-time.Hour)), lee))}, both)
	writeFile(t, filepath.Join(e.root, ".ledger", "access", kimID), both[kimID])

	got, err := e.access().Rotate(t.Context(), e.project(t), e.held())

	if err != nil || !slices.Equal(got.Locked, []record.Holder{leeID}) || !slices.Equal(got.Dropped, []access.Entry{{Holder: kimID}}) {
		t.Errorf("Rotate() in a merge, Kim having left = %+v, %v; want Lee's access file locked, and Kim's dropped", got, err)
	}
}

func TestRotateInAMergeRefusesAndWritesNothing(t *testing.T) {
	tests := []struct {
		name               string
		base, ours, theirs []string          // who holds access on each side, by id
		theirsAlso         map[string]string // files beside theirs, by name
		disk               map[string]string // files beside them in .ledger/access, by name
		held               []string          // whose keys this machine holds, by id
		want, wantFix      string
	}{
		{
			name: "rings the keys here open on neither side",
			base: []string{leeID}, ours: []string{leeID, samID}, theirs: []string{leeID}, held: []string{kimID},
			want:    "the keys here open neither side's ring, and a rotate in a merge locks both sides' rings",
			wantFix: "undo the merge here with git merge --abort, and leave it to someone with access on both sides: Lee",
		},
		{
			name: "a side holding an access file of an id the people don't list",
			base: []string{leeID}, ours: []string{leeID}, theirs: []string{leeID}, theirsAlso: map[string]string{"p9zzzz": "recipient: age1\n"}, held: []string{leeID},
			want: ".ledger/access/p9zzzz, as MERGE_HEAD holds it, is an access file of p9zzzz, whom .ledger/people.toml doesn't list, and a person's line never leaves it",
			wantFix: "undo the merge with git merge --abort; on the branch that holds it, put their line back in .ledger/people.toml as it was, " +
				"as a commit before it was taken out holds it, with left if they had left; then, if they hadn't, run ledger leave p9zzzz, and commit it; then merge again",
		},
		{
			name: "a ring the keys here open on one side alone",
			base: []string{leeID}, ours: []string{leeID, samID}, theirs: []string{leeID}, held: []string{samID},
			want:    "the keys here open the ring HEAD's access files lock, and not MERGE_HEAD's, and a rotate in a merge locks both sides' rings",
			wantFix: "undo the merge here with git merge --abort, and leave it to someone with access on both sides: Lee",
		},
		{
			name: "a merge keeping no access file",
			base: []string{leeID, samID}, ours: []string{leeID}, theirs: []string{samID}, held: []string{leeID, samID},
			want:    "the merge keeps no access file, as each side took away access the other kept, and writing none would lock everyone out of the record",
			wantFix: "undo the merge with git merge --abort; give one of the people access again on one side, with ledger access add NAME KEY, and commit it; then merge again",
		},
		{
			name: "a file there named for no one",
			base: []string{leeID}, ours: []string{leeID}, theirs: []string{leeID}, disk: map[string]string{"desk": "a note\n"}, held: []string{leeID},
			want:    ".ledger/access/desk names no one: an access file is named by the id of one of the people or a service, and a request by a person's id and .request",
			wantFix: "take it out with git rm .ledger/access/desk, then make a new project key with ledger access rotate, so no key it locks the ring for opens what's recorded after; whoever it was for joins with ledger join, for someone with access to grant them; then run the command again",
		},
	}
	sam := newIdentity(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEncryptedWorld(t)
			keys := map[string]age.Identity{leeID: e.lee.Identity(), samID: sam, kimID: newIdentity(t)}
			recipients := map[string]string{leeID: e.lee.Recipient(), samID: sam.Recipient().String()}
			locked := func(holders []string) map[string]string {
				files := make(map[string]string)
				for _, id := range holders {
					files[id] = string(lockFor(t, e.ring, recipients[id]))
				}
				return files
			}
			theirs := locked(tt.theirs)
			maps.Copy(theirs, tt.theirsAlso)
			e.merging(t, locked(tt.base), locked(tt.ours), theirs)
			for name, text := range tt.disk {
				writeFile(t, filepath.Join(e.root, ".ledger", "access", name), text)
			}
			var held []age.Identity
			for _, id := range tt.held {
				held = append(held, keys[id])
			}
			before := e.accessFiles(t)

			_, err := e.access().Rotate(t.Context(), e.project(t), held)

			if err == nil || err.Error() != tt.want || fixOf(err) != tt.wantFix {
				t.Errorf("Rotate() in a merge, %s = %v, fix %q; want %q, fix %q", tt.name, err, fixOf(err), tt.want, tt.wantFix)
			}
			if got := e.accessFiles(t); !maps.Equal(got, before) || adds(e.git) {
				t.Errorf("Rotate() in a merge, %s, refused, changed .ledger/access or staged it: ran %q", tt.name, ran(e.git))
			}
		})
	}
}

func TestEveryOtherChangeOfAccessInAMergeLeavingAccessInConflictSaysToRotate(t *testing.T) {
	sam := newIdentity(t).Recipient().String()
	tests := []struct {
		name string
		act  func(e *encryptedWorld) error
	}{
		{"add", func(e *encryptedWorld) error { return add("Sam", sam)(t.Context(), e.access(), e.project(t), e.held()) }},
		{"remove", func(e *encryptedWorld) error { return remove("Lee")(t.Context(), e.access(), e.project(t), e.held()) }},
		{"list", func(e *encryptedWorld) error { _, err := e.access().List(t.Context(), e.project(t)); return err }},
		{"revoke", func(e *encryptedWorld) error {
			_, err := e.access().Revoke(t.Context(), e.project(t), e.held(), record.Named[record.Person]{ID: kimID, Name: "Kim"})
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEncryptedWorld(t)
			e.accessInConflict(t)

			err := tt.act(e)

			want := "the merge under way left .ledger/access/" + leeID + " in conflict, as both sides changed who holds access"
			fix := "run ledger access rotate, which writes every access file afresh from both sides of the merge, then run the command again"
			if err == nil || err.Error() != want || fixOf(err) != fix {
				t.Errorf("%s in a merge in conflict = %v, fix %q; want %q, fix %q", tt.name, err, fixOf(err), want, fix)
			}
		})
	}
}

// Reading who waits needs only the requests, so a merge that left access
// files in conflict hides no one.
func TestWaitingInAMergeThatLeftAccessFilesInConflictListsEachRequest(t *testing.T) {
	e := newEncryptedWorld(t)
	e.ask(t, newIdentity(t).Recipient().String())
	e.accessInConflict(t)

	got, err := e.access().Waiting(e.project(t))

	if err != nil || !slices.Equal(got, []record.Person{samID}) {
		t.Errorf("Waiting() in a merge in conflict = %v, %v; want Sam, by the request", got, err)
	}
}

// A rotate locks two sides' rings, so a merge of three commits under way
// is refused, as the check refuses it, and nothing written.
func TestRotateInAMergeOfThreeCommitsRefusesAndWritesNothing(t *testing.T) {
	e := newEncryptedWorld(t)
	e.joining(t, "theirs", "other")
	e.git.Stdout("merge-base --independent --end-of-options head theirs other", "head\ntheirs\nother\n").
		Stdout("merge-base --octopus --end-of-options head theirs other", "base\n")
	before := e.accessFiles(t)

	_, err := e.access().Rotate(t.Context(), e.project(t), e.held())

	many := access.ManyJoined(3)
	if err == nil || err.Error() != many.Why || fixOf(err) != many.Fix {
		t.Errorf("Rotate() in a merge of three commits = %v, fix %q; want %q, fix %q", err, fixOf(err), many.Why, many.Fix)
	}
	if got := e.accessFiles(t); !maps.Equal(got, before) || adds(e.git) {
		t.Errorf("Rotate() in a merge of three commits, refused, changed .ledger/access or staged it: ran %q", ran(e.git))
	}
}
