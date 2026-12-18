package record

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func moved(kv ...any) obj {
	return obj{"type": "moved", "by": "Claude", "said": saidJSON}.with(kv...)
}

// movesWorld is a world whose D1 cites ../docs/access.md and ../notes.md as
// evidence and names the commit code, all of which the repository holds,
// with spec, ../guide/intro.md and ../docs/old/keys.md beside them.
func movesWorld(t *testing.T) *world {
	t.Helper()
	w := commitsWorld(t)
	w.files.beyond = []string{"docs/access.md", "notes.md", "guide/intro.md", "docs/old/keys.md"}
	w.must(dec("evidence", ids("../docs/access.md", "../notes.md"), "commits", ids(string(code))))
	return w
}

// evidenceNow is where the evidence of the entry with id stands now.
func evidenceNow(t *testing.T, s *State, id ID) []string {
	t.Helper()
	e, ok := s.Entry(id)
	if !ok {
		t.Fatalf("Entry(%s): no such entry", id)
	}
	var out []string
	for _, v := range s.Moves().Evidence(e) {
		out = append(out, v.Now)
	}
	return out
}

func TestAddTakesAMovedEntryFromAnyoneMakingNoID(t *testing.T) {
	w := movesWorld(t)

	byClaude, err := w.add(moved("path", "../notes.md", "to", "../guide/intro.md"))
	if err != nil {
		t.Fatalf("add(a path's move, by Claude) error = %v", err)
	}
	byLee, err := w.add(moved("by", "Lee", "commit", string(code), "to", string(spec[:7])))
	if err != nil {
		t.Fatalf("add(a commit's move, by Lee) error = %v", err)
	}

	line := `{"type":"moved","date":"2026-12-11","by":"p4tq8n","said":{"day":"2026-12-01","person":"p4tq8n","heading":"the-ipad-key"},` +
		`"commit":"` + string(code) + `","to":"` + string(spec) + `"}`
	if byClaude.ID != "" || byLee.ID != "" || byLee.To != string(spec) || !strings.Contains(string(w.log.text), line) {
		t.Errorf("add(two moves) = %+v, %+v, writing %q; want no ids, and the commit's to in full, as %s", byClaude, byLee, w.log.text, line)
	}
}

func TestAddRefusesAMove(t *testing.T) {
	const pathShape = `must be a path from .ledger/ that a commit can hold, written plainly, as ../docs/access.md, or a folder's, ending in /, as ../docs/; not `
	tests := []struct {
		name  string
		entry obj
		want  string
	}{
		{"of neither a path nor a commit", moved("to", "../guide/intro.md"),
			"a moved entry moves a path or a commit: exactly one"},
		{"of both a path and a commit", moved("path", "../notes.md", "commit", string(code), "to", "../guide/intro.md"),
			"a moved entry moves a path or a commit: exactly one"},
		{"of a path not written plainly", moved("path", "../docs/./access.md", "to", "../guide/intro.md"),
			`path ` + pathShape + `"../docs/./access.md"`},
		{"of a path outside the repository", moved("path", "../../notes.md", "to", "../guide/intro.md"),
			`path ` + pathShape + `"../../notes.md"`},
		{"of a folder to a file", moved("path", "../docs/", "to", "../guide/intro.md"),
			"path ../docs/ and to ../guide/intro.md must each be a folder, ending in /, or each a file"},
		{"of a folder to a research report", moved("path", "../docs/", "to", "R6"),
			"to R6 is a research report, but path ../docs/ is a folder, which moves to a folder"},
		{"to a spec", moved("path", "../notes.md", "to", "specs/keys.md"),
			"to specs/keys.md is a spec, which Ledger places: name it in an entry's specs, as keys, never by a path"},
		{"to a research report's file", moved("path", "../notes.md", "to", "research/06-willow.md"),
			"to research/06-willow.md is the file of research report R6, which Ledger places: name the report, as R6"},
		{"to a session file", moved("path", "../notes.md", "to", "sessions/2026/12/01-p4tq8n.md"),
			"to sessions/2026/12/01-p4tq8n.md is a session file, which Ledger places, and a move never names"},
		{"of a path no entry's evidence stands at", moved("path", "../guide/intro.md", "to", "../notes.md"),
			"path ../guide/intro.md changes nothing: no entry's evidence stands at it now"},
		{"of a folder only the start of whose name evidence shares", moved("path", "../doc/", "to", "../guide/"),
			"path ../doc/ changes nothing: no entry's evidence stands at it now, nor at any path under it"},
		{"to a path the working tree lacks", moved("path", "../notes.md", "to", "../gone.md"),
			"to ../gone.md is not in the working tree"},
		{"to a research report the record lacks", moved("path", "../notes.md", "to", "R9"),
			"to " + ReportMissing("R9")},
		{"to a commit the repository doesn't hold", moved("commit", string(code), "to", "c0ffee1"),
			"to c0ffee1 names no commit this repository holds: give one by its hash, long enough to name only it"},
		{"of a commit no entry names", moved("commit", string(spec), "to", string(built)),
			"commit " + string(spec) + " changes nothing: no entry's commits stand at it now"},
		{"of a commit not given in full", moved("commit", string(code[:7]), "to", string(spec)),
			`commit must be the old commit's full hash, not "` + string(code[:7]) + `": the old commit is usually gone after a rewrite, ` +
				`so it can't be looked up: give it in full`},
		{"of a path to itself", moved("path", "../notes.md", "to", "../notes.md"),
			"path ../notes.md moves to itself, which changes nothing"},
		{"of a commit to itself, given short", moved("commit", string(code), "to", string(code[:7])),
			"commit " + string(code) + " moves to itself, which changes nothing"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := movesWorld(t)
			w.files.text["research/06-willow.md"] = "# Willow\n"
			before := string(w.log.text)

			_, err := w.add(tt.entry)

			if want := "new entry: " + tt.want; err == nil || err.Error() != want {
				t.Errorf("add(%s) error = %v,\nwant %s", tt.entry.json(t), err, want)
			}
			if string(w.log.text) != before {
				t.Errorf("a refused add wrote %q", strings.TrimPrefix(string(w.log.text), before))
			}
		})
	}
}

// Only the files Ledger places are refused as a move's to: a project's
// own file or folder beside them is taken (D9xyxn).
func TestAddTakesAMoveToAProjectsOwnFileBesideThoseLedgerPlaces(t *testing.T) {
	tests := []struct {
		name     string
		path, to string
	}{
		{"an image in research/", "../notes.md", "research/images/chart.png"},
		{"a diagram in specs/", "../notes.md", "specs/diagrams/flow.png"},
		{"a folder in research/", "../docs/", "research/raw/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := movesWorld(t)
			for _, f := range []string{"research/images/chart.png", "specs/diagrams/flow.png", "research/raw/access.md"} {
				w.files.text[f] = "x\n"
			}

			if _, err := w.add(moved("path", tt.path, "to", tt.to)); err != nil {
				t.Errorf("add(a move to %s) error = %v, want it taken", tt.to, err)
			}
		})
	}
}

// A path a move left may hold a file again: evidence citing it is that
// file, and the move, before it, leaves it.
func TestAddTakesEvidenceAtAPathAMoveLeftOnceAFileIsThere(t *testing.T) {
	w := movesWorld(t)
	w.must(moved("path", "../notes.md", "to", "../guide/intro.md"), finding("evidence", ids("../notes.md")))
	s := w.state()

	if got := evidenceNow(t, s, "D1"); !slices.Equal(got, []string{"../docs/access.md", "../guide/intro.md"}) {
		t.Errorf("D1's evidence now = %q, want ../notes.md moved", got)
	}
	if got := evidenceNow(t, s, "F1"); !slices.Equal(got, []string{"../notes.md"}) {
		t.Errorf("F1's evidence now = %q, want ../notes.md, cited after the move", got)
	}
}

func TestAddSaysWhereAMoveTookEvidenceThatIsNotThere(t *testing.T) {
	w := movesWorld(t)
	w.must(moved("path", "../notes.md", "to", "../guide/intro.md"))
	w.files.beyond = []string{"docs/access.md", "guide/intro.md"}

	_, err := w.add(finding("evidence", ids("../notes.md")))

	want := "new entry: evidence ../notes.md is not in the working tree; a move took it to ../guide/intro.md: name that, where it is now"
	if err == nil || err.Error() != want {
		t.Errorf("add(evidence a move left, gone) error = %v,\nwant %q", err, want)
	}
}

func TestAddSaysToNameAResearchReportAMoveMadeOfEvidenceInSources(t *testing.T) {
	w := movesWorld(t)
	w.must(moved("path", "../notes.md", "to", "R6"))
	w.files.beyond = []string{"docs/access.md"}

	_, err := w.add(finding("evidence", ids("../notes.md")))

	want := "new entry: evidence ../notes.md is not in the working tree; a move made it research report R6: name R6 in sources, not as evidence"
	if err == nil || err.Error() != want {
		t.Errorf("add(evidence a move made a report) error = %v,\nwant %q", err, want)
	}
}

// A path cited again after a move left it, then left again, went where the
// later move took it.
func TestAddSaysWhereTheLastMoveTookAPathMovedTwice(t *testing.T) {
	w := movesWorld(t)
	w.files.beyond = append(w.files.beyond, "access.md")
	w.must(
		moved("path", "../notes.md", "to", "../guide/intro.md"),
		finding("evidence", ids("../notes.md")),
		moved("path", "../notes.md", "to", "../access.md"),
	)
	w.files.beyond = []string{"docs/access.md", "guide/intro.md", "access.md"}

	_, err := w.add(finding("evidence", ids("../notes.md")))

	want := "new entry: evidence ../notes.md is not in the working tree; a move took it to ../access.md: name that, where it is now"
	if err == nil || err.Error() != want {
		t.Errorf("add(evidence at a path moved twice) error = %v,\nwant %q", err, want)
	}
}

func TestAddTakesAMoveUndone(t *testing.T) {
	w := movesWorld(t)
	w.must(moved("path", "../notes.md", "to", "../guide/intro.md"), moved("path", "../guide/intro.md", "to", "../notes.md"))

	if got := evidenceNow(t, w.state(), "D1"); !slices.Equal(got, []string{"../docs/access.md", "../notes.md"}) {
		t.Errorf("D1's evidence, moved and moved back = %q, want ../notes.md", got)
	}
}

func TestAddTakesAMoveEvidenceThenAMove(t *testing.T) {
	w := movesWorld(t)
	w.files.beyond = append(w.files.beyond, "access.md")
	w.must(
		moved("path", "../docs/", "to", "../docs/old/"),
		finding("evidence", ids("../docs/old/keys.md")),
		moved("path", "../docs/old/keys.md", "to", "../access.md"),
	)
	s := w.state()

	if got := evidenceNow(t, s, "D1"); !slices.Equal(got, []string{"../docs/old/access.md", "../notes.md"}) {
		t.Errorf("D1's evidence, its folder moved into a folder inside it = %q, want ../docs/old/access.md", got)
	}
	if got := evidenceNow(t, s, "F1"); !slices.Equal(got, []string{"../access.md"}) {
		t.Errorf("F1's evidence, cited between two moves = %q, want the later move's", got)
	}
}

// A union merge can put a move from one branch before evidence from the
// other: the move leaves it, and the move the check's hint offers, added
// after it, applies.
func TestAMoveMergedBeforeEvidenceLeavesItTillMovedAgain(t *testing.T) {
	w := commitsWorld(t)
	w.files.beyond = []string{"notes.md", "guide/intro.md"}
	w.raw(moved("path", "../notes.md", "to", "../guide/intro.md", "date", "2026-12-11", "with", string(lee)))
	w.must(dec("evidence", ids("../notes.md")))
	w.files.beyond = []string{"guide/intro.md"}
	s := w.state()
	d1 := s.Lines()[1]

	missing := s.Missing(t.Context(), d1, w.files, w.files.reports)
	if _, ok := errors.AsType[*AbsentEvidenceError](errors.Join(missing...)); len(missing) != 1 || !ok {
		t.Fatalf("Missing(D1) = %v, want ../notes.md absent, unmoved", missing)
	}
	w.must(moved("path", "../notes.md", "to", "../guide/intro.md"))
	if got := evidenceNow(t, w.state(), "D1"); !slices.Equal(got, []string{"../guide/intro.md"}) {
		t.Errorf("D1's evidence once the move is added again = %q, want ../guide/intro.md", got)
	}
}

// After a history rewrite, the commit moved from is usually gone: a full
// hash of it is refused, saying where it went; while git holds it, it is
// taken.
func TestAddSaysWhereAMoveTookACommitTheRepositoryLacks(t *testing.T) {
	w := movesWorld(t)
	w.must(moved("commit", string(code), "to", string(spec)), finding("commits", ids(string(code))))
	delete(w.files.commits, code)

	_, err := w.add(finding("commits", ids(string(code))))

	want := "new entry: commits " + string(code) + " names no commit this repository holds; a move took it to " + string(spec) +
		", after a history rewrite: name that, where it is now"
	if err == nil || err.Error() != want {
		t.Errorf("add(commits, a commit gone that a move took) error = %v,\nwant %q", err, want)
	}
}

func TestTheCheckLooksForEvidenceWhereItIsNow(t *testing.T) {
	w := movesWorld(t)
	w.must(moved("path", "../notes.md", "to", "../guide/intro.md"))
	w.files.beyond = []string{"docs/access.md", "guide/intro.md"}
	s := w.state()
	d1 := s.Lines()[0]

	if got := s.Missing(t.Context(), d1, w.files, w.files.reports); len(got) != 0 {
		t.Errorf("Missing(D1), its evidence moved and there = %v, want none", got)
	}
	w.files.beyond = []string{"docs/access.md"}
	got := s.Missing(t.Context(), d1, w.files, w.files.reports)
	want := ".ledger/record.jsonl:1: evidence ../guide/intro.md (moved from ../notes.md) is not in the working tree"
	if !slices.Equal(errorTexts(got), []string{want}) {
		t.Errorf("Missing(D1), its evidence moved and gone = %q, want %q", errorTexts(got), want)
	}
	if absent, ok := errors.AsType[*AbsentEvidenceError](got[0]); !ok || absent.Path != "guide/intro.md" {
		t.Errorf("Missing(D1)'s problem = %#v, want an *AbsentEvidenceError at guide/intro.md, where it is now", got[0])
	}
}

func TestEvidenceThatBecameAResearchReportDrawsOnIt(t *testing.T) {
	w := movesWorld(t)
	w.must(moved("path", "../notes.md", "to", "R6"))
	w.files.beyond = []string{"docs/access.md"}
	s := w.state()
	d1 := s.Lines()[0]

	if got := s.Missing(t.Context(), d1, w.files, w.files.reports); len(got) != 0 {
		t.Errorf("Missing(D1), its evidence now R6 = %v, want none", got)
	}
	if drawing := s.DrawingOn("R6"); len(drawing) != 1 || drawing[0].Entry.ID != "D1" {
		t.Errorf("DrawingOn(R6) = %v, want D1, whose evidence became it", drawing)
	}
	w.files.reports = NewReports()
	got := errorTexts(s.Missing(t.Context(), d1, w.files, w.files.reports))
	want := ".ledger/record.jsonl:1: evidence ../notes.md moved to " + ReportMissing("R6")
	if !slices.Equal(got, []string{want}) {
		t.Errorf("Missing(D1), its report gone = %q, want %q", got, want)
	}
}

func TestTheCheckTestsACommitWhereItIsNow(t *testing.T) {
	w := movesWorld(t)
	w.must(moved("commit", string(code), "to", string(spec)))
	delete(w.files.commits, code)
	s := w.state()

	if got := unheldTextsMoved(t, s.CommitsTested(s.Lines()), s.Moves(), w.files); len(got) != 0 {
		t.Errorf("Unheld(), D1's commit rewritten = %q, want none", got)
	}
	if want := []Object{{Commit: spec}}; !slices.Equal(w.files.asked[0], want) {
		t.Errorf("Unheld() asked the repository %v, want %v: the commit where it is now", w.files.asked[0], want)
	}
	delete(w.files.commits, spec)
	got := unheldTextsMoved(t, s.CommitsTested(s.Lines()), s.Moves(), w.files)
	want := ".ledger/record.jsonl:1: " + notHeld(string(spec)+" (moved from "+string(code)+")", spec)
	if !slices.Equal(got, []string{want}) {
		t.Errorf("Unheld(), the commit it moved to gone = %q, want %q", got, want)
	}
}

// unheldTextsMoved are the problems Unheld finds with the commits of lines,
// where moves says each is now.
func unheldTextsMoved(t *testing.T, lines []Line, moves Moves, repo Commits) []string {
	t.Helper()
	found, err := Unheld(t.Context(), lines, SpecsTested(lines), moves, repo)
	if err != nil {
		t.Fatalf("Unheld() error = %v", err)
	}
	return errorTexts(found)
}

// The hint names where git saw the file go as evidence and the moved entry
// name a path, from .ledger/, so the two read alike.
func TestARenamedHintNamesTheMovedEntryToAdd(t *testing.T) {
	const said = `with said as the heading of today's session file where the move is talked of: `
	tests := []struct {
		name     string
		evidence string
		root     string
		want     string
	}{
		{"a file renamed", "../notes.md", "docs/notes.md",
			`evidence ../notes.md is not in the working tree; git saw it renamed to ../docs/notes.md: if it moved there, record the move, ` + said +
				`ledger add {"type":"moved","by":"Claude","said":"<heading>","path":"../notes.md","to":"../docs/notes.md"}`},
		{"evidence not written plainly, its path in the move written plainly", "./notes.md", ".ledger/history/notes.md",
			`evidence ./notes.md is not in the working tree; git saw it renamed to history/notes.md: if it moved there, record the move, ` + said +
				`ledger add {"type":"moved","by":"Claude","said":"<heading>","path":"notes.md","to":"history/notes.md"}`},
		{"a file renamed into a research report", "../survey.md", ".ledger/research/08-survey.md",
			`evidence ../survey.md is not in the working tree; git saw it renamed to research/08-survey.md: if it moved there, record the move, ` + said +
				`ledger add {"type":"moved","by":"Claude","said":"<heading>","path":"../survey.md","to":"R8"}`},
		{"an image renamed into research/, the project's own", "../chart.png", ".ledger/research/images/chart.png",
			`evidence ../chart.png is not in the working tree; git saw it renamed to research/images/chart.png: if it moved there, record the move, ` + said +
				`ledger add {"type":"moved","by":"Claude","said":"<heading>","path":"../chart.png","to":"research/images/chart.png"}`},
		{"a file renamed into a spec, which no move names", "../keys.md", ".ledger/specs/keys.md",
			`evidence ../keys.md is not in the working tree`},
		{"a file renamed into a session file, which no move names", "../talk.md", ".ledger/sessions/2026/12/01-p4tq8n.md",
			`evidence ../talk.md is not in the working tree`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := &AbsentEvidenceError{Evidence: Moved{Recorded: tt.evidence, Now: tt.evidence}, Words: "is not in the working tree"}

			if got := e.Renamed(tt.root).Error(); got != tt.want {
				t.Errorf("Renamed(%s) = %q,\nwant %q", tt.root, got, tt.want)
			}
		})
	}
}
