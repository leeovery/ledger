package cli

import (
	"errors"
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
		Short: "Say where each id a file, or stdin, names stands",
		Long: "Find each id a file names, or the text on stdin, and say where it stands in the record: in force, replaced " +
			"and by what, open, answered and by what, dropped, an experiment's status, or not found. Where the record doesn't " +
			"replay, it says why on stderr, and names each id as not judged. It reports, and never fails on what it finds.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := deps.Open(cmd.Context())
			if err != nil {
				return err
			}
			state, err := p.Loader().Load(cmd.Context())
			if _, unreplayed := errors.AsType[*record.LineError](err); unreplayed {
				showText(cmd.ErrOrStderr(), err)
			} else if err != nil {
				return err
			}
			reports, err := p.Files().Reports()
			if err != nil {
				return err
			}
			text, err := refsInput(cmd, deps, args)
			if err != nil {
				return err
			}
			found := refs.Find(string(text), p.Rules().Kinds, state, reports)
			if asJSON {
				return writeJSON(deps.Out, refsResult(found))
			}
			out := &lines{w: deps.Out}
			for _, r := range found {
				out.say("%s %s", r.ID, whereRefStands(r))
			}
			return out.err
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print each id and where it stands as JSON")
	return cmd
}

// refsInput is the text refs reads: the file named, or stdin.
func refsInput(cmd *cobra.Command, deps Deps, args []string) ([]byte, error) {
	if len(args) == 1 {
		return deps.ReadFile(args[0])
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

// Ref is an id, whether the record holds it, and where it stands, worded as
// the text says it.
type Ref struct {
	ID     string `json:"id"`
	Found  bool   `json:"found"`
	Stands string `json:"stands"`
}

// refsResult maps the ids refs found into what refs --json shows.
func refsResult(found []refs.Ref) RefsResult {
	out := make([]Ref, len(found))
	for i, r := range found {
		out[i] = Ref{ID: string(r.ID), Found: r.Found(), Stands: whereRefStands(r)}
	}
	return RefsResult{Refs: out}
}

// whereRefStands words where an id refs found stands: as the reads word an
// entry's standing, or a research report, or not found, or not judged.
func whereRefStands(r refs.Ref) string {
	switch {
	case r.Unjudged:
		return "not judged: the record doesn't replay"
	case r.Report:
		return "research report"
	case r.History == nil:
		return "not found"
	}
	return strings.Join(standing(*r.History), ", ")
}
