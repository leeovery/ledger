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

// File is a file to seal: its plain text, and what git last stored of the
// same path, empty where there is none. Prior may hold several stored
// versions, one after another, the one to keep lines from first.
type File struct {
	Plain []byte
	Prior []byte
}

// Seal is the file in stored form under the ring, which both opens what
// it holds and seals: SealWith, the ring's own newest key sealing.
func (r Ring) Seal(f File) ([]byte, error) {
	return r.SealWith(r, f)
}

// SealWith is the file in stored form, each line sealed on its own, every
// byte of the file kept: blank lines, '\r' and a last line with no newline
// among them. The ring is every key the machine holds: it opens the prior
// version, and tells which stored lines a key here opens. For each line:
//   - a line in stored form under a key the ring doesn't hold stays as it
//     is, so a machine without the key passes it through;
//   - a line in stored form that the prior version holds stays as it is, as
//     one checked out before its key arrived does;
//   - a line whose text the prior version holds keeps that stored line,
//     each taken once, in order, so a line nobody changed never changes,
//     whichever key sealed it (D102);
//   - any other line is sealed with sealing's newest key. A line in stored
//     form under a key here, that the prior version doesn't hold, is among
//     them: typed or pasted in, it is sealed as text, and reads back as it
//     was typed.
//
// With no key in sealing, a line to seal is refused: the error matches
// ErrLocked.
func (r Ring) SealWith(sealing Ring, f File) ([]byte, error) {
	s := sealer{held: r, prior: r.priorLines(f.Prior)}
	s.newest, s.canSeal = sealing.Newest()
	out := make([]byte, 0, 2*len(f.Plain))
	n := 0
	for line := range bytes.Lines(f.Plain) {
		n++
		text, end := cutNewline(line)
		stored, err := s.store(text)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", n, err)
		}
		out = append(out, stored...)
		out = append(out, end...)
	}
	return out, nil
}

// sealer stores the lines of one file, as SealWith says.
type sealer struct {
	held    Ring // every key the machine holds
	prior   priorLines
	newest  Key // the key that seals, where canSeal
	canSeal bool
}

// store is one line of the file in stored form.
func (s sealer) store(text []byte) ([]byte, error) {
	if s.keeps(text) {
		return text, nil
	}
	if stored, ok := s.prior.take(text); ok {
		return stored, nil
	}
	if !s.canSeal {
		return nil, ErrLocked
	}
	return sealLine(s.newest, text)
}

// keeps reports whether text is a line in stored form that stays as it is:
// no key here opens it, or the prior version holds it.
func (s sealer) keeps(text []byte) bool {
	id, _, ok := parseStored(text)
	if !ok {
		return false
	}
	_, held := s.held.key(id)
	return !held || s.prior.lines[string(text)]
}

// Open is the stored file's text: each line in stored form whose key the
// ring holds is opened, and every other line passes through as it is.
func (r Ring) Open(stored []byte) []byte {
	text, _ := r.Opened(stored)
	return text
}

// Opened is the stored file's text, as Open gives it, and whether it left a
// line sealed: a line in stored form that no key in the ring opens. A line
// that only reads as one once opened, as one pasted in and sealed as text,
// is text.
func (r Ring) Opened(stored []byte) ([]byte, bool) {
	out := make([]byte, 0, len(stored))
	left := false
	for line := range bytes.Lines(stored) {
		text, end := cutNewline(line)
		if opened, ok := r.openLine(text); ok {
			text = opened
		} else {
			left = left || isStored(text)
		}
		out = append(out, text...)
		out = append(out, end...)
	}
	return out, left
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

// priorLines are the lines of a prior version: each line as it is stored,
// and for each text, the stored lines the ring opens to it, in order.
type priorLines struct {
	lines  map[string]bool
	byText map[string][][]byte
}

// priorLines are the lines of prior, a stored file.
func (r Ring) priorLines(prior []byte) priorLines {
	p := priorLines{lines: map[string]bool{}, byText: map[string][][]byte{}}
	for line := range bytes.Lines(prior) {
		line, _ = cutNewline(line)
		p.lines[string(line)] = true
		if text, ok := r.openLine(line); ok {
			p.byText[string(text)] = append(p.byText[string(text)], line)
		}
	}
	return p
}

// take is the first stored line holding text not yet taken.
func (p priorLines) take(text []byte) ([]byte, bool) {
	lines := p.byText[string(text)]
	if len(lines) == 0 {
		return nil, false
	}
	p.byText[string(text)] = lines[1:]
	return lines[0], true
}

// cutNewline is line without its newline, and the newline: empty for a last
// line that has none.
func cutNewline(line []byte) (text, end []byte) {
	text = bytes.TrimSuffix(line, []byte("\n"))
	return text, line[len(text):]
}
