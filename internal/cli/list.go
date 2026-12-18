package cli

import (
	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/record"
)

func newListCommand(deps Deps) *cobra.Command {
	var (
		asJSON bool
		flags  listFlags
	)
	cmd := &cobra.Command{
		Use:   "list [KIND]",
		Short: "List entries, filtered by kind, area, standing, who answers, whom they ask, status or agreement",
		Long: "List the entries of a kind (decision, question, finding or experiment), or of every kind, but those withdrawn. " +
			"Filters combine: each one given narrows the list. " +
			"With research, or R, as KIND, list each research report instead: its id, its path and its title, from its first heading. The filters don't apply to reports.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := deps.Open(cmd.Context())
			if err != nil {
				return err
			}
			if listsResearch(args) {
				if err := ensureNoEntryFilters(flags); err != nil {
					return err
				}
				reports, err := p.Reports(cmd.Context())
				if err != nil {
					return err
				}
				if asJSON {
					return writeJSON(deps.Out, researchResult(reports))
				}
				return writeReports(deps.Out, reports)
			}
			f, err := listFilter(p.Rules(), flags, args)
			if err != nil {
				return usageError{beforeTheirMigration(p, err)}
			}
			state, err := p.Loader().Load(cmd.Context())
			if err != nil {
				return err
			}
			hs, err := state.List(f)
			if err != nil {
				return err
			}
			if asJSON {
				enc := historyEncoder{moves: state.Moves()}
				r := ListResult{Entries: enc.all(hs)}
				if enc.err != nil {
					return enc.err
				}
				return writeJSON(deps.Out, r)
			}
			out := &lines{w: deps.Out, people: state.Rules().People}
			writeListed(out, hs)
			return out.err
		},
	}
	cmd.Flags().StringVar(&flags.area, "area", "", "only entries in this area")
	cmd.Flags().BoolVar(&flags.live, "open", false, "only what's in force or open: decisions and findings in force, open questions, experiments planned or running")
	cmd.Flags().StringVar(&flags.who, "for", "", "only questions this person answers, by name or id")
	cmd.Flags().StringVar(&flags.ask, "ask", "", "only questions whose person asks this contact, by name or id")
	cmd.Flags().StringVar(&flags.status, "status", "", "only experiments with this status: planned, running, done or dropped")
	cmd.Flags().BoolVar(&flags.unagreed, "unagreed", false, "only Claude's calls in force that no one has agreed")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the entries, or the research reports, as JSON")
	return cmd
}

// listFlags are list's filters as given.
type listFlags struct {
	area, who, ask, status string
	live, unagreed         bool
}

// given are the filters given, each as its flag, in the order list's help
// gives them.
func (f listFlags) given() []string {
	flags := []struct {
		name  string
		given bool
	}{
		{"--area", f.area != ""}, {"--open", f.live}, {"--for", f.who != ""},
		{"--ask", f.ask != ""}, {"--status", f.status != ""}, {"--unagreed", f.unagreed},
	}
	var given []string
	for _, flag := range flags {
		if flag.given {
			given = append(given, flag.name)
		}
	}
	return given
}

// listFilter reads list's KIND and flags into the filter they ask for, by
// the project's rules: a kind of its entries, a status, one of its people,
// and one of its contacts, each by name or id.
func listFilter(rules record.Rules, flags listFlags, args []string) (record.Filter, error) {
	f := record.Filter{Area: record.Area(flags.area), Live: flags.live, Unagreed: flags.unagreed}
	if len(args) == 1 {
		kind, err := listKind(rules.Kinds, args[0])
		if err != nil {
			return record.Filter{}, err
		}
		f.Kind = kind.Prefix
	}
	if flags.status != "" {
		status, err := record.ParseStatus(flags.status)
		if err != nil {
			return record.Filter{}, err
		}
		f.Status = status
	}
	if flags.who != "" {
		who, err := rules.People.Person("--for", flags.who)
		if err != nil {
			return record.Filter{}, err
		}
		f.For = who
	}
	if flags.ask != "" {
		ask, err := rules.People.Contact("--ask", flags.ask)
		if err != nil {
			return record.Filter{}, err
		}
		f.Ask = ask
	}
	return f, nil
}
