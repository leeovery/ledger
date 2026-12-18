package project

import (
	"context"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"

	"github.com/leeovery/ledger/internal/markdown"
	"github.com/leeovery/ledger/internal/record"
)

// Report is a research report the working tree holds: its id, its title,
// the words of its first heading, "" where it has none, and its path from
// the repository's root.
type Report struct {
	ID    record.ID
	Title string
	Path  string
}

// Reports are the research reports a project holds, in number order.
type Reports []Report

// Reports are the research reports the working tree holds, each titled from
// the text the machine can read.
func (p Project) Reports(ctx context.Context) (Reports, error) {
	return ReadReports(p.WorkingTree(), func(f string, text []byte) ([]byte, error) {
		return p.readable(ctx, f, text)
	})
}

// ReadReports are the research reports tree, rooted at the repository's
// root, holds, in number order, each titled by its first heading outside
// fenced code in the text readable makes of the file's.
func ReadReports(tree fs.FS, readable func(f string, text []byte) ([]byte, error)) (Reports, error) {
	files, err := reportFiles(tree)
	if err != nil {
		return nil, err
	}
	reports := Reports{}
	for _, n := range slices.Sorted(maps.Keys(files)) {
		f := path.Join(researchDir, files[n])
		text, err := fs.ReadFile(tree, f)
		if err == nil {
			text, err = readable(f, text)
		}
		if err != nil {
			return nil, fmt.Errorf("read the research report %s: %w", f, err)
		}
		reports = append(reports, Report{ID: reportID(n), Title: title(string(text)), Path: f})
	}
	return reports, nil
}

// Of is the report with id, if there is one.
func (rs Reports) Of(id record.ID) (Report, bool) {
	i := slices.IndexFunc(rs, func(r Report) bool { return r.ID == id })
	if i < 0 {
		return Report{}, false
	}
	return rs[i], true
}

// reportID is the id of report n.
func reportID(n int) record.ID {
	return record.ID(fmt.Sprintf("%s%d", record.ResearchPrefix, n))
}

// title is the words of text's first heading outside fenced code; "" where
// it has none.
func title(text string) string {
	headings := markdown.Headings(text)
	if len(headings) == 0 {
		return ""
	}
	return headings[0].Text
}
