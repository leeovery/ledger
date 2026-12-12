# The settings are gone from the working tree

Only `ledger setup`, `ledger agent` and `ledger hook` still run. Every other command refuses, `ledger init` and `ledger agent close` included:

```console
$ ledger overview
ledger: .ledger.toml is gone from the working tree, though HEAD holds it
fix: restore it with git restore .ledger.toml
```

`ledger agent` and the session-start hook print the same words in place of the summary, and exit 0.

## Cause: .ledger.toml was deleted

The last commit holds `.ledger.toml`, but the file isn't in your working tree. Someone deleted it, or a command removed it. Without it, Ledger has no owner and no format to read the record by.

## Fix: restore it from git

```sh
# Bring back the settings from the last commit
git restore .ledger.toml
```

If you meant to change a setting, edit the restored file. A commit that removes `.ledger.toml` is refused, so the record can't be dropped by accident.

## Related

- [Settings: what `.ledger.toml` holds](../settings.md)
- [Checks: a broken record never reaches a commit](../checks.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)
