package check

import (
	"context"
	"fmt"

	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// unmigratedMerge is the one problem with v, the working tree or the
// index, where a merge under way, as s and what it keeps, held, say, joins
// a branch that never migrated: its log holds a line of a branch at a
// format older than the one v's Ledger writes, as that branch holds it,
// which the migrations rewrite, as union merging its log brings back its
// lines in their old shape. Every other problem such lines make is the same
// one, so this is all a check says; and whether it is is asked only where
// the check found a problem, as it reads each branch. A branch it can't
// open is passed over.
func unmigratedMerge(ctx context.Context, rd *reader, v subjectView, s Subject, held lineage) (Finding, bool, error) {
	if v.tip == "" || !held.merging(s) {
		return Finding{}, false, nil // a merge joins a branch to a commit
	}
	log, err := read(v.tree, project.LogPath)
	if err != nil {
		return Finding{}, false, err
	}
	holds := make(map[string]bool)
	for _, line := range record.LineTexts(log.data) {
		holds[line] = true
	}
	branches, err := rd.repo.Branches(ctx)
	if err != nil {
		return Finding{}, false, err
	}
	for _, b := range branches {
		format, old, err := oldShapeLines(ctx, rd, v.p, b.Commit)
		if err != nil {
			return Finding{}, false, err
		}
		for _, line := range old {
			if holds[line] {
				return unmigratedFinding(b.Name, format, v.p.Writes()), true, nil
			}
		}
	}
	return Finding{}, false, nil
}

// oldShapeLines are the lines of the log the commit holds, where it is at a
// format older than the one p's Ledger writes, that the migrations rewrite,
// and that format; none where it isn't older, or a line of it stays sealed.
func oldShapeLines(ctx context.Context, rd *reader, p project.Project, commit string) (int, []string, error) {
	format, err := formatAt(ctx, rd.repo, commit)
	if err != nil || format == 0 || format >= p.Writes() {
		return 0, nil, err
	}
	t, err := rd.repo.CommitTree(ctx, commit, []string{settings.File, project.Dir}, everything)
	if err != nil {
		return 0, nil, err
	}
	opened, lock, err := p.Opened(ctx, rd.keys, commit, t)
	if err != nil || lock.Locked() {
		return 0, nil, err
	}
	migrated, err := migrate.Current(rd.migrations, p, opened)
	if err != nil {
		return 0, nil, fmt.Errorf("read commit %s as format %d: %w", commit, p.Writes(), err)
	}
	before, err := read(opened, project.LogPath)
	if err != nil {
		return 0, nil, err
	}
	after, err := read(migrated, project.LogPath)
	if err != nil {
		return 0, nil, err
	}
	rewritten := make(map[string]bool)
	for _, line := range record.LineTexts(after.data) {
		rewritten[line] = true
	}
	var old []string
	for _, line := range record.LineTexts(before.data) {
		if !rewritten[line] {
			old = append(old, line)
		}
	}
	return format, old, nil
}

// unmigratedFinding is the problem with a merge that brings back the lines
// of branch, at format, as they stood before any migration to the format
// writes.
func unmigratedFinding(branch string, format, writes int) Finding {
	return Finding{File: project.LogPath, Text: fmt.Sprintf(
		"holds lines from %s, a branch at format %d, older than this Ledger, which writes format %d, as they stood before any migration: "+
			"abort the merge with git merge --abort, run ledger migrate on %s and commit, then merge again",
		branch, format, writes, branch)}
}
