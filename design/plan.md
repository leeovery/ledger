# The plan

## Where we are

- **Stage:** the build. The shape was settled on 11 Dec, and `spec.md` written from it; nothing is built yet.
- **This record** runs on a copy of Fumi's script in `design/` until Ledger can record itself (D19).
- **Next:** build from `spec.md` through the orchestrate skill. The foundations (#1), the reads (#2) and the checks (#3) are merged. Claude's side (init, the hooks, agent) is built and reviewed, and being moved onto main. Renumbering took five review rounds and ended bounded: it rewrites only the log and reports the rest (spec, Renumbering). Each slice merges once reviewed, at Claude's call.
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
