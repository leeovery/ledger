package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/leeovery/ledger/internal/agent"
)

// guidanceChanged tells Claude, in a conversation yet to read the guidance
// this Ledger holds, to read it. A subagent has its conversation's id, so
// the line itself says whose it is to act on.
const guidanceChanged = "This conversation hasn't read Ledger's guidance as it now stands: run `ledger agent` and read all it prints, " +
	"then again any of its topics you had read. It replaces what you read before. A subagent leaves this to the conversation that sent it."

// tellOfGuidance says on deps.Err, once ran has run and ended with err,
// that the conversation is behind the guidance, where it is. It says
// nothing of a run that parsed no command, as help and the version do, or
// was a usage error, nor with --json.
func tellOfGuidance(deps Deps, ran *cobra.Command, err error) {
	if ran == nil || jsonFlag(ran) || leavesGuidance(ran) {
		return
	}
	if _, usage := errors.AsType[usageError](err); usage {
		return
	}
	if deps.Conversation.Behind(agent.Guidance()) {
		_, _ = fmt.Fprintln(deps.Err, guidanceChanged) // a failed notice leaves what the command did unharmed
	}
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
