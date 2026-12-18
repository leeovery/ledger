package check

import (
	"context"
	"io/fs"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/settings"
)

// rewrite9 is the guard's one allowance (D55v7q): format 9's migration, a
// one-off, rewrote committed lines in place, in the commit that moved the
// record across format 9 and in no other. A commit from before format 9,
// kept by a subject at format 9 or later, is read with each line that
// migration rewrote as the line that took its place, as the migration
// commit holds it, so every rule of the lineage compares like with like.
// The migration commit may only rewrite a line as migrate.Rewrites allows,
// so a line it changed otherwise, or dropped, keeps its old text, which the
// subject then doesn't keep. Any later commit is held to the migration
// commit's lines, as every commit is.
type rewrite9 struct {
	// lines gives each line the lineage's migration commits rewrote, mapped
	// to the line that took its place; found once, on first asking.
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

// migrations9 finds, in repo, the commits that moved the record across
// format 9, each tree read by read, with the record's format its settings
// named before the migrations read it.
type migrations9 struct {
	repo git.Repo
	read func(commit string) (git.Tree, int, error)
}

// rewritten are the lines the migration commits of the lineage of v, the
// subject s, rewrote, each mapped to the line that took its place, as
// migrate.Rewritten finds them, the first found kept: the subject itself,
// where it is the index or the working tree and HEAD, v's tip, is before
// format 9; and each commit v's tip or any ref holds, beyond bases, whose
// parent is before format 9 and which is not, as it changed the settings.
func (m migrations9) rewritten(ctx context.Context, v subjectView, s Subject, bases []git.Branch) (map[string]string, error) {
	out := make(map[string]string)
	ks := v.p.Rules().Kinds
	add := func(before, after fs.FS) error {
		old, err := read(before, project.LogPath)
		if err != nil {
			return err
		}
		now, err := read(after, project.LogPath)
		if err != nil {
			return err
		}
		for line, became := range migrate.Rewritten(old.data, now.data, ks) {
			if _, seen := out[line]; !seen {
				out[line] = became
			}
		}
		return nil
	}
	if !s.isCommit() {
		head, format, err := m.read(v.tip)
		if err != nil {
			return nil, err
		}
		if migrate.CrossesRewrite(format, v.format) {
			if err := add(head, v.tree); err != nil {
				return nil, err
			}
		}
	}
	not := make([]string, len(bases))
	for i, b := range bases {
		not[i] = b.Commit
	}
	changes, err := m.repo.Changing(ctx, v.tip, not, settings.File)
	if err != nil {
		return nil, err
	}
	for _, c := range changes {
		if err := m.across(ctx, c, add); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// across hands add each of c's parents and c, read, where c moved the
// record across format 9 from that parent.
func (m migrations9) across(ctx context.Context, c git.Parented, add func(before, after fs.FS) error) error {
	format, err := formatAt(ctx, m.repo, c.Commit)
	if err != nil || project.Older(format, migrate.RewriteFormat) {
		return err
	}
	for _, parent := range c.Parents {
		before, err := formatAt(ctx, m.repo, parent)
		if err != nil {
			return err
		}
		if !migrate.CrossesRewrite(before, format) {
			continue
		}
		old, _, err := m.read(parent)
		if err != nil {
			return err
		}
		now, _, err := m.read(c.Commit)
		if err != nil {
			return err
		}
		if err := add(old, now); err != nil {
			return err
		}
	}
	return nil
}
