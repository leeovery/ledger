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
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// File is where the record's attributes are, from the repository's root.
const File = project.Dir + "/.gitattributes"

// Union are the lines that have git merge the log, each session file and
// the people file by its union rule (D121, D6qbqw): where two branches both
// appended, it keeps both sides' lines, with no conflict.
func Union() []byte {
	return []byte(path.Base(project.LogPath) + " merge=union\n" +
		path.Base(project.SessionsDir) + "/** merge=union\n" +
		path.Base(settings.PeopleFile) + " merge=union\n")
}

// With is text, the attributes' own, with each of lines it lacks added at
// its end, in order.
func With(text, lines []byte) []byte {
	out := slices.Clone(text)
	if len(out) > 0 && out[len(out)-1] != '\n' {
		out = append(out, '\n')
	}
	held := record.LineTexts(text)
	for _, line := range record.LineTexts(lines) {
		if !slices.Contains(held, line) {
			out = append(out, line+"\n"...)
		}
	}
	return out
}

// Without is text, the attributes' own, with each of lines taken out, and
// every other line left as it is.
func Without(text, lines []byte) []byte {
	drop := record.LineTexts(lines)
	var out []byte
	for line := range bytes.Lines(text) {
		if !slices.Contains(drop, record.LineTexts(line)[0]) {
			out = append(out, line...)
		}
	}
	return out
}
