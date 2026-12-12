# The plan

## Where we are

- **Stage:** the build. The shape was settled on 11 Dec, and `spec.md` written from it; nothing is built yet.
- **This record** runs on a copy of Fumi's script in `design/` until Ledger can record itself (D19).
- **Next:** build from `spec.md` through the orchestrate skill. The foundations (#1), the reads (#2), the checks (#3), Claude's side (#4) and migrate (#5) are merged. Renumbering took five review rounds and ended bounded: it rewrites only the log and reports the rest (spec, Renumbering).
- Claude's side (init, the hooks, agent) is merged (#4), after two hands-on reviews that ran the whole flow as Claude.
- migrate is merged (#5). All five code slices are in.
- The whole-build review and two dress rehearsals on this record found more, fixed in #6 (12 Dec) after hands-on reviews each round: the git hooks live in git's own hooks folder as one-line calls by full path, Git LFS folded in; `add` refuses bad file references and `check` only reports them; a newer format refused everywhere; pages take patterns, `.ledger/` files and links; the default branch named only where renumber needs it. Three designs were bounded rather than patched: reading other tools' hooks, telling committed lines from added ones, and following links and default branches into every layout.
- The README and docs are merged (#8, 12 Dec): the README leads with the structure Ledger gives Claude (D37, #9), its only art the logo (D35); 40 docs, each reviewed alone and across the set, calling a docs page a "doc" since "page" is Ledger's term. Every lesson of the work went into the readme-and-docs skill.
- The lessons of the docs work are in the readme-and-docs skill, at Lee's word (12 Dec): no screens without a human surface, never the clipped cadence, logos about the product and presented with care, reviewers split by method and across the set, runnable examples and one running example, product-owned words, every wording in troubleshooting, scratch rules for agents, and link titles checked by measure.py.
- mint's config matches `mint setup` (12 Dec): only go.sum kept out of commit messages, the rest out of release notes alone, mint's defaults otherwise, Lee releases. Portal and Switchboard have the same exclusions and the old ./release stub; Lee takes them to a separate session.
- `ledger setup` (D38, 12 Dec): built on branch `worktree-agent-a7a1eecf1503fc4ba` (worktree `.claude/worktrees/agent-a7a1eecf1503fc4ba`), through five review rounds, each hands-on and by reading. On the way the default branch got one rule for every command (spec, settings paragraph): the remote's HEAD; a bare repository's HEAD where its branch holds a commit; with nothing committed, HEAD's branch; main, else master; else none, with pre-push still holding the remote's main or master in narrow clones. Round six (b930c67) is under review. The docs are on branch `worktree-agent-a6e0b9da393f78168` (ae8255b), written and reviewed twice, and need a last pass against the code's final wording (each round's builder report lists changed printed text: bare refusals, default-branch reasons, settings faults, hook advice with `|| exit 1`). Then: merge the docs branch onto the code branch, the full suite, one pull request, merge, clean up.
- Lee's other calls on 12 Dec: going public with this record as it is (D39); how projects move (D40); Nod takes in nod-ledger (D41); Folio finishes its build on Workflows (D42); how building fits beside Ledger is open (B4) and parked for a talk after setup lands; encrypting `.ledger/` parked for discussion.
- The code is complete, and release is set up through mint and press (#7; `press check` passes, `ledger --version` stamped by press). What's left, in order: the repository public, now the README, licence and docs are done with this design record as it is (D39); the first release, Lee's to run (press writes the formula into the tap as it publishes); `leeovery/tools/ledger` into kit's studio declarations and Homebrew trust list, and installed through kit; then `brew update && brew upgrade leeovery/tools/ledger` added to `.mint.toml`'s post-release hook, as mint, press and switchboard have it; then the move of this record, which needs the installed ledger on the PATH, since the hooks keep its full path.
- The real move follows `design/bin/import_record.py`, the rehearsal's throwaway script, rehearsed twice: unset `core.hooksPath` and delete `.githooks/`; run `ledger init --owner Lee` with the installed ledger first on the PATH (the hooks keep its full path); run the script (compact JSON, since the log can't change once committed; B and C questions to Q in log order, old ids kept in `origin.was`; C questions get `"for": "Claude"`; D31's replacement gets a reason, was-wrong); `git mv` the sessions, research and pages into `.ledger/`, with `.ledger/spec.md` in `pages`; delete `design/`; rewrite CLAUDE.md (the map, the paths line, the hooks and script bullets, Recording, which `ledger agent` now covers) and plan.md's "where we are" in the same commit; commit `.claude/settings.json`. D19 ("recorded on Fumi's script until Ledger can record itself") is then done, and needs an entry saying so.
- **The old repository is renamed** to `leeovery/agentic-workflows`, and the projects that install it point at the new name (D2). This repository is `leeovery/ledger` on GitHub, private until it's complete.
- **The sitrep board's session for this work** is sr-a57ryt.

## The build's slices

Each slice is a pull request, stacked on the first; agents work in worktrees of their own, and Claude orchestrates from main.

1. **Foundations:** the module and its gates, `run` and the command tree, `.ledger.toml`, the kinds table and entry types, replay with every rule in `spec.md`'s Entries section, markdown headings and slugs, the log store with its lock, `add` and `show`.
2. **Reads:** `overview`, `area`, `list`, `affected`, `search`, and `--json` throughout.
3. **Checks:** the git runner, append-only against HEAD and the default branch, `--staged` and `--commit`, pages and their marks, frozen files, headings, the reports, `check`, `renumber`, and `refs`, which shares the pages' id scanner. Built beside the reads, each in its own worktree.
4. **Claude's surface:** `init`, `hook session-start`, `hook guard`, `agent` with the practice, `agent close`.
5. **Formats over time:** `migrate` and the format guard.

6. **The README,** written through the readme-and-docs skill once the commands are built, with the positioning Lee picks. The repository stays private until it and the licence are done.

Releasing comes after, with mint, and moving Ledger's own record into `.ledger/` is the first use.

## The stages

1. **Shaping:** what Ledger is and isn't. Started 11 Dec.
2. **The spec,** written by Claude for itself; Lee asked for no review.
3. **The build,** orchestrated.
4. **Moving projects across,** in order: Tempus, then Ferry and Fumi, then f8x and Nod, then the projects on old Ledger (D20). This record moves into `.ledger/` first, as the first test of the move (D19).
