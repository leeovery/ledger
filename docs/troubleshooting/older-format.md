# The record is at an older format

Every command that writes, such as `ledger add`, refuses with this message:

```text
ledger: .ledger.toml: the record is format 2, older than this Ledger, which writes format 3, so it can be read but not written until it's migrated
fix: ledger migrate
```

The summary at each session start says the same, after where the record stands.

## Cause: you upgraded Ledger

The Ledger you now run writes a later format than the record is in. It reads the record as it stands, so every command that reads still works. It won't write until the record is in its own format.

## Fix: run ledger migrate

Claude runs the migration itself, before anything else, once the summary gives this fix. It follows the next steps the migration prints, then commits, without asking you. You can also run it yourself:

```sh
# Move the record to the format this Ledger writes
ledger migrate

# Commit what it changed
git add -A && git commit -m "Migrate the record"
```

From format 2, the migration changes only the `format` line. From format 1, it first renames `plan.md` to `now.md`, and moves `page_limit` into `page_limits`. [`ledger migrate`: bring the record to this format](../commands/migrate.md) says what to do if it stops.

Once you commit, everyone working on the record needs the newer Ledger too. Until they upgrade, their Ledger refuses the record, as [The record is at a newer format](newer-format.md) says.

## Related

- [Formats: the record keeps up with Ledger](../formats.md)
- [The record is at a newer format](newer-format.md)
- [Troubleshooting: what a refusal or report means](../troubleshooting.md)
