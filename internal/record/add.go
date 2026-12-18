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
	Log     appender
	Files   Files
	Commits Commits
	Rules   Rules
	Now     func() time.Time
	// NewID draws an id for a new entry of the kind with a prefix:
	// RandomID, or a source a test fixes.
	NewID func(Prefix) ID
	// Keyboard is the machine's person, by id, as ledger.person in git's
	// config gives it: "" where it gives none.
	Keyboard Person
}

// Add reads one entry from input, a JSON object without an id, a date or a
// with. It reads each commit the entry names, and the commit a moved entry
// moves one to, as its full hash, refusing one the repository doesn't hold,
// saying where a move took it where one did; and each person and contact it names, by
// name or id, as their id; gives one of Claude's entries the Keyboard's id
// in with, and a question that names no one the Keyboard in for (D8vx7x,
// D49yqu); fills in
// a section its said or cites names by its heading alone, or its day and
// heading, with today and the Keyboard (D2raru); gives it today's date and,
// if it makes one, an id NewID draws that the log doesn't hold; replays the
// record with it, and appends it. It refuses the entry,
// and writes nothing, while the Keyboard isn't one of the people; if it
// breaks a rule, names an id that doesn't exist, or names a heading, an
// evidence path or a research report that isn't there, as Places and Missing
// find them, saying where a move took evidence that isn't there, where one
// did; if, a moved entry, it moves nothing an entry stands at now, or to a
// path or report that isn't there; if it names a name that matches no one of the people or
// contacts now, or one of the people who has left, in by, for, agreed or
// with; or if its line is one the log holds already, which ParseLog reads
// as that one entry.
func (a Adder) Add(ctx context.Context, input []byte) (Entry, error) {
	given, err := entryFromInput(input, a.Rules.Kinds)
	if err != nil {
		return Entry{}, Line{}.refuse(err)
	}
	reports, err := a.Files.Reports()
	if err != nil {
		return Entry{}, err
	}
	var e Entry
	// The people are judged under the log's lock, once its guard has passed
	// the record's format: a record of another lists them otherwise.
	err = a.Log.Append(ctx, func(log []byte) ([]byte, error) {
		var err error
		if e, err = a.named(given); err != nil {
			return nil, err
		}
		state, err := replayText(log, a.Rules)
		if err != nil {
			return nil, fmt.Errorf("the record doesn't replay, so nothing can be added until it's mended: %w", err)
		}
		if e, err = resolveCommits(ctx, e, a.Commits, state.moves); err != nil {
			return nil, Line{}.refuse(err)
		}
		if kind, ok := a.Rules.Kinds.MadeBy(e.Type); ok {
			if e.ID, err = state.freshID(kind, a.NewID); err != nil {
				return nil, Line{}.refuse(err)
			}
		}
		l := Line{Entry: e}
		moving := state.moving(ctx, l, a.Files, reports)
		if err := state.Apply(l); err != nil {
			return nil, err
		}
		problems := slices.Concat(state.References(l), state.Speaks(l), Places(l, a.Files.Frozen), moving, state.moves.pointOn(Missing(ctx, l, a.Files, reports, state.moves)))
		if len(problems) > 0 {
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

// named is e as add writes it: each person and contact it names by their
// id, the Keyboard in with, on one of Claude's entries, and in for, on a
// question that names no one; each section it names whole, today's and the
// Keyboard's where it leaves them out; and dated today. It refuses while
// the Keyboard isn't one of the people still on the project, a name that
// matches no one, and one of the people who has left, in by, for, agreed or
// with (D3nyz2).
func (a Adder) named(e Entry) (Entry, error) {
	if err := a.Rules.People.Joined(a.Keyboard); err != nil {
		return Entry{}, err
	}
	e, err := a.Rules.Resolve(e)
	if err != nil {
		return Entry{}, Line{}.refuse(err)
	}
	if e.By == Claude {
		e.With = a.Keyboard
	}
	if e.Type == TypeQuestion && e.For == "" {
		e.For = a.Keyboard
	}
	if err := a.Rules.EnsureStaying(e); err != nil {
		return Entry{}, Line{}.refuse(err)
	}
	e.Date = DateOf(a.Now())
	e.Said = e.Said.filled(e.Date, a.Keyboard)
	for i, c := range e.Cites {
		e.Cites[i] = c.filled(e.Date, a.Keyboard)
	}
	return e, nil
}

// UnjoinedError is a machine whose person isn't one of the project's people:
// none set in git's config, or one the project doesn't know.
type UnjoinedError struct {
	Keyboard Person // "" where git's config names none
}

func (e *UnjoinedError) Error() string {
	if e.Keyboard == "" {
		return "this machine's person isn't one of the project's people: git's config sets no ledger.person, so nothing says whose session this is"
	}
	return fmt.Sprintf("this machine's person, %s in git's config, isn't one of the project's people, so nothing says whose session this is", e.Keyboard)
}

// Fix is how the person at the keyboard joins.
func (*UnjoinedError) Fix() string {
	return "join the project, as the person at the keyboard: ledger join --name NAME"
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
	excused := []string{"date", "with"}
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
