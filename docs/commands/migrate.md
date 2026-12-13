# `ledger migrate`: bring the record to this format

`ledger migrate` moves the record to the format this Ledger writes. You'd run it after an upgrade, if Ledger tells you the record needs it.

## Example

```sh
# Move the record to the current format
ledger migrate
```

```text
format 2: renamed .ledger/plan.md to .ledger/now.md, and moved page_limit into page_limits, as the limit of .ledger/product.md; next, trim now.md to what's in flight, one line per thread, and fix any page or CLAUDE.md line that names plan.md
migrated the record from format 1 to format 2
```

It prints each migration it applies, then the formats it moved between. Run again, it prints `nothing to migrate: the record is format 2, the format this Ledger writes`.

## Usage

```text
ledger migrate [--json]
```

| Flag | What it does |
|---|---|
| `--json` | Prints the formats before and after, and each migration applied, as JSON |
| `--help` | Prints the help |

## The move to format 2

The migration to format 2 does two things, and rewrites no prose:

- it renames `.ledger/plan.md` to `.ledger/now.md`, its text unchanged;
- it moves `page_limit = N` in `.ledger.toml` into `page_limits = { ".ledger/product.md" = N }`.

If either is missing, it skips that half, and its line says what it found. If both `plan.md` and `now.md` exist, it stops and writes nothing:

```text
ledger: the migration to format 2 failed: .ledger/plan.md and .ledger/now.md both exist, so plan.md can't be renamed to now.md; nothing was written
fix: the two are the same, byte for byte, as a migration cut short leaves them, so deleting .ledger/plan.md is safe; then run ledger migrate again
```

The fix depends on the two files:

| If the fix says | Then |
|---|---|
| `the two are the same, byte for byte` | Delete `plan.md`, then run `ledger migrate` again |
| `delete one, keeping in the other what's current` | Keep what's current in one file, delete the other, then run it again |

## How a migration runs

`ledger migrate` runs each numbered migration in turn. It starts from the format in `.ledger.toml`, and ends at the one this Ledger writes. Until you run it, `ledger add` and the other commands that write refuse, with the fix `ledger migrate`. Commands that only read still work.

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
