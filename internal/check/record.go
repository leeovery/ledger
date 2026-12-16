package check

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"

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
// entry's said and cites are in a place's form, naming a session file or a
// frozen one, and the ids it names exist; each line the subject adds names
// only the people the settings know now; no session file uses a heading
// twice; and each page cites only what is in force or open. It reports a
// heading, the evidence path of an entry in force or a research report the
// log names that the subject lacks, which add refuses as a line is written,
// but a file deleted or a rebase can make true of any line; a research
// report a page cites that the subject lacks; an entry of the settings'
// pages that matches no file; and a page past its limit.
func judge(ctx context.Context, v subjectView) (judged, error) {
	files := project.NewFiles(v.tree, v.p.Settings, v.holdings)
	pages, err := readPages(ctx, v.tree, v.holdings, v.p.Pages())
	if err != nil {
		return judged{}, err
	}
	var j judged
	j.reports = append(pages.reports, pageLengths(pages.read, v.p.Settings)...)
	headings, err := sessionHeadings(v.tree)
	if err != nil {
		return judged{}, err
	}
	state, reports, l, err := judgeLog(ctx, v.tree, files, v.p.Rules(), v.held)
	if err != nil {
		return judged{}, err
	}
	j.reports = append(j.reports, l.missing...)
	j.problems = slices.Concat(l.problems, headings)
	if state != nil {
		cited := citations(pages.read, state, reports)
		j.problems = append(j.problems, cited.problems...)
		j.reports = append(j.reports, cited.reports...)
	}
	return j, nil
}

// logJudged is what judging the log found: its problems, and what it names
// beside the log that the subject lacks.
type logJudged struct {
	problems []Finding
	missing  []Finding
}

// judgeLog judges the log and what its entries name, holding each line held
// lacks, the subject's own, to the people the rules know now. It gives the
// record replayed, or nil where it doesn't replay, and the research reports.
func judgeLog(ctx context.Context, tree fs.FS, files project.Files, rules record.Rules, held map[int]bool) (*record.State, record.Reports, logJudged, error) {
	log, err := read(tree, project.LogPath)
	if err != nil {
		return nil, record.Reports{}, logJudged{}, err
	}
	lines, err := record.ParseLog(log.data, rules.Kinds)
	if err != nil {
		return nil, record.Reports{}, logJudged{problems: logProblems(err)}, nil
	}
	reports, err := files.Reports()
	if err != nil {
		return nil, record.Reports{}, logJudged{}, err
	}
	var j logJudged
	for _, l := range lines {
		j.problems = append(j.problems, logProblems(record.Places(l, files.Frozen)...)...)
		if err := rules.EnsurePeople(l.Entry); err != nil && !held[l.Num] {
			j.problems = append(j.problems, logProblems(&record.LineError{Num: l.Num, Err: err})...)
		}
	}
	state, err := record.Replay(lines, rules)
	// A log that doesn't replay can't say which entries are in force, so
	// each one's evidence is looked for.
	missing := record.Missing
	if err == nil {
		missing = state.Missing
	}
	for _, l := range lines {
		j.missing = append(j.missing, logProblems(missing(ctx, l, files, reports)...)...)
	}
	if err != nil {
		j.problems = append(j.problems, unreplayed(err))
		return nil, record.Reports{}, j, nil
	}
	for _, l := range lines {
		j.problems = append(j.problems, logProblems(state.References(l)...)...)
	}
	return state, reports, j, nil
}

// unreplayed is why the log doesn't replay, on its line, with how to mend
// two entries with one id where that's why.
func unreplayed(err error) Finding {
	found := logProblems(err)[0]
	if dup, ok := errors.AsType[*record.DuplicateIDError](err); ok {
		found.Text += "; " + dup.Fix()
	}
	return found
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

// sessionHeadings are the headings each session file uses twice: a said
// names a session file's heading by its slug alone, so each is used once.
// Union, or a commit replayed onto a branch holding its text, repeats a
// section (D121), so the refusal says to take the later copy out, whole.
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
					"heading %q is used again, first on line %d: a said names a session file's heading by its slug, so each is used once; "+
						"where union or a replayed commit repeated the section, delete this later copy, from line %d to the next heading", slug, at, h.Line)})
			default:
				first[slug] = h.Line
			}
		}
	}
	return problems, nil
}
