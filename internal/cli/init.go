package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/githooks"
	"github.com/leeovery/ledger/internal/settings"
	"github.com/leeovery/ledger/internal/setup"
)

func newInitCommand(deps Deps) *cobra.Command {
	var owner string
	cmd := &cobra.Command{
		Use:   "init [--owner NAME]",
		Short: "Set the repository up for Ledger",
		Long: "Set up the repository the folder is in, from its main checkout: .ledger.toml, the record's folder .ledger/ " +
			"with an empty log and its pages, the git hooks in .githooks/ and core.hooksPath, the Claude Code hooks in " +
			".claude/settings.json, and a section of CLAUDE.md. It keeps every file already there, merging into the settings " +
			"and adding to CLAUDE.md, and prints what it wrote and what it left. Where .ledger.toml is there, it says the " +
			"repository is set up already, and writes nothing.",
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
// became of core.hooksPath. A repository already set up gets only the
// second.
func writeInit(w io.Writer, r setup.Report) error {
	out := &lines{w: w}
	if r.AlreadySetUp {
		out.say("already set up: %s is at the repository's root, so init wrote no file", settings.File)
		writeHooksPath(out, r)
		return out.err
	}
	out.say("set up Ledger, owned by %s", r.Owner)
	for _, s := range r.Steps {
		out.say("%s", stepText(s))
	}
	writeHooksPath(out, r)
	out.say("next: ledger agent prints how to keep the record")
	return out.err
}

// hooksToCall says what the hooks in dir, which Ledger leaves running in
// place of its own, should run, as its own in .githooks/ do.
func hooksToCall(dir string) string {
	return fmt.Sprintf("call ledger check from the hooks in %s/ as Ledger's own in %s/ do: ledger check --staged from "+
		"pre-commit and pre-merge-commit, and ledger check --commit on each pushed tip from pre-push", strings.TrimSuffix(dir, "/"), githooks.Dir)
}

// writeHooksPath says what became of core.hooksPath.
func writeHooksPath(out *lines, r setup.Report) {
	switch r.HooksPath {
	case setup.HooksPathSet:
		out.say("set core.hooksPath to %s", githooks.Dir)
	case setup.HooksPathKept:
		out.say("core.hooksPath is %s already", githooks.Dir)
	case setup.HooksPathElsewhere:
		out.say("report: core.hooksPath is %s, not %s, so Ledger's git hooks don't run; init left it, and it should stay: %s",
			r.HooksPathWas, githooks.Dir, hooksToCall(r.HooksPathWas))
	case setup.HooksPathLeftUnset:
		out.say("report: core.hooksPath is unset, and %s/ holds %s, which setting it would stop, so init left it: %s",
			r.GitHooksDir, strings.Join(r.GitHooks, ", "), hooksToCall(r.GitHooksDir))
	case setup.HooksPathUnknown:
	}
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
	case setup.ActionUnknown:
	}
	return fmt.Sprintf("action %d on", a)
}
