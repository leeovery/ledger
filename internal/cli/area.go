package cli

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/record"
)

func newAreaCommand(deps Deps) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "area NAME",
		Short: "Show an area's decisions and findings in force, open questions and experiments",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			state, err := loadRecord(cmd, deps)
			if err != nil {
				return err
			}
			v, err := state.AreaView(record.Area(args[0]))
			if err != nil {
				return err
			}
			if asJSON {
				r, err := areaResult(v)
				if err != nil {
					return err
				}
				return writeJSON(deps.Out, r)
			}
			return writeArea(deps.Out, v)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the area as JSON")
	return cmd
}

// writeArea shows each kind the area holds anything of, under a title that
// says where its entries stand, a blank line between kinds. A line leaves out
// what the title says. Where nothing stands in the area, it says so.
func writeArea(w io.Writer, v record.AreaView) error {
	out := &lines{w: w}
	if !slices.ContainsFunc(v.Parts, func(p record.ViewPart) bool { return len(p.Entries) > 0 }) {
		nones := make([]string, len(v.Parts))
		for i, p := range v.Parts {
			nones[i] = fmt.Sprintf("no %ss %s", p.Kind.Name, viewHolds(p.Kind))
		}
		out.say("nothing stands in area %s: %s", v.Area, strings.Join(nones, ", "))
		return out.err
	}
	first := true
	for _, p := range v.Parts {
		if len(p.Entries) == 0 {
			continue
		}
		if !first {
			out.say("")
		}
		first = false
		out.say("%ss %s:", p.Kind.Name, viewHolds(p.Kind))
		for _, h := range p.Entries {
			details := standing(h)
			if p.Kind.Stands != record.StandingStatus {
				details = details[1:]
			}
			out.say("%s", entryLine(h, details...))
		}
	}
	return out.err
}
