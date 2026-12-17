package record

import (
	"cmp"
	"path"
	"regexp"
	"slices"
	"strings"
)

// SessionsDir holds the session files, from .ledger/.
const SessionsDir = "sessions"

// Session is a session file: one person's talk on one day, at
// sessions/<year>/<month>/<day>-<person id>.md, as
// sessions/2026/12/16-p4tq8n.md (D2ye9r, D2pdsm). The zero Session is none.
type Session struct {
	Day    Date
	Person Person
}

// sessionPath is a session file's path from .ledger/: its year, month and
// day, then its person's id.
var sessionPath = regexp.MustCompile(`^` + SessionsDir + `/(\d{4})/(\d{2})/(\d{2})-(` + personPrefix + randomTail + `)\.md$`)

// SessionLayout is how a session file's path reads, from .ledger/, as a
// refusal of one outside it words it.
const SessionLayout = SessionsDir + "/<year>/<month>/<day>-<person id>.md, as " + SessionsDir + "/2026/12/16-p4tq8n.md"

// ParseSession reads p, a path from .ledger/, as a session file: false for
// a path outside the layout, or naming a day that isn't one.
func ParseSession(p string) (Session, bool) {
	m := sessionPath.FindStringSubmatch(p)
	if m == nil {
		return Session{}, false
	}
	day, err := ParseDate(m[1] + "-" + m[2] + "-" + m[3])
	if err != nil {
		return Session{}, false
	}
	return Session{Day: day, Person: Person(m[4])}, true
}

// Path is the session file's path from .ledger/.
func (s Session) Path() string {
	year, rest, _ := strings.Cut(string(s.Day), "-")
	month, day, _ := strings.Cut(rest, "-")
	return path.Join(SessionsDir, year, month, day+"-"+string(s.Person)+".md")
}

// IsZero reports whether s is no session file.
func (s Session) IsZero() bool { return s == Session{} }

// compareSessions orders session files by day, then person.
func compareSessions(a, b Session) int {
	return cmp.Or(cmp.Compare(a.Day, b.Day), cmp.Compare(a.Person, b.Person))
}

// Sessions are session files, by day, then person.
type Sessions []Session

// SortSessions are ss by day, then person, each once.
func SortSessions(ss []Session) Sessions {
	out := slices.Clone(ss)
	slices.SortFunc(out, compareSessions)
	return slices.Compact(out)
}

// Has reports whether s is one of ss.
func (ss Sessions) Has(s Session) bool { return slices.Contains(ss, s) }

// Reading is what the summary names to read first of the session files:
// the latest of the person at the keyboard, Own, and those others wrote
// since it, from its day on; where they have none, Own is zero, and Others
// are the latest day's, everyone's (D9wxqa).
type Reading struct {
	Own    Session
	Others Sessions
}

// ToRead is what of ss the person me reads first, as Reading says; me is ""
// where the machine's person isn't one of the people, who has none.
func (ss Sessions) ToRead(me Person) Reading {
	var r Reading
	for _, s := range ss {
		if me != "" && s.Person == me {
			r.Own = s
		}
	}
	since := r.Own.Day
	if r.Own.IsZero() && len(ss) > 0 {
		since = ss[len(ss)-1].Day
	}
	for _, s := range ss {
		if s.Person != me && s.Day >= since {
			r.Others = append(r.Others, s)
		}
	}
	return r
}

// Section is a section of a session file, as a said or a cites names it:
// the file, by its day and person, and the section's heading, by its slug
// (D2raru).
type Section struct {
	Session
	Heading string
}

// complete reports whether s names its day, its person and its heading, as
// a line of the log does.
func (s Section) complete() bool {
	return s.Day != "" && s.Person != "" && s.Heading != ""
}

// Place is where a said or a cites points: a section of a session file, or
// a heading path in a frozen file, which keeps its path, as Ledger doesn't
// place frozen files (D2raru). The zero Place is none.
type Place struct {
	Section Section
	// Frozen is a frozen file's heading path, <path>#<slug>/<slug>~<n>, from
	// .ledger/; "" where Section names the place.
	Frozen string
}

// SectionAt is the place of the section under heading, by its slug, in the
// session file s.
func SectionAt(s Session, heading string) Place {
	return Place{Section: Section{Session: s, Heading: heading}}
}

// IsZero reports whether p is no place.
func (p Place) IsZero() bool { return p == Place{} }

// String is how p reads: a section as its session file's path from
// .ledger/ and its heading, as sessions/2026/12/16-p4tq8n.md#billing; a
// frozen file's heading path as it is.
func (p Place) String() string {
	if p.Frozen != "" {
		return p.Frozen
	}
	return p.Section.Path() + "#" + p.Section.Heading
}

// PathNow is p, given in field, as it lies now, by holds, which reports
// whether a path from .ledger/ is there: a cites into a live spec since
// built names its heading in specs/built/, as Ledger follows it there
// (D69). Any other place reads as String gives it.
func (p Place) PathNow(field string, holds func(string) bool) string {
	file, heading, _ := strings.Cut(p.Frozen, "#")
	if built, follows := builtPlace(field, file); follows && !holds(file) && holds(built) {
		return built + "#" + heading
	}
	return p.String()
}

// filled is p with what a section leaves out given: its day, day, and its
// person, who, as Claude may name a section by its heading alone, or by its
// day and heading (D2raru). A frozen file's place is as it is.
func (p Place) filled(day Date, who Person) Place {
	if p.Frozen != "" || p.IsZero() {
		return p
	}
	p.Section.Day = cmp.Or(p.Section.Day, day)
	p.Section.Person = cmp.Or(p.Section.Person, who)
	return p
}
