package settings

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"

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
// teaches for the owner. It is "" where the text names none, or only
// spaces.
func OwnerOf(text []byte) string {
	var w struct {
		Owner string `toml:"owner"`
	}
	if _, err := toml.Decode(string(text), &w); err != nil {
		return ""
	}
	return strings.TrimSpace(w.Owner)
}

// SetFormat is text, the text of .ledger.toml, with format's value changed
// to format and nothing else: comments, order, and every other setting kept
// as written.
func SetFormat(text []byte, format int) ([]byte, error) {
	var out []byte
	found := 0
	for line := range bytes.Lines(text) {
		if m := formatLine.FindSubmatch(line); m != nil {
			found++
			line = bytes.Join([][]byte{m[1], []byte(strconv.Itoa(format)), m[2]}, nil)
		}
		out = append(out, line...)
	}
	if found != 1 {
		return nil, fmt.Errorf("%s: there's no one line that sets format alone, as format = 1, to change to format %d", File, format)
	}
	if got, ok := FormatOf(out); !ok || got != format {
		return nil, fmt.Errorf("%s: changing its format line didn't set format to %d", File, format)
	}
	return out, nil
}
