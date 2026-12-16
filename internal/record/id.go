package record

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// ID names an entry or a research report: its kind's prefix, then either a
// number, as D12, or a digit from 2 to 9 and four characters drawn at
// random, not all digits, as D7k2mx. Ledger gives new entries random ids; numbered ids,
// made before, stay valid, and a research report's is always numbered.
type ID string

// Prefix is the capital letters an id starts with, naming its kind.
type Prefix string

// ResearchPrefix starts a research report's id: R6 is the report in
// .ledger/research/ whose name starts 06-.
const ResearchPrefix Prefix = "R"

// ErrNotAnID is returned, wrapped, for text that isn't an id.
var ErrNotAnID = errors.New("not an id")

const (
	// randomChars are the characters of a random id after its prefix: the
	// digits 2 to 9 and the lower-case letters but i, l and o, so none reads
	// as another.
	randomChars = "23456789abcdefghjkmnpqrstuvwxyz"
	// randomFirst are those a random id's first character is drawn from:
	// a digit, so no word such as Draft or Event reads as an id.
	randomFirst = "23456789"
	// randomRest is how many of randomChars follow the first.
	randomRest = 4
	// numberedTail is a numbered id after its prefix: a number from 1 with
	// no leading zero.
	numberedTail = `[1-9][0-9]{0,8}`
)

var (
	// randomTail is a random id after its prefix.
	randomTail      = fmt.Sprintf("[%s][%s]{%d}", randomFirst, randomChars, randomRest)
	numberedPattern = regexp.MustCompile(`^[A-Z]+` + numberedTail + `$`)
	randomPattern   = regexp.MustCompile(`^[A-Z]+` + randomTail + `$`)
)

// ParseID reads an id, refusing any other text, and a research report's id
// that isn't numbered.
func ParseID(s string) (ID, error) {
	id := ID(s)
	numbered := numberedPattern.MatchString(s)
	random := randomPattern.MatchString(s) && id.Prefix() != ResearchPrefix
	if !numbered && !random {
		return "", fmt.Errorf("%q is %w, such as D7k2mx or D12", s, ErrNotAnID)
	}
	return id, nil
}

// Prefix is the capital letters the id starts with.
func (id ID) Prefix() Prefix {
	s := string(id)
	end := strings.IndexFunc(s, func(r rune) bool { return r < 'A' || r > 'Z' })
	if end < 0 {
		return Prefix(s)
	}
	return Prefix(s[:end])
}

// Number is the number of a numbered id, as a research report's; 0 for a
// random id, which has none, or an id never parsed.
func (id ID) Number() int {
	n, _ := strconv.Atoi(strings.TrimLeft(string(id), "ABCDEFGHIJKLMNOPQRSTUVWXYZ")) // 0 for none, as documented
	return n
}

func newID(p Prefix, n int) ID {
	return ID(string(p) + strconv.Itoa(n))
}

// RandomID is a new id for an entry of the kind with prefix p, drawn from
// the system's secure source of randomness: p, a digit from 2 to 9, then
// four of randomChars, not all digits.
func RandomID(p Prefix) ID {
	return randomID(p, secureByte)
}

// randomID is a new id for prefix p, its characters drawn from next's
// bytes. One of digits alone, such as D23456, is drawn again: it would read
// as a numbered id.
func randomID(p Prefix, next func() byte) ID {
	for {
		tail := make([]byte, 0, 1+randomRest)
		tail = append(tail, draw(randomFirst, next))
		for range randomRest {
			tail = append(tail, draw(randomChars, next))
		}
		if bytes.IndexFunc(tail, unicode.IsLetter) >= 0 {
			return ID(string(p) + string(tail))
		}
	}
}

// draw is one of chars, each as likely as another: a byte from next is
// taken only below the highest multiple of len(chars) a byte holds.
func draw(chars string, next func() byte) byte {
	limit := 256 - 256%len(chars)
	for {
		if b := int(next()); b < limit {
			return chars[b%len(chars)]
		}
	}
}

// secureByte is a byte from the system's secure source of randomness.
func secureByte() byte {
	var b [1]byte
	_, _ = rand.Read(b[:]) // crypto/rand's Read never fails: it crashes the program instead
	return b[0]
}

// parseIDs reads each of a field's ids.
func parseIDs(field string, list []string) ([]ID, error) {
	if len(list) == 0 {
		return nil, nil
	}
	ids := make([]ID, len(list))
	for i, s := range list {
		id, err := ParseID(s)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", field, err)
		}
		ids[i] = id
	}
	return ids, nil
}

// parseOptionalID reads a field holding one id, or nothing.
func parseOptionalID(field, s string) (ID, error) {
	if s == "" {
		return "", nil
	}
	id, err := ParseID(s)
	if err != nil {
		return "", fmt.Errorf("%s: %w", field, err)
	}
	return id, nil
}

// idStrings are ids as the text they're written as.
func idStrings(ids []ID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = string(id)
	}
	return out
}
