package cli

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/migrate"
)

func newMigrateCommand(deps Deps) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "migrate",
		Short: "Move the record to the format this Ledger writes",
		Long: "Move the record from the format .ledger.toml names to the one this Ledger writes, through each numbered " +
			"migration in turn. Every other command refuses to write until it has. The migrations run in memory, the log " +
			"they leave must load and the settings they leave must read, and then every file they changed is written, " +
			"and every file they removed removed, together, .ledger.toml last; any failure writes nothing, and says " +
			"which migration failed and why. It prints each migration applied, and what it did. A record of a newer " +
			"format is refused: upgrade Ledger instead.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := deps.Open(cmd.Context())
			if err != nil {
				return err
			}
			r, err := deps.Migrator.Migrate(cmd.Context(), p)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(deps.Out, migrateResult(r))
			}
			return writeMigrate(deps.Out, r)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the formats before and after, and each migration applied, as JSON")
	return cmd
}

// writeMigrate prints each migration applied, then the format the record
// moved to; or that it is at this Ledger's format already.
func writeMigrate(w io.Writer, r migrate.Report) error {
	out := &lines{w: w}
	if r.From == r.To {
		out.say("nothing to migrate: the record is format %d, the format this Ledger writes", r.To)
		return out.err
	}
	for _, a := range r.Applied {
		out.say("format %d: %s", a.To, a.Did)
	}
	out.say("migrated the record from format %d to format %d", r.From, r.To)
	return out.err
}

// MigrateResult is what ledger migrate --json shows: the record's format
// before and after, and each migration applied, in order. Where the formats
// are the same, nothing was applied.
type MigrateResult struct {
	From    int              `json:"from"`
	To      int              `json:"to"`
	Applied []AppliedMigrate `json:"applied"`
}

// AppliedMigrate is a migration applied: the format it moved the record to,
// and what it did.
type AppliedMigrate struct {
	Format int    `json:"format"`
	Did    string `json:"did"`
}

// migrateResult maps what migrate did into what migrate --json shows.
func migrateResult(r migrate.Report) MigrateResult {
	applied := make([]AppliedMigrate, len(r.Applied))
	for i, a := range r.Applied {
		applied[i] = AppliedMigrate{Format: a.To, Did: a.Did}
	}
	return MigrateResult{From: r.From, To: r.To, Applied: applied}
}
