package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/refs"
)

func newRefsCommand(deps Deps) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "refs [FILE]",
		Short: "Say where each id a file, or stdin, cites stands",
		Long: "Find each id a file cites, or the text on stdin, read as check reads a page, so an id in fenced code or in a " +
			"code span holding more than the id is left out, and say where it stands in the record: in force, replaced " +
			"and by what, open, answered and by what, dropped, an experiment's status, withdrawn, or not found. It exits 0 whatever it " +
			"finds; 2 for a FILE it can't read, and 1 where the record can't be read.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			text, err := refsInput(cmd, deps, args)
			if err != nil {
				return err
			}
			p, err := deps.Open(cmd.Context())
			if err != nil {
				return err
			}
			state, err := p.Loader().Load(cmd.Context())
			if err != nil {
				return err
			}
			reports, err := p.Files(deps.Git).Reports()
			if err != nil {
				return err
			}
			found := refs.Find(string(text), p.Rules().Kinds, state, reports)
			if asJSON {
				return writeJSON(deps.Out, refsResult(found))
			}
			out := &lines{w: deps.Out}
			for _, r := range found {
				out.say("%s %s", r.ID, whereRefStands(r, state.Rules().People))
			}
			return out.err
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print each id and where it stands as JSON")
	return cmd
}

// refsInput is the text refs reads: the file named, which it is a usage
// error not to read, or stdin.
func refsInput(cmd *cobra.Command, deps Deps, args []string) ([]byte, error) {
	if len(args) == 1 {
		text, err := deps.ReadFile(args[0])
		if err != nil {
			return nil, usageError{err}
		}
		return text, nil
	}
	text, err := io.ReadAll(cmd.InOrStdin())
	if err != nil {
		return nil, fmt.Errorf("read the text from stdin: %w", err)
	}
	return text, nil
}

// RefsResult is what ledger refs --json shows: each id the text names, once,
// in the order first named.
type RefsResult struct {
	Refs []Ref `json:"refs"`
}

// Ref is an id and where it stands: its state, in_force, replaced, open,
// answered, dropped, an experiment's status, withdrawn, report or not_found;
// then the entries that changed it, where they did.
type Ref struct {
	ID         string   `json:"id"`
	Found      bool     `json:"found"`
	State      string   `json:"state"`
	ReplacedBy string   `json:"replaced_by,omitempty"` // the entry that replaced it
	Head       string   `json:"head,omitempty"`        // what stands in its place now, where it was replaced
	UpdatedBy  []string `json:"updated_by,omitempty"`  // decisions that update it, leaving it in force
	AnsweredBy []string `json:"answered_by,omitempty"` // the decisions that answered a question
	For        string   `json:"for,omitempty"`         // who answers an open question
}

// The states of Ref, but an experiment's, which is its status.
const (
	refInForce   = "in_force"
	refReplaced  = "replaced"
	refOpen      = "open"
	refAnswered  = "answered"
	refDropped   = "dropped"
	refWithdrawn = "withdrawn"
	refReport    = "report"
	refNotFound  = "not_found"
)

// refsResult maps the ids refs found into what refs --json shows.
func refsResult(found []refs.Ref) RefsResult {
	out := make([]Ref, len(found))
	for i, r := range found {
		out[i] = refResult(r)
	}
	return RefsResult{Refs: out}
}

// refResult is where one id stands, as fields.
func refResult(r refs.Ref) Ref {
	out := Ref{ID: string(r.ID), Found: r.Found()}
	switch h := r.History; {
	case r.Report:
		out.State = refReport
	case h == nil:
		out.State = refNotFound
	case h.Withdrawal != nil:
		out.State = refWithdrawn
	case h.Force != nil:
		out.State, out.UpdatedBy = refInForce, updaterIDs(h.Force.UpdatedBy)
		if by := h.Force.ReplacedBy; by != nil {
			out.State, out.ReplacedBy, out.Head = refReplaced, string(by.ID), string(h.Force.Head)
		}
	case h.Answering != nil:
		out.State = answeringState(h.Answering)
		out.AnsweredBy = answeredBy(h.Answering)
		if h.Answering.Open {
			out.For = string(h.Answering.For)
		}
	case h.Trial != nil:
		out.State = string(h.Trial.Status)
	}
	return out
}

// answeringState is a question's state: open, answered or dropped.
func answeringState(a *record.Answering) string {
	switch {
	case a.Open:
		return refOpen
	case a.Answer.Dropped != "":
		return refDropped
	}
	return refAnswered
}

// answeredBy are the decisions that answered a question; none while it is
// open or once dropped.
func answeredBy(a *record.Answering) []string {
	if a.Answer == nil {
		return nil
	}
	return ids(a.Answer.Answered())
}

func updaterIDs(list []record.Updater) []string {
	out := make([]string, len(list))
	for i, u := range list {
		out[i] = string(u.ID)
	}
	return out
}

// whereRefStands words where an id refs found stands: as the reads word an
// entry's standing, naming people by their names in people, or a research
// report, or not found.
func whereRefStands(r refs.Ref, people record.People) string {
	switch {
	case r.Report:
		return "research report"
	case r.History == nil:
		return "not found"
	}
	return strings.Join(standing(*r.History, people), ", ")
}
