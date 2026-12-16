package agent

// Setup is the guide Claude follows to set a project up with Ledger, as
// ledger setup prints it.
const Setup = `Setting up Ledger

The person you're working with has asked you to set this project up with Ledger. Ledger keeps the project's design record: the decisions, questions, findings and experiments you settle together as you talk. Do the setting up for them. They don't need to learn Ledger's commands.

1. Work in the repository's main checkout, not a linked worktree. Ledger is set up once per repository, from there.
2. If the repository already has a .ledger.toml, someone has set it up before and its owner is recorded: skip step 3.
3. Ask who the owner is: the person whose agreement your decisions wait on, usually the person you're talking to. Suggest the first word of git's user.name, and take whatever name they give.
4. Run ledger init --owner NAME, or ledger init alone if .ledger.toml was already there. It creates .ledger.toml, the .ledger/ folder, Ledger's section in CLAUDE.md, or in .claude/CLAUDE.md if that is the project's only one, and its Claude Code hooks in .claude/settings.json, and puts its git hooks in .git/hooks. If .ledger.toml was already there, it adds only what is missing of Ledger's own.
5. If init stops, it prints what's wrong and a fix: line. Do what the fix says, asking first if it changes their files or git settings, then run init again.
6. If init prints lines to add to the project's own git hooks, such as husky's, add them with their agreement. Ledger can't confirm those hooks itself, so it keeps saying so.
7. If the product is already under way, write .ledger/product.md below its heading: what the product is, in a sentence or two, then its areas, a line each, pointing to the existing docs that cover that area, such as a design document or a docs folder. Cite no ids. Ledger doesn't import those docs, and nothing is backdated: the docs stay where they are until work first reaches their area. Then a doc the code was built from moves into the record's built specs, and the rest stay. Skip this step if .ledger.toml was there before, or if nothing is built or written yet.
8. Run ledger check. It should pass.
9. Commit what init created or changed, and product.md, following the project's commit conventions: .ledger.toml, .ledger/, .claude/settings.json, the CLAUDE.md init added to, and any hook files you edited. If .ledger.toml was there before, commit only the files init says it created, merged into or appended to outside .git/, if any.
10. Tell them it's done, in a sentence or two, with anything they still need to do. If the project already keeps design docs, tell them those stay where they are until work first reaches their area. Then a doc the code was built from moves into the record's built specs, and the rest stay.
11. Run ledger agent. It prints how to keep the record from now on. Follow it, then carry on with what you were doing.
`
