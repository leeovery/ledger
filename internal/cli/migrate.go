package cli

import (
	"context"
	"fmt"
	"io"
	"slices"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/github"
	"github.com/leeovery/ledger/internal/ignores"
	"github.com/leeovery/ledger/internal/migrate"
	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
)

func newMigrateCommand(deps Deps) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "migrate",
		Short: "Move the record to the format this Ledger writes",
		Long: "Move the record from the format .ledger.toml names to the one this Ledger writes, through each numbered " +
			"migration in turn. Every other command that reads or writes the record refuses it until it has, unless the record is locked on " +
			"this machine, which can't migrate it; a check reads an older commit through the migrations. The migrations run in memory, the log " +
			"they leave must load and the settings they leave must read, and then every file they changed is written, " +
			"and every file they removed removed, together, .ledger.toml last; any failure writes nothing, and says " +
			"which migration failed and why. It stages every file it wrote or removed, a file it moved as both, and commits nothing. " +
			"It prints each migration applied, and what it did, then what each format applied " +
			"brings, what of the record git ignores, " + github.WorkflowPath + " where it rewrote the workflow's Ledger version to this one's, so the check on GitHub reads the new format, " +
			"what it staged, what each branch made before it does, who joins, on the move to format 7, by whether this machine's person is one of the people, " +
			"and that Claude is to run ledger agent again and reread the practice. A record of a newer " +
			"format is refused: upgrade Ledger instead.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := deps.Open(cmd.Context())
			if err != nil {
				return err
			}
			if err := ensureUnlocked(cmd.Context(), deps, p, "migrate"); err != nil {
				return err
			}
			r, err := deps.Migrator.Migrate(cmd.Context(), p)
			if err != nil {
				return err
			}
			var ignored []ignores.Ignored
			var join, workflow string
			if r.From != r.To {
				// The record moved on and is written, so a failure here is a
				// notice, never the command failing.
				if ignored, err = ignores.Find(cmd.Context(), p.Git(deps.Git)); err != nil {
					sayNotice(deps.Err, fmt.Sprintf("the record is migrated, but what of it git ignores can't be read: %v", err))
				}
				if r.Unstaged != nil {
					sayNotice(deps.Err, fmt.Sprintf("the record is migrated, but git couldn't stage it: %v", r.Unstaged))
				}
				if join, err = whoJoins(cmd.Context(), deps, r); err != nil {
					sayNotice(deps.Err, fmt.Sprintf("the record is migrated, but this machine's person can't be read: %v", err))
				}
				if workflow, err = repin(cmd.Context(), deps, p); err != nil {
					sayNotice(deps.Err, fmt.Sprintf("the record is migrated, but the workflow of the check on GitHub isn't: %v", err))
				}
			}
			if asJSON {
				return writeJSON(deps.Out, migrateResult(r, ignored, workflow))
			}
			return writeMigrate(deps.Out, r, ignored, join, workflow)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the formats before and after, each migration applied, what of the record git ignores, and the workflow it rewrote, as JSON")
	return cmd
}

// repin keeps the workflow of the check on GitHub in p installing this
// Ledger, as the record moved on, and gives its path where it rewrote it.
func repin(ctx context.Context, deps Deps, p project.Project) (string, error) {
	rewrote, err := deps.Repinner.Repin(ctx, p)
	if !rewrote {
		return "", err
	}
	return github.WorkflowPath, err
}

// writeMigrate prints each migration applied, the format the record moved
// to, what each format applied brings, what of the record git ignores, the
// workflow of the check on GitHub, where it rewrote it, the files it staged
// to commit, or to stage and commit where git couldn't stage them, that
// each branch made before then migrates itself before it merges, join, who
// joins next, where it says, then to reread the practice; or that the
// record is at this Ledger's format already.
func writeMigrate(w io.Writer, r migrate.Report, ignored []ignores.Ignored, join, workflow string) error {
	out := &lines{w: w}
	if r.From == r.To {
		out.say("nothing to migrate: the record is format %d, the format this Ledger writes", r.To)
		return out.err
	}
	for _, a := range r.Applied {
		out.say("format %d: %s", a.To, a.Did)
	}
	out.say("migrated the record from format %d to format %d", r.From, r.To)
	for _, a := range r.Applied {
		out.say("format %d brings %s", a.To, a.Brings)
	}
	for _, i := range ignored {
		out.say("report: %s", i.Report())
	}
	changed := r.Changed
	if workflow != "" {
		out.say("rewrote %s to install this Ledger, so the check on GitHub reads format %d, and staged it", workflow, r.To)
		changed = append(slices.Clone(changed), workflow)
	}
	if r.Unstaged != nil {
		out.say("next: stage and commit %s", record.AndList(changed))
	} else {
		out.say("staged %s; next: commit them", record.AndList(changed))
	}
	out.say("then each branch made before this commit runs ledger migrate, and commits it, before it merges, so its lines merge as one")
	if join != "" {
		out.say("%s", join)
	}
	out.say("once the steps above are done, run ledger agent again and reread the practice before going on, because this session read it before the record moved on")
	return out.err
}

// whoJoins is who joins the record r moved onto format 7 from before it, as
// this machine stands, as the summary reads its person: the migration names
// people by id, and joins no machine (D3hvyr), so each person joins at
// their first session after it, but this machine's where the people already
// hold it. It is "" where r
// moved the record neither onto format 7 nor past it.
func whoJoins(ctx context.Context, deps Deps, r migrate.Report) (string, error) {
	if !project.Older(r.From, settings.PeopleFormat) || project.Older(r.To, settings.PeopleFormat) {
		return "", nil
	}
	p, err := deps.Open(ctx)
	if err != nil {
		return "", err
	}
	me, err := keyboardOf(ctx, deps, p)
	if err != nil {
		return "", err
	}
	return joinsWith(me), nil
}

// joinsWith is who joins a record just moved onto format 7, this machine's
// person being me.
func joinsWith(me keyboard) string {
	const each = "each person joins at their first session after this, as the summary says"
	switch {
	case me.known:
		return fmt.Sprintf("then each other person joins at their first session after this, as the summary says; this machine's person is %s, one of the people already", me.name())
	case me.misread != nil:
		return fmt.Sprintf("then %s, this machine's among them, as %s: the summary says how to mend it", each, messageOf(me.misread))
	case me.id == "":
		return "then " + each + ", this machine's among them, as git's config names no ledger.person"
	}
	return fmt.Sprintf("then %s, this machine's among them, as git's config names %s, whom the project doesn't know", each, me.id)
}

// MigrateResult is what ledger migrate --json shows: the record's format
// before and after, each migration applied, in order, a report of each
// thing of the record git ignores, left out where there is none, and the
// workflow of the check on GitHub, where it was rewritten to install this
// Ledger. Where the formats are the same, nothing was applied.
type MigrateResult struct {
	From     int              `json:"from"`
	To       int              `json:"to"`
	Applied  []AppliedMigrate `json:"applied"`
	Reports  []string         `json:"reports,omitzero"`
	Workflow string           `json:"workflow,omitzero"`
}

// AppliedMigrate is a migration applied: the format it moved the record to,
// what it did, and what that format brings.
type AppliedMigrate struct {
	Format int    `json:"format"`
	Did    string `json:"did"`
	Brings string `json:"brings"`
}

// migrateResult maps what migrate did into what migrate --json shows.
func migrateResult(r migrate.Report, ignored []ignores.Ignored, workflow string) MigrateResult {
	applied := make([]AppliedMigrate, len(r.Applied))
	for i, a := range r.Applied {
		applied[i] = AppliedMigrate{Format: a.To, Did: a.Did, Brings: a.Brings}
	}
	var reports []string
	for _, ig := range ignored {
		reports = append(reports, ig.Report())
	}
	return MigrateResult{From: r.From, To: r.To, Applied: applied, Reports: reports, Workflow: workflow}
}
