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

var (
	// frozenPlace is <path>#<slug>/<slug>~<n>: a heading path, as many of
	// its ancestors' slugs as it takes, and the nth match where it isn't the
	// first.
	frozenPlace = regexp.MustCompile(`^([^#]+)#(` + markdown.SlugPattern + `(?:/` + markdown.SlugPattern + `)*)(?:~([1-9][0-9]{0,8}))?$`)
	// headingSlug is a section's heading, by its slug.
	headingSlug = regexp.MustCompile(`^` + markdown.SlugPattern + `$`)
)

// wholeSection is a session file's section as a line of the log names it.
const wholeSection = `{"day":"2026-12-16","person":"p4tq8n","heading":"billing"}`

// loggedShape is what a said or cites is in a line of the log: a section,
// whole, or a frozen file's heading path.
const loggedShape = `a session file's section, as ` + wholeSection + `; or a frozen file's <path>#<slug>/<slug>`

// placeShape is what a said or cites may be given as: a heading alone, a
// section, whole or in part, or a frozen file's heading path.
const placeShape = `a heading, as "billing"; ` + loggedShape

// target is the heading a place names: its file, from .ledger/; its
// heading path, slugs outermost first, which a match ends with; which match
// it names, from 1; and whether the file is a session file.
type target struct {
	file    string
	path    []string
	nth     int
	session bool
}

// target is what p names, where formError takes it.
func (p Place) target() target {
	if p.Frozen == "" {
		return target{file: p.Section.Path(), path: []string{p.Section.Heading}, nth: 1, session: true}
	}
	m := frozenPlace.FindStringSubmatch(p.Frozen)
	nth := 1
	if m[3] != "" {
		nth, _ = strconv.Atoi(m[3]) // the pattern allows only digits that fit
	}
	return target{file: m[1], path: strings.Split(m[2], "/"), nth: nth}
}

// formError is the problem with how p, given in field, is written, if
// there is one: a section names its day, a person's id and its heading's
// slug; a frozen file's place is a heading path in a plain path down from
// .ledger/ that isn't a session file's, which a said names by its section.
func (p Place) formError(field string) error {
	if p.Frozen == "" {
		return p.Section.formError(field)
	}
	m := frozenPlace.FindStringSubmatch(p.Frozen)
	switch {
	case m == nil || !insideLedger(m[1]):
		return fmt.Errorf("%s must be %s, not %q", field, loggedShape, p.Frozen)
	case strings.HasPrefix(m[1], SessionsDir+"/"):
		return fmt.Errorf(`%s %s names a session file by its path: name its section by its heading, as "%s", `+
			`with its day where it is another day's, as {"day":"2026-12-16","heading":"%s"}`, field, p.Frozen, m[2], m[2])
	}
	return nil
}

// formError is the problem with how s, given in field, is written, if
// there is one.
func (s Section) formError(field string) error {
	switch {
	case !headingSlug.MatchString(s.Heading):
		return fmt.Errorf("%s's heading must be a heading's slug: lower-cased, its punctuation dropped and its spaces turned to hyphens, as billing, not %q",
			field, s.Heading)
	case s.Person == Claude:
		return fmt.Errorf("%s names a section of Claude's session file, but Claude keeps none: a session file is a person's", field)
	case !s.complete():
		return fmt.Errorf("%s must name its section's day, person and heading, as %s", field, wholeSection)
	case !personPattern.MatchString(string(s.Person)):
		return fmt.Errorf("%s's person must be a person's id, such as p4tq8n, not %q", field, s.Person)
	}
	return nil
}

// AreaSessions are the session files the area's entries were said in or
// cite, by day, then person: every entry about an id the area holds now,
// those that change it among them. It refuses an area no entry is under.
func (s *State) AreaSessions(a Area) (Sessions, error) {
	if err := s.ensureArea(a); err != nil {
		return nil, err
	}
	var found []Session
	for _, l := range s.lines {
		if !slices.ContainsFunc(l.Entry.About(), func(id ID) bool { return s.area[id] == a }) {
			continue
		}
		for _, p := range l.Entry.places() {
			if p.Frozen == "" && p.Section.complete() {
				found = append(found, p.Section.Session)
			}
		}
	}
	return SortSessions(found), nil
}

// insideLedger reports whether p is a plain path down from .ledger/.
func insideLedger(p string) bool {
	return !path.IsAbs(p) && path.Clean(p) == p && p != ".." && !strings.HasPrefix(p, "../")
}

// Places are the problems with how the entry on line l names the files
// Ledger places: its said and each cites in a place's form, a frozen
// file's place in a file frozen names, a cites naming a spec frozen where
// it lies once built; each of its specs by a spec's name; no evidence
// naming a spec, which specs names (D2raru); each of its commits by its
// full hash; and a moved entry's path or commit and to, as movedForm says.
// They are the line's own text and the settings, so they hold wherever the
// line is; whether what it names is there is Missing's, and Unheld's.
func Places(l Line, frozen func(path string) bool) []error {
	var found []error
	for field, p := range l.Entry.places() {
		if err := p.formError(field); err != nil {
			found = append(found, l.refuse(err))
			continue
		}
		if t := p.target(); !t.session && !placeFrozen(field, t.file, frozen) {
			found = append(found, l.refuse(fmt.Errorf("%s %s, but %s is not frozen in .ledger.toml", field, p, t.file)))
		}
	}
	for _, n := range l.Entry.Specs {
		if err := n.formError(); err != nil {
			found = append(found, l.refuse(err))
		}
	}
	for _, ev := range l.Entry.Evidence {
		if n, ok := SpecNameOf(ev); ok {
			found = append(found, l.refuse(fmt.Errorf("evidence %s names a spec, which Ledger places: name it in specs, as %s", ev, n)))
		}
	}
	for _, c := range l.Entry.Commits {
		if err := c.formError(); err != nil {
			found = append(found, l.refuse(err))
		}
	}
	for _, err := range movedForm(l.Entry) {
		found = append(found, l.refuse(err))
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
func (e Entry) places() iter.Seq2[string, Place] {
	return func(yield func(string, Place) bool) {
		if !e.Said.IsZero() && !yield("said", e.Said) {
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
// is no path a commit can hold, or one the subject lacks, looked for where
// moves says it is now; a spec with no file, live or built; a research
// report with no file. Add refuses each, when the line is written; a check
// reports them on any line, as a file named may since have gone.
func Missing(ctx context.Context, l Line, files Files, reports Reports, moves Moves) []error {
	return slices.Concat(unplaced(l, files), absentFiles(ctx, l, files, reports, moves), unreportedIn(ctx, l, files, reports))
}

// Missing are the problems with what the entry on line l names beside the
// log, as the package's Missing finds them through the record's moves, but
// for the evidence and specs of an entry out of force: that is history,
// and the files it names may go (D71), as a scrapped spec does.
func (s *State) Missing(ctx context.Context, l Line, files Files, reports Reports) []error {
	var absent []error
	if s.InForce(l.Entry.ID) {
		absent = absentFiles(ctx, l, files, reports, s.moves)
	}
	return slices.Concat(unplaced(l, files), absent, unreportedIn(ctx, l, files, reports))
}

// unplaced are the problems with the said and cites of the entry on line l
// that Places takes but that name no heading.
func unplaced(l Line, files Files) []error {
	var found []error
	for field, p := range l.Entry.places() {
		if p.formError(field) != nil {
			continue // Places refuses it
		}
		if err := locate(field, p, files); err != nil {
			found = append(found, l.refuse(err))
		}
	}
	return found
}

// absentFiles are the problems with the evidence and the specs of the entry
// on line l: evidence that is no path a commit can hold, or one the subject
// lacks, where moves says it is now, or a research report it has moved to
// that has no file; and a spec the subject holds neither live nor built.
func absentFiles(ctx context.Context, l Line, files Files, reports Reports, moves Moves) []error {
	var found []error
	for _, ev := range l.Entry.Evidence {
		if err := present(ctx, Moved{Recorded: ev, Now: moves.Path(ev)}, files, reports); err != nil {
			found = append(found, l.refuse(err))
		}
	}
	for _, n := range l.Entry.Specs {
		if n.formError() != nil {
			continue // Places refuses it
		}
		if err := specPresent(ctx, n, files); err != nil {
			found = append(found, l.refuse(err))
		}
	}
	return found
}

// specPresent is the problem with the spec named n, if there is one: the
// subject holds it neither live nor built. Where a file is at either path
// that the subject lacks, as one not staged, it says why.
func specPresent(ctx context.Context, n SpecName, files Files) error {
	var whys []Absence
	for _, at := range []string{n.Live(), n.Built()} {
		why, err := files.Absent(ctx, path.Join(Dir, at))
		if err != nil {
			return fmt.Errorf("specs %s can't be read: %w", n, err)
		}
		if why.Held() {
			return nil
		}
		whys = append(whys, why)
	}
	for i, at := range []string{n.Live(), n.Built()} {
		if !whys[i].Nowhere {
			return fmt.Errorf("specs %s, but %s %s", n, at, whys[i].Words)
		}
	}
	return fmt.Errorf("specs %s, but no spec has that name: neither %s nor %s is there", n, n.Live(), n.Built())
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

// present is the problem with ev, evidence where it is now, if there is
// one: it is no path a commit can hold, or the subject lacks it, or it has
// moved to a research report that has no file. Where nothing is at the
// path, but the subject holds what is where it would be read from the
// repository's root, it says so, with the path from .ledger/ to that;
// where nothing is at the path and that is all, the problem is an
// *AbsentEvidenceError.
func present(ctx context.Context, ev Moved, files Files, reports Reports) error {
	if ev.Changed() && IsReport(ev.Now) {
		if id := ID(ev.Now); !reports.Has(id.Number()) {
			return fmt.Errorf("evidence %s moved to %s", ev.Recorded, ReportMissing(id))
		}
		return nil
	}
	p, at := evidenceSite(ev.Now)
	switch at {
	case elsewhere:
		return nil
	case outsideRepo:
		return fmt.Errorf("evidence %s is outside the repository, so no commit can hold it", ev)
	case inGitDir:
		return fmt.Errorf("evidence %s is inside .git/, which no commit holds", ev)
	case inRepo:
	}
	why, err := files.Absent(ctx, p)
	if err != nil {
		return fmt.Errorf("evidence %s can't be read: %w", ev, err)
	}
	if why.Held() {
		return nil
	}
	meant, err := meantFromRoot(ctx, ev.Now, p, files)
	switch {
	case err != nil:
		return fmt.Errorf("evidence %s can't be read: %w", ev, err)
	case why.Nowhere && meant != "":
		return fmt.Errorf("evidence %s %s: a path in the record is read from %s/, so this names %s; the repository's %s is %s from there",
			ev, why.Words, Dir, p, path.Clean(ev.Now), meant)
	case why.Nowhere:
		return &AbsentEvidenceError{Evidence: ev, Path: p, Words: why.Words}
	}
	return fmt.Errorf("evidence %s %s", ev, why.Words)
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
	return fromLedger(root), nil
}

// fromLedger is p, a path from the repository's root, as the record writes
// a path: from .ledger/.
func fromLedger(p string) string {
	if rest, inLedger := strings.CutPrefix(p, Dir+"/"); inLedger {
		return rest
	}
	return path.Join("..", p)
}

// locate is the problem with what p, a said or cites written as Places
// allows, names, if there is one: none in a file that isn't frozen, which
// Places refuses.
func locate(field string, p Place, files Files) error {
	t := p.target()
	if !t.session && !placeFrozen(field, t.file, files.Frozen) {
		return nil
	}
	headings, err := files.Headings(t.file)
	if built, follows := builtPlace(field, t.file); follows && errors.Is(err, fs.ErrNotExist) {
		headings, err = files.Headings(built)
	}
	place, file := t.shown(p)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s %s, but %s does not exist", field, place, file)
	}
	if err != nil {
		return fmt.Errorf("%s %s: %w", field, place, err)
	}
	found := 0
	for _, h := range headings {
		if len(h.Path) >= len(t.path) && slices.Equal(h.Path[len(h.Path)-len(t.path):], t.path) {
			found++
		}
	}
	at := strings.Join(t.path, "/")
	switch {
	case found >= t.nth:
		return nil
	case found == 0:
		named := slugPath
		if t.session {
			named = slug
		}
		return fmt.Errorf("%s %s, but %s has no heading %q; %s", field, place, file, at, headingList(headings, named))
	}
	return fmt.Errorf("%s %s, but %s has the heading %q only %s", field, place, file, at, times(found))
}

// shown are p, whose target t is, and its file, as a refusal names them: a
// session file's from the repository's root, as Ledger prints the paths it
// builds; a frozen file's as the record gives it, from .ledger/.
func (t target) shown(p Place) (place, file string) {
	if !t.session {
		return p.String(), t.file
	}
	return path.Join(Dir, p.String()), path.Join(Dir, t.file)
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
