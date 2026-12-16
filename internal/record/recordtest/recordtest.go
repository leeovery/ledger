// Package recordtest fixes the source of new ids, for the tests of the code
// that adds entries through record.Adder.
package recordtest

import (
	"strconv"

	"github.com/leeovery/ledger/internal/record"
)

// Numbered is a source of new ids that counts up from 1 for each prefix,
// D1, D2 and on, so add passes over each the log holds and gives the lowest
// free one: a record built by a test stays numbered, as every record was
// before ids were random.
func Numbered() func(record.Prefix) record.ID {
	counts := make(map[record.Prefix]int)
	return func(p record.Prefix) record.ID {
		counts[p]++
		return record.ID(string(p) + strconv.Itoa(counts[p]))
	}
}
