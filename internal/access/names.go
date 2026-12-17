package access

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
	"github.com/leeovery/ledger/internal/shellword"
)

// requestSuffix ends the name of a request for access, after its person's
// id: only the people ask for access, as a service is given it.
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

// nameOf reads name, a file's in Dir, as the id of the holder whose access
// file, or the person whose request, it is, and whether it is a request;
// not ok where it is Ignored.
func nameOf(name string) (id string, request, ok bool) {
	if Ignored(name) {
		return "", false, false
	}
	id, request = strings.CutSuffix(name, requestSuffix)
	return id, request, true
}

// EntryNamed is what name, a file's in Dir, reads as by its shape: the
// access file of the holder whose id it names, one of the people's or a
// service's, or the request of the person whose id it names; not ok where it
// names neither, or is Ignored.
func EntryNamed(name string) (Entry, bool) {
	id, request, ok := nameOf(name)
	if request {
		person, err := record.ParsePersonID(id)
		return Entry{Holder: record.Holder(person), Request: true}, ok && err == nil
	}
	holder, err := record.ParseHolderID(id)
	return Entry{Holder: holder}, ok && err == nil
}

// Entry is a file in Dir, as its name reads: the access file of one of the
// people or a service, or a person's request for access (D7nsx4).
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
	// left, and the access files of the services removed: only those still
	// on the project hold access or ask for it (D3nyz2, D3kx4v).
	Departed []Departure
	// Misnamed are the other files named as no one's access file or
	// request.
	Misnamed []Fault
	// Answered are the requests beside their person's access file, which
	// are passed over: the person has access, so the request asks for
	// nothing.
	Answered []Fault
	// kept is how the record is kept, which the mend of each file refused
	// follows.
	kept settings.Settings
}

// Departure is an access file or request of one of the people who has
// left, or the access file of a service removed, and the fault that
// refuses it.
type Departure struct {
	Entry
	Fault Fault
}

// Refused are the faults of the files l refuses: each unlisted access file
// or request, each of someone who has left, then each misnamed file.
func (l Listing) Refused() []Fault {
	out := make([]Fault, 0, len(l.Unlisted)+len(l.Departed)+len(l.Misnamed))
	for _, e := range l.Unlisted {
		out = append(out, unlisted(e, l.kept))
	}
	for _, d := range l.Departed {
		out = append(out, d.Fault)
	}
	return append(out, l.Misnamed...)
}

// RefusedBut are the faults of the files l refuses, but those of holder's
// that departed holds, as taking them away takes.
func (l Listing) RefusedBut(holder record.Holder) []Fault {
	without := l
	without.Departed = slices.DeleteFunc(slices.Clone(l.Departed), func(d Departure) bool { return d.Holder == holder })
	return without.Refused()
}

// DepartedOf are the access file and request of holder, one of the people
// who has left, or a service removed, that l holds; none for anyone else.
func (l Listing) DepartedOf(holder record.Holder) []Entry {
	var out []Entry
	for _, d := range l.Departed {
		if d.Holder == holder {
			out = append(out, d.Entry)
		}
	}
	return out
}

// Entries reads names, those of the files in Dir, as the access files of
// the people and the services, and the people's requests, in the order
// given, passing over those Ignored. An access file or request named by an
// id that people don't list, a person's or a service's, is unlisted; one of
// someone who has left, or of a service removed, is departed; and any other
// name that is neither one of people's ids, nor a person's with ".request"
// after it, is misnamed. A request beside its person's access file is
// answered, and left out of the entries. The mend of each file refused
// follows kept, the record's settings: whether it is encrypted.
func Entries(names []string, people record.People, kept settings.Settings) Listing {
	l := Listing{kept: kept}
	var read []Entry
	granted := make(map[record.Holder]bool)
	for _, name := range names {
		e, shaped := EntryNamed(name)
		switch {
		case Ignored(name):
		case shaped && !people.Holds(e.Holder):
			l.Unlisted = append(l.Unlisted, e)
		case !shaped:
			l.Misnamed = append(l.Misnamed, namesNoOne(Dir+"/"+name, kept))
		case people.Gone(e.Holder):
			l.Departed = append(l.Departed, Departure{Entry: e, Fault: departed(e, people, kept)})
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
// public key, and nothing locks the ring for it (D34w9t). The mend follows
// kept, the record's settings, as Entries' does.
func Read(e Entry, data []byte, kept settings.Settings) (File, Fault, bool) {
	f, err := Parse(data)
	switch {
	case err != nil:
		return File{}, Fault{Path: e.Path(), Why: fmt.Sprintf("isn't %s: %v", e.kind(), err), Fix: "move it out of " + Dir}, false
	case e.Request && f.HasRing():
		return File{}, Fault{
			Path: e.Path(),
			Why:  "holds a ring, and a request holds only a public key, as nothing locks the ring for a request",
			Fix:  takeOut(e.Path(), kept) + "; whoever it is for asks again with ledger join, for someone with access to grant them",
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

// namesNoOne is the file at path named by no holder's id, on a record kept
// as kept says.
func namesNoOne(path string, kept settings.Settings) Fault {
	return Fault{
		Path: path,
		Why:  "names no one: an access file is named by the id of one of the people or a service, and a request by a person's id and " + requestSuffix,
		Fix:  takeOut(path, kept) + "; whoever it was for joins with ledger join, for someone with access to grant them",
	}
}

// takeOut is the mend of path, a file that may hold a ring and is no one's
// access file, on a record kept as kept says. On an encrypted record,
// rotate refuses while it is there, and once it is gone, a new project key
// leaves any key it locked the ring for opening nothing after; on a plain
// one, no ring locks anything, so taking it out is all.
func takeOut(path string, kept settings.Settings) string {
	if !kept.Encrypt {
		return "take it out with git rm " + path
	}
	return "take it out with git rm " + path + ", then make a new project key with ledger access rotate, so no key it locks the ring for opens what's recorded after"
}

// unlisted is e, the access file or request of an id the people don't
// list: a person's or a service's, whose line never goes, as leaving and
// removing mark it (D3nyz2, D3kx4v), so it was taken out by hand. A
// service is named in no entry, so its file is taken out, and its line
// left out (D7nsx4).
func unlisted(e Entry, kept settings.Settings) Fault {
	if person, err := record.ParsePersonID(string(e.Holder)); err == nil {
		return Fault{Path: e.Path(), Why: fmt.Sprintf("is %s of %s", e.kind(), record.UnlistedWhy(person)), Fix: record.UnlistedFix(person)}
	}
	return Fault{
		Path: e.Path(),
		Why:  fmt.Sprintf("is the access file of %s, a service's id %s doesn't list", e.Holder, record.PeopleFile),
		Fix:  takeOut(e.Path(), kept),
	}
}

// departed is e, the access file or request of one of people who has left,
// or the access file of a service removed: it gives access, or asks for
// it, which only those still on the project have (D3nyz2, D3kx4v). A
// service removed is never named by ledger access remove, so its access
// file is taken out by hand, then a rotate run, as for one named by no one.
func departed(e Entry, people record.People, kept settings.Settings) Fault {
	person, ok := e.Holder.Person()
	if !ok {
		service, _ := people.ServiceOf(string(e.Holder))
		return Fault{
			Path: e.Path(),
			Why:  fmt.Sprintf("is an access file: %s was removed from the project on %s, and a service removed holds no access", service.Name, service.Left),
			Fix:  takeOut(e.Path(), kept),
		}
	}
	return Fault{
		Path: e.Path(),
		Why:  fmt.Sprintf("is %s: %v", e.kind(), people.Staying(person)),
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
