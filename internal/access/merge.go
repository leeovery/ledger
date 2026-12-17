package access

import (
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/record"
)

// Files are the files a tree holds directly in Dir, each one's text by its
// name there, those Ignored passed over: who a side of a merge gives
// access, and who asks for it.
type Files map[string]string

// Tree is a tree of the repository's files, its paths from the root, that
// lists the files it holds.
type Tree interface {
	fs.FS
	Files() []string
}

// FilesIn are the Files t holds.
func FilesIn(t Tree) (Files, error) {
	out := make(Files)
	for _, p := range t.Files() {
		if path.Dir(p) != Dir || Ignored(path.Base(p)) {
			continue
		}
		data, err := fs.ReadFile(t, p)
		if err != nil {
			return nil, err
		}
		out[path.Base(p)] = string(data)
	}
	return out, nil
}

// Crossed reports whether ours and theirs, the two sides of a merge, each
// changed the access files in Dir since base, where they parted: one
// added, as a grant adds one, changed or taken out. A merge where access
// changed on both sides ends with a rotate run in it, as such changes
// crossing can leave the newest project key with someone who has left, or
// whose access was taken away, or a ring short of the other side's key
// (D3vqfn). A request locks no ring, so carries no key to anyone: one
// added or taken out changes no access, and two joins on two branches
// merge with no rotate, which neither joiner, holding no access, could run.
func Crossed(base, ours, theirs Files) bool {
	return Changed(base, ours) && Changed(base, theirs)
}

// Changed reports whether side, one side of a merge, changed the access
// files in Dir since base, where the sides parted, as Crossed counts a
// change.
func Changed(base, side Files) bool {
	return !maps.Equal(base.accessFiles(), side.accessFiles())
}

// Unrotated are the names of the access files merged, what a merge of ours
// and theirs holds, holds as either side holds them, in order: a rotate in
// the merge writes every access file afresh, so where one stands as a side
// left it, none has run (D3vqfn).
func Unrotated(merged, ours, theirs Files) []string {
	var out []string
	for name, text := range merged.accessFiles() {
		if text == ours[name] || text == theirs[name] {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// accessFiles are f's access files, its requests and any file named as
// neither aside.
func (f Files) accessFiles() Files {
	out := make(Files)
	for name, text := range f {
		if _, request, ok := nameOf(name); ok && !request {
			out[name] = text
		}
	}
	return out
}

// Held is what a side of a merge holds in Dir, read: each access file and
// request of the people still on the project, by its entry.
type Held map[Entry]File

// Held reads f as people name its files: each access file and request of
// the people still on the project, as Entries reads their names. A name
// that is no person's id is passed over, as are the files of those who
// have left, which no one holds, and a request beside its person's access
// file, answered. It refuses, giving the fault, an access file or request
// of an id people don't list, and a file that isn't what its name says.
func (f Files) Held(people record.People) (Held, []Fault) {
	listed := Entries(slices.Sorted(maps.Keys(f)), people)
	var faults []Fault
	for _, e := range listed.Unlisted {
		faults = append(faults, unlisted(e))
	}
	out := make(Held)
	for _, e := range listed.Entries {
		file, fault, ok := Read(e, []byte(f[e.Name()]))
		if !ok {
			faults = append(faults, fault)
			continue
		}
		out[e] = file
	}
	return out, faults
}

// Merged is the access a merge of ours and theirs keeps, base being where
// they parted, each as Held reads it, by the merge's people (D3vqfn):
//   - each access file and request either side holds, but one base held
//     that a side has taken out since, as taking access away, leaving and
//     granting a request take it out;
//   - of one both sides hold, each changing its public key since base, the
//     side's that changed it, as both sides' where neither did;
//   - and no request beside its person's access file, which it answers.
//
// It refuses, with its fault, an access file or request both sides changed
// to a different public key since they parted, as a person keeps one key.
func Merged(base, ours, theirs Held, people record.People) (Held, []Fault) {
	out := make(Held)
	var faults []Fault
	for _, e := range slices.SortedFunc(maps.Keys(union(ours, theirs)), byName) {
		f, kept, clash := mergeOne(e, base, ours, theirs)
		switch {
		case clash:
			faults = append(faults, twoKeys(e, people))
		case kept:
			out[e] = f
		}
	}
	for e := range out {
		if _, granted := out[Entry{Person: e.Person}]; e.Request && granted {
			delete(out, e)
		}
	}
	return out, faults
}

// mergeOne is what a merge keeps of e, base being where ours and theirs
// parted: its file, and whether it keeps it; or a clash, where both sides
// changed its public key since base, each to another.
func mergeOne(e Entry, base, ours, theirs Held) (f File, kept, clash bool) {
	b, inBase := base[e]
	o, inOurs := ours[e]
	t, inTheirs := theirs[e]
	switch {
	case inBase && (!inOurs || !inTheirs):
		return File{}, false, false
	case !inTheirs:
		return o, true, false
	case !inOurs, o.Recipient() == t.Recipient(), inBase && o.Recipient() == b.Recipient():
		return t, true, false
	case inBase && t.Recipient() == b.Recipient():
		return o, true, false
	}
	return File{}, false, true
}

// union are the entries of a and b, each once.
func union(a, b Held) Held {
	out := maps.Clone(a)
	maps.Copy(out, b)
	return out
}

// byName orders entries by their file's name.
func byName(a, b Entry) int { return strings.Compare(a.Name(), b.Name()) }

// twoKeys is e, an access file or request each side of a merge changed to
// another public key since they parted.
func twoKeys(e Entry, people record.People) Fault {
	return Fault{
		Path: e.Path(),
		Why: fmt.Sprintf("is %s for one public key on one side of the merge and another on the other, each changed since they parted, and %s keeps one key",
			e.kind(), people.Name(string(e.Person))),
		Fix: "undo the merge with git merge --abort; on the branch whose key " + people.Label(string(e.Person)) +
			" doesn't keep, put " + e.Path() + " back as it was where the branches parted, and commit it; then merge again",
	}
}
