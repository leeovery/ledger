package record

import (
	"bytes"
	"strconv"
	"strings"
)

// Line is an entry and the line of the log it is on, counting from 1; 0 for
// a new entry not yet written.
type Line struct {
	Num   int
	Entry Entry
}

// NewLine is e on line num of the log, from 1, or 0 for a new entry not yet
// written: the one way a line is made, so the entry knows its line too,
// which says which moves its evidence and commits are read through.
func NewLine(num int, e Entry) Line {
	e.line = num
	return Line{Num: num, Entry: e}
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
	for i, raw := range LineTexts(text) {
		if strings.TrimSpace(raw) == "" || seen[raw] {
			continue
		}
		seen[raw] = true
		e, err := entryFromLine([]byte(raw), ks)
		if err != nil {
			return nil, Line{Num: i + 1}.refuse(err)
		}
		lines = append(lines, NewLine(i+1, e))
	}
	return lines, nil
}

// LineTexts are text's lines, each without its line break, \n or \r\n, as
// the log reads them.
func LineTexts(text []byte) []string {
	var out []string
	for line := range bytes.Lines(text) {
		out = append(out, string(bytes.TrimSuffix(bytes.TrimSuffix(line, []byte("\n")), []byte("\r"))))
	}
	return out
}

// ParseLine reads one line of the log, raw, without its line break, which
// must give every field its type requires.
func ParseLine(raw []byte, ks Kinds) (Entry, error) {
	return entryFromLine(raw, ks)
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
