package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/project"
	"github.com/leeovery/ledger/internal/record"
	"github.com/leeovery/ledger/internal/settings"
	"github.com/leeovery/ledger/internal/setup"
)

func newInitCommand(deps Deps) *cobra.Command {
	var name string
	cmd := &cobra.Command{
		Use:   "init [--name NAME]",
		Short: "Set the repository up for Ledger",
		Long: "Set up the repository the folder is in, from its main checkout: .ledger.toml, the record's folder .ledger/ " +
			"with an empty log and its pages, the Claude Code hooks in .claude/settings.json, a section of CLAUDE.md, " +
			"or of .claude/CLAUDE.md where that is the project's only one, and Ledger's git hooks. " +
			"Its first person is this machine's, by the id ledger.person in git's config gives, or a new one, named NAME, or the first word of git's user.name; " +
			"it sets ledger.person in the global git config where it holds none, and never changes one set. " +
			"It keeps every file already there, merging into the settings and adding to CLAUDE.md, and prints what it wrote and what it left, and whether git's hooks check the record. " +
			"Ledger's git hooks are three entries in the repository's own git config, hook.ledger-pre-commit, " +
			"hook.ledger-pre-merge-commit and hook.ledger-pre-push, not files in git's hooks folder, so git runs them in every " +
			"worktree, beside any hook manager's. Each calls ledger by the whole path " +
			"init finds it at on the PATH, and init writes an entry again where it isn't as Ledger writes it now, as where that " +
			"path has changed. It writes them after the record's files: where that fails, the record is set up, and running " +
			"init again writes them. It refuses where the git on the PATH runs no config hooks, and writes no entry where the " +
			"ledger first on the PATH isn't this one. Where .ledger.toml is " +
			"there, it says the repository is set up already, and writes only what is missing of Ledger's own, as in a fresh clone: " +
			"the record's folders git dropped as empty, its git hooks' entries that are missing or out of date, its Claude Code hooks " +
			"and its section of CLAUDE.md. There, it leaves Claude Code's settings that won't parse, or a Claude Code file it can't read, " +
			"that isn't a file or that it fails to write, saying why, and writes the rest, git's hooks first. Where git " +
			"holds settings the working tree doesn't, as on a " +
			"branch from before Ledger was set up, it refuses rather than start a second record. Where git ignores .ledger/, " +
			"or would ignore .ledger.toml or a file of the record init writes, it refuses, as no commit would hold it.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			r, err := deps.Initialiser.Init(cmd.Context(), name)
			if err != nil {
				return err
			}
			return writeInit(deps.Out, r)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "the name of whoever is setting the project up; the first word of git's user.name if not given")
	return cmd
}

// writeInit prints each file and git config entry init wrote or left, a
// line each, then what githooks says of git's hooks: that they're on, or
// why not and what to do.
func writeInit(w io.Writer, r setup.Report) error {
	out := &lines{w: w}
	if r.AlreadySetUp {
		out.say("already set up: %s is at the repository's root, so init writes only what is missing of Ledger's own: "+
			"its git hooks' entries in git's config where missing or out of date, its Claude Code hooks, its section of CLAUDE.md and the record's folders git dropped as empty", settings.File)
	} else {
		out.say("set up Ledger, its first person %s, as %s", r.Person.Name, r.Person.ID)
	}
	if r.Seated {
		out.say("%s", seated(r.Person.ID))
	}
	for _, s := range r.Steps {
		out.say("%s", stepText(s))
	}
	for _, line := range r.Hooks.InitLines() {
		out.say("%s", line)
	}
	if !r.AlreadySetUp {
		out.say("next: ledger agent prints how to keep the record")
	}
	return out.err
}

// seated is what a command says where it set the machine's person in the
// global git config.
func seated(id record.Person) string {
	return fmt.Sprintf("set %s = %s in the global git config: every project knows this machine's person by it", project.PersonSetting, id)
}

// stepText words what init did with a file or an entry.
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
	case setup.ActionWritten:
		return "wrote"
	case setup.ActionUnknown:
	}
	return fmt.Sprintf("action %d on", a)
}
