# Ledger isn't on the PATH, or another ledger is first

`ledger init` refuses, and writes nothing, in either of these cases:

```console
$ ledger init --owner Sam
ledger: ledger isn't on the PATH, so the git hooks init writes would have nothing to call, and it wrote nothing
fix: put ledger on the PATH, then ledger init
```

```console
$ ~/bin/ledger init --owner Sam
ledger: the ledger first on the PATH is /opt/homebrew/bin/ledger, not this one, /Users/sam/bin/ledger, so the git hooks init writes would run another, and it wrote nothing
fix: run ledger init as the ledger on the PATH, or put this one first on it
```

## Cause: each hook names one ledger

Each git hook is a config entry in the repository's git config, and calls ledger by its whole path, such as `/opt/homebrew/bin/ledger`. So a Git client started from the Dock, with no Homebrew on its PATH, still finds it. `ledger init` takes that path from the ledger first on the PATH, so that must be the ledger you ran.

## Fix: run the ledger on the PATH

| You ran | Fix |
|---|---|
| A ledger not on the PATH | Put its folder on the PATH, then `ledger init` |
| A ledger behind another | Run plain `ledger init`, or put this one first |

## The hooks call a ledger that moved or is gone

If ledger moves or is uninstalled after `ledger init`, the hooks still call the old path. Each commit and push then goes through unchecked, with this warning:

```console
$ git commit -m "Add the pricing page"
ledger: not installed at /usr/local/bin/ledger, so the record isn't checked
```

If ledger moved, `ledger check` and the summary at each session start report it too:

```text
report: hook.ledger-pre-commit, hook.ledger-pre-merge-commit and hook.ledger-pre-push call /usr/local/bin/ledger, which isn't there or can't run, so every commit and push goes unchecked; run ledger init as the ledger on the PATH
```

Run `ledger init` again with the new ledger on the PATH. It writes each config entry again, to call the new path:

```console
$ ledger init
already set up: .ledger.toml is at the repository's root, so init writes only what is missing of Ledger's own: its git hooks' entries in git's config where missing or out of date, its Claude Code hooks, its section of CLAUDE.md and the record's folders git dropped as empty
wrote git config hook.ledger-pre-commit
wrote git config hook.ledger-pre-merge-commit
wrote git config hook.ledger-pre-push
skipped .claude/settings.json: Ledger's hooks are already there
skipped CLAUDE.md: its section on the design record is already there
git hooks: on, so ledger hook checks the record before each commit, merge and push
```

If you uninstalled Ledger for good, the config entries can stay. To be rid of the warning, remove each config entry:

```sh
# Remove Ledger's three config entries
git config --remove-section \
  hook.ledger-pre-commit
git config --remove-section \
  hook.ledger-pre-merge-commit
git config --remove-section \
  hook.ledger-pre-push
```

## Related

- [The git hooks are off](hooks-off.md)
- [Checks: a broken record never reaches a commit](../checks.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)
