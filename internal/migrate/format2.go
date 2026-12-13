package migrate

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// planPage is format 1's plan.md, from the repository's root, which the
// migration to format 2 renames to now.md.
const planPage = record.Dir + "/plan.md"

// toFormat2 is the migration to format 2, where each page has one job and a
// limit of its own: plan.md becomes now.md, what is in flight, its text
// unchanged; and format 1's one page_limit becomes product.md's limit in
// page_limits. It rewrites no prose: its line tells Claude to trim now.md
// and mend what names plan.md.
func toFormat2() Migration {
	return Migration{
		To: 2,
		Brings: "pages with one job each and a limit of their own: now.md holds what's in flight, one line per thread, " +
			"and page_limits in .ledger.toml sets each page's limit",
		Reads: []Part{Settings},
		Files: []string{planPage, record.NowPage},
		Apply: applyFormat2,
	}
}

func applyFormat2(in Texts) (Change, error) {
	c := Change{Write: Texts{}}
	var did []string
	if plan, ok := in[planPage]; ok {
		if now, ok := in[record.NowPage]; ok {
			return Change{}, bothPlansError{same: bytes.Equal(plan, now)}
		}
		c.Move = map[string]string{planPage: record.NowPage}
		did = append(did, fmt.Sprintf("renamed %s to %s", planPage, record.NowPage))
	}
	moved, err := settings.MovePageLimit(in[settings.File], record.ProductPage)
	if err != nil {
		return Change{}, err
	}
	if !bytes.Equal(moved, in[settings.File]) {
		c.Write[settings.File] = moved
		did = append(did, "moved page_limit into page_limits, as the limit of "+record.ProductPage)
	}
	if len(did) == 0 {
		did = []string{fmt.Sprintf("found no %s to rename and no page_limit to move", planPage)}
	}
	c.Did = strings.Join(did, ", and ") +
		"; next, trim now.md to what's in flight, one line per thread, and fix any page or CLAUDE.md line that names plan.md"
	return c, nil
}

// bothPlansError is a project holding both plan.md and now.md, so the one
// can't become the other; the two the same where a migration was cut short
// between writing now.md and removing plan.md.
type bothPlansError struct {
	same bool
}

func (bothPlansError) Error() string {
	return fmt.Sprintf("%s and %s both exist, so plan.md can't be renamed to now.md", planPage, record.NowPage)
}

// Fix leaves one of them.
func (e bothPlansError) Fix() string {
	if e.same {
		return fmt.Sprintf("the two are the same, byte for byte, as a migration cut short leaves them, so deleting %s is safe; "+
			"then run ledger migrate again", planPage)
	}
	return "delete one, keeping in the other what's current, then run ledger migrate again"
}
