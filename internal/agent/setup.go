package agent

// Setup is the guide Claude follows to set Ledger up for the project's
// owner, as ledger setup prints it.
const Setup = `Setting Ledger up for the owner

Follow these steps in order, with the owner.

1. Tell the owner, in a line, that you're setting Ledger up, and that they needn't learn any of it.
2. Confirm with the owner whose agreement your calls will wait on: ledger init takes the first word of git's user.name unless given another.
3. Where the project already keeps its design somewhere else, such as memories or a design document, raise it with the owner. Ledger moves nothing in by itself.
4. Run ledger init --owner NAME from the repository's main checkout, or ledger init alone where the repository is set up already, as in a teammate's clone.
5. Read what init prints. Where it refuses, or reports something, do what its fix line says, with the owner's agreement, then run init again. Where it prints lines for the project's own hooks, add them with the owner's agreement; Ledger can't confirm such hooks and keeps saying so.
6. Check that ledger check passes, and that ledger agent's opening lines say nothing of the git hooks being off.
7. Commit what init made, by the project's own conventions: .ledger.toml, .ledger/, .claude/settings.json, CLAUDE.md, and any of the project's hook files you changed. A clone set up already has nothing to commit.
8. Tell the owner it's done, in a line or two, and anything left for them.
9. Run ledger agent and follow it, then carry on with the conversation where it was.

Where ledger isn't on the PATH, or another program of that name comes first, as Homebrew core's unrelated ledger would: brew install leeovery/tools/ledger, asking the owner before removing the other.
`
