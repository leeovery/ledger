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
			`path must be a path from .ledger/ that a commit can hold, written plainly, as ../docs/access.md, or a folder's, ending in /, as ../docs/; not "../docs/./access.md"`},
		{"of a path outside the repository", moved("path", "../../notes.md", "to", "../guide/intro.md"),
			`path must be a path from .ledger/ that a commit can hold, written plainly, as ../docs/access.md, or a folder's, ending in /, as ../docs/; not "../../notes.md"`},
		{"of a folder to a file", moved("path", "../docs/", "to", "../guide/intro.md"),
			"path ../docs/ and to ../guide/intro.md must each be a folder, ending in /, or each a file"},
		{"of a folder to a research report", moved("path", "../docs/", "to", "R6"),
			"to R6 is a research report, but path ../docs/ is a folder, which moves to a folder"},
		{"of a path no entry's evidence names", moved("path", "../guide/intro.md", "to", "../notes.md"),
			"path ../guide/intro.md changes nothing: no entry's evidence names it now"},
		{"of a folder only the start of whose name evidence shares", moved("path", "../doc/", "to", "../guide/"),
			"path ../doc/ changes nothing: no entry's evidence names it now, nor any path under it"},
		{"to a path the working tree lacks", moved("path", "../notes.md", "to", "../gone.md"),
			"to ../gone.md is not in the working tree"},
		{"to a research report the record lacks", moved("path", "../notes.md", "to", "R9"),
			"to " + ReportMissing("R9")},
		{"to a commit the repository doesn't hold", moved("commit", string(code), "to", "c0ffee1"),
			"to c0ffee1 names no commit this repository holds: give one by its hash, long enough to name only it"},
		{"of a commit no entry names", moved("commit", string(spec), "to", string(built)),
			"commit " + string(spec) + " changes nothing: no entry's commits name it now"},
		{"of a commit not given in full", moved("commit", string(code[:7]), "to", string(spec)),
			`commit must be a commit's full hash, as ledger add writes it, not "` + string(code[:7]) + `"`},
		{"of a path to itself", moved("path", "../notes.md", "to", "../notes.md"),
			"path ../notes.md to ../notes.md closes a loop of moves: following them from it would never end"},
		{"of a folder into a folder inside it", moved("path", "../docs/", "to", "../docs/old/"),
			"path ../docs/ to ../docs/old/ closes a loop of moves: following them from it would never end"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := movesWorld(t)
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

func TestAddRefusesAMoveOfAPathMovedAlready(t *testing.T) {
	w := movesWorld(t)
	w.must(moved("path", "../notes.md", "to", "../guide/intro.md"))

	_, err := w.add(moved("path", "../notes.md", "to", "../docs/old/keys.md"))

	want := "new entry: path ../notes.md has moved already, to ../guide/intro.md: a move names where a path is now"
	if err == nil || err.Error() != want {
		t.Errorf("add(a second move of ../notes.md) error = %v, want %q", err, want)
	}
}

// A path a move has left may hold a file again, but a move's to never
// names it: the move away still applies to it.
func TestAddRefusesAMoveToAPathAMoveHasLeft(t *testing.T) {
	w := movesWorld(t)
	w.must(moved("path", "../notes.md", "to", "../guide/intro.md"))

	_, err := w.add(moved("path", "../docs/access.md", "to", "../notes.md"))

	want := "new entry: to ../notes.md is a path a move has left, for ../guide/intro.md: " +
		"a path once moved from is never named again, as its moves still apply to it"
	if err == nil || err.Error() != want {
		t.Errorf("add(a move to ../notes.md, moved from) error = %v, want %q", err, want)
	}
}

func TestAddTakesALaterMoveOfAMovedFile(t *testing.T) {
	w := movesWorld(t)
	w.files.beyond = append(w.files.beyond, "guide/access.md", "access.md")
	w.must(moved("path", "../docs/", "to", "../guide/"), moved("path", "../guide/access.md", "to", "../access.md"))

	if got := w.state().Moves().Path("../docs/access.md"); got != "../access.md" {
		t.Errorf("Path(../docs/access.md) after its folder's move and its own = %q, want ../access.md", got)
	}
}

func TestAddRefusesEvidenceNamingAPathAMoveHasLeft(t *testing.T) {
	w := movesWorld(t)
	w.must(moved("path", "../docs/", "to", "../guide/"))
	w.files.beyond = append(w.files.beyond, "guide/access.md")

	_, err := w.add(finding("evidence", ids("../docs/access.md")))

	want := "new entry: evidence ../docs/access.md names a path a move has left: name ../guide/access.md, where it is now"
	if err == nil || err.Error() != want {
		t.Errorf("add(evidence in a folder moved) error = %v,\nwant %q", err, want)
	}
}

// After a history rewrite, the commit moved from is usually gone, so the
// refusal names where it is now, not that the repository lacks it.
func TestAddRefusesACommitAMoveHasLeft(t *testing.T) {
	tests := []struct {
		name  string
		given string
		held  bool
	}{
		{"in full, the repository holding it no more", string(code), false},
		{"in full, the repository holding it still", string(code), true},
		{"short, the repository holding it still", string(code[:7]), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := movesWorld(t)
			w.must(moved("commit", string(code), "to", string(spec)))
			if !tt.held {
				delete(w.files.commits, code)
			}

			_, err := w.add(finding("commits", ids(tt.given)))

			want := "new entry: commits " + string(code) + " names a commit a move has left, after a history rewrite: name " + string(spec) + ", where it is now"
			if err == nil || err.Error() != want {
				t.Errorf("add(commits %s) error = %v,\nwant %q", tt.given, err, want)
			}
		})
	}
}

func TestAddRefusesAMoveOfACommitThatClosesALoop(t *testing.T) {
	w := movesWorld(t)
	w.must(moved("commit", string(code), "to", string(spec)))

	_, err := w.add(moved("commit", string(spec), "to", string(code)))

	want := "new entry: commit " + string(spec) + " to " + string(code) + " closes a loop of moves: following them from it would never end"
	if err == nil || err.Error() != want {
		t.Errorf("add(a move back) error = %v,\nwant %q", err, want)
	}
}

// Moves are lines of the log, and merge by union: two branches may record
// one move, and the record replays.
func TestOneMoveRecordedTwiceIsHarmless(t *testing.T) {
	w := movesWorld(t)
	move := moved("path", "../notes.md", "to", "../guide/intro.md", "date", "2026-12-11", "with", string(lee))
	w.raw(move)
	w.raw(move.with("date", "2026-12-12"))

	if got := w.state().Moves().Path("../notes.md"); got != "../guide/intro.md" {
		t.Errorf("Path(../notes.md), moved twice alike = %q, want ../guide/intro.md", got)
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

func TestTheCheckFindsAResearchReportEvidenceBecame(t *testing.T) {
	w := movesWorld(t)
	w.must(moved("path", "../notes.md", "to", "R6"))
	w.files.beyond = []string{"docs/access.md"}
	s := w.state()
	d1 := s.Lines()[0]

	if got := s.Missing(t.Context(), d1, w.files, w.files.reports); len(got) != 0 {
		t.Errorf("Missing(D1), its evidence now R6 = %v, want none", got)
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
	want := ".ledger/record.jsonl:1: commits " + string(spec) + " (moved from " + string(code) + ") names a commit this repository doesn't hold"
	if !slices.Equal(got, []string{want}) {
		t.Errorf("Unheld(), the commit it moved to gone = %q, want %q", got, want)
	}
}

// unheldTextsMoved are the problems Unheld finds with the commits of lines,
// where moves says each is now.
func unheldTextsMoved(t *testing.T, lines []Line, moves Moves, repo Commits) []string {
	t.Helper()
	found, err := Unheld(t.Context(), lines, moves, repo)
	if err != nil {
		t.Fatalf("Unheld() error = %v", err)
	}
	return errorTexts(found)
}

func TestARenamedHintNamesTheMovedEntryToAdd(t *testing.T) {
	e := &AbsentEvidenceError{Evidence: Moved{Recorded: "../notes.md", Now: "../notes.md"}, Path: "notes.md", Words: "is not in the working tree"}

	got := e.Renamed("docs/notes.md").Error()

	want := `evidence ../notes.md is not in the working tree; git saw it renamed to docs/notes.md: if it moved there, record the move, ` +
		`its said the heading of today's session file where the move is talked of: ` +
		`ledger add {"type":"moved","by":"Claude","said":"<heading>","path":"../notes.md","to":"../docs/notes.md"}`
	if got != want {
		t.Errorf("Renamed(docs/notes.md) = %q,\nwant %q", got, want)
	}
}
