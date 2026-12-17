package access_test

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/record"
)

// A request locks no ring, so only access files count toward a crossing:
// two joins, or a join beside a grant, merge with no rotate.
func TestCrossedIsEachSideChangingTheAccessFilesSinceTheyParted(t *testing.T) {
	base := access.Files{"p4tq8n": "lee 1", "p8nbdy": "sam 1", "p6gc8z.request": "kim"}
	tests := []struct {
		name         string
		ours, theirs access.Files
		want         bool
	}{
		{"neither side changed them", base, base, false},
		{"ours alone changed one", access.Files{"p4tq8n": "lee 2", "p8nbdy": "sam 2", "p6gc8z.request": "kim"}, base, false},
		{"theirs alone took one out", base, access.Files{"p4tq8n": "lee 2", "p6gc8z.request": "kim"}, false},
		{"ours rotated and theirs took one out", access.Files{"p4tq8n": "lee 2", "p8nbdy": "sam 2", "p6gc8z.request": "kim"}, access.Files{"p4tq8n": "lee 3", "p6gc8z.request": "kim"}, true},
		{"ours added an access file and theirs another", access.Files{"p4tq8n": "lee 1", "p8nbdy": "sam 1", "p6gc8z.request": "kim", "p7qkex": "pat"},
			access.Files{"p4tq8n": "lee 1", "p8nbdy": "sam 1", "p6gc8z.request": "kim", "p3t6h5": "dana"}, true},
		{"ours took a request out and theirs added one", access.Files{"p4tq8n": "lee 1", "p8nbdy": "sam 1"},
			access.Files{"p4tq8n": "lee 1", "p8nbdy": "sam 1", "p6gc8z.request": "kim", "p3t6h5.request": "dana"}, false},
		{"ours added a request and theirs granted one", access.Files{"p4tq8n": "lee 1", "p8nbdy": "sam 1", "p6gc8z.request": "kim", "p3t6h5.request": "dana"},
			access.Files{"p4tq8n": "lee 1", "p8nbdy": "sam 1", "p6gc8z": "kim"}, false},
		{"ours turned a request down and theirs granted it", access.Files{"p4tq8n": "lee 1", "p8nbdy": "sam 1"},
			access.Files{"p4tq8n": "lee 1", "p8nbdy": "sam 1", "p6gc8z": "kim"}, false},
		{"ours rotated and theirs granted a request", access.Files{"p4tq8n": "lee 2", "p8nbdy": "sam 2", "p6gc8z.request": "kim"},
			access.Files{"p4tq8n": "lee 1", "p8nbdy": "sam 1", "p6gc8z": "kim"}, true},
		{"ours rotated and theirs added a service, as a grant does", access.Files{"p4tq8n": "lee 2", "p8nbdy": "sam 2", "p6gc8z.request": "kim"},
			access.Files{"p4tq8n": "lee 1", "p8nbdy": "sam 1", "p6gc8z.request": "kim", "s4abcd": "github"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := access.Crossed(base, tt.ours, tt.theirs); got != tt.want {
				t.Errorf("Crossed(%v, %v, %v) = %v, want %v", base, tt.ours, tt.theirs, got, tt.want)
			}
		})
	}
}

func TestUnrotatedAreTheAccessFilesAMergeHoldsAsEitherSideDoesRequestsAside(t *testing.T) {
	ours := access.Files{"p4tq8n": "lee ours", "p8nbdy": "sam ours", "p6gc8z.request": "kim"}
	theirs := access.Files{"p4tq8n": "lee theirs", "p3t6h5": "dana theirs"}
	merged := access.Files{"p4tq8n": "lee afresh", "p8nbdy": "sam ours", "p3t6h5": "dana theirs", "p6gc8z.request": "kim"}

	got := access.Unrotated(merged, ours, theirs)

	if want := []string{"p3t6h5", "p8nbdy"}; !slices.Equal(got, want) {
		t.Errorf("Unrotated() = %q, want %q: Dana's and Sam's, as a side holds them, and not Lee's, written afresh, nor Kim's request", got, want)
	}
	rotated := access.Files{"p4tq8n": "lee afresh", "p8nbdy": "sam afresh", "p3t6h5": "dana afresh", "p6gc8z.request": "kim"}
	if got := access.Unrotated(rotated, ours, theirs); len(got) != 0 {
		t.Errorf("Unrotated() of a merge rotated = %q, want none", got)
	}
}

// listed is a tree holding files, by path from the repository's root,
// listing them.
type listed struct{ fstest.MapFS }

func (l listed) Files() []string { return slices.Sorted(maps.Keys(l.MapFS)) }

func TestFilesInReadsTheFilesDirectlyInTheFolderPassingOverDotfiles(t *testing.T) {
	tree := listed{fstest.MapFS{
		".ledger/access/p4tq8n":           {Data: []byte("lee")},
		".ledger/access/p6gc8z.request":   {Data: []byte("kim")},
		".ledger/access/.DS_Store":        {Data: []byte("finder")},
		".ledger/access/folder/p8nbdy":    {Data: []byte("nested")},
		".ledger/now.md":                  {Data: []byte("# Now\n")},
		".ledger/accessories/p8nbdy":      {Data: []byte("elsewhere")},
		".ledger/access/p3t6h5.request.x": {Data: []byte("misnamed")},
	}}

	got, err := access.FilesIn(tree)

	want := access.Files{"p4tq8n": "lee", "p6gc8z.request": "kim", "p3t6h5.request.x": "misnamed"}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("FilesIn() = %v, %v; want %v", got, err, want)
	}
}

// merging are the people of the merges these tests make: Lee, Sam, Kim,
// and Dana, who has left; and the service GitHub checks.
var merging = record.NewPeople([]record.Named[record.Person]{
	{ID: "p4tq8n", Name: "Lee"}, {ID: "p8nbdy", Name: "Sam"}, {ID: "p6gc8z", Name: "Kim"}, {ID: "p3t6h5", Name: "Dana", Left: "2026-12-17"},
}, nil).WithServices([]record.Named[record.Service]{{ID: "s4abcd", Name: "GitHub checks"}})

func TestHeldReadsEachFileOfThePeopleStillOnTheProject(t *testing.T) {
	lee, kim := newIdentity(t).Recipient().String(), newIdentity(t).Recipient().String()
	files := access.Files{
		"p4tq8n":         string(lock(t, newRing(t), lee).Encode()),
		"p6gc8z.request": "recipient: " + kim + "\n",
		"p3t6h5":         string(lock(t, newRing(t), newIdentity(t).Recipient().String()).Encode()),
		"desk":           "a note\n",
	}

	got, faults := files.Held(merging, sealed)

	if len(faults) != 0 || len(got) != 2 || got[access.Entry{Holder: "p4tq8n"}].Recipient() != lee || got[access.Entry{Holder: "p6gc8z", Request: true}].Recipient() != kim {
		t.Errorf("Held() = %v, refusing %+v; want Lee's access file and Kim's request alone, Dana having left and desk no one's", got, faults)
	}
}

// A side holding the access file of a service since removed, as a branch
// cut before the removal holds it, gives it no access in the merge: a
// rotate in the merge leaves it out (D3kx4v).
func TestHeldPassesOverTheAccessFileOfAServiceRemoved(t *testing.T) {
	lee := newIdentity(t).Recipient().String()
	removed := merging.WithServices([]record.Named[record.Service]{{ID: "s4abcd", Name: "GitHub checks", Left: "2026-12-17"}})
	files := access.Files{
		"p4tq8n": string(lock(t, newRing(t), lee).Encode()),
		"s4abcd": string(lock(t, newRing(t), newIdentity(t).Recipient().String()).Encode()),
	}

	got, faults := files.Held(removed, sealed)

	if len(faults) != 0 || len(got) != 1 || got[access.Entry{Holder: "p4tq8n"}].Recipient() != lee {
		t.Errorf("Held() = %v, refusing %+v; want Lee's access file alone, GitHub checks removed", got, faults)
	}
}

func TestHeldRefusesAFileOfAnIDThePeopleDontListAndOneThatIsntWhatItsNameSays(t *testing.T) {
	files := access.Files{"p9zzzz": "recipient: x\n", "p8nbdy": "a note\n"}

	_, faults := files.Held(merging, sealed)

	paths := make([]string, len(faults))
	for i, f := range faults {
		paths[i] = f.Path
	}
	if want := []string{".ledger/access/p9zzzz", ".ledger/access/p8nbdy"}; !slices.Equal(paths, want) {
		t.Errorf("Held() refused %+v, want %q: one unlisted, one that isn't an access file", faults, want)
	}
}

// keyed is what a side holds, each entry, by its file's name, mapped to the
// name of its public key among keys.
type keyed map[string]string

// held is k as a side holds it, each access file locking a ring for its
// key, and each request holding its key alone.
func (k keyed) held(t *testing.T, keys map[string]string) access.Held {
	t.Helper()
	out := make(access.Held)
	for name, key := range k {
		e, ok := access.EntryNamed(name)
		if !ok {
			t.Fatalf("%s names no entry", name)
		}
		if e.Request {
			f, err := access.Request(keys[key])
			if err != nil {
				t.Fatal(err)
			}
			out[e] = f
			continue
		}
		out[e] = lock(t, newRing(t), keys[key])
	}
	return out
}

func TestMergedKeepsWhatEitherSideHoldsButWhatOneTookOutSinceTheyParted(t *testing.T) {
	keys := make(map[string]string)
	for _, name := range []string{"lee", "sam", "sam's new", "kim", "dana", "github"} {
		keys[name] = newIdentity(t).Recipient().String()
	}
	both := keyed{"p4tq8n": "lee", "p8nbdy": "sam"}
	tests := []struct {
		name               string
		base, ours, theirs keyed
		want               keyed
	}{
		{"keeps what neither side changed", both, both, both, both},
		{"keeps a grant on one side, as F3xyxk", both, both, keyed{"p4tq8n": "lee", "p8nbdy": "sam", "p6gc8z": "kim"}, keyed{"p4tq8n": "lee", "p8nbdy": "sam", "p6gc8z": "kim"}},
		{"takes out access one side took away, the other holding it still", both, keyed{"p4tq8n": "lee"}, both, keyed{"p4tq8n": "lee"}},
		{"takes out the access of one who left on a side", keyed{"p4tq8n": "lee", "p3t6h5": "dana"}, keyed{"p4tq8n": "lee"}, keyed{"p4tq8n": "lee", "p3t6h5": "dana"}, keyed{"p4tq8n": "lee"}},
		{"keeps a request one side added", both, keyed{"p4tq8n": "lee", "p8nbdy": "sam", "p6gc8z.request": "kim"}, both, keyed{"p4tq8n": "lee", "p8nbdy": "sam", "p6gc8z.request": "kim"}},
		{"takes out a request one side granted, keeping the grant", keyed{"p4tq8n": "lee", "p6gc8z.request": "kim"}, keyed{"p4tq8n": "lee", "p6gc8z": "kim"},
			keyed{"p4tq8n": "lee", "p6gc8z.request": "kim"}, keyed{"p4tq8n": "lee", "p6gc8z": "kim"}},
		{"keeps a grant of a request the other side turned down", keyed{"p4tq8n": "lee", "p6gc8z.request": "kim"}, keyed{"p4tq8n": "lee"},
			keyed{"p4tq8n": "lee", "p6gc8z": "kim"}, keyed{"p4tq8n": "lee", "p6gc8z": "kim"}},
		{"takes out a request beside an access file kept, answered", both, keyed{"p4tq8n": "lee", "p8nbdy": "sam", "p6gc8z": "kim"},
			keyed{"p4tq8n": "lee", "p8nbdy": "sam", "p6gc8z.request": "kim"}, keyed{"p4tq8n": "lee", "p8nbdy": "sam", "p6gc8z": "kim"}},
		{"keeps the key one side changed", both, keyed{"p4tq8n": "lee", "p8nbdy": "sam's new"}, both, keyed{"p4tq8n": "lee", "p8nbdy": "sam's new"}},
		{"keeps a key both sides gave alike", both, keyed{"p4tq8n": "lee", "p8nbdy": "sam", "p6gc8z": "kim"},
			keyed{"p4tq8n": "lee", "p8nbdy": "sam", "p6gc8z": "kim"}, keyed{"p4tq8n": "lee", "p8nbdy": "sam", "p6gc8z": "kim"}},
		{"keeps a service one side added", both, both, keyed{"p4tq8n": "lee", "p8nbdy": "sam", "s4abcd": "github"}, keyed{"p4tq8n": "lee", "p8nbdy": "sam", "s4abcd": "github"}},
		{"takes out a service one side removed", keyed{"p4tq8n": "lee", "s4abcd": "github"}, keyed{"p4tq8n": "lee"},
			keyed{"p4tq8n": "lee", "p8nbdy": "sam", "s4abcd": "github"}, keyed{"p4tq8n": "lee", "p8nbdy": "sam"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, faults := access.Merged(tt.base.held(t, keys), tt.ours.held(t, keys), tt.theirs.held(t, keys), merging)

			names := make(keyed)
			for e, f := range got {
				for name, recipient := range keys {
					if f.Recipient() == recipient {
						names[e.Name()] = name
					}
				}
			}
			if len(faults) != 0 || !maps.Equal(names, tt.want) {
				t.Errorf("Merged(%v, %v, %v) = %v, refusing %+v; want %v", tt.base, tt.ours, tt.theirs, names, faults, tt.want)
			}
		})
	}
}

func TestMergedRefusesAKeyEachSideChangedToAnother(t *testing.T) {
	keys := make(map[string]string)
	for _, name := range []string{"lee", "sam", "sam's laptop", "sam's desk"} {
		keys[name] = newIdentity(t).Recipient().String()
	}
	base := keyed{"p4tq8n": "lee", "p8nbdy": "sam"}

	_, faults := access.Merged(base.held(t, keys), keyed{"p4tq8n": "lee", "p8nbdy": "sam's laptop"}.held(t, keys),
		keyed{"p4tq8n": "lee", "p8nbdy": "sam's desk"}.held(t, keys), merging)

	want := access.Fault{
		Path: ".ledger/access/p8nbdy",
		Why:  "is an access file for one public key on one side of the merge and another on the other, each changed since they parted, and Sam keeps one key",
		Fix:  "undo the merge with git merge --abort; on the branch whose key Sam doesn't keep, put .ledger/access/p8nbdy back as it was where the branches parted, and commit it; then merge again",
	}
	if !slices.Equal(faults, []access.Fault{want}) {
		t.Errorf("Merged() of Sam's key changed on each side = %+v, want %+v", faults, want)
	}
}

// A file neither side held where they parted, added on each for another
// key, as a service brought back on each side is, has no state to go back
// to: one side's is kept (D3kx4v).
func TestMergedRefusesAKeyEachSideAddedForAnother(t *testing.T) {
	keys := make(map[string]string)
	for _, name := range []string{"lee", "audit's first", "audit's second"} {
		keys[name] = newIdentity(t).Recipient().String()
	}
	audit := merging.WithServices([]record.Named[record.Service]{{ID: "s4abcd", Name: "Nightly audit"}})

	_, faults := access.Merged(keyed{"p4tq8n": "lee"}.held(t, keys), keyed{"p4tq8n": "lee", "s4abcd": "audit's first"}.held(t, keys),
		keyed{"p4tq8n": "lee", "s4abcd": "audit's second"}.held(t, keys), audit)

	want := access.Fault{
		Path: ".ledger/access/s4abcd",
		Why:  "is an access file for one public key on one side of the merge and another on the other, each added since they parted, and Nightly audit (service) keeps one key",
		Fix:  "undo the merge with git merge --abort; on the branch whose key Nightly audit doesn't keep, put .ledger/access/s4abcd as the other branch holds it, and commit it; then merge again",
	}
	if !slices.Equal(faults, []access.Fault{want}) {
		t.Errorf("Merged() of Nightly audit's key added on each side = %+v, want %+v", faults, want)
	}
}

func TestEntryNamedReadsANameByItsShape(t *testing.T) {
	tests := []struct {
		name string
		want access.Entry
		ok   bool
	}{
		{"p8nbdy", access.Entry{Holder: "p8nbdy"}, true},
		{"p8nbdy.request", access.Entry{Holder: "p8nbdy", Request: true}, true},
		{"s4abcd", access.Entry{Holder: "s4abcd"}, true},
		{"s4abcd.request", access.Entry{}, false},
		{"c7hw2d", access.Entry{}, false},
		{"desk", access.Entry{}, false},
		{".p8nbdy", access.Entry{}, false},
	}
	for _, tt := range tests {
		t.Run(strings.TrimPrefix(tt.name, "."), func(t *testing.T) {
			got, ok := access.EntryNamed(tt.name)
			if ok != tt.ok || ok && got != tt.want {
				t.Errorf("EntryNamed(%q) = %+v, %v; want %+v, %v", tt.name, got, ok, tt.want, tt.ok)
			}
		})
	}
}
