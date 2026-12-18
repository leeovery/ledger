// Package check judges a project's record: its log, its session files and
// its pages, as the working tree, the index or a commit holds them, and
// against the text git already holds. What it finds is a problem, which
// refuses, or a report, which doesn't.
package check

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/access"
	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// Finding is one thing a check found: where, and what.
type Finding struct {
	File    string // from the repository's root; "" where it is about no one file
	Line    int    // from 1; 0 for the file as a whole
	Through string // the page, a link, File was read through as a page; "" where File is the page
	Text    string
}

// Result is what a check found: problems, which refuse, and reports, which
// don't.
type Result struct {
	Problems []Finding
	Reports  []Finding
	// Nothing is a subject holding no settings, and nothing keeping them:
	// there was nothing to check, which the one report says.
	Nothing bool
	// Format is the record's format, as the subject's settings name it,
	// before a commit at an older format is read through the migrations; 0
	// where it was judged without them.
	Format int
	// Encrypted is whether the subject's settings keep the record encrypted.
	Encrypted bool
	// Lock is, where the record is kept encrypted, the first line of it read
	// out of git that no key on this machine opens: the record is locked
	// here, and only what stays plain was checked.
	Lock project.Lock
	// UnheldBase is the base a subject made with Since names where this
	// repository doesn't hold it, as after a push forced over the commits
	// it named: only the tip was judged.
	UnheldBase string
}

// Refused reports whether the check found a problem.
func (r Result) Refused() bool { return len(r.Problems) > 0 }

// Subject is what a check judges: the working tree, the index, or a commit.
type Subject struct {
	index bool
	merge bool   // a merge git made, its pre-merge-commit hook run before MERGE_HEAD
	rev   string // a commit, as the caller named it
	push  *Push  // the push a commit goes in, where the pre-push hook checks it
	since string // a commit before rev, as the caller named it, whose commits since it rev brings
}

// Push is a push, as git's pre-push hook gives it: the remote, by name or
// URL, the ref there, and the commit the remote holds at it now, zeros
// where it holds none.
type Push struct {
	Remote, Ref, Tip string
}

// HeldRef is the ref on remote, by name or URL, that a push is held at:
// the default branch's there.
func HeldRef(ctx context.Context, repo git.Repo, remote string) (string, error) {
	name, err := repo.DefaultNameOn(ctx, remote)
	return "refs/heads/" + name, err
}

// Held reports whether a check of a commit pushed as p holds it to what
// the remote held: where p replaces the remote's held, the ref HeldRef
// gives, and the remote holds a commit there. A check of any other push is
// the check of its commit alone, as Commit gives it.
func (p Push) Held(held string) bool {
	return p.Ref == held && strings.Trim(p.Tip, "0") != ""
}

// WorkingTree is the checkout's files as they are.
func WorkingTree() Subject { return Subject{} }

// Index is what the next commit holds.
func Index() Subject { return Subject{index: true} }

// Merge is what the commit of a merge git made holds, as its pre-merge-commit
// hook gives it: the index, HEAD's lines kept wherever git's union rule put
// them. Git writes MERGE_HEAD only after the hook, so the merged branch's
// lines are as git's merge kept them, which nothing has edited yet.
func Merge() Subject { return Subject{index: true, merge: true} }

// Commit is what the commit rev names holds.
func Commit(rev string) Subject { return Subject{rev: rev} }

// Since is what the commit rev names holds, and every commit it holds that
// base doesn't, as a pull request or a push brings them to a host, which
// runs no hooks: each judged as pre-push judges the commits it sends. A
// base of zeros, as GitHub gives for a branch pushed new, brings nothing
// to judge beside rev.
func Since(rev, base string) Subject { return Subject{rev: rev, since: base} }

// Pushed is what the commit rev names holds, pushed as p.
func Pushed(rev string, p Push) Subject { return Subject{rev: rev, push: &p} }

// isCommit reports whether the subject is a commit, which has no HEAD of its
// own to keep, and no index to be in conflict.
func (s Subject) isCommit() bool { return !s.index && s.rev != "" }

// FromGit reports whether the subject is read from git, the index or a
// commit, which holds the settings it is judged by.
func (s Subject) FromGit() bool { return s.index || s.isCommit() }

// Checker checks a project's record.
type Checker struct {
	Git git.Runner
	// Keys opens what the machine's keys open of a record kept encrypted, as
	// it is read out of git: one keyring for the process, given once the
	// project is located. A record kept plain never asks it.
	Keys project.Opener
	// ByHook is the check run by one of git's hooks: a commit it checks
	// leaves its plain lines to pre-push's scan of every commit it sends,
	// and the index of a record at an older format it says the commit of is
	// refused.
	ByHook bool
	// ReflogAction is GIT_REFLOG_ACTION, as git sets it for the hooks of
	// the command running them, such as "merge feat" or "pull"; "" where it
	// set none. A check of a merge names, from it, the branch the merge
	// joins, where lines from before format 7 are found.
	ReflogAction string
	// Hosted is a check run on a host, such as GitHub Actions, which runs no
	// git hooks: it reports none off, and says to mend a merge it refuses
	// on a machine with them.
	Hosted bool
	// Migrations are the migrations this Ledger ships, migrate.Migrations():
	// a commit at an older format is read through them, in memory, as the
	// format the project's Ledger writes.
	Migrations []migrate.Migration
}

// Check judges what s names in the project p, by the settings s holds: for
// the index or a commit, p need only be located. An index in conflict is the
// one problem it finds, alone, unless a rebase stopped on it replayed lines
// from before format 7, as conflictedAt says. An index or a commit holding
// no settings has nothing to check, which it reports alone, unless what it
// keeps holds them, when their removal is the one problem. The working
// tree or the index at a format older than the one p's Ledger writes waits
// on its migration, which is the one problem it finds, alone, unless the record is locked on this
// machine, which can't migrate it (D6ujs8). A commit, and each commit a
// subject keeps, at an older format is read through c.Migrations, in
// memory, and never refused as older: each line a commit before the format
// the subject is at holds counts as held, as a commit it keeps holds it, a
// commit at an older format holding all its own. Where the subject's log
// holds a line from before format 7, held or not, that is the one problem
// it finds, saying where the lines came from and how to undo them, as
// beforeFormat7 says. Of the index or the working tree, a merge of more
// than one branch at once is the one problem it finds, as octopus says.
// Otherwise it finds every problem there is: a commit
// moving the record's format back, what .ledger/access holds against it,
// and a merge whose sides both
// changed its access files with no rotate run in it, as crossing says, and
// reports a request asking for nothing there, a page past its limit, a
// heading, an evidence path or a research report the log names that isn't
// there, format 9's worksheet left over once the record is past it, what
// of the record git ignores, and git hooks not turned on, or
// Ledger's Claude Code setup incomplete. Where the index or the commit keeps
// the record encrypted, by its own settings, it refuses a file of it that
// git stored with a line left plain (D104), read as git stores it; but a
// commit checked by git's pre-push hook leaves them to StoredPlainSent,
// which reads every commit the push sends, as history keeps them. A subject
// of Since judges too, on a record kept encrypted, every commit it brings,
// as pre-push does: the first that stored a line plain, which stands for
// the tip's own, and the first merge among them but the tip that crossed
// access unrotated; where the base isn't held, the tip alone, naming the
// base in UnheldBase. Hosted, it reports no hooks off, and a merge it refuses is
// mended on a machine with them, as mendHosted says. What it
// reads out of git of a record kept encrypted is opened with c.Keys first,
// as is the working tree where the subject is it; where a line of either
// stays sealed, the record is locked on this machine, as on a check run
// with no key, and it reads none of its entries, judging only what stays
// plain: the people file, the access files and requests, the names of its
// files and the crossing rule, with plain lines, what git ignores and the
// hooks; and it names the first such line, in path order, in Lock. Its error is a failure
// to look, never a problem found.
func (c Checker) Check(ctx context.Context, p project.Project, s Subject) (Result, error) {
	repo := p.Git(c.Git)
	if !s.isCommit() {
		conflicted, err := repo.Unmerged(ctx)
		if err != nil {
			return Result{}, err
		}
		if len(conflicted) > 0 {
			return conflictedAt(ctx, repo, p, conflicted)
		}
	}
	rd := &reader{repo: repo, keys: c.Keys, migrations: c.Migrations}
	v, ok, err := view(ctx, rd, p, s)
	if err != nil {
		return Result{}, err
	}
	if c.ByHook && s.isCommit() {
		v.plain = nil // pre-push's scan of every commit it sends names them, once
	}
	if !s.FromGit() {
		disk, err := p.LockOnDisk(ctx, c.Keys)
		if err != nil {
			return Result{}, err
		}
		rd.noteLock(disk)
	}
	if ok && !s.isCommit() && project.MigratesHere(v.format, v.p.Writes(), rd.lock) {
		notice := project.OlderHookNotice
		if c.ByHook {
			notice = project.OlderCommitNotice
		}
		return waitsOnMigration(v, notice), nil
	}
	if ok && !rd.lock.Locked() {
		problem, err := c.beforeFormat7(ctx, repo, v.p, v.tree, s)
		if err != nil {
			return Result{}, err
		}
		if problem != nil {
			return Result{Problems: []Finding{problem.finding()}, Format: v.format, Encrypted: v.p.Settings.Encrypt, Lock: rd.lock}, nil
		}
	}
	octopus, many, err := c.octopus(ctx, repo, v, s)
	if err != nil {
		return Result{}, err
	}
	if many {
		return Result{Problems: octopus, Format: v.format, Encrypted: v.p.Settings.Encrypt, Lock: rd.lock}, nil
	}
	held, err := lineageOf(ctx, rd, v, s, func() ([]string, error) { return c.madeOf(ctx, repo, v, s) })
	if err != nil {
		return Result{}, err
	}
	if !ok {
		return unset(v, held)
	}
	found := judged{problems: nameProblems(v)}
	if !rd.lock.Locked() {
		if found, err = judgeContent(ctx, v, held); err != nil {
			return Result{}, err
		}
	}
	ignored, err := ignoredReport(ctx, repo)
	if err != nil {
		return Result{}, err
	}
	hooks, err := c.hooksReport(ctx, repo)
	if err != nil {
		return Result{}, err
	}
	accessProblems, accessReports, err := accessFindings(v)
	if err != nil {
		return Result{}, err
	}
	crossed, err := c.crossing(ctx, repo, v, s)
	if err != nil {
		return Result{}, err
	}
	back, err := movedBack(ctx, repo, v, s)
	if err != nil {
		return Result{}, err
	}
	leftover, err := leftoverWorksheet(v, s)
	if err != nil {
		return Result{}, err
	}
	b, err := c.brought(ctx, repo, v, s)
	if err != nil {
		return Result{}, err
	}
	if len(b.plain) > 0 {
		v.plain = nil // the commit that stored the line is named, with how to rewrite it
	}
	return Result{
		Problems:   slices.Concat(v.plain, b.plain, back, accessProblems, crossed, b.crossed, found.problems),
		Reports:    slices.Concat(accessReports, found.reports, leftover, ignored, hooks),
		Format:     v.format,
		Encrypted:  v.p.Settings.Encrypt,
		Lock:       rd.lock,
		UnheldBase: b.unheld,
	}, nil
}

// waitsOnMigration is the check of v, the working tree or the index, whose
// record is at a format older than the one its Ledger writes, on a machine
// that can open it: it waits on ledger migrate, which is all it says, as
// notice words it.
func waitsOnMigration(v subjectView, notice func(format, writes int) string) Result {
	return Result{
		Problems:  []Finding{{File: settings.File, Text: notice(v.format, v.p.Writes())}},
		Format:    v.format,
		Encrypted: v.p.Settings.Encrypt,
	}
}

// judgeContent is what the record's content holds against it, the subject
// v against what the lineage held keeps: the log and the session files kept,
// the frozen files unchanged, no new blank line in the log, and the record
// judged. A log keeping a line twice, as it was and as format 9's migration
// rewrote it, or an entry two migrations rewrote two ways, is all it finds,
// as keptTwice says: until it is mended, what the lineage says of it would
// only mislead.
func judgeContent(ctx context.Context, v subjectView, held lineage) (judged, error) {
	twice, err := keptTwice(v, held)
	if err != nil || len(twice) > 0 {
		return judged{problems: twice}, err
	}
	if v.held, err = heldLines(v.tree, held); err != nil {
		return judged{}, err
	}
	v.lineage = held
	kept, err := keeps(v.tree, held, v.p.Settings)
	if err != nil {
		return judged{}, err
	}
	blank, err := blankLines(v.tree, v.held)
	if err != nil {
		return judged{}, err
	}
	j, err := judge(ctx, v)
	if err != nil {
		return judged{}, err
	}
	return judged{problems: slices.Concat(kept, blank, j.problems), reports: j.reports}, nil
}

// unset is the check of a subject holding no settings: nothing to check,
// unless what it keeps holds them, when removing them is refused.
func unset(v subjectView, held lineage) (Result, error) {
	removed, err := keptBy(v.tree, settings.File, held, settings.Settings{})
	if err != nil {
		return Result{}, err
	}
	if removed != nil {
		return Result{Problems: []Finding{*removed}}, nil
	}
	return Result{Reports: []Finding{{Text: fmt.Sprintf("nothing to check: %s holds no %s", v.what, settings.File)}}, Nothing: true}, nil
}

// conflictedAt is what a check of the working tree or the index of p finds
// where the index holds paths unmerged: the conflict, alone, as inConflict
// says; but where a rebase under way stopped on it, having replayed lines
// from before format 7, those, as rebasedInConflict says, as git rebase
// --abort undoes both.
func conflictedAt(ctx context.Context, repo git.Repo, p project.Project, paths []string) (Result, error) {
	problem, err := rebasedInConflict(ctx, repo, p.WorkingTree())
	if err != nil {
		return Result{}, err
	}
	if problem != nil {
		return Result{Problems: []Finding{problem.finding()}}, nil
	}
	merging, err := repo.Merging(ctx)
	if err != nil || !merging {
		return Result{Problems: []Finding{inConflict(paths, nil, "")}}, err
	}
	held := slices.DeleteFunc(slices.Clone(paths), func(p string) bool { return path.Dir(p) != access.Dir })
	text, err := os.ReadFile(filepath.Join(p.Root, settings.File))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Result{}, err
	}
	return Result{Problems: []Finding{inConflict(paths, held, access.Settling(settingsIn(text)))}}, nil
}

// inConflict is the problem with an index holding paths unmerged, which are
// resolved by hand, but for those of held: access files a merge under way
// left in conflict, settled as settling says, as access.Settling words it
// for the merged settings (D3vqfn).
func inConflict(paths, held []string, settling string) Finding {
	byHand := slices.DeleteFunc(slices.Clone(paths), func(p string) bool { return slices.Contains(held, p) })
	text := "the index has unmerged entries, a conflict in " + strings.Join(paths, ", ") + ": "
	switch {
	case len(held) == 0:
		text += "resolve it, then check again"
	case len(byHand) == 0:
		text += settling + ", then commit the merge"
	default:
		text += "resolve " + strings.Join(byHand, ", ") + " by hand; for the access files, " + settling + ", then commit the merge"
	}
	return Finding{Text: text}
}

// subjectView is what a check judges: the subject's files, the project by
// the settings it holds, and the commit it builds on: HEAD for the working
// tree and the index, where there is one, and the commit itself for a
// commit. A commit at an older format is as the migrations read it, but
// for format.
type subjectView struct {
	tree     project.Tree
	holdings project.Holdings // what the subject holds, and why not
	p        project.Project
	format   int // the record's format, as the subject's settings name it, before the migrations read it
	tip      string
	at       string       // the commit the subject is: "" for the index and the working tree
	what     string       // the subject, as a finding names it
	plain    []Finding    // the files git stored with a line left plain, in a record the subject keeps encrypted
	held     map[int]bool // the lines of the log a ref holds, as heldLines gives them; every other is the subject's own
	lineage  lineage      // what the subject keeps
}

// view is the subject's view, and whether it holds settings. The index and
// a commit are read from git, and only what a check reads: .ledger.toml and
// .ledger/, then the pages, the frozen files and the evidence beyond it
// their settings and log name, each opened as those settings say, and a
// commit's record, at an older format, read through the migrations. The
// working tree is read from disk, what it holds being what git sees there,
// as the index's is what it lists.
func view(ctx context.Context, rd *reader, p project.Project, s Subject) (subjectView, bool, error) {
	repo := rd.repo
	if !s.FromGit() {
		head, _, err := repo.Commit(ctx, "HEAD")
		if err != nil {
			return subjectView{}, false, err
		}
		tree, err := workingTree(ctx, repo, p)
		if err != nil {
			return subjectView{}, false, err
		}
		return subjectView{tree: tree, holdings: p.WorkingHoldings(repo.Runner, tree), p: p, format: p.Settings.Format, tip: head, what: "the working tree"}, true, nil
	}
	src, err := sourceOf(ctx, repo, s)
	if err != nil {
		return subjectView{}, false, err
	}
	everything := func(string) bool { return true }
	ledger, err := src.list([]string{settings.File, project.Dir}, everything)
	if err != nil {
		return subjectView{}, false, err
	}
	sp, ok, err := p.As(ledger, src.what)
	if err != nil || !ok {
		return subjectView{tree: ledger, tip: src.tip, what: src.what}, false, err
	}
	format := sp.Settings.Format
	var plain []Finding
	if sp.Settings.Encrypt {
		if plain, err = plainLines(ledger); err != nil {
			return subjectView{}, false, err
		}
	}
	read := rd.opened
	if s.isCommit() {
		read = rd.current
	}
	if ledger, err = read(ctx, sp, src.at, ledger); err != nil {
		return subjectView{}, false, err
	}
	if sp, _, err = p.As(ledger, src.what); err != nil {
		return subjectView{}, false, err
	}
	beyond, err := src.list(beyondLedger(ledger, sp), checked(sp))
	if err != nil {
		return subjectView{}, false, err
	}
	if beyond, err = rd.opened(ctx, sp, src.at, beyond); err != nil {
		return subjectView{}, false, err
	}
	tree := ledger.Join(beyond)
	holdings := sp.CommitHoldings(repo.Runner, tree)
	if s.index {
		holdings = sp.IndexHoldings(repo.Runner, tree)
	}
	return subjectView{tree: tree, holdings: holdings, p: sp, format: format, tip: src.tip, at: src.at, what: src.what, plain: plain}, true, nil
}

// workingTree is the working tree as a check of it reads it: .ledger/, and
// beyond it the pages, the frozen files and the evidence p's settings and
// log name.
func workingTree(ctx context.Context, repo git.Repo, p project.Project) (project.Tree, error) {
	return p.SeenWorkingTree(ctx, repo.Runner, append([]string{project.Dir}, beyondLedger(p.WorkingTree(), p)...), looked(p.WorkingTree(), p))
}

// source is where the index's or a commit's files are listed from: list
// lists what it holds under paths, reading those want accepts.
type source struct {
	list func(paths []string, want func(string) bool) (git.Tree, error)
	at   string // the commit the files are read from: "" for the index
	tip  string // the commit the subject builds on
	what string // the subject, as a finding names it
}

func sourceOf(ctx context.Context, repo git.Repo, s Subject) (source, error) {
	if !s.isCommit() {
		head, _, err := repo.Commit(ctx, "HEAD")
		list := func(paths []string, want func(string) bool) (git.Tree, error) {
			return repo.IndexTree(ctx, paths, want)
		}
		return source{list: list, tip: head, what: "the index"}, err
	}
	id, ok, err := repo.Commit(ctx, s.rev)
	if err != nil {
		return source{}, err
	}
	if !ok {
		return source{}, fmt.Errorf("--commit %s names no commit", s.rev)
	}
	list := func(paths []string, want func(string) bool) (git.Tree, error) {
		return repo.CommitTree(ctx, id, paths, want)
	}
	return source{list: list, at: id, tip: id, what: "commit " + s.rev}, nil
}

// beyondLedger are the paths beyond .ledger/ a check reads: where the pages
// and frozen files the settings name lie, and the evidence the log names.
func beyondLedger(ledger fs.FS, p project.Project) []string {
	return project.OutsideDir(slices.Concat(p.Pages().Under(), p.Settings.Frozen, evidencePaths(ledger, p.Rules().Kinds)))
}

// evidencePaths are where to list what the log's evidence names, as
// recorded and where the log's moves say it is now, and where each would
// lie read from the repository's root, which a report of it missing
// offers: the folder at the root each lies in, so a submodule it lies
// inside is listed too. None where the log can't be read.
func evidencePaths(tree fs.FS, ks record.Kinds) []string {
	log, err := fs.ReadFile(tree, project.LogPath)
	if err != nil {
		return nil
	}
	lines, err := record.ParseLog(log, ks)
	if err != nil {
		return nil
	}
	moves := record.MovesOf(lines)
	var paths []string
	for _, l := range lines {
		for _, e := range moves.Evidence(l.Entry) {
			for _, ev := range []string{e.Recorded, e.Now} {
				for _, at := range []func(string) (string, bool){record.EvidencePath, record.FromRoot} {
					if p, ok := at(ev); ok {
						paths = append(paths, project.Listed(p))
					}
				}
			}
		}
	}
	return paths
}

// looked are the files a check of the working tree looks at on disk, ledger
// being where it reads the log: those it reads, as checked says, and any
// under the frozen files' paths or the evidence's. A file that lies only
// under the pages' folders, and is no page, it takes as git lists it.
func looked(ledger fs.FS, p project.Project) func(string) bool {
	read := checked(p)
	others := project.OutsideDir(slices.Concat(p.Settings.Frozen, evidencePaths(ledger, p.Rules().Kinds)))
	return func(f string) bool {
		return read(f) || slices.ContainsFunc(others, func(o string) bool { return o == "." || f == o || strings.HasPrefix(f, o+"/") })
	}
}

// checked is whether a file is one a check reads: in .ledger/, a page, or
// frozen.
func checked(p project.Project) func(string) bool {
	pages := p.Pages()
	return func(f string) bool {
		return strings.HasPrefix(f, project.Dir+"/") || pages.Holds(f) || project.Freezes(p.Settings, f)
	}
}
