package check

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// role is what a ref is to the subject.
type role int

const (
	atHead      role = iota // HEAD, which the subject adds to only at the end of each file
	atMergeHead             // HEAD while a merge is under way
	atMerge                 // MERGE_HEAD, the branch a merge under way joins
	atDefault               // the default branch, or its merge base with the subject
)

// head reports whether the ref is HEAD, a merge under way or not.
func (r role) head() bool { return r == atHead || r == atMergeHead }

// ref is a commit whose text the subject must keep: HEAD, the branch a merge
// under way joins, or what the default branch holds of it.
type ref struct {
	name   string // as a finding names it
	tree   fs.FS
	role   role
	advice string // what a finding says to do, where the subject doesn't keep it
}

func headRef(tree fs.FS) ref {
	return ref{name: "HEAD", tree: tree, role: atHead, advice: "put HEAD's text back"}
}

// mergingHeadRef is HEAD while a merge is under way, whose lines the merge
// keeps, as git's union rule may put the merged branch's among them.
func mergingHeadRef(tree fs.FS) ref {
	return ref{name: "HEAD", tree: tree, role: atMergeHead, advice: "put HEAD's text back"}
}

// head is HEAD to the subject, where no MERGE_HEAD says a merge is under
// way: of a merge git made, which writes MERGE_HEAD only once its hook has
// passed, HEAD's lines are kept wherever the merge put them.
func (s Subject) head(tree fs.FS) ref {
	if s.merge {
		return mergingHeadRef(tree)
	}
	return headRef(tree)
}

func mergeRef(tree fs.FS) ref {
	return ref{name: "the branch being merged", tree: tree, role: atMerge, advice: "put the merged branch's text back"}
}

func defaultRef(tree fs.FS, branch string) ref {
	return ref{name: branch, tree: tree, role: atDefault, advice: "put " + branch + "'s text back"}
}

// lineage is what the subject keeps: the text its refs hold.
type lineage struct {
	refs      []ref
	onDefault bool // a commit the default branch holds, which adds nothing of its own
	// mending is a log HEAD holds, with the branch a merge under way joins,
	// that holds two entries with one id: a clash, mended by hand (D121),
	// so the subject's log is held to the default branch's text alone.
	mending bool
}

// held reports whether a file is one whose committed text a subject keeps:
// the settings, the log, a session file, or a frozen file.
func held(f string, s settings.Settings) bool {
	return f == settings.File || f == project.LogPath || project.IsSession(f) || project.Freezes(s, f)
}

// heldPaths are where the held files are: the settings, .ledger/, and the
// frozen files beyond it.
func heldPaths(s settings.Settings) []string {
	return append([]string{settings.File, project.Dir}, project.OutsideDir(s.Frozen)...)
}

// lineageOf is what the subject keeps, by its project p, read by the
// settings it holds. The working tree and the index keep HEAD's text, and
// during a merge the merged branch's too. Each keeps the default branch's
// text where it meets each of the default branch's refs, and a pushed tip
// of the default branch what the remote held of it, each commit's text
// opened with the keys of its own time where p or the commit's own settings
// keep the record encrypted. A subject with nothing committed before it
// keeps nothing.
func lineageOf(ctx context.Context, rd *reader, p project.Project, subject Subject, tip string) (lineage, error) {
	if tip == "" {
		return lineage{}, nil
	}
	repo, s := rd.repo, p.Settings
	paths, want := heldPaths(s), func(f string) bool { return held(f, s) }
	treeOf := func(commit string) (git.Tree, error) {
		t, err := repo.CommitTree(ctx, commit, paths, want)
		if err != nil {
			return git.Tree{}, err
		}
		return rd.opened(ctx, p, commit, t)
	}
	d, err := repo.DefaultBranch(ctx)
	if err != nil {
		return lineage{}, err
	}
	bases, err := repo.DefaultBases(ctx, d, tip)
	if err != nil {
		return lineage{}, err
	}
	var l lineage
	if subject.isCommit() {
		if l.onDefault, err = onDefault(ctx, repo, d, bases, tip); err != nil {
			return lineage{}, err
		}
	} else {
		if l.refs, err = headRefs(ctx, repo, treeOf, tip, subject); err != nil {
			return lineage{}, err
		}
		if l.mending, err = clashing(l.refs, p.Rules().Kinds); err != nil {
			return lineage{}, err
		}
	}
	defaults, err := defaultRefs(treeOf, bases, tip)
	if err != nil {
		return lineage{}, err
	}
	pushed, err := pushedRefs(ctx, repo, treeOf, subject.push)
	if err != nil {
		return lineage{}, err
	}
	l.refs = slices.Concat(l.refs, defaults, pushed)
	return l, nil
}

// headRefs are HEAD, and during a merge the branch being merged.
func headRefs(ctx context.Context, repo git.Repo, treeOf func(string) (git.Tree, error), tip string, s Subject) ([]ref, error) {
	head, err := treeOf(tip)
	if err != nil {
		return nil, err
	}
	merged, merging, err := repo.Commit(ctx, "MERGE_HEAD")
	if err != nil || !merging {
		return []ref{s.head(head)}, err
	}
	tree, err := treeOf(merged)
	if err != nil {
		return nil, err
	}
	return []ref{mergingHeadRef(head), mergeRef(tree)}, nil
}

// clashing reports whether the logs refs hold, HEAD's and the merged
// branch's together, hold two entries with one id, read as ParseLog reads
// a log, so a line both hold is one entry. Logs that don't parse hold no
// clash to mend.
func clashing(refs []ref, ks record.Kinds) (bool, error) {
	var logs []byte
	for _, rf := range refs {
		log, err := read(rf.tree, project.LogPath)
		if err != nil {
			return false, err
		}
		logs = append(logs, log.data...)
		if len(logs) > 0 && logs[len(logs)-1] != '\n' {
			logs = append(logs, '\n')
		}
	}
	lines, err := record.ParseLog(logs, ks)
	return err == nil && record.Clashes(lines, ks), nil
}

// defaultRefs are what the subject keeps of the default branch: its text
// at each of bases, where tip meets each of its refs. Each commit is kept
// once, and tip, which keeps itself, not at all.
func defaultRefs(treeOf func(string) (git.Tree, error), bases []git.Branch, tip string) ([]ref, error) {
	var refs []ref
	kept := []string{tip}
	for _, base := range bases {
		if slices.Contains(kept, base.Commit) {
			continue
		}
		kept = append(kept, base.Commit)
		tree, err := treeOf(base.Commit)
		if err != nil {
			return nil, err
		}
		refs = append(refs, defaultRef(tree, base.Name))
	}
	return refs, nil
}

// pushedRefs are what the remote holds of the default branch where push
// replaces it, so a pushed tip of the default branch keeps it, and pushed
// history can't be rewritten; none for any other push, or none.
func pushedRefs(ctx context.Context, repo git.Repo, treeOf func(string) (git.Tree, error), push *Push) ([]ref, error) {
	if push == nil {
		return nil, nil
	}
	held, err := HeldRef(ctx, repo, push.Remote)
	if err != nil || !push.Held(held) {
		return nil, err
	}
	name := strings.TrimPrefix(held, "refs/heads/")
	commit, ok, err := repo.Commit(ctx, push.Tip)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%s holds %s at %s, which this clone hasn't fetched: fetch, then push again", push.Remote, name, push.Tip)
	}
	tree, err := treeOf(commit)
	if err != nil {
		return nil, err
	}
	return []ref{defaultRef(tree, push.Remote+"/"+name)}, nil
}

// onDefault reports whether the default branch holds tip: one of bases
// is tip, or, where no remote branch holds the default branch yet, its
// local branch does, checked out or not.
func onDefault(ctx context.Context, repo git.Repo, d git.DefaultBranch, bases []git.Branch, tip string) (bool, error) {
	if slices.ContainsFunc(bases, func(b git.Branch) bool { return b.Commit == tip }) {
		return true, nil
	}
	if d.Unshared.Commit == "" {
		return false, nil
	}
	return repo.IsAncestor(ctx, tip, d.Unshared.Commit)
}

// heldLines are the lines of the subject's log, in tree, by number from 1,
// that a ref of the lineage holds, wherever git's union rule put them: a
// line whose text no ref holds is the subject's own. A commit the default
// branch holds holds every line it has.
func heldLines(tree fs.FS, l lineage) (map[int]bool, error) {
	now, err := read(tree, project.LogPath)
	if err != nil {
		return nil, err
	}
	committed := make(map[string]bool)
	for _, rf := range l.refs {
		old, err := read(rf.tree, project.LogPath)
		if err != nil {
			return nil, err
		}
		for _, line := range lineTexts(old.data) {
			committed[line] = true
		}
	}
	lines := make(map[int]bool)
	for i, line := range lineTexts(now.data) {
		if l.onDefault || committed[line] {
			lines[i+1] = true
		}
	}
	return lines, nil
}

// lineTexts are text's lines, each without its line break.
func lineTexts(text []byte) []string {
	var out []string
	for line := range bytes.Lines(text) {
		out = append(out, string(bytes.TrimSuffix(bytes.TrimSuffix(line, []byte("\n")), []byte("\r"))))
	}
	return out
}

// rule is how a file keeps the text a ref holds, and what it says where it
// doesn't.
type rule struct {
	// kept reports whether now keeps old, and where it doesn't, the line of
	// now, from 1, where it stops.
	kept func(now, old []byte) (bool, int)
	says string
}

// ruleFor is the rule the file f keeps rf's text by. The log and a session
// file are only ever added to: at their end, where rf is HEAD with no merge
// under way; anywhere, each line of rf's kept in order, where rf is a side
// of a merge or the default branch's text, as git's union rule merges them
// (D121).
func ruleFor(f string, s settings.Settings, rf ref) rule {
	switch {
	case project.Freezes(s, f):
		return rule{kept: unchanged, says: "a frozen file never changes once committed"}
	case f == settings.File:
		return rule{kept: func(_, _ []byte) (bool, int) { return true, 0 }, says: "a project set up for Ledger stays set up"}
	}
	what := "a session file"
	if f == project.LogPath {
		what = "the log"
	}
	if rf.role == atHead {
		return rule{kept: addedAtEnd, says: what + " is only ever added to, at its end"}
	}
	return rule{kept: linesKept, says: what + " is only ever added to: a line committed never changes or goes"}
}

// unchanged reports whether now is old.
func unchanged(now, old []byte) (bool, int) {
	return bytes.Equal(now, old), record.FirstDifference(now, old)
}

// addedAtEnd reports whether now is old, added to only at its end: after its
// last line, so where old's last line has no line break, now is old or adds
// one first.
func addedAtEnd(now, old []byte) (bool, int) {
	ok := bytes.HasPrefix(now, old) &&
		(len(old) == 0 || old[len(old)-1] == '\n' || len(now) == len(old) || now[len(old)] == '\n')
	return ok, record.FirstDifference(now, old)
}

// linesKept reports whether now holds each of old's lines, in old's order,
// lines of its own anywhere among them; where it doesn't, the line of now
// after the last of old's it found in order, or its last.
func linesKept(now, old []byte) (bool, int) {
	have, want := lineTexts(now), lineTexts(old)
	found := 0
	for _, line := range want {
		at := slices.Index(have[found:], line)
		if at < 0 {
			return false, max(1, min(found+1, len(have)))
		}
		found += at + 1
	}
	return true, 0
}

// keeps are the problems with what the subject, tree, makes of the text the
// lineage holds: the log and each session file must keep it, as ruleFor
// says, and a frozen file must be as it was. A file only the subject holds
// is new, and free.
func keeps(tree fs.FS, l lineage, s settings.Settings) ([]Finding, error) {
	files, err := heldFiles(l.refs, s)
	if err != nil {
		return nil, err
	}
	var problems []Finding
	for _, f := range files {
		problem, err := keptBy(tree, f, l, s)
		if err != nil {
			return nil, err
		}
		if problem != nil {
			problems = append(problems, *problem)
		}
	}
	return problems, nil
}

// blankLines are the problems of the subject's log, in tree, having a blank
// line: the log is one JSON object a line. A blank line a ref of the
// lineage holds at the same line is committed, and can't be taken out, so
// only a new one is refused.
func blankLines(tree fs.FS, l lineage) ([]Finding, error) {
	now, err := read(tree, project.LogPath)
	if err != nil || !now.ok {
		return nil, err
	}
	committed := make(map[int]bool)
	for _, rf := range l.refs {
		old, err := read(rf.tree, project.LogPath)
		if err != nil {
			return nil, err
		}
		for _, n := range blanks(old.data) {
			committed[n] = true
		}
	}
	var problems []Finding
	for _, n := range blanks(now.data) {
		if !committed[n] {
			problems = append(problems, Finding{File: project.LogPath, Line: n, Text: "a blank line: the log is one JSON object a line, so take it out"})
		}
	}
	return problems, nil
}

// blanks are the lines of log, from 1, that hold nothing but white space.
func blanks(log []byte) []int {
	var found []int
	n := 0
	for line := range bytes.Lines(log) {
		n++
		if len(bytes.TrimSpace(line)) == 0 {
			found = append(found, n)
		}
	}
	return found
}

// heldFiles are the held files any ref holds, the log first, then the rest
// by path.
func heldFiles(refs []ref, s settings.Settings) ([]string, error) {
	var files []string
	for _, rf := range refs {
		err := fs.WalkDir(rf.tree, ".", func(f string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && held(f, s) {
				files = append(files, f)
			}
			return err
		})
		if err != nil {
			return nil, fmt.Errorf("list what %s holds: %w", rf.name, err)
		}
	}
	notLog := func(f string) bool { return f != project.LogPath }
	slices.SortFunc(files, func(a, b string) int {
		return cmp.Or(compareBool(notLog(a), notLog(b)), cmp.Compare(a, b))
	})
	return slices.Compact(files), nil
}

// compareBool orders false before true.
func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

// text is a file's text in tree, and whether tree holds it.
type text struct {
	data []byte
	ok   bool
}

func read(tree fs.FS, f string) (text, error) {
	data, err := fs.ReadFile(tree, f)
	if errors.Is(err, fs.ErrNotExist) {
		return text{}, nil
	}
	if err != nil {
		return text{}, err
	}
	return text{data: data, ok: true}, nil
}

// keptBy is the problem with the subject's f, if there is one: the first ref
// whose text it doesn't keep, by the rule ruleFor gives under the settings
// s. Where the subject keeps the default branch's text and HEAD doesn't,
// HEAD broke it and the subject puts it back, so HEAD isn't held against it.
// While a clash is mended, the log is held to the default branch's text
// alone.
func keptBy(tree fs.FS, f string, l lineage, s settings.Settings) (*Finding, error) {
	now, err := read(tree, f)
	if err != nil {
		return nil, err
	}
	refs := l.refs
	if f == project.LogPath && l.mending {
		refs = slices.DeleteFunc(slices.Clone(refs), func(rf ref) bool { return rf.role != atDefault })
	}
	olds := make([]text, len(refs))
	var head *text
	for i, rf := range refs {
		if olds[i], err = read(rf.tree, f); err != nil {
			return nil, err
		}
		if rf.role.head() {
			head = &olds[i]
		}
	}
	keepsOld := func(t, old text, rf ref) bool {
		if !old.ok {
			return true
		}
		ok, _ := ruleFor(f, s, rf).kept(t.data, old.data)
		return t.ok && ok
	}
	restored := false
	for i, rf := range refs {
		if rf.role == atDefault && head != nil && keepsOld(now, olds[i], rf) && !keepsOld(*head, olds[i], rf) {
			restored = true
		}
	}
	for i, rf := range refs {
		if (restored && rf.role.head()) || keepsOld(now, olds[i], rf) {
			continue
		}
		r := ruleFor(f, s, rf)
		if !now.ok {
			return &Finding{File: f, Text: fmt.Sprintf("removed, though %s holds it: %s", rf.name, r.says)}, nil
		}
		_, line := r.kept(now.data, olds[i].data)
		return &Finding{File: f, Line: line, Text: fmt.Sprintf("changes what %s holds: %s; %s", rf.name, r.says, rf.advice)}, nil
	}
	return nil, nil
}
