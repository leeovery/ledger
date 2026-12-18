package cli

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
)

func newAreaCommand(deps Deps) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "area NAME",
		Short: "Show an area's decisions and findings in force, open questions and experiments, and the specs citing each",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := deps.Open(cmd.Context())
			if err != nil {
				return err
			}
			state, err := p.Loader().Load(cmd.Context())
			if err != nil {
				return err
			}
			v, err := state.AreaView(record.Area(args[0]))
			if err != nil {
				return err
			}
			specs, err := p.Specs(cmd.Context())
			if err != nil {
				return err
			}
			if asJSON {
				r, err := areaResult(v, specs, state.Moves())
				if err != nil {
					return err
				}
				return writeJSON(deps.Out, r)
			}
			return writeArea(deps.Out, v, specs, state.Rules().People)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the area as JSON")
	return cmd
}

// writeArea shows each kind the area holds anything of, under a title that
// says where its entries stand, a blank line between kinds. A line leaves out
// what the title says, and the specs citing an entry follow it, indented. A
// question part of another the area shows is listed under it, indented.
// Where nothing stands in the area, it says so. It names each person by
// their current name in people.
func writeArea(w io.Writer, v record.AreaView, specs project.Specs, people record.People) error {
	out := &lines{w: w, people: people}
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
		writeBranches(out, "", p.Kind, p.Tree(), specs)
	}
	return out.err
}

// writeBranches writes a line for each entry after indent, the specs citing
// it below it, then its parts, indented two spaces more.
func writeBranches(out *lines, indent string, k record.Kind, tree []record.Branch, specs project.Specs) {
	for _, b := range tree {
		h := b.History
		standing := out.standing(h)
		if k.Stands != record.StandingStatus {
			standing = standing[1:]
		}
		out.say("%s%s", indent, entryLine(h, append(out.from(h), standing...)...))
		writeCitingSpecs(out, indent+"  ", specs.Citing(h.Entry.ID))
		writeBranches(out, indent+"  ", k, b.Parts, specs)
	}
}
