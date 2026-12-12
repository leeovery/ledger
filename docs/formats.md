# Formats: the record keeps up with Ledger

A newer Ledger may change how the record is laid out. The format number in `.ledger.toml` says which layout your record is in, so Ledger never misreads it. You'd look here if a command told you to upgrade Ledger or to run `ledger migrate`.

## Format in the settings

`ledger init` writes the format into `.ledger.toml`, beside the owner:

```toml
format = 1
owner = "Sam"
```

Ledger reads `format` before any other setting, and compares it with the format it writes itself. The answer decides what Ledger will do:

| The record is | Reads | Writes | The fix |
|---|---|---|---|
| The format this Ledger writes | Yes | Yes | None |
| Newer than this Ledger knows | No | No | Upgrade Ledger: see [The record is at a newer format](troubleshooting/newer-format.md) |
| Older than this Ledger writes | Yes | No | Run `ledger migrate`: see [The record is at an older format](troubleshooting/older-format.md) |

The first release writes format 1. No migration exists yet, so no record is older today.

## Newer format: nothing reads it

If a teammate migrates the record with a newer Ledger, your Ledger stops:

- every commit and push stops, whatever it holds;
- `ledger agent` and the session-start hook print the reason in place of the summary, then the practice, and exit 0;
- the guard still refuses an edit of the log;
- `ledger setup` and `ledger init` still run, and `ledger setup` says to upgrade first;
- every other command refuses, reads and `ledger check` included.

Your Ledger can't tell whether it would read the newer layout right, so it reads nothing. Upgrading Ledger is the only fix.

## Older format: reads go on

If you upgrade Ledger and the new one writes a later format, every command that reads still works on the record as it stands. Every command that writes refuses until you run `ledger migrate`. The summary at each session start says so too, after where the record stands.

## Running ledger migrate

```sh
# Move the record to the format this Ledger writes
ledger migrate

# Commit what it changed
git add -A && git commit -m "Migrate the record"
```

A migration writes all or nothing, and [`ledger migrate`: bring the record to this format](commands/migrate.md) says how it runs.

Only two commands change a line already in the log: `ledger migrate` and `ledger renumber`.

## Related

- [Settings: what `.ledger.toml` holds](settings.md)
- [`ledger migrate`: bring the record to this format](commands/migrate.md)
- [Troubleshooting: what a refusal or report means](troubleshooting.md)
