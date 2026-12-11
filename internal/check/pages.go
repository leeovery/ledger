package check

import (
	"fmt"
	"io/fs"
	"strings"

	"github.com/leeovery/ledger/internal/markdown"
	"github.com/leeovery/ledger/internal/record"
)

// page is one of the pages a check holds to the record, as the subject holds
// it.
type page struct {
	path string
	text string
}

// readPages are the pages the subject holds, in order; a page it lacks is
// left out.
func readPages(tree fs.FS, paths []string) ([]page, error) {
	var pages []page
	for _, p := range paths {
		t, err := read(tree, p)
		if err != nil {
			return nil, err
		}
		if t.ok {
			pages = append(pages, page{path: p, text: string(t.data)})
		}
	}
	return pages, nil
}

// pageLengths report each page longer than limit lines.
func pageLengths(pages []page, limit int) []Finding {
	var reports []Finding
	for _, p := range pages {
		n := 0
		for range markdown.Lines(p.text) {
			n++
		}
		if n > limit {
			reports = append(reports, Finding{File: p.path, Text: fmt.Sprintf("%d lines, past the page_limit of %d", n, limit)})
		}
	}
	return reports
}

// marks are the marker of Claude's call as a page writes it, right after an
// id, with either apostrophe.
var marks = []string{" " + record.ClaudesCall, " " + strings.ReplaceAll(record.ClaudesCall, "'", "’")}

// citations are the problems with what the pages cite. Each id names an
// entry or report that exists; a decision or finding is in force; a question
// is open. A Claude's call has the marker right after its id, or after a
// code span holding the id alone, and no other id has it. No page names a
// range of ids.
func citations(pages []page, state *record.State, reports record.Reports) []Finding {
	c := citing{state: state, reports: reports, sc: state.Rules().Kinds.Scanner()}
	var problems []Finding
	for _, p := range pages {
		for n, line := range markdown.Lines(p.text) {
			for _, text := range c.line(line) {
				problems = append(problems, Finding{File: p.path, Line: n, Text: text})
			}
		}
	}
	return problems
}

// citing judges a page's lines against the record.
type citing struct {
	state   *record.State
	reports record.Reports
	sc      record.Scanner
}

// line are the problems with one line of a page.
func (c citing) line(line string) []string {
	var problems []string
	for _, r := range c.sc.Ranges(line) {
		problems = append(problems, fmt.Sprintf("names the range %q: name each id, so the check sees it", r.Text))
	}
	for _, m := range c.sc.Mentions(line) {
		if problem := c.standing(m.ID); problem != "" {
			problems = append(problems, problem)
		}
		if problem := c.marking(line, m); problem != "" {
			problems = append(problems, problem)
		}
	}
	return problems
}

// marking is the problem with how the line marks the id m, if there is one:
// a Claude's call without the marker, or the marker after an id that isn't
// one. The marker after no id is prose, and fine.
func (c citing) marking(line string, m record.Mention) string {
	marked, claudes := markedAfter(line, m), c.state.ClaudesCall(m.ID)
	switch {
	case marked && !claudes:
		return fmt.Sprintf("marks %s as Claude's call, but it isn't one", m.ID)
	case !marked && claudes:
		return fmt.Sprintf("cites %s, Claude's call, without %q right after it", m.ID, marks[0])
	}
	return ""
}

// standing is the problem with citing id, if there is one: it doesn't exist,
// it is out of force, or it is a question answered.
func (c citing) standing(id record.ID) string {
	if id.Prefix() == record.ResearchPrefix {
		if !c.reports.Has(id.Number()) {
			return fmt.Sprintf("cites %s, which has no report in research/", id)
		}
		return ""
	}
	h, err := c.state.History(id)
	if err != nil {
		return fmt.Sprintf("cites %s, which does not exist", id)
	}
	if f := h.Force; f != nil && !f.InForce {
		return fmt.Sprintf("cites %s, which is out of force: cite %s, which stands in its place", id, f.Head)
	}
	if a := h.Answering; a != nil && !a.Open {
		if decided := a.Answer.Answered(); len(decided) > 0 {
			return fmt.Sprintf("cites %s, which is answered by %s", id, joinIDs(decided))
		}
		return fmt.Sprintf("cites %s, which was dropped", id)
	}
	return ""
}

func joinIDs(list []record.ID) string {
	words := make([]string, len(list))
	for i, id := range list {
		words[i] = string(id)
	}
	return strings.Join(words, ", ")
}

// markedAfter reports whether the marker of Claude's call follows the
// mention m: right after the id, or after a code span holding the id alone.
func markedAfter(line string, m record.Mention) bool {
	end := m.End
	if ticks := len(line[m.End:]) - len(strings.TrimLeft(line[m.End:], "`")); ticks > 0 {
		if strings.HasSuffix(line[:m.Start], line[m.End:m.End+ticks]) {
			end += ticks
		}
	}
	for _, mark := range marks {
		if strings.HasPrefix(line[end:], mark) {
			return true
		}
	}
	return false
}
