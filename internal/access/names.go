package access

import (
	"fmt"
	"slices"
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

// Misnamed is a file in Dir whose name makes it no one's access file or
// request: why, and how to mend it.
type Misnamed struct {
	Path     string // from the repository's root
	Why, Fix string
}

// Entries reads names, those of the files in Dir, as the people's access
// files and requests, in the order given, passing over those Ignored
// (D34w9t). It names as misnamed each name that is neither one of people's
// ids nor one with ".request" after it, and each request beside its
// person's access file, as a person keeps one or the other.
func Entries(names []string, people record.People) ([]Entry, []Misnamed) {
	var entries []Entry
	var wrong []Misnamed
	for _, name := range names {
		if Ignored(name) {
			continue
		}
		id, request := strings.CutSuffix(name, requestSuffix)
		if !people.Has(record.Person(id)) {
			wrong = append(wrong, namesNoOne(Dir+"/"+name))
			continue
		}
		entries = append(entries, Entry{Person: record.Person(id), Request: request})
	}
	for _, e := range entries {
		if e.Request && slices.Contains(entries, Entry{Person: e.Person}) {
			wrong = append(wrong, Misnamed{
				Path: e.Path(),
				Why: fmt.Sprintf("asks for access for %s, who has it in %s, and a person keeps an access file or a request, never both",
					people.Name(string(e.Person)), Path(e.Person)),
				Fix: "take the request out with git rm " + e.Path(),
			})
		}
	}
	return entries, wrong
}

// namesNoOne is the file at path named by no person's id.
func namesNoOne(path string) Misnamed {
	return Misnamed{
		Path: path,
		Why:  "names no one: an access file is named by the id of one of the people, and a request by their id and " + requestSuffix,
		Fix:  "take it out with git rm " + path + "; whoever it was for joins with ledger join, for someone with access to grant them",
	}
}
