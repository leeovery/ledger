package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/agent"
)

// guidanceChanged tells Claude, in a conversation yet to read the guidance
// this Ledger holds, to read it. A subagent has its conversation's id, so
// the line itself says whose it is to act on.
const guidanceChanged = "This conversation hasn't read Ledger's guidance as it now stands: run `ledger agent` and read all it prints, " +
	"then again any of its topics you had read. It replaces what you read before. If you're a subagent, don't: say in your report that the conversation that sent you needs to."

// tellOfGuidance says on deps.LastErr, once ran has run and ended with err,
// that the conversation is to read the guidance, where it is due. It says
// nothing of a run that parsed no command, as help and the version do, or
// was a usage error, nor with --json, nor where ledger agent would print
// no practice, so couldn't mark it read.
func tellOfGuidance(ctx context.Context, deps Deps, ran *cobra.Command, err error) {
	if ran == nil || jsonFlag(ran) || leavesGuidance(ran) {
		return
	}
	if _, usage := errors.AsType[usageError](err); usage {
		return
	}
	text := agent.Guidance()
	if !deps.Conversation.Due(text) {
		return
	}
	if s, _ := openSubject(ctx, deps); !s.practice {
		return
	}
	if err := deps.Conversation.MarkTold(text); err != nil {
		return // nor could reading it be marked, so the line would never stop
	}
	_, _ = fmt.Fprintln(deps.LastErr, guidanceChanged) // a failed notice leaves what the command did unharmed
}

// leavesGuidance reports whether cmd never tells of the guidance: it
// prints it or sends Claude to it, git or Claude Code reads what it says,
// or it is help.
func leavesGuidance(cmd *cobra.Command) bool {
	for ; cmd.HasParent(); cmd = cmd.Parent() {
		switch cmd.CommandPath() {
		case "ledger agent", "ledger setup", "ledger init", "ledger migrate",
			"ledger hook session-start", "ledger hook guard", "ledger filter", "ledger help":
			return true
		}
	}
	return false
}
