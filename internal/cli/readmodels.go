package cli

import (
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

// The JSON results of the reads below are read by scripts, as those in
// models.go are: renaming a member is a breaking change. An entry they list
// is shown as show --json shows it.

// OverviewResult is what ledger overview --json shows.
type OverviewResult struct {
	Areas   []OverviewArea  `json:"areas"`
	Waiting OverviewWaiting `json:"waiting"`
}

// OverviewArea is what stands in an area, a part for each kind.
type OverviewArea struct {
	Area  string         `json:"area"`
	Parts []OverviewPart `json:"parts"`
}

// OverviewPart is the ids of one kind an area's overview counts.
type OverviewPart struct {
	Kind  string   `json:"kind"`
	Holds string   `json:"holds"` // in force, open or running
	IDs   []string `json:"ids"`
}

// OverviewWaiting is what waits on the person at the keyboard, by id: none
// where the machine's person isn't one of the people.
type OverviewWaiting struct {
	Person        string   `json:"person"`
	OpenQuestions []string `json:"open_questions"` // for them
	ClaudesCalls  []string `json:"claudes_calls"`  // in force, made in their sessions, not agreed
	Affected      []string `json:"affected"`
}

// AreaResult is what ledger area --json shows, a part for each kind.
type AreaResult struct {
	Area  string     `json:"area"`
	Parts []AreaPart `json:"parts"`
}

// AreaPart is the entries of one kind an area shows.
type AreaPart struct {
	Kind    string       `json:"kind"`
	Holds   string       `json:"holds"` // in force, open or at any status
	Entries []ShowResult `json:"entries"`
}

// ListResult is what ledger list --json shows.
type ListResult struct {
	Entries []ShowResult `json:"entries"`
}

// ResearchResult is what ledger list research --json shows: each research
// report, in number order.
type ResearchResult struct {
	Reports []ResearchReport `json:"reports"`
}

// ResearchReport is a research report: its id, its title, from its first
// heading, "" where it has none, and its path from the repository's root.
type ResearchReport struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Path  string `json:"path"`
}

// ShowReportResult is what ledger show --json shows for a research report:
// the report, the entries naming it in their sources, each as show --json
// shows an entry, and the specs, live or built, citing it, by their paths
// from the repository's root.
type ShowReportResult struct {
	ID        string       `json:"id"`
	Title     string       `json:"title"`
	Path      string       `json:"path"`
	DrawnOnBy []ShowResult `json:"drawn_on_by"`
	Specs     []string     `json:"specs"`
}

// SearchResult is what ledger search --json shows.
type SearchResult struct {
	Entries []ShowResult `json:"entries"`
}

// AffectedResult is what ledger affected --json shows.
type AffectedResult struct {
	Affected []AffectedEntry `json:"affected"`
}

// AffectedEntry is an entry in force or open relying on entries since
// replaced or withdrawn.
type AffectedEntry struct {
	ID      string        `json:"id"`
	Lapsed  []LapsedEntry `json:"lapsed"`
	History ShowResult    `json:"history"`
}

// LapsedEntry is an entry relied on that has been replaced, or withdrawn
// with nothing in its place.
type LapsedEntry struct {
	ID         string `json:"id"`
	ReplacedBy string `json:"replaced_by,omitempty"`
	Head       string `json:"head,omitempty"` // what stands in its place now
	Withdrawn  bool   `json:"withdrawn,omitzero"`
}

func overviewResult(o record.Overview) OverviewResult {
	r := OverviewResult{
		Areas: make([]OverviewArea, len(o.Areas)),
		Waiting: OverviewWaiting{
			Person:        string(o.Waiting.On),
			OpenQuestions: ids(record.IDsOf(o.Waiting.Questions)),
			ClaudesCalls:  ids(record.IDsOf(o.Waiting.Calls)),
			Affected:      ids(record.AffectedIDs(o.Waiting.Affected)),
		},
	}
	for i, a := range o.Areas {
		r.Areas[i] = OverviewArea{Area: string(a.Area), Parts: make([]OverviewPart, len(a.Parts))}
		for j, p := range a.Parts {
			r.Areas[i].Parts[j] = OverviewPart{Kind: p.Kind.Name, Holds: summaryHolds(p.Kind), IDs: ids(p.IDs)}
		}
	}
	return r
}

func areaResult(v record.AreaView, specs project.Specs, moves record.Moves) (AreaResult, error) {
	enc := historyEncoder{moves: moves}
	r := AreaResult{Area: string(v.Area), Parts: make([]AreaPart, len(v.Parts))}
	for i, p := range v.Parts {
		entries := enc.all(p.Entries)
		for j, h := range p.Entries {
			entries[j].Specs = specs.Citing(h.Entry.ID)
			entries[j].Parts = partIDs(h)
		}
		r.Parts[i] = AreaPart{Kind: p.Kind.Name, Holds: viewHolds(p.Kind), Entries: entries}
	}
	return r, enc.err
}

func affectedResult(list []record.Affected, moves record.Moves) (AffectedResult, error) {
	enc := historyEncoder{moves: moves}
	r := AffectedResult{Affected: make([]AffectedEntry, len(list))}
	for i, a := range list {
		lapsed := make([]LapsedEntry, len(a.Lapsed))
		for j, l := range a.Lapsed {
			lapsed[j] = LapsedEntry{ID: string(l.ID), ReplacedBy: string(l.ReplacedBy), Head: string(l.Head), Withdrawn: l.Withdrawn}
		}
		r.Affected[i] = AffectedEntry{ID: string(a.History.Entry.ID), Lapsed: lapsed, History: enc.one(a.History)}
	}
	return r, enc.err
}

// historyEncoder maps histories as show --json shows them, through moves,
// keeping the first error.
type historyEncoder struct {
	moves record.Moves
	err   error
}

func (e *historyEncoder) one(h record.History) ShowResult {
	r, err := showResult(h, e.moves)
	if err != nil && e.err == nil {
		e.err = err
	}
	return r
}

func (e *historyEncoder) all(hs []record.History) []ShowResult {
	out := make([]ShowResult, len(hs))
	for i, h := range hs {
		out[i] = e.one(h)
	}
	return out
}
