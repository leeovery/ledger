package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

func newShowCommand(deps Deps) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "show ID",
		Short: "Show an entry and its history",
		Long: "Show a decision, question, finding or experiment, and what has happened to it since: " +
			"what replaced or updated it, its agreement, its notes and answer, its keeps, its progress, its withdrawal, what relies on it, " +
			"and the specs, live or built, that cite it. " +
			"An id no entry has now finds each entry an import kept it for as its old id. " +
			"A research report's id, as R4, shows the report: its title and path, the entries drawing on it in their sources, and the specs citing it. " +
			"Each evidence path and commit is shown where the record's moved entries put it now, with \"moved from\" the one recorded beside it; " +
			"with --json, the entry keeps them as recorded, and moved maps each a move changed to where it is now.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := deps.Open(cmd.Context())
			if err != nil {
				return err
			}
			state, err := p.Loader().Load(cmd.Context())
			if err != nil {
				return err
			}
			report, isReport, err := reportAsked(cmd.Context(), p, state, args[0])
			switch {
			case err != nil:
				return err
			case isReport && asJSON:
				return writeReportJSON(deps.Out, report)
			case isReport:
				return writeReport(deps.Out, report, state.Rules().People)
			}
			found, err := lookUp(state, args[0])
			if err != nil {
				return err
			}
			specs, err := p.Specs(cmd.Context())
			if err != nil {
				return err
			}
			at := inWorkingTree(p, state.Moves())
			if asJSON {
				return writeShownJSON(deps.Out, found, specs, at)
			}
			return writeShown(deps.Out, found, specs, state.Rules().People, at)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the entry and its history as JSON")
	return cmd
}

// shown is what show found for the id it was asked for: the entry it is the
// id of, or where it is no entry's id now, each entry whose old id it is
// (D85), with OldID set to it.
type shown struct {
	Histories []record.History
	OldID     string
}

// lookUp finds the entries asked names. A current id always wins over an old
// one; where asked is neither, the error is the current id's.
func lookUp(state *record.State, asked string) (shown, error) {
	h, err := current(state, asked)
	if err == nil {
		return shown{Histories: []record.History{h}}, nil
	}
	if olds := state.WithOldID(asked); len(olds) > 0 {
		return shown{Histories: olds, OldID: asked}, nil
	}
	return shown{}, err
}

// current is the history of the entry asked is the id of. Text that is no
// entry's id, as against an id no entry has yet, is a usage error.
func current(state *record.State, asked string) (record.History, error) {
	id, err := record.ParseID(asked)
	if err == nil {
		_, err = state.Rules().Kinds.EntryOf(id)
	}
	if err != nil {
		return record.History{}, usageError{err}
	}
	return state.History(id)
}

// writeShown writes each history found, a blank line between, each found by
// an old id under a line saying so, naming each person by their current name
// in people, and each file an entry names where at says it lies.
func writeShown(w io.Writer, found shown, specs project.Specs, people record.People, at where) error {
	for i, h := range found.Histories {
		if i > 0 {
			if _, err := fmt.Fprintln(w); err != nil {
				return err
			}
		}
		if found.OldID != "" {
			if _, err := fmt.Fprintf(w, "%s is the old id of %s\n", found.OldID, h.Entry.ID); err != nil {
				return err
			}
		}
		if err := writeHistory(w, h, specs.Citing(h.Entry.ID), people, at); err != nil {
			return err
		}
	}
	return nil
}

// writeShownJSON writes the history found as a ShowResult, or where found
// by an old id, every history as a ShowOldIDResult, each with where at says
// the files its entry names lie.
func writeShownJSON(w io.Writer, found shown, specs project.Specs, at where) error {
	results := make([]ShowResult, len(found.Histories))
	for i, h := range found.Histories {
		r, err := showResult(h, at.moves)
		if err != nil {
			return err
		}
		r.Specs = specs.Citing(h.Entry.ID)
		r.Parts = partIDs(h)
		r.Paths = at.paths(h)
		results[i] = r
	}
	if found.OldID == "" {
		return writeJSON(w, results[0])
	}
	return writeJSON(w, ShowOldIDResult{OldID: found.OldID, Entries: results})
}
