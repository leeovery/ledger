package record

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/leeovery/ledger/internal/markdown"
)

// Files are the files beside the log that entries name, their paths
// relative to .ledger/: session and frozen files by their headings, and the
// research reports.
type Files interface {
	// Headings are the file's headings outside fenced code, in order. A file
	// that isn't there is fs.ErrNotExist.
	Headings(path string) ([]markdown.Heading, error)
	// Frozen reports whether the file never changes once committed.
	Frozen(path string) bool
	Reports() (Reports, error)
}

// Place is where a said or a cites points: a heading in a session file, or
// a heading path in a frozen file.
type Place struct {
	File string   // relative to .ledger/
	Path []string // heading slugs, outermost first; a match ends with them
	Nth  int      // which match it names, from 1
}

var (
	// sessionPlace is sessions/<date>.md#<slug>: a session file's headings
	// are each used once, so one names it alone.
	sessionPlace = regexp.MustCompile(`^(sessions/\d{4}-\d{2}-\d{2}\.md)#(` + markdown.SlugPattern + `)$`)
	// frozenPlace is <path>#<slug>/<slug>~<n>: a heading path, as many of
	// its ancestors' slugs as it takes, and the nth match where it isn't the
	// first.
	frozenPlace = regexp.MustCompile(`^([^#]+)#(` + markdown.SlugPattern + `(?:/` + markdown.SlugPattern + `)*)(?:~([1-9][0-9]{0,8}))?$`)
)

// placeForm is how a said or cites must read.
const placeForm = "sessions/<YYYY-MM-DD>.md#<slug>, or a frozen file's <path>#<slug>/<slug>"

// parsePlace reads a said or cites: a session file's heading, or a heading
// path in another file, which must be frozen.
func parsePlace(s string) (place Place, session, ok bool) {
	if m := sessionPlace.FindStringSubmatch(s); m != nil {
		return Place{File: m[1], Path: []string{m[2]}, Nth: 1}, true, true
	}
	m := frozenPlace.FindStringSubmatch(s)
	if m == nil || !insideLedger(m[1]) || strings.HasPrefix(m[1], "sessions/") {
		return Place{}, false, false
	}
	nth := 1
	if m[3] != "" {
		nth, _ = strconv.Atoi(m[3]) // the pattern allows only digits that fit
	}
	return Place{File: m[1], Path: strings.Split(m[2], "/"), Nth: nth}, false, true
}

// sessionDay is the day of the session file a said or cites names, and
// whether it names one.
func sessionDay(s string) (Date, bool) {
	m := sessionPlace.FindStringSubmatch(s)
	if m == nil {
		return "", false
	}
	return Date(strings.TrimSuffix(strings.TrimPrefix(m[1], "sessions/"), ".md")), true
}

// AreaSessions are the days whose session files the area's entries were
// said in or cite, oldest first: every entry about an id the area holds now,
// those that change it among them. It refuses an area no entry is under.
func (s *State) AreaSessions(a Area) ([]Date, error) {
	if err := s.ensureArea(a); err != nil {
		return nil, err
	}
	var days []Date
	for _, l := range s.lines {
		if !slices.ContainsFunc(l.Entry.About(), func(id ID) bool { return s.area[id] == a }) {
			continue
		}
		for _, p := range append([]string{l.Entry.Said}, l.Entry.Cites...) {
			if d, ok := sessionDay(p); ok {
				days = append(days, d)
			}
		}
	}
	slices.Sort(days)
	return slices.Compact(days), nil
}

// insideLedger reports whether p is a plain path down from .ledger/.
func insideLedger(p string) bool {
	return !path.IsAbs(p) && path.Clean(p) == p && p != ".." && !strings.HasPrefix(p, "../")
}

// Locations are the problems with where the entry on line l says it was said
// and what it cites: each names a heading that is there.
func Locations(l Line, files Files) []error {
	var problems []error
	if l.Entry.Said != "" {
		if err := locate("said", l.Entry.Said, files); err != nil {
			problems = append(problems, l.refuse(err))
		}
	}
	for _, c := range l.Entry.Cites {
		if err := locate("cites", c, files); err != nil {
			problems = append(problems, l.refuse(err))
		}
	}
	return problems
}

// locate is the problem with a said or cites, if there is one.
func locate(field, s string, files Files) error {
	p, session, ok := parsePlace(s)
	if !ok {
		return fmt.Errorf("%s must be %s, not %q", field, placeForm, s)
	}
	if !session && !files.Frozen(p.File) {
		return fmt.Errorf("%s %s, but %s is not a session file, nor frozen in .ledger.toml", field, s, p.File)
	}
	headings, err := files.Headings(p.File)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s %s, but %s does not exist", field, s, p.File)
	}
	if err != nil {
		return fmt.Errorf("%s %s: %w", field, s, err)
	}
	found := 0
	for _, h := range headings {
		if len(h.Path) >= len(p.Path) && slices.Equal(h.Path[len(h.Path)-len(p.Path):], p.Path) {
			found++
		}
	}
	at := strings.Join(p.Path, "/")
	switch {
	case found >= p.Nth:
		return nil
	case found == 0:
		named := slugPath
		if session {
			named = slug
		}
		return fmt.Errorf("%s %s, but %s has no heading %q; %s", field, s, p.File, at, headingList(headings, named))
	}
	return fmt.Errorf("%s %s, but %s has the heading %q only %s", field, s, p.File, at, times(found))
}

// listedHeadings is how many headings a refusal lists, so a long frozen file
// can't bury it.
const listedHeadings = 30

// headingList words a file's headings, each with what a said names it by,
// as named gives it.
func headingList(headings []markdown.Heading, named func(markdown.Heading) string) string {
	if len(headings) == 0 {
		return "it has no headings"
	}
	var words []string
	for _, h := range headings[:min(len(headings), listedHeadings)] {
		words = append(words, fmt.Sprintf("%q (%s)", h.Text, named(h)))
	}
	list := "its headings are " + strings.Join(words, ", ")
	if more := len(headings) - listedHeadings; more > 0 {
		list += fmt.Sprintf(", and %d more", more)
	}
	return list
}

// slug is what a said names a session file's heading by: its own slug.
func slug(h markdown.Heading) string { return h.Path[len(h.Path)-1] }

// slugPath is what a said names a frozen file's heading by, at its longest:
// its slug and its ancestors'.
func slugPath(h markdown.Heading) string { return strings.Join(h.Path, "/") }

func times(n int) string {
	switch n {
	case 1:
		return "once"
	case 2:
		return "twice"
	}
	return strconv.Itoa(n) + " times"
}
