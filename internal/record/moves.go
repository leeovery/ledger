package record

import (
	"math"
	"slices"
	"strings"
)

// Moves are where the paths and commits entries name have moved to, as the
// record's moved entries say (D4rrfd, D9aa3p). A move applies to what was
// recorded before it in the log, and only that: each path and commit an
// entry names is read through the moves after its line, in the log's order,
// each matching the value as it stands by then. So a chain follows by
// itself, a path cited after a move that left it is the file at that path
// now, and a move back is a move like any other. Only evidence and commits
// follow a move: a path in an entry's text never does.
type Moves struct {
	paths   []pathMove   // in the log's order
	commits []commitMove // in the log's order
}

// pathMove is the move on a line of the log of a path, from .ledger/, to
// where it went: a path, or a research report's id. A path ending in / is
// a folder, and moves every path under it. root is from as a path from the
// repository's root, "" where it is none a commit can hold, which Places
// refuses.
type pathMove struct {
	from, to, root string
	line           int
}

// commitMove is the move on a line of the log of one commit to another.
type commitMove struct {
	from, to Commit
	line     int
}

// beforeEvery is a line before every line of the log: what is read from it
// is read through every move.
const beforeEvery = -1

// follows reports whether line b comes after line a in the log: a line not
// yet written, 0, comes after every line.
func follows(b, a int) bool {
	order := func(n int) int {
		if n == 0 {
			return math.MaxInt
		}
		return n
	}
	return order(b) > order(a)
}

// Moved is a path or a commit an entry names, as recorded and where the
// record's moves put it now.
type Moved struct {
	Recorded, Now string
}

// Changed reports whether a move changed it.
func (m Moved) Changed() bool { return m.Now != m.Recorded }

// String is where it is now, with where it was recorded beside it where a
// move changed it.
func (m Moved) String() string {
	if !m.Changed() {
		return m.Now
	}
	return m.Now + " (moved from " + m.Recorded + ")"
}

// MovesOf are the moves the moved entries among lines make, read without
// replaying them, as a check of a log that doesn't replay reads them.
func MovesOf(lines []Line) Moves {
	var m Moves
	for _, l := range lines {
		m.add(l)
	}
	return m
}

// add takes in the move on l, where its entry is a moved entry.
func (m *Moves) add(l Line) {
	e := l.Entry
	switch {
	case e.Type != TypeMoved:
	case e.Path != "":
		root, _ := EvidencePath(e.Path)
		m.paths = append(m.paths, pathMove{from: e.Path, to: e.To, root: root, line: l.Num})
	case e.Commit != "":
		m.commits = append(m.commits, commitMove{from: e.Commit, to: Commit(e.To), line: l.Num})
	}
}

// clone is m with its own copies, so what is added to one is never added
// to the other.
func (m Moves) clone() Moves {
	return Moves{paths: slices.Clone(m.paths), commits: slices.Clone(m.commits)}
}

// Evidence are e's evidence, each as recorded and where the moves after
// e's line put it now.
func (m Moves) Evidence(e Entry) []Moved {
	out := make([]Moved, len(e.Evidence))
	for i, ev := range e.Evidence {
		out[i] = Moved{Recorded: ev, Now: m.path(ev, e.line)}
	}
	return out
}

// Commits are e's commits, each as recorded and where the moves after e's
// line put it now.
func (m Moves) Commits(e Entry) []Moved {
	out := make([]Moved, len(e.Commits))
	for i, c := range e.Commits {
		out[i] = Moved{Recorded: string(c), Now: string(m.commit(c, e.line))}
	}
	return out
}

// Changed are the evidence and commits of entries that a move changed, each
// as recorded, keyed to where it is now.
func (m Moves) Changed(entries ...Entry) map[string]string {
	out := make(map[string]string)
	for _, e := range entries {
		for _, v := range slices.Concat(m.Evidence(e), m.Commits(e)) {
			if v.Changed() {
				out[v.Recorded] = v.Now
			}
		}
	}
	return out
}

// path is where p, evidence recorded on line, is now: taken by each move
// after line in turn that matches it as it stands by then.
func (m Moves) path(p string, line int) string {
	return follow(p, m.paths, func(mv pathMove) bool { return follows(mv.line, line) })
}

// wentTo is where the last move that left p, a path from .ledger/, took
// it, following each move after that one; false where no move left p. A
// path cited again after a move left it, then left again, is followed from
// the later move.
func (m Moves) wentTo(p string) (string, bool) {
	last := -1
	for i, mv := range m.paths {
		if _, ok := mv.apply(p); ok {
			last = i
		}
	}
	if last < 0 {
		return "", false
	}
	return follow(p, m.paths[last:], func(pathMove) bool { return true }), true
}

// follow is where moves take p, each in turn that applies, as applies
// says, and matches p as it stands by then. One that has become a research
// report moves no further.
func follow(p string, moves []pathMove, applies func(pathMove) bool) string {
	now := p
	for _, mv := range moves {
		if now != p && IsReport(now) {
			break
		}
		if !applies(mv) {
			continue
		}
		if to, ok := mv.apply(now); ok {
			now = to
		}
	}
	return now
}

// apply is where mv takes p, a path from .ledger/, if it takes it: a
// file's move takes its own path alone, and a folder's takes the folder
// and every path under it, by whole path segments, each matched as it
// reads from the repository's root, so ./notes.md is notes.md.
func (mv pathMove) apply(p string) (string, bool) {
	root, ok := EvidencePath(p)
	switch {
	case !ok || mv.root == "":
		return "", false
	case root == mv.root && isFolder(p):
		return mv.to, true
	case root == mv.root:
		return strings.TrimSuffix(mv.to, "/"), true
	case !isFolder(mv.from):
		return "", false
	}
	rest, under := strings.CutPrefix(root, mv.root+"/")
	return mv.to + rest, under
}

// commit is the commit c, recorded on line, is now: taken by each move
// after line in turn that moves it as it stands by then.
func (m Moves) commit(c Commit, line int) Commit {
	for _, mv := range m.commits {
		if follows(mv.line, line) && mv.from == c {
			c = mv.to
		}
	}
	return c
}

// isFolder reports whether p, a moved entry's path or to, names a folder:
// it ends in /.
func isFolder(p string) bool {
	return strings.HasSuffix(p, "/")
}

// IsReport reports whether s, a moved entry's to or where evidence is now,
// is a research report's id, as R8, rather than a path.
func IsReport(s string) bool {
	id, err := ParseID(s)
	return err == nil && id.Prefix() == ResearchPrefix
}
