# `ledger init`: set a repository up for Ledger

You run `ledger init` once, in the main checkout of a repository, to give it a record. Until it has, every other command but `ledger setup` and `ledger hook` refuses.

## Example

```sh
# Set the record up, with Sam its first person
ledger init --name Sam
```

```text
set up Ledger, its first person Sam, as p545sb
created .ledger.toml
created .ledger/record.jsonl
created .ledger/people.toml
created .ledger/.gitattributes
created .ledger/sessions/
created .ledger/research/
created .ledger/product.md
created .ledger/now.md
created .ledger/glossary.md
created .claude/settings.json
created CLAUDE.md
wrote git config hook.ledger-pre-commit
wrote git config hook.ledger-pre-merge-commit
wrote git config hook.ledger-pre-push
git hooks: on, so ledger hook checks the record before each commit, merge and push
next: ledger agent prints how to keep the record
```

It prints the first person and their id, then each file it wrote and each git hook it set up. Last, it says whether the git hooks are on. Sam's machine knew its person already, as `p545sb`. On a machine with none, `ledger init` makes a new id, and prints a line saying it set `ledger.person` in your global git config.

## Usage

```text
ledger init [--name NAME]
```

| Flag | What it does |
|---|---|
| `--name NAME` | The name of whoever is setting the project up. Without it, the first word of your `user.name` in git |
| `--help` | Prints the help |

## What it writes

`ledger init` writes:

- `.ledger.toml`, with the format;
- the `.ledger/` folder, with an empty log and the three pages: `product.md`, `now.md` and `glossary.md`;
- `.ledger/people.toml`, with the first person: this machine's, if git's config names one, or a new one;
- `.ledger/.gitattributes`, whose union lines let git merge the log, the session files and `people.toml` without a conflict;
- the three git hooks, as config entries in the repository's git config;
- the two Claude Code hooks, in `.claude/settings.json`;
- a short section at the end of `CLAUDE.md`.

It sets `ledger.person` in your global git config only if none is set there, and never changes one. It never overwrites a file: it merges into `.claude/settings.json` and adds to the end of `CLAUDE.md`. If the root has no `CLAUDE.md` but `.claude/CLAUDE.md` exists, the section goes there instead.

## Where the git hooks live

Each git hook is a config entry in the repository's git config, which every worktree shares. Each config entry has an event and a command:

```sh
# List the event of each config entry
git config --get-regexp \
  '^hook\.ledger-.*\.event$'
```

```text
hook.ledger-pre-commit.event pre-commit
hook.ledger-pre-merge-commit.event pre-merge-commit
hook.ledger-pre-push.event pre-push
```

- Git runs the config entries beside any hook manager's hooks, and beside any git hooks of your own.
- Each calls `ledger` by the full path `ledger init` finds on your `PATH`, so a Git app started from the Dock still runs it.
- The checks live in Ledger itself, so an upgrade reaches every project.
- If that `ledger` is gone, as after `brew uninstall ledger`, each hook prints a warning and lets the commit or push through.

Git 2.54 and later run these config entries, and Apple's git 2.54 does too. On an older git, `ledger init` refuses and writes nothing:

```text
ledger: the git on the PATH runs no config hooks, so it wouldn't run Ledger's git hooks, and init wrote nothing
fix: upgrade git, then run ledger init
```

## Running it again

If `.ledger.toml` is there already, `ledger init` says the repository is set up. It then writes only what is missing of Ledger's own:

- the git hooks that are missing or out of date, such as after the `ledger` they call has moved;
- the Claude Code hooks missing from `.claude/settings.json`, keeping every other key and hook;
- the section in `CLAUDE.md`, if neither `CLAUDE.md` nor `.claude/CLAUDE.md` holds it;
- the record's folders that git dropped as empty.

It writes nothing else. If `.claude/settings.json` won't parse, or a Claude Code file can't be read or written, `ledger init` skips that file and says how to mend it. It still writes the rest, the git hooks first. Commit the files it says it created, merged into or appended to.

`ledger init` refuses, and writes nothing, in these cases:

| If | Then |
|---|---|
| The git on your `PATH` runs no config hooks | Upgrade git, then run `ledger init` |
| No `ledger` is on your `PATH`, and a config entry needs writing | Put it on your `PATH`, then run `ledger init` |
| The first `ledger` on your `PATH` is a different program from the one you ran, and a config entry needs writing | Run `ledger init` as the `ledger` on your `PATH` |
| Git would ignore `.ledger/`, `.ledger.toml` or a file init writes | See [Git ignores a file of the record](../troubleshooting/record-ignored.md) |

If you set `enabled = false` on one of the config entries, `ledger init` leaves the setting alone. `ledger check` reports it, with the command that unsets it.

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
