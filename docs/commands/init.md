# `ledger init`: set a repository up for Ledger

You run `ledger init` once, in the main checkout of a repository, to give it a record. Until it has, every other command but `ledger setup` and `ledger hook` refuses.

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
created .ledger/now.md
created .ledger/glossary.md
created .git/hooks/pre-commit
created .git/hooks/pre-merge-commit
created .git/hooks/pre-push
created .claude/settings.json
created CLAUDE.md
git hooks: on, so ledger hook checks the record before each commit, merge and push
next: ledger agent prints how to keep the record
```

It prints each file it wrote, then whether the git hooks are on.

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
- the `.ledger/` folder, with an empty log and the three pages: `product.md`, `now.md` and `glossary.md`;
- the three git hooks, in the hooks folder inside `.git/`;
- the two Claude Code hooks, in `.claude/settings.json`;
- a short section at the end of `CLAUDE.md`.

It never overwrites a file: it merges into `.claude/settings.json` and adds to the end of `CLAUDE.md`. If the root has no `CLAUDE.md` but `.claude/CLAUDE.md` exists, the section goes there instead.

## Where the git hooks live

Each git hook is a short script in git's own hooks folder, usually `.git/hooks/`:

```text
#!/bin/sh
ledger='/opt/homebrew/bin/ledger'
[ -x "$ledger" ] && exec "$ledger" hook pre-push "$@"
printf '%s\n' "ledger: not installed at $ledger, so the record isn't checked" >&2
```

- The hooks sit outside the working tree, so no checkout, reset or old branch removes them.
- Each calls `ledger` by the full path `ledger init` finds on your `PATH`, so a Git app started from the Dock still runs it.
- The checks live in Ledger itself, so an upgrade reaches every project.
- If that `ledger` is gone, as after `brew uninstall ledger`, each hook prints the warning and lets the commit or push through.

## Running it again

If `.ledger.toml` is there already, `ledger init` says the repository is set up. It then writes only what is missing of Ledger's own:

- the git hooks that are missing or out of date, including those an older Ledger wrote;
- the Claude Code hooks missing from `.claude/settings.json`, keeping every other key and hook;
- the section in `CLAUDE.md`, if neither `CLAUDE.md` nor `.claude/CLAUDE.md` holds it;
- the record's folders that git dropped as empty.

It writes nothing else. If `.claude/settings.json` won't parse, or a Claude Code file can't be read or written, `ledger init` skips that file and says how to mend it. It still writes the rest, the git hooks first. Commit the files it says it created, merged into or appended to.

`ledger init` writes no git hook in these cases:

| If | Then |
|---|---|
| `core.hooksPath` names a folder other than git's own | It prints what each hook must run |
| Another hook of that name is there | It skips that hook, and prints what it must run |
| The first `ledger` on your `PATH` is a different program from the one you ran | It refuses, and writes nothing |
| Git would ignore `.ledger/`, `.ledger.toml` or a file init writes | It refuses, and writes nothing |

If `core.hooksPath` names git's own hooks folder, such as `.git/hooks`, Ledger treats it as unset and writes its hooks there.

If the repository uses Git LFS, the pre-push hook from Ledger runs the LFS one once the record passes. See [Git LFS installed after Ledger](../troubleshooting/git-lfs-after-ledger.md).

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
