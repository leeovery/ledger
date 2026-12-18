package settings

import (
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/leeovery/ledger/internal/record"
)

// The default limits, in lines, of one of Ledger's own pages page_limits
// names no limit for: now.md's, and that of the product, the glossary, the
// roadmap, each area's own page and format 1's plan.md.
const (
	defaultNowLimit  = 40
	defaultPageLimit = 300
)

// pageLimitsFormat is the format from which each page has a limit of its
// own, in page_limits, and format 1's one page_limit is refused.
const pageLimitsFormat = 2

// PageLimit is how many lines the page at p, a path from the repository's
// root, may run to before it is reported, and whether it has a limit at
// all: its entry in PageLimits, else 40 for .ledger/now.md, 300 for the
// product, the glossary, the roadmap, each area's own page and format 1's
// plan.md, and none for any other: a live spec, or a doc of the project's
// own the settings' pages register (D2yhaz).
func (s Settings) PageLimit(p string) (lines int, limited bool) {
	p = path.Clean(p)
	if limit, ok := s.PageLimits[p]; ok {
		return limit, true
	}
	switch {
	case p == record.NowPage:
		return defaultNowLimit, true
	case limitedByDefault(p):
		return defaultPageLimit, true
	}
	return 0, false
}

// limitedByDefault reports whether p, a path from the repository's root,
// cleaned, is one of Ledger's own pages with the default limit of 300 lines.
func limitedByDefault(p string) bool {
	switch p {
	case record.ProductPage, record.GlossaryPage, record.RoadmapPage, record.PlanPage:
		return true
	}
	return record.IsAreaPage(p)
}

// pageLimitsTOML is page_limits as it is written and read: a limit in
// lines, by page.
type pageLimitsTOML map[string]int

// MarshalTOML writes the limits as one inline table, so page_limits stays
// one line among the other settings.
func (l pageLimitsTOML) MarshalTOML() ([]byte, error) {
	return []byte(l.inline()), nil
}

// inline is the limits as an inline table, each page quoted as TOML needs,
// in order: { ".ledger/product.md" = 300 }.
func (l pageLimitsTOML) inline() string {
	entries := make([]string, 0, len(l))
	for _, page := range slices.Sorted(maps.Keys(l)) {
		entries = append(entries, fmt.Sprintf("%s = %d", toml.Key{page}, l[page]))
	}
	return "{ " + strings.Join(entries, ", ") + " }"
}

// cleaned are the limits, each by its page's path cleaned, nil where there
// are none, and a problem for each path outside the repository, each limit
// below 1 and each page named twice.
func (l pageLimitsTOML) cleaned() (map[string]int, []string) {
	if len(l) == 0 {
		return nil, nil
	}
	limits := make(map[string]int, len(l))
	pages := slices.Sorted(maps.Keys(l))
	problems := paths("page_limits", pages)
	for _, page := range pages {
		limit, clean := l[page], path.Clean(page)
		if limit < 1 {
			problems = append(problems, fmt.Sprintf("page_limits: the limit of %q must be 1 or more, not %d", page, limit))
		}
		if _, twice := limits[clean]; twice {
			problems = append(problems, fmt.Sprintf("page_limits names %s twice", clean))
		}
		limits[clean] = limit
	}
	return limits, problems
}

// formerPageLimit is the problem with format 1's one page_limit, if the
// settings set one: from format 2, where each page has its own limit, the
// setting itself, with the fix to move it; at format 1, a limit below 1.
func formerPageLimit(meta *toml.MetaData, w settingsTOML) error {
	switch {
	case !meta.IsDefined("page_limit"):
		return nil
	case w.Format >= pageLimitsFormat:
		return &pageLimitError{format: w.Format, limit: w.PageLimit}
	case w.PageLimit < 1:
		return refused([]string{fmt.Sprintf("page_limit must be 1 or more, not %d", w.PageLimit)})
	}
	return nil
}

// pageLimitError is format 1's one page_limit, a limit for every page, in
// the settings of a later format, where each page has its own, in
// page_limits.
type pageLimitError struct {
	format int // the settings'
	limit  int // page_limit's
}

func (e *pageLimitError) Error() string {
	return fmt.Sprintf("%s: page_limit is a setting of format 1, and the record is format %d, where each page has its own limit, in page_limits",
		File, e.format)
}

// Fix moves the limit into page_limits.
func (e *pageLimitError) Fix() string {
	return fmt.Sprintf("give each page that needs one its own limit in page_limits, as page_limits = %s",
		pageLimitsTOML{record.ProductPage: e.limit}.inline())
}

// pageLimitLine is a line setting page_limit alone: its indent, the key and
// "=", the number, then what follows it, a comment and the line's end.
var pageLimitLine = regexp.MustCompile(`^([ \t]*)page_limit[ \t]*=[ \t]*[0-9]+([ \t]*(?:#.*)?\r?\n?)$`)

// MovePageLimit is text, the text of .ledger.toml, with format 1's one
// page_limit, if it sets one, moved into page_limits as page's limit: its
// line rewritten in place as page_limits = { "<page>" = N }, its comment
// kept, and every other line as written. Settings that set page_limits too
// are refused, as are those whose page_limit isn't on a line of its own.
func MovePageLimit(text []byte, page string) ([]byte, error) {
	var w settingsTOML
	meta, err := toml.Decode(string(text), &w)
	switch {
	case err != nil:
		return nil, fmt.Errorf("%s: %w", File, err)
	case !meta.IsDefined("page_limit"):
		return text, nil
	case meta.IsDefined("page_limits"):
		return nil, fmt.Errorf("%s sets both page_limit and page_limits, so page_limit can't be moved: move its limit into page_limits by hand", File)
	}
	want := pageLimitsTOML{page: w.PageLimit}
	out, one := setLine(text, pageLimitLine, func(m [][]byte) []byte {
		return slices.Concat(m[1], []byte("page_limits = "+want.inline()), m[2])
	})
	if !one {
		return nil, fmt.Errorf("%s: there's no one line that sets page_limit alone, as page_limit = 800, to move into page_limits", File)
	}
	var moved settingsTOML
	meta, err = toml.Decode(string(out), &moved)
	if err != nil || meta.IsDefined("page_limit") || !maps.Equal(moved.PageLimits, want) {
		return nil, fmt.Errorf("%s: moving page_limit didn't give %s its limit in page_limits", File, page)
	}
	return out, nil
}
