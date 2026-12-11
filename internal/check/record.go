package check

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/leeovery/ledger/internal/markdown"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// judged is what a check found in the subject's own files.
type judged struct {
	problems []Finding
	reports  []Finding
}

// judge judges the record as the subject holds it: the log replays; each
// entry's said, cites and evidence are there, and what it names exists; no
// session file uses a heading twice; and each page cites only what is in
// force or open. It reports a page past the settings' page_limit, and, while
// a rebase is under way, two entries with one id, which renumber gives ids
// of their own once it has finished.
func judge(v subjectView) (judged, error) {
	ledger, err := fs.Sub(v.tree, project.Dir)
	if err != nil {
		return judged{}, err
	}
	files := project.NewFiles(ledger, v.p.Settings)
	pages, err := readPages(v.tree, v.p.Pages())
	if err != nil {
		return judged{}, err
	}
	var j judged
	j.reports = pageLengths(pages, v.p.Settings.PageLimit)
	headings, err := sessionHeadings(v.tree)
	if err != nil {
		return judged{}, err
	}
	state, reports, l, err := judgeLog(v.tree, files, v.p.Rules())
	if err != nil {
		return judged{}, err
	}
	if l.clash != nil && v.rebasing {
		j.reports = append(j.reports, l.clash.waits)
	} else if l.clash != nil {
		l.problems = append(l.problems, l.clash.refused)
	}
	j.problems = append(l.problems, headings...)
	if state != nil {
		j.problems = append(j.problems, citations(pages, state, reports)...)
	}
	return j, nil
}

// logJudged is what judging the log found: its problems, and apart from
// them, two entries with one id, which a rebase under way makes.
type logJudged struct {
	problems []Finding
	clash    *clash
}

// clash is two entries with one id: refused, or while a rebase is under
// way, waiting for renumber once it has finished.
type clash struct {
	refused, waits Finding
}

// judgeLog judges the log and what its entries name. It gives the record
// replayed, or nil where it doesn't replay, and the research reports.
func judgeLog(tree fs.FS, files project.Files, rules record.Rules) (*record.State, record.Reports, logJudged, error) {
	log, err := read(tree, project.LogPath)
	if err != nil {
		return nil, record.Reports{}, logJudged{}, err
	}
	lines, err := record.ParseLog(log.data, rules.Kinds)
	if err != nil {
		return nil, record.Reports{}, logJudged{problems: logProblems(err)}, nil
	}
	var j logJudged
	for _, l := range lines {
		j.problems = append(j.problems, logProblems(record.Locations(l, files)...)...)
		j.problems = append(j.problems, evidence(tree, l)...)
	}
	state, err := record.Replay(lines, rules)
	if err != nil {
		return nil, record.Reports{}, j.unreplayed(err), nil
	}
	reports, err := files.Reports()
	if err != nil {
		return nil, record.Reports{}, logJudged{}, err
	}
	for _, l := range lines {
		j.problems = append(j.problems, logProblems(state.References(l, reports)...)...)
	}
	return state, reports, j, nil
}

// unreplayed is j with why the log doesn't replay: two entries with one id
// as its clash, anything else among its problems.
func (j logJudged) unreplayed(err error) logJudged {
	found := logProblems(err)
	dup, ok := errors.AsType[*record.DuplicateIDError](err)
	if !ok {
		j.problems = append(j.problems, found...)
		return j
	}
	waits := found[0]
	waits.Text = fmt.Sprintf("%s is already the id of line %d: a rebase is under way, and once it has finished, "+
		"ledger renumber gives the branch's own entries the next free ids", dup.ID, dup.First)
	j.clash = &clash{refused: found[0], waits: waits}
	return j
}

// logProblems are the record's refusals as findings, each on its line of
// the log.
func logProblems(errs ...error) []Finding {
	out := make([]Finding, len(errs))
	for i, err := range errs {
		out[i] = Finding{File: project.LogPath, Text: err.Error()}
		if l, ok := errors.AsType[*record.LineError](err); ok {
			out[i] = Finding{File: project.LogPath, Line: l.Num, Text: l.Err.Error()}
		}
	}
	return out
}

// evidence are the problems with the evidence the entry on line l gives: each
// path in the repository is there. A path from the home folder, an absolute
// one, a web address or one climbing out of the repository is outside it,
// and isn't checked.
func evidence(tree fs.FS, l record.Line) []Finding {
	var problems []Finding
	for _, e := range l.Entry.Evidence {
		p, ok := inRepository(e)
		if !ok {
			continue
		}
		_, err := fs.Stat(tree, p)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			problems = append(problems, Finding{File: project.LogPath, Line: l.Num, Text: fmt.Sprintf("evidence %s does not exist", e)})
		case err != nil:
			problems = append(problems, Finding{File: project.LogPath, Line: l.Num, Text: fmt.Sprintf("evidence %s can't be read: %v", e, err)})
		}
	}
	return problems
}

// inRepository is evidence's path from the repository's root, read from
// .ledger/, and whether it is in the repository.
func inRepository(e string) (string, bool) {
	if e == "" || strings.HasPrefix(e, "~") || path.IsAbs(e) || strings.Contains(e, "://") {
		return "", false
	}
	p := path.Join(project.Dir, e)
	return p, p != ".." && !strings.HasPrefix(p, "../")
}

// sessionHeadings are the headings each session file uses twice: a said
// names a session file's heading by its slug alone, so each is used once.
func sessionHeadings(tree fs.FS) ([]Finding, error) {
	files, err := project.SessionFiles(tree)
	if err != nil {
		return nil, err
	}
	var problems []Finding
	for _, f := range files {
		text, err := fs.ReadFile(tree, f)
		if err != nil {
			return nil, err
		}
		first := make(map[string]int)
		for _, h := range markdown.Headings(string(text)) {
			slug := h.Path[len(h.Path)-1]
			at, seen := first[slug]
			switch {
			case slug == "":
			case seen:
				problems = append(problems, Finding{File: f, Line: h.Line, Text: fmt.Sprintf(
					"heading %q is used again, first on line %d: a said names a session file's heading by its slug, so each is used once", slug, at)})
			default:
				first[slug] = h.Line
			}
		}
	}
	return problems, nil
}
