package check

import (
	"context"
	"io/fs"

	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/renumber"
)

// renumbering reports the working tree's log renumbered and not yet
// committed, as renumber.Pending finds it: the ids moved, then each line
// renumber asks about, in HEAD's text, so a question left unanswered still
// points back until the renumbering is committed. The index and a commit
// report nothing, as committing the index is what ends it. Where what it
// reads of the base or HEAD stays locked on this machine, it reports
// nothing, and the reader notes the lock.
func renumbering(ctx context.Context, rd *reader, v subjectView, l lineage, s Subject) ([]Finding, error) {
	if s.FromGit() || l.base == nil {
		return nil, nil
	}
	logs := make([]text, 3)
	for i, tree := range []fs.FS{v.tree, l.refs[0].tree, l.base.tree} {
		var err error
		if logs[i], err = read(tree, project.LogPath); err != nil {
			return nil, err
		}
	}
	in := renumber.Input{Rules: v.p.Rules(), Branch: l.base.name, BaseLog: logs[2].data, Log: logs[0].data}
	pending := renumber.Pending(in, logs[1].data)
	if len(pending.Moved) == 0 {
		return nil, nil
	}
	base, read, err := rd.textAt(ctx, v.p, l.base.commit)
	if err != nil || !read {
		return nil, err
	}
	head, read, err := rd.textAt(ctx, v.p, v.tip)
	if err != nil || !read {
		return nil, err
	}
	questions, err := renumber.Questions(v.p, pending.Moved, head, base)
	if err != nil {
		return nil, err
	}
	found := []Finding{{
		File: project.LogPath,
		Text: "renumbered, not yet committed: " + renumber.Moves(pending.Moved) +
			"; until the log is committed, ledger renumber repeats these moves and its questions",
	}}
	for _, q := range questions {
		found = append(found, Finding{File: q.File, Line: q.Line, Text: "renumbered: " + q.Question()})
	}
	return found, nil
}
