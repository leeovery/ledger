package record

import (
	"context"
	"fmt"
	"path"
)

// movedForm are the problems with how a moved entry, e, writes what moved
// and where to: a path a commit can hold, written plainly, a folder's
// ending in /, moving to a path of its own kind, file or folder, or a
// file's to a research report's id; or a commit's full hash moving to
// another's, as add writes it. They are the line's own text, so they hold
// wherever the line is.
func movedForm(e Entry) []error {
	switch {
	case e.Type != TypeMoved:
		return nil
	case e.Commit != "":
		return nonNil(fullHashForm("commit", e.Commit), fullHashForm("to", Commit(e.To)))
	}
	if err := pathForm("path", e.Path); err != nil {
		return []error{err}
	}
	if IsReport(e.To) {
		if isFolder(e.Path) {
			return []error{fmt.Errorf("to %s is a research report, but path %s is a folder, which moves to a folder", e.To, e.Path)}
		}
		return nil
	}
	if err := pathForm("to", e.To); err != nil {
		return []error{err}
	}
	if isFolder(e.Path) != isFolder(e.To) {
		return []error{fmt.Errorf("path %s and to %s must each be a folder, ending in /, or each a file", e.Path, e.To)}
	}
	return nil
}

// pathForm is the problem with p, a moved entry's path or to, given in
// field, if there is one: it is a path from .ledger/ a commit can hold,
// below the repository's root, written plainly.
func pathForm(field, p string) error {
	plain := path.Clean(p)
	if isFolder(p) {
		plain += "/"
	}
	root, ok := EvidencePath(p)
	if !ok || plain != p || root == "." {
		return fmt.Errorf("%s must be a path from %s/ that a commit can hold, written plainly, as ../docs/access.md, "+
			"or a folder's, ending in /, as ../docs/; not %q", field, Dir, p)
	}
	return nil
}

// fullHashForm is the problem with c, a moved entry's commit or to, given
// in field, if there is one: a full hash, as add writes it.
func fullHashForm(field string, c Commit) error {
	if !fullHash.MatchString(string(c)) {
		return fmt.Errorf("%s must be a commit's full hash, as ledger add writes it, not %q", field, c)
	}
	return nil
}

// moving are the problems with the moved entry on line l, judged on the
// record before it, as add judges it: it moves what some entry's evidence
// or commits name now, its to is there, a path no move has left, and it
// closes no loop of moves. Its form is Places' to judge, so a move not in
// its form is judged no further.
func (s *State) moving(ctx context.Context, l Line, files Files, reports Reports) []error {
	e := l.Entry
	if e.Type != TypeMoved || len(movedForm(e)) > 0 {
		return nil
	}
	var err error
	if e.Commit != "" {
		err = s.movingCommit(e)
	} else {
		err = s.movingPath(ctx, e, files, reports)
	}
	if err != nil {
		return []error{l.refuse(err)}
	}
	return nil
}

// movingPath is the problem with e, a path's move, if there is one.
func (s *State) movingPath(ctx context.Context, e Entry, files Files, reports Reports) error {
	if now := s.moves.Path(e.Path); now != e.Path {
		return fmt.Errorf("path %s has moved already, to %s: a move names where a path is now", e.Path, now)
	}
	if !s.namesPath(e.Path) {
		return fmt.Errorf("path %s changes nothing: no entry's evidence names it now%s", e.Path, underIt(e.Path))
	}
	if err := s.arrival(ctx, e.To, files, reports); err != nil {
		return err
	}
	if s.loopsPath(s.moves.with(e), e.Path) {
		return fmt.Errorf("path %s to %s closes a loop of moves: following them from it would never end", e.Path, e.To)
	}
	return nil
}

// underIt words a folder's paths, after what names the folder.
func underIt(p string) string {
	if isFolder(p) {
		return ", nor any path under it"
	}
	return ""
}

// arrival is the problem with to, where a path moves, if there is one: a
// research report the record lacks, or a path the working tree lacks, or
// one a move has left.
func (s *State) arrival(ctx context.Context, to string, files Files, reports Reports) error {
	if IsReport(to) {
		if id := ID(to); !reports.Has(id.Number()) {
			return fmt.Errorf("to %s", ReportMissing(id))
		}
		return nil
	}
	root, _ := EvidencePath(to)
	why, err := files.Absent(ctx, root)
	switch {
	case err != nil:
		return fmt.Errorf("to %s can't be read: %w", to, err)
	case !why.Held():
		return fmt.Errorf("to %s %s", to, why.Words)
	}
	if now := s.moves.Path(to); now != to {
		return fmt.Errorf("to %s is a path a move has left, for %s: a path once moved from is never named again, as its moves still apply to it", to, now)
	}
	return nil
}

// namesPath reports whether some entry's evidence is at p now, or under
// it, where p is a folder.
func (s *State) namesPath(p string) bool {
	mv := newPathMove(p, "")
	for _, l := range s.lines {
		for _, ev := range l.Entry.Evidence {
			if root, ok := EvidencePath(s.moves.Path(ev)); ok {
				if _, under := mv.apply(root); under {
					return true
				}
			}
		}
	}
	return false
}

// loopsPath reports whether, under trial, following p or any entry's
// evidence through its moves would never end.
func (s *State) loopsPath(trial Moves, p string) bool {
	if _, looped := trial.followPath(p); looped {
		return true
	}
	for _, l := range s.lines {
		for _, ev := range l.Entry.Evidence {
			if _, looped := trial.followPath(ev); looped {
				return true
			}
		}
	}
	return false
}

// movingCommit is the problem with e, a commit's move, if there is one.
// Whether the repository holds its to is resolveCommits' to judge.
func (s *State) movingCommit(e Entry) error {
	if now := s.moves.Commit(e.Commit); now != e.Commit {
		return fmt.Errorf("commit %s has moved already, to %s: a move names a commit as it is now", e.Commit, now)
	}
	if !s.namesCommit(e.Commit) {
		return fmt.Errorf("commit %s changes nothing: no entry's commits name it now", e.Commit)
	}
	if _, looped := s.moves.with(e).followCommit(e.Commit); looped {
		return fmt.Errorf("commit %s to %s closes a loop of moves: following them from it would never end", e.Commit, e.To)
	}
	return nil
}

// namesCommit reports whether some entry's commits name c now.
func (s *State) namesCommit(c Commit) bool {
	for _, l := range s.lines {
		for _, named := range l.Entry.Commits {
			if s.moves.Commit(named) == c {
				return true
			}
		}
	}
	return false
}

// movedAway are the problems with the evidence of the entry on line l that
// names a path a move has left, each saying which path to name.
func (s *State) movedAway(l Line) []error {
	var found []error
	for _, ev := range l.Entry.Evidence {
		if now := s.moves.Path(ev); now != ev {
			found = append(found, l.refuse(fmt.Errorf("evidence %s names a path a move has left: name %s, where it is now", ev, now)))
		}
	}
	return found
}

// commitMovedAway is the problem with c, a commit a new entry names, if a
// move has left it, saying which commit to name.
func (m Moves) commitMovedAway(field string, c Commit) error {
	if now := m.Commit(c); now != c {
		return fmt.Errorf("%s %s names a commit a move has left, after a history rewrite: name %s, where it is now", field, c, now)
	}
	return nil
}

// nonNil are the errors among errs that aren't nil.
func nonNil(errs ...error) []error {
	var out []error
	for _, err := range errs {
		if err != nil {
			out = append(out, err)
		}
	}
	return out
}
