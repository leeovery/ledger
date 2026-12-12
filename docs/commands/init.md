# `ledger init`: set a repository up for Ledger

`ledger init` gives a repository its record. You run it in the main checkout. A bare repository has no main checkout, so there you run it in the linked worktree on the default branch. Claude normally runs it for you, by following [`ledger setup`: Claude sets your project up for Ledger](setup.md). Until a repository is set up, every other command but `ledger setup` and `ledger hook` refuses.

## Example

```sh
# Set the record up, owned by Sam
ledger init --owner Sam
```

```text
set up Ledger, owned by Sam
created .ledger.toml
created .ledger/record.jsonl
created .ledger/sessions/
created .ledger/research/
created .ledger/product.md
created .ledger/plan.md
created .ledger/glossary.md
created .git/hooks/pre-commit
created .git/hooks/pre-merge-commit
created .git/hooks/pre-push
created .claude/settings.json
created CLAUDE.md
git hooks: on, so ledger hook checks the record before each commit, merge and push
next: ledger agent prints how to keep the record
```

It prints each file it wrote, then whether the git hooks are on. Then commit what it made:

```sh
# Stage the record, the settings and CLAUDE.md
git add .ledger.toml .ledger .claude CLAUDE.md
# Commit them
git commit -m "Set up Ledger"
```

The git hooks aren't committed. Each clone gets them when `ledger init` runs there.

## Usage

```text
ledger init [--owner NAME]
```

| Flag | What it does |
|---|---|
| `--owner NAME` | Names the owner. Without it, the owner is the first word of your `user.name` in git |
| `--help` | Prints the help |

## What it writes

`ledger init` writes:

- `.ledger.toml`, with the format and the owner;
- the `.ledger/` folder, with an empty log and the three pages;
- the three git hooks, in the hooks folder inside `.git/`;
- the two Claude Code hooks, in `.claude/settings.json`;
- a short section at the end of `CLAUDE.md`.

It never overwrites a file: it merges into `.claude/settings.json` and adds to the end of `CLAUDE.md`.

## Where the git hooks live

Each git hook is a short script in git's own hooks folder, usually `.git/hooks/`:

```text
#!/bin/sh
exec '/opt/homebrew/bin/ledger' hook pre-push "$@"
```

- The hooks sit outside the working tree, so no checkout, reset or old branch removes them.
- Each calls `ledger` by the full path `ledger init` finds on your `PATH`, so a Git app started from the Dock still runs it.
- The checks live in Ledger itself, so an upgrade reaches every project.

If the first `ledger` on your `PATH` is a different program from the one you ran, `ledger init` refuses and writes nothing. See [Ledger isn't on the PATH, or another ledger is first](../troubleshooting/ledger-not-on-path.md).

If the repository uses Git LFS, the pre-push hook from Ledger runs the LFS one once the record passes. See [Git LFS installed after Ledger](../troubleshooting/git-lfs-after-ledger.md).

## Running it again

If `.ledger.toml` is there already, `ledger init` says the repository is set up. It then does only what a fresh clone needs:

- it writes the git hooks that are missing or out of date;
- it makes the record's folders that git dropped as empty.

It writes nothing else.

## Another tool's hooks get a line to add

`ledger init` leaves the project's own hooks as they are, and writes none of its own in their place:

| If | Then |
|---|---|
| `core.hooksPath` is set | It prints what each hook must run |
| Another hook of that name is there | It skips that hook, and prints what it must run |

The line it prints for each hook calls `ledger` in one of two ways:

| If the line goes in | It calls |
|---|---|
| A file in the working tree, such as `.husky/pre-commit` or `lefthook.yml` | `ledger` by name |
| A hook in `.git/hooks/`, or in a hooks folder outside the working tree | `ledger` by its full path |

Every line but lefthook's ends `|| exit 1`, so a refusal stops the commit. [Ledger can't confirm the hooks](../troubleshooting/hooks-not-confirmed.md) says why a committed file calls `ledger` by name, and what that needs on your `PATH`.

## Exit codes

| Code | When |
|---|---|
| 0 | Set up, or set up already |
| 1 | Refused, such as on a branch from before Ledger was set up, rather than start a second record |
| 2 | A flag or argument it can't read |

## Related

- [The record: every decision kept, with who and why](../the-record.md)
- [Settings: what `.ledger.toml` holds](../settings.md)
- [Checks: a broken record never reaches a commit](../checks.md)
- [Ledger isn't on the PATH, or another ledger is first](../troubleshooting/ledger-not-on-path.md)
- [The git hooks are off](../troubleshooting/hooks-off.md)
- [Ledger can't confirm the hooks](../troubleshooting/hooks-not-confirmed.md)
