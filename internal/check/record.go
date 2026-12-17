package check

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/markdown"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// judged is what a check found in the subject's own files.
type judged struct {
	problems []Finding
	reports  []Finding
}

// judge judges the record as the subject holds it: the log replays; each
// entry's said and cites are in a place's form, naming a session file's
// section or a heading in a frozen file, and the ids it names exist; each
// line the subject adds names only the people the settings know now; each
// file under sessions/ is a session file of one of the people, and none
// uses a heading twice; no live spec is named as a built spec is; and each
// page cites only what is in force or open. It reports a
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
	sessions, err := sessionProblems(v.tree, v.p.Rules().People, v.lineage)
	if err != nil {
		return judged{}, err
	}
	state, reports, l, err := judgeLog(ctx, v, files)
	if err != nil {
		return judged{}, err
	}
	j.reports = append(j.reports, l.missing...)
	j.problems = slices.Concat(l.problems, sessions, specNames(v.tree))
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

// judgeLog judges the subject's log and what its entries name, holding each
// line the subject holds of its own to the people its rules know now. It
// gives the record replayed, or nil where it doesn't replay, and the
// research reports.
func judgeLog(ctx context.Context, v subjectView, files project.Files) (*record.State, record.Reports, logJudged, error) {
	rules := v.p.Rules()
	log, err := read(v.tree, project.LogPath)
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
		if err := rules.EnsurePeople(l.Entry); err != nil && !v.held[l.Num] {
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
		found, err := unreplayed(err, log.data, v.lineage)
		j.problems = append(j.problems, found)
		return nil, record.Reports{}, j, err
	}
	for _, l := range lines {
		j.problems = append(j.problems, logProblems(state.References(l)...)...)
		if !v.held[l.Num] {
			j.problems = append(j.problems, logProblems(state.Speaks(l)...)...)
		}
	}
	return state, reports, j, nil
}

// unreplayed is why the log, text, doesn't replay, on its line, with how to
// mend two entries with one id where that's why. Of two such entries, it
// names the one to change: the later, unless the default branch, as l
// reads it, holds the later and not the first. Where it holds both, a
// clash that reached it past the hooks, the mend skips them too.
func unreplayed(err error, text []byte, l lineage) (Finding, error) {
	found := logProblems(err)[0]
	dup, ok := errors.AsType[*record.DuplicateIDError](err)
	if !ok {
		return found, nil
	}
	held, err := l.defaultLines()
	if err != nil {
		return Finding{}, err
	}
	lines := record.LineTexts(text)
	later, first := held[lines[found.Line-1]], held[lines[dup.First-1]]
	switch {
	case later && first:
		found.Text += ", and the default branch holds both; " + dup.HeldFix()
		return found, nil
	case later:
		found.Line, found.Text = dup.First, fmt.Sprintf("%s is the id of line %d too, which the default branch holds: two entries have one id", dup.ID, found.Line)
	}
	found.Text += "; " + dup.Fix()
	return found, nil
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

// sessionProblems are the problems with the files under sessions/ in tree,
// of those git would track: each outside the layout, by year, month and
// person; each of a person not among people (D2ye9r), unless the text the
// subject keeps, l, holds it, as a session file of someone since taken out
// stays theirs, as their entries do (D90); and each heading a session file
// uses twice.
func sessionProblems(tree project.Tree, people record.People, l lineage) ([]Finding, error) {
	folder := project.SessionFiles(tree.Files())
	var problems []Finding
	for _, f := range folder.Outside {
		problems = append(problems, Finding{File: f, Text: fmt.Sprintf(
			"is no session file: a file under sessions/ is one person's talk on one day, at %s; move it there with git mv, named for its day and its person's id, or out of sessions/ where it holds no talk",
			record.SessionLayout)})
	}
	for _, s := range folder.Sessions {
		f := project.SessionFile(s)
		unknown, err := unknownPerson(f, s.Person, people, l)
		if err != nil {
			return nil, err
		}
		if unknown {
			problems = append(problems, Finding{File: f, Text: fmt.Sprintf(
				"is the session file of %s, who isn't one of the project's people: a session file is named for its person's id, as %s lists them",
				s.Person, settings.PeopleFile)})
		}
		repeated, err := sessionHeadings(tree, f)
		if err != nil {
			return nil, err
		}
		problems = append(problems, repeated...)
	}
	return problems, nil
}

// unknownPerson reports whether the session file f, of who, names someone
// the people don't list, where l, the text the subject keeps, doesn't hold
// it.
func unknownPerson(f string, who record.Person, people record.People, l lineage) (bool, error) {
	if people.Has(who) {
		return false, nil
	}
	kept, err := l.holds(f)
	return !kept, err
}

// specNames are the problems with the names of the live specs in tree: a
// live spec named as a built spec is, as the record names a spec by its
// name, live or built (D2raru), so the two would read as one, the built
// one's sign-off the live one's.
func specNames(tree project.Tree) []Finding {
	var problems []Finding
	for _, f := range tree.Files() {
		if !record.IsLiveSpec(f) {
			continue
		}
		name, _ := record.SpecNameOf(strings.TrimPrefix(f, project.Dir+"/"))
		if !tree.Holds(path.Join(project.Dir, name.Built())) {
			continue
		}
		problems = append(problems, Finding{File: f, Text: fmt.Sprintf(
			"is named %s, as the built spec %s is: the record names a spec by its name, live or built, so rename this one with git mv, to a name no spec has",
			name, name.Built())})
	}
	return problems
}

// sessionHeadings are the headings the session file f uses twice: a said
// names a session file's heading by its slug alone, so each is used once.
// Union, or a commit replayed onto a branch holding its text, repeats a
// section (D121), so the refusal says to take the later copy out, whole.
func sessionHeadings(tree fs.FS, f string) ([]Finding, error) {
	text, err := fs.ReadFile(tree, f)
	if err != nil {
		return nil, err
	}
	var problems []Finding
	first := make(map[string]int)
	for _, h := range markdown.Headings(string(text)) {
		slug := h.Path[len(h.Path)-1]
		at, seen := first[slug]
		switch {
		case slug == "":
		case seen:
			problems = append(problems, Finding{File: f, Line: h.Line, Text: fmt.Sprintf(
				"heading %q is used again, first on line %d: a said names a session file's heading by its slug, so each is used once; "+
					"where union or a replayed commit repeated the section, delete this later copy, from line %d to the next heading; "+
					"delete several from the bottom up, or check again after each, because deleting one moves the lines below it", slug, at, h.Line)})
		default:
			first[slug] = h.Line
		}
	}
	return problems, nil
}
