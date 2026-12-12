# `ledger migrate`: bring the record to this format

`ledger migrate` moves the record to the format this Ledger writes. You'd run it after an upgrade, if Ledger tells you the record needs it.

## Example

```sh
# Move the record to the current format
ledger migrate
```

```text
nothing to migrate: the record is format 1, the format this Ledger writes
```

It prints each migration it applies, or that there is nothing to migrate.

## Usage

```text
ledger migrate [--json]
```

| Flag | What it does |
|---|---|
| `--json` | Prints the formats before and after, and each migration applied, as JSON |
| `--help` | Prints the help |

## How a migration runs

Format 1 is the first, so today there is nothing to migrate. If a newer Ledger moves the format on, `ledger migrate` runs each numbered migration in turn. It starts from the format in `.ledger.toml`, and ends at the one this Ledger writes. Until you run it, `ledger add` and the other commands that write refuse, with the fix `ledger migrate`. Commands that only read still work.

A migration writes all or nothing:

- it runs the migrations in memory first, and the log they leave must load;
- it then writes every file it changed together, the `format` line of `.ledger.toml` last;
- if any step fails, it writes nothing, and names the migration and why.

It prints a line for each migration it applies, then the formats it moved between.

A record at a newer format than this Ledger knows is refused. Upgrade Ledger instead.

## Exit codes

| Code | When |
|---|---|
| 0 | Migrated, or nothing to migrate |
| 1 | A migration failed, or the record is at a newer format |
| 2 | A flag or argument it can't read |

## Related

- [Formats: the record keeps up with Ledger](../formats.md)
- [Settings: what `.ledger.toml` holds](../settings.md)
