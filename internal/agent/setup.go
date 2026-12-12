package agent

import "github.com/leeovery/ledger/internal/setup"

// Setup is the guide Claude follows to set Ledger up for the owner: the
// steps, then what can go wrong, each case with what Claude sees and the
// fix. ledger setup prints it after what it sees of the folder, which the
// steps call "above".
const Setup = `## The steps
Where the repository is set up already, as in a teammate's clone, only steps 4, 5, 6, 8 and 9 apply, step 8 is a line, and everything happens here, a linked worktree included.
Where it isn't set up and this is a linked worktree, steps 4 to 7 happen in the main checkout, at the path above. Once this branch is up to date with the default branch, do steps 6 and 9 again here.
A bare repository has no main checkout: there, steps 4 to 7 happen in the linked worktree on the default branch.

1. Tell the owner, in a line, that you're setting Ledger up, and that they needn't learn any of it.
2. Confirm with the owner whose agreement your calls will wait on: the owner init would take, above, or another name. Where git gives no owner, ask for their name. Ask in the conversation, or with a question tool if you have one.
3. If the project already keeps its design somewhere else, such as memories or a design document, raise it with the owner. Ledger starts empty and moves nothing in by itself. Leave it as it is unless the owner says otherwise.
4. Run ` + "`ledger init --owner " + setup.OwnerToAsk + "`" + ` from the main checkout, ` + setup.OwnerToAsk + ` being the name the owner confirmed. Where the repository is set up already, run ` + "`ledger init`" + ` alone. Where the repository isn't set up and the checkout init runs in isn't on the default branch, or git names no default branch, as above says, ask the owner first: setting up there puts the record on that branch, and it reaches the default branch only when the branch merges. In a linked worktree's main checkout, also look at ` + "`git status`" + ` there, and ask before going on if the owner has work under way.
5. Read what init prints: each file it wrote or left, and whether git's hooks check the record. If init refuses, or the hooks don't check the record, find the case below and put it right with the owner.
6. Check that ` + "`ledger check`" + ` passes, and that the opening lines of ` + "`ledger agent`" + ` say nothing of the git hooks being off or unconfirmed. Where the project's hooks are its own, Ledger can't confirm them, and keeps saying so by design. Check instead that each of the project's hooks runs its line first, that a failure of the line stops the hook, and that each hook file is executable. Say so in step 8.
7. Commit what init made, by the project's own conventions for commits: .ledger.toml, .ledger/, .claude/settings.json and CLAUDE.md, and any of the project's own hook files you changed. Git's hooks live in git's own folder and are never committed. Each clone gets them when its own ` + "`ledger setup`" + ` has Claude run ` + "`ledger init`" + `. A repository set up already has nothing to commit.
8. Tell the owner it's done, in a line or two: what's set up, and anything left for them to do. Where the project's hooks are its own, say that Ledger can't confirm them and will keep saying so. Where init advised protecting the default branch against force pushes on the remote, pass that on.
9. Run ` + "`ledger agent`" + ` and follow it, since this session may not read the section init added to CLAUDE.md again. Then carry on with the conversation where it was. Ledger stays out of the talk itself.

## What can go wrong
Each case says what you see, then the fix.
- No git repository: setup and init say the folder is in no git repository. Ask the owner whether to make one here. If they agree, run ` + "`git init`" + `, then ` + "`ledger setup`" + ` again.
- Inside a git folder or a bare repository: setup says there's no working tree. Run ` + "`ledger setup`" + ` from the repository's working tree.
- A linked worktree: setup names the main checkout, or says it can't find it. Follow the steps as they say for a linked worktree, and ask the owner where the main checkout is if setup couldn't find it.
- Ledger not on the PATH: init says ledger isn't on the PATH. Install it with ` + "`brew install leeovery/tools/ledger`" + `, then run ` + "`ledger setup`" + ` again.
- Another program called ledger first on the PATH, as Homebrew core's unrelated ledger would be: init says the ledger first on the PATH isn't this one, and ` + "`ledger setup`" + ` run by name may reach the other program, which prints its own error. Homebrew won't install both. With the owner's agreement, run ` + "`brew uninstall ledger`" + `, which removes Homebrew core's, then ` + "`brew install leeovery/tools/ledger`" + `. Or run ` + "`go install github.com/leeovery/ledger/cmd/ledger@latest`" + ` with Go's bin folder first on the PATH. Then run ` + "`ledger setup`" + ` again.
- A branch from before Ledger was set up: setup says which branch is set up and that this branch isn't. Do as init's fix says: bring this branch up to date with the branch setup names, or, on the default branch, merge that branch once it's ready. Then run ` + "`ledger setup`" + ` again.
- core.hooksPath set, or another hook of one of Ledger's names already there, as husky or lefthook leave: init leaves each such hook as it is, writing none of Ledger's in its place, and prints the line each must run. With the owner's agreement, add those lines to the project's own hooks, then check again as step 6 says.
- A .ledger/ that isn't Ledger's: init stops, saying .ledger/ is already there with no .ledger.toml beside it. Ask the owner what to do with it, and move nothing yourself.
- Git LFS: init has Ledger's pre-push run Git LFS's. If the project takes Git LFS up later, run ` + "`ledger init`" + ` again.
- Git's hooks off, as ` + "`ledger agent`" + ` reports them: follow what it says.
- Git's hooks unconfirmed, where they're the project's own: Ledger keeps saying so by design. Check them as step 6 says.
- A record at a newer format than this Ledger knows: setup says so first, and ` + "`ledger check`" + ` and ` + "`ledger agent`" + ` say to upgrade Ledger. Run ` + "`brew upgrade leeovery/tools/ledger`" + `, then ` + "`ledger setup`" + ` again.
- Any other refusal: do what its fix line says, with the owner's agreement, but run ` + "`ledger setup`" + ` again where it says to run ` + "`ledger init`" + `.
`
