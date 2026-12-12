package cli

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/agent"
)

func newSetupCommand(deps Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "setup",
		Short: "Print the guide Claude follows to set the project up for Ledger",
		Long: "Print the guide Claude follows to set Ledger up for the project's owner: confirm the owner, run ledger init, " +
			"do what it says, check, commit, then run ledger agent. It looks at no repository and changes nothing.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := io.WriteString(deps.Out, agent.Setup)
			return err
		},
	}
}
