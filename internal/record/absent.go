package record

import (
	"encoding/json/v2"
	"fmt"
	"path"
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
// path from the repository's root, named as evidence names it, from
// .ledger/, and the moved entry that records the move, if that is where it
// went. Git's rename is a hint, never the record
// (D4rrfd). A rename to a file Ledger places that a move names by its
// report's id offers the move to that; one to any other, a spec or a
// session file, offers none, so it is e.
func (e *AbsentEvidenceError) Renamed(root string) error {
	to, ok := movedTo(root)
	if !ok {
		return e
	}
	return fmt.Errorf("%w; git saw it renamed to %s: if it moved there, record the move, with said as the heading of today's session "+
		"file where the move is talked of: ledger add %s", e, fromLedger(root), movedInput(offeredMove{Path: path.Clean(e.Evidence.Now), To: to}))
}

// movedTo is what a moved entry names root, a path from the repository's
// root, by: a research report's id for its file, and the path from
// .ledger/ for a file Ledger doesn't place; none for a spec or a session
// file, which it does.
func movedTo(root string) (string, bool) {
	to := fromLedger(root)
	if id, ok := reportFile(to); ok {
		return string(id), true
	}
	return to, placedForm(to) == nil
}

// offeredMove is a move a report offers to record: of a path, from .ledger/, or
// of a commit, by its full hash, to To.
type offeredMove struct {
	Path, Commit, To string
}

// movedInput is the moved entry add takes for m, said at a heading for
// Claude to fill in.
func movedInput(m offeredMove) string {
	b, _ := json.Marshal(struct { // strings always encode
		Type   Type   `json:"type"`
		By     string `json:"by"`
		Said   string `json:"said"`
		Path   string `json:"path,omitempty"`
		Commit string `json:"commit,omitempty"`
		To     string `json:"to"`
	}{TypeMoved, string(Claude), "<heading>", m.Path, m.Commit, m.To})
	return string(b)
}
