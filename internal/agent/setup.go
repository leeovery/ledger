package agent

// Setup is the guide Claude follows to set a project up with Ledger, as
// ledger setup prints it.
const Setup = `Setting up Ledger

The person you're working with has asked you to set this project up with Ledger. Ledger keeps the project's design record: the decisions, questions, findings and experiments you settle together as you talk. Do the setting up for them. They don't need to learn Ledger's commands.

1. Work in the repository's main checkout, not a linked worktree. Ledger is set up once per repository, from there.
2. If the repository already has a .ledger.toml, someone has set it up before, and its people are listed: skip step 3. If you aren't one of them, the summary ledger agent prints in step 10 says how to join.
3. Ask who is setting the project up: the name they go by, which the record shows beside what they decide. Suggest the first word of git's user.name, and take whatever name they give. The project has no owner: everyone who joins it later is their equal.
4. Run ledger init --name NAME, or ledger init alone if .ledger.toml was already there. It creates .ledger.toml, the .ledger/ folder, with NAME as the project's first person in .ledger/people.toml, Ledger's section in CLAUDE.md, or in .claude/CLAUDE.md if that is the project's only one, and its Claude Code hooks in .claude/settings.json, and writes its git hooks as entries in the repository's git config. It also gives this machine NAME's id, as ledger.person in the global git config, if that holds none. If .ledger.toml was already there, it adds only what is missing of Ledger's own, and joins no one.
5. If init stops, it prints what's wrong and a fix: line. Do what the fix says, asking first if it changes their files or git settings, then run init again.
6. If the product is already under way, write .ledger/product.md below its heading: what the product is, in a sentence or two, then its areas, a line each, pointing to the existing docs that cover that area, such as a design document or a docs folder. Cite no ids. Ledger doesn't import those docs, and nothing is backdated: the docs stay where they are until work first reaches their area. Then a doc the code was built from moves into the record's built specs, and the rest stay. Skip this step if .ledger.toml was there before, or if nothing is built or written yet.
7. Run ledger check. It should pass.
8. Commit what init created or changed, and product.md, following the project's commit conventions: .ledger.toml, .ledger/, .claude/settings.json, and the CLAUDE.md init added to. If .ledger.toml was there before, commit only the files init says it created, merged into or appended to, if any.
9. Tell them it's done, in a sentence or two, with anything they still need to do. If the product is already under way, tell them its existing docs stay where they are until work first reaches their area: then a doc the code was built from moves into the record's built specs, and the rest stay. Tell them too that they can ask you, at any time, to tidy those docs in one pass instead.
10. Run ledger agent. It prints how to keep the record from now on. Follow it, then carry on with what you were doing.
`
