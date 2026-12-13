package settings

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"

	"github.com/BurntSushi/toml"
)

// formatLine is a line setting format: its key and "=", the number, then
// what follows it, a comment and the line's end.
var formatLine = regexp.MustCompile(`^([ \t]*format[ \t]*=[ \t]*)[0-9]+([ \t]*(?:#.*)?\r?\n?)$`)

// FormatOf is the format the text of .ledger.toml names, read alone, judging
// no other setting: so a Ledger can say a record is newer than it before it
// refuses a setting only a newer Ledger knows.
func FormatOf(text []byte) (int, bool) {
	var w struct {
		Format int `toml:"format"`
	}
	meta, err := toml.Decode(string(text), &w)
	return w.Format, err == nil && meta.IsDefined("format")
}

// OwnerOf is the owner the text of .ledger.toml names, read alone, judging
// no other setting: so a Ledger too old for the record still words what it
// teaches for the owner. It is "" where the text names none.
func OwnerOf(text []byte) string {
	var w struct {
		Owner string `toml:"owner"`
	}
	if _, err := toml.Decode(string(text), &w); err != nil {
		return ""
	}
	return w.Owner
}

// SetFormat is text, the text of .ledger.toml, with format's value changed
// to format and nothing else: comments, order, and every other setting kept
// as written.
func SetFormat(text []byte, format int) ([]byte, error) {
	out, one := setLine(text, formatLine, func(m [][]byte) []byte {
		return bytes.Join([][]byte{m[1], []byte(strconv.Itoa(format)), m[2]}, nil)
	})
	if !one {
		return nil, fmt.Errorf("%s: there's no one line that sets format alone, as format = 1, to change to format %d", File, format)
	}
	if got, ok := FormatOf(out); !ok || got != format {
		return nil, fmt.Errorf("%s: changing its format line didn't set format to %d", File, format)
	}
	return out, nil
}

// setLine is text with each line line matches made anew by set, from the
// line's submatches, and whether line matched exactly one.
func setLine(text []byte, line *regexp.Regexp, set func(submatches [][]byte) []byte) ([]byte, bool) {
	var out []byte
	found := 0
	for l := range bytes.Lines(text) {
		if m := line.FindSubmatch(l); m != nil {
			found++
			l = set(m)
		}
		out = append(out, l...)
	}
	return out, found == 1
}
