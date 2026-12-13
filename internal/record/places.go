package record

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"iter"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/leeovery/ledger/internal/markdown"
)

// Files are the files beside the log that entries name: session and frozen
// files by their headings, the research reports, and evidence.
type Files interface {
	// Headings are the headings outside fenced code, in order, of the file at
	// path, a path from .ledger/. A file that isn't there is fs.ErrNotExist.
	Headings(path string) ([]markdown.Heading, error)
	// Frozen reports whether the file at path, from .ledger/, never changes
	// once committed.
	Frozen(path string) bool
	// Reports are the research reports research/ holds.
	Reports() (Reports, error)
	// Absent is why the subject, the working tree, the index or a commit,
	// lacks a file, a link, a submodule, or a folder holding one, at path, a
	// path from the repository's root; the zero Absence where it holds one.
	Absent(ctx context.Context, path string) (Absence, error)
	// Unreported is the file, a path from .ledger/, that the working tree
	// holds for research report n where the subject holds none, and why the
	// subject lacks it; "" where the working tree holds none either.
	Unreported(ctx context.Context, n int) (string, Absence, error)
}

// Absence is why a subject lacks a path the record names: Words, as the
// subject says it, such as "is not in the index: git add src/a.go"; and
// Nowhere where nothing is at the path at all, so the path may be given
// wrongly. The zero Absence is a path the subject holds.
type Absence struct {
	Words   string
	Nowhere bool
}

// Held reports whether the subject holds the path.
func (a Absence) Held() bool { return a.Words == "" }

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

// Places are the problems with how the entry on line l writes its said and
// cites: each must be in a place's form, naming a session file's heading,
// or a heading in a file frozen names, a cites naming a spec frozen where
// it lies once built. They are the line's own text and the settings, so they hold
// wherever the line is; whether the place is there is Missing's.
func Places(l Line, frozen func(path string) bool) []error {
	var found []error
	for field, s := range l.Entry.places() {
		p, session, ok := parsePlace(s)
		switch {
		case !ok:
			found = append(found, l.refuse(fmt.Errorf("%s must be %s, not %q", field, placeForm, s)))
		case !session && !placeFrozen(field, p.File, frozen):
			found = append(found, l.refuse(fmt.Errorf("%s %s, but %s is not a session file, nor frozen in .ledger.toml", field, s, p.File)))
		}
	}
	return found
}

// placeFrozen reports whether frozen freezes the file at p, from .ledger/,
// that the field names a heading in, or, for a cites naming a spec, the
// file it lies at once built.
func placeFrozen(field, p string, frozen func(path string) bool) bool {
	built, ok := builtPlace(field, p)
	return frozen(p) || ok && frozen(built)
}

// builtPlace is where the file at p, from .ledger/, that the field names a
// heading in lies once built: a cites follows a spec into the built specs
// (D69), and a said, naming where something settled, never does.
func builtPlace(field, p string) (string, bool) {
	if field != "cites" {
		return "", false
	}
	return BuiltSpec(p)
}

// places are the entry's said, then each of its cites, by field.
func (e Entry) places() iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		if e.Said != "" && !yield("said", e.Said) {
			return
		}
		for _, c := range e.Cites {
			if !yield("cites", c) {
				return
			}
		}
	}
}

// Missing are the problems with what the entry on line l names beside the
// log: a said or cites that Places takes naming no heading; evidence that
// is no path a commit can hold, or one the subject lacks; a research report
// with no file. Add refuses each, when the line is written; a check reports
// them on any line, as a file named may since have gone.
func Missing(ctx context.Context, l Line, files Files, reports Reports) []error {
	return slices.Concat(unplaced(l, files), absentEvidence(ctx, l, files), unreportedIn(ctx, l, files, reports))
}

// Missing are the problems with what the entry on line l names beside the
// log, as the package's Missing finds them, but for the evidence of an
// entry out of force: that is history, and the files it names may go (D71).
func (s *State) Missing(ctx context.Context, l Line, files Files, reports Reports) []error {
	var evidence []error
	if s.InForce(l.Entry.ID) {
		evidence = absentEvidence(ctx, l, files)
	}
	return slices.Concat(unplaced(l, files), evidence, unreportedIn(ctx, l, files, reports))
}

// unplaced are the problems with the said and cites of the entry on line l
// that Places takes but that name no heading.
func unplaced(l Line, files Files) []error {
	var found []error
	for field, s := range l.Entry.places() {
		if err := locate(field, s, files); err != nil {
			found = append(found, l.refuse(err))
		}
	}
	return found
}

// absentEvidence are the problems with the evidence of the entry on line l:
// no path a commit can hold, or one the subject lacks.
func absentEvidence(ctx context.Context, l Line, files Files) []error {
	var found []error
	for _, ev := range l.Entry.Evidence {
		if err := present(ctx, ev, files); err != nil {
			found = append(found, l.refuse(err))
		}
	}
	return found
}

// unreportedIn are the problems with the research reports the entry on line
// l names that have no file.
func unreportedIn(ctx context.Context, l Line, files Files, reports Reports) []error {
	var found []error
	for _, list := range l.Entry.idLists() {
		for _, id := range *list.ids {
			if id.Prefix() == ResearchPrefix && !reports.Has(id.Number()) {
				found = append(found, l.refuse(unreported(ctx, list.field, id, files)))
			}
		}
	}
	return found
}

// unreported is the problem with a research report the field names that
// the subject has no file for: one the working tree holds but the subject
// lacks, or none anywhere.
func unreported(ctx context.Context, field string, id ID, files Files) error {
	file, why, err := files.Unreported(ctx, id.Number())
	switch {
	case err != nil:
		return fmt.Errorf("%s %s: %w", field, id, err)
	case file == "" || why.Held():
		return fmt.Errorf("%s %s", field, ReportMissing(id))
	}
	return fmt.Errorf("%s %s, whose report %s %s", field, id, file, why.Words)
}

// ReportMissing words a research report's id that names no file in
// research/, after the field or the verb that names it.
func ReportMissing(id ID) string {
	return fmt.Sprintf("%s, which has no report in research/: a report's file is named for its number, two digits or more, then a hyphen, as %02d-survey.md",
		id, id.Number())
}

// site is where evidence lies.
type site int

const (
	elsewhere   site = iota // a web address, or a path from the home folder, kept out of the repository on purpose
	outsideRepo             // outside the repository: absolute, or climbing out of it
	inGitDir                // inside .git/
	inRepo
)

// evidenceSite is the path from the repository's root that evidence, a
// path from .ledger/, names, and where it lies.
func evidenceSite(evidence string) (string, site) {
	switch {
	case strings.Contains(evidence, "://") || strings.HasPrefix(evidence, "~"):
		return "", elsewhere
	case evidence == "" || path.IsAbs(evidence):
		return "", outsideRepo
	}
	return inRepository(path.Join(Dir, evidence))
}

// inRepository is where p, a cleaned path from the repository's root, lies.
func inRepository(p string) (string, site) {
	switch {
	case p == ".." || strings.HasPrefix(p, "../"):
		return "", outsideRepo
	case p == ".git" || strings.HasPrefix(p, ".git/"):
		return p, inGitDir
	}
	return p, inRepo
}

// EvidencePath is the path from the repository's root that evidence, a path
// from .ledger/, names, and whether it is one a commit can hold, so one
// that is looked for.
func EvidencePath(evidence string) (string, bool) {
	p, at := evidenceSite(evidence)
	return p, at == inRepo
}

// FromRoot is the path evidence names read from the repository's root, not
// from .ledger/, as a path given wrongly is, and whether it is one a commit
// can hold.
func FromRoot(evidence string) (string, bool) {
	if _, at := evidenceSite(evidence); at == elsewhere || at == outsideRepo {
		return "", false
	}
	p, at := inRepository(path.Clean(evidence))
	return p, at == inRepo && p != "."
}

// present is the problem with evidence, if there is one: it is no path a
// commit can hold, or the subject lacks it. Where nothing is at the path,
// but the subject holds what is where it would be read from the
// repository's root, it says so, with the path from .ledger/ to that.
func present(ctx context.Context, evidence string, files Files) error {
	p, at := evidenceSite(evidence)
	switch at {
	case elsewhere:
		return nil
	case outsideRepo:
		return fmt.Errorf("evidence %s is outside the repository, so no commit can hold it", evidence)
	case inGitDir:
		return fmt.Errorf("evidence %s is inside .git/, which no commit holds", evidence)
	case inRepo:
	}
	why, err := files.Absent(ctx, p)
	if err != nil {
		return fmt.Errorf("evidence %s can't be read: %w", evidence, err)
	}
	if why.Held() {
		return nil
	}
	if built, ok := builtFromRoot(p); ok {
		moved, err := files.Absent(ctx, built)
		if err != nil {
			return fmt.Errorf("evidence %s can't be read: %w", evidence, err)
		}
		if moved.Held() {
			return nil
		}
	}
	meant, err := meantFromRoot(ctx, evidence, p, files)
	switch {
	case err != nil:
		return fmt.Errorf("evidence %s can't be read: %w", evidence, err)
	case why.Nowhere && meant != "":
		return fmt.Errorf("evidence %s %s: a path in the record is read from %s/, so this names %s; the repository's %s is %s from there",
			evidence, why.Words, Dir, p, path.Clean(evidence), meant)
	}
	return fmt.Errorf("evidence %s %s", evidence, why.Words)
}

// meantFromRoot is the path from .ledger/ to what the subject holds where
// evidence, naming p, is read from the repository's root instead; "" where
// it holds nothing there.
func meantFromRoot(ctx context.Context, evidence, p string, files Files) (string, error) {
	root, ok := FromRoot(evidence)
	if !ok || root == p {
		return "", nil
	}
	why, err := files.Absent(ctx, root)
	if err != nil || !why.Held() {
		return "", err
	}
	if rest, inLedger := strings.CutPrefix(root, Dir+"/"); inLedger {
		return rest, nil
	}
	return path.Join("..", root), nil
}

// locate is the problem with what a said or cites names, if there is one;
// none where Places refuses it.
func locate(field, s string, files Files) error {
	p, session, ok := parsePlace(s)
	if !ok || !session && !placeFrozen(field, p.File, files.Frozen) {
		return nil
	}
	headings, err := files.Headings(p.File)
	if built, follows := builtPlace(field, p.File); follows && errors.Is(err, fs.ErrNotExist) {
		headings, err = files.Headings(built)
	}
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
