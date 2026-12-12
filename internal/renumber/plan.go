package renumber

import (
	"bytes"
	"fmt"
	"slices"

	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// Input is what renumbering reads: the default branch's log where HEAD meets
// it, and the branch's.
type Input struct {
	Rules   record.Rules
	Branch  string // the default branch, as a refusal names it
	BaseLog []byte // the default branch's log, at its merge base with HEAD
	Log     []byte // the branch's log
}

// Change is a line that names ids renumbering moves: one of the log's,
// rewritten, or one of a page's or a session file's, left for a person.
type Change struct {
	File  string // from the repository's root
	Line  int    // from 1
	Moved []record.Renumbered
	Many  []record.ID // of a page's or a session file's line, the ids moved it mentions more than once
}

// Result is what renumbering does: each id it moves, each line of the log it
// rewrites, and the log renumbered; and the branch's own lines of the pages
// and session files that name a moved id, each a question of whether it
// means the branch's entry. Where it moves no id, it changes nothing.
// Repeated is a renumbering done already and not yet committed, found again.
type Result struct {
	Moved    []record.Renumbered
	Changes  []Change
	Log      []byte
	Mentions []Change
	Repeated bool
}

// Plan renumbers the branch's own entries: the log's lines after the
// default branch's log, by position. In order, each takes the next free id
// of its kind; one already next keeps its id. Every mention of an id it
// moves in the branch's own lines, in the fields that name ids and in the
// words, follows it: before the rebase, the branch couldn't name the default
// branch's newer entries, so there a mention means the branch's own.
//
// It refuses a log that doesn't open with the default branch's, two of the
// branch's entries with one id, and two that make ids and are the same but
// for their ids, the sign that a rebase replayed an earlier renumbering.
//
// Plan reads nothing but in, so ledger renumber and the check that accepts
// its commit make the same of the same logs.
func Plan(in Input) (Result, error) {
	own, err := ownEntries(in)
	if err != nil {
		return Result{}, err
	}
	m, err := moves(in, own)
	if err != nil || len(m.moved) == 0 {
		return Result{}, err
	}
	log, changes, err := m.rewriteLog(in.Log, own)
	if err != nil {
		return Result{}, err
	}
	return Result{Moved: m.moved, Changes: changes, Log: log}, nil
}

// Pending is the renumbering of HEAD's log, headLog, that in's log holds
// and isn't yet committed: what Plan makes of HEAD's log, where in's log
// opens with it, marked Repeated. It's nothing where Plan moves nothing in
// HEAD's log, or refuses it, as HEAD's log as it stands is then all there
// is to renumber.
func Pending(in Input, headLog []byte) Result {
	planned, err := Plan(Input{Rules: in.Rules, Branch: in.Branch, BaseLog: in.BaseLog, Log: headLog})
	if err != nil || len(planned.Moved) == 0 || !bytes.HasPrefix(in.Log, planned.Log) {
		return Result{}
	}
	planned.Repeated = true
	return planned
}

// ownEntries are the lines of the branch's log after the default branch's.
func ownEntries(in Input) ([]record.Line, error) {
	if !bytes.HasPrefix(in.Log, in.BaseLog) {
		n := record.FirstDifference(in.Log, in.BaseLog)
		return nil, fmt.Errorf("line %d of the log isn't %s's line %d, though the log must open with every line %s holds: "+
			"put %s's text back from there, the branch's own lines after it, then renumber", n, in.Branch, n, in.Branch, in.Branch)
	}
	lines, err := record.ParseLog(in.Log, in.Rules.Kinds)
	if err != nil {
		return nil, err
	}
	shared := 0
	for range bytes.Lines(in.BaseLog) {
		shared++
	}
	return slices.DeleteFunc(lines, func(l record.Line) bool { return l.Num <= shared }), nil
}

// mapping is the ids renumbering moves: in order, and each to its new id.
type mapping struct {
	moved []record.Renumbered
	to    map[record.ID]record.ID
	sc    record.Scanner
}

// moves gives each of the branch's own entries the next free id after the
// default branch's highest of its kind, once it has refused what renumbering
// can't tell apart.
func moves(in Input, own []record.Line) (mapping, error) {
	baseLines, err := record.ParseLog(in.BaseLog, in.Rules.Kinds)
	if err != nil {
		return mapping{}, fmt.Errorf("what %s holds of the log: %w", in.Branch, err)
	}
	held, err := record.Replay(baseLines, in.Rules)
	if err != nil {
		return mapping{}, fmt.Errorf("what %s holds of the log: %w", in.Branch, err)
	}
	m := mapping{to: make(map[record.ID]record.ID), sc: in.Rules.Kinds.Scanner()}
	made, err := m.made(own, in.Rules.Kinds)
	if err != nil {
		return mapping{}, err
	}
	all, err := held.Renumber(made)
	if err != nil {
		return mapping{}, err
	}
	for _, r := range all {
		if r.From != r.To {
			m.moved = append(m.moved, r)
			m.to[r.From] = r.To
		}
	}
	return m, nil
}

// made are the ids the branch's own entries make, in order. Two entries that
// make ids and are the same but for them, or that make one id, are refused:
// the same but for their ids, one becoming the other under one renaming of
// the branch's own ids, which a mention of another id can't follow.
func (m mapping) made(own []record.Line, ks record.Kinds) ([]record.ID, error) {
	var making []record.Line
	ownIDs := make(map[record.ID]bool)
	for _, l := range own {
		if _, ok := ks.MadeBy(l.Entry.Type); ok {
			making = append(making, l)
			ownIDs[l.Entry.ID] = true
		}
	}
	isOwn := func(id record.ID) bool { return ownIDs[id] }
	var ids []record.ID
	byID := make(map[record.ID]int)
	byShape := make(map[string]int)
	for _, l := range making {
		shape, err := record.Encode(l.Entry.ButForIDs(m.sc, isOwn))
		if err != nil {
			return nil, err
		}
		if n, again := byShape[string(shape)]; again {
			return nil, fmt.Errorf("lines %d and %d of the log are one entry but for their ids, so a rebase replayed an earlier renumbering: "+
				"go back to before that rebase (git reset --hard ORIG_HEAD, if it was the last thing done), squash the branch into one commit, "+
				"then rebase again; renumber changed nothing", n, l.Num)
		}
		if n, again := byID[l.Entry.ID]; again {
			return nil, fmt.Errorf("lines %d and %d of the log are each the branch's own %s: renumber can't tell which one a mention names, so it changed nothing",
				n, l.Num, l.Entry.ID)
		}
		byShape[string(shape)], byID[l.Entry.ID] = l.Num, l.Num
		ids = append(ids, l.Entry.ID)
	}
	return ids, nil
}

// movesOf are the moves of these ids, in the order the ids moved.
func (m mapping) movesOf(ids []record.ID) []record.Renumbered {
	var out []record.Renumbered
	for _, r := range m.moved {
		if slices.Contains(ids, r.From) {
			out = append(out, r)
		}
	}
	return out
}

// rewriteLog renumbers the branch's own lines of the log: every field that
// names ids, and the words.
func (m mapping) rewriteLog(log []byte, own []record.Line) ([]byte, []Change, error) {
	raw := bytes.SplitAfter(log, []byte("\n"))
	var changes []Change
	for _, l := range own {
		e, ids := l.Entry.Renumbered(m.to, m.sc)
		if len(ids) == 0 {
			continue
		}
		line, err := record.Encode(e)
		if err != nil {
			return nil, nil, err
		}
		raw[l.Num-1] = append(line, '\n')
		changes = append(changes, Change{File: project.LogPath, Line: l.Num, Moved: m.movesOf(ids)})
	}
	return bytes.Join(raw, nil), changes, nil
}
