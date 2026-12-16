package cli

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/renumber"
)

func newRenumberCommand(deps Deps) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "renumber",
		Short: "Once a rebase has finished, give the branch's own entries the next free ids",
		Long: "Once a rebase onto the default branch has finished, give the entries after the default branch's log, the branch's " +
			"own, the next free ids, and rewrite each mention of them in the branch's own lines of the log. It never rewrites a " +
			"page or a session file, where a mention can't be told apart: of the branch's own lines there, found by a line diff " +
			"against the default branch, it names each that mentions a moved id, asking whether it means the branch's entry: " +
			"where it does, a page's line is fixed by hand, and a session file's stays, the move noted at the end of today's " +
			"session file. Until the renumbering is committed, running it again repeats the moves and questions. While " +
			"rebasing, keep the default branch's lines of the log first, then the branch's; run renumber once, after. It prints " +
			"each id it moves, each line of the log it rewrites, then each line it asks about.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := deps.Open(cmd.Context())
			if err != nil {
				return err
			}
			renumberer := deps.Renumberer
			renumberer.Keys = keyring(deps, p)
			result, err := renumberer.Renumber(cmd.Context(), p)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(deps.Out, renumberResult(result))
			}
			return writeRenumber(deps.Out, result)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print each id moved, each line rewritten and each line asked about as JSON")
	return cmd
}

// writeRenumber prints each id moved, then each line of the log rewritten,
// then each line it asks about, each with the ids moved on it; or that
// there was nothing to renumber. A renumbering found again, not yet
// committed, opens by saying so.
func writeRenumber(w io.Writer, r renumber.Result) error {
	out := &lines{w: w}
	if len(r.Moved) == 0 {
		out.say("nothing to renumber: each of the branch's own entries takes the next free id already")
		return out.err
	}
	if r.Repeated {
		out.say("renumbered already, not yet committed, so nothing was written; until the log is committed, renumber repeats its moves and questions:")
	}
	for _, m := range r.Moved {
		out.say("%s", renumber.Moves([]record.Renumbered{m}))
	}
	for _, c := range r.Changes {
		out.say("%s:%d: rewritten: %s", c.File, c.Line, renumber.Moves(c.Moved))
	}
	for _, c := range r.Mentions {
		out.say("%s:%d: %s", c.File, c.Line, c.Question())
	}
	return out.err
}

// RenumberResult is what ledger renumber --json shows: each id moved, in
// order, each line of the log rewritten, and each line of a page or a
// session file the branch wrote that it asks about; and whether it is a
// renumbering found again, not yet committed. Where nothing moved, each is
// empty.
type RenumberResult struct {
	Moved    []Move           `json:"moved"`
	Changes  []RenumberChange `json:"changes"`
	Mentions []RenumberChange `json:"mentions"`
	Repeated bool             `json:"repeated"`
}

// Move is an id, and the id it takes instead.
type Move struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// RenumberChange is a line, and the ids moved on it. A line asked about
// also gives the moved ids it mentions more than once, and the question.
type RenumberChange struct {
	File         string   `json:"file"`
	Line         int      `json:"line"`
	Moved        []Move   `json:"moved"`
	MoreThanOnce []string `json:"more_than_once,omitzero"`
	Question     string   `json:"question,omitzero"`
}

// renumberResult maps what renumber did into what renumber --json shows.
func renumberResult(r renumber.Result) RenumberResult {
	mentions := make([]RenumberChange, len(r.Mentions))
	for i, c := range r.Mentions {
		mentions[i] = renumberChange(c)
		mentions[i].Question = c.Question()
		for _, id := range c.Many {
			mentions[i].MoreThanOnce = append(mentions[i].MoreThanOnce, string(id))
		}
	}
	changes := make([]RenumberChange, len(r.Changes))
	for i, c := range r.Changes {
		changes[i] = renumberChange(c)
	}
	return RenumberResult{Moved: moves(r.Moved), Changes: changes, Mentions: mentions, Repeated: r.Repeated}
}

func renumberChange(c renumber.Change) RenumberChange {
	return RenumberChange{File: c.File, Line: c.Line, Moved: moves(c.Moved)}
}

func moves(list []record.Renumbered) []Move {
	out := make([]Move, len(list))
	for i, m := range list {
		out[i] = Move{From: string(m.From), To: string(m.To)}
	}
	return out
}
