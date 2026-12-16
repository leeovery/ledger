# The git hooks are off

`ledger check` and the summary at each session start report this:

```text
report: git hooks are off, so nothing checks the record before a commit or a push: hook.ledger-pre-commit isn't in git's config, hook.ledger-pre-merge-commit isn't in git's config and hook.ledger-pre-push isn't in git's config; run ledger init
```

Until you mend it, a commit that breaks the record goes through.

## Cause: git never clones its config

`ledger init` writes the three git hooks as entries in the git config of the repository. Git never copies that config in a clone. So a fresh clone starts with no hooks, even though `.ledger.toml` is there. The same goes for the repository on another machine.

## Fix: run ledger init

```sh
# Write the entries this clone is missing
ledger init
```

In a repository already set up, `ledger init` writes only what is missing of Ledger's own. In a fresh clone, that's the git hooks and the record folders git dropped because they were empty. It changes nothing else:

```console
$ ledger init
already set up: .ledger.toml is at the repository's root, so init writes only what is missing of Ledger's own: its git hooks' entries in git's config where missing or out of date, its Claude Code hooks, its section of CLAUDE.md and the record's folders git dropped as empty
created .ledger/sessions/
created .ledger/research/
wrote git config hook.ledger-pre-commit
wrote git config hook.ledger-pre-merge-commit
wrote git config hook.ledger-pre-push
skipped .claude/settings.json: Ledger's hooks are already there
skipped CLAUDE.md: its section on the design record is already there
git hooks: on, so ledger hook checks the record before each commit, merge and push
```

## Other reasons the hooks are off

The report names the reason after the colon. If it names another, the fix differs:

| The report says | Fix |
|---|---|
| `isn't in git's config` | `ledger init` |
| `isn't as Ledger writes it now` | `ledger init` |
| `enabled is false` | The `git config --unset` command the report gives |
| `runs no config hooks` | Upgrade git to 2.54 or later, then `ledger init` |

`ledger init` never changes an `enabled` setting, because someone set it on purpose. The report may say the hooks call a ledger `which isn't there or can't run`. Then see [Ledger isn't on the PATH, or another ledger is first](ledger-not-on-path.md).

## Related

- [Checks: a broken record never reaches a commit](../checks.md)
- [`ledger init`: set a repository up for Ledger](../commands/init.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)
