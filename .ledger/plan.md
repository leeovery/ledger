# The plan

## Where we are

- **Stage:** the build. The shape was settled on 11 Dec, and `spec.md` written from it; nothing is built yet.
- **This record** is kept by Ledger itself in `.ledger/`, moved from Fumi's script on 12 Dec as D19 set out (F15).
- **Next:** build from `spec.md` through the orchestrate skill. The foundations (#1), the reads (#2), the checks (#3), Claude's side (#4) and migrate (#5) are merged. Renumbering took five review rounds and ended bounded: it rewrites only the log and reports the rest (spec, Renumbering).
- Claude's side (init, the hooks, agent) is merged (#4), after two hands-on reviews that ran the whole flow as Claude.
- migrate is merged (#5). All five code slices are in.
- The whole-build review and two dress rehearsals on this record found more, fixed in #6 (12 Dec) after hands-on reviews each round: the git hooks live in git's own hooks folder as one-line calls by full path, Git LFS folded in; `add` refuses bad file references and `check` only reports them; a newer format refused everywhere; pages take patterns, `.ledger/` files and links; the default branch named only where renumber needs it. Three designs were bounded rather than patched: reading other tools' hooks, telling committed lines from added ones, and following links and default branches into every layout.
- The README and docs are merged (#8, 12 Dec): the README leads with the structure Ledger gives Claude (D37, #9), its only art the logo (D35); 40 docs, each reviewed alone and across the set, calling a docs page a "doc" since "page" is Ledger's term. Every lesson of the work went into the readme-and-docs skill.
- The lessons of the docs work are in the readme-and-docs skill, at Lee's word (12 Dec): no screens without a human surface, never the clipped cadence, logos about the product and presented with care, reviewers split by method and across the set, runnable examples and one running example, product-owned words, every wording in troubleshooting, scratch rules for agents, and link titles checked by measure.py.
- mint's config matches `mint setup` (12 Dec): only go.sum kept out of commit messages, the rest out of release notes alone, mint's defaults otherwise, Lee releases. Portal and Switchboard have the same exclusions and the old ./release stub; Lee takes them to a separate session.
- `ledger setup` is merged as the guide alone (#11, 12 Dec, D44): #10, which grew a preview of init and bare-repository support Lee didn't ask for, was reverted whole. Setup is the guide's text in the binary, the not-set-up fix naming it, the README's prompt and a short doc.
- Lee's other calls on 12 Dec: going public with this record as it is (D39); how projects move (D40); Nod takes in nod-ledger (D41); Folio finishes its build on Workflows (D42); encrypting `.ledger/` parked for discussion.
- The code is complete, and release is set up through mint and press (#7; `press check` passes, `ledger --version` stamped by press). What's left, in order: the repository public, now the README, licence and docs are done with this design record as it is (D39); the first release, Lee's to run (press writes the formula into the tap as it publishes); `leeovery/tools/ledger` into kit's studio declarations and Homebrew trust list, and installed through kit; then `brew update && brew upgrade leeovery/tools/ledger` added to `.mint.toml`'s post-release hook, as mint, press and switchboard have it; then the move of this record, which needs the installed ledger on the PATH, since the hooks keep its full path.
- Released 0.1.0 on 12 Dec, installed on the studio through kit, and the release hook upgrades it after each release. This record then moved into `.ledger/` (F15).
- Moving the copies (D40), 12 Dec: the script is `~/Code/ledger-moves/move.py` (private repo `leeovery/ledger-moves`), one project config each; each move is rehearsed in a scratch clone, given Claude's words, reviewed old against new, then merged as a pull request on Lee's word. Done and landed (hooks switched, old `design/` removed): Tempus, Nod, f8x, Fumi and Ferry (ferry #130, after Training run 5's entries were carried across). Tick, agntc, mint and portal, on old Ledger, wait until Ledger knows pieces of work, so their pieces of work map across (D52). After each merge, in the project's main checkout: pull, `git config --unset core.hooksPath`, `ledger init`, delete the leftover `design/`. Ledger gaps found on the way are parked on the board for discussion.
- **The old repository is renamed** to `leeovery/agentic-workflows`, and the projects that install it point at the new name (D2). This repository is `leeovery/ledger` on GitHub, private until it's complete.
- **How building fits beside Ledger** was settled on 12 Dec, in sitrep session sr-xsgxfn: Ledger hands off the signed-off spec (D45), one spec per piece of work, frozen once built (D46), signed off by the owner's word, read or not (D56); building lives outside Ledger, in a build skill above orchestrate, with Tick and the review surface. A piece of work lives in Ledger only as its spec, citing the product's decisions (D54).
- **Next for Ledger:** agree the last of the design (spec and area folders as defaults, renaming plan.md to now.md by migration, this record's spec.md into specs/built/), then put specs (D46), the pages' jobs (D55), sign-off (D56), the citing reads (D57), size limits for Claude (D59), `product.md`'s size (D48), recording every contradicting change (D49) and the audit before a new spec (D50) into `ledger agent`, written as a spec for a piece of work of its own (D46). Then Tick moves onto Ledger before any work goes to its session, and the build skill follows once Ledger's specs exist (D53).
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
4. **Moving projects across,** in order: Tempus, then Ferry and Fumi, then f8x and Nod, then the projects on old Ledger (D20). This record moved first, on 12 Dec, as the first test of the move (D19, F15).
