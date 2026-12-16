package record

import (
	"bytes"
	"strconv"
)

// Line is an entry and the line of the log it is on, counting from 1; 0 for
// a new entry not yet written.
type Line struct {
	Num   int
	Entry Entry
}

// Where names the line in a message: .ledger/record.jsonl:12, or "new entry".
func (l Line) Where() string {
	if l.Num == 0 {
		return "new entry"
	}
	return LogPath + ":" + strconv.Itoa(l.Num)
}

// LineError is a problem with one line of the log, or with a new entry.
type LineError struct {
	Num int // the line's number, from 1; 0 for a new entry not yet written
	Err error
}

func (e *LineError) Error() string {
	return Line{Num: e.Num}.Where() + ": " + e.Err.Error()
}

func (e *LineError) Unwrap() error { return e.Err }

// refuse is err, said of this line.
func (l Line) refuse(err error) error {
	return &LineError{Num: l.Num, Err: err}
}

// ParseLog reads the entries of the log's text, in order. A line of spaces
// alone is skipped, as is a line exactly as one before it, which a commit
// replayed onto a branch holding it brings in, and git's union rule keeps
// (D121): it is one entry, the first. The text is read as opened, so in a
// record kept encrypted a sealed line matches its plain twin. Any other line
// is one entry, or the error names it.
func ParseLog(text []byte, ks Kinds) ([]Line, error) {
	var lines []Line
	seen := make(map[string]bool)
	n := 0
	for raw := range bytes.Lines(text) {
		n++
		raw = bytes.TrimSuffix(bytes.TrimSuffix(raw, []byte("\n")), []byte("\r"))
		if len(bytes.TrimSpace(raw)) == 0 || seen[string(raw)] {
			continue
		}
		seen[string(raw)] = true
		l := Line{Num: n}
		e, err := entryFromLine(raw, ks)
		if err != nil {
			return nil, l.refuse(err)
		}
		l.Entry = e
		lines = append(lines, l)
	}
	return lines, nil
}

// entryFromLine reads one line of the log, which must give every field its
// type requires.
func entryFromLine(raw []byte, ks Kinds) (Entry, error) {
	e, filled, err := readEntry(raw, ks)
	if err != nil {
		return Entry{}, err
	}
	if err := complete(e.Type, ks, filled); err != nil {
		return Entry{}, err
	}
	return e, nil
}

// FirstDifference is the line of now, from 1, where now first differs from
// old: where old's text has a line now lacks, the line after now's last.
func FirstDifference(now, old []byte) int {
	same := 0
	for same < len(now) && same < len(old) && now[same] == old[same] {
		same++
	}
	return bytes.Count(now[:same], []byte("\n")) + 1
}
