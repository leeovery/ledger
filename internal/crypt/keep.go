package crypt

import (
	"bytes"
	"slices"
)

// kept is, for each of texts, the lines of f's plain text, the stored line
// it keeps, as SealWith says: nil for one to seal.
func (r Ring) kept(texts [][]byte, f File) [][]byte {
	k := keeping{ring: r, keys: lineKeys{}, kept: make([][]byte, len(texts))}
	k.plain = make([]int, len(texts))
	for i, text := range texts {
		k.plain[i] = k.keys.of(text)
	}
	for _, v := range f.Prior {
		k.alignWith(r.versionOf(v, k.keys))
	}
	for _, v := range k.movedHere(f.Moved) {
		k.alignWith(v)
	}
	for i, text := range texts {
		if k.kept[i] == nil {
			k.kept[i] = k.leftFor(text, k.plain[i])
		}
	}
	return k.kept
}

// keeping finds the stored line each line of a file to seal keeps.
type keeping struct {
	ring  Ring
	keys  lineKeys
	plain []int    // the key each line aligns by
	kept  [][]byte // the stored line each keeps: nil for none yet
	left  leftover
}

// movedHere are those of moved that hold at least half the file's lines,
// as its prior versions, those holding the most first.
func (k *keeping) movedHere(moved [][]byte) []version {
	type candidate struct {
		v      version
		shared int
	}
	var here []candidate
	for _, m := range moved {
		v := k.ring.versionOf(m, k.keys)
		if shared := k.shared(v); shared > 0 && 2*shared >= len(k.plain) {
			here = append(here, candidate{v, shared})
		}
	}
	slices.SortStableFunc(here, func(a, b candidate) int { return b.shared - a.shared })
	versions := make([]version, len(here))
	for i, c := range here {
		versions[i] = c.v
	}
	return versions
}

// shared is how many of the file's lines v holds, each of v's lines
// counted once.
func (k *keeping) shared(v version) int {
	unmatched := make(map[int]int)
	for _, key := range k.plain {
		unmatched[key]++
	}
	n := 0
	for _, key := range v.aligns {
		if unmatched[key] > 0 {
			unmatched[key]--
			n++
		}
	}
	return n
}

// alignWith aligns the lines no version has aligned yet with v's, and
// leaves v's lines none aligned with for the lines that are left.
func (k *keeping) alignWith(v version) {
	var open, keys []int
	for i, stored := range k.kept {
		if stored == nil {
			open, keys = append(open, i), append(keys, k.plain[i])
		}
	}
	taken := make([]bool, len(v.lines))
	for i, j := range align(keys, v.aligns) {
		if j >= 0 {
			k.kept[open[i]], taken[j] = v.lines[j], true
		}
	}
	for j, line := range v.lines {
		if !taken[j] && v.aligns[j] >= 0 {
			k.left.add(v.aligns[j], line)
		}
	}
}

// leftFor is the stored line a line no version aligned keeps, nil for none:
// a line left of the same text, or the line itself where it stays sealed.
func (k *keeping) leftFor(text []byte, key int) []byte {
	if stored, ok := k.left.take(key); ok {
		return stored
	}
	id, _, ok := parseStored(text)
	if !ok {
		return nil
	}
	if _, held := k.ring.key(id); !held || k.left.takeLine(text) {
		return text
	}
	return nil
}

// version is a version git stored: its lines as stored, and the key each
// aligns by.
type version struct {
	lines  [][]byte
	aligns []int
}

// versionOf is stored, a version git stored, each line aligning by its text
// where the ring opens it, and as it is stored where no key here does. A
// plain line aligns by a key of its own that is never a line's, so no line
// keeps a line git stored plain.
func (r Ring) versionOf(stored []byte, keys lineKeys) version {
	var v version
	for line := range bytes.Lines(stored) {
		line, _ = cutNewline(line)
		key := -1 - len(v.lines)
		if text, ok := r.openLine(line); ok {
			key = keys.of(text)
		} else if isStored(line) {
			key = keys.of(line)
		}
		v.lines, v.aligns = append(v.lines, line), append(v.aligns, key)
	}
	return v
}

// lineKeys number each text, so lines align by number.
type lineKeys map[string]int

func (k lineKeys) of(text []byte) int {
	n, ok := k[string(text)]
	if !ok {
		n = len(k)
		k[string(text)] = n
	}
	return n
}

// leftover are the prior stored lines no line aligned with, each taken at
// most once: by the key it aligns by, in order, or as the line it is.
type leftover struct {
	lines [][]byte
	taken []bool
	byKey map[int][]int // indexes into lines, in order
}

func (l *leftover) add(key int, stored []byte) {
	if l.byKey == nil {
		l.byKey = make(map[int][]int)
	}
	l.byKey[key] = append(l.byKey[key], len(l.lines))
	l.lines, l.taken = append(l.lines, stored), append(l.taken, false)
}

// take takes the first line not yet taken that aligns by key.
func (l *leftover) take(key int) ([]byte, bool) {
	for _, i := range l.byKey[key] {
		if !l.taken[i] {
			l.taken[i] = true
			return l.lines[i], true
		}
	}
	return nil, false
}

// takeLine takes the first line not yet taken that is stored as stored.
func (l *leftover) takeLine(stored []byte) bool {
	for i, line := range l.lines {
		if !l.taken[i] && bytes.Equal(line, stored) {
			l.taken[i] = true
			return true
		}
	}
	return false
}
