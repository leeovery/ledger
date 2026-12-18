package cli

import (
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/record"
)

func newAffectedCommand(deps Deps) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "affected",
		Short: "List what's in force or open but relies on something since replaced or withdrawn",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			state, err := loadRecord(cmd, deps)
			if err != nil {
				return err
			}
			list := state.Affected()
			if asJSON {
				r, err := affectedResult(list, state.Moves())
				if err != nil {
					return err
				}
				return writeJSON(deps.Out, r)
			}
			return writeAffected(deps.Out, list, state.Rules().People)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print what's affected as JSON")
	return cmd
}

// writeAffected shows each entry affected on its line, then, indented, what
// it relies on that was replaced, and by what, or withdrawn. It names each
// person by their current name in people.
func writeAffected(w io.Writer, list []record.Affected, people record.People) error {
	out := &lines{w: w, people: people}
	if len(list) == 0 {
		out.say("nothing is affected")
	}
	for _, a := range list {
		out.say("%s", out.listedLine(a.History))
		lapsed := make([]string, len(a.Lapsed))
		for i, l := range a.Lapsed {
			lapsed[i] = string(l.ID) + ", " + lapse(l)
		}
		out.say("  relies on %s", strings.Join(lapsed, "; "))
	}
	return out.err
}

// lapse words how an entry relied on lapsed: withdrawn, or what replaced it.
func lapse(l record.Lapsed) string {
	if l.Withdrawn {
		return "withdrawn"
	}
	return replacement(l.ReplacedBy, l.Head)
}
