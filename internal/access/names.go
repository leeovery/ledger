package access

import (
	"fmt"
	"path"
	"strings"

	"github.com/leeovery/ledger/internal/record"
)

// requestSuffix ends the name of a request for access, after its person's
// id.
const requestSuffix = ".request"

// Path is the path of person's access file, from the repository's root:
// every access file is named by its person's id (D34w9t).
func Path(person record.Person) string { return Dir + "/" + string(person) }

// RequestPath is the path of person's request for access, from the
// repository's root: their id and ".request". It holds only their public
// key, and nothing locks the ring for it; granting it renames it to their
// access file (D873ft, D34w9t).
func RequestPath(person record.Person) string { return Path(person) + requestSuffix }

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

// Entry is a file in Dir, as its name reads: one person's access file, or
// their request for access.
type Entry struct {
	Person  record.Person
	Request bool
}

// Name is the entry's file's name in Dir.
func (e Entry) Name() string {
	if e.Request {
		return string(e.Person) + requestSuffix
	}
	return string(e.Person)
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
	// Misnamed are the files named as no one's access file or request,
	// which are refused.
	Misnamed []Fault
	// Answered are the requests beside their person's access file, which
	// are passed over: the person has access, so the request asks for
	// nothing.
	Answered []Fault
}

// Entries reads names, those of the files in Dir, as the people's access
// files and requests, in the order given, passing over those Ignored. A
// name that is neither one of people's ids nor one with ".request" after
// it is misnamed. A request beside its person's access file is answered,
// and left out of the entries.
func Entries(names []string, people record.People) Listing {
	var l Listing
	var read []Entry
	granted := make(map[record.Person]bool)
	for _, name := range names {
		id, request, ok := nameOf(name)
		switch {
		case !ok:
		case !people.Has(record.Person(id)):
			l.Misnamed = append(l.Misnamed, namesNoOne(Dir+"/"+name))
		default:
			read = append(read, Entry{Person: record.Person(id), Request: request})
			granted[record.Person(id)] = granted[record.Person(id)] || !request
		}
	}
	for _, e := range read {
		if e.Request && granted[e.Person] {
			l.Answered = append(l.Answered, answered(e, Entry{Person: e.Person}, people))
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
			Fix:  "take it out with git rm " + e.Path() + "; whoever it is for asks again with ledger join, for someone with access to grant them",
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
		Fix:  "take it out with git rm " + path + "; whoever it was for joins with ledger join, for someone with access to grant them",
	}
}

// answered is request, beside granted, its person's access file in people.
func answered(request, granted Entry, people record.People) Fault {
	return Fault{
		Path: request.Path(),
		Why: fmt.Sprintf("asks for access for %s, who has it in %s, so it asks for nothing, and is passed over",
			people.Name(string(request.Person)), granted.Path()),
		Fix: "take the request out with git rm " + request.Path(),
	}
}
