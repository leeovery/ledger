package check

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/renumber"
	"github.com/leeovery/ledger/internal/settings"
)

// role is what a ref is to the subject.
type role int

const (
	atHead    role = iota // HEAD, which the subject builds on
	atMerge               // MERGE_HEAD, the branch a merge under way joins
	atDefault             // the default branch, or its merge base with the subject
)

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

// mergingHeadRef is HEAD while a merge is under way, which a merge that
// doesn't keep it breaks by merging at all.
func mergingHeadRef(tree fs.FS, branch string) ref {
	return ref{name: "HEAD", tree: tree, role: atHead, advice: rebaseAdvice(branch)}
}

func mergeRef(tree fs.FS, branch string) ref {
	return ref{name: "the branch being merged", tree: tree, role: atMerge, advice: rebaseAdvice(branch)}
}

func defaultRef(tree fs.FS, branch string) ref {
	return ref{name: branch, tree: tree, role: atDefault, advice: "put " + branch + "'s text back"}
}

func rebaseAdvice(branch string) string {
	return "a design branch rebases onto " + branch + ", never merges: git merge --abort, then rebase"
}

// lineage is what the subject keeps: the text its refs hold, and HEAD's log
// as renumber makes it, which the subject may open with instead of HEAD's,
// from base, the default branch's text renumber reads.
type lineage struct {
	refs          []ref
	base          *baseText // for the working tree and the index; nil where there is none
	renumberedLog text      // none where renumber moves nothing
	onDefault     bool      // a commit the default branch holds, which adds nothing of its own
}

// baseText is the default branch's text renumber reads, as HEAD holds it.
type baseText struct {
	name   string
	commit string
	tree   fs.FS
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
		if l.refs, err = headRefs(ctx, repo, treeOf, tip, d.Name); err != nil {
			return lineage{}, err
		}
		if l.base, err = renumberBase(ctx, repo, treeOf, bases, tip); err != nil {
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
func headRefs(ctx context.Context, repo git.Repo, treeOf func(string) (git.Tree, error), tip, branch string) ([]ref, error) {
	head, err := treeOf(tip)
	if err != nil {
		return nil, err
	}
	merged, merging, err := repo.Commit(ctx, "MERGE_HEAD")
	if err != nil || !merging {
		return []ref{headRef(head)}, err
	}
	tree, err := treeOf(merged)
	if err != nil {
		return nil, err
	}
	return []ref{mergingHeadRef(head, branch), mergeRef(tree, branch)}, nil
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

// newFrom is the first line of the subject's log that is its own: past
// every line a ref of the lineage holds. A commit the default branch holds
// has no line of its own.
func newFrom(l lineage) (int, error) {
	if l.onDefault {
		return math.MaxInt, nil
	}
	held := 0
	for _, rf := range l.refs {
		old, err := read(rf.tree, project.LogPath)
		if err != nil {
			return 0, err
		}
		held = max(held, lineCount(old.data))
	}
	return held + 1, nil
}

// lineCount is how many lines text holds, a last line without its line
// break among them.
func lineCount(text []byte) int {
	n := 0
	for range bytes.Lines(text) {
		n++
	}
	return n
}

// renumberBase is the default branch's text renumber reads, as tip holds
// it: the newest of bases; none where there is none, or it is tip.
func renumberBase(ctx context.Context, repo git.Repo, treeOf func(string) (git.Tree, error), bases []git.Branch, tip string) (*baseText, error) {
	base, ok, err := repo.DefaultBase(ctx, bases)
	if err != nil || !ok || base.Commit == tip {
		return nil, err
	}
	tree, err := treeOf(base.Commit)
	if err != nil {
		return nil, err
	}
	return &baseText{name: base.Name, commit: base.Commit, tree: tree}, nil
}

// renumberedLog is what renumber makes of HEAD's log against l's base, by
// the subject's project p: none where there is no base, or renumber moves
// nothing, or refuses.
func renumberedLog(p project.Project, l lineage) (text, error) {
	if l.base == nil {
		return text{}, nil
	}
	baseLog, err := read(l.base.tree, project.LogPath)
	if err != nil {
		return text{}, err
	}
	headLog, err := read(l.refs[0].tree, project.LogPath)
	if err != nil {
		return text{}, err
	}
	result, err := renumber.Plan(renumber.Input{Rules: p.Rules(), Branch: l.base.name, BaseLog: baseLog.data, Log: headLog.data})
	if err != nil || len(result.Moved) == 0 {
		return text{}, nil //nolint:nilerr // HEAD's log as it is stands where renumber refuses it
	}
	return text{data: result.Log, ok: true}, nil
}

// rule is how a file keeps the text a commit holds, and what it says where
// it doesn't.
type rule struct {
	keeps func(now, old []byte) bool
	says  string
}

// ruleFor is the rule the file f keeps the committed text by.
func ruleFor(f string, s settings.Settings) rule {
	switch {
	case project.Freezes(s, f):
		return rule{keeps: bytes.Equal, says: "a frozen file never changes once committed"}
	case f == settings.File:
		return rule{keeps: func(_, _ []byte) bool { return true }, says: "a project set up for Ledger stays set up"}
	case f == project.LogPath:
		return rule{keeps: addsAtEnd, says: "the log is only ever added to, at its end"}
	}
	return rule{keeps: addsAtEnd, says: "a session file is only ever added to, at its end"}
}

// addsAtEnd reports whether now is old, added to only at its end: after its
// last line, so where old's last line has no line break, now is old or adds
// one first.
func addsAtEnd(now, old []byte) bool {
	if !bytes.HasPrefix(now, old) {
		return false
	}
	return len(old) == 0 || old[len(old)-1] == '\n' || len(now) == len(old) || now[len(old)] == '\n'
}

// keeps are the problems with what the subject, tree, makes of the text the
// lineage holds: the log and each session file must open with it, and a
// frozen file must be as it was. A file only the subject holds is new, and
// free.
func keeps(tree fs.FS, l lineage, s settings.Settings) ([]Finding, error) {
	files, err := heldFiles(l.refs, s)
	if err != nil {
		return nil, err
	}
	var problems []Finding
	for _, f := range files {
		problem, err := keptBy(tree, f, l, ruleFor(f, s))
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
// whose text it doesn't keep. HEAD's log is kept too where the subject opens
// with what renumber makes of it. Where the subject keeps the default
// branch's text and HEAD doesn't, HEAD broke it and the subject puts it
// back, so HEAD isn't held against it.
func keptBy(tree fs.FS, f string, l lineage, r rule) (*Finding, error) {
	now, err := read(tree, f)
	if err != nil {
		return nil, err
	}
	olds := make([]text, len(l.refs))
	var head *text
	for i, rf := range l.refs {
		if olds[i], err = read(rf.tree, f); err != nil {
			return nil, err
		}
		if rf.role == atHead {
			head = &olds[i]
		}
	}
	keepsOld := func(t text, old text) bool { return !old.ok || (t.ok && r.keeps(t.data, old.data)) }
	restored := false
	for i, rf := range l.refs {
		if rf.role == atDefault && head != nil && keepsOld(now, olds[i]) && !keepsOld(*head, olds[i]) {
			restored = true
		}
	}
	for i, rf := range l.refs {
		if (restored && rf.role == atHead) || keepsOld(now, olds[i]) {
			continue
		}
		if rf.role == atHead && f == project.LogPath && l.renumberedLog.ok && keepsOld(now, l.renumberedLog) {
			continue
		}
		if !now.ok {
			return &Finding{File: f, Text: fmt.Sprintf("removed, though %s holds it: %s", rf.name, r.says)}, nil
		}
		return &Finding{
			File: f,
			Line: record.FirstDifference(now.data, olds[i].data),
			Text: fmt.Sprintf("changes what %s holds: %s; %s", rf.name, r.says, rf.advice),
		}, nil
	}
	return nil, nil
}
