package check

import (
	"cmp"
	"context"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/leeovery/ledger/internal/git"
	"github.com/leeovery/ledger/internal/markdown"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

// page is one of the pages a check holds to the record, as the subject holds
// it: the file holding its text, and the page, a link, it was read through,
// where it was.
type page struct {
	path    string
	through string
	text    string
}

// listed is the page's path as the pages list it: the link it was read
// through, where it was one.
func (p page) listed() string {
	if p.through != "" {
		return p.through
	}
	return p.path
}

// finding is a finding on the page's line, from 1, or the page as a whole
// for 0.
func (p page) finding(line int, text string) Finding {
	return Finding{File: p.path, Line: line, Through: p.through, Text: text}
}

// subjectPages are the pages the subject holds, read, and a report of each
// entry of the settings' pages that matches no file there, and of each file
// a page that is a link leads to that isn't followed, which isn't checked.
type subjectPages struct {
	read    []page
	reports []Finding
}

// readPages are the pages the subject, tree, holds, in order; a report of
// each target a page that is a link leads to and isn't followed, once
// however many pages lead there; and a report of each entry that matches
// none of them, saying why as its holdings tell.
func readPages(ctx context.Context, tree project.Tree, h project.Holdings, pages project.Pages) (subjectPages, error) {
	var sp subjectPages
	for _, p := range pages.In(tree) {
		data, err := fs.ReadFile(tree, p)
		if err != nil {
			return subjectPages{}, err
		}
		pg := page{path: tree.Target(p), text: string(data)}
		if pg.path != p {
			pg.through = p
		}
		sp.read = append(sp.read, pg)
	}
	reported := make(map[git.Link]bool)
	for _, l := range pages.Links(tree) {
		target := git.Link{Target: l.Target, Leads: l.Leads}
		if reported[target] {
			continue
		}
		reported[target] = true
		report, err := linkReport(h, l)
		if err != nil {
			return subjectPages{}, err
		}
		sp.reports = append(sp.reports, report)
	}
	none := pages.Unmatched(tree)
	if len(none) == 0 {
		return sp, nil
	}
	beside, err := h.Beside(ctx, pages.Under())
	if err != nil {
		return subjectPages{}, err
	}
	for _, e := range none {
		text, err := unmatched(ctx, h, beside, e)
		if err != nil {
			return subjectPages{}, err
		}
		sp.reports = append(sp.reports, Finding{File: settings.File, Text: text})
	}
	return sp, nil
}

// linkReport is the report of the page l, a link that isn't followed to a
// file the subject lists, saying where it leads: out of the repository, to
// a folder, on past git.MaxLinks links, or to a path the subject doesn't
// list, which its holdings word from the disk alone. A link never refuses.
func linkReport(h project.Holdings, l git.Link) (Finding, error) {
	where := ""
	switch l.Leads {
	case git.LeadsOutside:
		where = "outside the repository"
	case git.LeadsToFolder:
		where = "a folder"
	case git.LeadsOn:
		return Finding{File: l.Path, Text: fmt.Sprintf("leads through more than %d links, so it isn't checked", git.MaxLinks)}, nil
	case git.LeadsUnlisted:
		var err error
		if where, err = h.Unlisted(l.Target); err != nil {
			return Finding{}, err
		}
	}
	return Finding{File: l.Path, Text: fmt.Sprintf("links to %s, %s, so it isn't checked", l.Target, where)}, nil
}

// unmatched words a pages entry that matches no file the subject holds:
// one the index lacks that matches files beside it, in the working tree,
// is to be added; one naming a path git ignores, or that holds nothing it
// would commit, says so; any other matches nothing at all.
func unmatched(ctx context.Context, h project.Holdings, beside project.Tree, e string) (string, error) {
	if beside != nil {
		if files := project.Matching(e, beside); len(files) > 0 {
			return fmt.Sprintf("pages entry %q matches no file in the index, though it matches %s in the working tree: git add %s",
				e, strings.Join(files, ", "), strings.Join(files, " ")), nil
		}
	}
	if !strings.Contains(e, "*") {
		why, err := h.Absent(ctx, e)
		if err != nil {
			return "", err
		}
		if !why.Held() && !why.Nowhere {
			return fmt.Sprintf("pages entry %q %s", e, why.Words), nil
		}
	}
	return fmt.Sprintf("pages entry %q matches no file, so it checks nothing: name a file there is, or take the entry out", e), nil
}

// PastLimit is a page that runs past its limit: its path as the pages list
// it, and its length and its limit, in lines.
type PastLimit struct {
	Page  string
	Lines int
	Limit int
}

// pastLimit is the page at listed, holding text, and whether it runs past
// its limit in s. A page with no limit never does.
func pastLimit(s settings.Settings, listed, text string) (PastLimit, bool) {
	limit, limited := s.PageLimit(listed)
	if !limited {
		return PastLimit{}, false
	}
	n := 0
	for range markdown.Lines(text) {
		n++
	}
	return PastLimit{Page: listed, Lines: n, Limit: limit}, n > limit
}

// PagesPastLimit are the pages the working tree holds, as a check of it
// reads them, that run past their limits in p's settings, in order.
func PagesPastLimit(ctx context.Context, repo git.Repo, p project.Project) ([]PastLimit, error) {
	tree, err := workingTree(ctx, repo, p)
	if err != nil {
		return nil, err
	}
	var past []PastLimit
	for _, listed := range p.Pages().In(tree) {
		data, err := fs.ReadFile(tree, listed)
		if err != nil {
			return nil, err
		}
		if pl, over := pastLimit(p.Settings, listed, string(data)); over {
			past = append(past, pl)
		}
	}
	return past, nil
}

// pageLengths report each page past its limit in s.
func pageLengths(pages []page, s settings.Settings) []Finding {
	var reports []Finding
	for _, p := range pages {
		if pl, over := pastLimit(s, p.listed(), p.text); over {
			reports = append(reports, p.finding(0, fmt.Sprintf("%d lines, past its limit of %d", pl.Lines, pl.Limit)))
		}
	}
	return reports
}

// marker is the marker of Claude's call as a refusal quotes it, after an id.
var marker = " " + record.ClaudesCall

// pagesCited is what a check found in what the pages cite.
type pagesCited struct {
	problems []Finding
	reports  []Finding
}

// citations are the problems with what the pages cite, as record's Cites
// reads them, and the reports. Each entry id names an entry that exists; no
// entry is withdrawn; a decision or finding is in force; a question is
// open; an experiment is planned or running. A Claude's call in force is
// marked, and no id but a Claude's call is. No page names a range of ids.
// A research report that doesn't exist is reported, never refused.
func citations(pages []page, state *record.State, reports record.Reports) pagesCited {
	c := citing{state: state, reports: reports}
	sc := state.Rules().Kinds.Scanner()
	var pc pagesCited
	for _, p := range pages {
		var found []Finding
		cited := sc.Cites(p.text)
		for _, r := range cited.Ranges {
			found = append(found, p.finding(r.Line, fmt.Sprintf("names the range %q: name each id, so the check sees it", r.Text)))
		}
		for _, ct := range cited.Citations {
			for _, text := range c.problems(ct) {
				found = append(found, p.finding(ct.Line, text))
			}
			if text := c.missingReport(ct.ID); text != "" {
				pc.reports = append(pc.reports, p.finding(ct.Line, text))
			}
		}
		slices.SortStableFunc(found, func(a, b Finding) int { return cmp.Compare(a.Line, b.Line) })
		pc.problems = append(pc.problems, found...)
	}
	return pc
}

// citing judges what a page cites against the record.
type citing struct {
	state   *record.State
	reports record.Reports
}

// problems are the problems with one citation: how the id stands, and how
// it is marked.
func (c citing) problems(ct record.Citation) []string {
	var found []string
	for _, problem := range []string{c.standing(ct.ID), c.marking(ct.ID, ct.Marked)} {
		if problem != "" {
			found = append(found, problem)
		}
	}
	return found
}

// marking is the problem with how id is marked, if there is one: a Claude's
// call in force without the marker, or the marker after an id that isn't
// Claude's call. The marker after no id is prose, and fine.
func (c citing) marking(id record.ID, marked bool) string {
	switch {
	case marked && !c.state.ClaudesCall(id):
		return fmt.Sprintf("marks %s as Claude's call, but it isn't one", id)
	case !marked && c.state.Unagreed(id):
		return fmt.Sprintf("cites %s, Claude's call, without %q right after it", id, marker)
	}
	return ""
}

// missingReport is the report of citing id, if there is one: a research
// report that doesn't exist.
func (c citing) missingReport(id record.ID) string {
	if id.Prefix() != record.ResearchPrefix || c.reports.Has(id.Number()) {
		return ""
	}
	return "cites " + record.ReportMissing(id)
}

// standing is the problem with citing id, an entry's, if there is one: it
// doesn't exist, it is withdrawn or out of force, it is a question answered,
// or it is an experiment finished.
func (c citing) standing(id record.ID) string {
	if id.Prefix() == record.ResearchPrefix {
		return ""
	}
	h, err := c.state.History(id)
	if err != nil {
		return fmt.Sprintf("cites %s, which does not exist; a word that only looks like an id, such as a quarter or a product's name, "+
			"goes in a code span with what goes with it, such as `Q4 2027`, or in a fenced block, so it isn't read as one", id)
	}
	if h.Withdrawal != nil {
		return fmt.Sprintf("cites %s, which is withdrawn, with nothing in its place", id)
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
	if t := h.Trial; t != nil && !c.state.Live(id) {
		if t.Status == record.StatusDropped {
			return fmt.Sprintf("cites %s, which was dropped: a dropped experiment leads to nothing a page cites", id)
		}
		return fmt.Sprintf("cites %s, which is done: cite the finding of what it measured, or the decision it led to", id)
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
