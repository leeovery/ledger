# The plan

## Where we are

- **Stage:** the build. The shape was settled on 11 Dec, and `spec.md` written from it; nothing is built yet.
- **This record** runs on a copy of Fumi's script in `design/` until Ledger can record itself (D19).
- **Next:** build from `spec.md` through the orchestrate skill. The foundations (#1), the reads (#2), the checks (#3), Claude's side (#4) and migrate (#5) are merged. Renumbering took five review rounds and ended bounded: it rewrites only the log and reports the rest (spec, Renumbering).
- Claude's side (init, the hooks, agent) is merged (#4), after two hands-on reviews that ran the whole flow as Claude.
- migrate is merged (#5). All five code slices are in.
- The whole-build review and two dress rehearsals on this record found more, fixed in #6 (12 Dec) after hands-on reviews each round: the git hooks live in git's own hooks folder as one-line calls by full path, Git LFS folded in; `add` refuses bad file references and `check` only reports them; a newer format refused everywhere; pages take patterns, `.ledger/` files and links; the default branch named only where renumber needs it. Three designs were bounded rather than patched: reading other tools' hooks, telling committed lines from added ones, and following links and default branches into every layout.
- The README, through the readme-and-docs skill. Settled, verbatim: the tagline and lead (D33) and the opening paragraph (D34); Lee approved the outline and the docs pages (12 Dec). All 40 docs are written, each reviewed twice and fixed, then reviewed across the set and fixed; every doc passes the measure, with no broken links. They call a docs page a "doc", since "page" is Ledger's term. The README text, the docs index (docs/README.md), the MIT licence and the formula's licence line are written; the screens are recorded with VHS (demo/, `demo/record.sh` remakes them: art/hero.png, an APNG for the iPhone, and three stills). All of it sits merged on local branch `docs` (fa00826, worktree agent-abd065154b429bf5d), not yet pushed. Left: the README fitted to the real art and titles, the logo (round 1 turned down; round 2 in Paper, "Ledger · Logo", page "Round 2 · Directions"), two reviews of the README, then one pull request for Lee's word.
- For the readme-and-docs skill, to put to Lee once the README is done, and agree together (Lee, 12 Dec):
  - never the clipped cadence ("You talk; Claude…") in any README: flowing sentences that lead with the problem, in the owner's framing;
  - a Try it runs as written from a fresh directory, with anything the product's AI would create shown as a commented step;
  - the feature docs share one running example, each carrying on from the model doc or saying it starts fresh;
  - where the product owns a word the docs need (here "page"), the docs' own files take another ("doc");
  - two reviewers split by method: one runs every example and follows every fix as written, one reads cold and tries real lookups;
  - a troubleshooting doc covers every wording the source can print for its symptom, found in the code, not from one run;
  - agents testing in scratch repositories name the path in every call, since the shell returns to the checkout between calls;
  - measure.py could check each link's text against its target doc's title.
  - a logo reaches the bar of the other tools' icons (lit, material, a metaphor), researched first, and is presented on boards with its rationale, sizes and the README header in light and dark;
  - agents keep a scratch folder of their own, since the scratchpad is shared.
  - a tool whose output is for Claude has no human surface: its README carries no hero or screens, only the logo (Lee, 12 Dec: "you should have already known that given the nature of the product");
  - a logo is about what the product does, not the name's literal object, and simple: Lee turned down a book, a ruled page and a wax seal as "picking up on the word 'ledger' and overdoing it".
- mint's config matches `mint setup` (12 Dec): only go.sum kept out of commit messages, the rest out of release notes alone, mint's defaults otherwise, Lee releases. Portal and Switchboard have the same exclusions and the old ./release stub; Lee takes them to a separate session.
- The code is complete, and release is set up through mint and press (#7; `press check` passes, `ledger --version` stamped by press). What's left, in order: the README (waiting on Lee's tagline); the repository public once the README, licence and docs are done; the first release, Lee's to run; `brew install` through kit; then the move of this record, which needs the installed ledger on the PATH, since the hooks keep its full path.
- The real move follows `design/bin/import_record.py`, the rehearsal's throwaway script, rehearsed twice: unset `core.hooksPath` and delete `.githooks/`; run `ledger init --owner Lee` with the installed ledger first on the PATH (the hooks keep its full path); run the script (compact JSON, since the log can't change once committed; B and C questions to Q in log order, old ids kept in `origin.was`; C questions get `"for": "Claude"`; D31's replacement gets a reason, was-wrong); `git mv` the sessions, research and pages into `.ledger/`, with `.ledger/spec.md` in `pages`; delete `design/`; rewrite CLAUDE.md (the map, the paths line, the hooks and script bullets, Recording, which `ledger agent` now covers) and plan.md's "where we are" in the same commit; commit `.claude/settings.json`. D19 ("recorded on Fumi's script until Ledger can record itself") is then done, and needs an entry saying so.
- The README waits on Lee's pick of a tagline (three put to him on 12 Dec, the first recommended: "A design record that Claude Code keeps for you."), with the outline, the docs pages, a logo in Paper and a VHS hero proposed. Whether the public repository keeps this design record, which names Lee's other projects, is parked. Each slice merges once reviewed, at Claude's call.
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
