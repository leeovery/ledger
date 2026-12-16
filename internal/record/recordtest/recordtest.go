// Package recordtest fixes the source of new ids, for the tests of the code
// that adds entries through record.Adder.
package recordtest

import (
	"errors"
	"io/fs"
	"os"
	"strconv"
	"testing"

	"github.com/leeovery/ledger/internal/record"
)

// Numbered is a source of new ids that gives the number after the highest
// of its kind the log at path holds, D1 in a log without one, as Ledger did
// before ids were random: a record built by a test stays numbered. It reads
// the log at each draw, which add makes under the log's lock.
func Numbered(tb testing.TB, path string) func(record.Prefix) record.ID {
	tb.Helper()
	return func(p record.Prefix) record.ID {
		text, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			tb.Errorf("read the log for the next numbered id: %v", err)
		}
		return next(text, p)
	}
}

// next is the numbered id after the highest of prefix p that text, a log,
// holds.
func next(text []byte, p record.Prefix) record.ID {
	lines, _ := record.ParseLog(text, record.DefaultKinds()) // add refuses a log that doesn't parse before it draws
	highest := 0
	for _, l := range lines {
		if l.Entry.ID.Prefix() == p {
			highest = max(highest, l.Entry.ID.Number())
		}
	}
	return record.ID(string(p) + strconv.Itoa(highest+1))
}

// Drawn is a source of new ids that gives each of ids in turn, to the kind
// whose prefix it carries: a test that names its entries' ids fixes them.
// Drawing a kind none of ids is left for fails the test.
func Drawn(tb testing.TB, ids ...record.ID) func(record.Prefix) record.ID {
	tb.Helper()
	return func(p record.Prefix) record.ID {
		for i, id := range ids {
			if id.Prefix() == p {
				ids = append(ids[:i:i], ids[i+1:]...)
				return id
			}
		}
		tb.Errorf("no id left to draw of the kind %s", p)
		return ""
	}
}
