package migrate

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// The pages the migration to format 2 moves and limits, by path from the
// repository's root, as format 1 named them and format 2 does.
const (
	planPage    = record.Dir + "/plan.md"
	nowPage     = record.Dir + "/now.md"
	productPage = record.Dir + "/product.md"
)

// toFormat2 is the migration to format 2, where each page has one job and a
// limit of its own: plan.md becomes now.md, what is in flight, its text
// unchanged; and format 1's one page_limit becomes product.md's limit in
// page_limits. It rewrites no prose: its line tells Claude to trim now.md
// and mend what names plan.md.
func toFormat2() Migration {
	return Migration{
		To:    2,
		Reads: []Part{Settings},
		Files: []string{planPage, nowPage},
		Apply: applyFormat2,
	}
}

func applyFormat2(in Texts) (Change, error) {
	c := Change{Write: Texts{}}
	var did []string
	if plan, ok := in[planPage]; ok {
		if _, ok := in[nowPage]; ok {
			return Change{}, bothPlansError{}
		}
		c.Write[nowPage], c.Remove = plan, []string{planPage}
		did = append(did, fmt.Sprintf("renamed %s to %s", planPage, nowPage))
	}
	moved, err := settings.MovePageLimit(in[settings.File], productPage)
	if err != nil {
		return Change{}, err
	}
	if !bytes.Equal(moved, in[settings.File]) {
		c.Write[settings.File] = moved
		did = append(did, "moved page_limit into page_limits, as the limit of "+productPage)
	}
	if len(did) == 0 {
		did = []string{fmt.Sprintf("found no %s to rename and no page_limit to move", planPage)}
	}
	c.Did = strings.Join(did, ", and ") +
		"; next, trim now.md to what's in flight, one line per thread, and fix any page or CLAUDE.md line that names plan.md"
	return c, nil
}

// bothPlansError is a project holding both plan.md and now.md, so the one
// can't become the other.
type bothPlansError struct{}

func (bothPlansError) Error() string {
	return fmt.Sprintf("%s and %s both exist, so plan.md can't be renamed to now.md", planPage, nowPage)
}

// Fix leaves one of them.
func (bothPlansError) Fix() string {
	return "delete one, keeping in the other what's current, then run ledger migrate again"
}
