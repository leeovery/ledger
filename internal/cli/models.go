package cli

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"

	"github.com/leeovery/ledger/internal/record"
)

// The JSON results below are read by scripts: renaming a member is a breaking
// change. An entry is shown as the record's line holds it, and so is every
// person and contact, by id: a script keys on what doesn't change, and
// .ledger/people.toml names each.

// AddResult is what ledger add --json shows: the entry as it was appended.
type AddResult struct {
	Entry jsontext.Value `json:"entry"`
}

// ShowResult is what ledger show --json shows: an entry and its history. A
// part that doesn't apply to the entry's kind is left out.
type ShowResult struct {
	Entry      jsontext.Value   `json:"entry"`
	Kind       string           `json:"kind"`
	Area       string           `json:"area"` // where it is now, after any retag
	Retags     []jsontext.Value `json:"retags"`
	Notes      []jsontext.Value `json:"notes,omitzero"` // a decision's; a question's are in answering
	Keeps      []jsontext.Value `json:"keeps,omitzero"` // the keeps restating what it rests on, in order
	Force      *ShowForce       `json:"force,omitzero"`
	Agreement  *ShowAgreement   `json:"agreement,omitzero"`
	Answering  *ShowAnswering   `json:"answering,omitzero"`
	Trial      *ShowTrial       `json:"trial,omitzero"`
	Withdrawal jsontext.Value   `json:"withdrawal,omitzero"` // the withdraw entry that took it out, if one did
	ReliedOnBy []ShowReliant    `json:"relied_on_by"`
	// Specs are the specs, live or built, citing the entry, by their paths
	// from the repository's root: show and area fill it, empty where none
	// does; the other reads leave it out.
	Specs []string `json:"specs,omitzero"`
	// Parts are the questions part of a question, in the order made: show
	// and area fill it on a question, empty where it has none; other kinds
	// and the other reads leave it out.
	Parts []string `json:"parts,omitzero"`
	// Paths are where the entry's said, cites, specs and evidence lie now,
	// beside what its line holds, and an experiment's progress entries':
	// show fills it; the other reads leave it out.
	Paths *ShowPaths `json:"paths,omitzero"`
	// Moved are the evidence paths and commits the entry and its history
	// name, as recorded, that a moved entry has changed, each keyed to
	// where it is now; empty where no move changed any.
	Moved map[string]string `json:"moved"`
}

// ShowPaths are where an entry's said, each of its cites, specs and
// evidence lie now, each by its path from the repository's root: a session
// file's built from the layout, a spec's, or a cites into one, live or
// built, as it lies, and evidence naming no path in the repository, as a
// web address, as it is. Said is "" for an entry with none, as a retag.
// Progress are an experiment's progress entries' own, one for each in
// trial.progress, in its order; other kinds leave it out.
type ShowPaths struct {
	Said     string      `json:"said,omitempty"`
	Cites    []string    `json:"cites"`
	Specs    []string    `json:"specs"`
	Evidence []string    `json:"evidence"`
	Progress []ShowPaths `json:"progress,omitzero"`
}

// ShowOldIDResult is what ledger show --json shows for an id no entry has
// now: the id, and each entry an import kept it for as its old id.
type ShowOldIDResult struct {
	OldID   string       `json:"old_id"`
	Entries []ShowResult `json:"entries"`
}

// ShowForce is whether a decision or finding is in force.
type ShowForce struct {
	InForce    bool           `json:"in_force"`
	ReplacedBy jsontext.Value `json:"replaced_by,omitzero"` // the entry that replaced it
	Head       string         `json:"head"`                 // what stands in its place now: itself while in force, or once withdrawn
	UpdatedBy  []string       `json:"updated_by"`
}

// ShowAgreement is who agreed a decision, when made or after, and, for one
// of Claude's, whose session made it and whether it is Claude's call.
type ShowAgreement struct {
	With           string           `json:"with,omitempty"`
	Agreed         bool             `json:"agreed"`
	AgreedWhenMade []string         `json:"agreed_when_made"` // who the decision's own agreed names
	Agrees         []jsontext.Value `json:"agrees"`
	ClaudesCall    bool             `json:"claudes_call"`
}

// ShowAnswering is who answers a question now, whom they ask, its notes,
// the assign entries that changed whom it is for, and its answer.
type ShowAnswering struct {
	For     string           `json:"for"`
	Ask     string           `json:"ask,omitempty"`
	Open    bool             `json:"open"`
	Notes   []jsontext.Value `json:"notes"`
	Assigns []jsontext.Value `json:"assigns"`
	Answer  jsontext.Value   `json:"answer,omitzero"`
}

// ShowTrial is where an experiment stands, and its progress.
type ShowTrial struct {
	Status   string           `json:"status"`
	Progress []jsontext.Value `json:"progress"`
}

// ShowReliant is an entry relying on the one shown.
type ShowReliant struct {
	ID          string `json:"id"`
	ClaudesCall bool   `json:"claudes_call"`
}

// showResult maps a history into what show --json shows, each value moves
// changed mapped to where it is now.
func showResult(h record.History, moves record.Moves) (ShowResult, error) {
	var enc encoder
	r := ShowResult{
		Entry:      enc.entry(h.Entry),
		Kind:       h.Kind.Name,
		Area:       string(h.Area),
		Retags:     enc.entries(h.Retags),
		ReliedOnBy: make([]ShowReliant, len(h.ReliedOnBy)),
		Moved:      movedIn(h, moves),
	}
	for i, rel := range h.ReliedOnBy {
		r.ReliedOnBy[i] = ShowReliant{ID: string(rel.ID), ClaudesCall: rel.ClaudesCall}
	}
	if h.Notes != nil {
		r.Notes = enc.entries(h.Notes)
	}
	if h.Keeps != nil {
		r.Keeps = enc.entries(h.Keeps)
	}
	if f := h.Force; f != nil {
		r.Force = &ShowForce{InForce: f.InForce, Head: string(f.Head), UpdatedBy: make([]string, len(f.UpdatedBy))}
		for i, u := range f.UpdatedBy {
			r.Force.UpdatedBy[i] = string(u.ID)
		}
		if f.ReplacedBy != nil {
			r.Force.ReplacedBy = enc.entry(*f.ReplacedBy)
		}
	}
	if a := h.Agreement; a != nil {
		r.Agreement = &ShowAgreement{
			With: string(a.With), Agreed: a.Agreed, AgreedWhenMade: personIDs(a.AgreedWhenMade),
			Agrees: enc.entries(a.Agrees), ClaudesCall: a.ClaudesCall,
		}
	}
	if a := h.Answering; a != nil {
		r.Answering = &ShowAnswering{
			For: string(a.For), Ask: string(a.Ask), Open: a.Open, Notes: enc.entries(a.Notes), Assigns: enc.entries(a.Assigns),
		}
		if a.Answer != nil {
			r.Answering.Answer = enc.entry(*a.Answer)
		}
	}
	if t := h.Trial; t != nil {
		r.Trial = &ShowTrial{Status: string(t.Status), Progress: enc.entries(t.Progress)}
	}
	if w := h.Withdrawal; w != nil {
		r.Withdrawal = enc.entry(*w)
	}
	return r, enc.err
}

// movedIn are the evidence and commits h's entries name that moves changed,
// each as recorded, keyed to where it is now: its own, and those of the
// entry that replaced it, its notes and its progress entries.
func movedIn(h record.History, moves record.Moves) map[string]string {
	entries := []record.Entry{h.Entry}
	entries = append(entries, h.Notes...)
	if f := h.Force; f != nil && f.ReplacedBy != nil {
		entries = append(entries, *f.ReplacedBy)
	}
	if a := h.Answering; a != nil {
		entries = append(entries, a.Notes...)
	}
	if t := h.Trial; t != nil {
		entries = append(entries, t.Progress...)
	}
	return moves.Changed(entries...)
}

// encoder writes entries as the record holds them, keeping the first error.
type encoder struct {
	err error
}

func (e *encoder) entry(entry record.Entry) jsontext.Value {
	v, err := record.Encode(entry)
	if err != nil && e.err == nil {
		e.err = err
	}
	return v
}

func (e *encoder) entries(list []record.Entry) []jsontext.Value {
	out := make([]jsontext.Value, len(list))
	for i, entry := range list {
		out[i] = e.entry(entry)
	}
	return out
}

// partIDs are the parts of the question h is of, for show and area to fill:
// none for an entry of another kind, so its JSON leaves them out.
func partIDs(h record.History) []string {
	if h.Kind.MadeBy != record.TypeQuestion {
		return nil
	}
	return ids(h.Parts)
}

func personIDs(list []record.Person) []string {
	out := make([]string, len(list))
	for i, p := range list {
		out[i] = string(p)
	}
	return out
}

func ids(list []record.ID) []string {
	out := make([]string, len(list))
	for i, id := range list {
		out[i] = string(id)
	}
	return out
}

// writeJSON writes one result as the run's one JSON document, a map's
// members in order of their names, so a run prints the same document each
// time.
func writeJSON(w io.Writer, v any) error {
	b, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("encode the result: %w", err)
	}
	_, err = fmt.Fprintf(w, "%s\n", b)
	return err
}
