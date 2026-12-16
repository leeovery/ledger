package record

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// appender adds to the end of the log, holding its lock from handing over
// the log's text to writing what next returns.
type appender interface {
	Append(ctx context.Context, next func(log []byte) ([]byte, error)) error
}

// Adder appends entries to the record: the record's only writer.
type Adder struct {
	Log   appender
	Files Files
	Rules Rules
	Now   func() time.Time
	// NewID draws an id for a new entry of the kind with a prefix:
	// RandomID, or a source a test fixes.
	NewID func(Prefix) ID
}

// Add reads one entry from input, a JSON object without an id or a date. It
// gives the entry today's date and, if it makes one, an id NewID draws that
// the log doesn't hold, replays the record with it, and appends it. It
// refuses the entry, and writes nothing, if it breaks a rule, names an id
// that doesn't exist, or names a heading, an evidence path or a research
// report that isn't there, as Places and Missing find them, or names someone
// who isn't the owner, Claude or one of the people now; or if its line is
// one the log holds already, which ParseLog reads as that one entry.
func (a Adder) Add(ctx context.Context, input []byte) (Entry, error) {
	e, err := entryFromInput(input, a.Rules.Kinds)
	if err == nil {
		err = a.Rules.EnsurePeople(e)
	}
	if err != nil {
		return Entry{}, Line{}.refuse(err)
	}
	e.Date = DateOf(a.Now())
	reports, err := a.Files.Reports()
	if err != nil {
		return Entry{}, err
	}
	err = a.Log.Append(ctx, func(log []byte) ([]byte, error) {
		state, err := replayText(log, a.Rules)
		if err != nil {
			return nil, fmt.Errorf("the record doesn't replay, so nothing can be added until it's mended: %w", err)
		}
		if kind, ok := a.Rules.Kinds.MadeBy(e.Type); ok {
			if e.ID, err = state.freshID(kind, a.NewID); err != nil {
				return nil, Line{}.refuse(err)
			}
		}
		l := Line{Entry: e}
		if err := state.Apply(l); err != nil {
			return nil, err
		}
		if problems := slices.Concat(state.References(l), Places(l, a.Files.Frozen), Missing(ctx, l, a.Files, reports)); len(problems) > 0 {
			return nil, errors.Join(problems...)
		}
		line, err := encodeLine(e)
		if err != nil {
			return nil, err
		}
		if n := slices.Index(LineTexts(log), strings.TrimSuffix(string(line), "\n")); n >= 0 {
			return nil, Line{}.refuse(&RepeatedLineError{Num: n + 1, Worded: worded(e)})
		}
		if len(log) > 0 && log[len(log)-1] != '\n' {
			line = append([]byte("\n"), line...)
		}
		return line, nil
	})
	if err != nil {
		return Entry{}, err
	}
	return e, nil
}

// RepeatedLineError is a new entry whose line the log holds already, as a
// change made again on one day can be: a line written twice is read as one
// entry (D121), so it would change nothing.
type RepeatedLineError struct {
	Num    int      // the line of the log that holds it
	Worded []string // the fields of its own wording it holds: text, why, or neither
}

func (e *RepeatedLineError) Error() string {
	return fmt.Sprintf("line %d of the log is this line already, and a line written twice is read as one entry", e.Num)
}

// Fix is how the entry is told apart from the line the log holds: by its
// wording, where it has any, or else by where it was said.
func (e *RepeatedLineError) Fix() string {
	if len(e.Worded) == 0 {
		return "say it under a new heading in today's session file, and name that heading in said"
	}
	return "tell this entry apart by different wording in its " + strings.Join(e.Worded, " or ")
}

// worded are the fields of e's own wording it holds, of text and why.
func worded(e Entry) []string {
	var out []string
	if e.Text != "" {
		out = append(out, "text")
	}
	if e.Why != "" {
		out = append(out, "why")
	}
	return out
}

// entryFromInput reads the entry add is given, which leaves its date, and
// any id it makes, to add.
func entryFromInput(input []byte, ks Kinds) (Entry, error) {
	e, filled, err := readEntry(input, ks)
	if err != nil {
		return Entry{}, err
	}
	excused := []string{"date"}
	if e.makes(ks) {
		excused = append(excused, "id")
	}
	for _, name := range excused {
		if filled[name] {
			return Entry{}, fmt.Errorf("%s is given, but add gives it", name)
		}
	}
	if err := complete(e.Type, ks, filled, excused...); err != nil {
		return Entry{}, err
	}
	return e, nil
}

// reader reads the log's text.
type reader interface {
	Read(ctx context.Context) ([]byte, error)
}

// Loader reads the record and replays it.
type Loader struct {
	Log   reader
	Rules Rules
}

// Load is the record replayed.
func (l Loader) Load(ctx context.Context) (*State, error) {
	text, err := l.Log.Read(ctx)
	if err != nil {
		return nil, err
	}
	return replayText(text, l.Rules)
}

func replayText(text []byte, rules Rules) (*State, error) {
	lines, err := ParseLog(text, rules.Kinds)
	if err != nil {
		return nil, err
	}
	return Replay(lines, rules)
}
