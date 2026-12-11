package cli

import (
	"fmt"
	"io"
	"strings"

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
			"page or a session file, where a mention can't be told apart: it names each line there that mentions a moved id, " +
			"every such line of the pages and the branch's own lines of the session files, to fix by hand. While rebasing, keep " +
			"the default branch's lines of the log first, then the branch's; run renumber once, after. It prints each id it moves, " +
			"each line of the log it rewrites, then each line to fix by hand.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := deps.Open(cmd.Context())
			if err != nil {
				return err
			}
			result, err := deps.Renumberer.Renumber(cmd.Context(), p)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(deps.Out, renumberResult(result))
			}
			return writeRenumber(deps.Out, result)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print each id moved, each line rewritten and each line to fix by hand as JSON")
	return cmd
}

// writeRenumber prints each id moved, then each line of the log rewritten,
// then each line left to fix by hand, each with the ids moved on it; or that
// there was nothing to renumber.
func writeRenumber(w io.Writer, r renumber.Result) error {
	out := &lines{w: w}
	if len(r.Moved) == 0 {
		out.say("nothing to renumber: each of the branch's own entries takes the next free id already")
		return out.err
	}
	for _, m := range r.Moved {
		out.say("%s", moveText(m))
	}
	for _, c := range r.Changes {
		out.say("%s:%d: rewritten: %s", c.File, c.Line, movesText(c.Moved))
	}
	for _, c := range r.Mentions {
		out.say("%s:%d: fix by hand: %s", c.File, c.Line, movesText(c.Moved))
	}
	return out.err
}

func movesText(list []record.Renumbered) string {
	words := make([]string, len(list))
	for i, m := range list {
		words[i] = moveText(m)
	}
	return strings.Join(words, ", ")
}

func moveText(m record.Renumbered) string {
	return fmt.Sprintf("%s is now %s", m.From, m.To)
}

// RenumberResult is what ledger renumber --json shows: each id moved, in
// order, each line of the log rewritten, and each line of a page or a
// session file to fix by hand. Where nothing moved, each is empty.
type RenumberResult struct {
	Moved    []Move           `json:"moved"`
	Changes  []RenumberChange `json:"changes"`
	Mentions []RenumberChange `json:"mentions"`
}

// Move is an id, and the id it takes instead.
type Move struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// RenumberChange is a line, and the ids moved on it.
type RenumberChange struct {
	File  string `json:"file"`
	Line  int    `json:"line"`
	Moved []Move `json:"moved"`
}

// renumberResult maps what renumber did into what renumber --json shows.
func renumberResult(r renumber.Result) RenumberResult {
	return RenumberResult{Moved: moves(r.Moved), Changes: renumberChanges(r.Changes), Mentions: renumberChanges(r.Mentions)}
}

func renumberChanges(list []renumber.Change) []RenumberChange {
	out := make([]RenumberChange, len(list))
	for i, c := range list {
		out[i] = RenumberChange{File: c.File, Line: c.Line, Moved: moves(c.Moved)}
	}
	return out
}

func moves(list []record.Renumbered) []Move {
	out := make([]Move, len(list))
	for i, m := range list {
		out[i] = Move{From: string(m.From), To: string(m.To)}
	}
	return out
}
