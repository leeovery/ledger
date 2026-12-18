package record

import (
	"maps"
	"slices"
	"strings"
)

// Moves are where the paths and commits entries name have moved to, as the
// record's moved entries say (D4rrfd, D9aa3p). Only evidence and commits
// follow a move: a path in an entry's text never does.
type Moves struct {
	paths   []pathMove        // in the log's order
	commits map[Commit]Commit // each moved commit's new one, the later move's where two moved it
}

// pathMove is one moved entry's path, from .ledger/, and where it went: a
// path, or a research report's id. A path ending in / is a folder, and
// moves every path under it. root is from as a path from the repository's
// root, "" where it is none a commit can hold, which Places refuses.
type pathMove struct {
	from, to, root string
}

// newPathMove is the move of from to to.
func newPathMove(from, to string) pathMove {
	root, _ := EvidencePath(from)
	return pathMove{from: from, to: to, root: root}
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
		m.add(l.Entry)
	}
	return m
}

// add takes in e, where it is a moved entry.
func (m *Moves) add(e Entry) {
	switch {
	case e.Type != TypeMoved:
	case e.Path != "":
		m.paths = append(m.paths, newPathMove(e.Path, e.To))
	case e.Commit != "":
		if m.commits == nil {
			m.commits = make(map[Commit]Commit)
		}
		m.commits[e.Commit] = Commit(e.To)
	}
}

// clone is m with its own copies, so what is added to one is never added
// to the other.
func (m Moves) clone() Moves {
	return Moves{paths: slices.Clone(m.paths), commits: maps.Clone(m.commits)}
}

// with is m and the move e makes.
func (m Moves) with(e Entry) Moves {
	out := m.clone()
	out.add(e)
	return out
}

// Path is where evidence is now: followed through every move, a chain of
// them to its end, a folder's move moving each path under it. Evidence no
// move changes is as it is.
func (m Moves) Path(evidence string) string {
	now, _ := m.followPath(evidence)
	return now
}

// Commit is the commit c is now, followed through every move to the end of
// the chain; c itself where no move changes it.
func (m Moves) Commit(c Commit) Commit {
	now, _ := m.followCommit(c)
	return now
}

// Changed are the evidence and commits of entries that a move changes, each
// as recorded, keyed to where it is now.
func (m Moves) Changed(entries ...Entry) map[string]string {
	out := make(map[string]string)
	for _, e := range entries {
		for _, ev := range e.Evidence {
			if now := m.Path(ev); now != ev {
				out[ev] = now
			}
		}
		for _, c := range e.Commits {
			if now := m.Commit(c); now != c {
				out[string(c)] = string(now)
			}
		}
	}
	return out
}

// followPath is where p, a path from .ledger/, is now, and whether its
// chain of moves loops. In a chain that doesn't, each move applies once at
// most, so a chain longer than the moves are has looped: it stops there.
func (m Moves) followPath(p string) (string, bool) {
	for range len(m.paths) + 1 {
		next, moved := m.hop(p)
		if !moved {
			return p, false
		}
		p = next
	}
	return p, true
}

// hop is where the move that applies to p takes it, and whether one does:
// of those that do, the one naming the longest path, as a file's own move
// is more particular than its folder's, and of two naming one path, the
// later. A research report's id moves no further.
func (m Moves) hop(p string) (string, bool) {
	root, ok := EvidencePath(p)
	if !ok || IsReport(p) {
		return "", false
	}
	best, bestLen := "", -1
	for _, mv := range m.paths {
		if to, ok := mv.apply(root); ok && len(mv.root) >= bestLen {
			best, bestLen = to, len(mv.root)
		}
	}
	if !isFolder(p) {
		best = strings.TrimSuffix(best, "/")
	}
	return best, bestLen >= 0
}

// apply is where mv takes root, a path from the repository's root, if it
// takes it: a file's move takes its own path alone, and a folder's takes
// the folder and every path under it, by whole path segments.
func (mv pathMove) apply(root string) (string, bool) {
	switch {
	case mv.root == "":
		return "", false
	case root == mv.root:
		return mv.to, true
	case !isFolder(mv.from):
		return "", false
	}
	rest, under := strings.CutPrefix(root, mv.root+"/")
	return mv.to + rest, under
}

// followCommit is the commit c is now, and whether its chain of moves
// loops, stopping where it does.
func (m Moves) followCommit(c Commit) (Commit, bool) {
	seen := map[Commit]bool{c: true}
	for {
		next, moved := m.commits[c]
		if !moved {
			return c, false
		}
		if seen[next] {
			return next, true
		}
		seen[next] = true
		c = next
	}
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
