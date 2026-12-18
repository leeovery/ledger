# Checks: a broken record never reaches a commit

Ledger checks the record before every commit, merge and push. It refuses a commit that breaks the record, and names the line to fix. A rewritten log line or a page citing a replaced decision never lands. What a commit can't fix is only reported. `ledger init` turns the checks on, so there's nothing to remember.

## Try it

Sam has replaced D7hdmh with D5qmcp, but `product.md` still cites D7hdmh:

```console
$ git commit -m "Bill yearly"
.ledger/product.md:3: cites D7hdmh, which is out of force: cite D5qmcp, which stands in its place
```

[A page cites an entry out of force](troubleshooting/page-cites-out-of-force.md) has the fix, and the other refusals of a page.

Run the same check yourself at any time:

```sh
# Check the files as they are now
ledger check

# Check only what the next commit holds
ledger check --staged
```

A check that passes prints nothing and exits 0. A refusal exits 1, with one line for each fault.

## What happens

- The log and each session file only grow at their end. A change to a committed line is refused, with "put HEAD's text back", unless `ledger migrate` made it, or it mends a clash on a branch. A clash the default branch already holds is mended past the hooks, with `--no-verify`.
- Two entries with one id, a clash, are refused, naming the line to rename. See [Two entries with one id after a merge or rebase](troubleshooting/duplicate-ids.md).
- A heading used twice in one session file is refused.
- A file in `.ledger/sessions/` outside the layout, `<year>/<month>/<day>-<person id>.md`, is refused, with where to move it.
- Two research reports with one number, such as `01-a.md` and `01-b.md`, are refused, naming both. You rename one by hand.
- An id listed twice in `.ledger/people.toml` is refused, until you keep the line with the name they go by now.
- While the record is at an older format, every commit is refused, until you run `ledger migrate`. Lines from before format 7 that a merge or rebase brings in are refused once, with how to undo it.
- Each page is read for ids, a live spec among them. Citing an id that doesn't exist, a decision or finding out of force, an answered question or a finished experiment is refused. A finished experiment leads to a finding of what it measured, and a page cites that, or the decision it led to.
- A built spec, in `.ledger/specs/built/`, is frozen: once committed, a change to it is refused.
- A Claude's call needs " (Claude's call)" right after its id on every page that cites it.
- A range such as "D1 to D4" is refused, because the check can't see the ids inside it. Name each id.
- A push that rewrites the log, a session file or a frozen file on the default branch is refused, even with `--force`.
- A merge of more than one branch at once, as `git merge a b` makes, is refused. Undo it with `git merge --abort`, then merge one branch at a time.
- A pushed commit that moves the format back, such as from 9 to 8, is refused, with `put format = 9 back`. A format only ever moves on.
- A file in `.ledger/access/` is refused if its name makes it no one's access file or request, such as one named for a key. So are a folder there, a file that doesn't read as the access file or request its name says, and a request holding a ring. Dotfiles, such as `.DS_Store`, are passed over.
- An encrypted record with no access file in `.ledger/access/` is refused, because no key would open it. A request doesn't count, because it opens nothing.
- In an encrypted record, a merge whose sides both changed the access files is refused until `ledger access rotate` runs in it. So is a merge of three or more branches that changes one. A push checks every merge it sends, and says how to undo one it refuses. See [`ledger access`: choose who can read the record](commands/access.md).
- In an encrypted record, a file that git stored with a plain line is refused. This catches a machine without Ledger's filter committing plain text. A push checks every commit it sends, because history keeps a plain line that a later commit seals. The refusal names the commit and how to rewrite it, as [A plain line is refused at commit or push](troubleshooting/plain-line-refused.md) shows.

A merge commit passes if it keeps the lines of both sides. Any other file on the default branch can still be force-pushed. So can your own design branch after a rebase.

## Reported, never refused

Some faults aren't the commit's to fix, such as a research report deleted long ago. Ledger prints these with `report:` in front, and still exits 0. Here `now.md` has run past its limit of 40 lines:

```text
report: .ledger/now.md: 45 lines, past its limit of 40
```

`ledger check` reports:

- a session section or a research report that an entry names but that is no longer there;
- a research report that a page cites but that isn't there;
- an `evidence` path that an entry in force names but that is no longer there, read through any moved entries;
- a commit in `commits` that the repository doesn't hold, read through any moved entries;
- a sign-off or a scrapping whose commit holds none of the specs it signs off or scraps, live or built. The commits of any other decision are tested only for being held;
- in a shallow clone, once, that the commits can't be tested there;
- once, that git couldn't test the commits, for example in a partial clone with no network;
- a page longer than its limit;
- a page that's a symbolic link Ledger can't follow, such as one to a missing file;
- an entry in `pages` that matches no file;
- a file of the record that git ignores, or the `.ledger/` folder itself, once for each rule, naming the rule and where it is set;
- git hooks that are off, naming why, such as a config entry missing or disabled, or the `ledger` they call gone;
- Claude Code hooks missing from `.claude/settings.json`, or no `CLAUDE.md` holding Ledger's section, each naming `ledger init` as the fix;
- a `.claude/settings.json` that won't parse or can't be read, or a `CLAUDE.md` that can't be read, so Ledger can't tell what it holds;
- a request beside its person's access file, which asks for nothing;
- a format 9 worksheet, `.ledger/migrate-9.toml`, left over once the record is at format 9, to delete.

The evidence and commits a replaced entry names are history, so Ledger stops looking for them. None of the reports on evidence or commits blocks a commit, because a history rewrite or a moved file can make them true of any line.

If an evidence file is missing and git saw it renamed, the report names the new path and the moved entry to add:

```text
report: .ledger/record.jsonl:1: evidence ../billing.md is not in the working tree; git saw it renamed to ../docs/billing.md: if it moved there, record the move, with said as the heading of today's session file where the move is talked of: ledger add {"type":"moved","by":"Claude","said":"<heading>","path":"../billing.md","to":"../docs/billing.md"}
```

A rename git detects is only a hint. Claude confirms it before adding the move, and only the moved entry counts. [Entries: every field `ledger add` takes](entries.md) shows the moved entry.

A commit the repository doesn't hold reads like this:

```text
report: .ledger/record.jsonl:6: commits f609667ce83d1031fba924b72f04930d9ee62da1 names a commit this repository doesn't hold: if a history rewrite replaced it, record the move to the commit that took its place, with said as the heading of today's session file where the rewrite is talked of: ledger add {"type":"moved","by":"Claude","said":"<heading>","commit":"f609667ce83d1031fba924b72f04930d9ee62da1","to":"<new commit>"}
```

If a history rewrite replaced the commit, the moved entry the report offers maps it to the new one. In a shallow clone, `git fetch --unshallow` fetches the rest of the history, so the commits can be tested.

## Page sizes are Claude's

Each page has a limit in lines, so no page grows too long for Claude to read whole. A page past its limit is reported to Claude alone, and never refuses a commit. Claude shortens it, or raises its limit, without bringing it to you.

| Page | Default limit |
|---|---|
| `.ledger/now.md` | 40 lines |
| A live spec in `.ledger/specs/` | None |
| A doc that `pages` registers | None |
| Any other page | 300 lines |

`page_limits` in `.ledger.toml` sets a page's own limit, as [Settings: what `.ledger.toml` holds](settings.md) shows.

## The hooks in git's config

`ledger init` writes the three git hooks as config entries in the repository's git config, such as `hook.ledger-pre-commit`. Git runs them in every worktree, beside any hook manager's hooks. [`ledger init`: set a repository up for Ledger](commands/init.md) shows the config entries.

If a config entry is missing or disabled, `ledger check` reports it, with the fix:

```text
report: git hooks are off, so nothing checks the record before a commit: hook.ledger-pre-commit.enabled is false; unset it with git config --unset hook.ledger-pre-commit.enabled
```

[The git hooks are off](troubleshooting/hooks-off.md) lists each reason and the fix.

## Good to know

- After a fresh clone, run `ledger init` again. It writes only the missing parts: git hooks, Claude Code hooks, the `CLAUDE.md` section and the record folders git dropped as empty.
- Deleting `.ledger.toml` is refused once a commit holds one, so a force push can't drop the record.
- A git older than 2.54 runs no config hooks, so it skips the checks. `ledger check` reports such a git if it is the one on your `PATH`. A Git app that bundles an older git skips them without a word.

## Reference

| Command | Does |
|---|---|
| `ledger check` | Checks the files as they are now |
| `ledger check --staged` | Checks what the next commit holds |
| `ledger check --commit REV` | Checks the files in commit REV |
| `ledger init` | Writes any missing hooks and the `CLAUDE.md` section |

The pre-commit and pre-merge-commit hooks run `--staged`. The pre-push hook runs `--commit` on each tip you push.

- [`ledger check`: hold the record to its rules](commands/check.md)
- [`ledger hook`: what Ledger's git and Claude Code hooks run](commands/hook.md)
- [Troubleshooting: what a refusal or report means](troubleshooting.md)
- [Glossary](glossary.md)

## Related

- [The record: every decision kept, with who and why](the-record.md)
- [Branches: design apart, then merge as usual](branches.md)
- [Claude's calls: see what Claude decided without you](claudes-calls.md)
