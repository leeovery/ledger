package record

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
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
	return nonNil(placedForm(e.To))
}

// placedForm is the problem with to, a path a move names, if there is one:
// it is a file Ledger places, or a folder of them, which the record names
// by a name or a number, never by a path (D8c446).
func placedForm(to string) error {
	root, _ := EvidencePath(to)
	p, inLedger := strings.CutPrefix(root, Dir+"/")
	n, isReport := ReportNumber(path.Base(p))
	spec, isSpec := SpecNameOf(to)
	switch {
	case !inLedger:
		return nil
	case isSpec:
		return fmt.Errorf("to %s is a spec, which Ledger places: name it in an entry's specs, as %s, never by a path", to, spec)
	case path.Dir(p) == ResearchDir && isReport:
		return fmt.Errorf("to %s is the file of research report %s, which Ledger places: name the report, as %s", to, ReportID(n), ReportID(n))
	case within(p, ResearchDir):
		return fmt.Errorf("to %s is in %s/, where Ledger places research reports: name a report by its id, as R8", to, ResearchDir)
	case within(p, SessionsDir):
		return fmt.Errorf("to %s is in %s/, where Ledger places session files, which a move never names", to, SessionsDir)
	case within(p, SpecsDir):
		return fmt.Errorf("to %s is in %s/, where Ledger places specs, which an entry names in its specs", to, SpecsDir)
	}
	return nil
}

// within reports whether p, a path from .ledger/, is dir or lies under it.
func within(p, dir string) bool {
	return p == dir || strings.HasPrefix(p, dir+"/")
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
// record before it, as add judges it: it moves what some line's evidence or
// commits stand at, once the moves before it are followed, and a path's to
// is there. Its form is Places' to judge, so a move not in its form is
// judged no further; whether the repository holds a commit's to is
// resolveCommits'.
func (s *State) moving(ctx context.Context, l Line, files Files, reports Reports) []error {
	e := l.Entry
	if e.Type != TypeMoved || len(movedForm(e)) > 0 {
		return nil
	}
	var err error
	switch {
	case e.Commit != "" && !s.namesCommit(e.Commit):
		err = fmt.Errorf("commit %s changes nothing: no entry's commits stand at it now", e.Commit)
	case e.Commit != "":
	case !s.namesPath(e.Path):
		err = fmt.Errorf("path %s changes nothing: no entry's evidence stands at it now%s", e.Path, underIt(e.Path))
	default:
		err = arrival(ctx, e.To, files, reports)
	}
	if err != nil {
		return []error{l.refuse(err)}
	}
	return nil
}

// underIt words a folder's paths, after what names the folder.
func underIt(p string) string {
	if isFolder(p) {
		return ", nor at any path under it"
	}
	return ""
}

// arrival is the problem with to, where a path moves, if there is one: a
// research report the record lacks, or a path the working tree lacks.
func arrival(ctx context.Context, to string, files Files, reports Reports) error {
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
	return nil
}

// namesPath reports whether some line's evidence stands at p now, or under
// it, where p is a folder.
func (s *State) namesPath(p string) bool {
	root, _ := EvidencePath(p)
	mv := pathMove{from: p, root: root}
	return slices.ContainsFunc(s.lines, func(l Line) bool {
		return slices.ContainsFunc(s.moves.Evidence(l.Entry), func(v Moved) bool {
			_, moves := mv.apply(v.Now)
			return moves
		})
	})
}

// namesCommit reports whether some line's commits stand at c now.
func (s *State) namesCommit(c Commit) bool {
	return slices.ContainsFunc(s.lines, func(l Line) bool {
		return slices.ContainsFunc(s.moves.Commits(l.Entry), func(v Moved) bool { return v.Now == string(c) })
	})
}

// wentTo is found, the problems with a new entry's evidence, each saying
// where a move took evidence the working tree lacks, where one did: a path
// a move left is cited again only once a file is there again.
func (m Moves) wentTo(found []error) []error {
	out := slices.Clone(found)
	for i, err := range out {
		absent, ok := errors.AsType[*AbsentEvidenceError](err)
		if !ok {
			continue
		}
		if to := m.path(absent.Evidence.Recorded, beforeEvery); to != absent.Evidence.Recorded {
			out[i] = Line{}.refuse(fmt.Errorf("%w; a move took it to %s: name that, where it is now", absent, to))
		}
	}
	return out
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
