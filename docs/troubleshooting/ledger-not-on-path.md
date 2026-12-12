# Ledger isn't on the PATH, or another ledger is first

`ledger init` refuses, and writes nothing, in either of these cases:

```console
$ ledger init --owner Sam
ledger: ledger isn't on the PATH, so the git hooks init writes would have nothing to call, and it wrote nothing
fix: put ledger on the PATH, then ledger setup again
```

```console
$ ~/bin/ledger init --owner Sam
ledger: the ledger first on the PATH is /opt/homebrew/bin/ledger, not this one, /Users/sam/bin/ledger, so the git hooks init writes would run another, and it wrote nothing
fix: put this ledger first on the PATH, or run the one there, then ledger setup again
```

## Cause: each hook names one ledger

Each git hook calls ledger by its full path, such as `/opt/homebrew/bin/ledger`. So a Git client started from the Dock, with no Homebrew on its PATH, still finds it. `ledger init` takes that path from the ledger first on the PATH, so that must be the ledger you ran.

## Fix: run the ledger on the PATH

| You ran | Fix |
|---|---|
| A ledger not on the PATH | Put its folder on the PATH, then run `ledger setup` again |
| A ledger behind another | Put this one first on the PATH, or run the one there, then `ledger setup` again |

If the ledger first on the PATH is Homebrew core's unrelated accounting tool, see [`ledger setup`: Claude sets your project up for Ledger](../commands/setup.md).

## The hooks call a ledger that moved

If ledger moves after `ledger init`, the hooks still call the old path. `ledger check` and the summary at each session start report it:

```text
report: .git/hooks/pre-commit, .git/hooks/pre-merge-commit and .git/hooks/pre-push call /usr/local/bin/ledger, which isn't there, so every commit and push fails until ledger init rewrites them
```

Every commit fails until you mend it. Run `ledger init` again with the new ledger on the PATH. It rewrites each hook to call the new path:

```console
$ ledger init
already set up: .ledger.toml is at the repository's root, so init writes no file but Ledger's git hooks that are missing or out of date, and makes the record's folders git dropped as empty
rewrote .git/hooks/pre-commit: Ledger's, to call /opt/homebrew/bin/ledger
rewrote .git/hooks/pre-merge-commit: Ledger's, to call /opt/homebrew/bin/ledger
rewrote .git/hooks/pre-push: Ledger's, to call /opt/homebrew/bin/ledger
git hooks: on, so ledger hook checks the record before each commit, merge and push
```

## Related

- [The git hooks are off](hooks-off.md)
- [Checks: a broken record never reaches a commit](../checks.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)
