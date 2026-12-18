package check

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// rewrite9 is the guard's one allowance (D55v7q): format 9's migration, a
// one-off, rewrote committed lines in place, in the first commit that moved
// the record across format 9, and in no other. A commit from before format
// 9, kept by a subject at format 9 or later, is read with each line that
// migration rewrote as the line that took its place, as the migration
// commit holds it, so every rule of the lineage compares like with like.
// The migration commit may only rewrite a line as migrate.Rewrites allows,
// so a line it changed otherwise, or dropped, keeps its old text, which the
// subject then doesn't keep. Any later commit is held to the migration
// commit's lines, as every commit is.
type rewrite9 struct {
	// lines gives each line the migration rewrote, mapped to the line that
	// took its place; found once, on first asking.
	lines func() (map[string]string, error)
}

// across is t, the tree of a commit at the format before, as a subject at
// the format after keeps it: where the record moves across format 9
// between them, its log read with each line the migration rewrote as what
// it became; t as it is otherwise.
func (r rewrite9) across(t git.Tree, before, after int) (git.Tree, error) {
	if !migrate.CrossesRewrite(before, after) {
		return t, nil
	}
	log, err := read(t, project.LogPath)
	if err != nil || !log.ok {
		return t, err
	}
	lines, err := r.lines()
	if err != nil || len(lines) == 0 {
		return t, err
	}
	return t.Changed(map[string][]byte{project.LogPath: migrate.Became(log.data, lines)}, nil), nil
}

// migrations9 finds, in repo, the commit that moved the record across
// format 9, each tree read by read, with the record's format its settings
// named before the migrations read it, and each log by ks.
type migrations9 struct {
	repo git.Repo
	read func(commit string) (git.Tree, int, error)
	ks   record.Kinds
}

// rewritten are the lines the migration to format 9 rewrote, each mapped
// to the line that took its place, as migrate.Rewritten finds them, in the
// history of tips, the commits the subject is made of: the first commit
// there to move the record across format 9, one with no commit at format 9
// or later before it, as the commit that moved it back and on again isn't.
// Where tips hold no commit at format 9 or later, the subject s itself, v
// its view, may be the migration: the index or the working tree on HEAD,
// the one tip, with no merge under way, as a merge takes the migration from
// the branch it joins, and never makes it.
func (m migrations9) rewritten(ctx context.Context, tips []string, v subjectView, s Subject) (map[string]string, error) {
	edits, err := m.repo.Edits(ctx, tips, settings.File)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string)
	moves := crossings(edits)
	if len(moves.atNine) == 0 {
		if !s.isCommit() && len(tips) == 1 {
			return out, m.subjectMigrates(tips[0], v.tree, v.format, out)
		}
		return out, nil
	}
	firsts, err := moves.firsts(ctx, m.repo)
	if err != nil {
		return nil, err
	}
	for _, c := range firsts {
		before, _, err := m.read(c.Parents[0])
		if err != nil {
			return nil, err
		}
		now, _, err := m.read(c.Commit)
		if err != nil {
			return nil, err
		}
		if err := m.add(before, now, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// subjectMigrates adds to out the lines the subject rewrote, its tree after
// at the format to, made on head, where it moves the record across format
// 9 from head.
func (m migrations9) subjectMigrates(head string, after fs.FS, to int, out map[string]string) error {
	before, format, err := m.read(head)
	if err != nil || !migrate.CrossesRewrite(format, to) {
		return err
	}
	return m.add(before, after, out)
}

// add adds to out each line of before's log that after's log rewrote, as
// migrate.Rewritten finds them, mapped to what it became, the first found
// kept.
func (m migrations9) add(before, after fs.FS, out map[string]string) error {
	old, err := read(before, project.LogPath)
	if err != nil {
		return err
	}
	now, err := read(after, project.LogPath)
	if err != nil {
		return err
	}
	for line, became := range migrate.Rewritten(old.data, now.data, m.ks) {
		if _, seen := out[line]; !seen {
			out[line] = became
		}
	}
	return nil
}

// moves9 are the commits of a history that set the record at format 9 or
// later, atNine, and of them, those that moved it there from an older
// format, across.
type moves9 struct {
	atNine, across []git.Parented
}

// crossings are the moves9 of edits, each a commit's edit to the settings.
func crossings(edits []git.Edit) moves9 {
	var m moves9
	for _, c := range migrate.FormatChanges(edits) {
		if project.Older(c.To, migrate.RewriteFormat) {
			continue
		}
		m.atNine = append(m.atNine, c.Parented)
		if c.Moved() && migrate.CrossesRewrite(c.From, c.To) {
			m.across = append(m.across, c.Parented)
		}
	}
	return m
}

// firsts are the commits of m.across with no commit of m.atNine but
// themselves before them, as repo tells it.
func (m moves9) firsts(ctx context.Context, repo git.Repo) ([]git.Parented, error) {
	var firsts []git.Parented
	for _, c := range m.across {
		first := true
		for _, n := range m.atNine {
			if n.Commit == c.Commit || !first {
				continue
			}
			before, err := repo.IsAncestor(ctx, n.Commit, c.Commit)
			if err != nil {
				return nil, err
			}
			first = !before
		}
		if first {
			firsts = append(firsts, c)
		}
	}
	return firsts, nil
}

// movedBack is the problem with s, v its view, a commit whose settings name
// a format older than one of its parents' does: a format only ever moves
// on, as ledger migrate moves it, so a commit moving it back, as a revert
// of a migration does, would let a later commit cross format 9 again. Only
// a commit older than the format its Ledger writes can be one; none where
// s is no such commit.
func movedBack(ctx context.Context, repo git.Repo, v subjectView, s Subject) ([]Finding, error) {
	if !s.isCommit() || !project.Older(v.format, v.p.Writes()) {
		return nil, nil
	}
	parents, err := repo.Parents(ctx, v.tip)
	if err != nil {
		return nil, err
	}
	for _, parent := range parents {
		format, err := formatAt(ctx, repo, parent)
		if err != nil {
			return nil, err
		}
		if v.format < format {
			return []Finding{{File: settings.File, Text: fmt.Sprintf("moves the record's format back, from %d to %d: a format only ever moves on, as ledger migrate moves it; "+
				"put format = %d back", format, v.format, format)}}, nil
		}
	}
	return nil, nil
}

// leftoverWorksheet is the report of format 9's worksheet where s, v its
// view, holds one once the record is at format 9 or later: a leftover of
// the one-off, as a teammate's is once a pull brings the migration in, to
// delete. The working tree's is read on disk, as git keeps it out of what
// it lists there.
func leftoverWorksheet(v subjectView, s Subject) ([]Finding, error) {
	if project.Older(v.format, migrate.RewriteFormat) {
		return nil, nil
	}
	held := v.tree.Holds(migrate.Worksheet9)
	if !s.FromGit() {
		_, err := os.Stat(filepath.Join(v.p.Root, filepath.FromSlash(migrate.Worksheet9)))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		held = err == nil
	}
	if !held {
		return nil, nil
	}
	return []Finding{{File: migrate.Worksheet9, Text: "is left over from format 9's one-off migration, which is done: delete it"}}, nil
}
