# Several people on one project

What goes wrong when more than one person, or one person on two machines, keeps a project's record with Ledger, and how other tools solved the same problem. Written on 15 Dec 2026 for Q12. Two research agents did the work:
- One acted out the clashes against Ledger 0.4.1, with a bare remote, three clones and the real binary.
- One surveyed the prior art from changelogs, docs, issues and source.

Claude re-ran the worst finding, the merge that leaves main stuck, and saw the same result.

Each claim says how it's known: tested, read in code (with the file), or read in a project's own docs, changelog or issues. A claim seen only in a search summary says so.

## What breaks the record today

1. **A merge that skips Ledger's hooks leaves main stuck** (tested twice). Two branches that each added a D1, merged by a clone without hooks, as GitHub's merge button does, put two D1s on main. Then:
   - `ledger agent`, `add` and `show` all refuse, since the record doesn't replay.
   - `ledger renumber` refuses too, since it reads what origin/main holds.
   - Mending the line by hand is refused by the check and the guard.

   The only way out is editing the log by hand and committing with `--no-verify`. No CI check ships with Ledger.
2. **Renumber misses mentions not yet committed** (tested). After a pull with autostash, it moved the branch's D4 to D5 and asked about neither line citing it. product.md then cited the other person's D4, and the check passed (`internal/renumber/renumber.go`).
3. **Its questions vanish once the renumbering is committed** (tested). A mention left unfixed then cites the wrong entry for good.
4. **Built specs and research are never asked about, and can't be fixed** (tested). A spec moved to `specs/built/` on the branch kept citing the old id, and the fix is refused as a change to a frozen file.
5. **Stacked branches duplicate entries silently** (tested). A branch built on another that landed first replayed its entries. Renumber gave the copy a new id, and the record now holds two decisions in force where it had one (`internal/renumber/plan.go`).

## What needs fixing by hand

- **Every concurrent change on main conflicts** (tested). Both sides append at the end of the log and of today's session file. A plain `git pull`, a merge where pull.rebase is false, is refused by the hook even on main.
- **A second rebase means squashing the branch** (tested). It replays the renumber commit, which renumber then refuses.
- **Both sides acting on one entry can only be redone** (tested). Two machines each replacing D5 leave one replacement pointing at an entry no longer in force.
- **Session text lands under the wrong heading** (tested). Both sides wrote "## Search" on the same day. The practice drops the branch's copy of the heading, so the branch's text and its `said` anchors end up in the other person's section.
- **A spec edited on a branch while main moves it to built/** follows the rename, and the check then refuses it as a change to a frozen file (tested).
- **Several sessions in one checkout share one log file** (tested). One session's commit carries the other's lines, and can be refused for the other's half-finished work.
- **One person's newer Ledger blocks everyone** (tested). Once a migrated format is pushed, an older binary refuses every commit, code-only ones included.

## What is awkward

- **The people model can't tell who is at the keyboard** (read and tested, `internal/agent/practice.go`, `internal/record/decisions.go`, `internal/record/overview.go`):
  - Sam's Claude is told to take anything new to Lee, and its examples are all by Lee.
  - Only the owner can agree Claude's calls, answer the owner's questions and sign off a spec.
  - "Claude" is one person in the record, so nothing says whose session made a call.
  - Sam's session-start summary said "waiting on Lee" and hid the question that was for Sam.
- **Commit hashes in sign-offs and scraps stop existing** once a branch is rebased or squashed. Nothing checks them (read).
- **Nothing tells Claude to pull before recording or to push after** (read, `internal/cli/agent.go`).
- **Research report numbers can clash,** since two branches can each add `research/03-*.md` (read).
- **Ids escape the record,** into chat, commit messages and pull requests, where renumber can't follow (read).

## What already works

- **The lock:** 12 `ledger add` calls at once in one checkout got 12 distinct ids (tested).
- **Renumbering on main** after `git pull --rebase` works, uncommitted lines from an autostash included (tested).
- **The hooks:**
  - they refuse a merge commit that breaks the log;
  - they refuse a push to main before a fetch;
  - they catch a page citing an entry main has since replaced (tested).
- **Claude's hooks reach every clone,** since `.claude/settings.json` is committed.
- **People as authors:** anyone in `.ledger.toml` can make entries, and entries by someone since removed stay valid (D90).

## The prior art

### Beads

Beads, the issue tracker for coding agents, met each of Ledger's problems within weeks of launch (changelog, docs, issues):
- **Ids:** Beads started with sequential ids and remapped them on collision. It made hash ids the default on 31 Oct 2025, three weeks in: they "dramatically reduce merge conflicts in multi-worker/multi-branch workflows" and are "much simpler and more reliable than sequential remapping". The release deleted over 400 lines of collision handling.
- **Storage:** its JSONL was a snapshot rewritten whole, one line per issue, not a log. Two branches editing one issue conflicted, and deleted issues came back.
- **A hidden sync branch,** auto-committed in a worktree under `.git/`, arrived in Nov 2025. Over the next three months the changelog has 76 fixes to it: commits to the wrong branch, data loss and a diverged branch on push.
- **Dolt:** in Feb 2026 Beads moved to Dolt, a versioned database pushed to its own ref, and deleted the daemon and the sync branch, over 30,000 lines. Its users' "most significant community pain point" followed. Issues no longer follow code branches.
- **Numbers came back** as an option in Mar 2026, at a contributor's request, with the warning that counters "can diverge on parallel branches".

### Others

- **git-bug** keeps each item as a chain of commits under its own ref, merged by operation, with ids that are hashes (docs).
- **Fossil's tickets** use random ids "large so that the chance of collision is vanishingly small" (docs).
- **Architecture decision records** (MADR) have had an open issue since 2020 about two pull requests both taking number 6. The outcome in Aug 2026 was a CI check that catches duplicates, not prevention. log4brains names files by date to avoid the clash (issue, docs).
- **Backlog.md** keeps numbers by taking each new one above every id on local and remote branches. An id in another clone reserves nothing until it is pushed (docs).
- **towncrier and changesets** write a file per entry to avoid one file everyone appends to (docs).
- **git's union merge** takes both sides' lines. GitHub's own merge runs no merge driver, union included (seen only in search summaries, including Kubernetes removing its union driver for this reason).
- **Claude Code** shares a project's CLAUDE.md through git, while auto memory stays on one machine (docs).

## What recurs

1. Every tool that began with sequential ids on branches either moved to ids needing no coordination, or added coordination and still caught duplicates afterwards.
2. Automatic renumbering with rewritten references was the first thing Beads deleted.
3. A hidden branch or worktree for a tool's data cost Beads more than anything else, and took its data off the code branches and out of pull requests.
4. The tools that merge cleanly make each write its own unit, a line, a file or an operation, and merge them as a set.

## What fits Ledger

- **The record stays on the code branches,** in the working tree, so a decision travels with its branch and pull request. That is what Beads gave up, and why D9 left out old Ledger's state branch.
- **Ids that need no coordination** remove renumbering, and with it every failure in the first list. The log then merges by union whenever git merges it locally.
- **Session files by person,** so two people's headings never meet.
- **The person at the keyboard,** known to Ledger, so the summary and the practice speak to them.
- **A CI check on pull requests,** since GitHub merges without Ledger's hooks.
