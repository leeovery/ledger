package settings

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"

	"github.com/BurntSushi/toml"
)

// encryptLine is a line setting encrypt: its key and "=", the value, then
// what follows it, a comment and the line's end.
var encryptLine = regexp.MustCompile(`^([ \t]*encrypt[ \t]*=[ \t]*)(?:true|false)([ \t]*(?:#.*)?\r?\n?)$`)

// SetEncryptOn is text, the text of .ledger.toml, with encrypt set to true
// and nothing else changed: its line rewritten where there is one, else a
// line added after format's, which comes before any table, so encrypt is
// read as a setting and not as a key of a table.
func SetEncryptOn(text []byte) ([]byte, error) {
	out, one := setLine(text, encryptLine, encryptTo("true"))
	if !one {
		out, one = setLine(text, formatLine, func(m [][]byte) []byte {
			return slices.Concat(withNewline(m[0]), []byte("encrypt = true\n"))
		})
	}
	if !one {
		return nil, fmt.Errorf("%s: there's no one line that sets format alone, as format = 1, to set encrypt after", File)
	}
	if on, set, err := EncryptOf(out); err != nil || !set || !on {
		return nil, fmt.Errorf("%s: setting encrypt didn't set it to true", File)
	}
	return out, nil
}

// SetEncryptOff is text, the text of .ledger.toml, with encrypt set to
// false and nothing else changed: its line rewritten in place. It refuses
// text with no one line that sets encrypt.
func SetEncryptOff(text []byte) ([]byte, error) {
	out, one := setLine(text, encryptLine, encryptTo("false"))
	if !one {
		return nil, fmt.Errorf("%s: there's no one line that sets encrypt alone, as encrypt = true, to set it to false", File)
	}
	if on, set, err := EncryptOf(out); err != nil || !set || on {
		return nil, fmt.Errorf("%s: setting encrypt didn't set it to false", File)
	}
	return out, nil
}

// encryptTo makes a line encryptLine matches anew, from its submatches,
// setting encrypt to value and keeping what surrounds it.
func encryptTo(value string) func(submatches [][]byte) []byte {
	return func(m [][]byte) []byte {
		return slices.Concat(m[1], []byte(value), m[2])
	}
}

// withNewline is line ending in a newline, adding one where it has none.
func withNewline(line []byte) []byte {
	if bytes.HasSuffix(line, []byte("\n")) {
		return line
	}
	return append(slices.Clip(line), '\n')
}

// EncryptOf is the value of encrypt the text of .ledger.toml sets, read
// alone, and whether it sets one; or why the text doesn't parse.
func EncryptOf(text []byte) (on, set bool, err error) {
	var w struct {
		Encrypt bool `toml:"encrypt"`
	}
	meta, err := toml.Decode(string(text), &w)
	if err != nil {
		return false, false, err
	}
	return w.Encrypt, meta.IsDefined("encrypt"), nil
}
