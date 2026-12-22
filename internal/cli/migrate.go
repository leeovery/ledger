package cli

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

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
			"and that Claude is to run ledger agent again and reread the practice, and ledger agent entries if it had read it. A record of a newer " +
			"format is refused: upgrade Ledger instead. " +
			"Moving the record to format 9 rewrites committed lines of the log in place, once: a one-off made for format 9 alone, " +
			"never a feature of Ledger. It gives each sign-off and scrapping the commit its text names, where git finds the commit holding its spec, " +
			"and writes the rest, what needs judgement, to " + migrate.Worksheet9 + ", left uncommitted: sign-offs and scrappings it couldn't settle, " +
			"the notes on decisions no spec cites, and each evidence path outside .ledger/. Until the worksheet is filled in, the record moves to format 8 " +
			"and no further, and migrate names each item left; once it is, migrate rewrites the lines, notes and entries gaining commits and code " +
			"leaving evidence for them, moves the record to format 9, and deletes the worksheet.",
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
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the formats before and after, each migration applied, what of the record git ignores, the workflow it rewrote, "+
		"and where format 9's one-off rewrite stands, as JSON")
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
// each branch made before then migrates itself before it merges, or across
// format 9 merges the commit in, join, who joins next, where it says, that
// format 9's rewrite of committed lines is a one-off, where the move made
// it, then to reread the practice and the entries topic; or, where the move waits on format 9's
// worksheet, each item it leaves, and what to do; or that the record is at
// this Ledger's format already.
func writeMigrate(w io.Writer, r migrate.Report, ignored []ignores.Ignored, join, workflow string) error {
	out := &lines{w: w}
	if r.From == r.To && !r.Waits() {
		out.say("nothing to migrate: the record is format %d, the format this Ledger writes", r.To)
		if r.Leftover {
			out.say("report: %s", leftoverReport)
		}
		return out.err
	}
	if r.From != r.To {
		writeMoved(out, r, ignored, workflow)
	}
	if join != "" {
		out.say("%s", join)
	}
	if r.Waits() {
		writeWorksheetLeft(out, *r.OneOff)
		return out.err
	}
	if r.OneOff.Rewrites() {
		out.say("%s", oneOffNotice)
	}
	out.say("once the steps above are done, run ledger agent again and reread the practice before going on, and ledger agent entries if this session had read it, because it read them before the record moved on")
	return out.err
}

// writeMoved prints what a move of the record did: each migration applied,
// the format it moved to, what each brings, what of the record git ignores,
// the workflow rewritten, and what it staged, with what's next where the
// move is done, not waiting on format 9's worksheet.
func writeMoved(out *lines, r migrate.Report, ignored []ignores.Ignored, workflow string) {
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
	switch {
	case r.Waits() && r.Unstaged != nil:
		out.say("git couldn't stage %s: stage them by hand", record.AndList(changed))
	case r.Waits():
		out.say("staged %s", record.AndList(changed))
	case r.Unstaged != nil:
		out.say("next: stage and commit %s", record.AndList(changed))
	default:
		out.say("staged %s; next: commit them", record.AndList(changed))
	}
	switch {
	case r.Waits():
	case r.OneOff.Rewrites():
		out.say("then merge this commit into each branch made before it, before that branch merges back, and never run ledger migrate on such a branch: " +
			"two branches each moving to format 9 can't merge, as each rewrote committed lines; where that merge keeps a line twice, " +
			"as it was and as rewritten, keep the rewritten one where the older stood and delete the older, as ledger check says")
	default:
		out.say("then each branch made before this commit runs ledger migrate, and commits it, before it merges, so its lines merge as one")
	}
}

// answering names the item i where an answer to it is wrong: where it is,
// and what it asks, which a note's entry names already.
func answering(i migrate.Item) string {
	if i.Ask == migrate.AskNote {
		return i.Where()
	}
	return i.Where() + ", " + strings.TrimSpace(string(i.Ask)+" "+i.Path)
}

// leftoverReport is what migrate reports of format 9's worksheet left over.
const leftoverReport = migrate.Worksheet9 + ": " + migrate.LeftoverWorksheet

// oneOffNotice is what migrate says of format 9's rewrite of committed
// lines, wherever a move reaches it (D55v7q).
const oneOffNotice = "this rewrite of committed lines is a one-off made for format 9 alone, never to be used again once the migration is done: " +
	"any later correction is a new entry"

// writeWorksheetLeft prints that the move to format 9 waits on its
// worksheet: the items left, and what to do.
func writeWorksheetLeft(out *lines, o migrate.OneOff) {
	switch {
	case o.Added > 0 || o.Moved > 0:
		var did []string
		if o.Added > 0 {
			did = append(did, "added "+things(o.Added)+" the log now asks")
		}
		if o.Moved > 0 {
			did = append(did, "renumbered "+things(o.Moved)+" to follow the log's lines")
		}
		out.say("format 9 waits on %s: %s, keeping each answer given, which leaves %s to fill in",
			migrate.Worksheet9, record.AndList(did), things(len(o.Left)))
	case o.Wrote:
		out.say("format 9 waits on its one-off rewrite of committed lines: wrote %s, left uncommitted, asking %s of the log for you to judge",
			migrate.Worksheet9, things(len(o.Left)))
	default:
		out.say("format 9 waits on %s, which leaves %s to fill in", migrate.Worksheet9, things(len(o.Left)))
	}
	for _, i := range o.Left {
		if why := o.Why[i]; why != "" {
			out.say("left: %s: %s", answering(i), why)
			continue
		}
		out.say("left: %s: %s", i.Where(), i.Question())
	}
	out.say("next: %s", worksheetNext)
	out.say("%s", oneOffNotice)
}

// worksheetNext is what to do while the move to format 9 waits on its
// worksheet.
var worksheetNext = fmt.Sprintf("fill in each item %s asks, reading the line it names, then run ledger migrate again; until then the record stays at format %d, "+
	"commit nothing, and every other command says to run ledger migrate", migrate.Worksheet9, migrate.RewriteFormat-1)

// things counts n things a worksheet asks.
func things(n int) string {
	if n == 1 {
		return "1 thing"
	}
	return fmt.Sprintf("%d things", n)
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
// thing of the record git ignores, and of format 9's worksheet left over,
// left out where there is none, and the workflow of the check on GitHub,
// where it was rewritten to install this Ledger. Where the formats are the
// same, nothing was applied.
type MigrateResult struct {
	From     int              `json:"from"`
	To       int              `json:"to"`
	Applied  []AppliedMigrate `json:"applied"`
	Reports  []string         `json:"reports,omitzero"`
	Workflow string           `json:"workflow,omitzero"`
	OneOff   *OneOffMigrate   `json:"one_off,omitzero"`
}

// OneOffMigrate is where format 9's one-off rewrite of committed lines
// stands, where the move reached it: the worksheet it waits on, whether
// this run wrote it, how many items it added to one written before and
// moved to the lines they stand on now, each item it leaves, and what to
// do next, left out once the lines are rewritten; then how many lines it
// rewrote; and that the rewrite is a one-off, left out where it rewrote
// none.
type OneOffMigrate struct {
	Worksheet string     `json:"worksheet,omitzero"`
	Wrote     bool       `json:"wrote,omitzero"`
	Added     int        `json:"added,omitzero"`
	Moved     int        `json:"moved,omitzero"`
	Left      []LeftItem `json:"left,omitzero"`
	Next      string     `json:"next,omitzero"`
	Rewrote   int        `json:"rewrote,omitzero"`
	Notice    string     `json:"notice,omitzero"`
}

// LeftItem is an item format 9's worksheet leaves to fill in: the line of
// the log it is on, the entry there, what it asks, its table in the
// worksheet, and for evidence, its path, then the question as words; and
// where it was answered with what the rewrite can't take, why.
type LeftItem struct {
	Line     int    `json:"line"`
	Entry    string `json:"entry"`
	Asks     string `json:"asks"`
	Path     string `json:"path,omitzero"`
	Question string `json:"question"`
	Why      string `json:"why,omitzero"`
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
	if r.Leftover {
		reports = append(reports, leftoverReport)
	}
	return MigrateResult{From: r.From, To: r.To, Applied: applied, Reports: reports, Workflow: workflow, OneOff: oneOffResult(r.OneOff)}
}

// oneOffResult maps where format 9's one-off stands into what migrate
// --json shows: nothing where the move didn't reach it.
func oneOffResult(o *migrate.OneOff) *OneOffMigrate {
	if o == nil {
		return nil
	}
	out := &OneOffMigrate{Wrote: o.Wrote, Added: o.Added, Moved: o.Moved, Rewrote: o.Rewrote}
	if o.Waits() {
		out.Worksheet, out.Next = migrate.Worksheet9, worksheetNext
	}
	if o.Waits() || o.Rewrites() {
		out.Notice = oneOffNotice
	}
	for _, i := range o.Left {
		out.Left = append(out.Left, LeftItem{Line: i.Line, Entry: i.Entry, Asks: string(i.Ask), Path: i.Path, Question: i.Question(), Why: o.Why[i]})
	}
	return out
}
