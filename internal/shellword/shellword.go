// Package shellword words a value, such as a name, as one word of a command
// Ledger prints for someone to run.
package shellword

import (
	"strings"
	"unicode"
)

// Quote is s as one shell word: as it is where the shell reads it so, else
// in single quotes, each single quote in it ended, escaped and begun again.
// "Sam" stays Sam, and "Dalia Ruiz" is 'Dalia Ruiz'.
func Quote(s string) string {
	if s != "" && !strings.ContainsFunc(s, special) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// special reports whether the shell reads r as more than itself, or as the
// end of a word: anything but a letter, a digit, or one of _-.,:/@+.
func special(r rune) bool {
	return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("_-.,:/@+", r)
}
