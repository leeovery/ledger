package record

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// ID names an entry or a research report: its kind's prefix, then its
// number, as D12.
type ID string

// Prefix is the capital letters an id starts with, naming its kind.
type Prefix string

// ResearchPrefix starts a research report's id: R6 is the report in
// .ledger/research/ whose name starts 06-.
const ResearchPrefix Prefix = "R"

// ErrNotAnID is returned, wrapped, for text that isn't an id.
var ErrNotAnID = errors.New("not an id")

// idPattern is a prefix, then a number from 1 with no leading zero.
var idPattern = regexp.MustCompile(`^[A-Z]+[1-9][0-9]{0,8}$`)

// ParseID reads an id, refusing any other text.
func ParseID(s string) (ID, error) {
	if !idPattern.MatchString(s) {
		return "", fmt.Errorf("%q is %w, such as D12", s, ErrNotAnID)
	}
	return ID(s), nil
}

// Prefix is the letters the id starts with.
func (id ID) Prefix() Prefix {
	return Prefix(strings.TrimRight(string(id), "0123456789"))
}

// Number is the id's number; 0 for an id never parsed.
func (id ID) Number() int {
	n, _ := strconv.Atoi(strings.TrimLeft(string(id), "ABCDEFGHIJKLMNOPQRSTUVWXYZ")) // 0 for none, as documented
	return n
}

func newID(p Prefix, n int) ID {
	return ID(string(p) + strconv.Itoa(n))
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
