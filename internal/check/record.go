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
	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// judged is what a check found in the subject's own files.
type judged struct {
	problems []Finding
	reports  []Finding
}

// judge judges the record as the subject holds it: the log replays; each
// entry's said and cites are in a place's form, naming a session file's
// section or a heading in a frozen file, and the ids it names exist; from
// format 7, every line names only the people the people file lists; each
// line the subject adds names only the people and contacts the settings
// know now, one who has left among them, as only add holds a new entry to
// those still on the project; no session file uses a heading twice;
// from format 7, each file under sessions/ is a session file, named for the
// id of one of the people listed, no live spec is named as a built spec is,
// and no two research reports have one number, as fileProblems says; and
// each page cites only what is in force or open.
// It reports a heading, the evidence path of an entry in force or a research report the
// log names that the subject lacks, which add refuses as a line is written,
// but a file deleted or a rebase can make true of any line; a commit an
// entry in force names that the repository doesn't hold, or, on a decision
// naming specs, that holds none of them; a research report a page cites
// that the subject lacks; an entry of the settings' pages that matches no
// file; and a page past its limit.
func judge(ctx context.Context, v subjectView) (judged, error) {
	files := project.NewFiles(v.tree, v.p.Settings, v.holdings)
	pages, err := readPages(ctx, v.tree, v.holdings, v.p.Pages())
	if err != nil {
		return judged{}, err
	}
	var j judged
	j.reports = append(pages.reports, pageLengths(pages.read, v.p.Settings)...)
	named, err := fileProblems(v)
	if err != nil {
		return judged{}, err
	}
	state, reports, l, err := judgeLog(ctx, v, files)
	if err != nil {
		return judged{}, err
	}
	j.reports = append(j.reports, l.missing...)
	j.problems = slices.Concat(l.problems, named)
	if state != nil {
		cited := citations(pages.read, state, reports)
		j.problems = append(j.problems, cited.problems...)
		j.reports = append(j.reports, cited.reports...)
	}
	return j, nil
}

// logJudged is what judging the log found: its problems, and what it names
// beside the log that the subject or the repository lacks.
type logJudged struct {
	problems []Finding
	missing  []Finding
}

// judgeLog judges the subject's log and what its entries name, holding
// every line, from format 7, to the people the people file lists, as a
// person's line never goes (D3nyz2), and each line the subject adds, as
// ifAdded says, to the people and contacts its rules know now, and who
// speaks: a line naming one who has left passes, as a branch of theirs
// merges after they leave. It gives the record replayed, or nil where it
// doesn't replay, and the research reports.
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
	texts := record.LineTexts(log.data)
	var j logJudged
	listed := !beforePeople(v.format)
	for _, l := range lines {
		j.problems = append(j.problems, logProblems(record.Places(l, files.Frozen)...)...)
		if unlisted, ok := errors.AsType[*record.UnlistedError](rules.EnsureListed(l.Entry)); listed && ok {
			j.problems = append(j.problems, Finding{File: project.LogPath, Line: l.Num, Text: unlisted.Error() + "; " + unlisted.Fix()})
			continue
		}
		var refused []error
		if err := rules.EnsurePeople(l.Entry); err != nil {
			refused = append(refused, &record.LineError{Num: l.Num, Err: err})
		}
		found, err := v.ifAdded(l, texts[l.Num-1], refused)
		if err != nil {
			return nil, record.Reports{}, logJudged{}, err
		}
		j.problems = append(j.problems, found...)
	}
	state, err := record.Replay(lines, rules)
	moves := record.MovesOf(lines)
	// A log that doesn't replay can't say which entries are in force, so
	// each one's evidence and commits are looked for.
	missing := func(l record.Line) []error { return record.Missing(ctx, l, files, reports, moves) }
	tested := record.CommitsTested
	if err == nil {
		missing, tested = func(l record.Line) []error { return state.Missing(ctx, l, files, reports) }, state.CommitsTested
	}
	var absent []error
	for _, l := range lines {
		absent = append(absent, missing(l)...)
	}
	absent, hintErr := renamed(ctx, absent, v)
	if hintErr != nil {
		return nil, record.Reports{}, logJudged{}, hintErr
	}
	j.missing = append(j.missing, logProblems(absent...)...)
	commits, commitErr := commitReports(ctx, tested(lines), moves, files)
	if commitErr != nil {
		return nil, record.Reports{}, logJudged{}, commitErr
	}
	j.missing = append(j.missing, commits...)
	if err != nil {
		found, err := unreplayed(err, log.data, v)
		j.problems = append(j.problems, found)
		return nil, record.Reports{}, j, err
	}
	for _, l := range lines {
		j.problems = append(j.problems, logProblems(state.References(l)...)...)
		found, err := v.ifAdded(l, texts[l.Num-1], state.Speaks(l))
		if err != nil {
			return nil, record.Reports{}, logJudged{}, err
		}
		j.problems = append(j.problems, found...)
	}
	return state, reports, j, nil
}

// commitReports are what the check reports of the commits the entries on
// lines name, lines a check tests, each where moves says it is now, as
// Unheld finds them: in a shallow clone, which lacks commits older than it
// fetched, one report that they can't be tested there in place of any, and
// where git fails to answer, one report naming its error; and nothing,
// asking git nothing, where lines are none.
func commitReports(ctx context.Context, lines []record.Line, moves record.Moves, files project.Files) ([]Finding, error) {
	if len(lines) == 0 {
		return nil, nil
	}
	shallow, err := files.Shallow(ctx)
	switch {
	case err != nil:
		return nil, err
	case shallow:
		return []Finding{{File: project.LogPath, Text: shallowClone}}, nil
	}
	unheld, err := record.Unheld(ctx, lines, moves, files)
	if err != nil && ctx.Err() == nil {
		// git can fail to answer, as a partial clone offline does, fetching
		// a spec to test it: commits never block, so as in a shallow clone,
		// that is one report.
		return []Finding{{File: project.LogPath, Text: err.Error()}}, nil
	}
	return logProblems(unheld...), err
}

// shallowClone is the check's one report of the commits the record names,
// in a shallow clone.
const shallowClone = "this repository is a shallow clone, which lacks the commits older than it fetched, " +
	"so the commits the record names can't be tested here; git fetch --unshallow fetches the rest of its history"

// ifAdded are refused, the refusals of the subject's line l, whose text is
// text, as findings, where the subject adds l: none where a ref holds it,
// or a commit before the format the subject is at held it, which is asked
// only of a line a rule refuses, as it asks git.
func (v subjectView) ifAdded(l record.Line, text string, refused []error) ([]Finding, error) {
	if len(refused) == 0 || v.held[l.Num] {
		return nil, nil
	}
	if v.lineage.earlier != nil {
		earlier, err := v.lineage.earlier()
		if err != nil || earlier[text] {
			return nil, err
		}
	}
	return logProblems(refused...), nil
}

// unreplayed is why the log, text, the subject v's, doesn't replay, on its
// line, with how to mend two entries with one id where that's why. Where
// the two are one entry, as it was and as format 9's one-off migration
// rewrote it, as migrate.Rewrites reads them by v's kinds, a merge or a
// rebase across the migration kept both, and the older goes, as
// rewrittenTwice says. Of two other such entries, it names the one to
// change: the later, unless the default branch, as v's lineage reads it,
// holds the later and not the first. Where it holds both, a clash that
// reached it past the hooks, the mend skips them too.
func unreplayed(err error, text []byte, v subjectView) (Finding, error) {
	found := logProblems(err)[0]
	dup, ok := errors.AsType[*record.DuplicateIDError](err)
	if !ok {
		return found, nil
	}
	lines := record.LineTexts(text)
	if twice, ok := rewrittenTwice(dup, found.Line, lines, v.p.Rules().Kinds, v.at); ok {
		return twice, nil
	}
	held, err := v.lineage.defaultLines()
	if err != nil {
		return Finding{}, err
	}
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

// rewrittenTwice is the problem with dup, the id of line at and of an
// earlier one, of lines, where the two are one entry as it was and as format
// 9's one-off migration rewrote it: a merge of the migration into a branch
// made before it, or of such a branch, or a rebase of the migration onto
// one, as a pull with rebase makes, where the branch's lines touch those
// the migration rewrote, as git's union rule keeps both. It is found on the
// older line, and says to keep the rewritten one where the older stood, in
// commit, where the subject is one, once it is undone, as undoCommit says;
// false where the two are not one entry so.
func rewrittenTwice(dup *record.DuplicateIDError, at int, lines []string, ks record.Kinds, commit string) (Finding, bool) {
	first, later := dup.First, at
	older, rewritten := first, later
	switch {
	case migrate.Rewrites(lines[first-1], lines[later-1], ks):
	case migrate.Rewrites(lines[later-1], lines[first-1], ks):
		older, rewritten = later, first
	default:
		return Finding{}, false
	}
	mend := fmt.Sprintf("delete this line, keeping line %d", rewritten)
	if older < rewritten {
		mend = fmt.Sprintf("move line %d here, in place of this line, so the rewritten line stands where the older stood", rewritten)
	}
	if commit != "" {
		mend = undoCommit(commit) + ", then " + mend + ", and commit again"
	}
	return Finding{File: project.LogPath, Line: older, Text: fmt.Sprintf(
		"is %s as it was before format 9's one-off migration rewrote it, as line %d holds it: a merge or a rebase across the migration kept both; %s", dup.ID, rewritten, mend)}, true
}

// undoCommit is how to undo commit, made, so its log can be mended and
// committed again: a later commit that mends it would change lines a
// commit holds, which the log never does.
func undoCommit(commit string) string {
	return "a later commit can't mend it, so undo it and any after it before they're pushed, keeping their changes, with git reset --soft '" + commit + "^'"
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

// fileProblems are the problems with the record's files in v: each heading
// a session file uses twice, and the problems with their names, as
// nameProblems finds them.
func fileProblems(v subjectView) ([]Finding, error) {
	var problems []Finding
	for _, s := range project.SessionFiles(v.tree.Files()).Sessions {
		repeated, err := sessionHeadings(v.tree, project.SessionFile(s))
		if err != nil {
			return nil, err
		}
		problems = append(problems, repeated...)
	}
	return append(problems, nameProblems(v)...), nil
}

// nameProblems are the problems with the names of the record's files in v,
// which stay plain on an encrypted record, so are judged on a machine no
// key of which opens it: from format 7, each file under sessions/ outside
// the layout, by year, month and a person's id, each session file of an id
// the people file doesn't list, each live spec named as a built spec is,
// and each research report sharing its number. A commit before format 7,
// read through the migrations, keeps the files its own format let it hold,
// such as a note under sessions/, so it is held to none of them, as
// accessFindings holds its access files to none.
func nameProblems(v subjectView) []Finding {
	if beforePeople(v.format) {
		return nil
	}
	folder := project.SessionFiles(v.tree.Files())
	return slices.Concat(outsideLayout(folder.Outside), unlistedSessions(folder.Sessions, v.p.Rules().People), specNames(v.tree), sharedReports(v.tree))
}

// unlistedSessions are the problems with sessions, those under sessions/,
// whose person people don't list, as a line taken out by hand leaves them:
// a person's line never goes, as leaving marks it, and their session files
// stay theirs (D3nyz2).
func unlistedSessions(sessions record.Sessions, people record.People) []Finding {
	var problems []Finding
	for _, s := range sessions {
		if people.Has(s.Person) {
			continue
		}
		problems = append(problems, Finding{File: project.SessionFile(s), Text: fmt.Sprintf(
			"is the session file of %s; %s", record.UnlistedWhy(s.Person), record.UnlistedFix(s.Person))})
	}
	return problems
}

// outsideLayout are the problems with files, those under sessions/ outside
// the layout: each is no session file.
func outsideLayout(files []string) []Finding {
	problems := make([]Finding, len(files))
	for i, f := range files {
		problems[i] = Finding{File: f, Text: fmt.Sprintf(
			"is no session file: a file under sessions/ is one person's talk on one day, at %s; move it there with git mv, named for its day and its person's id, or out of sessions/ where it holds no talk",
			record.SessionLayout)}
	}
	return problems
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

// sharedReports are the problems with the research reports in tree: each
// file after the first that one report is, naming the first, as the record
// names a report by its number alone, so they would read as one, however
// many share it.
func sharedReports(tree project.Tree) []Finding {
	var problems []Finding
	for _, r := range project.SharedReports(tree.Files()) {
		for _, f := range r.Files[1:] {
			problems = append(problems, Finding{File: f, Text: fmt.Sprintf(
				"is research report %s, as %s is: the record names a report by its number, so each number is one file's; rename all but one of them with git mv, each to a number no report has",
				r.ID, r.Files[0])})
		}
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
