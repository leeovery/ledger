package crypt

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
)

// ErrLocked is returned, wrapped, when a plain line must be sealed and the
// ring holds no key to seal it with.
var ErrLocked = errors.New("the record is locked")

// File is a file to seal: its plain text, and the version git last stored for
// the same path, empty where there is none.
type File struct {
	Plain []byte
	Prior []byte
}

// Seal is the file in stored form, each line sealed on its own, every byte of
// the file kept: blank lines, '\r' and a last line with no newline among
// them. For each line:
//   - a line already in stored form stays as it is;
//   - a plain line whose text the prior version holds keeps that stored line,
//     each taken once, in order, so a line nobody changed never changes;
//   - any other plain line is sealed with the ring's newest key.
//
// With no key in the ring, a plain line is refused: the error matches
// ErrLocked.
func (r Ring) Seal(f File) ([]byte, error) {
	kept := r.storedLines(f.Prior)
	out := make([]byte, 0, 2*len(f.Plain))
	n := 0
	for line := range bytes.Lines(f.Plain) {
		n++
		text, end := cutNewline(line)
		stored, err := r.storeLine(text, kept)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", n, err)
		}
		out = append(out, stored...)
		out = append(out, end...)
	}
	return out, nil
}

// storeLine is one line of a file in stored form, as Seal says.
func (r Ring) storeLine(text []byte, kept storedLines) ([]byte, error) {
	if isStored(text) {
		return text, nil
	}
	if stored, ok := kept.take(text); ok {
		return stored, nil
	}
	newest, ok := r.Newest()
	if !ok {
		return nil, ErrLocked
	}
	return sealLine(newest, text)
}

// Open is the stored file's text: each line in stored form whose key the
// ring holds is opened, and every other line passes through as it is.
func (r Ring) Open(stored []byte) []byte {
	out := make([]byte, 0, len(stored))
	for line := range bytes.Lines(stored) {
		text, end := cutNewline(line)
		if opened, ok := r.openLine(text); ok {
			text = opened
		}
		out = append(out, text...)
		out = append(out, end...)
	}
	return out
}

// Lacks are the ids of the keys that sealed lines in stored, the text of a
// stored file, that the ring doesn't hold, each once, in the order the lines
// name them.
func (r Ring) Lacks(stored []byte) []KeyID {
	var lacks []KeyID
	for line := range bytes.Lines(stored) {
		line, _ = cutNewline(line)
		id, _, ok := parseStored(line)
		if !ok || slices.Contains(lacks, id) {
			continue
		}
		if _, held := r.key(id); !held {
			lacks = append(lacks, id)
		}
	}
	return lacks
}

// Sealed reports whether a line of text is in stored form: still sealed,
// where text is a file as it was opened.
func Sealed(text []byte) bool {
	for line := range bytes.Lines(text) {
		if line, _ = cutNewline(line); isStored(line) {
			return true
		}
	}
	return false
}

// storedLines holds, for each text, the stored lines that hold it, in order.
type storedLines map[string][][]byte

// storedLines are the lines of a stored file that the ring opens, by text.
func (r Ring) storedLines(stored []byte) storedLines {
	held := storedLines{}
	for line := range bytes.Lines(stored) {
		line, _ = cutNewline(line)
		if text, ok := r.openLine(line); ok {
			held[string(text)] = append(held[string(text)], line)
		}
	}
	return held
}

// take is the first stored line holding text not yet taken.
func (s storedLines) take(text []byte) ([]byte, bool) {
	lines := s[string(text)]
	if len(lines) == 0 {
		return nil, false
	}
	s[string(text)] = lines[1:]
	return lines[0], true
}

// cutNewline is line without its newline, and the newline: empty for a last
// line that has none.
func cutNewline(line []byte) (text, end []byte) {
	text = bytes.TrimSuffix(line, []byte("\n"))
	return text, line[len(text):]
}
