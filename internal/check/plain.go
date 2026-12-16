package check

import (
	"github.com/leeovery/ledger/internal/crypt"
	"github.com/leeovery/ledger/internal/filter"
	"github.com/leeovery/ledger/internal/git"
)

// storedPlain is what a check says of a file of a record kept encrypted
// that git stored with a line left plain.
const storedPlain = "stored plain in a record kept encrypted, as git ran without Ledger's filter: " +
	"run any ledger command, which sets the filter up, then git add --renormalize .ledger, and commit"

// plainLines are the files in t, read out of git as it stores them, that
// Ledger's filter seals and that hold a line not in stored form, each named
// by its first such line: a machine without the filter, or without Ledger,
// stored them plain (D104).
func plainLines(t git.Tree) ([]Finding, error) {
	var found []Finding
	for _, f := range t.Files() {
		if !filter.Seals(f) {
			continue
		}
		data, err := t.ReadFile(f)
		if err != nil {
			return nil, err
		}
		if line, ok := crypt.FirstPlain(data); ok {
			found = append(found, Finding{File: f, Line: line, Text: storedPlain})
		}
	}
	return found, nil
}
