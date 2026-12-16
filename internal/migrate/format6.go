package migrate

import (
	"bytes"

	"github.com/leeovery/ledger/internal/attributes"
)

// toFormat6 is the migration to format 6, which brings random ids (D120,
// D122), and the log and session files merged by git's union rule, with
// nothing renumbered (D121). It writes the union lines into the record's
// attributes, beside any lines there, and rewrites nothing else: numbered
// ids stay valid. The format moves on so that a Ledger too old to read a
// random id says to upgrade, rather than call the log broken.
func toFormat6() Migration {
	return Migration{
		To: 6,
		Brings: "random ids, such as D7k2mx, which never clash between branches, and the log and session files merged by git's union rule, " +
			"so a branch merges or rebases as the project does, with nothing renumbered",
		Files: []string{attributes.File},
		Apply: applyFormat6,
	}
}

func applyFormat6(in Texts) (Change, error) {
	before := in[attributes.File]
	after := attributes.With(before, attributes.Union())
	if _, there := in[attributes.File]; there && bytes.Equal(after, before) {
		return Change{Did: "nothing to rewrite: " + attributes.File + " holds the union lines"}, nil
	}
	return Change{Write: Texts{attributes.File: after}, Did: "wrote the union lines into " + attributes.File}, nil
}
