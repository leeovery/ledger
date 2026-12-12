package cli

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/agent"
	"github.com/leeovery/ledger/internal/settings"
	"github.com/leeovery/ledger/internal/setup"
)

func newSetupCommand(deps Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "setup",
		Short: "Print the guide Claude follows to set Ledger up for the owner, changing nothing",
		Long: "Print what Ledger sees from the folder: whether it is in a git repository's working tree; the main checkout, " +
			"or a linked worktree and where the main checkout is; the branch, and whether it is the default branch; whether " +
			"the repository is set up already, as in a teammate's fresh clone, and whose the record is; a record at a format " +
			"newer than this Ledger knows; the owner init would take from git, or that Claude must ask; the ledger first on " +
			"the PATH; and what ledger init would print here, found by init's own code without writing, or why init would " +
			"refuse, and what to do. Then the steps Claude follows to set Ledger up for the owner, and what can go wrong, " +
			"each case with what Claude sees and the fix. It changes nothing, and runs in any folder, set up or not, at any " +
			"format.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := deps.Initialiser.Survey(cmd.Context())
			if err != nil {
				return err
			}
			return writeSetup(&lines{w: deps.Out}, s)
		},
	}
}

// writeSetup prints the guide to setting Ledger up: what setup sees of the
// folder, what init would print here, then the steps and what can go wrong.
func writeSetup(out *lines, s setup.Survey) error {
	out.say("# Setting Ledger up")
	out.say("")
	out.say("## What Ledger sees here")
	for _, line := range seen(s) {
		out.say("- %s", line)
	}
	out.say("")
	if s.Refusal != nil {
		out.say("%s, run here, would refuse, printing:", initCommand(s))
		writeFenced(out, func(b *strings.Builder) { showText(b, s.Refusal) })
	} else {
		out.say("%s, run here, would print:", initCommand(s))
		writeFenced(out, func(b *strings.Builder) { _ = writeInit(b, s.Init) }) // a Builder never fails a write
	}
	out.say("")
	out.say("%s", strings.TrimSuffix(agent.Setup, "\n"))
	return out.err
}

// initCommand is the ledger init setup previews: given the owner to ask,
// where git gives none init can take and the repository is still to be set
// up.
func initCommand(s setup.Survey) string {
	if s.AsksOwner && s.NotSetUp() {
		return "ledger init --owner " + setup.OwnerToAsk
	}
	return "ledger init"
}

// seen words what setup sees of the folder, a line each. Outside a working
// tree, init's refusal says where the folder is.
func seen(s setup.Survey) []string {
	switch s.Location {
	case setup.LocationNoRepository, setup.LocationGitFolder:
		return []string{messageOf(s.Refusal), ledgerLine(s)}
	case setup.LocationWorkingTree, setup.LocationUnknown:
	}
	var found []string
	if s.Newer != nil {
		found = append(found, "upgrade Ledger before anything else, as the case below says: "+messageOf(s.Newer))
	}
	found = append(found, checkoutLine(s), "on "+onBranch(s.Branch, s.DefaultBranch))
	if s.Linked && !s.Main.Bare && s.NotSetUp() {
		found = append(found, "the main checkout, where init runs, is on "+onBranch(s.Main.Branch, s.DefaultBranch))
	}
	found = append(found, setUpLine(s))
	if s.NotSetUp() {
		found = append(found, ownerLine(s))
	}
	return append(found, ledgerLine(s))
}

// ledgerLine says which ledger is first on the PATH, and whether it is
// this one.
func ledgerLine(s setup.Survey) string {
	switch {
	case s.OnPath == "":
		return "the ledger first on the PATH: none"
	case s.Callable:
		return "the ledger first on the PATH: " + s.OnPath + ", this one"
	}
	return "the ledger first on the PATH: " + s.OnPath + ", not this one"
}

// checkoutLine says which checkout of the repository the folder is in, and
// where its main checkout is; and, where the repository is still to be set
// up, where init runs.
func checkoutLine(s setup.Survey) string {
	worktree := "a linked worktree, at " + s.Root
	switch {
	case !s.Linked:
		return "a git repository's main checkout, at " + s.Root
	case s.Main.Bare && s.NotSetUp():
		return worktree + ", " + setup.BareWorktree + "; init runs in " + s.WhereInitRuns()
	case s.Main.Bare:
		return worktree + ", " + setup.BareWorktree
	case s.Main.Path == "" && s.NotSetUp():
		return worktree + "; git names a git folder where the main checkout should be, and no core.worktree says where it is, " +
			"so ask the owner where the main checkout is"
	case s.Main.Path == "":
		return worktree + "; git names a git folder where the main checkout should be, and no core.worktree says where it is"
	}
	return worktree + "; the repository's main checkout is at " + s.Main.Path
}

// onBranch words being on branch, "" where HEAD names a commit alone, and
// whether it is the default branch, def, "" where git names none.
func onBranch(branch, def string) string {
	switch {
	case branch == "" && def == "":
		return "no branch: HEAD names a commit alone, and git names no default branch"
	case branch == "":
		return "no branch: HEAD names a commit alone, and the default branch is " + def
	case def == "":
		return branch + ", and git names no default branch"
	case branch == def:
		return branch + ", the default branch"
	}
	return branch + ", not the default branch, " + def
}

// setUpLine says whether the repository is set up for Ledger already.
func setUpLine(s setup.Survey) string {
	const clone = settings.File + " is at its root, as in a teammate's fresh clone, so init writes only Ledger's git hooks and the record's empty folders"
	switch {
	case s.Unreadable != nil:
		return settings.File + " is at its root, but can't be read, so mend it before anything else: " + messageOf(s.Unreadable)
	case s.SetUp && s.Owner != "":
		return "set up already, owned by " + s.Owner + ": " + clone
	case s.SetUp:
		return "set up already: " + clone
	case s.SetUpOn != "":
		return s.SetUpOn + " is set up for Ledger, and this branch isn't, being from before Ledger was set up"
	case s.SetUpInGit():
		return "set up in git, but " + settings.File + " isn't in this working tree"
	}
	return "not set up: there's no " + settings.File + " file at its root"
}

// ownerLine says whose agreement init would take Claude's calls to wait
// on, or that git gives no one init can take, and why, so Claude must ask.
func ownerLine(s setup.Survey) string {
	if s.AsksOwner {
		return "no owner init can take from git, so ask the owner for their name, as step 2 says; ledger init alone would refuse: " +
			messageOf(s.NoOwner)
	}
	return "the owner init would take: " + s.GitOwner + ", the first word of git's user.name; confirm it, as step 2 says"
}

// writeFenced says, in a fence of its own, what write prints.
func writeFenced(out *lines, write func(b *strings.Builder)) {
	var b strings.Builder
	write(&b)
	out.say("```text")
	out.say("%s", strings.TrimSuffix(b.String(), "\n"))
	out.say("```")
}
