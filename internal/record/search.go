package record

import (
	"errors"
	"strings"
)

// Query is what Search looks for.
type Query struct {
	Words Words
	All   bool // every entry, not only those in force or open
}

// Words are what a search looks for, each to be held somewhere in an
// entry's text: lower-cased, one word each, and at least one.
type Words []string

// ParseWords reads the words of what was asked for, split at spaces,
// refusing text that holds none.
func ParseWords(asked []string) (Words, error) {
	words := strings.Fields(strings.ToLower(strings.Join(asked, " ")))
	if len(words) == 0 {
		return nil, errors.New("search needs a word to look for")
	}
	return Words(words), nil
}

// Search are the entries in force or open, or with q.All every entry, whose
// text holds every word of q, in any case, in the order made. An entry's
// text is its own prose with its notes', its answer's and its progress's. A
// word equal to an entry's old id, in any case, matches it as well.
func (s *State) Search(q Query) []History {
	var out []History
	for _, id := range s.madeIDs() {
		if !q.All && !s.Live(id) {
			continue
		}
		if h := s.history(id); holdsAll(searchText(h), strings.ToLower(h.Entry.OldID()), q.Words) {
			out = append(out, h)
		}
	}
	return out
}

// searchText is the text Search reads of an entry, lower-cased: its prose,
// then that of its notes, its answer and its progress.
func searchText(h History) string {
	parts := h.Entry.prose()
	for _, n := range h.Notes {
		parts = append(parts, n.prose()...)
	}
	if a := h.Answering; a != nil {
		for _, n := range a.Notes {
			parts = append(parts, n.prose()...)
		}
		if a.Answer != nil {
			parts = append(parts, a.Answer.prose()...)
		}
	}
	if t := h.Trial; t != nil {
		for _, p := range t.Progress {
			parts = append(parts, p.prose()...)
		}
	}
	return strings.ToLower(strings.Join(parts, "\n"))
}

// holdsAll reports whether text holds every word, or the word is oldID.
func holdsAll(text, oldID string, words Words) bool {
	for _, w := range words {
		if w != oldID && !strings.Contains(text, w) {
			return false
		}
	}
	return true
}
