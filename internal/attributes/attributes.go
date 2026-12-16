// Package attributes keeps the record's .gitattributes, which Ledger owns:
// the lines that have git merge the log and the session files by its union
// rule, which every record holds, and lines that a part of Ledger adds
// beside them and takes out again, as encryption does its filter's.
package attributes

import (
	"bytes"
	"path"
	"slices"

	"github.com/leeovery/ledger/internal/project"
)

// File is where the record's attributes are, from the repository's root.
const File = project.Dir + "/.gitattributes"

// Union are the lines that have git merge the log and each session file by
// its union rule (D121): where two branches both appended, it keeps both
// sides' lines, with no conflict.
func Union() []byte {
	return []byte(path.Base(project.LogPath) + " merge=union\n" +
		path.Base(project.SessionsDir) + "/** merge=union\n")
}

// With is text, the attributes' own, with each of lines it lacks added at
// its end, in order.
func With(text, lines []byte) []byte {
	out := slices.Clone(text)
	if len(out) > 0 && out[len(out)-1] != '\n' {
		out = append(out, '\n')
	}
	held := split(text)
	for _, line := range split(lines) {
		if !slices.Contains(held, line) {
			out = append(out, line+"\n"...)
		}
	}
	return out
}

// Without is text, the attributes' own, with each of lines taken out, and
// every other line left as it is.
func Without(text, lines []byte) []byte {
	drop := split(lines)
	var out []byte
	for line := range bytes.Lines(text) {
		if !slices.Contains(drop, string(bytes.TrimRight(line, "\r\n"))) {
			out = append(out, line...)
		}
	}
	return out
}

// split are text's lines, each without its line break.
func split(text []byte) []string {
	var out []string
	for line := range bytes.Lines(text) {
		out = append(out, string(bytes.TrimRight(line, "\r\n")))
	}
	return out
}
