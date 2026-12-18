package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// researchKind is the KIND list takes for the research reports.
const researchKind = "research"

// errNoReport is returned, wrapped, for a research report's id no file in
// research/ has.
var errNoReport = errors.New("no such research report")

// listsResearch reports whether list's arguments ask for the research
// reports, in any case: by research, or by their ids' prefix, as list takes
// a kind of entry by its prefix.
func listsResearch(args []string) bool {
	return len(args) == 1 && (strings.EqualFold(args[0], researchKind) || strings.EqualFold(args[0], string(record.ResearchPrefix)))
}

// listKind is the kind of entry word names, as list's KIND, refusing a word
// that names none, and naming research among what list takes.
func listKind(kinds record.Kinds, word string) (record.Kind, error) {
	kind, err := kinds.Parse(word)
	if err == nil {
		return kind, nil
	}
	var words []string
	for _, k := range kinds.All() {
		words = append(words, k.Name)
	}
	return record.Kind{}, fmt.Errorf("%q is no kind of entry, nor research: %s", word, record.OrList(append(words, researchKind)))
}

// ensureNoEntryFilters refuses each of list's filters given with research:
// they filter entries, which reports aren't.
func ensureNoEntryFilters(flags listFlags) error {
	given := flags.given()
	switch len(given) {
	case 0:
		return nil
	case 1:
		return usageError{fmt.Errorf("%s filters entries, not research reports", given[0])}
	}
	return usageError{fmt.Errorf("%s filter entries, not research reports", record.AndList(given))}
}

// writeReports writes each research report on its line, or says there are
// none.
func writeReports(w io.Writer, reports project.Reports) error {
	out := &lines{w: w}
	if len(reports) == 0 {
		out.say("no research reports")
	}
	for _, r := range reports {
		out.say("%s", reportLine(r))
	}
	return out.err
}

// researchResult is the research reports as list research --json gives
// them.
func researchResult(reports project.Reports) ResearchResult {
	r := ResearchResult{Reports: make([]ResearchReport, len(reports))}
	for i, report := range reports {
		r.Reports[i] = researchReport(report)
	}
	return r
}

// reportLine is a research report on one line: its id, its path, then its
// title where it has one.
func reportLine(r project.Report) string {
	line := string(r.ID) + " " + r.Path
	if r.Title != "" {
		line += ": " + oneLine(r.Title)
	}
	return line
}

// reportAsked is the research report asked names, and whether show shows
// it: where asked is a report's id and a file has that number, or no
// entry's old id is asked either, as a current id wins over an old one
// (D85). Otherwise show looks asked up as an entry's id or old id.
func reportAsked(ctx context.Context, p project.Project, state *record.State, asked string) (shownReport, bool, error) {
	id, ok := reportID(asked)
	if !ok {
		return shownReport{}, false, nil
	}
	shown, err := lookUpReport(ctx, p, state, id)
	if errors.Is(err, errNoReport) && len(state.WithOldID(asked)) > 0 {
		return shownReport{}, false, nil
	}
	return shown, true, err
}

// reportID is the research report's id asked is, if it is one.
func reportID(asked string) (record.ID, bool) {
	id, err := record.ParseID(asked)
	return id, err == nil && id.Prefix() == record.ResearchPrefix
}

// shownReport is a research report as show shows it: the report, the
// entries drawing on it, the specs, live or built, citing it, by their
// paths from the repository's root, and the record's moves, which the
// entries' evidence and commits are read through.
type shownReport struct {
	report  project.Report
	drawing []record.History
	specs   []string
	moves   record.Moves
}

// lookUpReport finds the research report with id in p's working tree, what
// in state draws on it, and the specs citing it. An id no report has is
// refused, naming it.
func lookUpReport(ctx context.Context, p project.Project, state *record.State, id record.ID) (shownReport, error) {
	reports, err := p.Reports(ctx)
	if err != nil {
		return shownReport{}, err
	}
	r, ok := reports.Of(id)
	if !ok {
		return shownReport{}, fmt.Errorf("%s: %w: no file in %s/research/ is numbered %d", id, errNoReport, project.Dir, id.Number())
	}
	specs, err := p.Specs(ctx)
	if err != nil {
		return shownReport{}, err
	}
	return shownReport{report: r, drawing: state.DrawingOn(id), specs: specs.Citing(id), moves: state.Moves()}, nil
}

// writeReport shows a research report as compact text, as show shows an
// entry: a line naming it and its path, its title, a blank line, then the
// entries drawing on it, each on its line as list gives it, and last the
// specs citing it, where any do.
func writeReport(w io.Writer, shown shownReport, people record.People) error {
	out := &lines{w: w, people: people}
	r := shown.report
	out.say("%s research report, %s", r.ID, r.Path)
	if r.Title != "" {
		out.say("title: %s", oneLine(r.Title))
	}
	if len(shown.drawing) == 0 && len(shown.specs) == 0 {
		return out.err
	}
	out.say("")
	if len(shown.drawing) > 0 {
		out.say("drawn on by:")
		for _, h := range shown.drawing {
			out.say("  %s", out.listedLine(h))
		}
	}
	writeCitingSpecs(out, "", shown.specs)
	return out.err
}

// writeReportJSON writes a research report as a ShowReportResult.
func writeReportJSON(w io.Writer, shown shownReport) error {
	enc := historyEncoder{moves: shown.moves}
	r := shown.report
	result := ShowReportResult{ID: string(r.ID), Title: r.Title, Path: r.Path, DrawnOnBy: enc.all(shown.drawing), Specs: shown.specs}
	if enc.err != nil {
		return enc.err
	}
	return writeJSON(w, result)
}

// researchReport is a research report as the reads' JSON gives it.
func researchReport(r project.Report) ResearchReport {
	return ResearchReport{ID: string(r.ID), Title: r.Title, Path: r.Path}
}
