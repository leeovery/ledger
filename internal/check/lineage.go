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
	"sync"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/markdown"
	"github.com/leeovery/ledger/internal/migrate"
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
	// onDefault is whether the default branch holds the ref's commit, to a
	// mend of a clash: a default branch's ref, or HEAD or the branch being
	// merged where onDefault says the default branch holds it. HEAD on the
	// local branch of the default branch's name is its only where no remote
	// holds it: with a remote, the remote is the default branch, and HEAD's
	// commits beyond it are its own.
	onDefault bool
}

func headRef(tree fs.FS) ref {
	return ref{name: "HEAD", tree: tree, role: atHead, advice: "put HEAD's text back"}
}

// mergingHeadRef is HEAD while a merge is under way, whose lines the merge
// keeps, as git's union rule may put the merged branch's among them.
func mergingHeadRef(tree fs.FS) ref {
	return ref{name: "HEAD", tree: tree, role: atMergeHead, advice: "put HEAD's text back"}
}

// soleHead is HEAD to the subject s, where no MERGE_HEAD says a merge is
// under way: of a merge git made, which writes MERGE_HEAD only once its hook
// has passed, or of a squash, whose commit is a merge's text on one parent,
// HEAD's lines are kept wherever the merge put them.
func soleHead(ctx context.Context, repo git.Repo, s Subject, tree fs.FS) (ref, error) {
	if s.merge {
		return mergingHeadRef(tree), nil
	}
	squashing, err := repo.Squashing(ctx)
	if err != nil || !squashing {
		return headRef(tree), err
	}
	return mergingHeadRef(tree), nil
}

func mergeRef(tree fs.FS) ref {
	return ref{name: "the branch being merged", tree: tree, role: atMerge, advice: "put the merged branch's text back"}
}

func defaultRef(tree fs.FS, branch string) ref {
	return ref{name: branch, tree: tree, role: atDefault, advice: "put " + branch + "'s text back", onDefault: true}
}

// lineage is what the subject keeps: the text its refs hold.
type lineage struct {
	refs      []ref
	onDefault bool // a commit the default branch holds, which adds nothing of its own
	// before is a commit at a format older than the one its Ledger writes,
	// read through the migrations, whose every line a commit before that
	// format holds: itself.
	before bool
	// earlier, where set, gives the lines of the log the commits before the
	// format its Ledger writes hold, as pastFormat reads them; asked only of
	// a line a rule refuses, as it asks git.
	earlier func() (map[string]bool, error)
	mend    mend           // what a mend of a clash may change of the log
	sc      record.Scanner // reads the ids a line of the log names
	// tips are the default branch's tips, each read by readTip only where a
	// clash asks which line they hold.
	tips    []string
	readTip func(commit string) (fs.FS, error)
	// migrated, where set, reports whether the default branch has run
	// format 9's migration, at a tip; asked only where two branches each
	// ran it.
	migrated func() (bool, error)
}

// defaultMigrated reports whether the default branch has run format 9's
// migration, as l.migrated says; false where l reads no commit.
func (l lineage) defaultMigrated() (bool, error) {
	if l.migrated == nil {
		return false, nil
	}
	return l.migrated()
}

// atNine reports whether, in repo, any of commits holds the record at
// format 9 or later.
func atNine(ctx context.Context, repo git.Repo, commits []string) (bool, error) {
	for _, c := range commits {
		format, err := formatAt(ctx, repo, c)
		if err != nil {
			return false, err
		}
		if !project.Older(format, migrate.RewriteFormat) {
			return true, nil
		}
	}
	return false, nil
}

// defaultLines are the lines of the log the default branch holds at its
// tips.
func (l lineage) defaultLines() (map[string]bool, error) {
	lines := make(map[string]bool)
	for _, tip := range l.tips {
		tree, err := l.readTip(tip)
		if err != nil {
			return nil, err
		}
		log, err := read(tree, project.LogPath)
		if err != nil {
			return nil, err
		}
		for _, line := range record.LineTexts(log.data) {
			lines[line] = true
		}
	}
	return lines, nil
}

// defaultTips are the commits the default branch, d, is at: each of its
// refs, and its local branch, checked out or not, where no remote holds it.
func defaultTips(d git.DefaultBranch) []string {
	var tips []string
	for _, b := range append(slices.Clone(d.Refs), d.Unshared) {
		if b.Commit != "" {
			tips = append(tips, b.Commit)
		}
	}
	slices.Sort(tips)
	return slices.Compact(tips)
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
// keep the record encrypted, and read through the migrations where the
// commit is at an older format than p's. Each also counts as held the lines
// of the commits before p's format, as pastFormat finds them; and a commit
// at an older format holds every line of its own, as one before p's
// format. A subject with nothing committed before it keeps nothing. v is
// the subject's view: its project p, its settings' format and its tip. made
// gives the commits whose history is the subject's own, asked only where a
// commit it keeps is before format 9 and it isn't, as rewrite9 says.
func lineageOf(ctx context.Context, rd *reader, v subjectView, subject Subject, made func() ([]string, error)) (lineage, error) {
	p, tip := v.p, v.tip
	if tip == "" {
		return lineage{}, nil
	}
	repo, s := rd.repo, p.Settings
	paths, want := heldPaths(s), func(f string) bool { return held(f, s) }
	read := func(commit string) (git.Tree, int, error) {
		t, err := repo.CommitTree(ctx, commit, paths, want)
		if err != nil {
			return git.Tree{}, 0, err
		}
		format, _ := project.FormatIn(t)
		if project.Older(format, p.Writes()) {
			// The migrations read files held leaves out, as the session
			// files of the layout before format 7.
			if t, err = repo.ReadAll(ctx, t); err != nil {
				return git.Tree{}, 0, err
			}
		}
		t, err = rd.current(ctx, p, commit, t)
		return t, format, err
	}
	d, err := repo.DefaultBranch(ctx)
	if err != nil {
		return lineage{}, err
	}
	bases, err := repo.DefaultBases(ctx, d, tip)
	if err != nil {
		return lineage{}, err
	}
	found := migrations9{repo: repo, d: d, read: read, ks: p.Rules().Kinds}
	r9 := rewrite9{lines: sync.OnceValues(func() (map[string]string, error) {
		tips, err := made()
		if err != nil {
			return nil, err
		}
		return found.rewritten(ctx, tips, v, subject)
	})}
	treeOf := func(commit string) (git.Tree, error) {
		t, format, err := read(commit)
		if err != nil {
			return git.Tree{}, err
		}
		return r9.across(t, format, v.format)
	}
	l := lineage{tips: defaultTips(d), readTip: func(commit string) (fs.FS, error) { return treeOf(commit) },
		before: subject.isCommit() && project.Older(v.format, p.Writes())}
	l.migrated = sync.OnceValues(func() (bool, error) { return atNine(ctx, repo, l.tips) })
	past := pastFormat{repo: repo, treeOf: treeOf, writes: p.Writes()}
	l.earlier = sync.OnceValues(func() (map[string]bool, error) { return past.lines(ctx, tip, bases) })
	if subject.isCommit() {
		if l.onDefault, err = onDefault(ctx, repo, d, bases, tip); err != nil {
			return lineage{}, err
		}
	} else {
		at := heads{repo: repo, d: d, treeOf: treeOf}
		if l.refs, err = at.refs(ctx, subject, tip, bases); err != nil {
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
	l.sc = p.Rules().Kinds.Scanner()
	if l.mend, err = mendOf(l.refs, p.Rules().Kinds, l.sc); err != nil {
		return lineage{}, err
	}
	l.mend.apart = l.mend.rewrittenApart(v.format, p.Rules().Kinds)
	return l, nil
}

// pastFormat reads, in repo, the commits before the format writes, each
// commit's tree as treeOf reads it.
type pastFormat struct {
	repo   git.Repo
	treeOf func(commit string) (git.Tree, error)
	writes int
}

// lines are the lines of the log the commits before the format hold,
// beyond bases: each parent at an older format of a commit that tip or any
// ref holds, and none of bases does, that migrated it to the format or
// later, as a branch that migrated itself did: its log starts with the
// parent's, read through the migrations, line for line, as the log only
// ever grows, so the migration may be committed with new entries. Any ref,
// as a merge's index has no MERGE_HEAD while its hook runs to say which
// branch it joins; so a line one branch's migration holds, byte for byte,
// counts as held wherever it lands, as by a cherry-pick onto another
// branch, which is accepted: it is a line from before the rules that judge
// it now all the same. A commit that moves the settings on and nothing else
// migrates nothing, as the parent's lines aren't their migrated form, so
// they count for nothing through it, nor through a merge that kept them so.
// Lines made before the rules that judge them now count as held, as a
// commit before that format held them (D6ujs8).
func (pf pastFormat) lines(ctx context.Context, tip string, bases []git.Branch) (map[string]bool, error) {
	not := make([]string, len(bases))
	for i, b := range bases {
		not[i] = b.Commit
	}
	changes, err := pf.repo.Changing(ctx, tip, not, settings.File)
	if err != nil {
		return nil, err
	}
	lines := make(map[string]bool)
	for _, c := range changes {
		migrated, err := pf.migrated(ctx, c)
		if err != nil {
			return nil, err
		}
		for _, line := range migrated {
			lines[line] = true
		}
	}
	return lines, nil
}

// migrated are the lines of the log of each of c's parents at an older
// format that c migrated: c's log starts with the parent's, read through
// the migrations, line for line, in order.
func (pf pastFormat) migrated(ctx context.Context, c git.Parented) ([]string, error) {
	older, err := pf.olderParents(ctx, c)
	if err != nil || len(older) == 0 {
		return nil, err
	}
	after, err := pf.log(c.Commit)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, parent := range older {
		before, err := pf.log(parent)
		if err != nil {
			return nil, err
		}
		if startsWith(after, before) {
			lines = append(lines, before...)
		}
	}
	return lines, nil
}

// startsWith reports whether log's first lines are prefix's, in order.
func startsWith(log, prefix []string) bool {
	return len(log) >= len(prefix) && slices.Equal(log[:len(prefix)], prefix)
}

// log is the lines of the log the commit holds, as treeOf reads it:
// through the migrations, where the commit is at an older format.
func (pf pastFormat) log(commit string) ([]string, error) {
	tree, err := pf.treeOf(commit)
	if err != nil {
		return nil, err
	}
	log, err := read(tree, project.LogPath)
	return record.LineTexts(log.data), err
}

// olderParents are c's parents whose settings name a format older than the
// one pf reads before, where c's own name it or a later one; none otherwise.
func (pf pastFormat) olderParents(ctx context.Context, c git.Parented) ([]string, error) {
	format, err := formatAt(ctx, pf.repo, c.Commit)
	if err != nil || format == 0 || project.Older(format, pf.writes) {
		return nil, err
	}
	var older []string
	for _, parent := range c.Parents {
		format, err := formatAt(ctx, pf.repo, parent)
		if err != nil {
			return nil, err
		}
		if project.Older(format, pf.writes) {
			older = append(older, parent)
		}
	}
	return older, nil
}

// formatAt is the format the settings the commit holds name; 0 where it
// holds none naming one.
func formatAt(ctx context.Context, repo git.Repo, commit string) (int, error) {
	t, err := repo.CommitTree(ctx, commit, []string{settings.File}, everything)
	if err != nil {
		return 0, err
	}
	format, _ := project.FormatIn(t)
	return format, nil
}

// heads finds the refs of HEAD and a merge under way, in repo, whose
// default branch is d, each commit's tree read by treeOf.
type heads struct {
	repo   git.Repo
	d      git.DefaultBranch
	treeOf func(string) (git.Tree, error)
}

// refs are HEAD, at tip, where it meets the default branch at bases, and
// during a merge the branch being merged, each marked where the default
// branch holds it.
func (h heads) refs(ctx context.Context, s Subject, tip string, bases []git.Branch) ([]ref, error) {
	tree, err := h.treeOf(tip)
	if err != nil {
		return nil, err
	}
	merged, merging, err := h.repo.Commit(ctx, "MERGE_HEAD")
	if err != nil {
		return nil, err
	}
	head := mergingHeadRef(tree)
	if !merging {
		if head, err = soleHead(ctx, h.repo, s, tree); err != nil {
			return nil, err
		}
	}
	if head.onDefault, err = onDefault(ctx, h.repo, h.d, bases, tip); err != nil {
		return nil, err
	}
	if !merging {
		return []ref{head}, nil
	}
	m, err := h.mergedRef(ctx, merged)
	if err != nil {
		return nil, err
	}
	return []ref{head, m}, nil
}

// mergedRef is the branch a merge under way joins, at commit, marked where
// the default branch holds it.
func (h heads) mergedRef(ctx context.Context, commit string) (ref, error) {
	tree, err := h.treeOf(commit)
	if err != nil {
		return ref{}, err
	}
	bases, err := h.repo.DefaultBases(ctx, h.d, commit)
	if err != nil {
		return ref{}, err
	}
	m := mergeRef(tree)
	m.onDefault, err = onDefault(ctx, h.repo, h.d, bases, commit)
	return m, err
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

// mend is what a mend of a clash may change of the log (D121): the ids two
// different lines make clash, and each line making or mentioning one that
// no ref of the default branch's holds is free to be renamed, changing the
// clashing ids it names alone. With no clash, nothing is free. So too, at
// format 9 or later, a line no ref of the default branch's holds may go
// where the log keeps its entry rewritten otherwise, as two branches that
// each ran format 9's one-off migration leave it, as lets says.
type mend struct {
	clashing  map[record.ID]bool
	free      map[string]line     // by its text
	held      map[string]bool     // every line a ref holds
	onDefault map[string]bool     // every line a ref of the default branch's holds
	apart     map[string][]string // each held line not onDefault, to the held lines rewritten apart from it
}

// mendOf is the mend of the logs refs hold, as sc reads the ids each line
// names. A log that doesn't parse makes nothing.
func mendOf(refs []ref, ks record.Kinds, sc record.Scanner) (mend, error) {
	m := mend{clashing: make(map[record.ID]bool), free: make(map[string]line), held: make(map[string]bool), onDefault: make(map[string]bool)}
	makers := make(map[record.ID]string)
	for _, rf := range refs {
		log, err := read(rf.tree, project.LogPath)
		if err != nil {
			return mend{}, err
		}
		for _, l := range record.LineTexts(log.data) {
			m.held[l] = true
			m.onDefault[l] = m.onDefault[l] || rf.onDefault
		}
		made, err := record.Makers(log.data, ks)
		if err != nil {
			continue
		}
		for id, lines := range made {
			for _, l := range lines {
				if first, ok := makers[id]; ok && first != l {
					m.clashing[id] = true
				}
				makers[id] = l
			}
		}
	}
	if len(m.clashing) == 0 {
		return m, nil
	}
	for l := range m.held {
		mentions := sc.Mentions(l)
		if !m.onDefault[l] && slices.ContainsFunc(mentions, func(mn record.Mention) bool { return m.clashing[mn.ID] }) {
			m.free[l] = line{bare: l, mentions: mentions}
		}
	}
	return m, nil
}

// rewrittenApart are the lines refs hold that no ref of the default
// branch's holds, each to the lines refs hold with its entry rewritten
// otherwise, as migrate.RewrittenApart reads two lines; none where the
// subject's format is before 9, which no migration has rewritten.
func (m mend) rewrittenApart(format int, ks record.Kinds) map[string][]string {
	if project.Older(format, migrate.RewriteFormat) {
		return nil
	}
	var own, all []string
	for l := range m.held {
		all = append(all, l)
		if !m.onDefault[l] {
			own = append(own, l)
		}
	}
	return migrate.ApartFrom(own, all, ks)
}

// lets reports whether the mend lets o, a line a ref holds, go from now:
// no ref of the default branch's holds it, and now keeps, in place of it,
// its entry rewritten otherwise, as a ref holds it.
func (m mend) lets(o line, now []line) bool {
	others := m.apart[o.bare]
	return len(others) > 0 && !slices.ContainsFunc(now, func(c line) bool { return c.bare == o.bare }) &&
		slices.ContainsFunc(now, func(c line) bool { return slices.Contains(others, c.bare) })
}

// frees reports whether the mend frees the line l.
func (m mend) frees(l line) bool {
	_, ok := m.free[l.bare]
	return ok
}

// renames reports whether c is the line o, renamed by the mend: o is free,
// and c is o with only the clashing ids it names changed.
func (m mend) renames(o, c line) bool {
	if !m.frees(o) || len(o.mentions) != len(c.mentions) {
		return false
	}
	at, cat := 0, 0
	for i, om := range o.mentions {
		cm := c.mentions[i]
		if o.bare[at:om.Start] != c.bare[cat:cm.Start] || om.ID != cm.ID && !m.clashing[om.ID] {
			return false
		}
		at, cat = om.End, cm.End
	}
	return o.bare[at:] == c.bare[cat:]
}

// changed is the index in now of the line a change took the place of, where
// a line of old isn't found from from: the first line from there that no
// ref holds and the mend didn't rename, else from itself, within now.
func (m mend) changed(now []line, from int) int {
	if at := slices.IndexFunc(now[from:], func(c line) bool { return !m.held[c.bare] && !m.renamed(c) }); at >= 0 {
		return from + at
	}
	return min(from, max(len(now)-1, 0))
}

// renamed reports whether c is a line the mend frees, renamed.
func (m mend) renamed(c line) bool {
	for _, o := range m.free {
		if m.renames(o, c) {
			return true
		}
	}
	return false
}

// heldLines are the lines of the subject's log, in tree, by number from 1,
// that a ref of the lineage holds, wherever git's union rule put them: the
// first copy of each, as the log is read, a later copy being no entry. A
// line no ref holds is the subject's own. A commit the default branch
// holds, or one before the format its Ledger writes, holds every line it
// has.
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
		for _, line := range record.LineTexts(old.data) {
			committed[line] = true
		}
	}
	lines := make(map[int]bool)
	seen := make(map[string]bool)
	for i, line := range record.LineTexts(now.data) {
		if l.onDefault || l.before || committed[line] && !seen[line] {
			lines[i+1] = true
		}
		seen[line] = true
	}
	return lines, nil
}

// rule is how a file keeps the text a ref holds, and what it says where it
// doesn't: why, then, where there is more to say, after the mend.
type rule struct {
	// kept reports whether now keeps old, and where it doesn't, the line of
	// now, from 1, where it stops.
	kept func(now, old []byte) (bool, int)
	says string
	then string
}

// after is what r says after the mend, "; " first; nothing where it says
// nothing more.
func (r rule) after() string {
	if r.then == "" {
		return ""
	}
	return "; " + r.then
}

// ruleFor is the rule the file f keeps rf's text by, in the lineage l. The
// log and a session file are only ever added to: at their end, where rf is
// HEAD with no merge under way; anywhere, each line of rf's kept in order,
// where rf is a side of a merge or the default branch's text, as git's
// union rule merges them (D121). A line of the log that l's mend frees may
// be renamed, to mend a clash, one it lets go may go, and a session file's
// later copy of a section may go. A frozen file never changes: a built
// spec, whose decisions later ones replace, and a file frozen lists, which
// changes on purpose only as ledger agent says.
func ruleFor(f string, s settings.Settings, rf ref, l lineage) rule {
	switch {
	case project.IsBuiltSpec(f):
		return rule{kept: unchanged, says: "a built spec never changes once committed", then: "a later decision replaces its decisions"}
	case s.Freezes(f):
		return rule{kept: unchanged, says: "a frozen file never changes once committed", then: "to change it on purpose, with the person's go, see ledger agent"}
	case f == settings.File:
		return rule{kept: func(_, _ []byte) (bool, int) { return true, 0 }, says: "a project set up for Ledger stays set up"}
	case f == project.LogPath:
		lines := logLines(l.sc)
		return addedTo("the log", rf, byLines(addedAtEnd, lines, l.mend), byLines(firstsKept, lines, l.mend))
	}
	return addedTo("a session file", rf, byLines(addedAtEnd, withoutCopies, mend{}), byLines(sectionsKept, sessionLines, mend{}))
}

// addedTo is the rule of what, a file only ever added to: atEnd where rf is
// HEAD with no merge under way, inOrder otherwise.
func addedTo(what string, rf ref, atEnd, inOrder func(now, old []byte) (bool, int)) rule {
	if rf.role == atHead {
		return rule{kept: atEnd, says: what + " is only ever added to, at its end"}
	}
	return rule{kept: inOrder, says: what + " is only ever added to: a line committed never changes or goes"}
}

// unchanged reports whether now is old.
func unchanged(now, old []byte) (bool, int) {
	return bytes.Equal(now, old), record.FirstDifference(now, old)
}

// line is a line of a file: as written, its line break with it, and bare,
// without it, as the log reads it; its number in the file, from 1; in the
// log, the ids it names; and in a session file, whether it is a heading,
// and its slug.
type line struct {
	raw, bare string
	num       int
	mentions  []record.Mention
	heading   bool
	slug      string
}

// numbered are text's lines.
func numbered(text []byte) []line {
	bare := record.LineTexts(text)
	lines := make([]line, 0, len(bare))
	for raw := range bytes.Lines(text) {
		n := len(lines)
		lines = append(lines, line{raw: string(raw), bare: bare[n], num: n + 1})
	}
	return lines
}

// logLines reads the log's lines, each with the ids it names, as sc reads
// them.
func logLines(sc record.Scanner) func([]byte) []line {
	return func(text []byte) []line {
		lines := numbered(text)
		for i, l := range lines {
			lines[i].mentions = sc.Mentions(l.bare)
		}
		return lines
	}
}

// sessionLines are a session file's lines, each heading marked, with its
// slug.
func sessionLines(text []byte) []line {
	lines := numbered(text)
	for _, h := range markdown.Headings(string(text)) {
		lines[h.Line-1].heading, lines[h.Line-1].slug = true, h.Path[len(h.Path)-1]
	}
	return lines
}

// sections are lines split before each heading: what comes before the
// first, if anything, then each heading with the lines after it, up to the
// next.
func sections(lines []line) [][]line {
	var out [][]line
	for i, l := range lines {
		if i == 0 || l.heading {
			out = append(out, nil)
		}
		out[len(out)-1] = append(out[len(out)-1], l)
	}
	return out
}

// copyOf reports whether section is a later copy of earlier, a section
// before it under the same heading: each of its lines but blank ones is one
// of earlier's. Union, or a commit replayed onto a branch holding its text,
// repeats a section so (D121), and a commit may take the copy out, whole.
func copyOf(section, earlier []line) bool {
	if !section[0].heading || section[0].slug == "" || earlier[0].slug != section[0].slug {
		return false
	}
	for _, l := range section {
		if strings.TrimSpace(l.bare) != "" && !slices.ContainsFunc(earlier, func(e line) bool { return e.bare == l.bare }) {
			return false
		}
	}
	return true
}

// withoutCopies are a session file's lines but each later copy of a
// section, as copyOf finds them against the first section under its
// heading.
func withoutCopies(text []byte) []line {
	var kept []line
	first := make(map[string][]line)
	for _, section := range sections(sessionLines(text)) {
		earlier, seen := first[section[0].slug]
		switch {
		case !section[0].heading:
		case !seen:
			first[section[0].slug] = section
		case copyOf(section, earlier):
			continue
		}
		kept = append(kept, section...)
	}
	return kept
}

// keep reports whether now's lines keep old's, a line of old that m frees
// renamed as it says; and where they don't, the index in now where they
// part.
type keep func(now, old []line, m mend) (bool, int)

// byLines is k over the lines read gives of each text: where they part, the
// line of now, from 1, or the one after its last.
func byLines(k keep, read func([]byte) []line, m mend) func(now, old []byte) (bool, int) {
	return func(now, old []byte) (bool, int) {
		have := read(now)
		ok, at := k(have, read(old), m)
		switch {
		case ok:
			return true, 0
		case at < len(have):
			return false, have[at].num
		case len(have) > 0:
			return false, have[len(have)-1].num + 1
		}
		return false, 1
	}
}

// addedAtEnd reports whether now is old, added to only at its end: after its
// last line, so where old's last line has no line break, now is old or adds
// one first. A line of old that m frees may be renamed in place, and one m
// lets go may go.
func addedAtEnd(now, old []line, m mend) (bool, int) {
	i := 0
	for j, o := range old {
		switch {
		case i < len(now) && (now[i].raw == o.raw || m.renames(o, now[i])):
		case i < len(now) && j == len(old)-1 && !strings.HasSuffix(o.raw, "\n") && now[i].raw == o.raw+"\n":
		case m.lets(o, now):
			continue
		default:
			return false, i
		}
		i++
	}
	return true, 0
}

// firstsKept reports whether now holds each of old's lines in old's order,
// lines of its own anywhere among them, and reads them so. The log reads a
// line once, at its first copy, as git's union rule may leave a line twice
// (D121), so of two of old's lines naming one id, the first copy of each
// comes in old's order: a copy may follow its line, but never come before
// one it follows. A line of old that m frees may be renamed, but not go;
// one m lets go may go; and old's own later copy of a line needn't stay.
func firstsKept(now, old []line, m mend) (bool, int) {
	first := make(map[string]int)
	for i, l := range now {
		if _, seen := first[l.bare]; !seen {
			first[l.bare] = i
		}
	}
	found := 0
	seen := make(map[string]bool)
	read := make(map[record.ID]int) // where now first reads the last of old's lines naming each id
	for _, o := range old {
		if seen[o.bare] {
			continue
		}
		seen[o.bare] = true
		at := slices.IndexFunc(now[found:], func(c line) bool { return c.bare == o.bare || m.renames(o, c) })
		if at < 0 && m.lets(o, now) {
			continue
		}
		if at < 0 {
			return false, m.changed(now, found)
		}
		found += at + 1
		if m.frees(o) {
			continue
		}
		for _, mn := range o.mentions {
			if before, named := read[mn.ID]; named && first[o.bare] < before {
				return false, first[o.bare]
			}
			read[mn.ID] = first[o.bare]
		}
	}
	return true, 0
}

// sectionsKept reports whether now holds each of old's lines, in old's
// order, lines of its own anywhere among them. A section of old, as
// sections gives them, may be held instead by an earlier section of now, of
// which it is a copy, as copyOf says: where union repeated a section, and
// the later copy was taken out.
func sectionsKept(now, old []line, _ mend) (bool, int) {
	found := 0
	for _, section := range sections(old) {
		at, ok := inOrder(now, found, section)
		switch {
		case ok:
			found = at
		case !slices.ContainsFunc(sections(now[:found]), func(earlier []line) bool { return copyOf(section, earlier) }):
			return false, min(at, max(len(now)-1, 0))
		}
	}
	return true, 0
}

// inOrder is the index in now after want's lines, found in order from
// from, and whether they all are; where not, the index after the last
// found.
func inOrder(now []line, from int, want []line) (int, bool) {
	for _, w := range want {
		at := slices.IndexFunc(now[from:], func(l line) bool { return l.bare == w.bare })
		if at < 0 {
			return from, false
		}
		from += at + 1
	}
	return from, true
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
// line: the log is one JSON object a line. A blank line held, as heldLines
// gives them, is committed, and can't be taken out, so only another is
// refused.
func blankLines(tree fs.FS, held map[int]bool) ([]Finding, error) {
	now, err := read(tree, project.LogPath)
	if err != nil || !now.ok {
		return nil, err
	}
	var problems []Finding
	for _, l := range numbered(now.data) {
		if strings.TrimSpace(l.bare) == "" && !held[l.num] {
			problems = append(problems, Finding{File: project.LogPath, Line: l.num, Text: "a blank line: the log is one JSON object a line, so take it out"})
		}
	}
	return problems, nil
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
func keptBy(tree fs.FS, f string, l lineage, s settings.Settings) (*Finding, error) {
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
		if rf.role.head() {
			head = &olds[i]
		}
	}
	keepsOld := func(t, old text, rf ref) bool {
		if !old.ok {
			return true
		}
		ok, _ := ruleFor(f, s, rf, l).kept(t.data, old.data)
		return t.ok && ok
	}
	restored := false
	for i, rf := range l.refs {
		if rf.role == atDefault && head != nil && keepsOld(now, olds[i], rf) && !keepsOld(*head, olds[i], rf) {
			restored = true
		}
	}
	for i, rf := range l.refs {
		if (restored && rf.role.head()) || keepsOld(now, olds[i], rf) {
			continue
		}
		r := ruleFor(f, s, rf, l)
		if !now.ok {
			return &Finding{File: f, Text: fmt.Sprintf("removed, though %s holds it: %s%s", rf.name, r.says, r.after())}, nil
		}
		_, line := r.kept(now.data, olds[i].data)
		return &Finding{File: f, Line: line, Text: fmt.Sprintf("changes what %s holds: %s; %s%s", rf.name, r.says, rf.advice, r.after())}, nil
	}
	return nil, nil
}
