package access

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/shellword"
)

// requestSuffix ends the name of a request for access, after its person's
// id.
const requestSuffix = ".request"

// Path is the path of holder's access file, from the repository's root:
// every access file is named by its holder's id (D34w9t).
func Path(holder record.Holder) string { return Dir + "/" + string(holder) }

// RequestPath is the path of person's request for access, from the
// repository's root: their id and ".request". It holds only their public
// key, and nothing locks the ring for it; granting it renames it to their
// access file (D873ft, D34w9t).
func RequestPath(person record.Person) string { return Path(record.Holder(person)) + requestSuffix }

// Ignored reports whether the file named name in Dir is passed over, as a
// dotfile, such as the .DS_Store a file manager leaves, is.
func Ignored(name string) bool { return strings.HasPrefix(name, ".") }

// Opens reports whether the ring may be opened with the file at p, from the
// repository's root: a file directly in Dir, neither Ignored nor a request,
// as Entries reads the names there. Whose access file it is, the people
// say, as Entries reads them; the ring is opened in trees of every format,
// those before files were named by person among them.
func Opens(p string) bool {
	if path.Dir(p) != Dir {
		return false
	}
	_, request, ok := nameOf(path.Base(p))
	return ok && !request
}

// nameOf reads name, a file's in Dir, as the id of the person whose access
// file or request it is, and whether it is a request; not ok where it is
// Ignored.
func nameOf(name string) (id string, request, ok bool) {
	if Ignored(name) {
		return "", false, false
	}
	id, request = strings.CutSuffix(name, requestSuffix)
	return id, request, true
}

// EntryNamed is what name, a file's in Dir, reads as by its shape: the
// access file, or the request, of the person whose id it names; not ok
// where it names no person's id, or is Ignored.
func EntryNamed(name string) (Entry, bool) {
	id, request, ok := nameOf(name)
	person, err := record.ParsePersonID(id)
	return Entry{Holder: record.Holder(person), Request: request}, ok && err == nil
}

// Entry is a file in Dir, as its name reads: one person's access file, or
// their request for access.
type Entry struct {
	Holder  record.Holder
	Request bool
}

// Name is the entry's file's name in Dir.
func (e Entry) Name() string {
	if e.Request {
		return string(e.Holder) + requestSuffix
	}
	return string(e.Holder)
}

// Path is the entry's path from the repository's root.
func (e Entry) Path() string { return Dir + "/" + e.Name() }

// Fault is a file in Dir that isn't what its place there makes it, or a
// request answered already: why, and how to mend it.
type Fault struct {
	Path     string // from the repository's root
	Why, Fix string
}

// Listing is what the names of the files in Dir read as (D34w9t).
type Listing struct {
	// Entries are the people's access files, and their requests not yet
	// granted.
	Entries []Entry
	// Unlisted are the access files and requests named by a person's id
	// that the people don't list, as a line taken out of the people by hand
	// leaves them: a person's line never goes, as leaving marks it
	// (D3nyz2).
	Unlisted []Entry
	// Departed are the access files and requests of the people who have
	// left: only those still on the project hold access or ask for it
	// (D3nyz2).
	Departed []Departure
	// Misnamed are the other files named as no one's access file or
	// request.
	Misnamed []Fault
	// Answered are the requests beside their person's access file, which
	// are passed over: the person has access, so the request asks for
	// nothing.
	Answered []Fault
}

// Departure is an access file or request of one of the people who has
// left, and the fault that refuses it.
type Departure struct {
	Entry
	Fault Fault
}

// Refused are the faults of the files l refuses: each unlisted access file
// or request, each of someone who has left, then each misnamed file.
func (l Listing) Refused() []Fault {
	out := make([]Fault, 0, len(l.Unlisted)+len(l.Departed)+len(l.Misnamed))
	for _, e := range l.Unlisted {
		out = append(out, unlisted(e))
	}
	for _, d := range l.Departed {
		out = append(out, d.Fault)
	}
	return append(out, l.Misnamed...)
}

// RefusedBut are the faults of the files l refuses, but those of person's
// that departed holds, as taking them away takes.
func (l Listing) RefusedBut(person record.Person) []Fault {
	without := l
	without.Departed = slices.DeleteFunc(slices.Clone(l.Departed), func(d Departure) bool { return d.Holder == record.Holder(person) })
	return without.Refused()
}

// DepartedOf are the access file and request of person, one of the people
// who has left, that l holds.
func (l Listing) DepartedOf(person record.Person) []Entry {
	var out []Entry
	for _, d := range l.Departed {
		if d.Holder == record.Holder(person) {
			out = append(out, d.Entry)
		}
	}
	return out
}

// Entries reads names, those of the files in Dir, as the people's access
// files and requests, in the order given, passing over those Ignored. An
// access file or request named by a person's id that people don't list is
// unlisted; one of someone who has left is departed; and any other name
// that is neither one of people's ids nor one with ".request" after it is
// misnamed. A request beside its person's
// access file is answered, and left out of the entries.
func Entries(names []string, people record.People) Listing {
	var l Listing
	var read []Entry
	granted := make(map[record.Holder]bool)
	for _, name := range names {
		e, shaped := EntryNamed(name)
		switch {
		case Ignored(name):
		case shaped && !people.Has(record.Person(e.Holder)):
			l.Unlisted = append(l.Unlisted, e)
		case !shaped:
			l.Misnamed = append(l.Misnamed, namesNoOne(Dir+"/"+name))
		case people.HasLeft(record.Person(e.Holder)):
			l.Departed = append(l.Departed, Departure{Entry: e, Fault: departed(e, people)})
		default:
			read = append(read, e)
			granted[e.Holder] = granted[e.Holder] || !e.Request
		}
	}
	for _, e := range read {
		if e.Request && granted[e.Holder] {
			l.Answered = append(l.Answered, answered(e, Entry{Holder: e.Holder}, people))
			continue
		}
		l.Entries = append(l.Entries, e)
	}
	return l
}

// Read is data, what the file e names holds, as a File; or, where the file
// is unfit, the fault that refuses it: data that isn't the access file or
// request e names, or a request holding a ring, where a request holds only a
// public key, and nothing locks the ring for it (D34w9t).
func Read(e Entry, data []byte) (File, Fault, bool) {
	f, err := Parse(data)
	switch {
	case err != nil:
		return File{}, Fault{Path: e.Path(), Why: fmt.Sprintf("isn't %s: %v", e.kind(), err), Fix: "move it out of " + Dir}, false
	case e.Request && f.HasRing():
		return File{}, Fault{
			Path: e.Path(),
			Why:  "holds a ring, and a request holds only a public key, as nothing locks the ring for a request",
			Fix:  takeOut(e.Path()) + "; whoever it is for asks again with ledger join, for someone with access to grant them",
		}, false
	}
	return f, Fault{}, true
}

// kind words what e names: an access file, or a request.
func (e Entry) kind() string {
	if e.Request {
		return "a request for access"
	}
	return "an access file"
}

// namesNoOne is the file at path named by no person's id.
func namesNoOne(path string) Fault {
	return Fault{
		Path: path,
		Why:  "names no one: an access file is named by the id of one of the people, and a request by their id and " + requestSuffix,
		Fix:  takeOut(path) + "; whoever it was for joins with ledger join, for someone with access to grant them",
	}
}

// takeOut is the mend of path, a file that may hold a ring and is no one's
// access file: rotate refuses while it is there, and once it is gone, a new
// project key leaves any key it locked the ring for opening nothing after.
func takeOut(path string) string {
	return "take it out with git rm " + path + ", then make a new project key with ledger access rotate, so no key it locks the ring for opens what's recorded after"
}

// unlisted is e, the access file or request of a person's id the people
// don't list.
func unlisted(e Entry) Fault {
	return Fault{Path: e.Path(), Why: fmt.Sprintf("is %s of %s", e.kind(), record.UnlistedWhy(record.Person(e.Holder))), Fix: record.UnlistedFix(record.Person(e.Holder))}
}

// departed is e, the access file or request of one of people who has left:
// it gives them access, or asks for it, which only those still on the
// project have (D3nyz2).
func departed(e Entry, people record.People) Fault {
	return Fault{
		Path: e.Path(),
		Why:  fmt.Sprintf("is %s: %v", e.kind(), people.Staying(record.Person(e.Holder))),
		Fix:  "take it out with ledger access remove " + shellword.Quote(people.Handle(string(e.Holder))) + ", which makes a new project key on an encrypted record, which their key doesn't open",
	}
}

// answered is request, beside granted, its person's access file in people.
func answered(request, granted Entry, people record.People) Fault {
	return Fault{
		Path: request.Path(),
		Why: fmt.Sprintf("asks for access for %s, who has it in %s, so it asks for nothing, and is passed over",
			people.Name(string(request.Holder)), granted.Path()),
		Fix: "take the request out with git rm " + request.Path(),
	}
}
