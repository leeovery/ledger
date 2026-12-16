package crypt

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
)

// ErrLocked is returned, wrapped, when a line must be sealed and there is no
// key to seal it with.
var ErrLocked = errors.New("the record is locked")

// File is a file to seal: its plain text, and what git last stored that its
// lines may keep the ciphertext of.
type File struct {
	Plain []byte
	// Prior are the versions git last stored of the same path, the one to
	// keep lines from first: none where git stores nothing there.
	Prior [][]byte
	// Moved are what git last stored of files gone from where they were,
	// for a file git stores nothing of: it may be one of them, moved. One
	// holding at least half the file's lines is taken as a prior version,
	// those holding the most first.
	Moved [][]byte
}

// Seal is the file in stored form under the ring, which both opens what
// it holds and seals: SealWith, the ring's own newest key sealing.
func (r Ring) Seal(f File) ([]byte, error) {
	return r.SealWith(r, f)
}

// SealWith is the file in stored form, each line sealed on its own, every
// byte of the file kept: blank lines, '\r' and a last line with no newline
// among them. The ring is every key the machine holds: it opens the prior
// versions, and tells which stored lines a key here opens. A line nobody
// changed keeps its ciphertext, whichever key sealed it (D102):
//   - a line in stored form under a key here keeps the prior stored line
//     that opens to it, as one pasted in before and sealed as text does;
//     else it stays as it is, where a prior version holds it as it is, as
//     one left sealed at checkout, or a copy of the file's own stored line;
//     else it is sealed as text, as one pasted in since, and reads back as
//     it was typed. It aligns with nothing;
//   - every other line is aligned by text with each prior version's in
//     turn, along a line diff, then with each moved version's, the one
//     holding most of its lines first, so a line moves with its neighbours
//     as lines come and go around it. A stored line no key here opens
//     aligns as it is stored, and a plain one with nothing. A line aligned
//     keeps the stored line it aligns with;
//   - a line no version aligns takes, in order, a stored line of its text
//     that no line took, as one moved does;
//   - a line left in stored form, under a key the machine lacks, stays as it
//     is, so a machine without the key passes it through;
//   - any other line is sealed with sealing's newest key.
//
// With no key in sealing, a line to seal is refused: the error matches
// ErrLocked.
func (r Ring) SealWith(sealing Ring, f File) ([]byte, error) {
	var texts, ends [][]byte
	for line := range bytes.Lines(f.Plain) {
		text, end := cutNewline(line)
		texts, ends = append(texts, text), append(ends, end)
	}
	kept := r.kept(texts, f)
	newest, canSeal := sealing.Newest()
	out := make([]byte, 0, 2*len(f.Plain))
	for i, text := range texts {
		stored := kept[i]
		if stored == nil {
			if !canSeal {
				return nil, fmt.Errorf("line %d: %w", i+1, ErrLocked)
			}
			var err error
			if stored, err = sealLine(newest, text); err != nil {
				return nil, fmt.Errorf("line %d: %w", i+1, err)
			}
		}
		out = append(out, stored...)
		out = append(out, ends[i]...)
	}
	return out, nil
}

// Open is the stored file's text: each line in stored form whose key the
// ring holds is opened, and every other line passes through as it is.
func (r Ring) Open(stored []byte) []byte {
	text, _, _ := r.Opened(stored)
	return text
}

// Left is a line a ring left sealed: its number in its file, from 1, and the
// id of the key that sealed it.
type Left struct {
	Line int
	Key  KeyID
}

// Opened is the stored file's text, as Open gives it, and the first line it
// left sealed, a line in stored form that no key in the ring opens, where it
// left one. A line that only reads as one once opened, as one pasted in and
// sealed as text, is text.
func (r Ring) Opened(stored []byte) ([]byte, Left, bool) {
	out := make([]byte, 0, len(stored))
	var first Left
	n := 0
	for line := range bytes.Lines(stored) {
		n++
		text, end := cutNewline(line)
		if opened, ok := r.openLine(text); ok {
			text = opened
		} else if id, _, sealed := parseStored(text); sealed && first.Line == 0 {
			first = Left{Line: n, Key: id}
		}
		out = append(out, text...)
		out = append(out, end...)
	}
	return out, first, first.Line > 0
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

// FirstPlain is the number, from 1, of the first line of stored, the text of
// a file as git stores it, that isn't in stored form, where there is one: a
// line git stored without sealing it, as where it ran without the filter.
// A blank line is a line, sealed like any other.
func FirstPlain(stored []byte) (int, bool) {
	n := 0
	for line := range bytes.Lines(stored) {
		n++
		if text, _ := cutNewline(line); !isStored(text) {
			return n, true
		}
	}
	return 0, false
}

// BlankStored is text with each line in stored form emptied, its line end
// kept, so whatever reads text finds nothing in a line still sealed, and
// every other line where it was.
func BlankStored(text []byte) []byte {
	out := make([]byte, 0, len(text))
	for line := range bytes.Lines(text) {
		body, end := cutNewline(line)
		if isStored(body) {
			body = nil
		}
		out = append(append(out, body...), end...)
	}
	return out
}

// cutNewline is line without its newline, and the newline: empty for a last
// line that has none.
func cutNewline(line []byte) (text, end []byte) {
	text = bytes.TrimSuffix(line, []byte("\n"))
	return text, line[len(text):]
}
