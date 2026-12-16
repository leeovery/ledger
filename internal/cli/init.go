package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/settings"
	"github.com/leeovery/ledger/internal/setup"
)

func newInitCommand(deps Deps) *cobra.Command {
	var owner string
	cmd := &cobra.Command{
		Use:   "init [--owner NAME]",
		Short: "Set the repository up for Ledger",
		Long: "Set up the repository the folder is in, from its main checkout: .ledger.toml, the record's folder .ledger/ " +
			"with an empty log and its pages, Ledger's git hooks in git's own hooks folder, the Claude Code hooks in " +
			".claude/settings.json, and a section of CLAUDE.md, or of .claude/CLAUDE.md where that is the project's only one. " +
			"It keeps every file already there, merging into the settings and adding to CLAUDE.md, and prints what it wrote and what it left, and whether git's hooks check the record. " +
			"Each git hook calls ledger by the whole path init finds it at on the PATH, and init writes Ledger's hooks again " +
			"where that path has changed. It puts Ledger's pre-push in place of Git LFS's own, running it once Ledger's check " +
			"passes, and writes Ledger's pre-push again to run Git LFS's where the repository has come to use it. It writes no git hook where core.hooksPath names a folder other than git's own hooks folder, or where another of that name is there already: a " +
			"project whose hooks are its own is told what they must run. It never sets core.hooksPath. Where .ledger.toml is " +
			"there, it says the repository is set up already, and writes only what is missing of Ledger's own, as in a fresh clone: " +
			"its git hooks that are missing or out of date, its Claude Code hooks, its section of CLAUDE.md and the record's folders " +
			"git dropped as empty. There, it leaves Claude Code's settings that won't parse, or a Claude Code file it can't read, " +
			"that isn't a file or that it fails to write, saying why, and writes the rest, git's hooks first. Where git " +
			"holds settings the working tree doesn't, as on a " +
			"branch from before Ledger was set up, it refuses rather than start a second record. Where git ignores .ledger/, " +
			"or would ignore .ledger.toml or a file of the record init writes, it refuses, as no commit would hold it. It writes no hook where the " +
			"ledger first on the PATH isn't this one.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			r, err := deps.Initialiser.Init(cmd.Context(), owner)
			if err != nil {
				return err
			}
			return writeInit(deps.Out, r)
		},
	}
	cmd.Flags().StringVar(&owner, "owner", "", "whose agreement Claude's calls wait on; the first word of git's user.name if not given")
	return cmd
}

// writeInit prints each file init wrote or left, a line each, then what
// githooks says of git's hooks: why init wrote none, where it wrote none,
// and that they're on, or why not and what to do.
func writeInit(w io.Writer, r setup.Report) error {
	out := &lines{w: w}
	if r.AlreadySetUp {
		out.say("already set up: %s is at the repository's root, so init writes only what is missing of Ledger's own: "+
			"its git hooks where missing or out of date, its Claude Code hooks, its section of CLAUDE.md and the record's folders git dropped as empty", settings.File)
	} else {
		out.say("set up Ledger, owned by %s", r.Owner)
	}
	for _, s := range r.Steps {
		out.say("%s", stepText(s))
	}
	for _, line := range r.Hooks.InitLines(r.Binary) {
		out.say("%s", line)
	}
	if !r.AlreadySetUp {
		out.say("next: ledger agent prints how to keep the record")
	}
	return out.err
}

// stepText words what init did with a file.
func stepText(s setup.Step) string {
	text := actionWord(s.Action) + " " + s.Path
	if s.Detail != "" {
		text += ": " + s.Detail
	}
	return text
}

func actionWord(a setup.Action) string {
	switch a {
	case setup.ActionCreated:
		return "created"
	case setup.ActionMerged:
		return "merged into"
	case setup.ActionAppended:
		return "appended to"
	case setup.ActionSkipped:
		return "skipped"
	case setup.ActionReplaced:
		return "replaced"
	case setup.ActionRewritten:
		return "rewrote"
	case setup.ActionUnknown:
	}
	return fmt.Sprintf("action %d on", a)
}
