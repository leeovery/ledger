# The git hooks are off

`ledger check` and the summary at each session start report this:

```text
report: git hooks are off, so nothing checks the record before a commit or a push: .git/hooks/pre-commit isn't there, .git/hooks/pre-merge-commit isn't there and .git/hooks/pre-push isn't there; run ledger init
```

Until you mend it, a commit that breaks the record goes through.

## Cause: git never clones hooks

`ledger init` writes the three git hooks into `.git/hooks/`, the folder git keeps for hooks. Git never copies that folder in a clone. So a fresh clone starts with no hooks, even though `.ledger.toml` is there. The same goes for the repository on another machine.

## Fix: run ledger init

```sh
# Write the hooks this clone is missing
ledger init
```

In a repository already set up, `ledger init` writes only what is missing of Ledger's own. In a fresh clone, that's the git hooks and the record folders git dropped because they were empty. It changes nothing else:

```console
$ ledger init
already set up: .ledger.toml is at the repository's root, so init writes only what is missing of Ledger's own: its git hooks where missing or out of date, its Claude Code hooks, its section of CLAUDE.md and the record's folders git dropped as empty
created .ledger/sessions/
created .ledger/research/
created .git/hooks/pre-commit
created .git/hooks/pre-merge-commit
created .git/hooks/pre-push
skipped .claude/settings.json: Ledger's hooks are already there
skipped CLAUDE.md: its section on the design record is already there
git hooks: on, so ledger hook checks the record before each commit, merge and push
```

## Other reasons the hooks are off

The report names the reason after the colon. If it names another, the fix differs:

| The report says | Fix |
|---|---|
| `isn't there` | `ledger init` |
| `isn't executable` | `chmod +x` on the hook it names |
| `is Git LFS's alone` | `ledger init`; see [Git LFS installed after Ledger](git-lfs-after-ledger.md) |
| `core.hooksPath is empty` | `git config --unset core.hooksPath`, then `ledger init` |

If the report says the hooks call a ledger `which isn't there`, see [Ledger isn't on the PATH, or another ledger is first](ledger-not-on-path.md).

## Related

- [Checks: a broken record never reaches a commit](../checks.md)
- [Ledger can't confirm the hooks](hooks-not-confirmed.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)
