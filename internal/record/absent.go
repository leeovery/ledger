package record

import (
	"encoding/json/v2"
	"fmt"
	"path"
	"strings"
)

// AbsentEvidenceError is evidence the subject lacks, with nothing at its
// path at all: its file may have moved, so git may have seen it renamed.
type AbsentEvidenceError struct {
	Evidence Moved  // as recorded, and where the moves put it now
	Path     string // Evidence.Now, from the repository's root
	Words    string // why the subject lacks it, as an Absence words it
}

func (e *AbsentEvidenceError) Error() string {
	return fmt.Sprintf("evidence %s %s", e.Evidence, e.Words)
}

// Renamed is e, with what git saw: the file at e.Path renamed to root, a
// path from the repository's root, and the moved entry that records the
// move, if that is where it went. Git's rename is a hint, never the record
// (D4rrfd). A rename to a file Ledger places that a move names by its
// report's id offers the move to that; one to any other, a spec or a
// session file, offers none, so it is e.
func (e *AbsentEvidenceError) Renamed(root string) error {
	to, ok := movedTo(root)
	if !ok {
		return e
	}
	return fmt.Errorf("%w; git saw it renamed to %s: if it moved there, record the move, its said the heading of today's session "+
		"file where the move is talked of: ledger add %s", e, root, movedInput(path.Clean(e.Evidence.Now), to))
}

// movedTo is what a moved entry names root, a path from the repository's
// root, by: research report R<n> for its file, and the path from .ledger/
// for a file Ledger doesn't place; none for one it does.
func movedTo(root string) (string, bool) {
	if rest, inLedger := strings.CutPrefix(root, Dir+"/"); inLedger && path.Dir(rest) == ResearchDir {
		if n, ok := ReportNumber(path.Base(rest)); ok {
			return string(ReportID(n)), true
		}
	}
	to := fromLedger(root)
	return to, placedForm(to) == nil
}

// movedInput is the moved entry add takes for a move of from to to, both
// paths from .ledger/, said at a heading for Claude to fill in.
func movedInput(from, to string) string {
	b, _ := json.Marshal(struct { // strings always encode
		Type Type   `json:"type"`
		By   string `json:"by"`
		Said string `json:"said"`
		Path string `json:"path"`
		To   string `json:"to"`
	}{TypeMoved, string(Claude), "<heading>", from, to})
	return string(b)
}
